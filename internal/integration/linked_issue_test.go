package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	smodels "github.com/abhinavxd/libredesk/internal/conversation/status/models"
	"github.com/abhinavxd/libredesk/internal/integration/models"
)

type linkedIssueConversationStore struct {
	fakeWebhookConversationStore
	attrs map[string]any
}

func (s *linkedIssueConversationStore) GetConversation(_ int, uuid, _ string) (cmodels.Conversation, error) {
	raw, err := json.Marshal(s.attrs)
	if err != nil {
		return cmodels.Conversation{}, err
	}
	return cmodels.Conversation{UUID: uuid, CustomAttributes: raw}, nil
}

func (s *linkedIssueConversationStore) UpdateConversationCustomAttributes(_ string, attrs map[string]any) error {
	s.attrs = attrs
	return nil
}

type linkedIssueConversationMapStore struct {
	fakeWebhookConversationStore
	attrs map[string]map[string]any
}

func (s *linkedIssueConversationMapStore) GetConversation(_ int, uuid, _ string) (cmodels.Conversation, error) {
	raw, err := json.Marshal(s.attrs[uuid])
	if err != nil {
		return cmodels.Conversation{}, err
	}
	return cmodels.Conversation{UUID: uuid, CustomAttributes: raw}, nil
}

func (s *linkedIssueConversationMapStore) UpdateConversationCustomAttributes(uuid string, attrs map[string]any) error {
	s.attrs[uuid] = attrs
	return nil
}

func TestLinkedIssueAttrKeyPrefersStandardKey(t *testing.T) {
	m, db, _ := newStoreFixture(t, "linked_issue_key_priority")
	db.MustExec(`INSERT INTO custom_attribute_definitions (name, description, applies_to, key, data_type)
		VALUES ('关联议题', '', 'conversation', 'legacy_link', 'text')`)
	db.MustExec(`INSERT INTO custom_attribute_definitions (name, description, applies_to, key, data_type)
		VALUES ('Issue', '', 'conversation', 'linked_issue', 'text')`)
	if got := m.linkedIssueAttrKey(); got != linkedIssueDefaultKey {
		t.Fatalf("linked issue key = %q, want %q", got, linkedIssueDefaultKey)
	}
}

func TestLinkedIssueAttrKeyFallsBackToName(t *testing.T) {
	m, db, _ := newStoreFixture(t, "linked_issue_key_name")
	db.MustExec(`INSERT INTO custom_attribute_definitions (name, description, applies_to, key, data_type)
		VALUES (' 关联议题 ', '', 'conversation', 'custom_link', 'text')`)

	if got := m.linkedIssueAttrKey(); got != "custom_link" {
		t.Fatalf("linked issue key = %q, want custom_link", got)
	}
}

func TestLinkedIssueAttrKeyRejectsOtherScopesAndInternalKeys(t *testing.T) {
	cases := []struct {
		name      string
		appliesTo string
		key       string
	}{
		{name: "contact attribute", appliesTo: "contact", key: "contact_link"},
		{name: "internal key", appliesTo: "conversation", key: "github_issue"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, db, _ := newStoreFixture(t, "linked_issue_key_"+tc.name)
			db.MustExec(`INSERT INTO custom_attribute_definitions (name, description, applies_to, key, data_type)
				VALUES ('关联议题', '', $1, $2, 'text')`, tc.appliesTo, tc.key)
			if got := m.linkedIssueAttrKey(); got != "" {
				t.Fatalf("linked issue key = %q, want no match", got)
			}
		})
	}
}

func TestLinkedIssueAttrKeyMissingDefinitionIsNoop(t *testing.T) {
	m, _, _ := newStoreFixture(t, "linked_issue_key_missing")
	attrs := map[string]any{}
	setLinkedIssueAttr(attrs, m.linkedIssueAttrKey(), "https://issues.example.com/1")

	if len(attrs) != 0 {
		t.Fatalf("attributes = %v, want no mirror", attrs)
	}
}

func TestSetLinkedIssueAttrRequiresKeyAndURL(t *testing.T) {
	attrs := map[string]any{}
	setLinkedIssueAttr(attrs, "", "https://issues.example.com/1")
	setLinkedIssueAttr(attrs, "linked_issue", "")
	if len(attrs) != 0 {
		t.Fatalf("attributes = %v, want no mirror", attrs)
	}
}

