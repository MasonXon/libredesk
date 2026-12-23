package integration

import "testing"

func TestGitHubOutboundAttrsKeepEachRepository(t *testing.T) {
	attrs := map[string]any{}
	writeGitHubIssueAttr(attrs, "acme/a", "https://github.com/acme/a/issues/1", 1, "")
	setGitHubPendingAttr(attrs, "acme/b")

	writeGitHubIssueAttr(attrs, "acme/b", "https://github.com/acme/b/issues/2", 2, "")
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
	writeGitHubIssueAttr(attrs, "acme/a", "https://github.com/acme/a/issues/1", 1, "")
	writeGitHubIssueAttr(attrs, "acme/b", "https://github.com/acme/b/issues/2", 2, "")
	setGitHubPendingAttr(attrs, "acme/a")

	clearGitHubIssueAttr(attrs, "acme/a", "")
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

func TestGitHubRuleOutboundAttrsKeepRuleIssuesSeparate(t *testing.T) {
	attrs := map[string]any{}
	firstKey := githubOutboundAttrKey("acme/a", "rule-a")
	secondKey := githubOutboundAttrKey("acme/a", "rule-b")
	setGitHubPendingAttr(attrs, firstKey)
	setGitHubPendingAttr(attrs, secondKey)
	if !githubPendingAttr(attrs, "acme/a", "rule-a") || !githubPendingAttr(attrs, "acme/a", "rule-b") {
		t.Fatalf("pending markers = %v, want both rules", githubPendingAttrs(attrs))
	}

	writeRuleGitHubIssueAttr(attrs, "acme/a", "rule-a", "https://github.com/acme/a/issues/1", 1, "")
	clearGitHubPendingAttr(attrs, firstKey)
	writeRuleGitHubIssueAttr(attrs, "acme/a", "rule-b", "https://github.com/acme/a/issues/2", 2, "")
	clearGitHubPendingAttr(attrs, secondKey)

	if got := githubRuleIssueAttrs(attrs); got[firstKey] != "https://github.com/acme/a/issues/1" || got[secondKey] != "https://github.com/acme/a/issues/2" {
		t.Fatalf("rule issues = %v", got)
	}
	if url, number := firstRuleGitHubIssueAttr(attrs, "rule-b"); url != "https://github.com/acme/a/issues/2" || number != 2 {
		t.Fatalf("rule-b issue = %q#%d", url, number)
	}
	if current, _ := attrs["github_repo"].(string); current != "acme/a" {
		t.Fatalf("legacy github_repo = %q, want acme/a", current)
	}
	if url, _ := attrs["github_issue"].(string); url != "https://github.com/acme/a/issues/1" {
		t.Fatalf("legacy github_issue = %q", url)
	}
	if repo, number := firstGitHubIssueAttr(attrs); repo != "acme/a" || number != 1 {
		t.Fatalf("first attr = %q#%d", repo, number)
	}
	if issues := githubIssueAttrs(attrs); issues[firstKey] != "" || issues[secondKey] != "" {
		t.Fatalf("legacy issues carry a rule key: %v", issues)
	}
	if len(githubPendingAttrs(attrs)) != 0 {
		t.Fatalf("pending markers = %v, want none", githubPendingAttrs(attrs))
	}
}

func TestClearGitHubIssueAttrRefreshesLinkedIssue(t *testing.T) {
	attrs := map[string]any{"linked_issue": ""}
	writeGitHubIssueAttr(attrs, "acme/a", "https://github.com/acme/a/issues/1", 1, "linked_issue")
	writeGitHubIssueAttr(attrs, "acme/b", "https://github.com/acme/b/issues/2", 2, "")

	clearGitHubIssueAttr(attrs, "acme/a", "linked_issue")

	if got := attrs["linked_issue"]; got != "https://github.com/acme/b/issues/2" {
		t.Fatalf("linked issue = %v, want the remaining repository issue", got)
	}
	if got := attrs["github_repo"]; got != "acme/b" {
		t.Fatalf("legacy repo = %v, want acme/b", got)
	}
}

func TestClearGitHubIssueAttrUsesLegacyURLForLinkedIssue(t *testing.T) {
	attrs := map[string]any{
		"github_repo":         "acme/a",
		"github_issue":        "https://github.com/acme/a/issues/1",
		"github_issue_number": 1,
		"linked_issue":        "https://github.com/acme/a/issues/1",
	}

	clearGitHubIssueAttr(attrs, "acme/a", "linked_issue")

	if _, exists := attrs["linked_issue"]; exists {
		t.Fatalf("linked issue was not cleared: %v", attrs)
	}
	if _, exists := attrs["github_issue"]; exists {
		t.Fatalf("legacy issue was not cleared: %v", attrs)
	}
}
