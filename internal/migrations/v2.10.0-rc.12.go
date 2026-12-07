package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V2_10_0_RC12 scopes issue mappings to an integration instance so one ticket can
// be pushed to several tracker projects by separate integration entries.
func V2_10_0_RC12(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	_, err := db.Exec(`
		ALTER TABLE integration_gitlab_issues ADD COLUMN IF NOT EXISTS integration_id BIGINT NOT NULL DEFAULT 0;

		UPDATE integration_gitlab_issues g
		SET integration_id = (
			SELECT i.id FROM integrations i
			WHERE i.provider = 'gitlab'
			  AND (
			      jsonb_exists(COALESCE(i.config->'projects', '[]'::jsonb), g.project)
			      OR COALESCE(i.config->>'project', '') = g.project
			  )
			ORDER BY i.id
			LIMIT 1
		)
		WHERE g.integration_id = 0;

		DO $$
		DECLARE
			r RECORD;
			want int2[];
		BEGIN
			want := ARRAY[(SELECT attnum FROM pg_attribute
			               WHERE attrelid = 'integration_gitlab_issues'::regclass
			                 AND attname = 'conversation_uuid')]::int2[];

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
		END $$;

		CREATE UNIQUE INDEX IF NOT EXISTS index_integration_gitlab_issues_on_integration_conversation
			ON integration_gitlab_issues (integration_id, conversation_uuid);
	`)
	return err
}
