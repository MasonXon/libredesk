package integration

import (
	"os"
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

func TestInsertGitLabIssueKeepsCursorAndFencesClaim(t *testing.T) {
	stmt := sqlStatement(t, "insert-gitlab-issue")

	// Adopting an issue must never move its note cursor backwards, otherwise
	// the whole note history is replayed into the conversation.
	requireContains(t, stmt, "GREATEST(integration_gitlab_issues.last_note_id, EXCLUDED.last_note_id)")

	// Only the attempt that owns the pending claim may turn it into a mapping.
	requireContains(t, stmt, "integration_gitlab_issues.issue_iid = 0")
	requireContains(t, stmt, "integration_gitlab_issues.claim_token IS NOT DISTINCT FROM NULLIF($8, '')")

	// The claim itself is released once the mapping exists.
	requireContains(t, stmt, "claim_token = NULL")
}

func TestGitHubMappingWritesAreFencedByClaimToken(t *testing.T) {
	link := sqlStatement(t, "update-github-issue-conversation")
	requireContains(t, link, "claim_token IS NOT DISTINCT FROM NULLIF($4, '')")

	del := sqlStatement(t, "delete-github-issue")
	requireContains(t, del, "claim_token = $3")

	refresh := sqlStatement(t, "refresh-github-claim")
	requireContains(t, refresh, "conversation_uuid IS NULL")
	requireContains(t, refresh, "claim_token = $3")
}
