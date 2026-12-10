package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V2_10_0_RC16 adds the admin-configurable login page footer.
func V2_10_0_RC16(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	_, err := db.Exec(`
		INSERT INTO settings (key, value) VALUES
			('app.login_footer', '"<span>Powered by <a href=\"https://libredesk.io/\" target=\"_blank\" rel=\"noopener\" style=\"color: #71717a; text-decoration: none;\">libredesk</a></span>"'::jsonb)
		ON CONFLICT (key) DO NOTHING;
	`)
	return err
}
