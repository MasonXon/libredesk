package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V2_10_0_RC17 clears the localhost favicon and the upstream "Powered by"
// link that older installs seeded, so public pages stop pointing at the
// developer machine and the default email footer no longer links to the
// upstream project while showing the configured brand name.
func V2_10_0_RC17(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	if _, err := db.Exec(`
		UPDATE settings
		SET value = '""'::jsonb, updated_at = now()
		WHERE key = 'app.favicon_url'
		  AND value = '"http://localhost:9000/favicon.ico"'::jsonb;
	`); err != nil {
		return err
	}
	_, err := db.Exec(`
		UPDATE settings
		SET value = '"<span>Powered by libredesk</span>"'::jsonb, updated_at = now()
		WHERE key = 'app.email_footer'
		  AND value = '"<span>Powered by <a href=\"https://libredesk.io/\" target=\"_blank\" rel=\"noopener\" style=\"color: #71717a; text-decoration: none;\">libredesk</a></span>"'::jsonb;
	`)
	return err
}
