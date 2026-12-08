package integration

import (
	"strconv"
	"testing"

	"github.com/abhinavxd/libredesk/internal/dbutil"
	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/jmoiron/sqlx"
	"github.com/zerodha/logf"
)

// newStoreFixture runs a manager over a disposable database holding one
// conversation, so the claim and mapping statements execute against real SQL
// instead of a string comparison.
func newStoreFixture(t *testing.T, name string) (*Manager, *sqlx.DB, string) {
	t.Helper()

	db := testutil.NewDB(t, name)

	var userID int
	if err := db.Get(&userID, `INSERT INTO users (type, email, first_name, last_name)
		VALUES ('contact', 'contact@example.com', 'Contact', '') RETURNING id`); err != nil {
		t.Fatalf("creating contact: %v", err)
	}
	var inboxID int
	if err := db.Get(&inboxID, `INSERT INTO inboxes (name, channel) VALUES ('Test', 'email') RETURNING id`); err != nil {
		t.Fatalf("creating inbox: %v", err)
	}
	var conversationUUID string
	if err := db.Get(&conversationUUID, `INSERT INTO conversations (contact_id, inbox_id, status_id)
		VALUES ($1, $2, (SELECT id FROM conversation_statuses LIMIT 1)) RETURNING uuid`, userID, inboxID); err != nil {
		t.Fatalf("creating conversation: %v", err)
	}

	lo := logf.New(logf.Opts{})
	m, err := New(Opts{DB: db, Lo: &lo})
	if err != nil {
		t.Fatalf("creating manager: %v", err)
	}
	return m, db, conversationUUID
}

// TestGitLabClaimRecoveryKeepsBaseline covers the crash window of a GitLab
// import: the claim is taken over, the stale attempt is fenced out, and the
// adopted issue keeps the note cursor computed from its existing notes so the
// history is not replayed into the conversation.
func TestGitLabClaimRecoveryKeepsBaseline(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "gitlab_claim_recovery")
	const project = "team/project"

	first, owned, recovered, err := m.acquireGitLabClaim(1, conversationUUID, "", project)
	if err != nil || !owned || recovered || first == nil || first.ClaimToken == "" {
		t.Fatalf("first claim: claim=%+v owned=%v recovered=%v err=%v", first, owned, recovered, err)
	}

	// A live claim belongs to its attempt and must not be taken over.
	if claim, owned, _, err := m.acquireGitLabClaim(1, conversationUUID, "", project); err != nil || owned || claim != nil {
		t.Fatalf("live claim taken over: claim=%+v owned=%v err=%v", claim, owned, err)
	}

	// Simulate a crash that had already adopted an issue with 42 notes.
	db.MustExec(`UPDATE integration_gitlab_issues
		SET claimed_at = NOW() - interval '1 hour', last_note_id = 42
		WHERE conversation_uuid = $1`, conversationUUID)

	second, owned, recovered, err := m.acquireGitLabClaim(1, conversationUUID, "", project)
	if err != nil || !owned || !recovered || second == nil {
		t.Fatalf("recovery: claim=%+v owned=%v recovered=%v err=%v", second, owned, recovered, err)
	}
	if second.ClaimToken == first.ClaimToken {
		t.Fatal("a recovered claim must carry a fresh token")
	}

	// The crashed attempt can no longer turn its claim into a mapping.
	if got, err := m.insertGitLabIssue(1, conversationUUID, "", project, 7, "https://gitlab.example.com/team/project/-/issues/7", "opened", 42, first.ClaimToken); err != nil || got != nil {
		t.Fatalf("stale attempt linked the issue: issue=%+v err=%v", got, err)
	}

	// Even when the recovered attempt reports an older baseline, the cursor must
	// only move forward.
	linked, err := m.insertGitLabIssue(1, conversationUUID, "", project, 7, "https://gitlab.example.com/team/project/-/issues/7", "opened", 10, second.ClaimToken)
	if err != nil || linked == nil {
		t.Fatalf("link: issue=%+v err=%v", linked, err)
	}
	if linked.IssueIID != 7 || linked.LastNoteID != 42 || linked.ClaimToken != "" {
		t.Fatalf("mapping=%+v, want iid=7 cursor=42 and a released claim", linked)
	}

	// A repeated event on a linked conversation must not re-adopt the issue.
	if got, err := m.insertGitLabIssue(1, conversationUUID, "", project, 7, "https://gitlab.example.com/team/project/-/issues/7", "opened", 0, ""); err != nil || got != nil {
		t.Fatalf("linked mapping was overwritten: issue=%+v err=%v", got, err)
	}
}

