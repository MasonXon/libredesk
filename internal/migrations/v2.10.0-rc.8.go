package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V2_10_0_RC8 turns the single global integration settings into independently
// managed GitLab and GitHub instances.
func V2_10_0_RC8(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS integrations (
			id BIGSERIAL PRIMARY KEY,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			provider TEXT NOT NULL CHECK (provider IN ('gitlab', 'github')),
			name TEXT NOT NULL,
			enabled BOOLEAN NOT NULL DEFAULT FALSE,
			sync_interval TEXT NOT NULL DEFAULT '60s',
			inbox_id INT NOT NULL DEFAULT 0,
			mail_customer BOOLEAN NOT NULL DEFAULT TRUE,
			close_on_close BOOLEAN NOT NULL DEFAULT FALSE,
			closed_status TEXT NOT NULL DEFAULT 'Closed',
			sla_warn_before TEXT NOT NULL DEFAULT '30m',
			redaction_enabled BOOLEAN NOT NULL DEFAULT TRUE,
			redaction_terms TEXT[] NOT NULL DEFAULT '{}',
			ai_redaction_enabled BOOLEAN NOT NULL DEFAULT FALSE,
			ai_redaction_url TEXT NOT NULL DEFAULT '',
			ai_redaction_key TEXT NOT NULL DEFAULT '',
			ai_redaction_model TEXT NOT NULL DEFAULT '',
			api_token TEXT NOT NULL DEFAULT '',
			webhook_secret TEXT NOT NULL DEFAULT '',
			config JSONB NOT NULL DEFAULT '{}'::jsonb
		);
		CREATE INDEX IF NOT EXISTS index_integrations_on_provider ON integrations (provider);
		CREATE UNIQUE INDEX IF NOT EXISTS index_integrations_on_provider_project
			ON integrations (provider, (config->>'project'))
			WHERE provider = 'gitlab' AND COALESCE(config->>'project', '') <> '';
	`)
	if err != nil {
		return err
	}

	_, err = db.Exec(`
		INSERT INTO integrations (
			provider, name, enabled, sync_interval, inbox_id, mail_customer, close_on_close,
			closed_status, sla_warn_before, redaction_enabled, redaction_terms,
			ai_redaction_enabled, ai_redaction_url, ai_redaction_key, ai_redaction_model,
			api_token, webhook_secret, config
		)
		SELECT
			'gitlab',
			'GitLab',
			(
				COALESCE((SELECT (value #>> '{}')::boolean FROM settings WHERE key = 'integration.gitlab.enabled'), FALSE)
				AND COALESCE((SELECT value #>> '{}' FROM settings WHERE key = 'integration.gitlab.token'), '') <> ''
				AND btrim(COALESCE((SELECT value #>> '{}' FROM settings WHERE key = 'integration.gitlab.project'), '')) <> ''
			),
			COALESCE((SELECT value #>> '{}' FROM settings WHERE key = 'integration.sync_interval'), '60s'),
			COALESCE((SELECT (value #>> '{}')::int FROM settings WHERE key = 'integration.inbox_id'), 0),
			COALESCE((SELECT (value #>> '{}')::boolean FROM settings WHERE key = 'integration.mail_customer'), TRUE),
			COALESCE((SELECT (value #>> '{}')::boolean FROM settings WHERE key = 'integration.close_on_close'), FALSE),
			COALESCE((SELECT value #>> '{}' FROM settings WHERE key = 'integration.closed_status'), 'Closed'),
			COALESCE((SELECT value #>> '{}' FROM settings WHERE key = 'integration.sla_warn_before'), '30m'),
			COALESCE((SELECT (value #>> '{}')::boolean FROM settings WHERE key = 'integration.redaction.enabled'), TRUE),
			COALESCE((
				SELECT ARRAY(SELECT jsonb_array_elements_text(value))
				FROM settings WHERE key = 'integration.redaction.terms'
			), '{}'),
			COALESCE((SELECT (value #>> '{}')::boolean FROM settings WHERE key = 'integration.ai_redaction.enabled'), FALSE),
			COALESCE((SELECT value #>> '{}' FROM settings WHERE key = 'integration.ai_redaction.url'), ''),
			COALESCE((SELECT value #>> '{}' FROM settings WHERE key = 'integration.ai_redaction.key'), ''),
			COALESCE((SELECT value #>> '{}' FROM settings WHERE key = 'integration.ai_redaction.model'), ''),
			COALESCE((SELECT value #>> '{}' FROM settings WHERE key = 'integration.gitlab.token'), ''),
			COALESCE((SELECT value #>> '{}' FROM settings WHERE key = 'integration.gitlab.webhook_secret'), ''),
			jsonb_build_object(
				'base_url', COALESCE((SELECT value #>> '{}' FROM settings WHERE key = 'integration.gitlab.base_url'), ''),
				'project', COALESCE((SELECT value #>> '{}' FROM settings WHERE key = 'integration.gitlab.project'), ''),
				'labels', COALESCE((
					SELECT to_jsonb(ARRAY(SELECT jsonb_array_elements_text(value)))
					FROM settings WHERE key = 'integration.gitlab.labels'
				), '[]'::jsonb),
				'trigger_tag', COALESCE((SELECT value #>> '{}' FROM settings WHERE key = 'integration.gitlab.trigger_tag'), '')
			)
		WHERE (
			COALESCE((SELECT value #>> '{}' FROM settings WHERE key = 'integration.gitlab.token'), '') <> ''
			OR COALESCE((SELECT value #>> '{}' FROM settings WHERE key = 'integration.gitlab.project'), '') <> ''
		)
		AND NOT EXISTS (SELECT 1 FROM integrations WHERE provider = 'gitlab');

		INSERT INTO integrations (
			provider, name, enabled, sync_interval, inbox_id, mail_customer, close_on_close,
			closed_status, sla_warn_before, redaction_enabled, redaction_terms,
			ai_redaction_enabled, ai_redaction_url, ai_redaction_key, ai_redaction_model,
			api_token, webhook_secret, config
		)
		SELECT
			'github',
			'GitHub',
			(
				COALESCE((SELECT (value #>> '{}')::boolean FROM settings WHERE key = 'integration.github.enabled'), FALSE)
				AND COALESCE((SELECT value #>> '{}' FROM settings WHERE key = 'integration.github.token'), '') <> ''
				AND COALESCE((
					SELECT jsonb_array_length(value)
					FROM settings
					WHERE key = 'integration.github.repositories' AND jsonb_typeof(value) = 'array'
				), 0) > 0
			),
			COALESCE((SELECT value #>> '{}' FROM settings WHERE key = 'integration.sync_interval'), '60s'),
			COALESCE((SELECT (value #>> '{}')::int FROM settings WHERE key = 'integration.inbox_id'), 0),
			COALESCE((SELECT (value #>> '{}')::boolean FROM settings WHERE key = 'integration.mail_customer'), TRUE),
			COALESCE((SELECT (value #>> '{}')::boolean FROM settings WHERE key = 'integration.close_on_close'), FALSE),
			COALESCE((SELECT value #>> '{}' FROM settings WHERE key = 'integration.closed_status'), 'Closed'),
			COALESCE((SELECT value #>> '{}' FROM settings WHERE key = 'integration.sla_warn_before'), '30m'),
			COALESCE((SELECT (value #>> '{}')::boolean FROM settings WHERE key = 'integration.redaction.enabled'), TRUE),
			COALESCE((
				SELECT ARRAY(SELECT jsonb_array_elements_text(value))
				FROM settings WHERE key = 'integration.redaction.terms'
			), '{}'),
			COALESCE((SELECT (value #>> '{}')::boolean FROM settings WHERE key = 'integration.ai_redaction.enabled'), FALSE),
			COALESCE((SELECT value #>> '{}' FROM settings WHERE key = 'integration.ai_redaction.url'), ''),
			COALESCE((SELECT value #>> '{}' FROM settings WHERE key = 'integration.ai_redaction.key'), ''),
			COALESCE((SELECT value #>> '{}' FROM settings WHERE key = 'integration.ai_redaction.model'), ''),
			COALESCE((SELECT value #>> '{}' FROM settings WHERE key = 'integration.github.token'), ''),
			COALESCE((SELECT value #>> '{}' FROM settings WHERE key = 'integration.github.webhook_secret'), ''),
			jsonb_build_object(
				'repositories', COALESCE((
					SELECT to_jsonb(ARRAY(SELECT jsonb_array_elements_text(value)))
					FROM settings WHERE key = 'integration.github.repositories'
				), '[]'::jsonb),
				'tls_insecure', COALESCE((SELECT (value #>> '{}')::boolean FROM settings WHERE key = 'integration.github.tls_insecure'), FALSE),
				'ca_cert', COALESCE((SELECT value #>> '{}' FROM settings WHERE key = 'integration.github.ca_cert'), ''),
				'baseline_on_first_run', COALESCE((SELECT (value #>> '{}')::boolean FROM settings WHERE key = 'integration.github.baseline_on_first_run'), FALSE),
				'sync_comments', COALESCE((SELECT (value #>> '{}')::boolean FROM settings WHERE key = 'integration.github.sync_comments'), FALSE),
				'tags', COALESCE((
					SELECT to_jsonb(ARRAY(SELECT jsonb_array_elements_text(value)))
					FROM settings WHERE key = 'integration.github.tags'
				), '[]'::jsonb)
			)
		WHERE (
			COALESCE((SELECT value #>> '{}' FROM settings WHERE key = 'integration.github.token'), '') <> ''
			OR COALESCE((SELECT value #>> '{}' FROM settings WHERE key = 'integration.github.repositories'), '[]') <> '[]'
		)
		AND NOT EXISTS (SELECT 1 FROM integrations WHERE provider = 'github');
	`)
	if err != nil {
		return err
	}

	_, err = db.Exec(`DELETE FROM settings WHERE key LIKE 'integration.%'`)
	return err
}
