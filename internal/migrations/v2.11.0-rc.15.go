package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

func V2_11_0_RC15(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	_, err := db.Exec(`
		DO $$
		BEGIN
			IF NOT EXISTS (
				SELECT 1 FROM information_schema.columns
				WHERE table_schema = current_schema()
					AND table_name = 'users'
					AND column_name = 'company'
			) THEN
				ALTER TABLE users ADD COLUMN company TEXT NULL;
				ALTER TABLE users ADD CONSTRAINT constraint_users_on_company CHECK (LENGTH(company) <= 140);
			END IF;
		END $$;
	`)
	return err
}
