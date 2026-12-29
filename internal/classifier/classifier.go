// Package classifier classifies conversations with an AI assistant and routes
// them to a team, an SLA policy, a priority and a set of tags. Classification is
// triggered from automation rules through the ai_classify action.
package classifier

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/abhinavxd/libredesk/internal/ai"
	amodels "github.com/abhinavxd/libredesk/internal/aiagent/models"
	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/dbutil"
	mmodels "github.com/abhinavxd/libredesk/internal/media/models"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/jmoiron/sqlx"
	"github.com/zerodha/logf"
)

const (
	// defaultWorkers is the number of classifications that may run at once.
	defaultWorkers = 4

	// classifyDelay gives the inbound message time to be committed before the
	// conversation content is read.
	classifyDelay = 2 * time.Second

	// maxRetries bounds how often a classification is retried when the
	// conversation has no readable content yet or the model call fails.
	maxRetries = 2

	// defaultMaxQueue bounds the number of queued classifications. Enqueue
	// dedupes by conversation, so the queue only grows with distinct
	// conversations; a full queue drops the new job with a warning instead of
	// blocking the automation worker.
	defaultMaxQueue = 1024

	// classifyMessageLimit is how many recent messages are read as input.
	classifyMessageLimit = 20

	// maxClassificationImages bounds the image parts sent to the vision model.
	maxClassificationImages = 3

	// maxClassificationContent caps the conversation text sent to the model.
	maxClassificationContent = 8000

	// Custom attributes recording the outcome of a classification.
	attrConfidence         = "ai_confidence"
	attrReason             = "ai_reason"
	attrClassifiedAt       = "ai_classified_at"
	attrAssistantID        = "ai_assistant_id"
	attrAttemptedAt        = "ai_classification_attempted_at"
	attrAttemptedMessageID = "ai_attempted_message_id"
)

// ErrNoAssistant is returned when a manual reclassification cannot tell which
// classification assistant to use.
var ErrNoAssistant = errors.New("no classification assistant configured")

// errRetry marks a failure worth retrying, such as empty content or a
// malformed model answer.
var errRetry = errors.New("classification retry")

var (
	//go:embed queries.sql
	efs embed.FS
)

type queries struct {
	EnsureTag   *sqlx.Stmt `query:"ensure-tag"`
	Teams       *sqlx.Stmt `query:"all-teams"`
	SLAPolicies *sqlx.Stmt `query:"all-sla-policies"`
	Priorities  *sqlx.Stmt `query:"all-priorities"`
	TagNames    *sqlx.Stmt `query:"tag-names"`
	Agents      *sqlx.Stmt `query:"routing-agents"`
}

// ConversationStore is the subset of the conversation manager the classifier needs.
type ConversationStore interface {
	GetConversation(id int, uuid, refNum string) (cmodels.Conversation, error)
	GetAllConversationMessages(conversationUUID string, private *bool, msgTypes []string, limit int) ([]cmodels.Message, error)
	SendPrivateNote(media []mmodels.Media, senderID int, conversationUUID, content string, mentions []cmodels.MentionInput) (cmodels.Message, error)
	SetConversationTags(uuid string, action string, tagNames []string, actor umodels.User) error
	UpdateConversationCustomAttributes(uuid string, customAttributes map[string]any) error
	UpdateConversationTeamAssignee(uuid string, teamID int, actor umodels.User) error
	UpdateConversationUserAssignee(uuid string, assigneeID int, actor umodels.User) error
	UpdateConversationPriority(uuid string, priorityID int, priority string, actor umodels.User) error
	ApplySLA(conversation cmodels.Conversation, policyID int, actor umodels.User) error
}

// MediaStore reads raw attachment bytes for multimodal classification.
type MediaStore interface {
	GetBlob(name string) ([]byte, error)
}

// AssistantStore loads classification assistants.
type AssistantStore interface {
	GetAssistant(id int) (amodels.Assistant, error)
	GetAssistants() ([]amodels.Assistant, error)
}

