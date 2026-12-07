package migrations

import (
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestV2_10_0_RC12AllowsSeveralProjectsPerConversation(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_10_0_rc12_multi_mapping")

	db.MustExec(`ALTER TABLE integration_gitlab_issues DROP CONSTRAINT IF EXISTS integration_gitlab_issues_conversation_uuid_key`)

	var firstUUID, secondUUID string
	db.Get(&firstUUID, `INSERT INTO conversations (contact_id, inbox_id, status_id)
		VALUES ((SELECT id FROM users WHERE type = 'contact' LIMIT 1),
		        (SELECT id FROM inboxes LIMIT 1),
		        (SELECT id FROM conversation_statuses LIMIT 1))
		RETURNING uuid`)
	db.Get(&secondUUID, `INSERT INTO conversations (contact_id, inbox_id, status_id)
		VALUES ((SELECT id FROM users WHERE type = 'contact' LIMIT 1),
		        (SELECT id FROM inboxes LIMIT 1),
		        (SELECT id FROM conversation_statuses LIMIT 1))
		RETURNING uuid`)

	db.MustExec(`INSERT INTO integration_gitlab_issues (conversation_uuid, project, issue_iid)
		VALUES ($1, 'team/a', 7), ($1, 'team/b', 7)`, firstUUID)

	for run := 1; run <= 2; run++ {
		if err := V2_10_0_RC12(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}

	var count int
	if err := db.Get(&count, `SELECT count(*) FROM integration_gitlab_issues WHERE conversation_uuid = $1`, firstUUID); err != nil {
		t.Fatalf("reading migrated mappings: %v", err)
	}
	if count != 2 {
		t.Fatalf("mappings = %d, want 2", count)
	}

	if _, err := db.Exec(`INSERT INTO integration_gitlab_issues (integration_id, conversation_uuid, project, issue_iid)
		VALUES (10, $1, 'team/c', 7), (10, $1, 'team/d', 7)`, firstUUID); err == nil {
		t.Fatal("different projects with the same integration and conversation were allowed")
	}

	if _, err := db.Exec(`INSERT INTO integration_gitlab_issues (integration_id, conversation_uuid, project, issue_iid)
		VALUES (10, $1, 'team/a', 7)`, secondUUID); err == nil {
		t.Fatal("the global project issue unique index was dropped")
	}
}
