package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V2_10_0_RC14 separates issue mappings of several outbound rules inside one
// integration, so reordering or editing rules never repoints an existing issue.
func V2_10_0_RC14(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	_, err := db.Exec(`
		ALTER TABLE integration_gitlab_issues ADD COLUMN IF NOT EXISTS rule_id TEXT NOT NULL DEFAULT '';
		ALTER TABLE integration_github_issues ADD COLUMN IF NOT EXISTS rule_id TEXT NOT NULL DEFAULT '';

		ALTER TABLE integration_github_issues
			DROP CONSTRAINT IF EXISTS integration_github_issues_repo_issue_number_key;
		CREATE UNIQUE INDEX IF NOT EXISTS index_integration_github_issues_on_repo_rule_number
			ON integration_github_issues (repo, rule_id, issue_number);

		DROP INDEX IF EXISTS index_integration_gitlab_issues_on_integration_conversation;
		CREATE UNIQUE INDEX IF NOT EXISTS index_integration_gitlab_issues_on_integration_conversation_rule
			ON integration_gitlab_issues (integration_id, conversation_uuid, rule_id);
	`)
	return err
}