// TestGitLabClaimRetargetsStaleProject covers an instance whose admin switched
// the project: a pending claim made against the old project must be taken over
// under the new one instead of blocking the conversation forever.
func TestGitLabClaimRetargetsStaleProject(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "gitlab_claim_retarget")
	const (
		oldProject = "old/project"
		newProject = "new/project"
	)

	first, owned, _, err := m.acquireGitLabClaim(1, conversationUUID, "", oldProject)
	if err != nil || !owned || first == nil || first.Project != oldProject {
		t.Fatalf("first claim: claim=%+v owned=%v err=%v", first, owned, err)
	}

	// A live claim is still owned by its attempt, whatever project it names.
	if claim, owned, _, err := m.acquireGitLabClaim(1, conversationUUID, "", newProject); err != nil || owned || claim != nil {
		t.Fatalf("live claim taken over: claim=%+v owned=%v err=%v", claim, owned, err)
	}

	db.MustExec(`UPDATE integration_gitlab_issues
		SET claimed_at = NOW() - interval '1 hour'
		WHERE conversation_uuid = $1`, conversationUUID)

	claim, owned, recovered, err := m.acquireGitLabClaim(1, conversationUUID, "", newProject)
	if err != nil || !owned || !recovered || claim == nil {
		t.Fatalf("retarget: claim=%+v owned=%v recovered=%v err=%v", claim, owned, recovered, err)
	}
	if claim.Project != newProject {
		t.Fatalf("claim project = %q, want %q", claim.Project, newProject)
	}

	// The retargeted claim links the issue in the new project.
	linked, err := m.insertGitLabIssue(1, conversationUUID, "", newProject, 9, "https://gitlab.example.com/new/project/-/issues/9", "opened", 0, claim.ClaimToken)
	if err != nil || linked == nil || linked.Project != newProject {
		t.Fatalf("link: issue=%+v err=%v", linked, err)
	}
}

func TestGitLabMappingsAreIsolatedPerIntegration(t *testing.T) {
	m, _, conversationUUID := newStoreFixture(t, "gitlab_multi_integration_mapping")

	first, owned, _, err := m.acquireGitLabClaim(1, conversationUUID, "", "team/a")
	if err != nil || !owned || first == nil {
		t.Fatalf("first claim: claim=%+v owned=%v err=%v", first, owned, err)
	}
	second, owned, _, err := m.acquireGitLabClaim(2, conversationUUID, "", "team/b")
	if err != nil || !owned || second == nil {
		t.Fatalf("second claim: claim=%+v owned=%v err=%v", second, owned, err)
	}
	if first.ID == second.ID {
		t.Fatal("two integration entries share one mapping row")
	}

	if _, err := m.insertGitLabIssue(1, conversationUUID, "", "team/a", 7, "https://gitlab.example.com/team/a/-/issues/7", "opened", 0, first.ClaimToken); err != nil {
		t.Fatalf("linking first mapping: %v", err)
	}
	if _, err := m.insertGitLabIssue(2, conversationUUID, "", "team/b", 8, "https://gitlab.example.com/team/b/-/issues/8", "opened", 0, second.ClaimToken); err != nil {
		t.Fatalf("linking second mapping: %v", err)
	}

	mappings, err := m.listGitLabIssuesByConversation(conversationUUID)
	if err != nil || len(mappings) != 2 {
		t.Fatalf("mappings = %d, err = %v, want 2", len(mappings), err)
	}
}

