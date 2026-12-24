package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V2_11_0_RC29 adds per-tool result redaction. It defaults to the default
// preset enabled so existing tools are protected after the upgrade.
func V2_11_0_RC29(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	_, err := db.Exec(`
		ALTER TABLE ai_tools
		ADD COLUMN IF NOT EXISTS redaction JSONB NOT NULL DEFAULT '{"enabled":true,"preset":"default","terms":[]}'::jsonb;
	`)
	return err
}
