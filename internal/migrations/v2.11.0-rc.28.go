package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V2_11_0_RC28 adds a per-provider SSO login approval flag. It defaults to
// false so SSO login provisions unknown accounts without approval until an
// administrator opts the provider in.
func V2_11_0_RC28(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	_, err := db.Exec(`
		ALTER TABLE oidc
		ADD COLUMN IF NOT EXISTS require_approval BOOLEAN NOT NULL DEFAULT false;
	`)
	return err
}
