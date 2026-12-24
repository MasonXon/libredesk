// Package integration syncs conversations with GitLab, GitHub and Scion
// issues, and applies the redaction rules configured in the admin UI.
package integration

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/volatiletech/null/v9"

	amodels "github.com/abhinavxd/libredesk/internal/automation/models"
	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	smodels "github.com/abhinavxd/libredesk/internal/conversation/status/models"
	"github.com/abhinavxd/libredesk/internal/dbutil"
	mmodels "github.com/abhinavxd/libredesk/internal/media/models"
	"github.com/abhinavxd/libredesk/internal/setting"
	slamodels "github.com/abhinavxd/libredesk/internal/sla/models"
	"github.com/abhinavxd/libredesk/internal/ssrf"
	"github.com/abhinavxd/libredesk/internal/stringutil"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/abhinavxd/libredesk/internal/webhook"
	wmodels "github.com/abhinavxd/libredesk/internal/webhook/models"
	"github.com/jmoiron/sqlx"
	"github.com/knadh/go-i18n"
	"github.com/zerodha/logf"
)

const (
	// autoMarker tags comments written by this service so they are never
	// imported back as if a human wrote them.
	autoMarker = "<!-- libredesk:auto -->"

	// redactionTag marks conversations whose external content was redacted.
	redactionTag = "脱敏"

	pageSize = 100
	// eventDedupeWindow coalesces bursts of events for the same conversation.
	eventDedupeWindow = 5 * time.Second
	defaultQueueSize  = 256

	// connectivityProbeTimeout bounds the reachability check so an unreachable
	// tracker cannot stall the sync loop for the full HTTP timeout.
	connectivityProbeTimeout = 10 * time.Second
	// connectivityLogInterval keeps a permanently unreachable tracker from
	// logging on every sync pass.
	connectivityLogInterval = 10 * time.Minute
)

var (
	//go:embed queries.sql
	efs embed.FS

	issueIIDRE       = regexp.MustCompile(`/issues/(\d+)/?$`)
	githubIssueURLRE = regexp.MustCompile(`/issues/(\d+)/?$`)
)