// UserStore resolves the system user, which acts as the author of the changes.
type UserStore interface {
	GetSystemUser() (umodels.User, error)
}

// IssueSync pushes conversation routing to the linked GitLab/GitHub issue.
type IssueSync interface {
	PushConversationLabels(conversationUUID string) error
}

// job is one queued classification.
type job struct {
	conversationUUID string
	assistantID      int
	force            bool
	afterHandoff     bool
	attempt          int
}

// Manager classifies conversations and applies the routing of the matched category.
type Manager struct {
	q          queries
	lo         *logf.Logger
	ai         *ai.Manager
	convo      ConversationStore
	assistants AssistantStore
	users      UserStore
	issues     IssueSync
	media      MediaStore

	mu       sync.Mutex
	queue    []job
	pending  map[string]bool
	requeue  map[string]job
	notify   chan struct{}
	workers  int
	maxQueue int
}

// Opts contains options for initializing the Manager.
type Opts struct {
	DB           *sqlx.DB
	Lo           *logf.Logger
	AI           *ai.Manager
	Conversation ConversationStore
	Assistants   AssistantStore
	Users        UserStore
	Issues       IssueSync
	Media        MediaStore
	WorkerCount  int
}

// New creates and returns a new instance of the Manager.
func New(opts Opts) (*Manager, error) {
	var q queries
	if err := dbutil.ScanSQLFile("queries.sql", &q, opts.DB, efs); err != nil {
		return nil, err
	}

	workers := opts.WorkerCount
	if workers <= 0 {
		workers = defaultWorkers
	}

	return &Manager{
		q:          q,
		lo:         opts.Lo,
		ai:         opts.AI,
		convo:      opts.Conversation,
		assistants: opts.Assistants,
		users:      opts.Users,
		issues:     opts.Issues,
		media:      opts.Media,
		pending:    map[string]bool{},
		requeue:    map[string]job{},
		notify:     make(chan struct{}, 1),
		workers:    workers,
		maxQueue:   defaultMaxQueue,
	}, nil
}

// Run starts the classification workers and blocks until the context is done.
func (m *Manager) Run(ctx context.Context) {
	var wg sync.WaitGroup
	for range m.workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				j, ok := m.next(ctx)
				if !ok {
					return
				}
				m.process(ctx, j)
			}
		}()
	}
	wg.Wait()
}

// Enqueue schedules a conversation for classification. Enqueues are deduped by
// conversation; a forced reclassification of a conversation that is already
// queued or running is remembered and runs once the current job finishes.
// When the bounded queue is full the new job is dropped with a warning, so a
// trigger burst can never block the caller or exhaust memory.
func (m *Manager) Enqueue(conversationUUID string, assistantID int, force bool) error {
	return m.enqueue(job{
		conversationUUID: conversationUUID,
		assistantID:      assistantID,
		force:            force,
	})
}

// EnqueueAfterHandoff schedules a classification that runs after a support
// assistant hands the conversation off. It bypasses the normal routing guards
// and may only assign human agents and teams.
func (m *Manager) EnqueueAfterHandoff(conversationUUID string, assistantID int) error {
	return m.enqueue(job{
		conversationUUID: conversationUUID,
		assistantID:      assistantID,
		force:            true,
		afterHandoff:     true,
	})
}

func (m *Manager) enqueue(next job) error {
	if next.conversationUUID == "" {
		return errors.New("empty conversation uuid")
	}
	if next.assistantID <= 0 {
		return fmt.Errorf("invalid assistant id %d", next.assistantID)
	}
	m.mu.Lock()
	if m.pending[next.conversationUUID] {
		if next.force {
			existing := m.requeue[next.conversationUUID]
			if existing.afterHandoff && !next.afterHandoff {
				m.mu.Unlock()
				return nil
			}
			if m.requeue == nil {
				m.requeue = map[string]job{}
			}
			m.requeue[next.conversationUUID] = next
		}
		m.mu.Unlock()
		return nil
	}
	if len(m.queue) >= m.queueLimit() {
		m.mu.Unlock()
		m.lo.Warn("classification queue is full, dropping job",
			"conversation_uuid", next.conversationUUID,
			"assistant_id", next.assistantID,
			"queue_size", m.queueLimit())
		return nil
	}
	m.pending[next.conversationUUID] = true
	m.queue = append(m.queue, next)
	m.mu.Unlock()

	m.signal()
	return nil
}

