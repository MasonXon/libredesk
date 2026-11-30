package migrations

import (
	"strconv"

	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

func V2_10_0_RC5(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	// Preserve the config file value on installs that predate the DB setting.
	enabled := true
	if ko.Exists("app.check_updates") {
		enabled = ko.Bool("app.check_updates")
	}

	// On a fresh install schema.sql has already seeded the key with its default,
	// so overwrite it to honour the config file value. The app cannot start with
	// pending migrations, so there is no UI-set value to clobber here.
	_, err := db.Exec(`
		INSERT INTO settings (key, value) VALUES ('app.check_updates', $1::jsonb)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value;
	`, strconv.FormatBool(enabled))
	return err
}
