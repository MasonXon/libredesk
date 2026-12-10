package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V2_10_0_RC15 adds cross-process claims for outgoing messages and SLA
// notifications, and indexes that the periodic workers depend on.
func V2_10_0_RC15(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	_, err := db.Exec(`
		ALTER TABLE conversation_messages ADD COLUMN IF NOT EXISTS claimed_at TIMESTAMPTZ;
		ALTER TABLE scheduled_sla_notifications ADD COLUMN IF NOT EXISTS attempts INT NOT NULL DEFAULT 0;

		-- A conversation can be mirrored to several tracker issues; each
		-- destination needs its own notice row.
		ALTER TABLE integration_sla_notices ADD COLUMN IF NOT EXISTS target TEXT NOT NULL DEFAULT '';
		ALTER TABLE integration_sla_notices DROP CONSTRAINT IF EXISTS integration_sla_notices_conversation_uuid_metric_deadline_at_notice_type_key;
		CREATE UNIQUE INDEX IF NOT EXISTS index_integration_sla_notices_on_target
			ON integration_sla_notices (conversation_uuid, metric, deadline_at, notice_type, target);

		-- Older releases could insert several pending next-response events for
		-- the same applied SLA. Keep the earliest one before adding the guard.
		DELETE FROM sla_events a
		USING sla_events b
		WHERE a.id > b.id
		  AND a.applied_sla_id = b.applied_sla_id
		  AND a.type = 'next_response'
		  AND b.type = 'next_response'
		  AND a.met_at IS NULL
		  AND b.met_at IS NULL;

		-- Webhook deliveries used to live only in memory, so a crash or a full
		-- queue lost them. The body is stored once and replayed from here.
		CREATE TABLE IF NOT EXISTS webhook_deliveries (
			id BIGSERIAL PRIMARY KEY,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			delivery_id UUID NOT NULL,
			webhook_id INT NOT NULL REFERENCES webhooks(id) ON DELETE CASCADE,
			event TEXT NOT NULL,
			body TEXT NOT NULL,
			attempt INT NOT NULL DEFAULT 0,
			next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			delivered_at TIMESTAMPTZ,
			failed_at TIMESTAMPTZ
		);
		CREATE INDEX IF NOT EXISTS index_webhook_deliveries_on_pending
			ON webhook_deliveries (next_attempt_at)
			WHERE delivered_at IS NULL AND failed_at IS NULL;
		CREATE INDEX IF NOT EXISTS index_webhook_deliveries_on_created_at
			ON webhook_deliveries (created_at);
	`)
	if err != nil {
		return err
	}

	indexes := []struct {
		name string
		ddl  string
	}{
		{
			"index_conversation_messages_on_pending_claim",
			`CREATE INDEX CONCURRENTLY IF NOT EXISTS index_conversation_messages_on_pending_claim
			 ON conversation_messages (status, claimed_at)
			 WHERE status = 'pending' AND type = 'outgoing' AND private = false`,
		},
		{
			"index_conversations_on_updated_at_id",
			`CREATE INDEX CONCURRENTLY IF NOT EXISTS index_conversations_on_updated_at_id
			 ON conversations (updated_at DESC, id DESC)`,
		},
		{
			"index_conversations_on_sla_policy_id",
			`CREATE INDEX CONCURRENTLY IF NOT EXISTS index_conversations_on_sla_policy_id
			 ON conversations (sla_policy_id)`,
		},
		{
			"index_conversations_on_contact_last_seen_at",
			`CREATE INDEX CONCURRENTLY IF NOT EXISTS index_conversations_on_contact_last_seen_at
			 ON conversations (contact_last_seen_at)
			 WHERE contact_last_seen_at IS NOT NULL`,
		},
		{
			"index_sla_events_on_applied_sla_id_type",
			`CREATE INDEX CONCURRENTLY IF NOT EXISTS index_sla_events_on_applied_sla_id_type
			 ON sla_events (applied_sla_id, type)`,
		},
		{
			"index_sla_events_on_pending_next_response",
			`CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS index_sla_events_on_pending_next_response
			 ON sla_events (applied_sla_id)
			 WHERE type = 'next_response' AND met_at IS NULL`,
		},
	}
	for _, idx := range indexes {
		if err := createIndexConcurrently(db, idx.name, idx.ddl); err != nil {
			return err
		}
	}
	return nil
}
