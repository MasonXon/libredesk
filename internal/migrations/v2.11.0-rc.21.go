package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

func V2_11_0_RC21(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	_, err := db.Exec(`
		ALTER TABLE sso_access_allowed_domains
		ADD COLUMN IF NOT EXISTS require_email_verified BOOLEAN NOT NULL DEFAULT true;
	`)
	return err
}