func TestGitLabMappingsAreIsolatedPerRule(t *testing.T) {
	m, _, conversationUUID := newStoreFixture(t, "gitlab_multi_rule_mapping")

	first, owned, _, err := m.acquireGitLabClaim(1, conversationUUID, "rule-a", "team/a")
	if err != nil || !owned || first == nil {
		t.Fatalf("first claim: claim=%+v owned=%v err=%v", first, owned, err)
	}
	second, owned, _, err := m.acquireGitLabClaim(1, conversationUUID, "rule-b", "team/b")
	if err != nil || !owned || second == nil {
		t.Fatalf("second claim: claim=%+v owned=%v err=%v", second, owned, err)
	}

	for _, claim := range []struct {
		ruleID  string
		project string
		iid     int
	}{
		{ruleID: "rule-a", project: "team/a", iid: 7},
		{ruleID: "rule-b", project: "team/b", iid: 8},
	} {
		if _, err := m.insertGitLabIssue(1, conversationUUID, claim.ruleID, claim.project, claim.iid,
			"https://gitlab.example.com/"+claim.project+"/-/issues/"+strconv.Itoa(claim.iid), "opened", 0, ""); err != nil {
			t.Fatalf("linking %s: %v", claim.ruleID, err)
		}
	}

	for _, want := range []string{"rule-a", "rule-b"} {
		mapping, err := m.getGitLabIssue(1, conversationUUID, want)
		if err != nil || mapping == nil || mapping.RuleID != want {
			t.Fatalf("getGitLabIssue(%q) = %+v, err = %v", want, mapping, err)
		}
	}
}

func TestListConversationsForOutboundDimensions(t *testing.T) {
	m, db, _ := newStoreFixture(t, "outbound_trigger_dimensions")

	insert := func(name, status, priority string, tags []string) string {
		t.Helper()
		var uuid string
		if err := db.Get(&uuid, `
			INSERT INTO conversations (contact_id, inbox_id, status_id, priority_id, subject)
			SELECT (SELECT id FROM users WHERE type = 'contact' LIMIT 1),
			       (SELECT id FROM inboxes LIMIT 1),
			       (SELECT id FROM conversation_statuses WHERE name = $1),
			       (SELECT id FROM conversation_priorities WHERE name = $2),
			       $3
			RETURNING uuid`, status, priority, name); err != nil {
			t.Fatalf("creating conversation %s: %v", name, err)
		}
		for _, tag := range tags {
			db.MustExec(`INSERT INTO tags (name) VALUES ($1) ON CONFLICT (name) DO NOTHING`, tag)
			db.MustExec(`
				INSERT INTO conversation_tags (conversation_id, tag_id)
				SELECT c.id, t.id FROM conversations c, tags t
				WHERE c.uuid = $1 AND t.name = $2
				ON CONFLICT DO NOTHING`, uuid, tag)
		}
		return uuid
	}

	supportOpenHigh := insert("support open high", "Open", "High", []string{"support"})
	insert("support closed high", "Closed", "High", []string{"support"})
	insert("docs open low", "Open", "Low", []string{"docs"})

	got, err := m.listConversationsForOutbound(triggerConfig{
		Tags:       []string{"Support"},
		Statuses:   []string{"open"},
		Priorities: []string{"high"},
	}, 1, 100)
	if err != nil {
		t.Fatalf("listConversationsForOutbound: %v", err)
	}
	if len(got) != 1 || got[0] != supportOpenHigh {
		t.Fatalf("matches = %v, want only the support/open/high conversation", got)
	}

	got, err = m.listConversationsForOutbound(triggerConfig{Tags: []string{"support", "docs"}}, 1, 100)
	if err != nil {
		t.Fatalf("listConversationsForOutbound tags: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("tag matches = %v, want every conversation in the tag dimension", got)
	}
}

// TestGitHubClaimFencing covers the GitHub crash window: a stale attempt can
// neither link nor delete a claim taken over by another worker, and a linked
// mapping is never released by a rollback.
func TestGitHubClaimFencing(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "github_claim_fencing")
	const (
		repo = "acme/widgets"
		url  = "https://github.com/acme/widgets/issues/5"
	)

	claim, err := m.claimGitHubIssue(repo, "", 5, url, "open")
	if err != nil || claim == nil || claim.ClaimToken == "" {
		t.Fatalf("claim: issue=%+v err=%v", claim, err)
	}

	// A live claim is not taken over.
	if again, err := m.claimGitHubIssue(repo, "", 5, url, "open"); err != nil || again != nil {
		t.Fatalf("live claim taken over: issue=%+v err=%v", again, err)
	}

	db.MustExec(`UPDATE integration_github_issues
		SET claimed_at = NOW() - interval '1 hour'
		WHERE repo = $1 AND issue_number = $2`, repo, 5)

	recovered, err := m.claimGitHubIssue(repo, "", 5, url, "open")
	if err != nil || recovered == nil {
		t.Fatalf("recovery: issue=%+v err=%v", recovered, err)
	}
	if recovered.ClaimToken == claim.ClaimToken {
		t.Fatal("a recovered claim must carry a fresh token")
	}

	// The stale attempt is fenced out of every write.
	if ok, err := m.updateGitHubIssueConversation(repo, "", 5, conversationUUID, claim.ClaimToken); err != nil || ok {
		t.Fatalf("stale attempt linked: ok=%v err=%v", ok, err)
	}
	if ok, err := m.refreshGitHubClaim(repo, "", 5, claim.ClaimToken); err != nil || ok {
		t.Fatalf("stale attempt refreshed: ok=%v err=%v", ok, err)
	}
	if ok, err := m.deleteGitHubIssue(repo, "", 5, claim.ClaimToken); err != nil || ok {
		t.Fatalf("stale attempt deleted: ok=%v err=%v", ok, err)
	}

	// The owner links the conversation and releases the claim.
	if ok, err := m.updateGitHubIssueConversation(repo, "", 5, conversationUUID, recovered.ClaimToken); err != nil || !ok {
		t.Fatalf("link: ok=%v err=%v", ok, err)
	}

	// The released claim cannot be used to delete the finished mapping.
	if ok, err := m.deleteGitHubIssue(repo, "", 5, recovered.ClaimToken); err != nil || ok {
		t.Fatalf("linked mapping deleted: ok=%v err=%v", ok, err)
	}

	// A baselined issue (no conversation, no token) is never imported.
	if err := m.insertGitHubIssue(repo, "", 6, "", url, "open", 3, 0); err != nil {
		t.Fatalf("baseline: %v", err)
	}
	if again, err := m.claimGitHubIssue(repo, "", 6, url, "open"); err != nil || again != nil {
		t.Fatalf("baselined issue claimed: issue=%+v err=%v", again, err)
	}
}

