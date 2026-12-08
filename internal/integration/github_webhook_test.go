package integration

import (
	"context"
	"strings"
	"testing"

	smodels "github.com/abhinavxd/libredesk/internal/conversation/status/models"
	"github.com/abhinavxd/libredesk/internal/integration/models"
	"github.com/jmoiron/sqlx"
)

const openedGithubIssuePayload = `{
	"action": "opened",
	"repository": {"full_name": "acme/widgets"},
	"issue": {
		"number": 3,
		"title": "Broken login",
		"body": "it broke",
		"html_url": "https://github.com/acme/widgets/issues/3",
		"state": "open",
		"labels": [{"name": "bug"}],
		"user": {"login": "alice", "email": "alice@example.com"}
	}
}`

func githubWebhookConfig() Config {
	return Config{
		ID:                   1,
		GitHubEnabled:        true,
		GitHubToken:          "token",
		GitHubRepositories:   []string{"acme/widgets"},
		GitHubInboundEnabled: true,
		GitHubInboundLabels:  []string{"bug"},
		InboxID:              1,
		OpenedStatus:         "Open",
	}
}

func TestGitHubIssueMatchesLabels(t *testing.T) {
	cases := []struct {
		name   string
		filter []string
		labels []githubLabel
		want   bool
	}{
		{name: "no filter imports everything", filter: nil, labels: nil, want: true},
		{name: "matching label is imported", filter: []string{"bug"}, labels: []githubLabel{{Name: "docs"}, {Name: "Bug"}}, want: true},
		{name: "one of several labels is enough", filter: []string{"bug", "urgent"}, labels: []githubLabel{{Name: "urgent"}}, want: true},
		{name: "other labels are skipped", filter: []string{"bug"}, labels: []githubLabel{{Name: "docs"}}, want: false},
		{name: "issue without labels is skipped", filter: []string{"bug"}, labels: nil, want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := githubIssueMatchesLabels(tc.filter, tc.labels); got != tc.want {
				t.Fatalf("githubIssueMatchesLabels() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestGitHubIssueWebhookImportsOpenedIssue(t *testing.T) {
	m, _, conversationUUID := newStoreFixture(t, "github_webhook_import")
	store := &fakeWebhookConversationStore{uuid: conversationUUID}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	m.statuses = fakeWebhookStatusStore{statuses: []smodels.Status{{ID: 3, Name: "Open"}}}

	if err := m.HandleGitHubWebhook(context.Background(), githubWebhookConfig(), "issues", []byte(openedGithubIssuePayload)); err != nil {
		t.Fatalf("HandleGitHubWebhook: %v", err)
	}

	if len(store.created) != 1 {
		t.Fatalf("created conversations = %d, want 1", len(store.created))
	}
	if got := store.created[0].subject; got != "[GitHub acme/widgets#3] Broken login" {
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

func TestGitHubIssueWebhookSkipsIssuesOutsideTheLabelFilter(t *testing.T) {
	m, _, conversationUUID := newStoreFixture(t, "github_webhook_import_labels")
	store := &fakeWebhookConversationStore{uuid: conversationUUID}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	m.statuses = fakeWebhookStatusStore{statuses: []smodels.Status{{ID: 3, Name: "Open"}}}

	cfg := githubWebhookConfig()
	cfg.GitHubInboundLabels = []string{"docs"}
	if err := m.HandleGitHubWebhook(context.Background(), cfg, "issues", []byte(openedGithubIssuePayload)); err != nil {
		t.Fatalf("HandleGitHubWebhook: %v", err)
	}

	if len(store.created) != 0 {
		t.Fatalf("created conversations = %d, want 0", len(store.created))
	}
}

func TestGitHubIssueWebhookSkipsClosedIssues(t *testing.T) {
	m, _, conversationUUID := newStoreFixture(t, "github_webhook_import_closed")
	store := &fakeWebhookConversationStore{uuid: conversationUUID}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	m.statuses = fakeWebhookStatusStore{statuses: []smodels.Status{{ID: 3, Name: "Open"}}}

	closedPayload := strings.Replace(openedGithubIssuePayload, `"state": "open"`, `"state": "closed"`, 1)
	if err := m.HandleGitHubWebhook(context.Background(), githubWebhookConfig(), "issues", []byte(closedPayload)); err != nil {
		t.Fatalf("HandleGitHubWebhook: %v", err)
	}

	if len(store.created) != 0 {
		t.Fatalf("created conversations = %d, want 0", len(store.created))
	}
}

// TestGitHubIssueWebhookDoesNotApplyOpenedStatusToAdoptedConversation covers an
// existing conversation linked by issue URL: adoption must not move it.
func TestGitHubIssueWebhookDoesNotApplyOpenedStatusToAdoptedConversation(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "github_webhook_adopt")
	store := &fakeWebhookConversationStore{uuid: conversationUUID}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	m.statuses = fakeWebhookStatusStore{statuses: []smodels.Status{{ID: 3, Name: "Open"}}}

	const issueURL = "https://github.com/acme/widgets/issues/3"
	db.MustExec(`UPDATE conversations SET custom_attributes = $1::jsonb WHERE uuid = $2`,
		`{"github_issue":"`+issueURL+`"}`, conversationUUID)

	if err := m.HandleGitHubWebhook(context.Background(), githubWebhookConfig(), "issues", []byte(openedGithubIssuePayload)); err != nil {
		t.Fatalf("HandleGitHubWebhook: %v", err)
	}

	if len(store.created) != 0 {
		t.Fatalf("created conversations = %d, want 0", len(store.created))
	}
	if len(store.statusCalls) != 0 {
		t.Fatalf("status calls = %+v, want none for an adopted conversation", store.statusCalls)
	}
	var linked string
	if err := db.Get(&linked, `SELECT conversation_uuid FROM integration_github_issues WHERE repo = $1 AND issue_number = $2`, "acme/widgets", 3); err != nil {
		t.Fatalf("reading the mapping: %v", err)
	}
	if linked != conversationUUID {
		t.Fatalf("mapping conversation = %q, want %q", linked, conversationUUID)
	}
}

func seedGitHubStatusMapping(t *testing.T, m *Manager, db *sqlx.DB, conversationUUID, state, mappedStatus string) {
	t.Helper()
	if err := m.insertGitHubIssue("acme/widgets", "rule-a", 3, conversationUUID, "https://github.com/acme/widgets/issues/3", state, 0, 0); err != nil {
		t.Fatalf("seeding the mapping: %v", err)
	}
	db.MustExec(`UPDATE integration_github_issues SET mapped_status = $1 WHERE repo = 'acme/widgets' AND rule_id = 'rule-a' AND issue_number = 3`, mappedStatus)
}

func TestGitHubIssueWebhookLabeledAppliesStatusMapping(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "github_webhook_labeled")
	store := &fakeWebhookConversationStore{uuid: conversationUUID}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	m.statuses = fakeWebhookStatusStore{statuses: []smodels.Status{
		{ID: 3, Name: "Open"},
		{ID: 6, Name: "Snoozed"},
	}}
	seedGitHubStatusMapping(t, m, db, conversationUUID, "open", "Open")

	cfg := githubWebhookConfig()
	cfg.StatusMap = []statusRule{{Label: "blocked", Status: "Snoozed"}}
	payload := []byte(`{
		"action": "labeled",
		"repository": {"full_name": "acme/widgets"},
		"issue": {"number": 3, "state": "open", "html_url": "https://github.com/acme/widgets/issues/3", "labels": [{"name": "Blocked"}]}
	}`)
	if err := m.HandleGitHubWebhook(context.Background(), cfg, "issues", payload); err != nil {
		t.Fatalf("HandleGitHubWebhook: %v", err)
	}

	if len(store.created) != 0 {
		t.Fatalf("created conversations = %d, want none for a status-only event", len(store.created))
	}
	if len(store.statusCalls) != 1 || store.statusCalls[0].statusID != 6 {
		t.Fatalf("status calls = %+v, want Snoozed", store.statusCalls)
	}
}

func TestGitHubIssueWebhookUnlabeledFallsBackToOpenedStatus(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "github_webhook_unlabeled")
	store := &fakeWebhookConversationStore{uuid: conversationUUID}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	m.statuses = fakeWebhookStatusStore{statuses: []smodels.Status{
		{ID: 3, Name: "Open"},
		{ID: 6, Name: "Snoozed"},
	}}
	seedGitHubStatusMapping(t, m, db, conversationUUID, "open", "Snoozed")

	cfg := githubWebhookConfig()
	cfg.StatusMap = []statusRule{{Label: "blocked", Status: "Snoozed"}}
	payload := []byte(`{
		"action": "unlabeled",
		"repository": {"full_name": "acme/widgets"},
		"issue": {"number": 3, "state": "open", "html_url": "https://github.com/acme/widgets/issues/3", "labels": []}
	}`)
	if err := m.HandleGitHubWebhook(context.Background(), cfg, "issues", payload); err != nil {
		t.Fatalf("HandleGitHubWebhook: %v", err)
	}

	if len(store.statusCalls) != 1 || store.statusCalls[0].statusID != 3 {
		t.Fatalf("status calls = %+v, want the opened fallback", store.statusCalls)
	}
}

func TestGitHubIssueWebhookReopenedAppliesStatusMapping(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "github_webhook_reopened")
	store := &fakeWebhookConversationStore{uuid: conversationUUID}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	m.statuses = fakeWebhookStatusStore{statuses: []smodels.Status{
		{ID: 3, Name: "Open"},
		{ID: 4, Name: "Resolved"},
	}}
	seedGitHubStatusMapping(t, m, db, conversationUUID, "closed", "Resolved")

	cfg := githubWebhookConfig()
	cfg.StatusMap = []statusRule{{State: "open", Status: "Open"}}
	payload := []byte(`{
		"action": "reopened",
		"repository": {"full_name": "acme/widgets"},
		"issue": {"number": 3, "state": "open", "html_url": "https://github.com/acme/widgets/issues/3", "labels": []}
	}`)
	if err := m.HandleGitHubWebhook(context.Background(), cfg, "issues", payload); err != nil {
		t.Fatalf("HandleGitHubWebhook: %v", err)
	}

	if len(store.created) != 0 {
		t.Fatalf("created conversations = %d, want none for a reopen", len(store.created))
	}
	if len(store.statusCalls) != 1 || store.statusCalls[0].statusID != 3 {
		t.Fatalf("status calls = %+v, want Open", store.statusCalls)
	}
	var state string
	if err := db.Get(&state, `SELECT issue_state FROM integration_github_issues WHERE repo = 'acme/widgets' AND issue_number = 3`); err != nil {
		t.Fatalf("reading issue state: %v", err)
	}
	if state != "open" {
		t.Fatalf("issue state = %q, want open", state)
	}
}

func TestImportGitHubCommentMailsCustomersButNotNoreply(t *testing.T) {
	m, _, conversationUUID := newStoreFixture(t, "github_mail_customer")
	store := &fakeWebhookConversationStore{uuid: conversationUUID, contactEmail: "alice@example.com"}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}

	mapping := models.GitHubIssue{
		Repo:             "acme/widgets",
		IssueNumber:      3,
		ConversationUUID: conversationUUID,
	}
	if err := m.importGitHubComment(context.Background(), Config{MailCustomer: true}, mapping, "bob", "hello", "https://github.com/acme/widgets/issues/3#issuecomment-1"); err != nil {
		t.Fatalf("importGitHubComment: %v", err)
	}
	if len(store.replies) != 1 || len(store.replies[0].to) != 1 || store.replies[0].to[0] != "alice@example.com" {
		t.Fatalf("replies = %+v, want the customer email", store.replies)
	}
	reply := store.replies[0]
	if strings.Contains(reply.content, "GitHub acme/widgets#3") || strings.Contains(reply.content, "来源：") {
		t.Fatalf("source label leaked into customer email: %s", reply.content)
	}
	if reply.meta["source_label"] != "GitHub acme/widgets#3 bob评论" || reply.meta["source_url"] != "https://github.com/acme/widgets/issues/3#issuecomment-1" {
		t.Fatalf("source metadata missing: %v", reply.meta)
	}
	if len(store.notes) != 0 {
		t.Fatalf("private notes = %v, want none", store.notes)
	}

	store.contactEmail = "12345+alice@users.noreply.github.com"
	if err := m.importGitHubComment(context.Background(), Config{MailCustomer: true}, mapping, "bob", "again", "https://github.com/acme/widgets/issues/3#issuecomment-2"); err != nil {
		t.Fatalf("importGitHubComment noreply: %v", err)
	}
	if len(store.replies) != 1 {
		t.Fatalf("replies = %+v, want no mail to a noreply address", store.replies)
	}
	if len(store.notes) != 1 {
		t.Fatalf("private notes = %v, want the noreply comment stored as a note", store.notes)
	}
	if len(store.noteRecords) != 1 || !strings.Contains(store.noteRecords[0].content, "again") {
		t.Fatalf("private note records = %v, want the noreply comment", store.noteRecords)
	}
	if store.noteRecords[0].meta["source_label"] != "GitHub acme/widgets#3 bob评论" {
		t.Fatalf("source metadata missing: %v", store.noteRecords[0].meta)
	}
}
