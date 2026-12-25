package migrations

import (
	"database/sql"
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestV2_11_0_RC33PostHandoffSettings(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_11_0_rc33")
	if _, err := db.Exec(`
		ALTER TABLE ai_assistants DROP CONSTRAINT IF EXISTS constraint_ai_assistants_on_post_handoff_action;
		ALTER TABLE ai_assistants DROP COLUMN IF EXISTS post_handoff_classifier_id;
		ALTER TABLE ai_assistants DROP COLUMN IF EXISTS post_handoff_action;
	`); err != nil {
		t.Fatal(err)
	}

	for run := 1; run <= 2; run++ {
		if err := V2_11_0_RC33(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}

	var supportUserID, classifierUserID int
	if err := db.Get(&supportUserID, `INSERT INTO users (type, first_name, last_name) VALUES ('ai_assistant', 'Support', '') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&classifierUserID, `INSERT INTO users (type, first_name, last_name) VALUES ('ai_assistant', 'Classifier', '') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	var supportID, classifierID int
	if err := db.Get(&supportID, `INSERT INTO ai_assistants (user_id) VALUES ($1) RETURNING id`, supportUserID); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&classifierID, `INSERT INTO ai_assistants (user_id, type) VALUES ($1, 'classification') RETURNING id`, classifierUserID); err != nil {
		t.Fatal(err)
	}

	var stored struct {
		Action       string        `db:"post_handoff_action"`
		ClassifierID sql.NullInt64 `db:"post_handoff_classifier_id"`
	}
	if err := db.Get(&stored, `SELECT post_handoff_action, post_handoff_classifier_id FROM ai_assistants WHERE id = $1`, supportID); err != nil {
		t.Fatal(err)
	}
	if stored.Action != "fallback_team" || stored.ClassifierID.Valid {
		t.Fatalf("defaults = %+v, want fallback_team and NULL classifier", stored)
	}

	if _, err := db.Exec(`UPDATE ai_assistants SET post_handoff_action = 'invalid' WHERE id = $1`, supportID); err == nil {
		t.Fatal("invalid post_handoff_action was accepted")
	}

	if _, err := db.Exec(`UPDATE ai_assistants SET post_handoff_action = 'classify', post_handoff_classifier_id = $1 WHERE id = $2`, classifierID, supportID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM ai_assistants WHERE id = $1`, classifierID); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&stored, `SELECT post_handoff_action, post_handoff_classifier_id FROM ai_assistants WHERE id = $1`, supportID); err != nil {
		t.Fatal(err)
	}
	if stored.Action != "classify" || stored.ClassifierID.Valid {
		t.Fatalf("after deleting classifier = %+v, want action kept and classifier NULL", stored)
	}
}