// TestGitHubRollbackReleasesOnlyOwnedClaim checks the rollback path: a worker
// may drop its own pending claim, and doing so frees the issue for a retry.
func TestGitHubRollbackReleasesOnlyOwnedClaim(t *testing.T) {
	m, _, _ := newStoreFixture(t, "github_rollback")
	const (
		repo = "acme/widgets"
		url  = "https://github.com/acme/widgets/issues/9"
	)

	claim, err := m.claimGitHubIssue(repo, "", 9, url, "open")
	if err != nil || claim == nil {
		t.Fatalf("claim: issue=%+v err=%v", claim, err)
	}

	if ok, err := m.refreshGitHubClaim(repo, "", 9, claim.ClaimToken); err != nil || !ok {
		t.Fatalf("refresh: ok=%v err=%v", ok, err)
	}
	if ok, err := m.deleteGitHubIssue(repo, "", 9, claim.ClaimToken); err != nil || !ok {
		t.Fatalf("release: ok=%v err=%v", ok, err)
	}

	retry, err := m.claimGitHubIssue(repo, "", 9, url, "open")
	if err != nil || retry == nil {
		t.Fatalf("retry after release: issue=%+v err=%v", retry, err)
	}
}

// TestGitLabInboundMappingConflictRejectsSecondConversation covers an inbound
// import racing an existing mapping: the (project, iid) unique key wins and the
// freshly created conversation can be removed without touching the mapping.
func TestGitLabInboundMappingConflictRejectsSecondConversation(t *testing.T) {
	m, db, firstConversationUUID := newStoreFixture(t, "gitlab_inbound_conflict")
	const project = "team/project"
	const issueURL = "https://gitlab.example.com/team/project/-/issues/7"

	var secondConversationUUID string
	if err := db.Get(&secondConversationUUID, `INSERT INTO conversations (contact_id, inbox_id, status_id)
		SELECT contact_id, inbox_id, status_id FROM conversations WHERE uuid = $1
		RETURNING uuid`, firstConversationUUID); err != nil {
		t.Fatalf("creating second conversation: %v", err)
	}

	if _, err := m.insertGitLabIssue(1, firstConversationUUID, "", project, 7, issueURL, "opened", 0, ""); err != nil {
		t.Fatalf("first mapping: %v", err)
	}
	_, err := m.insertGitLabIssue(1, secondConversationUUID, "", project, 7, issueURL, "opened", 0, "")
	if !dbutil.IsUniqueViolationError(err) {
		t.Fatalf("conflicting mapping error = %v, want a unique violation", err)
	}

	db.MustExec(`DELETE FROM conversations WHERE uuid = $1`, secondConversationUUID)
	var conversations int
	if err := db.Get(&conversations, `SELECT count(*) FROM conversations WHERE uuid = $1`, secondConversationUUID); err != nil {
		t.Fatalf("counting conversations: %v", err)
	}
	if conversations != 0 {
		t.Fatalf("second conversation still exists")
	}
	mapping, err := m.findGitLabIssue(project, 7)
	if err != nil || mapping == nil || mapping.ConversationUUID != firstConversationUUID {
		t.Fatalf("first mapping changed: mapping=%+v err=%v", mapping, err)
	}
}

