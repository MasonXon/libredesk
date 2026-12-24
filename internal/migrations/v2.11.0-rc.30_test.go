package migrations

import (
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestV2_11_0_RC30FeishuTables(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_11_0_rc29")
	if _, err := db.Exec(`
		DROP TABLE IF EXISTS feishu_notification_queue;
		DROP TABLE IF EXISTS feishu_user_bindings;
		DROP TABLE IF EXISTS feishu_apps;
	`); err != nil {
		t.Fatal(err)
	}

	for run := 1; run <= 2; run++ {
		if err := V2_11_0_RC30(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}

	var enumCount int
	if err := db.Get(&enumCount, `
		SELECT COUNT(*)
		FROM pg_enum e
		JOIN pg_type t ON t.oid = e.enumtypid
		WHERE t.typname = 'notification_channel' AND e.enumlabel = 'feishu'
	`); err != nil {
		t.Fatal(err)
	}
	if enumCount != 1 {
		t.Fatalf("notification_channel enum feishu values = %d, want 1", enumCount)
	}

	for _, table := range []string{"feishu_apps", "feishu_user_bindings", "feishu_notification_queue"} {
		var exists bool
		if err := db.Get(&exists, `
			SELECT EXISTS (
				SELECT 1 FROM information_schema.tables
				WHERE table_schema = 'public' AND table_name = $1
			)
		`, table); err != nil {
			t.Fatal(err)
		}
		if !exists {
			t.Fatalf("table %q was not created", table)
		}
	}

	for _, constraint := range []string{
		"constraint_feishu_apps_on_name",
		"constraint_feishu_apps_on_app_id",
		"constraint_feishu_apps_on_secret",
		"constraint_uniq_feishu_user_bindings_user_app",
		"constraint_uniq_feishu_user_bindings_app_open",
	} {
		var count int
		if err := db.Get(&count, `SELECT COUNT(*) FROM pg_constraint WHERE conname = $1`, constraint); err != nil {
			t.Fatal(err)
		}
		if count != 1 {
			t.Fatalf("constraint %q count = %d, want 1", constraint, count)
		}
	}

	var indexCount int
	if err := db.Get(&indexCount, `
		SELECT COUNT(*) FROM pg_indexes
		WHERE schemaname = 'public'
		  AND indexname IN (
			'index_feishu_user_bindings_on_user_id',
			'index_feishu_notification_queue_on_send_at'
		  )
	`); err != nil {
		t.Fatal(err)
	}
	if indexCount != 2 {
		t.Fatalf("feishu indexes = %d, want 2", indexCount)
	}

	var app struct {
		BaseURL   string `db:"base_url"`
		Enabled   bool   `db:"enabled"`
		IsDefault bool   `db:"is_default"`
	}
	if err := db.Get(&app, `
		INSERT INTO feishu_apps (app_id) VALUES ('cli_migration')
		RETURNING base_url, enabled, is_default
	`); err != nil {
		t.Fatal(err)
	}
	if app.BaseURL != "https://open.feishu.cn" || app.Enabled || !app.IsDefault {
		t.Fatalf("default feishu app = %#v", app)
	}

	var appID int
	if err := db.Get(&appID, `SELECT id FROM feishu_apps WHERE app_id = 'cli_migration'`); err != nil {
		t.Fatal(err)
	}
	var user1, user2 int
	if err := db.Get(&user1, `INSERT INTO users (type, email, first_name, last_name) VALUES ('agent', 'migration1@example.com', 'One', '') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&user2, `INSERT INTO users (type, email, first_name, last_name) VALUES ('agent', 'migration2@example.com', 'Two', '') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		INSERT INTO feishu_user_bindings (user_id, app_id, open_id)
		VALUES ($1, $2, 'ou_migration')
	`, user1, appID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		INSERT INTO feishu_user_bindings (user_id, app_id, open_id)
		VALUES ($1, $2, 'ou_migration')
	`, user2, appID); err == nil {
		t.Fatal("duplicate (app_id, open_id) binding was accepted")
	}
	if _, err := db.Exec(`
		INSERT INTO feishu_user_bindings (user_id, app_id, open_id)
		VALUES ($1, $2, 'ou_other')
	`, user1, appID); err == nil {
		t.Fatal("duplicate (user_id, app_id) binding was accepted")
	}

	if err := V2_11_0_RC30(db, nil, nil); err != nil {
		t.Fatalf("migration rerun with existing data: %v", err)
	}
}
