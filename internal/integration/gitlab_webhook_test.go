package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	smodels "github.com/abhinavxd/libredesk/internal/conversation/status/models"
	"github.com/abhinavxd/libredesk/internal/integration/models"
	mmodels "github.com/abhinavxd/libredesk/internal/media/models"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/volatiletech/null/v9"
)

type webhookCreatedConversation struct {
	inboxID          int
	subject          string
	customAttributes map[string]any
}

type webhookStatusCall struct {
	uuid     string
	statusID int
}

type webhookReply struct {
	content string
	to      []string
	meta    map[string]interface{}
	media   []mmodels.Media
}

type webhookNote struct {
	content string
	meta    map[string]interface{}
	media   []mmodels.Media
}

// fakeWebhookConversationStore records what an import creates, without the
// conversation manager behind it.
type fakeWebhookConversationStore struct {
	uuid         string
	contactEmail string
	created      []webhookCreatedConversation
	statusCalls  []webhookStatusCall
	notes        []string
	noteRecords  []webhookNote
	messages     []string
	messageMedia [][]mmodels.Media
	replies      []webhookReply
	statusErr    error
}

func (f *fakeWebhookConversationStore) GetConversation(_ int, uuid, _ string) (cmodels.Conversation, error) {
	if uuid == "" {
		uuid = f.uuid
	}
	conv := cmodels.Conversation{UUID: uuid, ContactID: 42, InboxID: 1}
	if f.contactEmail != "" {
		conv.Contact.Email = null.StringFrom(f.contactEmail)
	}
	return conv, nil
}

func (f *fakeWebhookConversationStore) GetConversationMessages(_ string, _, _ int, _ *bool, _ []string) ([]cmodels.Message, int, error) {
	return nil, 0, nil
}

func (f *fakeWebhookConversationStore) GetAllConversationMessages(_ string, _ *bool, _ []string, _ int) ([]cmodels.Message, error) {
	return nil, nil
}

func (f *fakeWebhookConversationStore) SendPrivateNote(_ []mmodels.Media, _ int, _ string, content string, _ []cmodels.MentionInput) (cmodels.Message, error) {
	f.notes = append(f.notes, content)
	return cmodels.Message{}, nil
}

func (f *fakeWebhookConversationStore) SendPrivateNoteWithMeta(media []mmodels.Media, _ int, _ string, content string, _ []cmodels.MentionInput, meta map[string]any) (cmodels.Message, error) {
	f.noteRecords = append(f.noteRecords, webhookNote{content: content, meta: meta, media: media})
	return cmodels.Message{}, nil
}

func (f *fakeWebhookConversationStore) SendRedactionAuditNote(_ int, _ string, content string) (cmodels.Message, error) {
	f.notes = append(f.notes, content)
	return cmodels.Message{}, nil
}

func (f *fakeWebhookConversationStore) QueueReply(media []mmodels.Media, _, _, _ int, _, content string, to, _, _ []string, _ string, meta map[string]interface{}) (cmodels.Message, error) {
	f.replies = append(f.replies, webhookReply{content: content, to: to, meta: meta, media: media})
	return cmodels.Message{}, nil
}

func (f *fakeWebhookConversationStore) CreateConversation(_, inboxID int, _ string, _ time.Time, subject string, _ bool, _, customAttributes map[string]any, _ int, _ time.Duration) (int, string, error) {
	f.created = append(f.created, webhookCreatedConversation{inboxID: inboxID, subject: subject, customAttributes: customAttributes})
	return 1, f.uuid, nil
}

func (f *fakeWebhookConversationStore) CreateContactMessage(media []mmodels.Media, _ int, _ string, content, _ string, _ bool, _ string, _ int) (cmodels.Message, error) {
	f.messages = append(f.messages, content)
	f.messageMedia = append(f.messageMedia, media)
	return cmodels.Message{}, nil
}

func (f *fakeWebhookConversationStore) DeleteConversation(_ string) error {
	return nil
}

