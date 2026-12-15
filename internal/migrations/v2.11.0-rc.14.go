package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

func V2_11_0_RC14(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	_, err := db.Exec(`
		DO $$
		BEGIN
			IF NOT EXISTS (
				SELECT 1 FROM information_schema.columns
				WHERE table_schema = current_schema()
					AND table_name = 'users'
					AND column_name = 'password_set'
			) THEN
				ALTER TABLE users ADD COLUMN password_set BOOLEAN NOT NULL DEFAULT false;
				UPDATE users SET password_set = true WHERE type = 'agent';
			END IF;
		END $$;
	`)
	return err
}
