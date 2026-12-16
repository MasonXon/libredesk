package migrations

import (
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestV2_11_0_RC17AddsPortalSelfRegistrationSetting(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_11_0_rc17")
	const key = "portal.self_registration_enabled"

	read := func(t *testing.T) string {
		t.Helper()
		var value string
		if err := db.Get(&value, `SELECT value::text FROM settings WHERE "key" = $1`, key); err != nil {
			t.Fatal(err)
		}
		return value
	}

	for run := 1; run <= 2; run++ {
		if err := V2_11_0_RC17(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}
	if got := read(t); got != "false" {
		t.Fatalf("%s = %s, want false", key, got)
	}

	if _, err := db.Exec(`DELETE FROM settings WHERE "key" = $1`, key); err != nil {
		t.Fatal(err)
	}
	if err := V2_11_0_RC17(db, nil, nil); err != nil {
		t.Fatal(err)
	}
	if got := read(t); got != "false" {
		t.Fatalf("%s after delete = %s, want false", key, got)
	}

	if _, err := db.Exec(`UPDATE settings SET value = 'true'::jsonb WHERE "key" = $1`, key); err != nil {
		t.Fatal(err)
	}
	if err := V2_11_0_RC17(db, nil, nil); err != nil {
		t.Fatal(err)
	}
	if got := read(t); got != "true" {
		t.Fatalf("%s overwritten to %s, want true", key, got)
	}
}
