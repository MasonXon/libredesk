package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V2_11_0_RC20 adds the execution history of integration webhooks and
// outbound triggers so admins can inspect failures from the UI.
func V2_11_0_RC20(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS integration_trigger_logs (
			id BIGSERIAL PRIMARY KEY,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			integration_id BIGINT NOT NULL REFERENCES integrations(id) ON DELETE CASCADE,
			source TEXT NOT NULL CHECK (source IN ('webhook', 'outbound')),
			event TEXT NOT NULL DEFAULT '',
			event_id TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL CHECK (status IN ('success', 'failed', 'ignored')),
			http_status INT NOT NULL DEFAULT 0,
			http_status_scope TEXT NOT NULL DEFAULT '' CHECK (http_status_scope IN ('', 'upstream', 'response')),
			repo TEXT NOT NULL DEFAULT '',
			issue_number INT NOT NULL DEFAULT 0,
			conversation_uuid UUID NULL REFERENCES conversations(uuid) ON DELETE SET NULL ON UPDATE CASCADE,
			rule_id TEXT NOT NULL DEFAULT '',
			message TEXT NOT NULL DEFAULT '',
			duration_ms INT NOT NULL DEFAULT 0
		);
		CREATE INDEX IF NOT EXISTS index_integration_trigger_logs_on_integration_created
			ON integration_trigger_logs (integration_id, created_at DESC, id DESC);
	`)
	return err
}
