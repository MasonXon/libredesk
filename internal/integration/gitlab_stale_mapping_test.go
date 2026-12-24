package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/integration/models"
)

type staleMappingConversationStore struct {
	fakeWebhookConversationStore
	attrs map[string]any
}

func (s *staleMappingConversationStore) GetConversation(_ int, uuid, _ string) (cmodels.Conversation, error) {
	raw, err := json.Marshal(s.attrs)
	if err != nil {
		return cmodels.Conversation{}, err
	}
	return cmodels.Conversation{UUID: uuid, CustomAttributes: raw}, nil
}

func (s *staleMappingConversationStore) UpdateConversationCustomAttributes(_ string, attrs map[string]any) error {
	s.attrs = attrs
	return nil
}

func TestRemoveStaleGitLabMapping(t *testing.T) {
	const (
		project = "team/project"
		uuid    = "d3f1a2b4-5c6d-4e7f-8a9b-0c1d2e3f4a5b"
		url     = "https://gitlab.example.com/team/project/-/issues/3"
	)

	cases := []struct {
		name        string
		projectCode int
		wantMapped  bool
		wantAttr    bool
	}{
		{name: "deleted issue unlinks mapping", projectCode: http.StatusOK},
		{name: "project access failure keeps mapping", projectCode: http.StatusNotFound, wantMapped: true, wantAttr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, db, conversationUUID := newStoreFixture(t, "stale_gitlab_"+tc.name)
			db.MustExec(`INSERT INTO custom_attribute_definitions (name, description, applies_to, key, data_type)
				VALUES ('关联议题', '', 'conversation', 'linked_issue', 'text')`)
			m.convo = &staleMappingConversationStore{
				attrs: map[string]any{
					"gitlab_issue":     url,
					"gitlab_issues":    map[string]any{project: url},
					"gitlab_project":   project,
					"gitlab_issue_iid": 3,
					"linked_issue":     url,
					"source":           "gitlab",
				},
			}
			issue, err := m.insertGitLabIssue(1, conversationUUID, "", project, 3, url, "opened", 0, "")
			if err != nil {
				t.Fatal(err)
			}
			gl := newGitLabClient(Config{GitLabBaseURL: "http://gitlab.test", GitLabToken: "token"}, project)
			gl.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.projectCode)
			}))

			m.removeStaleGitLabMapping(context.Background(), gl, models.GitLabIssue{
				ID:               issue.ID,
				ConversationUUID: conversationUUID,
				Project:          project,
				IssueIID:         3,
				IssueURL:         url,
			})

			var mappings int
			if err := db.Get(&mappings, `SELECT COUNT(*) FROM integration_gitlab_issues WHERE conversation_uuid = $1`, conversationUUID); err != nil {
				t.Fatal(err)
			}
			if (mappings > 0) != tc.wantMapped {
				t.Fatalf("mappings = %d, want mapped=%v", mappings, tc.wantMapped)
			}
			attrs := m.convo.(*staleMappingConversationStore).attrs
			if _, ok := attrs["gitlab_issue"]; ok != tc.wantAttr {
				t.Fatalf("gitlab_issue present = %v, want %v", ok, tc.wantAttr)
			}
			if _, ok := gitLabIssueAttrs(attrs)[project]; ok != tc.wantAttr {
				t.Fatalf("gitlab_issues entry present = %v, want %v", ok, tc.wantAttr)
			}
			if _, ok := attrs["linked_issue"]; ok != tc.wantAttr {
				t.Fatalf("linked_issue present = %v, want %v", ok, tc.wantAttr)
			}
			if _, ok := attrs["gitlab_project"]; ok != tc.wantAttr {
				t.Fatalf("gitlab_project present = %v, want %v", ok, tc.wantAttr)
			}
			if _, ok := attrs["gitlab_issue_iid"]; ok != tc.wantAttr {
				t.Fatalf("gitlab_issue_iid present = %v, want %v", ok, tc.wantAttr)
			}
			if attrs["source"] != "gitlab" {
				t.Fatalf("unrelated attribute lost: %v", attrs)
			}
		})
	}
}

