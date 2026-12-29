package classifier

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/abhinavxd/libredesk/internal/ai"
	amodels "github.com/abhinavxd/libredesk/internal/aiagent/models"
	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	statusmodels "github.com/abhinavxd/libredesk/internal/conversation/status/models"
	mmodels "github.com/abhinavxd/libredesk/internal/media/models"
	"github.com/abhinavxd/libredesk/internal/testutil"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
	"github.com/volatiletech/null/v9"
	"github.com/zerodha/logf"
)

type mutableAssistantStore struct {
	AssistantStore
	assistant amodels.Assistant
}

func (s *mutableAssistantStore) GetAssistant(int) (amodels.Assistant, error) {
	return s.assistant, nil
}

type guardMessagesStore struct {
	guardConversationStore
	messages []cmodels.Message
}

func (s *guardMessagesStore) GetAllConversationMessages(string, *bool, []string, int) ([]cmodels.Message, error) {
	s.messagesRead = true
	return s.messages, nil
}

type classifierLLMServer struct {
	mu        sync.Mutex
	prompts   []string
	response  string
	onRequest func()
}

func (s *classifierLLMServer) start(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decoding completion request: %v", err)
		}
		var prompt string
		for _, msg := range body.Messages {
			if msg.Role == "system" {
				prompt = msg.Content
			}
		}
		s.mu.Lock()
		s.prompts = append(s.prompts, prompt)
		response := s.response
		onRequest := s.onRequest
		s.mu.Unlock()
		if onRequest != nil {
			onRequest()
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"content": response}}},
		})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func (s *classifierLLMServer) promptCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.prompts)
}

func (s *classifierLLMServer) lastPrompt() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.prompts) == 0 {
		return ""
	}
	return s.prompts[len(s.prompts)-1]
}

type afterHandoffConversationStore struct {
	ConversationStore
	mu              sync.Mutex
	conv            cmodels.Conversation
	messages        []cmodels.Message
	teamAssigneeIDs []int
	userAssigneeIDs []int
	notes           []string
}

func (s *afterHandoffConversationStore) GetConversation(int, string, string) (cmodels.Conversation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conv, nil
}

func (s *afterHandoffConversationStore) GetAllConversationMessages(string, *bool, []string, int) ([]cmodels.Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.messages), nil
}

func (s *afterHandoffConversationStore) UpdateConversationTeamAssignee(_ string, teamID int, _ umodels.User) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.teamAssigneeIDs = append(s.teamAssigneeIDs, teamID)
	s.conv.AssignedTeamID = null.IntFrom(teamID)
	return nil
}

func (s *afterHandoffConversationStore) UpdateConversationUserAssignee(_ string, assigneeID int, _ umodels.User) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.userAssigneeIDs = append(s.userAssigneeIDs, assigneeID)
	s.conv.AssignedUserID = null.IntFrom(assigneeID)
	return nil
}

func (s *afterHandoffConversationStore) UpdateConversationPriority(string, int, string, umodels.User) error {
	return nil
}

func (s *afterHandoffConversationStore) ApplySLA(cmodels.Conversation, int, umodels.User) error {
	return nil
}

func (s *afterHandoffConversationStore) SetConversationTags(string, string, []string, umodels.User) error {
	return nil
}

func (s *afterHandoffConversationStore) UpdateConversationCustomAttributes(_ string, attrs map[string]any) error {
	raw, err := json.Marshal(attrs)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.conv.CustomAttributes = raw
	return nil
}

func (s *afterHandoffConversationStore) SendPrivateNote(_ []mmodels.Media, _ int, _ string, content string, _ []cmodels.MentionInput) (cmodels.Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.notes = append(s.notes, content)
	return cmodels.Message{}, nil
}

func (s *afterHandoffConversationStore) setAssignedUser(userID int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.conv.AssignedUserID = null.IntFrom(userID)
}

func (s *afterHandoffConversationStore) teamAssignments() []int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.teamAssigneeIDs)
}

func (s *afterHandoffConversationStore) userAssignments() []int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.userAssigneeIDs)
}

func (s *afterHandoffConversationStore) notesSnapshot() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.notes)
}

type classifierTestEnv struct {
	m              *Manager
	db             *sqlx.DB
	store          *afterHandoffConversationStore
	assistants     *mutableAssistantStore
	llm            *classifierLLMServer
	humanAgentID   int
	supportUserID  int
	billingTeamID  int
	fallbackTeamID int
}