func (f *fakeWebhookConversationStore) SetConversationTags(_ string, _ string, _ []string, _ umodels.User) error {
	return nil
}

func (f *fakeWebhookConversationStore) UpdateConversationCustomAttributes(_ string, _ map[string]any) error {
	return nil
}

func (f *fakeWebhookConversationStore) UpdateConversationStatus(uuid string, statusID int, _, _ string, _ umodels.User) error {
	f.statusCalls = append(f.statusCalls, webhookStatusCall{uuid: uuid, statusID: statusID})
	return f.statusErr
}

type fakeWebhookContactStore struct {
	contactID int
}

func (f *fakeWebhookContactStore) ResolveContact(user *umodels.User, _ umodels.ContactPolicy) error {
	user.ID = f.contactID
	return nil
}

func (f *fakeWebhookContactStore) GetSystemUser() (umodels.User, error) {
	return umodels.User{ID: 1}, nil
}

type fakeWebhookStatusStore struct {
	statuses []smodels.Status
}

func (f fakeWebhookStatusStore) GetAll() ([]smodels.Status, error) {
	return f.statuses, nil
}

func gitlabIssueServer(t *testing.T, issueJSON string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || !strings.Contains(r.URL.Path, "/projects/team/project/issues/7") {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/notes") {
			_, _ = w.Write([]byte("[]"))
			return
		}
		_, _ = w.Write([]byte(issueJSON))
	}))
}

const openedIssueJSON = `{
	"iid": 7,
	"title": "Broken login",
	"description": "it broke",
	"web_url": "https://gitlab.test/team/project/-/issues/7",
	"state": "opened",
	"created_at": "2026-12-01T10:00:00Z",
	"labels": ["bug"],
	"author": {"username": "alice", "name": "Alice"}
}`

func webhookConfig(baseURL string) Config {
	return Config{
		ID:                       1,
		GitLabEnabled:            true,
		GitLabBaseURL:            baseURL,
		GitLabToken:              "token",
		GitLabProjects:           []string{"team/project"},
		GitLabInboundEnabled:     true,
		GitLabBaselineOnFirstRun: false,
		GitLabInboundLabels:      []string{"bug"},
		InboxID:                  1,
		OpenedStatus:             "Open",
	}
}

const openedIssuePayload = `{
	"object_kind": "issue",
	"project": {"path_with_namespace": "team/project"},
	"object_attributes": {"iid": 7, "action": "open"}
}`

func TestImportGitLabNoteMailsCustomerAndAppliesRedaction(t *testing.T) {
	m, _, conversationUUID := newStoreFixture(t, "gitlab_mail_customer")
	store := &fakeWebhookConversationStore{uuid: conversationUUID, contactEmail: "alice@example.com"}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}

	mapping := models.GitLabIssue{Project: "team/project", IssueIID: 7, ConversationUUID: conversationUUID}
	cfg := Config{RedactionEnabled: true, RedactionTerms: []string{"Acme Corp"}, MailCustomer: true}
	if err := m.importGitLabNote(context.Background(), cfg, mapping, "bob", "contact alice@example.com at Acme Corp", "https://gitlab.example.com/note"); err != nil {
		t.Fatalf("importGitLabNote: %v", err)
	}

	if len(store.replies) != 1 || len(store.replies[0].to) != 1 || store.replies[0].to[0] != "alice@example.com" {
		t.Fatalf("replies = %+v, want the customer email", store.replies)
	}
	reply := store.replies[0]
	if strings.Contains(reply.content, "alice@example.com") || strings.Contains(reply.content, "Acme Corp") {
		t.Fatalf("raw sensitive content was queued for the customer: %s", reply.content)
	}
	if !strings.Contains(reply.content, redactedEmail) || !strings.Contains(reply.content, redactedTerm) {
		t.Fatalf("redacted content missing placeholders: %s", reply.content)
	}
	if done, _ := reply.meta["redaction_done"].(bool); !done {
		t.Fatalf("redaction_done flag missing: %v", reply.meta)
	}
	if strings.Contains(reply.content, "在 GitLab 评论") || strings.Contains(reply.content, "来源：") {
		t.Fatalf("source label leaked into customer email: %s", reply.content)
	}
	if reply.meta["source_label"] != "bob 在 GitLab 评论" || reply.meta["source_url"] != "https://gitlab.example.com/note" {
		t.Fatalf("source metadata missing: %v", reply.meta)
	}
	if len(store.notes) == 0 || !strings.Contains(store.notes[0], "已脱敏") {
		t.Fatalf("redaction audit note missing: %v", store.notes)
	}
}

