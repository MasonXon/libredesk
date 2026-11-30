package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V2_10_0_RC7 adds recoverable import claims to the issue tracker mappings.
func V2_10_0_RC7(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	_, err := db.Exec(`
		INSERT INTO settings (key, value) VALUES
			('integration.inbox_id', '0'::jsonb),
			('integration.mail_customer', 'true'::jsonb),
			('integration.close_on_close', 'false'::jsonb),
			('integration.closed_status', '"Closed"'::jsonb),
			('integration.sla_warn_before', '"30m"'::jsonb),
			('integration.github.baseline_on_first_run', 'true'::jsonb),
			('integration.github.sync_comments', 'true'::jsonb),
			('integration.github.tags', '["GitHub"]'::jsonb)
		ON CONFLICT (key) DO NOTHING;

		CREATE TABLE IF NOT EXISTS integration_gitlab_issues (
			id BIGSERIAL PRIMARY KEY,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			conversation_uuid UUID NOT NULL REFERENCES conversations(uuid) ON DELETE CASCADE ON UPDATE CASCADE,
			project TEXT NOT NULL,
			issue_iid INT NOT NULL,
			issue_url TEXT NOT NULL DEFAULT '',
			issue_state TEXT NOT NULL DEFAULT 'opened',
			last_note_id BIGINT NOT NULL DEFAULT 0,
			UNIQUE (conversation_uuid),
			UNIQUE (project, issue_iid)
		);

		CREATE TABLE IF NOT EXISTS integration_github_issues (
			id BIGSERIAL PRIMARY KEY,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			repo TEXT NOT NULL,
			issue_number INT NOT NULL,
			conversation_uuid UUID NULL REFERENCES conversations(uuid) ON DELETE SET NULL ON UPDATE CASCADE,
			issue_url TEXT NOT NULL DEFAULT '',
			issue_state TEXT NOT NULL DEFAULT 'open',
			last_comment_id BIGINT NOT NULL DEFAULT 0,
			last_outgoing_message_id BIGINT NOT NULL DEFAULT 0,
			UNIQUE (repo, issue_number)
		);
		CREATE INDEX IF NOT EXISTS index_integration_github_issues_on_conversation_uuid
			ON integration_github_issues (conversation_uuid);

		CREATE TABLE IF NOT EXISTS integration_github_repos (
			repo TEXT PRIMARY KEY,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			baselined BOOLEAN NOT NULL DEFAULT FALSE
		);

		CREATE TABLE IF NOT EXISTS integration_sla_notices (
			id BIGSERIAL PRIMARY KEY,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			conversation_uuid UUID NOT NULL REFERENCES conversations(uuid) ON DELETE CASCADE ON UPDATE CASCADE,
			metric TEXT NOT NULL,
			deadline_at TIMESTAMPTZ NOT NULL,
			notice_type TEXT NOT NULL,
			UNIQUE (conversation_uuid, metric, deadline_at, notice_type)
		);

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
