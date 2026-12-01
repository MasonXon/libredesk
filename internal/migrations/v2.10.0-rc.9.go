package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V2_10_0_RC9 turns a GitLab instance into a multi-project one, lets every AI
// provider type have several providers, and adds the SLA warning mode and the
// AI redaction provider reference to the integrations.
func V2_10_0_RC9(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	if _, err := db.Exec(`
		ALTER TABLE integrations ADD COLUMN IF NOT EXISTS sla_warn_mode TEXT NOT NULL DEFAULT 'fixed'
			CHECK (sla_warn_mode IN ('fixed', 'auto'));
		ALTER TABLE integrations ADD COLUMN IF NOT EXISTS ai_redaction_provider_id INT NOT NULL DEFAULT 0;
	`); err != nil {
		return err
	}

	// A GitLab instance now carries a project list. The old single project key
	// becomes the first entry so nothing is lost on upgrade.
	if _, err := db.Exec(`
		UPDATE integrations
		SET config = jsonb_set(
			config - 'project',
			'{projects}',
			CASE
				WHEN btrim(COALESCE(config->>'project', '')) = '' THEN '[]'::jsonb
				ELSE jsonb_build_array(btrim(config->>'project'))
			END,
			true
		)
		WHERE provider = 'gitlab' AND config ? 'project';

		UPDATE integrations
		SET config = jsonb_set(config, '{projects}', '[]'::jsonb, true)
		WHERE provider = 'gitlab' AND NOT (config ? 'projects');
	`); err != nil {
		return err
	}

	// Project uniqueness is enforced by the application now, which compares
	// whole project lists instead of a single project.
	if _, err := db.Exec(`DROP INDEX IF EXISTS index_integrations_on_provider_project`); err != nil {
		return err
	}

	// Each provider type gets its own default instead of one default for the
	// whole table.
	if _, err := db.Exec(`
		DROP INDEX IF EXISTS index_unique_ai_providers_on_type;
		DROP INDEX IF EXISTS index_unique_ai_providers_on_is_default_when_is_default_is_true;

		UPDATE ai_providers SET is_default = FALSE
		WHERE is_default
		  AND id NOT IN (SELECT MIN(id) FROM ai_providers WHERE is_default GROUP BY type);

		UPDATE ai_providers p SET is_default = TRUE
		WHERE p.type IN ('completion', 'embedding')
		  AND NOT EXISTS (SELECT 1 FROM ai_providers d WHERE d.type = p.type AND d.is_default)
		  AND p.id = (SELECT MIN(x.id) FROM ai_providers x WHERE x.type = p.type);

		CREATE UNIQUE INDEX IF NOT EXISTS index_unique_ai_providers_on_type_when_default
			ON ai_providers (type) WHERE is_default;
	`); err != nil {
		return err
	}

	return nil
}
