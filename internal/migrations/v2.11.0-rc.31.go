package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V2_11_0_RC31 adds the Scion digest reply queue: pending comments and the
// batches that combine them into one customer email.
func V2_11_0_RC31(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS integration_scion_digest_batches (
			id BIGSERIAL PRIMARY KEY,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			integration_id BIGINT NOT NULL DEFAULT 0,
			mapping_id BIGINT NOT NULL REFERENCES integration_scion_issues(id) ON DELETE CASCADE,
			conversation_uuid UUID NOT NULL REFERENCES conversations(uuid) ON DELETE CASCADE ON UPDATE CASCADE,
			rule_id TEXT NOT NULL DEFAULT '',
			repo TEXT NOT NULL,
			issue_number INT NOT NULL,
			trigger_reason TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'pending'
				CHECK (status IN ('pending', 'queued', 'sent', 'failed', 'canceled')),
			idempotency_key TEXT NOT NULL UNIQUE,
			message_uuid UUID NULL,
			comment_count INT NOT NULL DEFAULT 0,
			first_comment_at TIMESTAMPTZ NOT NULL,
			last_comment_at TIMESTAMPTZ NOT NULL,
			attempts INT NOT NULL DEFAULT 0,
			next_attempt_at TIMESTAMPTZ NULL,
			claimed_at TIMESTAMPTZ NULL,
			last_error TEXT NOT NULL DEFAULT '',
			summary TEXT NOT NULL DEFAULT ''
		);`,
		// At most one unfinished batch per issue, so concurrent flushes cannot
		// send two emails for the same comments.
		`CREATE UNIQUE INDEX IF NOT EXISTS index_integration_scion_digest_batches_active
			ON integration_scion_digest_batches (mapping_id)
			WHERE status IN ('pending', 'queued');`,
		`CREATE INDEX IF NOT EXISTS index_integration_scion_digest_batches_mapping_status
			ON integration_scion_digest_batches (mapping_id, status);`,
		`CREATE TABLE IF NOT EXISTS integration_scion_digest_items (
			id BIGSERIAL PRIMARY KEY,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			integration_id BIGINT NOT NULL DEFAULT 0,
			mapping_id BIGINT NOT NULL REFERENCES integration_scion_issues(id) ON DELETE CASCADE,
			conversation_uuid UUID NOT NULL REFERENCES conversations(uuid) ON DELETE CASCADE ON UPDATE CASCADE,
			repo TEXT NOT NULL,
			issue_number INT NOT NULL,
			comment_id BIGINT NOT NULL,
			author TEXT NOT NULL DEFAULT '',
			comment_created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			body_html TEXT NOT NULL,
			body_text TEXT NOT NULL DEFAULT '',
			media JSONB NOT NULL DEFAULT '[]'::jsonb,
			status TEXT NOT NULL DEFAULT 'pending'
				CHECK (status IN ('pending', 'batched', 'sent', 'failed', 'skipped')),
			batch_id BIGINT NULL REFERENCES integration_scion_digest_batches(id) ON DELETE SET NULL,
			skip_reason TEXT NOT NULL DEFAULT '',
			UNIQUE (mapping_id, comment_id)
		);`,
		`CREATE INDEX IF NOT EXISTS index_integration_scion_digest_items_pending
			ON integration_scion_digest_items (mapping_id, status, created_at);`,
		`CREATE INDEX IF NOT EXISTS index_integration_scion_digest_items_batch
			ON integration_scion_digest_items (batch_id);`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			return err
		}
	}
	return nil
}
