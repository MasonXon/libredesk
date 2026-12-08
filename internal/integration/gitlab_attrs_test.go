package integration

import "testing"

func TestGitLabOutboundAttrsKeepEachProject(t *testing.T) {
	attrs := map[string]any{}
	issues := gitLabIssueAttrs(attrs)
	issues["team/a"] = "https://gitlab.example.com/team/a/-/issues/1"
	issues["team/b"] = "https://gitlab.example.com/team/b/-/issues/2"
	attrs["gitlab_issues"] = issues
	attrs["gitlab_project"] = "team/a"
	attrs["gitlab_issue"] = issues["team/a"]

	if got := attrs["gitlab_issue"]; got != "https://gitlab.example.com/team/a/-/issues/1" {
		t.Fatalf("legacy gitlab_issue = %v", got)
	}
	stored := gitLabIssueAttrs(attrs)
	if stored["team/a"] != "https://gitlab.example.com/team/a/-/issues/1" || stored["team/b"] != "https://gitlab.example.com/team/b/-/issues/2" {
		t.Fatalf("gitlab_issues = %v, want both projects", issues)
	}
}

func TestGitLabOutboundAttrsReadLegacyValue(t *testing.T) {
	attrs := map[string]any{
		"gitlab_project": "team/legacy",
		"gitlab_issue":   "https://gitlab.example.com/team/legacy/-/issues/3",
	}
	project, url := firstGitLabIssueAttr(attrs)
	if project != "team/legacy" || url != "https://gitlab.example.com/team/legacy/-/issues/3" {
		t.Fatalf("legacy attr = %q %q", project, url)
	}
}
