package integration

import (
	"context"
	"testing"

	"github.com/zerodha/logf"
)

func TestGitLabIssueBelongsToInstance(t *testing.T) {
	cases := []struct {
		name    string
		cfg     Config
		url     string
		belongs bool
	}{
		{
			name:    "matching host and project",
			cfg:     Config{GitLabBaseURL: "https://gitlab.com", GitLabProjects: []string{"team/project"}},
			url:     "https://gitlab.com/team/project/-/issues/7",
			belongs: true,
		},
		{
			name:    "matching self-hosted base path",
			cfg:     Config{GitLabBaseURL: "https://git.example.com/gitlab", GitLabProjects: []string{"team/project"}},
			url:     "https://git.example.com/gitlab/team/project/-/issues/7",
			belongs: true,
		},
		{
			name:    "another host",
			cfg:     Config{GitLabBaseURL: "https://gitlab.com", GitLabProjects: []string{"team/project"}},
			url:     "https://gitlab.example.com/team/project/-/issues/7",
			belongs: false,
		},
		{
			name:    "another project",
			cfg:     Config{GitLabBaseURL: "https://gitlab.com", GitLabProjects: []string{"team/project"}},
			url:     "https://gitlab.com/team/other/-/issues/7",
			belongs: false,
		},
		{
			name:    "similar project prefix",
			cfg:     Config{GitLabBaseURL: "https://gitlab.com", GitLabProjects: []string{"team/project"}},
			url:     "https://gitlab.com/team/project-other/-/issues/7",
			belongs: false,
		},
		{
			name:    "not an issue path",
			cfg:     Config{GitLabBaseURL: "https://gitlab.com", GitLabProjects: []string{"team/project"}},
			url:     "https://gitlab.com/team/project/-/merge_requests/7",
			belongs: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := gitlabIssueBelongsTo(tc.cfg, tc.cfg.GitLabProjects[0], tc.url); got != tc.belongs {
				t.Fatalf("gitlabIssueBelongsTo() = %v, want %v", got, tc.belongs)
			}
		})
	}
}

func TestGitLabWebhookIgnoresOtherProject(t *testing.T) {
	lo := logf.New(logf.Opts{})
	m := &Manager{lo: &lo}
	cfg := Config{GitLabEnabled: true, GitLabProjects: []string{"team/project"}}
	body := []byte(`{"object_kind":"issue","project":{"path_with_namespace":"team/other"}}`)

	if err := m.HandleGitLabWebhook(context.Background(), cfg, body); err != nil {
		t.Fatalf("webhook for another project returned an error: %v", err)
	}
}

func TestGitHubWebhookIgnoresOtherRepo(t *testing.T) {
	lo := logf.New(logf.Opts{})
	m := &Manager{lo: &lo}
	cfg := Config{GitHubEnabled: true, GitHubRepositories: []string{"acme/widgets"}}
	body := []byte(`{"action":"opened","repository":{"full_name":"acme/other"},"issue":{"number":1}}`)

	if err := m.HandleGitHubWebhook(context.Background(), cfg, "issues", body); err != nil {
		t.Fatalf("webhook for another repository returned an error: %v", err)
	}
}
