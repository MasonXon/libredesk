package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V2_10_0_RC11 lets a classification assistant replace the routing already set
// on a conversation instead of only adding to it.
func V2_10_0_RC11(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	_, err := db.Exec(`
		ALTER TABLE ai_assistants ADD COLUMN IF NOT EXISTS overwrite_existing BOOLEAN NOT NULL DEFAULT false;
	`)
	return err
}