func TestImportGitLabNoteUsesPrivateNoteWhenMailCustomerOff(t *testing.T) {
	m, _, conversationUUID := newStoreFixture(t, "gitlab_private_note")
	store := &fakeWebhookConversationStore{uuid: conversationUUID, contactEmail: "alice@example.com"}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}

	mapping := models.GitLabIssue{Project: "team/project", IssueIID: 7, ConversationUUID: conversationUUID}
	if err := m.importGitLabNote(context.Background(), Config{RedactionEnabled: true}, mapping, "bob", "comment", ""); err != nil {
		t.Fatalf("importGitLabNote: %v", err)
	}
	if len(store.replies) != 0 {
		t.Fatalf("replies = %+v, want none", store.replies)
	}
	if len(store.notes) != 0 {
		t.Fatalf("audit notes = %v, want none", store.notes)
	}
	if len(store.noteRecords) != 1 || !strings.Contains(store.noteRecords[0].content, "comment") {
		t.Fatalf("private notes = %v, want the GitLab note", store.noteRecords)
	}
	if strings.Contains(store.noteRecords[0].content, "在 GitLab 评论") || strings.Contains(store.noteRecords[0].content, "来源：") {
		t.Fatalf("source label leaked into private note: %s", store.noteRecords[0].content)
	}
	if store.noteRecords[0].meta["source_label"] != "bob 在 GitLab 评论" {
		t.Fatalf("source metadata missing: %v", store.noteRecords[0].meta)
	}
}

func TestGitLabIssueWebhookImportsOpenedIssue(t *testing.T) {
	m, _, conversationUUID := newStoreFixture(t, "gitlab_webhook_import")
	store := &fakeWebhookConversationStore{uuid: conversationUUID}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	m.statuses = fakeWebhookStatusStore{statuses: []smodels.Status{{ID: 3, Name: "Open"}}}

	server := gitlabIssueServer(t, openedIssueJSON)
	defer server.Close()

	if err := m.HandleGitLabWebhook(context.Background(), webhookConfig(server.URL), []byte(openedIssuePayload)); err != nil {
		t.Fatalf("HandleGitLabWebhook: %v", err)
	}

	if len(store.created) != 1 {
		t.Fatalf("created conversations = %d, want 1", len(store.created))
	}
	if got := store.created[0].subject; got != "[GitLab team/project#7] Broken login" {
		t.Fatalf("subject = %q", got)
	}
	if store.created[0].inboxID != 1 {
		t.Fatalf("inbox = %d, want 1", store.created[0].inboxID)
	}
	if len(store.messages) != 1 || !strings.Contains(store.messages[0], "it broke") {
		t.Fatalf("issue body was not imported: %v", store.messages)
	}
	if len(store.statusCalls) != 1 || store.statusCalls[0].statusID != 3 {
		t.Fatalf("status calls = %+v, want the opened status", store.statusCalls)
	}
}

func TestGitLabIssueWebhookSkipsIssuesOutsideTheLabelFilter(t *testing.T) {
	m, _, conversationUUID := newStoreFixture(t, "gitlab_webhook_labels")
	store := &fakeWebhookConversationStore{uuid: conversationUUID}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	m.statuses = fakeWebhookStatusStore{statuses: []smodels.Status{{ID: 3, Name: "Open"}}}

	server := gitlabIssueServer(t, openedIssueJSON)
	defer server.Close()

	cfg := webhookConfig(server.URL)
	cfg.GitLabInboundLabels = []string{"docs"}
	if err := m.HandleGitLabWebhook(context.Background(), cfg, []byte(openedIssuePayload)); err != nil {
		t.Fatalf("HandleGitLabWebhook: %v", err)
	}

	if len(store.created) != 0 {
		t.Fatalf("created conversations = %d, want 0", len(store.created))
	}
}

