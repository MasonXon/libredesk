package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V2_10_0_RC18 adds the priority to SLA policy mapping and the Urgent priority.
func V2_10_0_RC18(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	if _, err := db.Exec(`ALTER TABLE conversation_priorities
		ADD COLUMN IF NOT EXISTS sla_policy_id INT REFERENCES sla_policies(id) ON DELETE SET NULL`); err != nil {
		return err
	}

	_, err := db.Exec(`INSERT INTO conversation_priorities (name)
		SELECT 'Urgent'
		WHERE NOT EXISTS (SELECT 1 FROM conversation_priorities WHERE lower(name) = 'urgent')`)
	return err
}
