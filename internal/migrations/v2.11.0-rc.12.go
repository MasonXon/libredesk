package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V2_11_0_RC12 adds Scion as an integration provider and the table that maps a
// conversation to the Scion issue created for it or imported from it.
func V2_11_0_RC12(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	if _, err := db.Exec(`
		ALTER TABLE integrations DROP CONSTRAINT IF EXISTS integrations_provider_check;
		ALTER TABLE integrations ADD CONSTRAINT integrations_provider_check
			CHECK (provider IN ('gitlab', 'github', 'scion'));
	`); err != nil {
		return err
	}

	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS integration_scion_issues (
			id BIGSERIAL PRIMARY KEY,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			integration_id BIGINT NOT NULL DEFAULT 0,
			rule_id TEXT NOT NULL DEFAULT '',
			conversation_uuid UUID NOT NULL REFERENCES conversations(uuid) ON DELETE CASCADE ON UPDATE CASCADE,
			repo TEXT NOT NULL,
			issue_number INT NOT NULL,
			issue_url TEXT NOT NULL DEFAULT '',
			issue_state TEXT NOT NULL DEFAULT 'open',
			mapped_status TEXT NOT NULL DEFAULT '',
			last_comment_id BIGINT NOT NULL DEFAULT 0,
			claim_token TEXT,
			claimed_at TIMESTAMPTZ
		);
		CREATE UNIQUE INDEX IF NOT EXISTS index_integration_scion_issues_on_integration_conversation_rule
			ON integration_scion_issues (integration_id, conversation_uuid, rule_id);
		CREATE UNIQUE INDEX IF NOT EXISTS index_integration_scion_issues_on_repo_number
			ON integration_scion_issues (repo, issue_number) WHERE issue_number > 0;
	`)
	return err
}
