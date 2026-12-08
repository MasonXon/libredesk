package integration

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	smodels "github.com/abhinavxd/libredesk/internal/conversation/status/models"
	"github.com/abhinavxd/libredesk/internal/integration/models"
	"github.com/jmoiron/sqlx"
)

func seedGitLabStatusMapping(t *testing.T, m *Manager, db *sqlx.DB, conversationUUID, state, mappedStatus string) models.GitLabIssue {
	t.Helper()
	linked, err := m.insertGitLabIssue(1, conversationUUID, "", "team/project", 7, "https://gitlab.test/team/project/-/issues/7", state, 0, "")
	if err != nil {
		t.Fatalf("seeding the GitLab mapping: %v", err)
	}
	db.MustExec(`UPDATE integration_gitlab_issues SET mapped_status = $1 WHERE id = $2`, mappedStatus, linked.ID)
	mapping, err := m.findGitLabIssue("team/project", 7)
	if err != nil || mapping == nil {
		t.Fatalf("reading the GitLab mapping: mapping=%+v err=%v", mapping, err)
	}
	return *mapping
}

func gitlabPollingServer(t *testing.T, state string, labels string) *httptest.Server {
	t.Helper()
	body := `{
		"iid": 7,
		"title": "Broken login",
		"description": "it broke",
		"web_url": "https://gitlab.test/team/project/-/issues/7",
		"state": "` + state + `",
		"labels": ` + labels + `,
		"author": {"username": "alice", "name": "Alice"}
	}`
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || !strings.HasSuffix(r.URL.Path, "/projects/team/project/issues/7") {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
}

func gitlabPollingConfig(baseURL string) Config {
	cfg := webhookConfig(baseURL)
	cfg.GitLabSyncComments = false
	return cfg
}

func TestGitLabPollingAppliesStatusMapping(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "gitlab_polling_status_map")
	store := &fakeWebhookConversationStore{uuid: conversationUUID}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	m.statuses = fakeWebhookStatusStore{statuses: []smodels.Status{
		{ID: 3, Name: "Open"},
		{ID: 6, Name: "Snoozed"},
	}}
	mapping := seedGitLabStatusMapping(t, m, db, conversationUUID, "opened", "Open")

	server := gitlabPollingServer(t, "opened", `["Blocked"]`)
	defer server.Close()

	cfg := gitlabPollingConfig(server.URL)
	cfg.StatusMap = []statusRule{{Label: "blocked", Status: "Snoozed"}}
	m.syncGitLabNotes(context.Background(), cfg, newGitLabClient(cfg, "team/project"), mapping)

	if len(store.statusCalls) != 1 || store.statusCalls[0].statusID != 6 {
		t.Fatalf("status calls = %+v, want Snoozed", store.statusCalls)
	}
}

func TestGitLabPollingEmptyCursorOnlyRecords(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "gitlab_polling_status_map_upgrade")
	store := &fakeWebhookConversationStore{uuid: conversationUUID}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	m.statuses = fakeWebhookStatusStore{statuses: []smodels.Status{
		{ID: 3, Name: "Open"},
		{ID: 6, Name: "Snoozed"},
	}}
	mapping := seedGitLabStatusMapping(t, m, db, conversationUUID, "opened", "")

	server := gitlabPollingServer(t, "opened", `["Blocked"]`)
	defer server.Close()

	cfg := gitlabPollingConfig(server.URL)
	cfg.StatusMap = []statusRule{{Label: "blocked", Status: "Snoozed"}}
	m.syncGitLabNotes(context.Background(), cfg, newGitLabClient(cfg, "team/project"), mapping)

	if len(store.statusCalls) != 0 {
		t.Fatalf("status calls = %+v, want only the cursor written on upgrade", store.statusCalls)
	}
	var mapped string
	if err := db.Get(&mapped, `SELECT mapped_status FROM integration_gitlab_issues WHERE project = $1 AND issue_iid = 7`, "team/project"); err != nil {
		t.Fatalf("reading mapped status: %v", err)
	}
	if mapped != "Snoozed" {
		t.Fatalf("mapped_status = %q, want Snoozed", mapped)
	}
}

