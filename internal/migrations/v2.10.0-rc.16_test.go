package migrations

import (
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestV2_10_0_RC16AddsLoginFooterSetting(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_10_0_rc16")

	db.MustExec(`DELETE FROM settings WHERE key = 'app.login_footer'`)

	for run := 1; run <= 2; run++ {
		if err := V2_10_0_RC16(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}

	var count int
	if err := db.Get(&count, `SELECT count(*) FROM settings WHERE key = 'app.login_footer'`); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("login footer settings = %d, want 1", count)
	}

	var value string
	if err := db.Get(&value, `SELECT value::text FROM settings WHERE key = 'app.login_footer'`); err != nil {
		t.Fatal(err)
	}
	if value == `""` {
		t.Fatal("app.login_footer is empty, want default footer HTML")
	}
}
