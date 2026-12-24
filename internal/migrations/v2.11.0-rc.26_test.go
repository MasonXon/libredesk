package migrations

import (
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestV2_11_0_RC26SSOAllowedDomainRequireEmailVerified(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_11_0_rc26")
	if _, err := db.Exec(`ALTER TABLE sso_access_allowed_domains DROP COLUMN IF EXISTS require_email_verified`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO sso_access_allowed_domains (domain) VALUES ('opencsg.com')`); err != nil {
		t.Fatal(err)
	}

	for run := 1; run <= 2; run++ {
		if err := V2_11_0_RC26(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}

	var requireVerified bool
	if err := db.Get(&requireVerified, `SELECT require_email_verified FROM sso_access_allowed_domains WHERE domain = 'opencsg.com'`); err != nil {
		t.Fatal(err)
	}
	if !requireVerified {
		t.Fatal("existing opencsg.com row must keep requiring verified email")
	}

	if err := db.Get(&requireVerified, `INSERT INTO sso_access_allowed_domains (domain) VALUES ('example.com') RETURNING require_email_verified`); err != nil {
		t.Fatal(err)
	}
	if !requireVerified {
		t.Fatal("new row without explicit flag must default to requiring verified email")
	}

	if err := db.Get(&requireVerified, `INSERT INTO sso_access_allowed_domains (domain, require_email_verified) VALUES ('unverified.example.com', false) RETURNING require_email_verified`); err != nil {
		t.Fatal(err)
	}
	if requireVerified {
		t.Fatal("explicit false must be persisted")
	}
}