func TestGitLabPollingClosedRuleWithEmptyCursorStillCloses(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "gitlab_polling_closed_rule_upgrade")
	store := &fakeWebhookConversationStore{uuid: conversationUUID}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	m.statuses = fakeWebhookStatusStore{statuses: []smodels.Status{
		{ID: 3, Name: "Open"},
		{ID: 4, Name: "Resolved"},
		{ID: 5, Name: "Closed"},
	}}
	mapping := seedGitLabStatusMapping(t, m, db, conversationUUID, "opened", "")

	server := gitlabPollingServer(t, "closed", `[]`)
	defer server.Close()

	cfg := gitlabPollingConfig(server.URL)
	cfg.CloseOnClose = true
	cfg.ClosedStatus = "Closed"
	cfg.StatusMap = []statusRule{{State: "closed", Status: "Resolved"}}
	m.syncGitLabNotes(context.Background(), cfg, newGitLabClient(cfg, "team/project"), mapping)

	if len(store.statusCalls) != 1 || store.statusCalls[0].statusID != 5 {
		t.Fatalf("status calls = %+v, want the close_on_close status", store.statusCalls)
	}
	var mapped string
	if err := db.Get(&mapped, `SELECT mapped_status FROM integration_gitlab_issues WHERE project = $1 AND issue_iid = 7`, "team/project"); err != nil {
		t.Fatalf("reading mapped status: %v", err)
	}
	if mapped != "Resolved" {
		t.Fatalf("mapped_status = %q, want the rule target recorded without applying it", mapped)
	}
	var state string
	if err := db.Get(&state, `SELECT issue_state FROM integration_gitlab_issues WHERE project = $1 AND issue_iid = 7`, "team/project"); err != nil {
		t.Fatalf("reading issue state: %v", err)
	}
	if state != "closed" {
		t.Fatalf("issue state = %q, want closed", state)
	}
}

func TestGitLabPollingReopenRecordsOpenedState(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "gitlab_polling_reopen")
	store := &fakeWebhookConversationStore{uuid: conversationUUID}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	m.statuses = fakeWebhookStatusStore{statuses: []smodels.Status{
		{ID: 3, Name: "Open"},
		{ID: 5, Name: "Closed"},
	}}
	mapping := seedGitLabStatusMapping(t, m, db, conversationUUID, "closed", "Closed")

	server := gitlabPollingServer(t, "opened", `[]`)
	defer server.Close()

	cfg := gitlabPollingConfig(server.URL)
	m.syncGitLabNotes(context.Background(), cfg, newGitLabClient(cfg, "team/project"), mapping)

	if len(store.statusCalls) != 1 || store.statusCalls[0].statusID != 3 {
		t.Fatalf("status calls = %+v, want Open after the reopen", store.statusCalls)
	}
	var state string
	if err := db.Get(&state, `SELECT issue_state FROM integration_gitlab_issues WHERE project = $1 AND issue_iid = 7`, "team/project"); err != nil {
		t.Fatalf("reading issue state: %v", err)
	}
	if state != "opened" {
		t.Fatalf("issue state = %q, want opened", state)
	}
}

func githubPollingServer(t *testing.T, state string, labels string) *httptest.Server {
	t.Helper()
	body := `[{
		"number": 3,
		"title": "Broken login",
		"body": "it broke",
		"html_url": "https://github.com/acme/widgets/issues/3",
		"state": "` + state + `",
		"labels": ` + labels + `,
		"user": {"login": "alice", "email": "alice@example.com"}
	}]`
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/repos/acme/widgets/issues" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
}

func githubPollingConfig(baseURL string) Config {
	return Config{
		ID:                   1,
		GitHubEnabled:        true,
		GitHubToken:          "token",
		GitHubBaseURL:        baseURL,
		GitHubRepositories:   []string{"acme/widgets"},
		GitHubInboundEnabled: true,
		InboxID:              1,
		OpenedStatus:         "Open",
	}
}

func TestGitHubPollingAppliesStatusMapping(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "github_polling_status_map")
	store := &fakeWebhookConversationStore{uuid: conversationUUID}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	m.statuses = fakeWebhookStatusStore{statuses: []smodels.Status{
		{ID: 3, Name: "Open"},
		{ID: 6, Name: "Snoozed"},
	}}
	seedGitHubStatusMapping(t, m, db, conversationUUID, "open", "Open")

	server := githubPollingServer(t, "open", `[{"name": "Blocked"}]`)
	defer server.Close()

	cfg := githubPollingConfig(server.URL)
	cfg.StatusMap = []statusRule{{Label: "blocked", Status: "Snoozed"}}
	m.reconcileGitHub(context.Background(), cfg)

	if len(store.statusCalls) != 1 || store.statusCalls[0].statusID != 6 {
		t.Fatalf("status calls = %+v, want Snoozed", store.statusCalls)
	}
}

