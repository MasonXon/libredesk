package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

func V2_11_0_RC20(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS sso_access_allowed_domains (
			id BIGSERIAL PRIMARY KEY,
			domain TEXT NOT NULL UNIQUE,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			created_by BIGINT NULL REFERENCES users(id) ON DELETE SET NULL,
			CONSTRAINT constraint_sso_access_allowed_domains_on_domain CHECK (length(domain) BETWEEN 1 AND 253)
		);
	`)
	return err
}