func TestGitLabIssueWebhookClosesMappedIssue(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "gitlab_webhook_close")
	store := &fakeWebhookConversationStore{uuid: conversationUUID}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	m.statuses = fakeWebhookStatusStore{statuses: []smodels.Status{{ID: 4, Name: "Closed"}}}

	const project = "team/project"
	if _, err := m.insertGitLabIssue(1, conversationUUID, "", project, 7, "https://gitlab.test/team/project/-/issues/7", "opened", 0, ""); err != nil {
		t.Fatalf("seeding the mapping: %v", err)
	}

	cfg := webhookConfig("http://gitlab.test")
	cfg.CloseOnClose = true
	cfg.ClosedStatus = "Closed"
	closePayload := []byte(`{
		"object_kind": "issue",
		"project": {"path_with_namespace": "team/project"},
		"object_attributes": {"iid": 7, "action": "close", "state": "closed", "labels": [], "web_url": "https://gitlab.test/team/project/-/issues/7"}
	}`)
	if err := m.HandleGitLabWebhook(context.Background(), cfg, closePayload); err != nil {
		t.Fatalf("HandleGitLabWebhook: %v", err)
	}

	if len(store.notes) != 1 || !strings.Contains(store.notes[0], "已关闭") {
		t.Fatalf("close note = %v", store.notes)
	}
	if len(store.statusCalls) != 1 || store.statusCalls[0].statusID != 4 {
		t.Fatalf("status calls = %+v, want the closed status", store.statusCalls)
	}

	var state string
	if err := db.Get(&state, `SELECT issue_state FROM integration_gitlab_issues WHERE project = $1 AND issue_iid = 7`, project); err != nil {
		t.Fatalf("reading the mapping state: %v", err)
	}
	if state != "closed" {
		t.Fatalf("issue state = %q, want closed", state)
	}
}

// TestGitLabIssueWebhookDuplicateDeliveryImportsOnce covers the retry that the
// per-issue lock serialises: the second delivery must find the mapping instead
// of creating another conversation.
func TestGitLabIssueWebhookDuplicateDeliveryImportsOnce(t *testing.T) {
	m, _, conversationUUID := newStoreFixture(t, "gitlab_webhook_duplicate")
	store := &fakeWebhookConversationStore{uuid: conversationUUID}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	m.statuses = fakeWebhookStatusStore{statuses: []smodels.Status{{ID: 3, Name: "Open"}}}

	server := gitlabIssueServer(t, openedIssueJSON)
	defer server.Close()
	cfg := webhookConfig(server.URL)

	for delivery := 1; delivery <= 2; delivery++ {
		if err := m.HandleGitLabWebhook(context.Background(), cfg, []byte(openedIssuePayload)); err != nil {
			t.Fatalf("delivery %d: %v", delivery, err)
		}
	}

	if len(store.created) != 1 {
		t.Fatalf("created conversations = %d, want 1", len(store.created))
	}
	if len(store.statusCalls) != 1 {
		t.Fatalf("status calls = %d, want 1", len(store.statusCalls))
	}
}

