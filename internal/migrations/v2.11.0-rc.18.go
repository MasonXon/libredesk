package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

func V2_11_0_RC18(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	_, err := db.Exec(`
		INSERT INTO settings ("key", value)
		VALUES
			('app.force_2fa_admins', 'false'::jsonb),
			('app.force_2fa_agents', 'false'::jsonb),
			('app.force_2fa_all', 'false'::jsonb),
			('app.force_2fa_grace_hours', '48'::jsonb),
			('app.force_2fa_enforced_at', '0'::jsonb)
		ON CONFLICT ("key") DO NOTHING;
	`)
	return err
}