// queueLimit returns the configured queue bound, falling back to the default.
func (m *Manager) queueLimit() int {
	if m.maxQueue <= 0 {
		return defaultMaxQueue
	}
	return m.maxQueue
}

// next blocks until a job is available or the context is done.
func (m *Manager) next(ctx context.Context) (job, bool) {
	for {
		if j, ok := m.pop(); ok {
			return j, true
		}
		select {
		case <-ctx.Done():
			return job{}, false
		case <-m.notify:
		}
	}
}

// pop removes and returns the oldest queued job.
func (m *Manager) pop() (job, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.queue) == 0 {
		return job{}, false
	}
	j := m.queue[0]
	m.queue = m.queue[1:]
	return j, true
}

// signal wakes one waiting worker.
func (m *Manager) signal() {
	select {
	case m.notify <- struct{}{}:
	default:
	}
}

// process runs one job, retrying transient failures with a backoff.
func (m *Manager) process(ctx context.Context, j job) {
	defer m.finish(j)

	if !sleep(ctx, classifyDelay) {
		return
	}

	for {
		err := m.classify(ctx, j)
		if err == nil {
			return
		}
		if !errors.Is(err, errRetry) {
			m.lo.Error("error classifying conversation", "conversation_uuid", j.conversationUUID, "error", err)
			return
		}
		if j.attempt >= maxRetries {
			m.lo.Warn("giving up on classification", "conversation_uuid", j.conversationUUID, "attempts", j.attempt+1, "error", err)
			return
		}
		j.attempt++
		if !sleep(ctx, retryDelay(j.attempt)) {
			return
		}
	}
}

// finish drops the conversation's in-flight marker, or queues the forced
// reclassification requested while the job was running.
func (m *Manager) finish(j job) {
	m.mu.Lock()
	if next, ok := m.requeue[j.conversationUUID]; ok {
		delete(m.requeue, j.conversationUUID)
		if len(m.queue) < m.queueLimit() {
			m.queue = append(m.queue, next)
			m.mu.Unlock()
			m.signal()
			return
		}
		delete(m.pending, j.conversationUUID)
		m.mu.Unlock()
		m.lo.Warn("classification queue is full, dropping requeued job", "conversation_uuid", j.conversationUUID)
		return
	}
	delete(m.pending, j.conversationUUID)
	m.mu.Unlock()
}

// retryDelay returns the wait before the given retry attempt.
func retryDelay(attempt int) time.Duration {
	if attempt <= 1 {
		return 3 * time.Second
	}
	return 10 * time.Second
}

// sleep waits for d, returning false when the context is done first.
func sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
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

// ensureTags creates missing tags so conversations can be tagged with them.
//
// The names are never user input: they come from a classification category or
// the assistant's marker tag, both configurable only by holders of ai:manage
// (and automations:manage for the rule wiring). Tagging the conversation is
// gated by conversations:update_tags for automation actions and by the manual
// classify endpoint's permission set, so auto-creating these preconfigured tags
// does not cross the separate tags:manage boundary.
func (m *Manager) ensureTags(names []string) error {
	for _, name := range names {
		if strings.TrimSpace(name) == "" {
			continue
		}
		if _, err := m.q.EnsureTag.Exec(name); err != nil {
			return err
		}
	}
	return nil
}

// boolPtr returns a pointer to the given bool.
func boolPtr(v bool) *bool {
	return &v
}
