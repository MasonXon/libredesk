// Package integration syncs conversations with GitLab issues and GitHub
// issues, and applies the redaction rules configured in the admin UI.
package integration

import (
	"context"
	"embed"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	amodels "github.com/abhinavxd/libredesk/internal/automation/models"
	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	smodels "github.com/abhinavxd/libredesk/internal/conversation/status/models"
	"github.com/abhinavxd/libredesk/internal/dbutil"
	mmodels "github.com/abhinavxd/libredesk/internal/media/models"
	"github.com/abhinavxd/libredesk/internal/setting"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/abhinavxd/libredesk/internal/webhook"
	wmodels "github.com/abhinavxd/libredesk/internal/webhook/models"
	"github.com/jmoiron/sqlx"
	"github.com/zerodha/logf"
)

const (
	// autoMarker tags comments written by this service so they are never
	// imported back as if a human wrote them.
	autoMarker = "<!-- libredesk:auto -->"

	// redactionTag marks conversations whose external content was redacted.
	redactionTag = "敏感信息已脱敏"

	pageSize = 100
	// eventDedupeWindow coalesces bursts of events for the same conversation.
	eventDedupeWindow = 5 * time.Second
	defaultQueueSize  = 256
)

var (
	//go:embed queries.sql
	efs embed.FS

	issueIIDRE = regexp.MustCompile(`/issues/(\d+)/?$`)
)

// ConversationStore is the subset of the conversation manager the sync needs.
type ConversationStore interface {
	GetConversation(id int, uuid, refNum string) (cmodels.Conversation, error)
	GetConversationMessages(conversationUUID string, page, pageSize int, private *bool, msgTypes []string) ([]cmodels.Message, int, error)
	GetAllConversationMessages(conversationUUID string, private *bool, msgTypes []string, limit int) ([]cmodels.Message, error)
	SendPrivateNote(media []mmodels.Media, senderID int, conversationUUID, content string, mentions []cmodels.MentionInput) (cmodels.Message, error)
	QueueReply(media []mmodels.Media, inboxID, senderID, contactID int, conversationUUID, content string, to, cc, bcc []string, sendFrom string, metaMap map[string]interface{}) (cmodels.Message, error)
	CreateConversation(contactID, inboxID int, lastMessage string, lastMessageAt time.Time, subject string, appendRefNumToSubject bool, meta, customAttributes map[string]any, maxConversations int, rateLimitWindow time.Duration) (int, string, error)
	CreateContactMessage(media []mmodels.Media, contactID int, conversationUUID, content, contentType string, isNewConversation bool, sourceID string, actorUserID int) (cmodels.Message, error)
	DeleteConversation(uuid string) error
	SetConversationTags(uuid string, action string, tagNames []string, actor umodels.User) error
	UpdateConversationCustomAttributes(uuid string, customAttributes map[string]any) error
	UpdateConversationStatus(uuid string, statusID int, status, snoozeDur string, actor umodels.User) error
}

// ContactStore resolves the contact for imported GitHub issues.
type ContactStore interface {
	ResolveContact(user *umodels.User, policy umodels.ContactPolicy) error
	GetSystemUser() (umodels.User, error)
}

// StatusStore resolves the configured closed status by name.
type StatusStore interface {
	GetAll() ([]smodels.Status, error)
}

// Manager runs the external issue tracker sync.
type Manager struct {
	q        queries
	lo       *logf.Logger
	db       *sqlx.DB
	settings *setting.Manager
	convo    ConversationStore
	users    ContactStore
	statuses StatusStore
	aiClient *http.Client

	jobs   chan string
	seen   map[string]time.Time
	seenMu sync.Mutex

	// Short-lived config cache so message events do not each hit the settings table.
	cfgMu sync.Mutex
	cfg   Config
	cfgAt time.Time

	syncMu  sync.Mutex
	enabled atomic.Bool
}

// Opts contains options for initializing the Manager.
type Opts struct {
	DB           *sqlx.DB
	Lo           *logf.Logger
	Settings     *setting.Manager
	Conversation ConversationStore
	Users        ContactStore
	Statuses     StatusStore
	Webhook      *webhook.Manager
	QueueSize    int
}