// ConversationStore is the subset of the conversation manager the sync needs.
type ConversationStore interface {
	GetConversation(id int, uuid, refNum string) (cmodels.Conversation, error)
	GetConversationMessages(conversationUUID string, page, pageSize int, private *bool, msgTypes []string) ([]cmodels.Message, int, error)
	GetAllConversationMessages(conversationUUID string, private *bool, msgTypes []string, limit int) ([]cmodels.Message, error)
	SendPrivateNote(media []mmodels.Media, senderID int, conversationUUID, content string, mentions []cmodels.MentionInput) (cmodels.Message, error)
	SendPrivateNoteWithMeta(media []mmodels.Media, senderID int, conversationUUID, content string, mentions []cmodels.MentionInput, meta map[string]any) (cmodels.Message, error)
	SendRedactionAuditNote(senderID int, conversationUUID, content string) (cmodels.Message, error)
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

// SLAPolicyStore resolves the SLA policy of a conversation, so the warning
// lead time can follow the ticket's own policy.
type SLAPolicyStore interface {
	Get(id int) (slamodels.SLAPolicy, error)
}

// AIProviderResolver runs the AI redaction pass through a configured AI
// provider.
type AIProviderResolver interface {
	Redact(ctx context.Context, providerID int, text string) (string, error)
}

// MediaStore reads attachment bytes so customer images can be re-uploaded to
// the tracker; signed LibreDesk URLs would expire after the issue is created.
type MediaStore interface {
	GetBlob(name string) ([]byte, error)
	UploadInlineImage(fileName, contentType string, data []byte, uploadedBy int) (mmodels.Media, error)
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
	sla      SLAPolicyStore
	ai       AIProviderResolver
	media    MediaStore

	jobs   chan string
	seen   map[string]time.Time
	seenMu sync.Mutex

	// Short-lived config cache so message events do not each hit the database.
	cfgMu sync.Mutex
	cfgs  []Config
	cfgAt time.Time

	// Resolving the linked issue definition is repeated for every adoption event.
	linkedIssueMu     sync.Mutex
	linkedIssueKey    string
	linkedIssueAt     time.Time
	linkedIssueLoaded bool

	// locks serialises work per issue or per conversation. A slow reconcile
	// pass therefore never blocks an inbound webhook for an unrelated issue.
	locks         keyedMutex
	enabled       atomic.Bool
	encryptionKey string
	i18n          *i18n.I18n
	dialControl   ssrf.Control

	// connMu guards the per-instance GitLab reachability state that rate-limits
	// the "unreachable" log line.
	connMu sync.Mutex
	conn   map[int]connState
}

// connState remembers whether a tracker was unreachable and when that was last
// logged.
type connState struct {
	down    bool
	lastLog time.Time
}

// shouldLogConnectivity reports whether a failed probe should be logged now.
func shouldLogConnectivity(state connState, now time.Time) bool {
	return !state.down || now.Sub(state.lastLog) >= connectivityLogInterval
}

// gitLabReachable probes the configured GitLab instance before a sync pass.
// Without the probe an unreachable instance makes every pass do nothing and
// log nothing, which reads exactly like a healthy integration with no work.
func (m *Manager) gitLabReachable(ctx context.Context, cfg Config) bool {
	probeCtx, cancel := context.WithTimeout(ctx, connectivityProbeTimeout)
	defer cancel()

	err := newGitLabClient(cfg, cfg.gitLabOutboundProject()).ping(probeCtx)

	m.connMu.Lock()
	defer m.connMu.Unlock()
	if m.conn == nil {
		m.conn = map[int]connState{}
	}

	now := time.Now()
	state := m.conn[cfg.ID]
	if err == nil {
		if state.down {
			m.lo.Info("GitLab API is reachable again", "integration_id", cfg.ID, "base_url", cfg.GitLabBaseURL)
		}
		m.conn[cfg.ID] = connState{}
		return true
	}
	if shouldLogConnectivity(state, now) {
		m.lo.Error("GitLab API is unreachable, skipping the sync pass",
			"integration_id", cfg.ID, "base_url", cfg.GitLabBaseURL, "error", err)
	}
	m.conn[cfg.ID] = connState{down: true, lastLog: now}
	return false
}

// scionReachable probes the configured Scion instance before a sync pass. An
// unreachable instance would otherwise make every pass do nothing without a
// single log line to show the integration is broken.
func (m *Manager) scionReachable(ctx context.Context, cfg Config) bool {
	if len(cfg.ScionRepositories) == 0 {
		return false
	}
	probeCtx, cancel := context.WithTimeout(ctx, connectivityProbeTimeout)
	defer cancel()

	reachable := false
	var probeErr error
	for _, repo := range cfg.ScionRepositories {
		sc, err := newScionClient(cfg, repo)
		if err != nil {
			probeErr = err
			continue
		}
		if err := sc.ping(probeCtx); err != nil {
			probeErr = err
			continue
		}
		reachable = true
		break
	}

	m.connMu.Lock()
	defer m.connMu.Unlock()
	if m.conn == nil {
		m.conn = map[int]connState{}
	}

	now := time.Now()
	state := m.conn[cfg.ID]
	if reachable {
		if state.down {
			m.lo.Info("Scion API is reachable again", "integration_id", cfg.ID, "base_url", cfg.ScionBaseURL)
		}
		m.conn[cfg.ID] = connState{}
		return true
	}
	if shouldLogConnectivity(state, now) {
		m.lo.Error("Scion API is unreachable, skipping the sync pass",
			"integration_id", cfg.ID, "base_url", cfg.ScionBaseURL, "error", probeErr)
	}
	m.conn[cfg.ID] = connState{down: true, lastLog: now}
	return false
}

// keyedMutex is a mutex per key that releases and forgets keys nobody waits on.
type keyedMutex struct {
	mu    sync.Mutex
	locks map[string]*keyedLock
}

type keyedLock struct {
	mu   sync.Mutex
	refs int
}

// lock acquires the mutex for key and returns the release function.
func (k *keyedMutex) lock(key string) func() {
	k.mu.Lock()
	if k.locks == nil {
		k.locks = map[string]*keyedLock{}
	}
	l := k.locks[key]
	if l == nil {
		l = &keyedLock{}
		k.locks[key] = l
	}
	l.refs++
	k.mu.Unlock()

	l.mu.Lock()

	return func() {
		l.mu.Unlock()
		k.mu.Lock()
		l.refs--
		if l.refs == 0 {
			delete(k.locks, key)
		}
		k.mu.Unlock()
	}
}

// Opts contains options for initializing the Manager.
type Opts struct {
	DB            *sqlx.DB
	Lo            *logf.Logger
	Settings      *setting.Manager
	Conversation  ConversationStore
	Users         ContactStore
	Statuses      StatusStore
	SLA           SLAPolicyStore
	AI            AIProviderResolver
	Media         MediaStore
	Webhook       *webhook.Manager
	QueueSize     int
	EncryptionKey string
	I18n          *i18n.I18n
	DialControl   ssrf.Control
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
		q:             q,
		lo:            opts.Lo,
		db:            opts.DB,
		settings:      opts.Settings,
		convo:         opts.Conversation,
		users:         opts.Users,
		statuses:      opts.Statuses,
		sla:           opts.SLA,
		ai:            opts.AI,
		media:         opts.Media,
		jobs:          make(chan string, queueSize),
		seen:          map[string]time.Time{},
		encryptionKey: opts.EncryptionKey,
		i18n:          opts.I18n,
		dialControl:   opts.DialControl,
	}

	if opts.Webhook != nil {
		opts.Webhook.Subscribe(m.HandleEvent)
	}
	return m, nil
}

