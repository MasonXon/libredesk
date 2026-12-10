package migrations

import (
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestV2_10_0_RC19ClearsLocalhostFavicon(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_10_0_rc19")

	db.MustExec(`UPDATE settings SET value = '"http://localhost:9000/favicon.ico"'::jsonb
		WHERE key = 'app.favicon_url'`)

	for run := 1; run <= 2; run++ {
		if err := V2_10_0_RC19(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}

	var value string
	if err := db.Get(&value, `SELECT value::text FROM settings WHERE key = 'app.favicon_url'`); err != nil {
		t.Fatal(err)
	}
	if value != `""` {
		t.Fatalf("app.favicon_url = %s, want \"\"", value)
	}

	// A configured favicon is left alone.
	db.MustExec(`UPDATE settings SET value = '"https://cdn.example.com/favicon.ico"'::jsonb
		WHERE key = 'app.favicon_url'`)
	if err := V2_10_0_RC19(db, nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&value, `SELECT value::text FROM settings WHERE key = 'app.favicon_url'`); err != nil {
		t.Fatal(err)
	}
	if value != `"https://cdn.example.com/favicon.ico"` {
		t.Fatalf("configured favicon was cleared: %s", value)
	}
}

func TestV2_10_0_RC19UnlinksDefaultFooters(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_10_0_rc19_footer")

	oldFooter := `"<span>Powered by <a href=\"https://libredesk.io/\" target=\"_blank\" rel=\"noopener\" style=\"color: #71717a; text-decoration: none;\">libredesk</a></span>"`
	for _, key := range []string{"app.email_footer", "app.login_footer"} {
		db.MustExec(`UPDATE settings SET value = $1::jsonb WHERE key = $2`, oldFooter, key)
	}

	for run := 1; run <= 2; run++ {
		if err := V2_10_0_RC19(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}

	var value string
	for _, key := range []string{"app.email_footer", "app.login_footer"} {
		if err := db.Get(&value, `SELECT value::text FROM settings WHERE key = $1`, key); err != nil {
			t.Fatal(err)
		}
		if value != `"<span>Powered by libredesk</span>"` {
			t.Fatalf("%s = %s, want the link-less default", key, value)
		}
	}

	// Footers edited by the admin are left alone.
	custom := `"<span>Powered by <a href=\"https://example.com\">Acme</a></span>"`
	db.MustExec(`UPDATE settings SET value = $1::jsonb WHERE key = 'app.email_footer'`, custom)
	if err := V2_10_0_RC19(db, nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&value, `SELECT value::text FROM settings WHERE key = 'app.email_footer'`); err != nil {
		t.Fatal(err)
	}
	if value != custom {
		t.Fatalf("configured footer was changed: %s", value)
	}
}