func newClassifierTestEnv(t *testing.T, name string) *classifierTestEnv {
	t.Helper()
	db := testutil.NewDB(t, name)
	lo := logf.New(logf.Opts{Level: logf.FatalLevel})
	lang := testutil.NewI18n(t)
	llm := &classifierLLMServer{}
	srv := llm.start(t)
	db.MustExec(`UPDATE ai_providers SET config = jsonb_build_object('base_url', $1::text, 'model', 'test-model') WHERE type = 'completion'`, srv.URL)
	aiManager, err := ai.New(ai.Opts{Ctx: t.Context(), DB: db, Lo: &lo, I18n: lang})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(aiManager.Close)

	var humanAgentID, supportUserID, billingTeamID, fallbackTeamID int
	if err := db.Get(&humanAgentID, `INSERT INTO users (type, first_name, last_name, enabled, availability_status) VALUES ('agent', 'Human Agent', '', true, 'online') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&billingTeamID, `INSERT INTO teams (name, conversation_assignment_type) VALUES ('Billing', 'Manual') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&fallbackTeamID, `INSERT INTO teams (name, conversation_assignment_type) VALUES ('Support', 'Manual') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO team_members (team_id, user_id) VALUES ($1, $2)`, billingTeamID, humanAgentID); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&supportUserID, `INSERT INTO users (type, first_name, last_name, enabled) VALUES ('ai_assistant', 'Support Assistant', '', true) RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO ai_assistants (user_id, type, enabled) VALUES ($1, 'support', true)`, supportUserID); err != nil {
		t.Fatal(err)
	}

	store := &afterHandoffConversationStore{
		conv: cmodels.Conversation{
			UUID:             "conv-uuid",
			StatusCategory:   null.StringFrom(statusmodels.CategoryOpen),
			CustomAttributes: json.RawMessage(`{}`),
		},
		messages: []cmodels.Message{{ID: 10, Type: cmodels.MessageIncoming, TextContent: "I need help with my invoice"}},
	}
	assistants := &mutableAssistantStore{assistant: amodels.Assistant{
		ID:                  1,
		Type:                amodels.AssistantTypeClassification,
		Enabled:             true,
		MinConfidence:       0.6,
		LowConfidenceAction: amodels.LowConfidenceSkip,
	}}
	m, err := New(Opts{
		DB:           db,
		Lo:           &lo,
		AI:           aiManager,
		Conversation: store,
		Assistants:   assistants,
		Users:        systemUserStore{},
	})
	if err != nil {
		t.Fatal(err)
	}
	return &classifierTestEnv{
		m:              m,
		db:             db,
		store:          store,
		assistants:     assistants,
		llm:            llm,
		humanAgentID:   humanAgentID,
		supportUserID:  supportUserID,
		billingTeamID:  billingTeamID,
		fallbackTeamID: fallbackTeamID,
	}
}

func classifyJSON(teamID, assigneeID int, confidence float64) string {
	return fmt.Sprintf(`{"team_id": %d, "assignee_id": %d, "sla_policy_id": 0, "priority_id": 0, "tags": [], "confidence": %.2f, "reason": "test"}`, teamID, assigneeID, confidence)
}

func TestEnqueueAfterHandoff(t *testing.T) {
	m := &Manager{pending: map[string]bool{}, notify: make(chan struct{}, 1)}
	if err := m.EnqueueAfterHandoff("uuid-a", 7); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(m.queue) != 1 {
		t.Fatalf("expected 1 queued job, got %d", len(m.queue))
	}
	j := m.queue[0]
	if !j.force || !j.afterHandoff || j.assistantID != 7 || j.conversationUUID != "uuid-a" {
		t.Fatalf("unexpected job: %+v", j)
	}
	if err := m.EnqueueAfterHandoff("", 7); err == nil {
		t.Fatal("expected an error for an empty conversation uuid")
	}
	if err := m.EnqueueAfterHandoff("uuid-a", 0); err == nil {
		t.Fatal("expected an error for an invalid assistant id")
	}
}

