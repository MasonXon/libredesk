package migrations

import (
	"database/sql"
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestV2_11_0_RC19CreatesSSOAccessRequests(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_11_0_rc19")
	if _, err := db.Exec(`DROP TABLE IF EXISTS sso_access_requests`); err != nil {
		t.Fatal(err)
	}

	for run := 1; run <= 2; run++ {
		if err := V2_11_0_RC19(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}

	var providerID int
	if err := db.Get(&providerID, `
		INSERT INTO oidc (name, provider_url, client_id, client_secret)
		VALUES ('Provider', 'https://id.example.com', 'client', 'secret')
		RETURNING id
	`); err != nil {
		t.Fatal(err)
	}
	var requestID int
	if err := db.Get(&requestID, `
		INSERT INTO sso_access_requests (email, first_name, last_name, source, provider_id, provider_name, email_verified)
		VALUES ('person@example.com', 'Person', 'One', 'agent', $1, 'Provider', true)
		RETURNING id
	`, providerID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		INSERT INTO sso_access_requests (email, source)
		VALUES ('person@example.com', 'portal')
	`); err == nil {
		t.Fatal("duplicate email was accepted")
	}
	if _, err := db.Exec(`
		INSERT INTO sso_access_requests (email, source)
		VALUES ('other@example.com', 'unknown')
	`); err == nil {
		t.Fatal("invalid source was accepted")
	}
	if _, err := db.Exec(`
		INSERT INTO sso_access_requests (email, source, decision)
		VALUES ('decision@example.com', 'agent', 'other')
	`); err == nil {
		t.Fatal("invalid decision was accepted")
	}

	if _, err := db.Exec(`DELETE FROM oidc WHERE id = $1`, providerID); err != nil {
		t.Fatal(err)
	}
	var nullProvider sql.NullInt64
	if err := db.Get(&nullProvider, `SELECT provider_id FROM sso_access_requests WHERE id = $1`, requestID); err != nil {
		t.Fatal(err)
	}
	if nullProvider.Valid {
		t.Fatalf("provider_id = %d after provider deletion, want NULL", nullProvider.Int64)
	}
}
