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
	`)
	if err != nil {
		return err
	}

	// Pending GitLab imports keep issue_iid = 0 until the external issue exists,
	// so several may be in flight for one project; real issues stay unique per
	// project. Older deployments may carry the old UNIQUE (project, issue_iid)
	// under a name this migration does not know, so find it by its columns
	// instead of guessing the constraint name.
	_, err = db.Exec(`
		DO $$
		DECLARE
			r RECORD;
			want int2[];
		BEGIN
			want := ARRAY[
				(SELECT attnum FROM pg_attribute
				 WHERE attrelid = 'integration_gitlab_issues'::regclass AND attname = 'project'),
				(SELECT attnum FROM pg_attribute
				 WHERE attrelid = 'integration_gitlab_issues'::regclass AND attname = 'issue_iid')
			]::int2[];

			FOR r IN
				SELECT conname
				FROM pg_constraint
				WHERE conrelid = 'integration_gitlab_issues'::regclass
				  AND contype = 'u'
				  AND conkey::int2[] @> want
				  AND conkey::int2[] <@ want
			LOOP
				EXECUTE format('ALTER TABLE integration_gitlab_issues DROP CONSTRAINT %I', r.conname);
			END LOOP;

			FOR r IN
				SELECT c.relname AS index_name
				FROM pg_index i
				JOIN pg_class c ON c.oid = i.indexrelid
				WHERE i.indrelid = 'integration_gitlab_issues'::regclass
				  AND i.indisunique
				  AND i.indpred IS NULL
				  AND i.indnatts = 2
				  AND (
					  SELECT array_agg(a.attname::text ORDER BY a.attname::text)
					  FROM pg_attribute a
					  WHERE a.attrelid = i.indrelid AND a.attnum = ANY (i.indkey)
				  ) = ARRAY['issue_iid', 'project']::text[]
			LOOP
				EXECUTE format('DROP INDEX %I', r.index_name);
			END LOOP;
		END $$;

		CREATE UNIQUE INDEX IF NOT EXISTS index_integration_gitlab_issues_on_project_iid
			ON integration_gitlab_issues (project, issue_iid) WHERE issue_iid > 0;
	`)
	return err
}
