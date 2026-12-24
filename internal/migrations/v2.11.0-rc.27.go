package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V2_11_0_RC27 lets an allowlisted domain assign a role to auto-provisioned agents.
func V2_11_0_RC27(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	_, err := db.Exec(`
		ALTER TABLE sso_access_allowed_domains
		ADD COLUMN IF NOT EXISTS role_id INTEGER NULL REFERENCES roles(id) ON DELETE SET NULL;
	`)
	return err
}
