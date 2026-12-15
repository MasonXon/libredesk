package migrations

import (
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestV2_11_0_RC16AddsTOTPColumns(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_11_0_rc16")
	if _, err := db.Exec(`
		ALTER TABLE users
			DROP COLUMN IF EXISTS totp_secret,
			DROP COLUMN IF EXISTS totp_enabled,
			DROP COLUMN IF EXISTS totp_recovery_codes
	`); err != nil {
		t.Fatal(err)
	}

	for run := 1; run <= 2; run++ {
		if err := V2_11_0_RC16(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}

	var contactID int
	if err := db.Get(&contactID, `
		INSERT INTO users (type, email, first_name)
		VALUES ('contact', 'totp@example.com', 'Contact')
		RETURNING id
	`); err != nil {
		t.Fatal(err)
	}

	var row struct {
		Enabled  bool    `db:"totp_enabled"`
		Secret   *string `db:"totp_secret"`
		Recovery string  `db:"totp_recovery_codes"`
	}
	if err := db.Get(&row, `
		SELECT totp_enabled, totp_secret, totp_recovery_codes::text AS totp_recovery_codes
		FROM users WHERE id = $1
	`, contactID); err != nil {
		t.Fatal(err)
	}
	if row.Enabled {
		t.Fatal("totp_enabled should default to false")
	}
	if row.Secret != nil {
		t.Fatal("totp_secret should default to NULL")
	}
	if row.Recovery != "[]" {
		t.Fatalf("totp_recovery_codes = %q, want []", row.Recovery)
	}
}
