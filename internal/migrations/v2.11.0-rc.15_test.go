package migrations

import (
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestV2_11_0_RC15AddsCompany(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_11_0_rc15")
	if _, err := db.Exec(`ALTER TABLE users DROP COLUMN IF EXISTS company`); err != nil {
		t.Fatal(err)
	}

	for run := 1; run <= 2; run++ {
		if err := V2_11_0_RC15(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}

	var contactID int
	if err := db.Get(&contactID, `
		INSERT INTO users (type, email, first_name, company)
		VALUES ('contact', 'company@example.com', 'Contact', 'OpenCSG')
		RETURNING id
	`); err != nil {
		t.Fatal(err)
	}
	var company string
	if err := db.Get(&company, `SELECT company FROM users WHERE id = $1`, contactID); err != nil {
		t.Fatal(err)
	}
	if company != "OpenCSG" {
		t.Fatalf("company = %q, want OpenCSG", company)
	}

	if _, err := db.Exec(`UPDATE users SET company = repeat('a', 141) WHERE id = $1`, contactID); err == nil {
		t.Fatal("company longer than 140 characters was accepted")
	}
}