func TestRemoveStaleGitLabMappingFallsBackToLegacyURL(t *testing.T) {
	m, _, conversationUUID := newStoreFixture(t, "stale_gitlab_legacy_url")
	m.db.MustExec(`INSERT INTO custom_attribute_definitions (name, description, applies_to, key, data_type)
		VALUES ('关联议题', '', 'conversation', 'linked_issue', 'text')`)
	const issueURL = "https://gitlab.example.com/team/project/-/issues/3"
	m.convo = &staleMappingConversationStore{attrs: map[string]any{
		"gitlab_issue":     issueURL,
		"gitlab_project":   "team/project",
		"gitlab_issue_iid": 3,
		"linked_issue":     issueURL,
	}}
	issue, err := m.insertGitLabIssue(1, conversationUUID, "", "team/project", 3, issueURL, "opened", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	gl := newGitLabClient(Config{GitLabBaseURL: "http://gitlab.test", GitLabToken: "token"}, "team/project")
	gl.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	m.removeStaleGitLabMapping(context.Background(), gl, models.GitLabIssue{
		ID:               issue.ID,
		ConversationUUID: conversationUUID,
		Project:          "team/project",
		IssueIID:         3,
	})

	attrs := m.convo.(*staleMappingConversationStore).attrs
	if len(attrs) != 0 {
		t.Fatalf("stale GitLab attributes remain: %v", attrs)
	}
}

func TestRemoveStaleGitLabMappingFallsBackToRemainingIssue(t *testing.T) {
	m, _, conversationUUID := newStoreFixture(t, "stale_gitlab_fallback")
	m.db.MustExec(`INSERT INTO custom_attribute_definitions (name, description, applies_to, key, data_type)
		VALUES ('关联议题', '', 'conversation', 'linked_issue', 'text')`)
	const (
		removedURL   = "https://gitlab.example.com/team/project/-/issues/3"
		remainingURL = "https://gitlab.example.com/team/other/-/issues/4"
	)
	m.convo = &staleMappingConversationStore{attrs: map[string]any{
		"gitlab_issue": removedURL,
		"gitlab_issues": map[string]any{
			"team/project": removedURL,
			"team/other":   remainingURL,
		},
		"linked_issue": removedURL,
		"source":       "gitlab",
	}}
	issue, err := m.insertGitLabIssue(1, conversationUUID, "rule-a", "team/project", 3, removedURL, "opened", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.insertGitLabIssue(1, conversationUUID, "rule-b", "team/other", 4, remainingURL, "opened", 0, ""); err != nil {
		t.Fatal(err)
	}
	gl := newGitLabClient(Config{GitLabBaseURL: "http://gitlab.test", GitLabToken: "token"}, "team/project")
	gl.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	m.removeStaleGitLabMapping(context.Background(), gl, models.GitLabIssue{
		ID:               issue.ID,
		ConversationUUID: conversationUUID,
		Project:          "team/project",
		IssueIID:         3,
		IssueURL:         removedURL,
	})

	attrs := m.convo.(*staleMappingConversationStore).attrs
	if got := attrs["linked_issue"]; got != remainingURL {
		t.Fatalf("linked issue = %v, want %s", got, remainingURL)
	}
	if _, ok := attrs["gitlab_issue"]; ok {
		t.Fatalf("removed legacy issue remains: %v", attrs)
	}
	issues := gitLabIssueAttrs(attrs)
	if _, ok := issues["team/project"]; ok {
		t.Fatalf("removed project issue remains: %v", issues)
	}
	if issues["team/other"] != remainingURL {
		t.Fatalf("remaining issue = %v, want %s", issues["team/other"], remainingURL)
	}
}

func TestDeleteGitLabIssueQueryFencedByID(t *testing.T) {
	stmt := sqlStatement(t, "delete-gitlab-issue")
	requireContains(t, stmt, "WHERE id = $1")
}
