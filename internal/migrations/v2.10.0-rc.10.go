package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V2_10_0_RC10 adds the cursor that records the last conversation status an
// issue mapped to. Older mappings get an empty cursor, so their first pass only
// records the target instead of overriding a status an agent set by hand.
func V2_10_0_RC10(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	_, err := db.Exec(`
		ALTER TABLE integration_gitlab_issues ADD COLUMN IF NOT EXISTS mapped_status TEXT NOT NULL DEFAULT '';
		ALTER TABLE integration_github_issues ADD COLUMN IF NOT EXISTS mapped_status TEXT NOT NULL DEFAULT '';
	`)
	return err
}
