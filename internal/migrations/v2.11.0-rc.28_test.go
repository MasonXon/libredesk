package migrations

import (
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestV2_11_0_RC28OIDCRequireApproval(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_11_0_rc28")
	if _, err := db.Exec(`ALTER TABLE oidc DROP COLUMN IF EXISTS require_approval`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO oidc (name, provider_url, client_id, client_secret) VALUES ('Existing', 'https://id.example.com', '', '')`); err != nil {
		t.Fatal(err)
	}

	for run := 1; run <= 2; run++ {
		if err := V2_11_0_RC28(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}

	var requireApproval bool
	if err := db.Get(&requireApproval, `SELECT require_approval FROM oidc WHERE name = 'Existing'`); err != nil {
		t.Fatal(err)
	}
	if requireApproval {
		t.Fatal("existing row must default to not requiring login approval")
	}

	if err := db.Get(&requireApproval, `
		INSERT INTO oidc (name, provider_url, client_id, client_secret, require_approval)
		VALUES ('Approval', 'https://approval.example.com', '', '', true)
		RETURNING require_approval
	`); err != nil {
		t.Fatal(err)
	}
	if !requireApproval {
		t.Fatal("explicit true must be persisted")
	}
}