// New creates and returns a new instance of the Manager.
func New(opts Opts) (*Manager, error) {
	var q queries
	if err := dbutil.ScanSQLFile("queries.sql", &q, opts.DB, efs); err != nil {
		return nil, err
	}

	queueSize := opts.QueueSize
	if queueSize <= 0 {
		queueSize = defaultQueueSize
	}

	m := &Manager{
		q:        q,
		lo:       opts.Lo,
		db:       opts.DB,
		settings: opts.Settings,
		convo:    opts.Conversation,
		users:    opts.Users,
		statuses: opts.Statuses,
		aiClient: &http.Client{Timeout: 25 * time.Second},
		jobs:     make(chan string, queueSize),
		seen:     map[string]time.Time{},
	}

	if opts.Webhook != nil {
		opts.Webhook.Subscribe(m.HandleEvent)
	}
	return m, nil
}

// Run starts the periodic reconciliation loop and the event worker.
func (m *Manager) Run(ctx context.Context) {
	go m.eventWorker(ctx)

	for {
		cfg, err := m.loadConfig()
		if err != nil {
			m.lo.Error("error loading integration settings", "error", err)
		} else if cfg.Enabled {
			m.syncMu.Lock()
			m.reconcile(ctx, cfg)
			m.syncMu.Unlock()
		}

		wait := defaultSyncInterval
		if err == nil {
			wait = cfg.SyncInterval
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

const configCacheTTL = 5 * time.Second

// currentConfig returns the cached config when it is fresh enough.
func (m *Manager) currentConfig() (Config, error) {
	m.cfgMu.Lock()
	defer m.cfgMu.Unlock()
	if time.Since(m.cfgAt) < configCacheTTL {
		return m.cfg, nil
	}
	cfg, err := m.loadConfig()
	if err != nil {
		return Config{}, err
	}
	m.cfg = cfg
	m.cfgAt = time.Now()
	return cfg, nil
}

// CurrentConfig returns the integration configuration, with secrets decrypted.
func (m *Manager) CurrentConfig() (Config, error) {
	return m.currentConfig()
}

// HandleEvent enqueues conversations touched by a webhook event so the sync
// runs within seconds instead of waiting for the next reconciliation cycle.
func (m *Manager) HandleEvent(event wmodels.WebhookEvent, data any) {
	if !m.enabled.Load() {
		return
	}
	switch event {
	case wmodels.EventConversationCreated,
		wmodels.EventConversationTagsChanged,
		wmodels.EventConversationStatusChanged,
		wmodels.EventMessageCreated:
	default:
		return
	}

	uuid := eventConversationUUID(data)
	if uuid == "" {
		return
	}

	// Coalesce bursts (a new conversation emits created + message events).
	m.seenMu.Lock()
	if last, ok := m.seen[uuid]; ok && time.Since(last) < eventDedupeWindow {
		m.seenMu.Unlock()
		return
	}
	m.seen[uuid] = time.Now()
	if len(m.seen) > 10000 {
		for key, seenAt := range m.seen {
			if time.Since(seenAt) > eventDedupeWindow {
				delete(m.seen, key)
			}
		}
	}
	m.seenMu.Unlock()

	select {
	case m.jobs <- uuid:
	default:
		m.lo.Warn("integration event queue is full, dropping event", "conversation_uuid", uuid)
	}
}

// eventWorker processes conversation events one at a time.
func (m *Manager) eventWorker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case uuid := <-m.jobs:
			cfg, err := m.currentConfig()
			if err != nil || !cfg.Enabled {
				continue
			}
			m.syncMu.Lock()
			m.syncConversation(ctx, cfg, uuid)
			m.syncMu.Unlock()
		}
	}
}

