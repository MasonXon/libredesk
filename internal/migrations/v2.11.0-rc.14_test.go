package migrations

import (
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestV2_11_0_RC14PasswordSetBackfill(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_11_0_rc14")
	if _, err := db.Exec(`ALTER TABLE users DROP COLUMN IF EXISTS password_set`); err != nil {
		t.Fatal(err)
	}

	var agentID, contactID int
	if err := db.Get(&agentID, `
		INSERT INTO users (type, email, first_name, "password")
		VALUES ('agent', 'agent@example.com', 'Agent', 'bcrypt-hash')
		RETURNING id
	`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&contactID, `
		INSERT INTO users (type, email, first_name)
		VALUES ('contact', 'contact@example.com', 'Contact')
		RETURNING id
	`); err != nil {
		t.Fatal(err)
	}

	for run := 1; run <= 2; run++ {
		if err := V2_11_0_RC14(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}

	requirePasswordSet := func(id int, want bool, label string) {
		t.Helper()
		var got bool
		if err := db.Get(&got, `SELECT password_set FROM users WHERE id = $1`, id); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("%s password_set = %v, want %v", label, got, want)
		}
	}
	requirePasswordSet(agentID, true, "existing agent")
	requirePasswordSet(contactID, false, "contact")

	var newAgentID int
	if err := db.Get(&newAgentID, `
		INSERT INTO users (type, email, first_name, "password")
		VALUES ('agent', 'new@example.com', 'New', 'bcrypt-hash')
		RETURNING id
	`); err != nil {
		t.Fatal(err)
	}
	if err := V2_11_0_RC14(db, nil, nil); err != nil {
		t.Fatal(err)
	}
	requirePasswordSet(newAgentID, false, "new agent")
}
