package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

func V2_11_0_RC17(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	_, err := db.Exec(`
		INSERT INTO settings ("key", value)
		VALUES ('portal.self_registration_enabled', 'false'::jsonb)
		ON CONFLICT ("key") DO NOTHING;
	`)
	return err
}
