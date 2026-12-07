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
		uuid    = "stale-mapping-conversation"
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
			m.convo = &staleMappingConversationStore{
				attrs: map[string]any{"gitlab_issue": url, "source": "gitlab"},
			}
			conversationUUID = uuid
			if _, err := m.insertGitLabIssue(conversationUUID, project, 3, url, "opened", 0, ""); err != nil {
				t.Fatal(err)
			}
			gl := newGitLabClient(Config{GitLabBaseURL: "http://gitlab.test", GitLabToken: "token"}, project)
			gl.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.projectCode)
			}))

			m.removeStaleGitLabMapping(context.Background(), gl, models.GitLabIssue{
				ConversationUUID: conversationUUID,
				Project:          project,
				IssueIID:         3,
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
			if attrs["source"] != "gitlab" {
				t.Fatalf("unrelated attribute lost: %v", attrs)
			}
		})
	}
}

func TestDeleteGitLabIssueQueryFencedByConversation(t *testing.T) {
	stmt := sqlStatement(t, "delete-gitlab-issue")
	requireContains(t, stmt, "conversation_uuid = $1")
	requireContains(t, stmt, "issue_iid = $2")
}