// TestGitHubOutboundMappingStoresCursorBaseline covers the cursor stored with a
// freshly created outbound issue: replies written before the issue existed must
// not be pushed to it later.
func TestGitHubOutboundMappingStoresCursorBaseline(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "github_outbound_cursor")
	const (
		repo = "acme/widgets"
		url  = "https://github.com/acme/widgets/issues/42"
	)

	var messageID int64
	if err := db.Get(&messageID, `INSERT INTO conversation_messages
		(type, status, private, conversation_id, content_type, content, text_content, sender_id, sender_type)
		SELECT 'outgoing', 'sent', FALSE, c.id, 'text', 'reply', 'reply', c.contact_id, 'agent'
		FROM conversations c WHERE c.uuid = $1
		RETURNING id`, conversationUUID); err != nil {
		t.Fatalf("creating outgoing message: %v", err)
	}

	cursor, err := m.maxOutgoingMessageID(conversationUUID)
	if err != nil || cursor != messageID {
		t.Fatalf("outgoing cursor = %d, want %d (err=%v)", cursor, messageID, err)
	}
	if err := m.insertGitHubIssue(repo, "", 42, conversationUUID, url, "open", 0, cursor); err != nil {
		t.Fatalf("storing outbound mapping: %v", err)
	}

	mapping, err := m.getGitHubIssue(repo, 42)
	if err != nil || mapping == nil {
		t.Fatalf("reading outbound mapping: mapping=%+v err=%v", mapping, err)
	}
	if mapping.ConversationUUID != conversationUUID || mapping.LastOutgoingMessageID != messageID {
		t.Fatalf("mapping = %+v", mapping)
	}
}

func TestGitHubMappingsAreFoundByRepoAndNumber(t *testing.T) {
	m, _, conversationUUID := newStoreFixture(t, "github_rule_mapping_lookup")

	if err := m.insertGitHubIssue("acme/widgets", "rule-a", 12, conversationUUID,
		"https://github.com/acme/widgets/issues/12", "open", 0, 0); err != nil {
		t.Fatalf("storing rule mapping: %v", err)
	}

	mapping, err := m.getGitHubIssue("acme/widgets", 12)
	if err != nil || mapping == nil || mapping.RuleID != "rule-a" || mapping.ConversationUUID != conversationUUID {
		t.Fatalf("mapping = %+v, err = %v", mapping, err)
	}
}