func TestLinkedIssueAttrsRemoveAndRefresh(t *testing.T) {
	first := "https://gitlab.example.com/team/project/-/issues/1"
	remaining := "https://github.com/acme/project/issues/2"
	attrs := map[string]any{
		"gitlab_issue":       first,
		"gitlab_issues":      map[string]string{"team/project": first},
		"gitlab_project":     "team/project",
		"gitlab_issue_iid":   1,
		"github_issues":      map[string]any{"acme/project": remaining},
		"github_rule_issues": map[string]any{},
		"source":             "gitlab",
		"linked_issue":       first,
	}

	if !removeIssueURLFromAttrs(attrs, first) {
		t.Fatal("removing the stale URL reported no change")
	}
	if !refreshLinkedIssueAttr(attrs, "linked_issue", first) {
		t.Fatal("refreshing the mirror reported no change")
	}
	if got := attrs["linked_issue"]; got != remaining {
		t.Fatalf("mirrored issue = %v, want %s", got, remaining)
	}
	if attrs["source"] != "gitlab" {
		t.Fatalf("source was removed: %v", attrs)
	}
	if _, exists := attrs["gitlab_project"]; exists {
		t.Fatalf("gitlab_project was not removed: %v", attrs)
	}
	if _, exists := attrs["gitlab_issue_iid"]; exists {
		t.Fatalf("gitlab_issue_iid was not removed: %v", attrs)
	}

	removeIssueURLFromAttrs(attrs, remaining)
	if !refreshLinkedIssueAttr(attrs, "linked_issue", remaining) {
		t.Fatal("clearing the mirror reported no change")
	}
	if _, exists := attrs["linked_issue"]; exists {
		t.Fatalf("mirrored issue was not cleared: %v", attrs)
	}
}

func TestMergeCustomAttributesReadsLatestConversation(t *testing.T) {
	m, _, conversationUUID := newStoreFixture(t, "merge_latest_custom_attributes")
	store := &linkedIssueConversationStore{attrs: map[string]any{
		"manual": "keep",
		"source": "email",
	}}
	m.convo = store
	stale := cmodels.Conversation{
		UUID:             conversationUUID,
		CustomAttributes: json.RawMessage(`{"source":"stale"}`),
	}

	if err := m.mergeCustomAttributes(stale, map[string]any{"linked_issue": "https://issues.example.com/1"}); err != nil {
		t.Fatal(err)
	}

	if store.attrs["manual"] != "keep" || store.attrs["source"] != "email" {
		t.Fatalf("concurrent attributes were overwritten: %v", store.attrs)
	}
	if got := store.attrs["linked_issue"]; got != "https://issues.example.com/1" {
		t.Fatalf("linked issue = %v", got)
	}
}

func TestLinkedIssueAttrFallbackUsesPrimaryOrder(t *testing.T) {
	attrs := map[string]any{
		"gitlab_issue":  "https://gitlab.example.com/team/project/-/issues/9",
		"github_issue":  "https://github.com/acme/project/issues/3",
		"github_issues": map[string]any{"z/project": "https://github.com/z/project/issues/4"},
		"gitlab_issues": map[string]string{
			"z/project": "https://gitlab.example.com/z/project/-/issues/5",
			"a/project": "https://gitlab.example.com/a/project/-/issues/6",
		},
	}
	if got := primaryIssueURLFromAttrs(attrs); got != attrs["gitlab_issue"] {
		t.Fatalf("primary issue = %q, want legacy GitLab issue", got)
	}
	delete(attrs, "gitlab_issue")
	if got := primaryIssueURLFromAttrs(attrs); got != attrs["github_issue"] {
		t.Fatalf("primary issue = %q, want legacy GitHub issue", got)
	}
	delete(attrs, "github_issue")
	if got := primaryIssueURLFromAttrs(attrs); got != "https://gitlab.example.com/a/project/-/issues/6" {
		t.Fatalf("primary issue = %q, want lexicographically first GitLab issue", got)
	}
}

