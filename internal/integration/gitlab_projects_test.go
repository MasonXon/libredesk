package integration

import (
	"context"
	"testing"

	"github.com/zerodha/logf"
)

// TestGitLabIssueBelongsToEachConfiguredProject covers an instance that syncs
// several projects: an issue belongs to the project whose path it is under,
// and not to a sibling project of the same instance.
func TestGitLabIssueBelongsToEachConfiguredProject(t *testing.T) {
	cfg := Config{
		GitLabBaseURL:  "https://gitlab.com",
		GitLabProjects: []string{"team/alpha", "team/beta"},
	}

	for _, project := range cfg.GitLabProjects {
		issueURL := "https://gitlab.com/" + project + "/-/issues/1"
		if !gitlabIssueBelongsTo(cfg, project, issueURL) {
			t.Fatalf("issue %q does not belong to %s", issueURL, project)
		}
	}

	if gitlabIssueBelongsTo(cfg, "team/alpha", "https://gitlab.com/team/beta/-/issues/2") {
		t.Fatalf("a sibling project's issue was claimed")
	}
	if gitlabIssueBelongsTo(cfg, "team/alpha", "https://gitlab.com/team/gamma/-/issues/3") {
		t.Fatalf("an unconfigured project's issue was claimed")
	}
}

// TestGitLabWebhookAcceptsEachConfiguredProject covers the webhook project
// check against a multi-project instance.
func TestGitLabWebhookAcceptsEachConfiguredProject(t *testing.T) {
	lo := logf.New(logf.Opts{})
	m := &Manager{lo: &lo}
	cfg := Config{GitLabEnabled: true, GitLabProjects: []string{"team/alpha", "team/beta"}}

	for _, project := range cfg.GitLabProjects {
		body := []byte(`{"object_kind":"issue","project":{"path_with_namespace":"` + project + `"},"object_attributes":{"action":"open","iid":1}}`)
		if err := m.HandleGitLabWebhook(context.Background(), cfg, body); err != nil {
			t.Fatalf("webhook for project %s returned an error: %v", project, err)
		}
	}
}
