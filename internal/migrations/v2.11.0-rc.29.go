package migrations

import (
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
)

// V2_11_0_RC29 adds Feishu personal notification bindings and the persistent
// Feishu delivery queue.
func V2_11_0_RC29(db *sqlx.DB, fs stuffbin.FileSystem, ko *koanf.Koanf) error {
	if _, err := db.Exec(`ALTER TYPE notification_channel ADD VALUE IF NOT EXISTS 'feishu';`); err != nil {
		return err
	}

	statements := []string{
		`CREATE TABLE IF NOT EXISTS feishu_apps (
			id SERIAL PRIMARY KEY,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			name TEXT NOT NULL DEFAULT 'Feishu',
			app_id TEXT NOT NULL UNIQUE,
			app_secret TEXT NOT NULL DEFAULT '',
			base_url TEXT NOT NULL DEFAULT 'https://open.feishu.cn',
			enabled BOOLEAN NOT NULL DEFAULT FALSE,
			is_default BOOLEAN NOT NULL DEFAULT TRUE,
			CONSTRAINT constraint_feishu_apps_on_name CHECK (length(name) <= 255),
			CONSTRAINT constraint_feishu_apps_on_app_id CHECK (length(app_id) <= 255),
			CONSTRAINT constraint_feishu_apps_on_secret CHECK (length(app_secret) <= 500)
		);`,
		`CREATE TABLE IF NOT EXISTS feishu_user_bindings (
			id BIGSERIAL PRIMARY KEY,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE ON UPDATE CASCADE,
			app_id INT NOT NULL REFERENCES feishu_apps(id) ON DELETE CASCADE ON UPDATE CASCADE,
			open_id TEXT NOT NULL,
			union_id TEXT NOT NULL DEFAULT '',
			feishu_user_id TEXT NOT NULL DEFAULT '',
			tenant_key TEXT NOT NULL DEFAULT '',
			display_name TEXT NOT NULL DEFAULT '',
			avatar_url TEXT NOT NULL DEFAULT '',
			CONSTRAINT constraint_uniq_feishu_user_bindings_user_app UNIQUE (user_id, app_id),
			CONSTRAINT constraint_uniq_feishu_user_bindings_app_open UNIQUE (app_id, open_id)
		);`,
		`CREATE INDEX IF NOT EXISTS index_feishu_user_bindings_on_user_id ON feishu_user_bindings(user_id);`,
		`CREATE TABLE IF NOT EXISTS feishu_notification_queue (
			id BIGSERIAL PRIMARY KEY,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE ON UPDATE CASCADE,
			app_id INT NOT NULL REFERENCES feishu_apps(id) ON DELETE CASCADE ON UPDATE CASCADE,
			notification_type user_notification_type NOT NULL,
			title TEXT NOT NULL,
			body TEXT NOT NULL DEFAULT '',
			link_url TEXT NOT NULL DEFAULT '',
			attempts INT NOT NULL DEFAULT 0,
			send_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			last_error TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE INDEX IF NOT EXISTS index_feishu_notification_queue_on_send_at ON feishu_notification_queue(send_at);`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			return err
		}
	}
	return nil
}
