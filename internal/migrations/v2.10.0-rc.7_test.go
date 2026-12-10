package migrations

import (
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/jmoiron/sqlx"
)

// TestV2_10_0_RC7ReplacesLegacyUniqueness runs the migration twice on a table
// shaped like an older deployment, where (project, issue_iid) is unique under a
// constraint name the migration does not know. The old constraint must be found
// by its columns and dropped, and the partial index that allows several pending
// imports must survive repeated runs.
func TestV2_10_0_RC7ReplacesLegacyUniqueness(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_10_0_rc7")

	// A fresh database starts from the current schema, so rebuild the legacy
	// table the migration was written for.
	if _, err := db.Exec(`DROP TABLE integration_gitlab_issues CASCADE`); err != nil {
		t.Fatalf("dropping current table: %v", err)
	}
	if err := V2_10_0_RC7(db, nil, nil); err != nil {
		t.Fatalf("creating legacy table: %v", err)
	}

	if _, err := db.Exec(`ALTER TABLE integration_gitlab_issues
		ADD CONSTRAINT legacy_project_issue_iid_key UNIQUE (project, issue_iid)`); err != nil {
		t.Fatalf("seeding legacy constraint: %v", err)
	}

	for run := 1; run <= 2; run++ {
		if err := V2_10_0_RC7(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}

	var legacy int
	if err := db.Get(&legacy, `SELECT count(*) FROM pg_constraint
		WHERE conrelid = 'integration_gitlab_issues'::regclass AND conname = 'legacy_project_issue_iid_key'`); err != nil {
		t.Fatalf("counting legacy constraint: %v", err)
	}
	if legacy != 0 {
		t.Fatal("the legacy unique constraint survived the migration")
	}

	var conversationUnique int
	if err := db.Get(&conversationUnique, `SELECT count(*) FROM pg_constraint
		WHERE conrelid = 'integration_gitlab_issues'::regclass
		  AND conname = 'integration_gitlab_issues_conversation_uuid_key'
		  AND contype = 'u'`); err != nil {
		t.Fatalf("counting conversation uniqueness: %v", err)
	}
	if conversationUnique != 1 {
		t.Fatal("the migration dropped the one-issue-per-conversation constraint")
	}

	var partial int
	if err := db.Get(&partial, `SELECT count(*) FROM pg_index i
		JOIN pg_class c ON c.oid = i.indexrelid
		WHERE i.indrelid = 'integration_gitlab_issues'::regclass
		  AND c.relname = 'index_integration_gitlab_issues_on_project_iid'
		  AND i.indisunique AND i.indpred IS NOT NULL`); err != nil {
		t.Fatalf("counting partial index: %v", err)
	}
	if partial != 1 {
		t.Fatal("the partial uniqueness index is missing")
	}

	// Two pending imports for the same project must be allowed.
	uuid1, uuid2 := seedConversations(t, db)
	if _, err := db.Exec(`INSERT INTO integration_gitlab_issues
		(conversation_uuid, project, issue_iid, claim_token, claimed_at)
		VALUES ($1, 'team/project', 0, 'a', NOW()), ($2, 'team/project', 0, 'b', NOW())`, uuid1, uuid2); err != nil {
		t.Fatalf("two pending imports for one project were rejected: %v", err)
	}
}

func seedConversations(t *testing.T, db *sqlx.DB) (string, string) {
	t.Helper()

	var userID int
	if err := db.Get(&userID, `INSERT INTO users (type, email, first_name, last_name)
		VALUES ('contact', 'contact@example.com', 'Contact', '') RETURNING id`); err != nil {
		t.Fatalf("creating contact: %v", err)
	}
	var inboxID int
	if err := db.Get(&inboxID, `INSERT INTO inboxes (name, channel) VALUES ('Test', 'email') RETURNING id`); err != nil {
		t.Fatalf("creating inbox: %v", err)
	}

	uuids := []string{}
	for i := 0; i < 2; i++ {
		var uuid string
		if err := db.Get(&uuid, `INSERT INTO conversations (contact_id, inbox_id, status_id)
			VALUES ($1, $2, (SELECT id FROM conversation_statuses LIMIT 1)) RETURNING uuid`, userID, inboxID); err != nil {
			t.Fatalf("creating conversation: %v", err)
		}
		uuids = append(uuids, uuid)
	}
	return uuids[0], uuids[1]
}