const (
	configCacheTTL = 5 * time.Second
	reconcileTick  = 10 * time.Second
)

// snapshot returns every instance's config, cached briefly so a burst of
// events does not read the integrations table for each one.
func (m *Manager) snapshot() ([]Config, error) {
	m.cfgMu.Lock()
	defer m.cfgMu.Unlock()
	if time.Since(m.cfgAt) < configCacheTTL {
		return m.cfgs, nil
	}
	cfgs, err := m.loadIntegrations()
	if err != nil {
		return nil, err
	}
	m.cfgs = cfgs
	m.cfgAt = time.Now()
	enabled := false
	for _, cfg := range cfgs {
		if cfg.Enabled {
			enabled = true
			break
		}
	}
	m.enabled.Store(enabled)
	return cfgs, nil
}

// Run starts the per-instance reconciliation loop and the event worker.
func (m *Manager) Run(ctx context.Context) {
	go m.eventWorker(ctx)

	nextRun := map[int]time.Time{}
	ticker := time.NewTicker(reconcileTick)
	defer ticker.Stop()
	now := time.Now()
	for {
		cfgs, err := m.snapshot()
		if err != nil {
			m.lo.Error("error loading integrations", "error", err)
		} else {
			m.reconcileDue(ctx, cfgs, nextRun, now)
		}

		select {
		case <-ctx.Done():
			return
		case now = <-ticker.C:
		}
	}
}

// reconcileDue runs the instances whose own sync interval elapsed and drops
// instances that no longer exist from the schedule.
func (m *Manager) reconcileDue(ctx context.Context, cfgs []Config, nextRun map[int]time.Time, now time.Time) {
	live := make(map[int]bool, len(cfgs))
	enabled := false
	for _, cfg := range cfgs {
		live[cfg.ID] = true
		if !cfg.Enabled {
			continue
		}
		enabled = true
		if due, ok := nextRun[cfg.ID]; ok && now.Before(due) {
			continue
		}
		m.reconcile(ctx, cfg)
		nextRun[cfg.ID] = now.Add(cfg.SyncInterval)
	}
	for id := range nextRun {
		if !live[id] {
			delete(nextRun, id)
		}
	}
	m.enabled.Store(enabled)
}

