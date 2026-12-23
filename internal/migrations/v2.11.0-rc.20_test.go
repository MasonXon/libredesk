package migrations

import (
	"strings"
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestV2_11_0_RC20CreatesSSOAccessAllowedDomains(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_11_0_rc20")
	if _, err := db.Exec(`DROP TABLE IF EXISTS sso_access_allowed_domains`); err != nil {
		t.Fatal(err)
	}

	for run := 1; run <= 2; run++ {
		if err := V2_11_0_RC20(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}

	if _, err := db.Exec(`INSERT INTO sso_access_allowed_domains (domain) VALUES ('example.com')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO sso_access_allowed_domains (domain) VALUES ('example.com')`); err == nil {
		t.Fatal("duplicate domain was accepted")
	}
	if _, err := db.Exec(`INSERT INTO sso_access_allowed_domains (domain) VALUES ('')`); err == nil {
		t.Fatal("empty domain was accepted")
	}
	if _, err := db.Exec(`INSERT INTO sso_access_allowed_domains (domain) VALUES ($1)`, strings.Repeat("a", 254)); err == nil {
		t.Fatal("domain longer than 253 characters was accepted")
	}
}