func TestGitLabOutboundMirrorsLinkedIssue(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "gitlab_outbound_linked_issue")
	db.MustExec(`INSERT INTO custom_attribute_definitions (name, description, applies_to, key, data_type)
		VALUES ('关联议题', '', 'conversation', 'linked_issue', 'text')`)
	store := &linkedIssueConversationStore{attrs: map[string]any{"source": "email"}}
	m.convo = store
	url := "https://gitlab.example.com/team/project/-/issues/5"

	m.addGitLabIssueToAttrs(cmodels.Conversation{UUID: conversationUUID}, "team/project", url)

	if got := store.attrs["linked_issue"]; got != url {
		t.Fatalf("linked issue = %v, want %s", got, url)
	}
}

func TestGitLabImportMirrorsLinkedIssue(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "gitlab_inbound_linked_issue")
	db.MustExec(`INSERT INTO custom_attribute_definitions (name, description, applies_to, key, data_type)
		VALUES ('关联议题', '', 'conversation', 'linked_issue', 'text')`)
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
	url := "https://gitlab.test/team/project/-/issues/7"
	if got := store.created[0].customAttributes["linked_issue"]; got != url {
		t.Fatalf("linked issue = %v, want %s", got, url)
	}
}

func TestGitLabAdoptionMirrorsLinkedIssue(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "gitlab_adopt_linked_issue")
	db.MustExec(`INSERT INTO custom_attribute_definitions (name, description, applies_to, key, data_type)
		VALUES ('关联议题', '', 'conversation', 'linked_issue', 'text')`)
	const issueURL = "https://gitlab.test/team/project/-/issues/7"
	db.MustExec(`UPDATE conversations SET custom_attributes = $1::jsonb WHERE uuid = $2`,
		`{"gitlab_issue":"`+issueURL+`"}`, conversationUUID)
	store := &linkedIssueConversationStore{
		fakeWebhookConversationStore: fakeWebhookConversationStore{uuid: conversationUUID},
		attrs:                        map[string]any{"gitlab_issue": issueURL},
	}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	m.statuses = fakeWebhookStatusStore{statuses: []smodels.Status{{ID: 3, Name: "Open"}}}
	server := gitlabIssueServer(t, openedIssueJSON)
	defer server.Close()

	if err := m.HandleGitLabWebhook(context.Background(), webhookConfig(server.URL), []byte(openedIssuePayload)); err != nil {
		t.Fatalf("HandleGitLabWebhook: %v", err)
	}

	if got := store.attrs["linked_issue"]; got != issueURL {
		t.Fatalf("linked issue = %v, want %s", got, issueURL)
	}
}

func TestGitLabExistingMappingRepairsLinkedIssue(t *testing.T) {
	m, _, conversationUUID := newStoreFixture(t, "gitlab_existing_mapping_mirror")
	m.db.MustExec(`INSERT INTO custom_attribute_definitions (name, description, applies_to, key, data_type)
		VALUES ('关联议题', '', 'conversation', 'linked_issue', 'text')`)
	const issueURL = "https://gitlab.example.com/team/project/-/issues/7"
	store := &linkedIssueConversationStore{attrs: map[string]any{
		"gitlab_issue": issueURL,
		"source":       "gitlab",
	}}
	m.convo = store
	if _, err := m.insertGitLabIssue(1, conversationUUID, "", "team/project", 7, issueURL, "opened", 0, ""); err != nil {
		t.Fatal(err)
	}

	m.importGitLabIssue(context.Background(), Config{}, nil, "team/project", gitlabIssue{
		IID:    7,
		WebURL: issueURL,
		State:  "opened",
	})

	if got := store.attrs["linked_issue"]; got != issueURL {
		t.Fatalf("linked issue = %v, want %s", got, issueURL)
	}
}

func TestGitHubOutboundMirrorsLinkedIssue(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "github_outbound_linked_issue")
	db.MustExec(`INSERT INTO custom_attribute_definitions (name, description, applies_to, key, data_type)
		VALUES ('关联议题', '', 'conversation', 'linked_issue', 'text')`)
	store := &linkedIssueConversationStore{attrs: map[string]any{}}
	m.convo = store
	url := "https://github.com/acme/project/issues/7"
	attrs := map[string]any{}

	if err := m.writeGitHubOutboundAttrs(cmodels.Conversation{UUID: conversationUUID}, attrs, "acme/project", "rule-a", githubIssue{Number: 7, HTMLURL: url}); err != nil {
		t.Fatal(err)
	}

	if got := store.attrs["linked_issue"]; got != url {
		t.Fatalf("linked issue = %v, want %s", got, url)
	}
	if got := githubRuleIssueAttrs(store.attrs)["rule-a"]; got != url {
		t.Fatalf("rule issue = %q, want %s", got, url)
	}
}

