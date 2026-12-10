package migrations

import (
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestV2_10_0_RC13AllowsSeveralProjectsPerConversation(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_10_0_rc13_multi_mapping")

	db.MustExec(`ALTER TABLE integration_gitlab_issues DROP CONSTRAINT IF EXISTS integration_gitlab_issues_conversation_uuid_key`)

	var contactID, inboxID int
	if err := db.Get(&contactID, `INSERT INTO users (type, email, first_name) VALUES ('contact', 'migration@example.com', 'Contact') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&inboxID, `INSERT INTO inboxes (name, channel) VALUES ('Test', 'email') RETURNING id`); err != nil {
		t.Fatal(err)
	}

	var firstUUID, secondUUID string
	if err := db.Get(&firstUUID, `INSERT INTO conversations (contact_id, inbox_id, status_id)
		VALUES ($1, $2, (SELECT id FROM conversation_statuses LIMIT 1))
		RETURNING uuid`, contactID, inboxID); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&secondUUID, `INSERT INTO conversations (contact_id, inbox_id, status_id)
		VALUES ($1, $2, (SELECT id FROM conversation_statuses LIMIT 1))
		RETURNING uuid`, contactID, inboxID); err != nil {
		t.Fatal(err)
	}

	// Two integration entries mirror the same conversation to different
	// projects; rc.13 scoped the old one-row-per-conversation guarantee to the
	// integration, and rc.14 scoped it further to the outbound rule.
	db.MustExec(`INSERT INTO integration_gitlab_issues (integration_id, conversation_uuid, project, issue_iid)
		VALUES (1, $1, 'team/a', 7), (2, $1, 'team/b', 7)`, firstUUID)

	for run := 1; run <= 2; run++ {
		if err := V2_10_0_RC13(db, nil, nil); err != nil {
			t.Fatalf("migration rc.13 run %d: %v", run, err)
		}
		if err := V2_10_0_RC14(db, nil, nil); err != nil {
			t.Fatalf("migration rc.14 run %d: %v", run, err)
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