// eventConversationUUID extracts the conversation UUID from a webhook payload.
func eventConversationUUID(data any) string {
	switch v := data.(type) {
	case cmodels.Conversation:
		return v.UUID
	case *cmodels.Conversation:
		if v != nil {
			return v.UUID
		}
	case cmodels.Message:
		return v.ConversationUUID
	case *cmodels.Message:
		if v != nil {
			return v.ConversationUUID
		}
	case map[string]any:
		if uuid, ok := v["conversation_uuid"].(string); ok {
			return uuid
		}
		if conv, ok := v["conversation"].(cmodels.Conversation); ok {
			return conv.UUID
		}
	}
	return ""
}

// conversationTags decodes the tags JSON attached to a conversation.
func conversationTags(conv cmodels.Conversation) []string {
	if !conv.Tags.Valid {
		return []string{}
	}
	var tags []string
	if err := json.Unmarshal(conv.Tags.JSON, &tags); err != nil {
		return []string{}
	}
	return tags
}

// conversationCustomAttributes decodes the custom attributes of a conversation.
func conversationCustomAttributes(conv cmodels.Conversation) map[string]any {
	attrs := map[string]any{}
	if len(conv.CustomAttributes) == 0 {
		return attrs
	}
	if err := json.Unmarshal(conv.CustomAttributes, &attrs); err != nil {
		return map[string]any{}
	}
	return attrs
}

// mergeCustomAttributes updates only the given keys, keeping the rest.
func (m *Manager) mergeCustomAttributes(conv cmodels.Conversation, values map[string]any) error {
	attrs := conversationCustomAttributes(conv)
	for k, v := range values {
		attrs[k] = v
	}
	return m.convo.UpdateConversationCustomAttributes(conv.UUID, attrs)
}

// isGitHubSourced reports whether a conversation was imported from GitHub and
// therefore must not create a GitLab issue.
func isGitHubSourced(attrs map[string]any) bool {
	source, _ := attrs["source"].(string)
	if source == "github" {
		return true
	}
	url, _ := attrs["github_issue"].(string)
	return url != ""
}

// issueIIDFromURL extracts the IID from a GitLab issue web URL.
func issueIIDFromURL(raw string) int {
	match := issueIIDRE.FindStringSubmatch(raw)
	if len(match) != 2 {
		return 0
	}
	iid := 0
	for _, c := range match[1] {
		iid = iid*10 + int(c-'0')
	}
	return iid
}

// reference returns the short reference number used in titles and notes.
func reference(conv cmodels.Conversation) string {
	ref := strings.TrimSpace(conv.ReferenceNumber)
	if ref == "" {
		ref = conv.UUID
	}
	runes := []rune(ref)
	if len(runes) > 16 {
		return string(runes[:16])
	}
	return ref
}

// systemUser returns the user recorded as the sender of automated messages.
func (m *Manager) systemUser() (umodels.User, error) {
	return m.users.GetSystemUser()
}

// addTags ensures the tags exist and attaches them to a conversation.
func (m *Manager) addTags(conv cmodels.Conversation, actor umodels.User, tags []string) {
	if len(tags) == 0 {
		return
	}
	if err := m.ensureTags(tags); err != nil {
		m.lo.Error("error ensuring integration tags exist", "error", err)
		return
	}
	if err := m.convo.SetConversationTags(conv.UUID, amodels.ActionAddTags, tags, actor); err != nil {
		m.lo.Error("error tagging conversation", "conversation_uuid", conv.UUID, "error", err)
	}
}

// addGitLabIssueToAttrs mirrors the issue URL into the conversation custom
// attributes, matching what the previous external adapter stored.
func (m *Manager) addGitLabIssueToAttrs(conv cmodels.Conversation, url string) {
	if err := m.mergeCustomAttributes(conv, map[string]any{"gitlab_issue": url}); err != nil {
		m.lo.Error("error storing GitLab issue on conversation", "conversation_uuid", conv.UUID, "error", err)
	}
}

// closedStatusID resolves the configured closed status name to its ID.
func (m *Manager) closedStatusID(name string) int {
	statuses, err := m.statuses.GetAll()
	if err != nil {
		m.lo.Error("error loading statuses for integration", "error", err)
		return 0
	}
	for _, s := range statuses {
		if strings.EqualFold(s.Name, name) {
			return s.ID
		}
	}
	return 0
}