// TestGitLabIssueWebhookDoesNotApplyOpenedStatusToAdoptedConversation covers an
// existing conversation linked by issue URL: adoption must not move it.
func TestGitLabIssueWebhookDoesNotApplyOpenedStatusToAdoptedConversation(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "gitlab_webhook_adopt")
	store := &fakeWebhookConversationStore{uuid: conversationUUID}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	m.statuses = fakeWebhookStatusStore{statuses: []smodels.Status{{ID: 3, Name: "Open"}}}

	const issueURL = "https://gitlab.test/team/project/-/issues/7"
	db.MustExec(`UPDATE conversations SET custom_attributes = $1::jsonb WHERE uuid = $2`,
		`{"gitlab_issue":"`+issueURL+`"}`, conversationUUID)

	server := gitlabIssueServer(t, openedIssueJSON)
	defer server.Close()

	if err := m.HandleGitLabWebhook(context.Background(), webhookConfig(server.URL), []byte(openedIssuePayload)); err != nil {
		t.Fatalf("HandleGitLabWebhook: %v", err)
	}

	if len(store.created) != 0 {
		t.Fatalf("created conversations = %d, want 0", len(store.created))
	}
	if len(store.statusCalls) != 0 {
		t.Fatalf("status calls = %+v, want none for an adopted conversation", store.statusCalls)
	}
	var linked string
	if err := db.Get(&linked, `SELECT conversation_uuid FROM integration_gitlab_issues WHERE project = $1 AND issue_iid = 7`, "team/project"); err != nil {
		t.Fatalf("reading the mapping: %v", err)
	}
	if linked != conversationUUID {
		t.Fatalf("mapping conversation = %q, want %q", linked, conversationUUID)
	}
}

func TestGitLabIssueWebhookUpdateAppliesStatusMappingOnce(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "gitlab_webhook_status_map")
	store := &fakeWebhookConversationStore{uuid: conversationUUID}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	m.statuses = fakeWebhookStatusStore{statuses: []smodels.Status{
		{ID: 3, Name: "Open"},
		{ID: 5, Name: "In Progress"},
	}}

	const project = "team/project"
	if _, err := m.insertGitLabIssue(1, conversationUUID, "", project, 7, "https://gitlab.test/team/project/-/issues/7", "opened", 0, ""); err != nil {
		t.Fatalf("seeding the mapping: %v", err)
	}
	db.MustExec(`UPDATE integration_gitlab_issues SET mapped_status = 'Open' WHERE project = $1 AND issue_iid = 7`, project)

	cfg := webhookConfig("http://gitlab.test")
	cfg.StatusMap = []statusRule{{State: "open", Label: "in progress", Status: "In Progress"}}
	payload := []byte(`{
		"object_kind": "issue",
		"project": {"path_with_namespace": "team/project"},
		"object_attributes": {"iid": 7, "action": "update", "state": "opened", "labels": ["In Progress"]}
	}`)

	for delivery := 1; delivery <= 2; delivery++ {
		if err := m.HandleGitLabWebhook(context.Background(), cfg, payload); err != nil {
			t.Fatalf("delivery %d: %v", delivery, err)
		}
	}

	if len(store.statusCalls) != 1 || store.statusCalls[0].statusID != 5 {
		t.Fatalf("status calls = %+v, want one move to In Progress", store.statusCalls)
	}
	var mapped string
	if err := db.Get(&mapped, `SELECT mapped_status FROM integration_gitlab_issues WHERE project = $1 AND issue_iid = 7`, project); err != nil {
		t.Fatalf("reading mapped status: %v", err)
	}
	if mapped != "In Progress" {
		t.Fatalf("mapped_status = %q, want In Progress", mapped)
	}
}

func TestGitLabIssueWebhookMappedStatusEmptyOnlyRecords(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "gitlab_webhook_status_map_upgrade")
	store := &fakeWebhookConversationStore{uuid: conversationUUID}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	m.statuses = fakeWebhookStatusStore{statuses: []smodels.Status{
		{ID: 3, Name: "Open"},
		{ID: 5, Name: "In Progress"},
	}}

	const project = "team/project"
	if _, err := m.insertGitLabIssue(1, conversationUUID, "", project, 7, "https://gitlab.test/team/project/-/issues/7", "opened", 0, ""); err != nil {
		t.Fatalf("seeding the mapping: %v", err)
	}

	cfg := webhookConfig("http://gitlab.test")
	cfg.StatusMap = []statusRule{{State: "open", Label: "in progress", Status: "In Progress"}}
	payload := []byte(`{
		"object_kind": "issue",
		"project": {"path_with_namespace": "team/project"},
		"object_attributes": {"iid": 7, "action": "update", "state": "opened", "labels": ["In Progress"]}
	}`)
	if err := m.HandleGitLabWebhook(context.Background(), cfg, payload); err != nil {
		t.Fatalf("HandleGitLabWebhook: %v", err)
	}

	if len(store.statusCalls) != 0 {
		t.Fatalf("status calls = %+v, want only the cursor written on upgrade", store.statusCalls)
	}
	var mapped string
	if err := db.Get(&mapped, `SELECT mapped_status FROM integration_gitlab_issues WHERE project = $1 AND issue_iid = 7`, project); err != nil {
		t.Fatalf("reading mapped status: %v", err)
	}
	if mapped != "In Progress" {
		t.Fatalf("mapped_status = %q, want In Progress", mapped)
	}
}

