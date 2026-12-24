package migrations

import (
	"database/sql"
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestV2_11_0_RC27SSOAllowedDomainRoleID(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_11_0_rc27")
	if _, err := db.Exec(`ALTER TABLE sso_access_allowed_domains DROP COLUMN IF EXISTS role_id`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO sso_access_allowed_domains (domain) VALUES ('opencsg.com')`); err != nil {
		t.Fatal(err)
	}

	for run := 1; run <= 2; run++ {
		if err := V2_11_0_RC27(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}

	var roleID sql.NullInt64
	if err := db.Get(&roleID, `SELECT role_id FROM sso_access_allowed_domains WHERE domain = 'opencsg.com'`); err != nil {
		t.Fatal(err)
	}
	if roleID.Valid {
		t.Fatalf("existing row role_id = %d, want NULL", roleID.Int64)
	}

	var roleRef int
	if err := db.Get(&roleRef, `INSERT INTO roles (name, permissions) VALUES ('Custom Agent', ARRAY['conversations:read']) RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&roleID, `INSERT INTO sso_access_allowed_domains (domain, role_id) VALUES ('role.example.com', $1) RETURNING role_id`, roleRef); err != nil {
		t.Fatal(err)
	}
	if !roleID.Valid || int(roleID.Int64) != roleRef {
		t.Fatalf("inserted role_id = %+v, want %d", roleID, roleRef)
	}
	if _, err := db.Exec(`DELETE FROM roles WHERE id = $1`, roleRef); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&roleID, `SELECT role_id FROM sso_access_allowed_domains WHERE domain = 'role.example.com'`); err != nil {
		t.Fatal(err)
	}
	if roleID.Valid {
		t.Fatalf("role_id after role deletion = %d, want NULL", roleID.Int64)
	}
}
