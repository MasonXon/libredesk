package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V2_10_0_RC7 adds recoverable import claims to the issue tracker mappings.
func V2_10_0_RC7(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	_, err := db.Exec(`
		ALTER TABLE integration_github_issues ADD COLUMN IF NOT EXISTS claim_token TEXT;
		ALTER TABLE integration_github_issues ADD COLUMN IF NOT EXISTS claimed_at TIMESTAMPTZ;

		ALTER TABLE integration_gitlab_issues ADD COLUMN IF NOT EXISTS claim_token TEXT;
		ALTER TABLE integration_gitlab_issues ADD COLUMN IF NOT EXISTS claimed_at TIMESTAMPTZ;

		-- Pending GitLab imports keep issue_iid = 0 until the external issue
		-- exists, so several may be in flight for one project. Real issues stay
		-- unique per project.
		ALTER TABLE integration_gitlab_issues
			DROP CONSTRAINT IF EXISTS integration_gitlab_issues_project_issue_iid_key;
		CREATE UNIQUE INDEX IF NOT EXISTS index_integration_gitlab_issues_on_project_iid
			ON integration_gitlab_issues (project, issue_iid) WHERE issue_iid > 0;
	`)
	return err
}
