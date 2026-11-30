package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

func V2_10_0_RC5(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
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
	`)
	return err
}