// HandleEvent enqueues conversations touched by a webhook event so the sync
// runs within seconds instead of waiting for the next reconciliation cycle.
func (m *Manager) HandleEvent(event wmodels.WebhookEvent, data any) {
	switch event {
	case wmodels.EventConversationCreated,
		wmodels.EventConversationTagsChanged,
		wmodels.EventConversationStatusChanged,
		wmodels.EventMessageCreated,
		wmodels.EventMessageUpdated:
	default:
		return
	}

	uuid := eventConversationUUID(data)
	if uuid == "" {
		return
	}

	if _, err := m.snapshot(); err != nil {
		return
	}
	if !m.enabled.Load() {
		return
	}

	// Coalesce bursts of the same event without dropping a later status
	// update for the same conversation.
	dedupeKey := string(event) + ":" + uuid
	m.seenMu.Lock()
	if last, ok := m.seen[dedupeKey]; ok && time.Since(last) < eventDedupeWindow {
		m.seenMu.Unlock()
		return
	}
	m.seen[dedupeKey] = time.Now()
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
			cfgs, err := m.snapshot()
			if err != nil {
				continue
			}
			for _, cfg := range cfgs {
				if !cfg.Enabled {
					continue
				}
				m.syncConversation(ctx, cfg, uuid)
			}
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

// gitlabIssueLockKey is the per-issue key for GitLab work.
func gitlabIssueLockKey(project string, iid int) string {
	return "gitlab:" + project + "#" + strconv.Itoa(iid)
}

// githubIssueLockKey is the per-issue key for GitHub work.
func githubIssueLockKey(repo string, number int) string {
	return "github:" + repo + "#" + strconv.Itoa(number)
}

// conversationLockKey is the per-conversation key for outbound sync work.
func conversationLockKey(uuid string) string {
	return "conversation:" + uuid
}

// importClaimLease is how long an import claim counts as live. A claim older
// than this is assumed to belong to a crashed process and may be taken over.
const importClaimLease = 15 * time.Minute

// newClaimToken returns a random token identifying one import attempt.
func newClaimToken() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// claimRecoverable reports whether a pending GitHub import claim may be taken
// over: the row must not be linked to a conversation, must carry a claim token
// (baseline rows have none) and must be older than the lease.
func claimRecoverable(conversationUUID, claimToken string, claimedAt null.Time, now time.Time, lease time.Duration) bool {
	if conversationUUID != "" {
		return false
	}
	return claimLeaseExpired(claimToken, claimedAt, now, lease)
}

// claimLeaseExpired reports whether a pending claim is old enough to be taken
// over by another worker.
func claimLeaseExpired(claimToken string, claimedAt null.Time, now time.Time, lease time.Duration) bool {
	if claimToken == "" {
		return false
	}
	if !claimedAt.Valid {
		return true
	}
	return now.Sub(claimedAt.Time) >= lease
}

// InvalidateConfigCache drops the cached settings so the next read picks up
// changes saved through the admin UI immediately.
func (m *Manager) InvalidateConfigCache() {
	m.cfgMu.Lock()
	m.cfgAt = time.Time{}
	m.cfgs = nil
	m.enabled.Store(false)
	m.cfgMu.Unlock()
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

// mergeCustomAttributes updates only the given keys, rereading the
// conversation so a long-running sync cannot overwrite concurrent edits.
func (m *Manager) mergeCustomAttributes(conv cmodels.Conversation, values map[string]any) error {
	latest, err := m.convo.GetConversation(0, conv.UUID, "")
	if err != nil {
		return err
	}
	attrs := conversationCustomAttributes(latest)
	for k, v := range values {
		attrs[k] = v
	}
	return m.convo.UpdateConversationCustomAttributes(latest.UUID, attrs)
}

// isGitHubSourced reports whether a conversation was imported from GitHub and
// therefore must not create a GitLab issue.
func isGitHubSourced(attrs map[string]any) bool {
	source, _ := attrs["source"].(string)
	if source == "github" {
		return true
	}
	for _, url := range githubIssueAttrs(attrs) {
		if url != "" {
			return true
		}
	}
	return false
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

func issueBrand(brand string) string {
	brand = strings.TrimSpace(brand)
	if brand != "" {
		return brand
	}
	return "LibreDesk"
}

var knownMarkerBrands sync.Map

func rememberMarkerBrand(brand string) {
	knownMarkerBrands.Store(markerBrand(brand), struct{}{})
}

func isKnownMarkerBrand(name string) bool {
	if name == "libredesk" {
		return true
	}
	_, ok := knownMarkerBrands.Load(name)
	return ok
}

func markerBrand(brand string) string {
	brand = strings.NewReplacer("<", "", ">", "", "\r", " ", "\n", " ").Replace(strings.TrimSpace(brand))
	for strings.Contains(brand, "--") {
		brand = strings.ReplaceAll(brand, "--", "-")
	}
	brand = strings.Trim(strings.TrimSpace(brand), "-:")
	if brand == "" {
		return "libredesk"
	}
	return brand
}

func autoMarkerFor(brand string) string {
	return "<!-- " + markerBrand(brand) + ":auto -->"
}

func leadingMarker(text string) string {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "<!--") {
		return ""
	}
	line, _, _ := strings.Cut(text, "\n")
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "<!--") || !strings.HasSuffix(line, "-->") {
		return ""
	}
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(line, "<!--"), "-->"))
}