func TestGitHubImportMirrorsLinkedIssue(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "github_inbound_linked_issue")
	db.MustExec(`INSERT INTO custom_attribute_definitions (name, description, applies_to, key, data_type)
		VALUES ('关联议题', '', 'conversation', 'linked_issue', 'text')`)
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
	url := "https://github.com/acme/widgets/issues/3"
	if got := store.created[0].customAttributes["linked_issue"]; got != url {
		t.Fatalf("linked issue = %v, want %s", got, url)
	}
}

func TestGitHubMappingAdoptionMirrorsLinkedIssue(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "github_adopt_linked_issue")
	db.MustExec(`INSERT INTO custom_attribute_definitions (name, description, applies_to, key, data_type)
		VALUES ('关联议题', '', 'conversation', 'linked_issue', 'text')`)
	const issueURL = "https://github.com/acme/widgets/issues/3"
	db.MustExec(`UPDATE conversations SET custom_attributes = $1::jsonb WHERE uuid = $2`,
		`{"github_issue":"`+issueURL+`","github_repo":"acme/widgets"}`, conversationUUID)
	store := &linkedIssueConversationStore{
		fakeWebhookConversationStore: fakeWebhookConversationStore{uuid: conversationUUID},
		attrs: map[string]any{
			"github_issue": issueURL,
			"github_repo":  "acme/widgets",
		},
	}
	m.convo = store
	gh := &githubClient{c: &jsonClient{
		client:  integrationTestHTTPClient(http.HandlerFunc(gitHubEmptyComments)),
		baseURL: "http://github.test",
	}}

	m.discoverGitHubMappings(context.Background(), Config{GitHubRepositories: []string{"acme/widgets"}}, gh)

	if got := store.attrs["linked_issue"]; got != issueURL {
		t.Fatalf("linked issue = %v, want %s", got, issueURL)
	}
	issue, err := m.getGitHubIssue("acme/widgets", 3)
	if err != nil {
		t.Fatal(err)
	}
	if issue == nil || issue.ConversationUUID != conversationUUID || issue.IssueURL != issueURL {
		t.Fatalf("adopted mapping = %+v", issue)
	}
}

func TestGitHubExistingMappingRepairsLinkedIssue(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "github_existing_mapping_mirror")
	db.MustExec(`INSERT INTO custom_attribute_definitions (name, description, applies_to, key, data_type)
		VALUES ('关联议题', '', 'conversation', 'linked_issue', 'text')`)
	const issueURL = "https://github.com/acme/widgets/issues/3"
	db.MustExec(`UPDATE conversations SET custom_attributes = $1::jsonb WHERE uuid = $2`,
		`{"github_issue":"`+issueURL+`","github_repo":"acme/widgets"}`, conversationUUID)
	store := &linkedIssueConversationStore{attrs: map[string]any{
		"github_issue": issueURL,
		"github_repo":  "acme/widgets",
	}}
	m.convo = store
	if err := m.insertGitHubIssue("acme/widgets", "", 3, conversationUUID, issueURL, "open", 0, 0); err != nil {
		t.Fatal(err)
	}

	m.discoverGitHubMappings(context.Background(), Config{GitHubRepositories: []string{"acme/widgets"}}, &githubClient{})

	if got := store.attrs["linked_issue"]; got != issueURL {
		t.Fatalf("linked issue = %v, want %s", got, issueURL)
	}
}