func TestEnqueueAfterHandoffWhilePendingRequeues(t *testing.T) {
	m := &Manager{pending: map[string]bool{}, notify: make(chan struct{}, 1)}
	if err := m.Enqueue("uuid-a", 1, false); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := m.EnqueueAfterHandoff("uuid-a", 7); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(m.queue) != 1 {
		t.Fatalf("expected the running job to stay deduped, got %d jobs", len(m.queue))
	}

	j, _ := m.pop()
	m.finish(j)
	if !m.pending["uuid-a"] {
		t.Fatal("requeued conversation must stay pending")
	}
	if len(m.queue) != 1 || !m.queue[0].force || !m.queue[0].afterHandoff || m.queue[0].assistantID != 7 {
		t.Fatalf("expected the after-handoff job to be requeued, got %+v", m.queue)
	}
}

func TestEnqueueAfterHandoffKeepsPriorityOverForcedEnqueue(t *testing.T) {
	for _, tc := range []struct {
		name         string
		enqueueAfter bool
	}{
		{name: "after-handoff then forced", enqueueAfter: true},
		{name: "forced then after-handoff", enqueueAfter: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := newClassifierTestEnv(t, "classifier_after_handoff_priority_"+strings.ReplaceAll(tc.name, " ", "_"))
			uuid := env.store.conv.UUID
			if err := env.m.Enqueue(uuid, 1, false); err != nil {
				t.Fatalf("enqueue running job: %v", err)
			}
			if tc.enqueueAfter {
				if err := env.m.EnqueueAfterHandoff(uuid, 1); err != nil {
					t.Fatalf("enqueue after-handoff: %v", err)
				}
				if err := env.m.Enqueue(uuid, 1, true); err != nil {
					t.Fatalf("enqueue forced job: %v", err)
				}
			} else {
				if err := env.m.Enqueue(uuid, 1, true); err != nil {
					t.Fatalf("enqueue forced job: %v", err)
				}
				if err := env.m.EnqueueAfterHandoff(uuid, 1); err != nil {
					t.Fatalf("enqueue after-handoff: %v", err)
				}
			}

			running, ok := env.m.pop()
			if !ok {
				t.Fatal("expected the running job")
			}
			env.m.finish(running)
			if len(env.m.queue) != 1 || !env.m.queue[0].force || !env.m.queue[0].afterHandoff {
				t.Fatalf("requeued jobs = %+v, want one after-handoff job", env.m.queue)
			}

			next, ok := env.m.pop()
			if !ok || !next.afterHandoff {
				t.Fatalf("popped job = %+v ok=%v, want after-handoff", next, ok)
			}
			env.llm.response = classifyJSON(env.billingTeamID, env.supportUserID, 0.95)
			if err := env.m.classify(context.Background(), next); err != nil {
				t.Fatalf("classify: %v", err)
			}
			if teams := env.store.teamAssignments(); len(teams) != 1 || teams[0] != env.billingTeamID {
				t.Fatalf("team assignments = %v, want [%d]", teams, env.billingTeamID)
			}
			if users := env.store.userAssignments(); len(users) != 0 {
				t.Fatalf("user assignments = %v, want support assistant dropped", users)
			}
		})
	}
}