func hasAutoMarker(text, brand string) bool {
	if strings.Contains(text, autoMarkerFor(brand)) || strings.Contains(text, autoMarker) {
		return true
	}
	marker := leadingMarker(text)
	if !strings.HasSuffix(marker, ":auto") {
		return false
	}
	return isKnownMarkerBrand(strings.TrimSuffix(marker, ":auto"))
}

func conversationMarkerPrefix(brand string) string {
	return "<!-- " + markerBrand(brand) + "-conversation:"
}

func conversationMarker(brand, conversationUUID string) string {
	return conversationMarkerPrefix(brand) + conversationUUID + " -->"
}

func hasAnyConversationMarker(text, brand string) bool {
	if strings.Contains(text, conversationMarkerPrefix(brand)) || strings.Contains(text, "<!-- libredesk-conversation:") {
		return true
	}
	marker := leadingMarker(text)
	idx := strings.LastIndex(marker, "-conversation:")
	if idx <= 0 || idx+len("-conversation:") >= len(marker) {
		return false
	}
	return isKnownMarkerBrand(marker[:idx])
}

func hasConversationMarker(text, conversationUUID, brand string) bool {
	if strings.Contains(text, conversationMarker(brand, conversationUUID)) ||
		strings.Contains(text, "<!-- libredesk-conversation:"+conversationUUID+" -->") {
		return true
	}
	suffix := "-conversation:" + conversationUUID
	marker := leadingMarker(text)
	if !strings.HasSuffix(marker, suffix) {
		return false
	}
	return isKnownMarkerBrand(strings.TrimSuffix(marker, suffix))
}

// Scion rejects titles over 256 bytes; GitLab caps titles at 255 characters.
const (
	maxIssueTitleBytes = 255
	maxIssueBrandBytes = 64
)

func issueTitle(brand string, conv cmodels.Conversation, subject string) string {
	brand = truncateTitlePart(stringutil.SanitizeUTF8(issueBrand(brand)), maxIssueBrandBytes)
	subject = stringutil.SanitizeUTF8(subject)
	prefix := fmt.Sprintf("[%s #%s] ", brand, reference(conv))
	title := prefix + subject
	if len(title) <= maxIssueTitleBytes {
		return title
	}
	if len(prefix) >= maxIssueTitleBytes {
		return stringutil.TruncateUTF8(title, maxIssueTitleBytes)
	}
	return prefix + truncateTitlePart(subject, maxIssueTitleBytes-len(prefix))
}

func truncateTitlePart(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	const ellipsis = "…"
	if maxBytes <= len(ellipsis) {
		return stringutil.TruncateUTF8(s, maxBytes)
	}
	return stringutil.TruncateUTF8(s, maxBytes-len(ellipsis)) + ellipsis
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

// addGitLabIssueToAttrs records an outbound issue URL by project while keeping
// the single-value keys for older readers.
func (m *Manager) addGitLabIssueToAttrs(conv cmodels.Conversation, project, url string) {
	attrs := conversationCustomAttributes(conv)
	issues := gitLabIssueAttrs(attrs)
	issues[project] = url
	attrs["gitlab_issues"] = issues
	if current, _ := attrs["gitlab_project"].(string); current == "" {
		attrs["gitlab_project"] = project
		attrs["gitlab_issue"] = url
	}
	setLinkedIssueAttr(attrs, m.linkedIssueAttrKey(), url)
	if err := m.convo.UpdateConversationCustomAttributes(conv.UUID, attrs); err != nil {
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
