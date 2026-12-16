package migrations

import (
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestV2_11_0_RC18AddsForcedTwoFactorSettings(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_11_0_rc18")
	keys := map[string]string{
		"app.force_2fa_admins":      "false",
		"app.force_2fa_agents":      "false",
		"app.force_2fa_all":         "false",
		"app.force_2fa_grace_hours": "48",
		"app.force_2fa_enforced_at": "0",
	}

	read := func(t *testing.T, key string) string {
		t.Helper()
		var value string
		if err := db.Get(&value, `SELECT value::text FROM settings WHERE "key" = $1`, key); err != nil {
			t.Fatal(err)
		}
		return value
	}

	for run := 1; run <= 2; run++ {
		if err := V2_11_0_RC18(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}
	for key, want := range keys {
		if got := read(t, key); got != want {
			t.Fatalf("%s = %s, want %s", key, got, want)
		}
	}

	for key := range keys {
		if _, err := db.Exec(`DELETE FROM settings WHERE "key" = $1`, key); err != nil {
			t.Fatal(err)
		}
	}
	if err := V2_11_0_RC18(db, nil, nil); err != nil {
		t.Fatal(err)
	}
	for key, want := range keys {
		if got := read(t, key); got != want {
			t.Fatalf("%s after delete = %s, want %s", key, got, want)
		}
	}

	if _, err := db.Exec(`UPDATE settings SET value = 'true'::jsonb WHERE "key" = 'app.force_2fa_admins'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE settings SET value = '12'::jsonb WHERE "key" = 'app.force_2fa_grace_hours'`); err != nil {
		t.Fatal(err)
	}
	if err := V2_11_0_RC18(db, nil, nil); err != nil {
		t.Fatal(err)
	}
	if got := read(t, "app.force_2fa_admins"); got != "true" {
		t.Fatalf("app.force_2fa_admins overwritten to %s, want true", got)
	}
	if got := read(t, "app.force_2fa_grace_hours"); got != "12" {
		t.Fatalf("app.force_2fa_grace_hours overwritten to %s, want 12", got)
	}
}
