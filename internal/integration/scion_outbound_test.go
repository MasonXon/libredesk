package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	mmodels "github.com/abhinavxd/libredesk/internal/media/models"
	wmodels "github.com/abhinavxd/libredesk/internal/webhook/models"
	"github.com/volatiletech/null/v9"
)

type scionReplyConversationStore struct {
	fakeWebhookConversationStore
	messages []cmodels.Message
}

func (s *scionReplyConversationStore) GetConversationMessages(_ string, page, pageSize int, private *bool, msgTypes []string) ([]cmodels.Message, int, error) {
	filtered := make([]cmodels.Message, 0, len(s.messages))
	for _, message := range s.messages {
		if private != nil && message.Private != *private {
			continue
		}
		if len(msgTypes) > 0 && !containsString(msgTypes, message.Type) {
			continue
		}
		filtered = append(filtered, message)
	}
	sort.Slice(filtered, func(i, j int) bool { return filtered[i].ID > filtered[j].ID })

	start := (page - 1) * pageSize
	if start >= len(filtered) {
		return []cmodels.Message{}, len(filtered), nil
	}
	end := min(start+pageSize, len(filtered))
	return filtered[start:end], len(filtered), nil
}

func (s *scionReplyConversationStore) QueueReply(_ []mmodels.Media, _, _, _ int, _, content string, to, _, _ []string, _ string, meta map[string]interface{}) (cmodels.Message, error) {
	var id int
	for _, message := range s.messages {
		id = max(id, message.ID)
	}
	rawMeta, err := json.Marshal(meta)
	if err != nil {
		return cmodels.Message{}, err
	}
	message := cmodels.Message{
		ID:          id + 1,
		Type:        cmodels.MessageOutgoing,
		Status:      cmodels.MessageStatusSent,
		Private:     false,
		SenderType:  cmodels.SenderTypeAgent,
		Content:     content,
		ContentType: cmodels.ContentTypeHTML,
		Meta:        rawMeta,
	}
	s.messages = append(s.messages, message)
	s.replies = append(s.replies, webhookReply{content: content, to: to, meta: meta})
	return message, nil
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func scionReplyClient(handler http.Handler) *scionClient {
	return &scionClient{
		baseURL: "http://scion.test",
		repo:    "team/project",
		c: &jsonClient{
			client:  integrationTestHTTPClient(handler),
			baseURL: "http://scion.test/api/v1",
		},
	}
}

func TestScionOutboundPushesRepliesAndStopsOnFailure(t *testing.T) {
	m, _, conversationUUID := newStoreFixture(t, "scion_outbound_replies")
	store := &scionReplyConversationStore{
		fakeWebhookConversationStore: fakeWebhookConversationStore{uuid: conversationUUID},
		messages: []cmodels.Message{
			{ID: 1, Type: cmodels.MessageOutgoing, Status: cmodels.MessageStatusSent, Private: true, SenderType: cmodels.SenderTypeAgent, TextContent: "private note"},
			{ID: 2, Type: cmodels.MessageOutgoing, Status: cmodels.MessageStatusSent, SenderType: cmodels.SenderTypeAgent, TextContent: "first reply"},
			{ID: 3, Type: cmodels.MessageOutgoing, Status: cmodels.MessageStatusSent, SenderType: cmodels.SenderTypeContact, TextContent: "customer message"},
			{ID: 4, Type: cmodels.MessageOutgoing, Status: cmodels.MessageStatusSent, SenderType: cmodels.SenderTypeAgent, TextContent: "survey", Meta: json.RawMessage(`{"is_csat":true}`)},
			{ID: 5, Type: cmodels.MessageOutgoing, Status: cmodels.MessageStatusSent, SenderType: cmodels.SenderTypeAgent, TextContent: "imported comment", Meta: json.RawMessage(`{"source_url":"https://scion.test/team/project/issues/7"}`)},
			{ID: 6, Type: cmodels.MessageOutgoing, Status: cmodels.MessageStatusSent, SenderType: cmodels.SenderTypeAgent, TextContent: autoMarker + "\nold reply"},
			{ID: 7, Type: cmodels.MessageOutgoing, Status: cmodels.MessageStatusSent, SenderType: cmodels.SenderTypeAgent, ContentType: cmodels.ContentTypeHTML, Content: "<p><img src=\"https://example.test/image.png\"></p>"},
			{ID: 8, Type: cmodels.MessageOutgoing, Status: cmodels.MessageStatusSent, SenderType: cmodels.SenderTypeAgent, TextContent: "second reply"},
		},
	}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}

	mapping, err := m.insertScionIssue(1, conversationUUID, "", "team/project", 7,
		"https://scion.test/team/project/issues/7", "open", 0, 0, 0, "")
	if err != nil || mapping == nil {
		t.Fatalf("inserting mapping: mapping=%+v err=%v", mapping, err)
	}

	var bodies []string
	sc := scionReplyClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/repos/team/project/-/issues/7/comments" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var payload struct {
			Body string `json:"body"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decoding comment: %v", err)
		}
		bodies = append(bodies, payload.Body)
		if strings.Contains(payload.Body, "second reply") {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))

	m.syncScionOutbound(context.Background(), Config{ID: 1, ScionSyncReplies: true}, sc, *mapping)

	if len(bodies) != 2 {
		t.Fatalf("posted %d comments, want 2: %#v", len(bodies), bodies)
	}
	if !strings.Contains(bodies[0], autoMarker) || !strings.HasSuffix(bodies[0], "\nfirst reply") {
		t.Fatalf("first comment = %q", bodies[0])
	}
	if !strings.Contains(bodies[1], "second reply") {
		t.Fatalf("second comment = %q", bodies[1])
	}

	updated, err := m.findScionIssue("team/project", 7)
	if err != nil || updated == nil {
		t.Fatalf("reading mapping: mapping=%+v err=%v", updated, err)
	}
	if updated.LastOutgoingMessageID != 7 {
		t.Fatalf("cursor = %d, want 7 so the failed reply is retried", updated.LastOutgoingMessageID)
	}

	m.syncScionOutbound(context.Background(), Config{ID: 1, ScionSyncReplies: true}, sc, *mapping)
	if len(bodies) != 3 || strings.Contains(bodies[2], "first reply") {
		t.Fatalf("stale mapping replayed a delivered reply: %#v", bodies)
	}
}

func TestHandleEventQueuesMessageUpdateAfterCreated(t *testing.T) {
	m := &Manager{
		jobs:  make(chan string, 2),
		seen:  map[string]time.Time{},
		cfgs:  []Config{{}},
		cfgAt: time.Now(),
	}
	m.enabled.Store(true)
	const conversationUUID = "conversation-uuid"
	message := cmodels.Message{ConversationUUID: conversationUUID}

	m.HandleEvent(wmodels.EventMessageCreated, message)
	m.HandleEvent(wmodels.EventMessageUpdated, message)

	for _, event := range []wmodels.WebhookEvent{wmodels.EventMessageCreated, wmodels.EventMessageUpdated} {
		select {
		case got := <-m.jobs:
			if got != conversationUUID {
				t.Fatalf("%s queued conversation %q, want %q", event, got, conversationUUID)
			}
		default:
			t.Fatalf("%s was deduplicated", event)
		}
	}
}

func TestScionOutboundSkipsImportedCommentEcho(t *testing.T) {
	m, _, conversationUUID := newStoreFixture(t, "scion_outbound_echo")
	store := &scionReplyConversationStore{
		fakeWebhookConversationStore: fakeWebhookConversationStore{
			uuid:         conversationUUID,
			contactEmail: "customer@example.com",
		},
	}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}

	mapping, err := m.insertScionIssue(1, conversationUUID, "", "team/project", 7,
		"https://scion.test/team/project/issues/7", "open", 0, 0, 0, "")
	if err != nil || mapping == nil {
		t.Fatalf("inserting mapping: mapping=%+v err=%v", mapping, err)
	}
	requests := 0
	sc := scionReplyClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		t.Errorf("unexpected Scion request %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	cfg := Config{ID: 1, ScionSyncReplies: true, MailCustomer: true}

	if err := m.importScionComment(context.Background(), cfg, sc, *mapping,
		scionComment{ID: 1, Body: "comment imported from Scion", Author: "alice"},
		"https://scion.test/team/project/issues/7"); err != nil {
		t.Fatalf("importing comment: %v", err)
	}
	m.syncScionOutbound(context.Background(), cfg, sc, *mapping)

	if requests != 0 {
		t.Fatalf("imported comment produced %d Scion requests", requests)
	}
	updated, err := m.findScionIssue("team/project", 7)
	if err != nil || updated == nil {
		t.Fatalf("reading mapping: mapping=%+v err=%v", updated, err)
	}
	if updated.LastOutgoingMessageID != 1 {
		t.Fatalf("cursor = %d, want the imported reply consumed at 1", updated.LastOutgoingMessageID)
	}
}

func TestScionOutboundMappingStoresCursorBaseline(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "scion_outbound_baseline")
	store := &scionReplyConversationStore{
		fakeWebhookConversationStore: fakeWebhookConversationStore{uuid: conversationUUID},
	}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}

	insertReply := func(text string) int64 {
		t.Helper()
		var id int64
		if err := db.Get(&id, `INSERT INTO conversation_messages
			(type, status, private, conversation_id, content_type, content, text_content, sender_id, sender_type)
			SELECT 'outgoing', 'sent', FALSE, c.id, 'text', $2, $2, c.contact_id, 'agent'
			FROM conversations c WHERE c.uuid = $1
			RETURNING id`, conversationUUID, text); err != nil {
			t.Fatal(err)
		}
		return id
	}
	beforeID := insertReply("before issue")
	store.messages = append(store.messages, cmodels.Message{
		ID: int(beforeID), Type: cmodels.MessageOutgoing, Status: cmodels.MessageStatusSent, SenderType: cmodels.SenderTypeAgent, TextContent: "before issue",
	})

	claim, owned, _, err := m.acquireScionClaim(1, conversationUUID, "", "team/project")
	if err != nil || !owned || claim == nil {
		t.Fatalf("claim: claim=%+v owned=%v err=%v", claim, owned, err)
	}
	requests := []string{}
	sc := scionReplyClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/repos/team/project":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"repo": map[string]any{"name": "team/project"},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/repos/team/project/-/issues":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"issue": map[string]any{"number": 7, "state": "open"},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/repos/team/project/-/issues/7/comments":
			var payload struct {
				Body string `json:"body"`
			}
			_ = json.NewDecoder(r.Body).Decode(&payload)
			requests = append(requests, payload.Body)
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))

	conv := cmodels.Conversation{UUID: conversationUUID, Subject: null.StringFrom("Ticket")}
	if _, err := m.createScionIssueForTicket(context.Background(), Config{ID: 1, Provider: providerScion}, sc, conv,
		"team/project", claim, false); err != nil {
		t.Fatalf("creating issue: %v", err)
	}
	mapping, err := m.findScionIssue("team/project", 7)
	if err != nil || mapping == nil {
		t.Fatalf("reading mapping: mapping=%+v err=%v", mapping, err)
	}
	if mapping.LastOutgoingMessageID != beforeID {
		t.Fatalf("baseline = %d, want %d", mapping.LastOutgoingMessageID, beforeID)
	}

	afterID := insertReply("after issue")
	store.messages = append(store.messages, cmodels.Message{
		ID: int(afterID), Type: cmodels.MessageOutgoing, Status: cmodels.MessageStatusSent, SenderType: cmodels.SenderTypeAgent, TextContent: "after issue",
	})
	m.syncScionOutbound(context.Background(), Config{ID: 1, ScionSyncReplies: true}, sc, *mapping)

	if len(requests) != 1 || !strings.HasSuffix(requests[0], "\nafter issue") {
		t.Fatalf("posted replies = %#v, want only the reply written after issue creation", requests)
	}
}

func TestScionOutboundDoesNothingWhenRepliesDisabled(t *testing.T) {
	m, _, conversationUUID := newStoreFixture(t, "scion_outbound_disabled")
	store := &scionReplyConversationStore{
		fakeWebhookConversationStore: fakeWebhookConversationStore{uuid: conversationUUID},
		messages: []cmodels.Message{
			{ID: 1, Type: cmodels.MessageOutgoing, Status: cmodels.MessageStatusSent, SenderType: cmodels.SenderTypeAgent, TextContent: "not sent"},
		},
	}
	m.convo = store

	mapping, err := m.insertScionIssue(1, conversationUUID, "", "team/project", 7,
		"https://scion.test/team/project/issues/7", "open", 0, 0, 0, "")
	if err != nil || mapping == nil {
		t.Fatalf("inserting mapping: mapping=%+v err=%v", mapping, err)
	}
	requests := 0
	sc := scionReplyClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		t.Errorf("unexpected Scion request %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	}))

	m.syncScionOutbound(context.Background(), Config{ID: 1, ScionSyncReplies: false}, sc, *mapping)

	if requests != 0 {
		t.Fatalf("disabled reply sync made %d Scion requests", requests)
	}
	updated, err := m.findScionIssue("team/project", 7)
	if err != nil || updated == nil {
		t.Fatalf("reading mapping: mapping=%+v err=%v", updated, err)
	}
	if updated.LastOutgoingMessageID != 0 {
		t.Fatalf("cursor = %d, want 0 while reply sync is disabled", updated.LastOutgoingMessageID)
	}
}

func TestSyncScionIssuePushesReply(t *testing.T) {
	m, _, conversationUUID := newStoreFixture(t, "scion_issue_reply_trigger")
	store := &scionReplyConversationStore{
		fakeWebhookConversationStore: fakeWebhookConversationStore{uuid: conversationUUID},
		messages: []cmodels.Message{
			{ID: 1, Type: cmodels.MessageOutgoing, Status: cmodels.MessageStatusSent, SenderType: cmodels.SenderTypeAgent, TextContent: "triggered reply"},
		},
	}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}

	mapping, err := m.insertScionIssue(1, conversationUUID, "", "team/project", 7,
		"https://scion.test/team/project/issues/7", "open", 0, 0, 0, "")
	if err != nil || mapping == nil {
		t.Fatalf("inserting mapping: mapping=%+v err=%v", mapping, err)
	}
	var bodies []string
	sc := scionReplyClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/repos/team/project/-/issues/7":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"issue": map[string]any{"number": 7, "state": "open"},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/repos/team/project/-/issues/7/comments":
			var payload struct {
				Body string `json:"body"`
			}
			_ = json.NewDecoder(r.Body).Decode(&payload)
			bodies = append(bodies, payload.Body)
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))

	handled, err := m.syncScionIssue(context.Background(), Config{ID: 1, ScionSyncReplies: true}, sc, *mapping)
	if err != nil || !handled {
		t.Fatalf("syncing issue: handled=%v err=%v", handled, err)
	}
	if len(bodies) != 1 || !strings.HasSuffix(bodies[0], "\ntriggered reply") {
		t.Fatalf("posted replies = %#v", bodies)
	}
	updated, err := m.findScionIssue("team/project", 7)
	if err != nil || updated == nil {
		t.Fatalf("reading mapping: mapping=%+v err=%v", updated, err)
	}
	if updated.LastOutgoingMessageID != 1 {
		t.Fatalf("cursor = %d, want 1", updated.LastOutgoingMessageID)
	}
}

func TestScionOutboundPushesOnlySentReplies(t *testing.T) {
	m, _, conversationUUID := newStoreFixture(t, "scion_outbound_statuses")
	store := &scionReplyConversationStore{
		fakeWebhookConversationStore: fakeWebhookConversationStore{uuid: conversationUUID},
		messages: []cmodels.Message{
			{ID: 1, Type: cmodels.MessageOutgoing, Status: cmodels.MessageStatusFailed, SenderType: cmodels.SenderTypeAgent, TextContent: "failed reply"},
			{ID: 2, Type: cmodels.MessageOutgoing, Status: cmodels.MessageStatusPending, SenderType: cmodels.SenderTypeAgent, TextContent: "pending reply"},
			{ID: 3, Type: cmodels.MessageOutgoing, Status: cmodels.MessageStatusSent, SenderType: cmodels.SenderTypeAgent, TextContent: "sent reply"},
		},
	}
	m.convo = store

	mapping, err := m.insertScionIssue(1, conversationUUID, "", "team/project", 7,
		"https://scion.test/team/project/issues/7", "open", 0, 0, 0, "")
	if err != nil || mapping == nil {
		t.Fatalf("inserting mapping: mapping=%+v err=%v", mapping, err)
	}
	var bodies []string
	sc := scionReplyClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/repos/team/project/-/issues/7/comments" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var payload struct {
			Body string `json:"body"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		bodies = append(bodies, payload.Body)
		w.WriteHeader(http.StatusOK)
	}))
	cfg := Config{ID: 1, ScionSyncReplies: true}

	m.syncScionOutbound(context.Background(), cfg, sc, *mapping)

	if len(bodies) != 1 || !strings.HasSuffix(bodies[0], "\nsent reply") {
		t.Fatalf("posted replies = %#v, want only the sent reply", bodies)
	}
	updated, err := m.findScionIssue("team/project", 7)
	if err != nil || updated == nil {
		t.Fatalf("reading mapping: mapping=%+v err=%v", updated, err)
	}
	if updated.LastOutgoingMessageID != 3 {
		t.Fatalf("cursor = %d, want 3", updated.LastOutgoingMessageID)
	}
}