func TestClassifyAfterHandoffBypassesGuards(t *testing.T) {
	lo := logf.New(logf.Opts{Level: logf.FatalLevel})
	cases := []struct {
		name          string
		teamID        null.Int
		attrs         json.RawMessage
		readsMessages bool
	}{
		{name: "already classified", attrs: json.RawMessage(`{"ai_classified_at":"2026-01-01T00:00:00Z"}`)},
		{name: "existing team", teamID: null.IntFrom(3)},
		{name: "attempted message", attrs: json.RawMessage(`{"ai_attempted_message_id":10}`), readsMessages: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			afterStore := &guardMessagesStore{guardConversationStore: guardConversationStore{conv: cmodels.Conversation{
				UUID:             "conv-uuid",
				AssignedTeamID:   tc.teamID,
				CustomAttributes: tc.attrs,
			}}}
			m := &Manager{
				lo:         &lo,
				convo:      afterStore,
				assistants: fixedAssistantStore{assistant: amodels.Assistant{ID: 1, Type: amodels.AssistantTypeClassification, Enabled: true}},
			}
			err := m.classify(context.Background(), job{conversationUUID: "conv-uuid", assistantID: 1, afterHandoff: true})
			if !errors.Is(err, errRetry) || !afterStore.messagesRead {
				t.Fatalf("after-handoff job was skipped: err=%v messagesRead=%v", err, afterStore.messagesRead)
			}

			normalStore := &guardMessagesStore{
				guardConversationStore: guardConversationStore{conv: cmodels.Conversation{
					UUID:             "conv-uuid",
					AssignedTeamID:   tc.teamID,
					CustomAttributes: tc.attrs,
				}},
				messages: []cmodels.Message{{ID: 10, Type: cmodels.MessageIncoming, TextContent: "hello"}},
			}
			m = &Manager{
				lo:         &lo,
				convo:      normalStore,
				assistants: fixedAssistantStore{assistant: amodels.Assistant{ID: 1, Type: amodels.AssistantTypeClassification, Enabled: true}},
			}
			if err := m.classify(context.Background(), job{conversationUUID: "conv-uuid", assistantID: 1}); err != nil {
				t.Fatalf("normal job: %v", err)
			}
			if normalStore.messagesRead != tc.readsMessages {
				t.Fatalf("normal job messagesRead = %v, want %v", normalStore.messagesRead, tc.readsMessages)
			}
		})
	}
}

func TestClassifyAfterHandoffExcludesSupportAssistants(t *testing.T) {
	env := newClassifierTestEnv(t, "classifier_after_handoff_humans")
	env.llm.response = classifyJSON(env.billingTeamID, env.supportUserID, 0.95)

	if err := env.m.classify(context.Background(), job{conversationUUID: env.store.conv.UUID, assistantID: 1, afterHandoff: true}); err != nil {
		t.Fatalf("classify: %v", err)
	}
	prompt := env.llm.lastPrompt()
	if strings.Contains(prompt, "Support Assistant") || strings.Contains(prompt, "Support AI assistants:") {
		t.Fatalf("after-handoff prompt offered a support assistant:\n%s", prompt)
	}
	if !strings.Contains(prompt, "Human Agent") || !strings.Contains(prompt, "Do not assign the conversation to an AI assistant after a handoff") {
		t.Fatalf("after-handoff prompt is missing human-only instructions:\n%s", prompt)
	}
	if teams := env.store.teamAssignments(); len(teams) != 1 || teams[0] != env.billingTeamID {
		t.Fatalf("team assignments = %v, want [%d]", teams, env.billingTeamID)
	}
	if users := env.store.userAssignments(); len(users) != 0 {
		t.Fatalf("user assignments = %v, want support assistant dropped", users)
	}
}

func TestClassifyAfterHandoffAssignsHumanAgent(t *testing.T) {
	env := newClassifierTestEnv(t, "classifier_after_handoff_assign_human")
	env.llm.response = classifyJSON(env.billingTeamID, env.humanAgentID, 0.95)

	if err := env.m.classify(context.Background(), job{conversationUUID: env.store.conv.UUID, assistantID: 1, afterHandoff: true}); err != nil {
		t.Fatalf("classify: %v", err)
	}
	if teams := env.store.teamAssignments(); len(teams) != 1 || teams[0] != env.billingTeamID {
		t.Fatalf("team assignments = %v, want [%d]", teams, env.billingTeamID)
	}
	if users := env.store.userAssignments(); len(users) != 1 || users[0] != env.humanAgentID {
		t.Fatalf("user assignments = %v, want [%d]", users, env.humanAgentID)
	}
	notes := env.store.notesSnapshot()
	if len(notes) != 1 || !strings.Contains(notes[0], "客服 Human Agent") {
		t.Fatalf("notes = %v, want the human agent recorded", notes)
	}
}

func TestClassifyStillAllowsSupportAssistantOutsideHandoff(t *testing.T) {
	env := newClassifierTestEnv(t, "classifier_normal_support_assistant")
	env.llm.response = classifyJSON(env.billingTeamID, env.supportUserID, 0.95)

	if err := env.m.classify(context.Background(), job{conversationUUID: env.store.conv.UUID, assistantID: 1}); err != nil {
		t.Fatalf("classify: %v", err)
	}
	prompt := env.llm.lastPrompt()
	if !strings.Contains(prompt, "Support AI assistants:") || !strings.Contains(prompt, "Support Assistant") {
		t.Fatalf("normal prompt is missing the support assistant:\n%s", prompt)
	}
	if users := env.store.userAssignments(); len(users) != 1 || users[0] != env.supportUserID {
		t.Fatalf("user assignments = %v, want support assistant %d", users, env.supportUserID)
	}
}

