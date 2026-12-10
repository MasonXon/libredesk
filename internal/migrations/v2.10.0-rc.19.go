package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V2_10_0_RC19 clears the localhost favicon and the upstream "Powered by"
// links that older installs seeded, so public pages stop pointing at the
// developer machine and the default footers no longer link to the upstream
// project while showing the configured brand name.
func V2_10_0_RC19(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	if _, err := db.Exec(`
		UPDATE settings
		SET value = '""'::jsonb, updated_at = now()
		WHERE key = 'app.favicon_url'
		  AND value = '"http://localhost:9000/favicon.ico"'::jsonb;
	`); err != nil {
		return err
	}
	oldFooter := `"<span>Powered by <a href=\"https://libredesk.io/\" target=\"_blank\" rel=\"noopener\" style=\"color: #71717a; text-decoration: none;\">libredesk</a></span>"`
	for _, key := range []string{"app.email_footer", "app.login_footer"} {
		if _, err := db.Exec(`
			UPDATE settings
			SET value = '"<span>Powered by libredesk</span>"'::jsonb, updated_at = now()
			WHERE key = $1
			  AND value = $2::jsonb;
		`, key, oldFooter); err != nil {
			return err
		}
	}
	return nil
}
