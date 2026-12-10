package migrations

import (
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestV2_10_0_RC17AddsLoginFooterSetting(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_10_0_rc17")

	db.MustExec(`DELETE FROM settings WHERE key IN
		('app.login_footer', 'app.login_footer_show', 'app.login_footer_text', 'app.login_footer_url')`)
	db.MustExec(`INSERT INTO settings (key, value) VALUES
		('app.login_footer_show', 'true'::jsonb),
		('app.login_footer_text', '""'::jsonb),
		('app.login_footer_url', '""'::jsonb)`)

	if err := V2_10_0_RC17(db, nil, nil); err != nil {
		t.Fatal(err)
	}

	var value string
	if err := db.Get(&value, `SELECT value::text FROM settings WHERE key = 'app.login_footer'`); err != nil {
		t.Fatal(err)
	}
	if value == `""` {
		t.Fatal("app.login_footer is empty, want default footer HTML")
	}
}

func TestV2_10_0_RC17PreservesLegacyFooterValue(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_10_0_rc17_legacy")

	db.MustExec(`DELETE FROM settings WHERE key IN
		('app.login_footer', 'app.login_footer_show', 'app.login_footer_text', 'app.login_footer_url')`)
	db.MustExec(`INSERT INTO settings (key, value) VALUES
		('app.login_footer_show', 'true'::jsonb),
		('app.login_footer_text', '"Powered by CSGHub"'::jsonb),
		('app.login_footer_url', '"https://example.com"'::jsonb)`)

	if err := V2_10_0_RC17(db, nil, nil); err != nil {
		t.Fatal(err)
	}

	var value string
	if err := db.Get(&value, `SELECT value::text FROM settings WHERE key = 'app.login_footer'`); err != nil {
		t.Fatal(err)
	}
	want := `"<a href=\"https://example.com\" target=\"_blank\" rel=\"noopener\">Powered by CSGHub</a>"`
	if value != want {
		t.Fatalf("app.login_footer = %s, want %s", value, want)
	}
}