func TestGitHubExistingMappingDoesNotMirrorIntoAnotherConversation(t *testing.T) {
	m, db, firstUUID := newStoreFixture(t, "github_existing_mapping_other_conversation")
	db.MustExec(`INSERT INTO custom_attribute_definitions (name, description, applies_to, key, data_type)
		VALUES ('关联议题', '', 'conversation', 'linked_issue', 'text')`)
	var secondUUID string
	if err := db.Get(&secondUUID, `INSERT INTO conversations (contact_id, inbox_id, status_id)
		SELECT contact_id, inbox_id, status_id FROM conversations WHERE uuid = $1 RETURNING uuid`, firstUUID); err != nil {
		t.Fatal(err)
	}
	const issueURL = "https://github.com/acme/widgets/issues/3"
	legacyAttrs := `{"github_issue":"` + issueURL + `","github_repo":"acme/widgets"}`
	db.MustExec(`UPDATE conversations SET custom_attributes = $1::jsonb WHERE uuid IN ($2, $3)`,
		legacyAttrs, firstUUID, secondUUID)
	store := &linkedIssueConversationMapStore{
		fakeWebhookConversationStore: fakeWebhookConversationStore{uuid: firstUUID},
		attrs: map[string]map[string]any{
			firstUUID:  {"github_issue": issueURL, "github_repo": "acme/widgets"},
			secondUUID: {"github_issue": issueURL, "github_repo": "acme/widgets"},
		},
	}
	m.convo = store
	if err := m.insertGitHubIssue("acme/widgets", "", 3, firstUUID, issueURL, "open", 0, 0); err != nil {
		t.Fatal(err)
	}

	m.discoverGitHubMappings(context.Background(), Config{GitHubRepositories: []string{"acme/widgets"}}, &githubClient{})

	if got := store.attrs[firstUUID]["linked_issue"]; got != issueURL {
		t.Fatalf("first conversation linked issue = %v, want %s", got, issueURL)
	}
	if got, exists := store.attrs[secondUUID]["linked_issue"]; exists {
		t.Fatalf("second conversation linked issue = %v, want no mirror from another conversation's mapping", got)
	}
}

func TestScionOutboundMirrorsLinkedIssue(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "scion_outbound_linked_issue")
	db.MustExec(`INSERT INTO custom_attribute_definitions (name, description, applies_to, key, data_type)
		VALUES ('关联议题', '', 'conversation', 'linked_issue', 'text')`)
	store := &linkedIssueConversationStore{attrs: map[string]any{}}
	m.convo = store
	url := "https://scion.example.com/team/project/issues/8"

	m.setScionAttrs(cmodels.Conversation{UUID: conversationUUID}, "team/project", 8, url)

	if got := store.attrs["linked_issue"]; got != url {
		t.Fatalf("linked issue = %v, want %s", got, url)
	}
}

func TestScionImportMirrorsLinkedIssue(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "scion_inbound_linked_issue")
	db.MustExec(`INSERT INTO custom_attribute_definitions (name, description, applies_to, key, data_type)
		VALUES ('关联议题', '', 'conversation', 'linked_issue', 'text')`)
	store := &fakeWebhookConversationStore{uuid: conversationUUID}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	sc := &scionClient{baseURL: "https://scion.example.com", repo: "team/project"}

	m.importScionIssue(context.Background(), Config{InboxID: 1}, sc, "team/project", scionIssue{
		Number: 8,
		Title:  "Scion issue",
		Body:   "body",
		Author: "alice",
		State:  "open",
	})

	if len(store.created) != 1 {
		t.Fatalf("created conversations = %d, want 1", len(store.created))
	}
	url := "https://scion.example.com/team/project/issues/8"
	if got := store.created[0].customAttributes["linked_issue"]; got != url {
		t.Fatalf("linked issue = %v, want %s", got, url)
	}
}

func TestScionAdoptionMirrorsLinkedIssue(t *testing.T) {
	m, _, conversationUUID := newStoreFixture(t, "scion_adopt_linked_issue")
	m.db.MustExec(`INSERT INTO custom_attribute_definitions (name, description, applies_to, key, data_type)
		VALUES ('关联议题', '', 'conversation', 'linked_issue', 'text')`)
	const issueURL = "https://scion.example.com/team/project/issues/8"
	store := &linkedIssueConversationStore{
		fakeWebhookConversationStore: fakeWebhookConversationStore{uuid: conversationUUID},
		attrs:                        map[string]any{"scion_issue": issueURL},
	}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	sc := &scionClient{
		baseURL: "https://scion.example.com",
		repo:    "team/project",
		c: &jsonClient{
			client:  integrationTestHTTPClient(http.HandlerFunc(gitHubEmptyComments)),
			baseURL: "https://scion.example.com/api/v1",
		},
	}

	m.adoptScionConversation(context.Background(), Config{}, sc, conversationUUID, "team/project", scionIssue{
		Number: 8,
		Title:  "Scion issue",
		Body:   "body",
		Author: "alice",
		State:  "open",
	})

	if got := store.attrs["linked_issue"]; got != issueURL {
		t.Fatalf("linked issue = %v, want %s", got, issueURL)
	}
}

