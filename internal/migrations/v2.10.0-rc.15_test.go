package migrations

import (
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestV2_10_0_RC15UpgradesFromRC14(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_10_0_rc15")

	db.MustExec(`
		ALTER TABLE integration_sla_notices
			DROP CONSTRAINT IF EXISTS integration_sla_notices_conversation_uuid_metric_deadline_at_notice_type_target_key;
		ALTER TABLE integration_sla_notices DROP COLUMN IF EXISTS target;
		ALTER TABLE integration_sla_notices
			ADD CONSTRAINT integration_sla_notices_conversation_uuid_metric_deadline_at_notice_type_key
			UNIQUE (conversation_uuid, metric, deadline_at, notice_type);
		ALTER TABLE conversation_messages DROP COLUMN IF EXISTS claimed_at;
		ALTER TABLE scheduled_sla_notifications DROP COLUMN IF EXISTS attempts;
		DROP INDEX IF EXISTS index_integration_sla_notices_on_target;
		DROP INDEX IF EXISTS index_conversation_messages_on_pending_claim;
		DROP INDEX IF EXISTS index_conversations_on_updated_at_id;
		DROP INDEX IF EXISTS index_conversations_on_sla_policy_id;
		DROP INDEX IF EXISTS index_conversations_on_contact_last_seen_at;
		DROP INDEX IF EXISTS index_sla_events_on_applied_sla_id_type;
		DROP INDEX IF EXISTS index_sla_events_on_pending_next_response;
		DROP TABLE IF EXISTS webhook_deliveries;
	`)

	var policyID int
	if err := db.Get(&policyID, `INSERT INTO sla_policies (name, first_response_time, resolution_time)
		VALUES ('Default', '1h', '2h') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	var contactID, inboxID int
	if err := db.Get(&contactID, `INSERT INTO users (type, email, first_name)
		VALUES ('contact', 'sla@example.com', 'Contact') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&inboxID, `INSERT INTO inboxes (name, channel) VALUES ('Test', 'email') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	var conversationID int
	if err := db.Get(&conversationID, `INSERT INTO conversations (contact_id, inbox_id, status_id)
		VALUES ($1, $2, (SELECT id FROM conversation_statuses LIMIT 1)) RETURNING id`, contactID, inboxID); err != nil {
		t.Fatal(err)
	}
	var conversationUUID string
	if err := db.Get(&conversationUUID, `SELECT uuid FROM conversations WHERE id = $1`, conversationID); err != nil {
		t.Fatal(err)
	}

	var appliedID int
	if err := db.Get(&appliedID, `INSERT INTO applied_slas (conversation_id, sla_policy_id)
		VALUES ($1, $2) RETURNING id`, conversationID, policyID); err != nil {
		t.Fatal(err)
	}

	// Older releases inserted a pending next-response event per applied SLA
	// update; only the earliest row may survive the dedupe.
	var firstEventID int
	if err := db.Get(&firstEventID, `INSERT INTO sla_events (applied_sla_id, sla_policy_id, type, deadline_at)
		VALUES ($1, $2, 'next_response', NOW() + INTERVAL '1 hour') RETURNING id`, appliedID, policyID); err != nil {
		t.Fatal(err)
	}
	db.MustExec(`INSERT INTO sla_events (applied_sla_id, sla_policy_id, type, deadline_at)
		VALUES ($1, $2, 'next_response', NOW() + INTERVAL '2 hours')`, appliedID, policyID)
	if _, err := db.Exec(`INSERT INTO sla_events (applied_sla_id, sla_policy_id, type, deadline_at, met_at)
		VALUES ($1, $2, 'next_response', NOW() + INTERVAL '3 hours', NOW())`, appliedID, policyID); err != nil {
		t.Fatal(err)
	}

	var webhookID int
	if err := db.Get(&webhookID, `INSERT INTO webhooks (name, url, events)
		VALUES ('test', 'https://example.com/hook', ARRAY[]::webhook_event[]) RETURNING id`); err != nil {
		t.Fatal(err)
	}

	for run := 1; run <= 2; run++ {
		if err := V2_10_0_RC15(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}

	var pending int
	if err := db.Get(&pending, `SELECT count(*) FROM sla_events
		WHERE applied_sla_id = $1 AND type = 'next_response' AND met_at IS NULL`, appliedID); err != nil {
		t.Fatal(err)
	}
	if pending != 1 {
		t.Fatalf("pending next-response events = %d, want the duplicate removed", pending)
	}
	var kept int
	if err := db.Get(&kept, `SELECT id FROM sla_events
		WHERE applied_sla_id = $1 AND type = 'next_response' AND met_at IS NULL`, appliedID); err != nil {
		t.Fatal(err)
	}
	if kept != firstEventID {
		t.Fatalf("kept event %d, want the earliest %d", kept, firstEventID)
	}

	var oldConstraint int
	if err := db.Get(&oldConstraint, `SELECT count(*) FROM pg_constraint
		WHERE conrelid = 'integration_sla_notices'::regclass
		  AND conname = 'integration_sla_notices_conversation_uuid_metric_deadline_at_notice_type_key'`); err != nil {
		t.Fatal(err)
	}
	if oldConstraint != 0 {
		t.Fatal("the four-column uniqueness constraint survived")
	}

	insertNotice := func(target string) error {
		_, err := db.Exec(`INSERT INTO integration_sla_notices
			(conversation_uuid, metric, deadline_at, notice_type, target)
			VALUES ($1, 'first_response', '2030-01-01T00:00:00Z', 'warning', $2)`, conversationUUID, target)
		return err
	}
	if err := insertNotice("github:1"); err != nil {
		t.Fatalf("first target: %v", err)
	}
	if err := insertNotice("gitlab:2"); err != nil {
		t.Fatalf("a second destination must get its own notice: %v", err)
	}
	if err := insertNotice("github:1"); err == nil {
		t.Fatal("the same notice was stored twice for one target")
	}

	for _, column := range []struct{ table, column string }{
		{"conversation_messages", "claimed_at"},
		{"scheduled_sla_notifications", "attempts"},
		{"integration_sla_notices", "target"},
	} {
		var exists bool
		if err := db.Get(&exists, `SELECT EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_name = $1 AND column_name = $2)`, column.table, column.column); err != nil {
			t.Fatal(err)
		}
		if !exists {
			t.Errorf("%s.%s is missing", column.table, column.column)
		}
	}

	var indexes int
	if err := db.Get(&indexes, `SELECT count(*) FROM pg_indexes
		WHERE indexname IN (
			'index_conversation_messages_on_pending_claim',
			'index_conversations_on_updated_at_id',
			'index_conversations_on_sla_policy_id',
			'index_conversations_on_contact_last_seen_at',
			'index_sla_events_on_applied_sla_id_type',
			'index_sla_events_on_pending_next_response',
			'index_webhook_deliveries_on_pending',
			'index_webhook_deliveries_on_created_at'
		)`); err != nil {
		t.Fatal(err)
	}
	if indexes != 8 {
		t.Fatalf("indexes = %d, want 8", indexes)
	}

	if _, err := db.Exec(`INSERT INTO webhook_deliveries (delivery_id, webhook_id, event, body)
		VALUES (gen_random_uuid(), $1, 'conversation_created', '{}')`, webhookID); err != nil {
		t.Fatalf("inserting a durable delivery: %v", err)
	}
}

func TestV2_10_0_RC15IsIdempotentOnCurrentSchema(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_10_0_rc15_current")

	for run := 1; run <= 2; run++ {
		if err := V2_10_0_RC15(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}
}
