package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

func V2_11_0_RC25(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS ignored_incoming_messages (
			source_id TEXT PRIMARY KEY,
			inbox_id BIGINT NULL REFERENCES inboxes(id) ON DELETE SET NULL,
			channel TEXT NOT NULL,
			sender_email TEXT NOT NULL,
			reason TEXT NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			CONSTRAINT constraint_ignored_incoming_messages_on_source_id CHECK (source_id <> '')
		);
	`)
	return err
}
