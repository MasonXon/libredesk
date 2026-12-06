package migrations

import (
	"strings"
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestV2_10_0_RC10AddsMappedStatus(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_10_0_rc10_mapped_status")

	db.MustExec(`ALTER TABLE integration_gitlab_issues DROP COLUMN IF EXISTS mapped_status`)
	db.MustExec(`ALTER TABLE integration_github_issues DROP COLUMN IF EXISTS mapped_status`)

	for run := 1; run <= 2; run++ {
		if err := V2_10_0_RC10(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}

	for _, table := range []string{"integration_gitlab_issues", "integration_github_issues"} {
		var (
			exists  bool
			notNull bool
			def     string
		)
		if err := db.QueryRow(`
			SELECT EXISTS (
				SELECT 1 FROM information_schema.columns
				WHERE table_name = $1 AND column_name = 'mapped_status'
			)`, table).Scan(&exists); err != nil {
			t.Fatalf("checking %s.mapped_status: %v", table, err)
		}
		if !exists {
			t.Fatalf("%s.mapped_status was not added", table)
		}
		if err := db.QueryRow(`
			SELECT is_nullable = 'NO', COALESCE(column_default, '')
			FROM information_schema.columns
			WHERE table_name = $1 AND column_name = 'mapped_status'
		`, table).Scan(&notNull, &def); err != nil {
			t.Fatalf("reading %s.mapped_status definition: %v", table, err)
		}
		if !notNull || !strings.Contains(def, "''") {
			t.Fatalf("%s.mapped_status = notNull=%v default=%q, want NOT NULL DEFAULT ''", table, notNull, def)
		}
	}
}
