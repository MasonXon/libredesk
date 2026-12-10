package integration

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

func newOutboundRedactFixture(t *testing.T, name string) (*Manager, *sqlx.DB, string, *fakeWebhookConversationStore) {
	t.Helper()
	m, db, conversationUUID := newStoreFixture(t, name)
	store := &fakeWebhookConversationStore{uuid: conversationUUID}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	return m, db, conversationUUID, store
}

func redactOutboundReply(t *testing.T, m *Manager, conversationUUID, content string) string {
	t.Helper()
	redaction, err := m.PrepareOutboundRedaction(context.Background(), conversationUUID)
	if err != nil {
		t.Fatalf("PrepareOutboundRedaction: %v", err)
	}
	if redaction == nil {
		return content
	}
	defer redaction.Close()
	return redaction.RedactReply(content)
}

func insertRedactionIntegration(t *testing.T, db *sqlx.DB, provider, config string, redactionEnabled, aiEnabled bool, aiProviderID int) {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO integrations
		(provider, name, enabled, redaction_enabled, ai_redaction_enabled, ai_redaction_provider_id, config)
		VALUES ($1, $1, TRUE, $2, $3, $4, $5::jsonb)`,
		provider, redactionEnabled, aiEnabled, aiProviderID, config); err != nil {
		t.Fatalf("inserting %s integration: %v", provider, err)
	}
}

func insertGitLabMapping(t *testing.T, db *sqlx.DB, conversationUUID, project string, iid int) {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO integration_gitlab_issues (conversation_uuid, project, issue_iid)
		VALUES ($1, $2, $3)`, conversationUUID, project, iid); err != nil {
		t.Fatalf("inserting GitLab mapping: %v", err)
	}
}