func TestScionExistingMappingRepairsLinkedIssue(t *testing.T) {
	m, _, conversationUUID := newStoreFixture(t, "scion_existing_mapping_mirror")
	m.db.MustExec(`INSERT INTO custom_attribute_definitions (name, description, applies_to, key, data_type)
		VALUES ('关联议题', '', 'conversation', 'linked_issue', 'text')`)
	const issueURL = "https://scion.example.com/team/project/issues/8"
	store := &linkedIssueConversationStore{attrs: map[string]any{
		"scion_issue": issueURL,
	}}
	m.convo = store
	if _, err := m.insertScionIssue(1, conversationUUID, "", "team/project", 8, issueURL, "open", 0, 0, 0, ""); err != nil {
		t.Fatal(err)
	}
	sc := &scionClient{baseURL: "https://scion.example.com", repo: "team/project"}

	m.importScionIssue(context.Background(), Config{}, sc, "team/project", scionIssue{
		Number: 8,
		State:  "open",
	})

	if got := store.attrs["linked_issue"]; got != issueURL {
		t.Fatalf("linked issue = %v, want %s", got, issueURL)
	}
}

func TestClearScionAttrsRefreshesLinkedIssue(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "scion_clear_linked_issue")
	db.MustExec(`INSERT INTO custom_attribute_definitions (name, description, applies_to, key, data_type)
		VALUES ('关联议题', '', 'conversation', 'linked_issue', 'text')`)
	const (
		removedURL   = "https://scion.example.com/team/project/issues/8"
		remainingURL = "https://github.com/acme/project/issues/9"
	)
	store := &linkedIssueConversationStore{attrs: map[string]any{
		"scion_issue":        removedURL,
		"scion_repo":         "team/project",
		"scion_issue_number": 8,
		"github_issues":      map[string]any{"acme/project": remainingURL},
		"linked_issue":       removedURL,
		"source":             "scion",
	}}
	m.convo = store

	if err := m.clearScionAttrs(models.ScionIssue{
		ConversationUUID: conversationUUID,
		IssueURL:         removedURL,
	}); err != nil {
		t.Fatal(err)
	}

	if _, exists := store.attrs["scion_issue"]; exists {
		t.Fatalf("scion_issue was not removed: %v", store.attrs)
	}
	if _, exists := store.attrs["scion_repo"]; exists {
		t.Fatalf("scion_repo was not removed: %v", store.attrs)
	}
	if _, exists := store.attrs["scion_issue_number"]; exists {
		t.Fatalf("scion_issue_number was not removed: %v", store.attrs)
	}
	if got := store.attrs["linked_issue"]; got != remainingURL {
		t.Fatalf("linked issue = %v, want %s", got, remainingURL)
	}
	if store.attrs["source"] != "scion" {
		t.Fatalf("source was removed: %v", store.attrs)
	}
}

func TestClearScionAttrsFallsBackToCurrentURL(t *testing.T) {
	m, _, conversationUUID := newStoreFixture(t, "scion_clear_legacy_url")
	m.db.MustExec(`INSERT INTO custom_attribute_definitions (name, description, applies_to, key, data_type)
		VALUES ('关联议题', '', 'conversation', 'linked_issue', 'text')`)
	const issueURL = "https://scion.example.com/team/project/issues/8"
	store := &linkedIssueConversationStore{attrs: map[string]any{
		"scion_issue":  issueURL,
		"linked_issue": issueURL,
	}}
	m.convo = store

	if err := m.clearScionAttrs(models.ScionIssue{ConversationUUID: conversationUUID}); err != nil {
		t.Fatal(err)
	}

	if _, exists := store.attrs["scion_issue"]; exists {
		t.Fatalf("scion_issue was not removed: %v", store.attrs)
	}
	if _, exists := store.attrs["linked_issue"]; exists {
		t.Fatalf("linked issue was not cleared: %v", store.attrs)
	}
}

func gitHubEmptyComments(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte("[]"))
}