func TestGitLabIssueWebhookReopenAppliesStatusMapping(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "gitlab_webhook_reopen")
	store := &fakeWebhookConversationStore{uuid: conversationUUID}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	m.statuses = fakeWebhookStatusStore{statuses: []smodels.Status{
		{ID: 3, Name: "Open"},
		{ID: 4, Name: "Resolved"},
	}}

	const project = "team/project"
	if _, err := m.insertGitLabIssue(1, conversationUUID, "", project, 7, "https://gitlab.test/team/project/-/issues/7", "closed", 0, ""); err != nil {
		t.Fatalf("seeding the mapping: %v", err)
	}
	db.MustExec(`UPDATE integration_gitlab_issues SET mapped_status = 'Resolved' WHERE project = $1 AND issue_iid = 7`, project)

	cfg := webhookConfig("http://gitlab.test")
	cfg.StatusMap = []statusRule{{State: "open", Status: "Open"}}
	payload := []byte(`{
		"object_kind": "issue",
		"project": {"path_with_namespace": "team/project"},
		"object_attributes": {"iid": 7, "action": "reopen", "state": "opened", "labels": []}
	}`)
	if err := m.HandleGitLabWebhook(context.Background(), cfg, payload); err != nil {
		t.Fatalf("HandleGitLabWebhook: %v", err)
	}

	if len(store.statusCalls) != 1 || store.statusCalls[0].statusID != 3 {
		t.Fatalf("status calls = %+v, want the reopened status", store.statusCalls)
	}
}

func TestGitLabIssueWebhookReopenThenClose(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "gitlab_webhook_reopen_close")
	store := &fakeWebhookConversationStore{uuid: conversationUUID}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	m.statuses = fakeWebhookStatusStore{statuses: []smodels.Status{
		{ID: 3, Name: "Open"},
		{ID: 5, Name: "Closed"},
	}}

	const project = "team/project"
	if _, err := m.insertGitLabIssue(1, conversationUUID, "", project, 7, "https://gitlab.test/team/project/-/issues/7", "closed", 0, ""); err != nil {
		t.Fatalf("seeding the mapping: %v", err)
	}
	db.MustExec(`UPDATE integration_gitlab_issues SET mapped_status = 'Closed' WHERE project = $1 AND issue_iid = 7`, project)

	cfg := webhookConfig("http://gitlab.test")
	cfg.CloseOnClose = true
	cfg.ClosedStatus = "Closed"

	reopen := []byte(`{
		"object_kind": "issue",
		"project": {"path_with_namespace": "team/project"},
		"object_attributes": {"iid": 7, "action": "reopen", "state": "opened", "labels": []}
	}`)
	if err := m.HandleGitLabWebhook(context.Background(), cfg, reopen); err != nil {
		t.Fatalf("reopen: %v", err)
	}

	closePayload := []byte(`{
		"object_kind": "issue",
		"project": {"path_with_namespace": "team/project"},
		"object_attributes": {"iid": 7, "action": "close", "state": "closed", "labels": [], "web_url": "https://gitlab.test/team/project/-/issues/7"}
	}`)
	if err := m.HandleGitLabWebhook(context.Background(), cfg, closePayload); err != nil {
		t.Fatalf("close after reopen: %v", err)
	}

	if len(store.statusCalls) != 2 || store.statusCalls[0].statusID != 3 || store.statusCalls[1].statusID != 5 {
		t.Fatalf("status calls = %+v, want Open after the reopen and the close_on_close status", store.statusCalls)
	}
	var state string
	if err := db.Get(&state, `SELECT issue_state FROM integration_gitlab_issues WHERE project = $1 AND issue_iid = 7`, project); err != nil {
		t.Fatalf("reading the mapping state: %v", err)
	}
	if state != "closed" {
		t.Fatalf("issue state = %q, want closed", state)
	}
}

