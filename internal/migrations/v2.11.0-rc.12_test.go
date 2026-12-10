package migrations

import (
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestV2_11_0_RC12AddsScionProvider(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_11_0_rc12")

	for run := 1; run <= 2; run++ {
		if err := V2_11_0_RC12(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}

	if _, err := db.Exec(`
		INSERT INTO integrations (provider, name, config)
		VALUES ('scion', 'Scion', '{}'::jsonb)
	`); err != nil {
		t.Fatalf("inserting a Scion integration: %v", err)
	}

	var table *string
	if err := db.Get(&table, `SELECT to_regclass('integration_scion_issues')::text`); err != nil {
		t.Fatal(err)
	}
	if table == nil || *table == "" {
		t.Fatal("integration_scion_issues was not created")
	}
}
