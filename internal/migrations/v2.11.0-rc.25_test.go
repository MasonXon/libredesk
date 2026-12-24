package migrations

import (
	"database/sql"
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestV2_11_0_RC25CreatesIgnoredIncomingMessages(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_11_0_rc25")
	if _, err := db.Exec(`DROP TABLE IF EXISTS ignored_incoming_messages`); err != nil {
		t.Fatal(err)
	}

	for run := 1; run <= 2; run++ {
		if err := V2_11_0_RC25(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}

	var inboxID int
	if err := db.Get(&inboxID, `INSERT INTO inboxes (name, channel) VALUES ('Support', 'email') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO ignored_incoming_messages (source_id, inbox_id, channel, sender_email, reason)
		VALUES ('msg-1@example.com', $1, 'email', 'agent@example.com', 'agent_email')`, inboxID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO ignored_incoming_messages (source_id, inbox_id, channel, sender_email, reason)
		VALUES ('msg-1@example.com', $1, 'email', 'agent@example.com', 'agent_email')`, inboxID); err == nil {
		t.Fatal("duplicate source_id was accepted")
	}

	if _, err := db.Exec(`DELETE FROM inboxes WHERE id = $1`, inboxID); err != nil {
		t.Fatal(err)
	}
	var gotInboxID sql.NullInt64
	if err := db.Get(&gotInboxID, `SELECT inbox_id FROM ignored_incoming_messages WHERE source_id = 'msg-1@example.com'`); err != nil {
		t.Fatal(err)
	}
	if gotInboxID.Valid {
		t.Fatalf("inbox_id = %d after inbox deletion, want NULL", gotInboxID.Int64)
	}
}
