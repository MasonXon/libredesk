package integration

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// sqlStatement returns the body of a named query in queries.sql. There is no
// database in the test environment, so these tests guard the parts of the SQL
// that carry idempotency guarantees: a removed clause would otherwise only be
// caught by a duplicate issue or a replayed history in production.
func sqlStatement(t *testing.T, name string) string {
	t.Helper()

	raw, err := os.ReadFile("queries.sql")
	if err != nil {
		t.Fatalf("reading queries.sql: %v", err)
	}

	lines := strings.Split(string(raw), "\n")
	start := -1
	for i, line := range lines {
		if strings.TrimSpace(line) == "-- name: "+name {
			start = i
			break
		}
	}
	if start == -1 {
		t.Fatalf("query %q not found in queries.sql", name)
	}

	end := len(lines)
	for i := start + 1; i < len(lines); i++ {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "-- name: ") {
			end = i
			break
		}
	}
	return strings.Join(lines[start+1:end], "\n")
}

func requireContains(t *testing.T, stmt, want string) {
	t.Helper()
	if !strings.Contains(stmt, want) {
		t.Fatalf("statement is missing %q:\n%s", want, stmt)
	}
}

func TestRuleMappingQueriesUseEveryArgument(t *testing.T) {
	tests := []struct {
		name  string
		count int
	}{
		{name: "get-gitlab-issue-by-conversation", count: 3},
		{name: "insert-gitlab-issue", count: 9},
		{name: "claim-gitlab-issue", count: 5},
		{name: "take-gitlab-claim", count: 6},
		{name: "delete-gitlab-claim", count: 4},
		{name: "get-github-issue", count: 2},
		{name: "insert-github-issue", count: 8},
		{name: "claim-github-issue", count: 6},
		{name: "take-github-claim", count: 7},
		{name: "update-github-issue-state", count: 5},
		{name: "update-github-mapped-status", count: 4},
		{name: "update-github-issue-cursors", count: 6},
		{name: "update-github-issue-conversation", count: 5},
		{name: "refresh-github-claim", count: 4},
		{name: "delete-github-issue", count: 4},
	}

	placeholder := regexp.MustCompile(`\$(\d+)`)
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stmt := sqlStatement(t, tc.name)
			numbers := placeholder.FindAllStringSubmatch(stmt, -1)
			seen := make(map[string]bool, tc.count)
			for _, match := range numbers {
				seen[match[1]] = true
			}
			for index := 1; index <= tc.count; index++ {
				number := strconv.Itoa(index)
				if !seen[number] {
					t.Fatalf("statement is missing $%s:\n%s", number, stmt)
				}
			}
			if len(seen) != tc.count {
				t.Fatalf("statement has %d distinct placeholders, want %d:\n%s", len(seen), tc.count, stmt)
			}
		})
	}
}

func TestInsertGitLabIssueKeepsCursorAndFencesClaim(t *testing.T) {
	stmt := sqlStatement(t, "insert-gitlab-issue")

	// Adopting an issue must never move its note cursor backwards, otherwise
	// the whole note history is replayed into the conversation.
	requireContains(t, stmt, "GREATEST(integration_gitlab_issues.last_note_id, EXCLUDED.last_note_id)")

	// Only the attempt that owns the pending claim may turn it into a mapping.
	requireContains(t, stmt, "integration_gitlab_issues.issue_iid = 0")
	requireContains(t, stmt, "integration_gitlab_issues.claim_token IS NOT DISTINCT FROM NULLIF($9, '')")

	// The claim itself is released once the mapping exists.
	requireContains(t, stmt, "claim_token = NULL")
}

func TestGitHubMappingWritesAreFencedByClaimToken(t *testing.T) {
	link := sqlStatement(t, "update-github-issue-conversation")
	requireContains(t, link, "claim_token IS NOT DISTINCT FROM NULLIF($5, '')")

	del := sqlStatement(t, "delete-github-issue")
	requireContains(t, del, "claim_token = $4")

	refresh := sqlStatement(t, "refresh-github-claim")
	requireContains(t, refresh, "conversation_uuid IS NULL")
	requireContains(t, refresh, "claim_token = $4")
}

func TestScionCursorClearsSummaryKeysOnlyOnStateEdges(t *testing.T) {
	stmt := sqlStatement(t, "update-scion-issue-cursor")
	requireContains(t, stmt, "close_summary_key = CASE WHEN $5 <> 'closed' AND issue_state = 'closed' THEN '' ELSE close_summary_key END")
	requireContains(t, stmt, "reopen_summary_key = CASE WHEN $5 = 'closed' AND issue_state <> 'closed' THEN '' ELSE reopen_summary_key END")
}
