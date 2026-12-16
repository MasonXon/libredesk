package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

func V2_11_0_RC19(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS sso_access_requests (
			id BIGSERIAL PRIMARY KEY,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			email TEXT NOT NULL,
			first_name TEXT NOT NULL DEFAULT '',
			last_name TEXT NOT NULL DEFAULT '',
			source TEXT NOT NULL CHECK (source IN ('agent', 'portal')),
			provider_id INT NULL REFERENCES oidc(id) ON DELETE SET NULL,
			provider_name TEXT NOT NULL DEFAULT '',
			email_verified BOOLEAN NOT NULL DEFAULT false,
			status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
			decision TEXT NULL CHECK (decision IN ('agent', 'contact')),
			decided_by BIGINT NULL REFERENCES users(id) ON DELETE SET NULL,
			decided_at TIMESTAMPTZ NULL,
			created_user_id BIGINT NULL REFERENCES users(id) ON DELETE SET NULL,
			UNIQUE(email),
			CONSTRAINT constraint_sso_access_requests_on_email CHECK (length(email) <= 320),
			CONSTRAINT constraint_sso_access_requests_on_first_name CHECK (length(first_name) <= 140),
			CONSTRAINT constraint_sso_access_requests_on_last_name CHECK (length(last_name) <= 140)
		);
		CREATE INDEX IF NOT EXISTS index_sso_access_requests_on_status_created_at
			ON sso_access_requests (status, created_at ASC);
	`)
	return err
}
