package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V2_10_0_RC16 adds admin-configurable login page footer settings.
func V2_10_0_RC16(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	_, err := db.Exec(`
		INSERT INTO settings (key, value) VALUES
			('app.login_footer_show', 'true'::jsonb),
			('app.login_footer_text', '""'::jsonb),
			('app.login_footer_url', '""'::jsonb)
		ON CONFLICT (key) DO NOTHING;
	`)
	return err
}
