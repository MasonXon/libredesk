package migrations

import (
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestV2_11_0_RC31ScionDigestTables(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_11_0_rc31")
	if _, err := db.Exec(`
		DROP TABLE IF EXISTS integration_scion_digest_items;
		DROP TABLE IF EXISTS integration_scion_digest_batches;
	`); err != nil {
		t.Fatal(err)
	}

	for run := 1; run <= 2; run++ {
		if err := V2_11_0_RC31(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}

	for _, table := range []string{"integration_scion_digest_batches", "integration_scion_digest_items"} {
		var exists bool
		if err := db.Get(&exists, `
			SELECT EXISTS (
				SELECT 1 FROM information_schema.tables
				WHERE table_schema = 'public' AND table_name = $1
			)
		`, table); err != nil {
			t.Fatal(err)
		}
		if !exists {
			t.Fatalf("table %q was not created", table)
		}
	}

	var indexCount int
	if err := db.Get(&indexCount, `
		SELECT COUNT(*) FROM pg_indexes
		WHERE schemaname = 'public'
		  AND indexname IN (
			'index_integration_scion_digest_batches_active',
			'index_integration_scion_digest_batches_mapping_status',
			'index_integration_scion_digest_items_pending',
			'index_integration_scion_digest_items_batch'
		  )
	`); err != nil {
		t.Fatal(err)
	}
	if indexCount != 4 {
		t.Fatalf("digest indexes = %d, want 4", indexCount)
	}

	var userID int
	if err := db.Get(&userID, `INSERT INTO users (type, email, first_name, last_name)
		VALUES ('contact', 'digest@example.com', 'Digest', '') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	var inboxID int
	if err := db.Get(&inboxID, `INSERT INTO inboxes (name, channel) VALUES ('Digest', 'email') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	var conversationUUID string
	if err := db.Get(&conversationUUID, `INSERT INTO conversations (contact_id, inbox_id, status_id)
		VALUES ($1, $2, (SELECT id FROM conversation_statuses LIMIT 1)) RETURNING uuid`, userID, inboxID); err != nil {
		t.Fatal(err)
	}
	var mappingID int64
	if err := db.Get(&mappingID, `INSERT INTO integration_scion_issues
		(integration_id, rule_id, conversation_uuid, repo, issue_number)
		VALUES (1, '', $1, 'team/project', 7) RETURNING id`, conversationUUID); err != nil {
		t.Fatal(err)
	}

	var batchID int64
	if err := db.Get(&batchID, `INSERT INTO integration_scion_digest_batches
		(integration_id, mapping_id, conversation_uuid, repo, issue_number, trigger_reason, idempotency_key, first_comment_at, last_comment_at)
		VALUES (1, $1, $2, 'team/project', 7, 'count', 'scion:1:1:1', NOW(), NOW())
		RETURNING id`, mappingID, conversationUUID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO integration_scion_digest_items
		(integration_id, mapping_id, conversation_uuid, repo, issue_number, comment_id, body_html)
		VALUES (1, $1, $2, 'team/project', 7, 1, '<p>hello</p>')`, mappingID, conversationUUID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO integration_scion_digest_items
		(integration_id, mapping_id, conversation_uuid, repo, issue_number, comment_id, body_html)
		VALUES (1, $1, $2, 'team/project', 7, 1, '<p>duplicate</p>')`, mappingID, conversationUUID); err == nil {
		t.Fatal("duplicate (mapping_id, comment_id) item was accepted")
	}
	if _, err := db.Exec(`INSERT INTO integration_scion_digest_batches
		(integration_id, mapping_id, conversation_uuid, repo, issue_number, trigger_reason, idempotency_key, first_comment_at, last_comment_at)
		VALUES (1, $1, $2, 'team/project', 7, 'count', 'scion:1:2:2', NOW(), NOW())`, mappingID, conversationUUID); err == nil {
		t.Fatal("second active batch for the same mapping was accepted")
	}
	if _, err := db.Exec(`UPDATE integration_scion_digest_batches SET status = 'sent' WHERE id = $1`, batchID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO integration_scion_digest_batches
		(integration_id, mapping_id, conversation_uuid, repo, issue_number, trigger_reason, idempotency_key, first_comment_at, last_comment_at)
		VALUES (1, $1, $2, 'team/project', 7, 'count', 'scion:1:2:2', NOW(), NOW())`, mappingID, conversationUUID); err != nil {
		t.Fatalf("a finished batch should allow a new active batch: %v", err)
	}

	if _, err := db.Exec(`DELETE FROM integration_scion_issues WHERE id = $1`, mappingID); err != nil {
		t.Fatal(err)
	}
	var remaining int
	if err := db.Get(&remaining, `SELECT COUNT(*) FROM integration_scion_digest_items WHERE mapping_id = $1`, mappingID); err != nil {
		t.Fatal(err)
	}
	if remaining != 0 {
		t.Fatalf("digest items remaining after mapping delete = %d, want 0", remaining)
	}
}