func TestClassifyAfterHandoffLowConfidence(t *testing.T) {
	t.Run("skip keeps fallback team", func(t *testing.T) {
		env := newClassifierTestEnv(t, "classifier_after_handoff_low_skip")
		env.store.conv.AssignedTeamID = null.IntFrom(env.fallbackTeamID)
		env.llm.response = classifyJSON(env.billingTeamID, env.humanAgentID, 0.2)

		if err := env.m.classify(context.Background(), job{conversationUUID: env.store.conv.UUID, assistantID: 1, afterHandoff: true}); err != nil {
			t.Fatalf("classify: %v", err)
		}
		if teams := env.store.teamAssignments(); len(teams) != 0 {
			t.Fatalf("team assignments = %v, want none", teams)
		}
		if users := env.store.userAssignments(); len(users) != 0 {
			t.Fatalf("user assignments = %v, want none", users)
		}
	})

	t.Run("fallback moves to classifier fallback team", func(t *testing.T) {
		env := newClassifierTestEnv(t, "classifier_after_handoff_low_fallback")
		env.assistants.assistant.LowConfidenceAction = amodels.LowConfidenceFallback
		env.assistants.assistant.FallbackTeamID = null.IntFrom(env.fallbackTeamID)
		env.store.conv.AssignedTeamID = null.IntFrom(env.billingTeamID)
		env.llm.response = classifyJSON(env.billingTeamID, env.humanAgentID, 0.2)

		if err := env.m.classify(context.Background(), job{conversationUUID: env.store.conv.UUID, assistantID: 1, afterHandoff: true}); err != nil {
			t.Fatalf("classify: %v", err)
		}
		if teams := env.store.teamAssignments(); len(teams) != 1 || teams[0] != env.fallbackTeamID {
			t.Fatalf("team assignments = %v, want [%d]", teams, env.fallbackTeamID)
		}
		if users := env.store.userAssignments(); len(users) != 0 {
			t.Fatalf("user assignments = %v, want none", users)
		}
	})
}

func TestClassifyAfterHandoffKeepsFallbackWhenAssistantDisabled(t *testing.T) {
	env := newClassifierTestEnv(t, "classifier_after_handoff_disabled")
	env.assistants.assistant.Enabled = false
	env.store.conv.AssignedTeamID = null.IntFrom(env.fallbackTeamID)
	env.llm.response = classifyJSON(env.billingTeamID, env.humanAgentID, 0.95)

	if err := env.m.classify(context.Background(), job{conversationUUID: env.store.conv.UUID, assistantID: 1, afterHandoff: true}); err != nil {
		t.Fatalf("classify: %v", err)
	}
	if env.llm.promptCount() != 0 {
		t.Fatalf("model calls = %d, want none", env.llm.promptCount())
	}
	if teams := env.store.teamAssignments(); len(teams) != 0 {
		t.Fatalf("team assignments = %v, want none", teams)
	}
	if users := env.store.userAssignments(); len(users) != 0 {
		t.Fatalf("user assignments = %v, want none", users)
	}
	if env.store.conv.AssignedTeamID.Int != env.fallbackTeamID {
		t.Fatalf("assigned team = %+v, want fallback team %d", env.store.conv.AssignedTeamID, env.fallbackTeamID)
	}
}

func TestClassifyAfterHandoffKeepsFallbackWhenAssistantTypeChanged(t *testing.T) {
	env := newClassifierTestEnv(t, "classifier_after_handoff_type_changed")
	env.assistants.assistant.Type = amodels.AssistantTypeSupport
	env.store.conv.AssignedTeamID = null.IntFrom(env.fallbackTeamID)
	env.llm.response = classifyJSON(env.billingTeamID, env.humanAgentID, 0.95)

	err := env.m.classify(context.Background(), job{conversationUUID: env.store.conv.UUID, assistantID: 1, afterHandoff: true})
	if err == nil || !strings.Contains(err.Error(), "not a classification assistant") {
		t.Fatalf("classify error = %v, want not a classification assistant", err)
	}
	if env.llm.promptCount() != 0 {
		t.Fatalf("model calls = %d, want none", env.llm.promptCount())
	}
	if teams := env.store.teamAssignments(); len(teams) != 0 {
		t.Fatalf("team assignments = %v, want none", teams)
	}
	if users := env.store.userAssignments(); len(users) != 0 {
		t.Fatalf("user assignments = %v, want none", users)
	}
	if env.store.conv.AssignedTeamID.Int != env.fallbackTeamID {
		t.Fatalf("assigned team = %+v, want fallback team %d", env.store.conv.AssignedTeamID, env.fallbackTeamID)
	}
}