func TestGitLabClosedRuleTakesPrecedenceOverCloseOnClose(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "gitlab_webhook_closed_rule")
	store := &fakeWebhookConversationStore{uuid: conversationUUID}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	m.statuses = fakeWebhookStatusStore{statuses: []smodels.Status{
		{ID: 3, Name: "Open"},
		{ID: 4, Name: "Resolved"},
		{ID: 9, Name: "Closed"},
	}}

	const project = "team/project"
	if _, err := m.insertGitLabIssue(1, conversationUUID, "", project, 7, "https://gitlab.test/team/project/-/issues/7", "opened", 0, ""); err != nil {
		t.Fatalf("seeding the mapping: %v", err)
	}
	db.MustExec(`UPDATE integration_gitlab_issues SET mapped_status = 'Open' WHERE project = $1 AND issue_iid = 7`, project)

	cfg := webhookConfig("http://gitlab.test")
	cfg.CloseOnClose = true
	cfg.ClosedStatus = "Closed"
	cfg.StatusMap = []statusRule{{State: "closed", Status: "Resolved"}}
	payload := []byte(`{
		"object_kind": "issue",
		"project": {"path_with_namespace": "team/project"},
		"object_attributes": {"iid": 7, "action": "close", "state": "closed", "labels": [], "web_url": "https://gitlab.test/team/project/-/issues/7"}
	}`)
	if err := m.HandleGitLabWebhook(context.Background(), cfg, payload); err != nil {
		t.Fatalf("HandleGitLabWebhook: %v", err)
	}

	if len(store.statusCalls) != 1 || store.statusCalls[0].statusID != 4 {
		t.Fatalf("status calls = %+v, want the closed rule status, not the close_on_close status", store.statusCalls)
	}
}

func TestGitHubWebhookPayloadParsesLabels(t *testing.T) {
	payload := []byte(`{
		"action": "opened",
		"repository": {"full_name": "acme/widgets"},
		"issue": {"number": 3, "labels": [{"name": "bug"}, {"name": "docs"}]}
	}`)

	var decoded githubWebhookPayload
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("decoding the payload: %v", err)
	}
	if len(decoded.Issue.Labels) != 2 || decoded.Issue.Labels[0].Name != "bug" || decoded.Issue.Labels[1].Name != "docs" {
		t.Fatalf("labels = %v, want [bug docs]", decoded.Issue.Labels)
	}
}

func TestGitLabWebhookPayloadParsesStringAndObjectLabels(t *testing.T) {
	for name, payload := range map[string]string{
		"strings": `{"object_attributes":{"labels":["bug","In Progress"]}}`,
		"objects": `{"object_attributes":{"labels":[{"title":"bug"},{"title":"In Progress"}]}}`,
	} {
		t.Run(name, func(t *testing.T) {
			var decoded gitlabWebhookPayload
			if err := json.Unmarshal([]byte(payload), &decoded); err != nil {
				t.Fatalf("decoding the payload: %v", err)
			}
			if decoded.ObjectAttributes.Labels == nil || len(*decoded.ObjectAttributes.Labels) != 2 {
				t.Fatalf("labels = %v, want two labels", decoded.ObjectAttributes.Labels)
			}
			if got := (*decoded.ObjectAttributes.Labels)[1]; got != "In Progress" {
				t.Fatalf("second label = %q, want In Progress", got)
			}
		})
	}
}
