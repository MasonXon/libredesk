package migrations

import (
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestV2_10_0_RC16AddsLoginFooterSettings(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_10_0_rc16")

	db.MustExec(`DELETE FROM settings WHERE key IN
		('app.login_footer_show', 'app.login_footer_text', 'app.login_footer_url')`)

	for run := 1; run <= 2; run++ {
		if err := V2_10_0_RC16(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}

	var count int
	if err := db.Get(&count, `SELECT count(*) FROM settings WHERE key IN
		('app.login_footer_show', 'app.login_footer_text', 'app.login_footer_url')`); err != nil {
		t.Fatal(err)
	}
	if count != 3 {
		t.Fatalf("login footer settings = %d, want 3", count)
	}

	var show bool
	if err := db.Get(&show, `SELECT value::text::boolean FROM settings WHERE key = 'app.login_footer_show'`); err != nil {
		t.Fatal(err)
	}
	if !show {
		t.Fatal("app.login_footer_show = false, want true")
	}

	for _, key := range []string{"app.login_footer_text", "app.login_footer_url"} {
		var value string
		if err := db.Get(&value, `SELECT value::text FROM settings WHERE key = $1`, key); err != nil {
			t.Fatal(err)
		}
		if value != `""` {
			t.Fatalf("%s = %s, want \"\"", key, value)
		}
	}
}
