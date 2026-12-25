package migrations

import (
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestV2_11_0_RC32ScionSummaryColumns(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_11_0_rc32")
	if _, err := db.Exec(`
		ALTER TABLE integration_scion_issues DROP COLUMN IF EXISTS close_summary_key;
		ALTER TABLE integration_scion_issues DROP COLUMN IF EXISTS reopen_summary_key;
		ALTER TABLE integration_scion_issues DROP COLUMN IF EXISTS label_summary_key;
		ALTER TABLE integration_scion_digest_batches DROP COLUMN IF EXISTS snapshot;
	`); err != nil {
		t.Fatal(err)
	}

	var userID int
	if err := db.Get(&userID, `INSERT INTO users (type, email, first_name, last_name)
		VALUES ('contact', 'summary@example.com', 'Summary', '') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	var inboxID int
	if err := db.Get(&inboxID, `INSERT INTO inboxes (name, channel) VALUES ('Summary', 'email') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	var openConversation, closedConversation string
	if err := db.Get(&openConversation, `INSERT INTO conversations (contact_id, inbox_id, status_id)
		VALUES ($1, $2, (SELECT id FROM conversation_statuses LIMIT 1)) RETURNING uuid`, userID, inboxID); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&closedConversation, `INSERT INTO conversations (contact_id, inbox_id, status_id)
		VALUES ($1, $2, (SELECT id FROM conversation_statuses LIMIT 1)) RETURNING uuid`, userID, inboxID); err != nil {
		t.Fatal(err)
	}
	var openID, closedID int64
	if err := db.Get(&openID, `INSERT INTO integration_scion_issues
		(integration_id, rule_id, conversation_uuid, repo, issue_number, issue_state)
		VALUES (1, '', $1, 'team/project', 1, 'open') RETURNING id`, openConversation); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&closedID, `INSERT INTO integration_scion_issues
		(integration_id, rule_id, conversation_uuid, repo, issue_number, issue_state)
		VALUES (1, '', $1, 'team/project', 2, 'closed') RETURNING id`, closedConversation); err != nil {
		t.Fatal(err)
	}

	for run := 1; run <= 2; run++ {
		if err := V2_11_0_RC32(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}

	for _, column := range []struct{ table, name string }{
		{"integration_scion_issues", "close_summary_key"},
		{"integration_scion_issues", "reopen_summary_key"},
		{"integration_scion_issues", "label_summary_key"},
		{"integration_scion_digest_batches", "snapshot"},
	} {
		var exists bool
		if err := db.Get(&exists, `
			SELECT EXISTS (
				SELECT 1 FROM information_schema.columns
				WHERE table_schema = 'public' AND table_name = $1 AND column_name = $2
			)
		`, column.table, column.name); err != nil {
			t.Fatal(err)
		}
		if !exists {
			t.Fatalf("column %s.%s was not created", column.table, column.name)
		}
	}

	type mappingKeys struct {
		Close  string `db:"close_summary_key"`
		Reopen string `db:"reopen_summary_key"`
		Label  string `db:"label_summary_key"`
	}
	var openKeys, closedKeys mappingKeys
	if err := db.Get(&openKeys, `SELECT close_summary_key, reopen_summary_key, label_summary_key FROM integration_scion_issues WHERE id = $1`, openID); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&closedKeys, `SELECT close_summary_key, reopen_summary_key, label_summary_key FROM integration_scion_issues WHERE id = $1`, closedID); err != nil {
		t.Fatal(err)
	}
	if openKeys.Close != "" || openKeys.Reopen != "" || openKeys.Label != "legacy" {
		t.Fatalf("open mapping keys = %+v", openKeys)
	}
	if closedKeys.Close != "legacy" || closedKeys.Reopen != "" || closedKeys.Label != "legacy" {
		t.Fatalf("closed mapping keys = %+v", closedKeys)
	}

	var snapshotDefault string
	if err := db.Get(&snapshotDefault, `INSERT INTO integration_scion_digest_batches
		(integration_id, mapping_id, conversation_uuid, repo, issue_number, trigger_reason, idempotency_key, first_comment_at, last_comment_at)
		VALUES (1, $1, $2, 'team/project', 1, 'count', 'scion:1:count:1:1', NOW(), NOW())
		RETURNING snapshot::text`, openID, openConversation); err != nil {
		t.Fatal(err)
	}
	if snapshotDefault != "{}" {
		t.Fatalf("snapshot default = %q, want {}", snapshotDefault)
	}
}