func TestScionOutboundPushesCustomerMessages(t *testing.T) {
	m, _, conversationUUID := newStoreFixture(t, "scion_outbound_customer")
	store := &scionReplyConversationStore{
		fakeWebhookConversationStore: fakeWebhookConversationStore{
			uuid:         conversationUUID,
			contactEmail: "customer@example.com",
		},
		messages: []cmodels.Message{
			{ID: 1, Type: cmodels.MessageIncoming, Status: cmodels.MessageStatusReceived, SenderType: cmodels.SenderTypeContact, TextContent: "first customer reply"},
			{ID: 2, Type: cmodels.MessageIncoming, Status: cmodels.MessageStatusReceived, Private: true, SenderType: cmodels.SenderTypeContact, TextContent: "private customer note"},
			{ID: 3, Type: cmodels.MessageIncoming, Status: cmodels.MessageStatusReceived, SenderType: cmodels.SenderTypeAgent, TextContent: "agent message on the incoming side"},
			{ID: 4, Type: cmodels.MessageIncoming, Status: cmodels.MessageStatusReceived, SenderType: cmodels.SenderTypeContact, TextContent: "imported comment", Meta: json.RawMessage(`{"source_url":"https://scion.test/team/project/issues/7"}`)},
			{ID: 5, Type: cmodels.MessageOutgoing, Status: cmodels.MessageStatusSent, SenderType: cmodels.SenderTypeAgent, TextContent: "agent reply"},
			{ID: 6, Type: cmodels.MessageOutgoing, Status: cmodels.MessageStatusSent, SenderType: cmodels.SenderTypeAgent, TextContent: autoMarker + "\nold reply"},
			{ID: 7, Type: cmodels.MessageIncoming, Status: cmodels.MessageStatusReceived, SenderType: cmodels.SenderTypeContact, TextContent: "second customer reply"},
			{ID: 8, Type: cmodels.MessageIncoming, Status: cmodels.MessageStatusPending, SenderType: cmodels.SenderTypeContact, TextContent: "not received yet"},
		},
	}
	m.convo = store

	mapping, err := m.insertScionIssue(1, conversationUUID, "", "team/project", 7,
		"https://scion.test/team/project/issues/7", "open", 0, 0, 0, "")
	if err != nil || mapping == nil {
		t.Fatalf("inserting mapping: mapping=%+v err=%v", mapping, err)
	}
	var bodies []string
	sc := scionReplyClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/repos/team/project/-/issues/7/comments" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var payload struct {
			Body string `json:"body"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decoding comment: %v", err)
		}
		bodies = append(bodies, payload.Body)
		w.WriteHeader(http.StatusOK)
	}))

	m.syncScionOutbound(context.Background(), Config{ID: 1, ScionSyncReplies: true}, sc, *mapping)

	if len(bodies) != 3 {
		t.Fatalf("posted %d comments, want 3: %#v", len(bodies), bodies)
	}
	customerPrefix := autoMarker + "\n客户回复（customer@example.com）：\n\n"
	if bodies[0] != customerPrefix+"first customer reply" {
		t.Fatalf("first comment = %q", bodies[0])
	}
	if bodies[1] != autoMarker+"\nagent reply" {
		t.Fatalf("second comment = %q", bodies[1])
	}
	if bodies[2] != customerPrefix+"second customer reply" {
		t.Fatalf("third comment = %q", bodies[2])
	}

	updated, err := m.findScionIssue("team/project", 7)
	if err != nil || updated == nil {
		t.Fatalf("reading mapping: mapping=%+v err=%v", updated, err)
	}
	if updated.LastOutgoingMessageID != 6 {
		t.Fatalf("outgoing cursor = %d, want 6", updated.LastOutgoingMessageID)
	}
	if updated.LastIncomingMessageID != 8 {
		t.Fatalf("incoming cursor = %d, want 8", updated.LastIncomingMessageID)
	}

	m.syncScionOutbound(context.Background(), Config{ID: 1, ScionSyncReplies: true}, sc, *mapping)
	if len(bodies) != 3 {
		t.Fatalf("stale mapping replayed synced messages: %#v", bodies)
	}
}

func TestSyncScionConversationPushesReplyAfterPendingBecomesSent(t *testing.T) {
	m, _, conversationUUID := newStoreFixture(t, "scion_conversation_pending_sent")
	store := &scionReplyConversationStore{
		fakeWebhookConversationStore: fakeWebhookConversationStore{uuid: conversationUUID},
		messages: []cmodels.Message{
			{ID: 1, Type: cmodels.MessageOutgoing, Status: cmodels.MessageStatusPending, SenderType: cmodels.SenderTypeAgent, TextContent: "pending reply"},
		},
	}
	m.convo = store

	mapping, err := m.insertScionIssue(1, conversationUUID, "", "team/project", 7,
		"https://scion.test/team/project/issues/7", "open", 0, 0, 0, "")
	if err != nil || mapping == nil {
		t.Fatalf("inserting mapping: mapping=%+v err=%v", mapping, err)
	}
	var bodies []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/repos/team/project/-/issues/7/comments" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var payload struct {
			Body string `json:"body"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		bodies = append(bodies, payload.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	cfg := Config{
		ID:                   1,
		ScionBaseURL:         server.URL,
		ScionToken:           "token",
		ScionRepositories:    []string{"team/project"},
		ScionSyncReplies:     true,
		ScionOutboundEnabled: false,
	}
	conv := cmodels.Conversation{UUID: conversationUUID}

	m.syncScionConversation(context.Background(), cfg, conv)

	if len(bodies) != 0 {
		t.Fatalf("posted pending reply: %#v", bodies)
	}
	mapping, err = m.getScionIssue(1, conversationUUID, "")
	if err != nil || mapping == nil {
		t.Fatalf("reading mapping after pending pass: mapping=%+v err=%v", mapping, err)
	}
	if mapping.LastOutgoingMessageID != 0 {
		t.Fatalf("cursor = %d, want 0 while the reply is pending", mapping.LastOutgoingMessageID)
	}

	store.messages[0].Status = cmodels.MessageStatusSent
	m.syncScionConversation(context.Background(), cfg, conv)

	if len(bodies) != 1 || !strings.HasSuffix(bodies[0], "\npending reply") {
		t.Fatalf("posted replies after the reply was sent = %#v", bodies)
	}
	mapping, err = m.getScionIssue(1, conversationUUID, "")
	if err != nil || mapping == nil {
		t.Fatalf("reading mapping after sent pass: mapping=%+v err=%v", mapping, err)
	}
	if mapping.LastOutgoingMessageID != 1 {
		t.Fatalf("cursor = %d, want 1", mapping.LastOutgoingMessageID)
	}
}

func TestSyncScionConversationSendsReplyPastPending(t *testing.T) {
	m, _, conversationUUID := newStoreFixture(t, "scion_conversation_pending_ahead")
	store := &scionReplyConversationStore{
		fakeWebhookConversationStore: fakeWebhookConversationStore{uuid: conversationUUID},
		messages: []cmodels.Message{
			{ID: 1, Type: cmodels.MessageOutgoing, Status: cmodels.MessageStatusPending, SenderType: cmodels.SenderTypeAgent, TextContent: "pending reply"},
			{ID: 2, Type: cmodels.MessageOutgoing, Status: cmodels.MessageStatusSent, SenderType: cmodels.SenderTypeAgent, TextContent: "sent after pending"},
		},
	}
	m.convo = store

	mapping, err := m.insertScionIssue(1, conversationUUID, "", "team/project", 7,
		"https://scion.test/team/project/issues/7", "open", 0, 0, 0, "")
	if err != nil || mapping == nil {
		t.Fatalf("inserting mapping: mapping=%+v err=%v", mapping, err)
	}
	var bodies []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/repos/team/project/-/issues/7/comments" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var payload struct {
			Body string `json:"body"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		bodies = append(bodies, payload.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	cfg := Config{
		ID:                1,
		ScionBaseURL:      server.URL,
		ScionToken:        "token",
		ScionRepositories: []string{"team/project"},
		ScionSyncReplies:  true,
	}

	m.syncScionConversation(context.Background(), cfg, cmodels.Conversation{UUID: conversationUUID})

	if len(bodies) != 1 || !strings.HasSuffix(bodies[0], "\nsent after pending") {
		t.Fatalf("posted replies = %#v, want the sent reply after pending", bodies)
	}
	mapping, err = m.getScionIssue(1, conversationUUID, "")
	if err != nil || mapping == nil {
		t.Fatalf("reading mapping: mapping=%+v err=%v", mapping, err)
	}
	if mapping.LastOutgoingMessageID != 2 {
		t.Fatalf("cursor = %d, want 2", mapping.LastOutgoingMessageID)
	}
}

func TestSyncScionConversationAuditsRedactedReply(t *testing.T) {
	m, _, conversationUUID := newStoreFixture(t, "scion_conversation_audit")
	store := &scionReplyConversationStore{
		fakeWebhookConversationStore: fakeWebhookConversationStore{uuid: conversationUUID},
		messages: []cmodels.Message{
			{ID: 1, Type: cmodels.MessageOutgoing, Status: cmodels.MessageStatusSent, SenderType: cmodels.SenderTypeAgent, TextContent: "please hide secret"},
		},
	}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}

	mapping, err := m.insertScionIssue(1, conversationUUID, "", "team/project", 7,
		"https://scion.test/team/project/issues/7", "open", 0, 0, 0, "")
	if err != nil || mapping == nil {
		t.Fatalf("inserting mapping: mapping=%+v err=%v", mapping, err)
	}
	var bodies []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/repos/team/project/-/issues/7/comments" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var payload struct {
			Body string `json:"body"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		bodies = append(bodies, payload.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	cfg := Config{
		ID:                1,
		ScionBaseURL:      server.URL,
		ScionToken:        "token",
		ScionRepositories: []string{"team/project"},
		ScionSyncReplies:  true,
		RedactionEnabled:  true,
		RedactionTerms:    []string{"secret"},
	}

	m.syncScionConversation(context.Background(), cfg, cmodels.Conversation{UUID: conversationUUID})

	if len(bodies) != 1 || !strings.Contains(bodies[0], redactedTerm) || strings.Contains(bodies[0], "secret") {
		t.Fatalf("posted reply was not redacted: %#v", bodies)
	}
	if len(store.notes) != 1 || !strings.Contains(store.notes[0], "内部审计") || !strings.Contains(store.notes[0], "指定敏感词") || !strings.Contains(store.notes[0], "team/project#7") {
		t.Fatalf("redaction audit notes = %#v", store.notes)
	}
}
