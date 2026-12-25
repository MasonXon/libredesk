package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V2_11_0_RC32 adds the Scion summary markers on issue mappings and the
// rendered snapshot on digest batches.
func V2_11_0_RC32(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	statements := []string{
		`ALTER TABLE integration_scion_issues ADD COLUMN IF NOT EXISTS close_summary_key TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE integration_scion_issues ADD COLUMN IF NOT EXISTS reopen_summary_key TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE integration_scion_issues ADD COLUMN IF NOT EXISTS label_summary_key TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE integration_scion_digest_batches ADD COLUMN IF NOT EXISTS snapshot JSONB NOT NULL DEFAULT '{}'::jsonb`,
		`UPDATE integration_scion_issues SET close_summary_key = 'legacy' WHERE issue_state = 'closed' AND close_summary_key = ''`,
		`UPDATE integration_scion_issues SET label_summary_key = 'legacy' WHERE label_summary_key = ''`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			return err
		}
	}
	return nil
}