func insertGitHubMapping(t *testing.T, db *sqlx.DB, conversationUUID, repo string, number int) {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO integration_github_issues (repo, issue_number, conversation_uuid)
		VALUES ($1, $2, $3)`, repo, number, conversationUUID); err != nil {
		t.Fatalf("inserting GitHub mapping: %v", err)
	}
}

func TestOutboundRedactMatchesMappedProject(t *testing.T) {
	m, db, conversationUUID, store := newOutboundRedactFixture(t, "outbound_redact_match")
	insertRedactionIntegration(t, db, providerGitLab, `{"projects":["team/project"]}`, true, false, 0)
	insertGitLabMapping(t, db, conversationUUID, "team/project", 7)

	out := redactOutboundReply(t, m, conversationUUID, "contact alice@example.com")
	if strings.Contains(out, "alice@example.com") || !strings.Contains(out, redactedEmail) {
		t.Fatalf("redacted reply = %q", out)
	}
	if len(store.notes) == 0 || !strings.Contains(store.notes[0], "发送给客户的回复已脱敏") {
		t.Fatalf("audit notes = %v", store.notes)
	}
}

func TestOutboundRedactSkipsConversationWithoutMapping(t *testing.T) {
	m, db, conversationUUID, store := newOutboundRedactFixture(t, "outbound_redact_no_mapping")
	insertRedactionIntegration(t, db, providerGitLab, `{"projects":["team/project"]}`, true, false, 0)

	const content = "contact alice@example.com"
	out := redactOutboundReply(t, m, conversationUUID, content)
	if out != content {
		t.Fatalf("redacted reply = %q, want it unchanged", out)
	}
	if len(store.notes) != 0 {
		t.Fatalf("audit notes = %v, want none", store.notes)
	}
}

func TestOutboundRedactSkipsDisabledRedaction(t *testing.T) {
	m, db, conversationUUID, store := newOutboundRedactFixture(t, "outbound_redact_disabled")
	insertRedactionIntegration(t, db, providerGitLab, `{"projects":["team/project"]}`, false, false, 0)
	insertGitLabMapping(t, db, conversationUUID, "team/project", 7)

	const content = "contact alice@example.com"
	out := redactOutboundReply(t, m, conversationUUID, content)
	if out != content {
		t.Fatalf("redacted reply = %q, want it unchanged", out)
	}
	if len(store.notes) != 0 {
		t.Fatalf("audit notes = %v, want none", store.notes)
	}
}

func TestOutboundRedactFallsBackWhenAIFails(t *testing.T) {
	m, db, conversationUUID, store := newOutboundRedactFixture(t, "outbound_redact_ai_failure")
	insertRedactionIntegration(t, db, providerGitLab, `{"projects":["team/project"]}`, true, true, 12)
	insertGitLabMapping(t, db, conversationUUID, "team/project", 7)
	m.ai = &fakeAIProviderResolver{err: errors.New("provider down")}

	out := redactOutboundReply(t, m, conversationUUID, "contact alice@example.com")
	if strings.Contains(out, "alice@example.com") || !strings.Contains(out, redactedEmail) {
		t.Fatalf("rule fallback did not redact the reply: %q", out)
	}
	if len(store.notes) == 0 || !strings.Contains(store.notes[0], "AI 脱敏失败，已按规则脱敏") {
		t.Fatalf("audit notes = %v", store.notes)
	}
}

func TestOutboundRedactAuditsUndredactedWhenAIFailsWithoutRuleHits(t *testing.T) {
	m, db, conversationUUID, store := newOutboundRedactFixture(t, "outbound_redact_ai_failure_no_hits")
	insertRedactionIntegration(t, db, providerGitLab, `{"projects":["team/project"]}`, true, true, 12)
	insertGitLabMapping(t, db, conversationUUID, "team/project", 7)
	m.ai = &fakeAIProviderResolver{err: errors.New("provider down")}

	const content = "nothing sensitive here"
	out := redactOutboundReply(t, m, conversationUUID, content)
	if out != content {
		t.Fatalf("redacted reply = %q, want it unchanged", out)
	}
	if len(store.notes) != 1 || !strings.Contains(store.notes[0], "未脱敏（AI 脱敏失败，规则无命中）") {
		t.Fatalf("audit notes = %v", store.notes)
	}
}

// TestOutboundRedactKeepsPlaceholderWhenFullyRedacted covers a reply that the
// rules remove in full: the customer gets an explanation instead of a blank
// email, and the audit notes the full redaction.
func TestOutboundRedactKeepsPlaceholderWhenFullyRedacted(t *testing.T) {
	m, db, conversationUUID, store := newOutboundRedactFixture(t, "outbound_redact_fully")
	insertRedactionIntegration(t, db, providerGitLab,
		`{"projects":["team/project"],"redaction_rules":[{"pattern":"(?s).*","replacement":"","enabled":true}]}`,
		true, false, 0)
	insertGitLabMapping(t, db, conversationUUID, "team/project", 7)

	out := redactOutboundReply(t, m, conversationUUID, "replace everything")
	if out != emptyRedactedComment {
		t.Fatalf("redacted reply = %q, want the placeholder", out)
	}
	if len(store.notes) == 0 || !strings.Contains(store.notes[0], fullyRedactedFinding) {
		t.Fatalf("audit notes = %v", store.notes)
	}
}

func TestOutboundRedactHistorySkipsAudit(t *testing.T) {
	m, db, conversationUUID, store := newOutboundRedactFixture(t, "outbound_redact_history")
	insertRedactionIntegration(t, db, providerGitLab, `{"projects":["team/project"]}`, true, false, 0)
	insertGitLabMapping(t, db, conversationUUID, "team/project", 7)

	redaction, err := m.PrepareOutboundRedaction(context.Background(), conversationUUID)
	if err != nil {
		t.Fatalf("PrepareOutboundRedaction: %v", err)
	}
	defer redaction.Close()
	redaction.RedactReply("contact alice@example.com")
	got := redaction.RedactHistory("old bob@example.com")

	if strings.Contains(got, "bob@example.com") || !strings.Contains(got, redactedEmail) {
		t.Fatalf("history redaction = %q", got)
	}
	if len(store.notes) != 1 {
		t.Fatalf("audit notes = %d, want 1", len(store.notes))
	}
}

func TestOutboundRedactStacksGitLabAndGitHub(t *testing.T) {
	m, db, conversationUUID, _ := newOutboundRedactFixture(t, "outbound_redact_stacks")
	insertRedactionIntegration(t, db, providerGitLab, `{"projects":["team/project"]}`, true, false, 0)
	insertRedactionIntegration(t, db, providerGitHub, `{"repositories":["acme/repo"]}`, true, false, 0)
	db.MustExec(`UPDATE integrations SET redaction_terms = $1 WHERE provider = 'gitlab'`, pq.Array([]string{"alpha"}))
	db.MustExec(`UPDATE integrations SET redaction_terms = $1 WHERE provider = 'github'`, pq.Array([]string{"beta"}))
	insertGitLabMapping(t, db, conversationUUID, "team/project", 7)
	insertGitHubMapping(t, db, conversationUUID, "acme/repo", 3)

	out := redactOutboundReply(t, m, conversationUUID, "alpha and beta")
	if strings.Contains(out, "alpha") || strings.Contains(out, "beta") {
		t.Fatalf("both instance rules must apply: %q", out)
	}
	if strings.Count(out, redactedTerm) != 2 {
		t.Fatalf("redacted reply = %q, want two redacted terms", out)
	}
}
