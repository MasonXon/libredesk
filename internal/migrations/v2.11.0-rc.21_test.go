package migrations

import (
	"database/sql"
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestV2_11_0_RC21CreatesIntegrationTriggerLogs(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_11_0_rc21")
	if _, err := db.Exec(`DROP TABLE IF EXISTS integration_trigger_logs`); err != nil {
		t.Fatal(err)
	}

	for run := 1; run <= 2; run++ {
		if err := V2_11_0_RC21(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}

	var integrationID int
	if err := db.Get(&integrationID, `INSERT INTO integrations (provider, name) VALUES ('scion', 'Scion') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	var userID int
	if err := db.Get(&userID, `INSERT INTO users (type, email, first_name, last_name)
		VALUES ('contact', 'contact@example.com', 'Contact', '') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	var inboxID int
	if err := db.Get(&inboxID, `INSERT INTO inboxes (name, channel) VALUES ('Test', 'email') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	var conversationUUID string
	if err := db.Get(&conversationUUID, `INSERT INTO conversations (contact_id, inbox_id, status_id)
		VALUES ($1, $2, (SELECT id FROM conversation_statuses LIMIT 1)) RETURNING uuid`, userID, inboxID); err != nil {
		t.Fatal(err)
	}

	var logID int64
	if err := db.Get(&logID, `
		INSERT INTO integration_trigger_logs (integration_id, source, status, conversation_uuid)
		VALUES ($1, 'webhook', 'failed', $2)
		RETURNING id
	`, integrationID, conversationUUID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		INSERT INTO integration_trigger_logs (integration_id, source, status)
		VALUES ($1, 'outbound', 'ignored')
	`, integrationID); err != nil {
		t.Fatal(err)
	}

	var defaultScope string
	if err := db.Get(&defaultScope, `SELECT http_status_scope FROM integration_trigger_logs WHERE id = $1`, logID); err != nil {
		t.Fatal(err)
	}
	if defaultScope != "" {
		t.Fatalf("default http_status_scope = %q, want empty", defaultScope)
	}
	for _, scope := range []string{"upstream", "response"} {
		var gotScope string
		if err := db.Get(&gotScope, `
			INSERT INTO integration_trigger_logs (integration_id, source, status, http_status, http_status_scope)
			VALUES ($1, 'webhook', 'failed', 500, $2)
			RETURNING http_status_scope
		`, integrationID, scope); err != nil {
			t.Fatalf("inserting scope %q: %v", scope, err)
		}
		if gotScope != scope {
			t.Fatalf("http_status_scope = %q, want %q", gotScope, scope)
		}
	}

	for _, query := range []string{
		`INSERT INTO integration_trigger_logs (integration_id, source, status) VALUES ($1, 'other', 'success')`,
		`INSERT INTO integration_trigger_logs (integration_id, source, status) VALUES ($1, 'webhook', 'other')`,
		`INSERT INTO integration_trigger_logs (integration_id, source, status, http_status_scope) VALUES ($1, 'webhook', 'failed', 'other')`,
	} {
		if _, err := db.Exec(query, integrationID); err == nil {
			t.Fatalf("invalid row was accepted: %s", query)
		}
	}
	if _, err := db.Exec(`INSERT INTO integration_trigger_logs (integration_id, source, status) VALUES (999999, 'webhook', 'success')`); err == nil {
		t.Fatal("trigger log with a missing integration was accepted")
	}

	if _, err := db.Exec(`DELETE FROM conversations WHERE uuid = $1`, conversationUUID); err != nil {
		t.Fatal(err)
	}
	var nullConversation sql.NullString
	if err := db.Get(&nullConversation, `SELECT conversation_uuid FROM integration_trigger_logs WHERE id = $1`, logID); err != nil {
		t.Fatal(err)
	}
	if nullConversation.Valid {
		t.Fatalf("conversation_uuid = %q after conversation deletion, want NULL", nullConversation.String)
	}

	if _, err := db.Exec(`DELETE FROM integrations WHERE id = $1`, integrationID); err != nil {
		t.Fatal(err)
	}
	var remaining int
	if err := db.Get(&remaining, `SELECT COUNT(*) FROM integration_trigger_logs`); err != nil {
		t.Fatal(err)
	}
	if remaining != 0 {
		t.Fatalf("remaining trigger logs = %d after integration deletion, want 0", remaining)
	}
}