func TestClassifyAfterHandoffSkipsWhenHumanTakesOver(t *testing.T) {
	for _, tc := range []struct {
		name     string
		assignee bool
		status   string
	}{
		{name: "assigned", assignee: true, status: statusmodels.CategoryOpen},
		{name: "waiting", status: statusmodels.CategoryWaiting},
		{name: "resolved", status: statusmodels.CategoryResolved},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := newClassifierTestEnv(t, "classifier_after_handoff_skip_"+tc.name)
			if tc.assignee {
				env.store.conv.AssignedUserID = null.IntFrom(env.humanAgentID)
			}
			env.store.conv.StatusCategory = null.StringFrom(tc.status)
			env.llm.response = classifyJSON(env.billingTeamID, env.humanAgentID, 0.95)

			if err := env.m.classify(context.Background(), job{conversationUUID: env.store.conv.UUID, assistantID: 1, afterHandoff: true}); err != nil {
				t.Fatalf("classify: %v", err)
			}
			if env.llm.promptCount() != 0 {
				t.Fatalf("model calls = %d, want none", env.llm.promptCount())
			}
			if teams := env.store.teamAssignments(); len(teams) != 0 {
				t.Fatalf("team assignments = %v, want none", teams)
			}
			if users := env.store.userAssignments(); len(users) != 0 {
				t.Fatalf("user assignments = %v, want none", users)
			}
		})
	}
}

func TestClassifyAfterHandoffSkipsWhenHumanTakesOverDuringModelCall(t *testing.T) {
	env := newClassifierTestEnv(t, "classifier_after_handoff_race")
	env.llm.response = classifyJSON(env.billingTeamID, env.humanAgentID, 0.95)
	env.llm.onRequest = func() {
		env.store.setAssignedUser(env.humanAgentID)
	}

	if err := env.m.classify(context.Background(), job{conversationUUID: env.store.conv.UUID, assistantID: 1, afterHandoff: true}); err != nil {
		t.Fatalf("classify: %v", err)
	}
	if env.llm.promptCount() != 1 {
		t.Fatalf("model calls = %d, want 1", env.llm.promptCount())
	}
	if teams := env.store.teamAssignments(); len(teams) != 0 {
		t.Fatalf("team assignments = %v, want none", teams)
	}
	if users := env.store.userAssignments(); len(users) != 0 {
		t.Fatalf("user assignments = %v, want none", users)
	}
}

func TestBuildSystemPromptHumanOnly(t *testing.T) {
	prompt := buildSystemPrompt(amodels.Assistant{}, promptContext{
		teams: []namedID{{ID: 3, Name: "Billing"}},
		agents: []routingAgent{
			{ID: 9, Name: "Asha", UserType: umodels.UserTypeAgent, TeamIDs: pq.Int64Array{3}, AvailabilityStatus: "online"},
			{ID: 12, Name: "Helper", UserType: umodels.UserTypeAIAssistant},
		},
		humanOnly: true,
	})
	for _, want := range []string{
		"Human agent",
		"Do not assign the conversation to an AI assistant after a handoff",
		"must belong to the chosen team",
	} {
		if !strings.Contains(strings.ToLower(prompt), strings.ToLower(want)) {
			t.Fatalf("human-only prompt missing %q:\n%s", want, prompt)
		}
	}
	if strings.Contains(prompt, "Support AI assistants:") || strings.Contains(prompt, "Helper") {
		t.Fatalf("human-only prompt listed a support assistant:\n%s", prompt)
	}
	if strings.Contains(prompt, "pair one with any team") {
		t.Fatalf("human-only prompt kept the support assistant assignment rule:\n%s", prompt)
	}
}
