package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

func V2_10_0_RC4(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	_, err := db.Exec(`
		INSERT INTO settings (key, value) VALUES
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
	`)
	return err
}