func TestGitHubPollingEmptyCursorOnlyRecords(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "github_polling_status_map_upgrade")
	store := &fakeWebhookConversationStore{uuid: conversationUUID}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	m.statuses = fakeWebhookStatusStore{statuses: []smodels.Status{
		{ID: 3, Name: "Open"},
		{ID: 6, Name: "Snoozed"},
	}}
	seedGitHubStatusMapping(t, m, db, conversationUUID, "open", "")

	server := githubPollingServer(t, "open", `[{"name": "Blocked"}]`)
	defer server.Close()

	cfg := githubPollingConfig(server.URL)
	cfg.StatusMap = []statusRule{{Label: "blocked", Status: "Snoozed"}}
	m.reconcileGitHub(context.Background(), cfg)

	if len(store.statusCalls) != 0 {
		t.Fatalf("status calls = %+v, want only the cursor written on upgrade", store.statusCalls)
	}
	var mapped string
	if err := db.Get(&mapped, `SELECT mapped_status FROM integration_github_issues WHERE repo = 'acme/widgets' AND issue_number = 3`); err != nil {
		t.Fatalf("reading mapped status: %v", err)
	}
	if mapped != "Snoozed" {
		t.Fatalf("mapped_status = %q, want Snoozed", mapped)
	}
}

func TestGitHubPollingClosesWhenCloseOnCloseIsOn(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "github_polling_close")
	store := &fakeWebhookConversationStore{uuid: conversationUUID}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	m.statuses = fakeWebhookStatusStore{statuses: []smodels.Status{
		{ID: 3, Name: "Open"},
		{ID: 4, Name: "Closed"},
	}}
	seedGitHubStatusMapping(t, m, db, conversationUUID, "open", "Open")

	server := githubPollingServer(t, "closed", `[]`)
	defer server.Close()

	cfg := githubPollingConfig(server.URL)
	cfg.CloseOnClose = true
	cfg.ClosedStatus = "Closed"
	m.reconcileGitHub(context.Background(), cfg)

	if len(store.statusCalls) != 1 || store.statusCalls[0].statusID != 4 {
		t.Fatalf("status calls = %+v, want the close_on_close status", store.statusCalls)
	}
	var state string
	if err := db.Get(&state, `SELECT issue_state FROM integration_github_issues WHERE repo = 'acme/widgets' AND issue_number = 3`); err != nil {
		t.Fatalf("reading issue state: %v", err)
	}
	if state != "closed" {
		t.Fatalf("issue state = %q, want closed", state)
	}
}

func TestGitHubPollingClosedRuleSkipsCloseOnClose(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "github_polling_closed_rule")
	store := &fakeWebhookConversationStore{uuid: conversationUUID}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	m.statuses = fakeWebhookStatusStore{statuses: []smodels.Status{
		{ID: 3, Name: "Open"},
		{ID: 4, Name: "Resolved"},
		{ID: 9, Name: "Closed"},
	}}
	seedGitHubStatusMapping(t, m, db, conversationUUID, "open", "Open")

	server := githubPollingServer(t, "closed", `[{"name": "done"}]`)
	defer server.Close()

	cfg := githubPollingConfig(server.URL)
	cfg.CloseOnClose = true
	cfg.ClosedStatus = "Closed"
	cfg.StatusMap = []statusRule{{State: "closed", Label: "done", Status: "Resolved"}}
	m.reconcileGitHub(context.Background(), cfg)

	if len(store.statusCalls) != 1 || store.statusCalls[0].statusID != 4 {
		t.Fatalf("status calls = %+v, want the closed rule status", store.statusCalls)
	}
}

func TestApplyStatusMappingKeepsCursorWhenStatusUpdateFails(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "gitlab_status_map_update_failure")
	store := &fakeWebhookConversationStore{uuid: conversationUUID, statusErr: errors.New("status update failed")}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	m.statuses = fakeWebhookStatusStore{statuses: []smodels.Status{
		{ID: 3, Name: "Open"},
		{ID: 6, Name: "Snoozed"},
	}}
	mapping := seedGitLabStatusMapping(t, m, db, conversationUUID, "opened", "Open")

	cfg := Config{StatusMap: []statusRule{{Label: "blocked", Status: "Snoozed"}}}
	if _, err := m.applyGitLabStatusMapping(cfg, mapping, "opened", []string{"Blocked"}); err == nil {
		t.Fatal("applyGitLabStatusMapping succeeded despite the status update failure")
	}

	var mapped string
	if err := db.Get(&mapped, `SELECT mapped_status FROM integration_gitlab_issues WHERE project = $1 AND issue_iid = 7`, "team/project"); err != nil {
		t.Fatalf("reading mapped status: %v", err)
	}
	if mapped != "Open" {
		t.Fatalf("mapped_status = %q, want the cursor unchanged for a retry", mapped)
	}
}
