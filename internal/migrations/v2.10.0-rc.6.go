package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

func V2_10_0_RC6(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	_, err := db.Exec(`
		ALTER TABLE ai_assistants ADD COLUMN IF NOT EXISTS type TEXT NOT NULL DEFAULT 'support';
		ALTER TABLE ai_assistants ADD COLUMN IF NOT EXISTS classification_categories JSONB NOT NULL DEFAULT '[]'::jsonb;
		ALTER TABLE ai_assistants ADD COLUMN IF NOT EXISTS min_confidence DOUBLE PRECISION NOT NULL DEFAULT 0.6;
		ALTER TABLE ai_assistants ADD COLUMN IF NOT EXISTS low_confidence_action TEXT NOT NULL DEFAULT 'skip';
		ALTER TABLE ai_assistants ADD COLUMN IF NOT EXISTS classification_tag TEXT NOT NULL DEFAULT '';

		DO $$
		BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'constraint_ai_assistants_on_type') THEN
				ALTER TABLE ai_assistants
					ADD CONSTRAINT constraint_ai_assistants_on_type CHECK (type IN ('support', 'classification'));
			END IF;
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'constraint_ai_assistants_on_low_confidence_action') THEN
				ALTER TABLE ai_assistants
					ADD CONSTRAINT constraint_ai_assistants_on_low_confidence_action CHECK (low_confidence_action IN ('skip', 'fallback'));
			END IF;
			IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'constraint_ai_assistants_on_min_confidence') THEN
				ALTER TABLE ai_assistants
					ADD CONSTRAINT constraint_ai_assistants_on_min_confidence CHECK (min_confidence >= 0 AND min_confidence <= 1);
			END IF;
		END $$;

		INSERT INTO settings (key, value) VALUES
			('integration.gitlab.webhook_secret', '""'::jsonb),
			('integration.github.webhook_secret', '""'::jsonb),
			('integration.sync_interval', '"60s"'::jsonb),
			('integration.gitlab.enabled', 'false'::jsonb),
			('integration.gitlab.base_url', '""'::jsonb),
			('integration.gitlab.token', '""'::jsonb),
			('integration.gitlab.project', '""'::jsonb),
			('integration.gitlab.labels', '[]'::jsonb),
			('integration.gitlab.trigger_tag', '"转研发"'::jsonb),
			('integration.github.enabled', 'false'::jsonb),
			('integration.github.token', '""'::jsonb),
			('integration.github.repositories', '[]'::jsonb),
			('integration.github.tls_insecure', 'false'::jsonb),
			('integration.github.ca_cert', '""'::jsonb),
			('integration.redaction.enabled', 'true'::jsonb),
			('integration.redaction.terms', '[]'::jsonb),
			('integration.ai_redaction.enabled', 'false'::jsonb),
			('integration.ai_redaction.url', '""'::jsonb),
			('integration.ai_redaction.key', '""'::jsonb),
			('integration.ai_redaction.model', '""'::jsonb)
		ON CONFLICT (key) DO NOTHING;

		UPDATE roles
		SET permissions = array_append(permissions, 'integrations:manage')
		WHERE name = 'Admin' AND NOT ('integrations:manage' = ANY(permissions));

		-- AI classification is configured on assistants and triggered by
		-- automation rules now, the standalone settings are gone.
		DELETE FROM settings WHERE key LIKE 'ai.classification.%';
	`)
	return err
}
