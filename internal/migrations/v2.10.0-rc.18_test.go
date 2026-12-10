package migrations

import (
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestV2_10_0_RC18AddsPrioritySLAMappingAndUrgent(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_10_0_rc18")

	db.MustExec(`ALTER TABLE conversation_priorities DROP COLUMN IF EXISTS sla_policy_id`)
	db.MustExec(`DELETE FROM conversation_priorities WHERE lower(name) = 'urgent'`)

	for run := 1; run <= 2; run++ {
		if err := V2_10_0_RC18(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}

	var hasColumn bool
	if err := db.Get(&hasColumn, `SELECT EXISTS (
		SELECT 1 FROM information_schema.columns
		WHERE table_name = 'conversation_priorities' AND column_name = 'sla_policy_id')`); err != nil {
		t.Fatal(err)
	}
	if !hasColumn {
		t.Fatal("conversation_priorities.sla_policy_id was not added")
	}

	var urgentCount int
	if err := db.Get(&urgentCount, `SELECT count(*) FROM conversation_priorities WHERE lower(name) = 'urgent'`); err != nil {
		t.Fatal(err)
	}
	if urgentCount != 1 {
		t.Fatalf("urgent priorities = %d, want 1", urgentCount)
	}
}
