package main

import (
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestPortalMigrationRunsAfterReleasedVersion(t *testing.T) {
	db := testutil.NewDB(t, "portal_upgrade")
	db.MustExec(`
		ALTER TABLE help_articles DROP COLUMN portal_form_id;
		ALTER TABLE oidc DROP COLUMN enabled_for_portal;
		DROP TABLE portal_forms;
		ALTER TABLE custom_attribute_definitions DROP COLUMN customer_writable;
		DELETE FROM settings WHERE key LIKE 'portal.%';
	`)
	var referencedID int
	if err := db.Get(&referencedID, `INSERT INTO custom_attribute_definitions (name, description, applies_to, key, data_type) VALUES ('Reference', 'Existing customer field', 'contact', 'reference', 'text') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	db.MustExec(`INSERT INTO inboxes (name, channel, config) VALUES ('Chat', 'livechat', jsonb_build_object('prechat_form', jsonb_build_object('users', jsonb_build_object('fields', jsonb_build_array(jsonb_build_object('custom_attribute_id', $1::int))))))`, referencedID)

	db.MustExec(`INSERT INTO settings (key, value) VALUES ('migrations', '["v2.11.0-rc.12"]'::jsonb) ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`)
	_, pending, err := getPendingMigrations(db)
	if err != nil {
		t.Fatal(err)
	}
	byVersion := make(map[string]*migFunc, len(pending))
	for i := range pending {
		byVersion[pending[i].version] = &pending[i]
	}
	portalMigration := byVersion["v2.11.0-rc.13"]
	if portalMigration == nil {
		t.Fatalf("portal migration missing from pending migrations: %+v", pending)
	}
	if byVersion["v2.11.0-rc.14"] == nil {
		t.Fatalf("password-set migration missing from pending migrations: %+v", pending)
	}
	if byVersion["v2.11.0-rc.15"] == nil {
		t.Fatalf("company migration missing from pending migrations: %+v", pending)
	}
	if byVersion["v2.11.0-rc.16"] == nil {
		t.Fatalf("totp migration missing from pending migrations: %+v", pending)
	}
	if byVersion["v2.11.0-rc.17"] == nil {
		t.Fatalf("portal self-registration migration missing from pending migrations: %+v", pending)
	}
	if byVersion["v2.11.0-rc.18"] == nil {
		t.Fatalf("forced two-factor migration missing from pending migrations: %+v", pending)
	}
	if byVersion["v2.11.0-rc.19"] == nil {
		t.Fatalf("SSO access request migration missing from pending migrations: %+v", pending)
	}
	if byVersion["v2.11.0-rc.20"] == nil {
		t.Fatalf("SSO access allowed domains migration missing from pending migrations: %+v", pending)
	}
	if byVersion["v2.11.0-rc.21"] == nil {
		t.Fatalf("integration trigger history migration missing from pending migrations: %+v", pending)
	}
	if byVersion["v2.11.0-rc.22"] == nil {
		t.Fatalf("linked issue backfill migration missing from pending migrations: %+v", pending)
	}
	if byVersion["v2.11.0-rc.23"] == nil {
		t.Fatalf("Scion reply cursor migration missing from pending migrations: %+v", pending)
	}
	if byVersion["v2.11.0-rc.24"] == nil {
		t.Fatalf("Scion customer message cursor migration missing from pending migrations: %+v", pending)
	}
	if byVersion["v2.11.0-rc.25"] == nil {
		t.Fatalf("ignored incoming messages migration missing from pending migrations: %+v", pending)
	}
	if byVersion["v2.11.0-rc.26"] == nil {
		t.Fatalf("SSO allowed domain email verification migration missing from pending migrations: %+v", pending)
	}
	if byVersion["v2.11.0-rc.27"] == nil {
		t.Fatalf("SSO allowed domain role migration missing from pending migrations: %+v", pending)
	}
	if byVersion["v2.11.0-rc.28"] == nil {
		t.Fatalf("SSO login approval migration missing from pending migrations: %+v", pending)
	}
	if byVersion["v2.11.0-rc.29"] == nil {
		t.Fatalf("AI tool redaction migration missing from pending migrations: %+v", pending)
	}
	if byVersion["v2.11.0-rc.30"] == nil {
		t.Fatalf("Feishu notification migration missing from pending migrations: %+v", pending)
	}
	if byVersion["v2.11.0-rc.31"] == nil {
		t.Fatalf("Scion digest migration missing from pending migrations: %+v", pending)
	}
	if byVersion["v2.11.0-rc.32"] == nil {
		t.Fatalf("Scion summary migration missing from pending migrations: %+v", pending)
	}
	if byVersion["v2.11.0-rc.33"] == nil {
		t.Fatalf("post-handoff classification migration missing from pending migrations: %+v", pending)
	}
	if err := portalMigration.fn(db, nil /** fs **/, nil /** ko **/); err != nil {
		t.Fatalf("running portal migration: %v", err)
	}
	var writable bool
	if err := db.Get(&writable, `SELECT customer_writable FROM custom_attribute_definitions WHERE id = $1`, referencedID); err != nil || !writable {
		t.Fatalf("upgrade disabled an existing customer field: %v", err)
	}
	var maxFiles, maxSize int
	if err := db.Get(&maxFiles, `SELECT value::integer FROM settings WHERE key='portal.max_attachments'`); err != nil || maxFiles != 5 {
		t.Fatalf("incorrect default file count: %d, %v", maxFiles, err)
	}
	if err := db.Get(&maxSize, `SELECT value::integer FROM settings WHERE key='portal.max_attachment_size_mb'`); err != nil || maxSize != 0 {
		t.Fatalf("incorrect inherited file size: %d, %v", maxSize, err)
	}
	db.MustExec(`UPDATE settings SET value='2'::jsonb WHERE key IN ('portal.max_attachments','portal.max_attachment_size_mb')`)
	db.MustExec(`UPDATE custom_attribute_definitions SET customer_writable = false WHERE id = $1`, referencedID)
	if err := portalMigration.fn(db, nil /** fs **/, nil /** ko **/); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&writable, `SELECT customer_writable FROM custom_attribute_definitions WHERE id = $1`, referencedID); err != nil || writable {
		t.Fatalf("repeated upgrade undid an admin's permission change: %v", err)
	}
	if err := db.Get(&maxFiles, `SELECT value::integer FROM settings WHERE key='portal.max_attachments'`); err != nil || maxFiles != 2 {
		t.Fatalf("repeated upgrade reset file count: %d, %v", maxFiles, err)
	}
	if err := db.Get(&maxSize, `SELECT value::integer FROM settings WHERE key='portal.max_attachment_size_mb'`); err != nil || maxSize != 2 {
		t.Fatalf("repeated upgrade reset file size: %d, %v", maxSize, err)
	}
	var id int
	if err := db.Get(&id, `INSERT INTO portal_forms (name) VALUES ('Support') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if err := recordMigrationVersion("v2.11.0-rc.13", db); err != nil {
		t.Fatal(err)
	}
	if err := recordMigrationVersion("v2.11.0-rc.14", db); err != nil {
		t.Fatal(err)
	}
	if err := recordMigrationVersion("v2.11.0-rc.15", db); err != nil {
		t.Fatal(err)
	}
	if err := recordMigrationVersion("v2.11.0-rc.16", db); err != nil {
		t.Fatal(err)
	}
	_, pending, err = getPendingMigrations(db)
	if err != nil || len(pending) != 17 || pending[0].version != "v2.11.0-rc.17" || pending[1].version != "v2.11.0-rc.18" || pending[2].version != "v2.11.0-rc.19" || pending[3].version != "v2.11.0-rc.20" || pending[4].version != "v2.11.0-rc.21" || pending[5].version != "v2.11.0-rc.22" || pending[6].version != "v2.11.0-rc.23" || pending[7].version != "v2.11.0-rc.24" || pending[8].version != "v2.11.0-rc.25" || pending[9].version != "v2.11.0-rc.26" || pending[10].version != "v2.11.0-rc.27" || pending[11].version != "v2.11.0-rc.28" || pending[12].version != "v2.11.0-rc.29" || pending[13].version != "v2.11.0-rc.30" || pending[14].version != "v2.11.0-rc.31" || pending[15].version != "v2.11.0-rc.32" || pending[16].version != "v2.11.0-rc.33" {
		t.Fatalf("completed portal upgrade remains pending: %+v, %v", pending, err)
	}
	if err := recordMigrationVersion("v2.11.0-rc.17", db); err != nil {
		t.Fatal(err)
	}
	if err := recordMigrationVersion("v2.11.0-rc.18", db); err != nil {
		t.Fatal(err)
	}
	if err := recordMigrationVersion("v2.11.0-rc.19", db); err != nil {
		t.Fatal(err)
	}
	if err := recordMigrationVersion("v2.11.0-rc.20", db); err != nil {
		t.Fatal(err)
	}
	if err := recordMigrationVersion("v2.11.0-rc.21", db); err != nil {
		t.Fatal(err)
	}
	if err := recordMigrationVersion("v2.11.0-rc.22", db); err != nil {
		t.Fatal(err)
	}
	if err := recordMigrationVersion("v2.11.0-rc.23", db); err != nil {
		t.Fatal(err)
	}
	if err := recordMigrationVersion("v2.11.0-rc.24", db); err != nil {
		t.Fatal(err)
	}
	if err := recordMigrationVersion("v2.11.0-rc.25", db); err != nil {
		t.Fatal(err)
	}
	if err := recordMigrationVersion("v2.11.0-rc.26", db); err != nil {
		t.Fatal(err)
	}
	if err := recordMigrationVersion("v2.11.0-rc.27", db); err != nil {
		t.Fatal(err)
	}
	if err := recordMigrationVersion("v2.11.0-rc.28", db); err != nil {
		t.Fatal(err)
	}
	if err := recordMigrationVersion("v2.11.0-rc.29", db); err != nil {
		t.Fatal(err)
	}
	if err := recordMigrationVersion("v2.11.0-rc.30", db); err != nil {
		t.Fatal(err)
	}
	if err := recordMigrationVersion("v2.11.0-rc.31", db); err != nil {
		t.Fatal(err)
	}
	if err := recordMigrationVersion("v2.11.0-rc.32", db); err != nil {
		t.Fatal(err)
	}
	if err := recordMigrationVersion("v2.11.0-rc.33", db); err != nil {
		t.Fatal(err)
	}
	_, pending, err = getPendingMigrations(db)
	if err != nil || len(pending) != 0 {
		t.Fatalf("completed portal upgrade remains pending: %+v, %v", pending, err)
	}
}
