package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// Existing Scion mappings are baselined so enabling customer message sync
// never replays ticket history.
func V2_11_0_RC24(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	_, err := db.Exec(`
		ALTER TABLE integration_scion_issues
			ADD COLUMN IF NOT EXISTS last_incoming_message_id BIGINT NOT NULL DEFAULT 0;

		UPDATE integration_scion_issues si
		SET last_incoming_message_id = GREATEST(
			si.last_incoming_message_id,
			COALESCE((
				SELECT MAX(m.id)
				FROM conversation_messages m
				JOIN conversations c ON c.id = m.conversation_id
				WHERE c.uuid = si.conversation_uuid
				  AND m.type = 'incoming'
				  AND m.private = FALSE
			), 0)
		);
	`)
	return err
}
