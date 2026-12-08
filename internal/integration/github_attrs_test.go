package integration

import "testing"

func TestGitHubOutboundAttrsKeepEachRepository(t *testing.T) {
	attrs := map[string]any{}
	writeGitHubIssueAttr(attrs, "acme/a", "https://github.com/acme/a/issues/1", 1)
	setGitHubPendingAttr(attrs, "acme/b")

	writeGitHubIssueAttr(attrs, "acme/b", "https://github.com/acme/b/issues/2", 2)
	clearGitHubPendingAttr(attrs, "acme/b")

	issues := githubIssueAttrs(attrs)
	if issues["acme/a"] != "https://github.com/acme/a/issues/1" || issues["acme/b"] != "https://github.com/acme/b/issues/2" {
		t.Fatalf("issues = %v, want both repositories", issues)
	}
	if numbers := githubIssueNumberAttrs(attrs); numbers["acme/a"] != 1 || numbers["acme/b"] != 2 {
		t.Fatalf("issue numbers = %v", numbers)
	}
	if len(githubPendingAttrs(attrs)) != 0 {
		t.Fatalf("pending markers = %v, want none", githubPendingAttrs(attrs))
	}
}

func TestGitHubOutboundAttrsReadLegacyValues(t *testing.T) {
	attrs := map[string]any{
		"github_repo":         "acme/legacy",
		"github_issue":        "https://github.com/acme/legacy/issues/3",
		"github_issue_number": 3,
	}
	repo, number := firstGitHubIssueAttr(attrs)
	if repo != "acme/legacy" || number != 3 {
		t.Fatalf("legacy attr = %q#%d, want acme/legacy#3", repo, number)
	}
	if pending := githubPendingAttrs(map[string]any{"github_issue_pending": "acme/other"}); !pending["acme/other"] {
		t.Fatalf("legacy pending marker = %v", pending)
	}
}

func TestGitHubOutboundAttrsClearOnlyOneRepository(t *testing.T) {
	attrs := map[string]any{}
	writeGitHubIssueAttr(attrs, "acme/a", "https://github.com/acme/a/issues/1", 1)
	writeGitHubIssueAttr(attrs, "acme/b", "https://github.com/acme/b/issues/2", 2)
	setGitHubPendingAttr(attrs, "acme/a")

	clearGitHubIssueAttr(attrs, "acme/a")
	clearGitHubPendingAttr(attrs, "acme/a")

	issues := githubIssueAttrs(attrs)
	if _, ok := issues["acme/a"]; ok {
		t.Fatalf("issue for acme/a was not removed: %v", issues)
	}
	if issues["acme/b"] != "https://github.com/acme/b/issues/2" {
		t.Fatalf("issue for acme/b was removed: %v", issues)
	}
	if current, _ := attrs["github_repo"].(string); current != "acme/b" {
		t.Fatalf("legacy github_repo = %q, want acme/b", current)
	}
}
