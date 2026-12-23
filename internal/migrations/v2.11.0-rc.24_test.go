package migrations

import (
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestV2_11_0_RC24BackfillsScionCustomerMessageCursor(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_11_0_rc24")
	db.MustExec(`ALTER TABLE integration_scion_issues DROP COLUMN IF EXISTS last_incoming_message_id`)

	var userID int
	if err := db.Get(&userID, `INSERT INTO users (type, email, first_name, last_name)
		VALUES ('contact', 'contact@example.com', 'Contact', '') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	var inboxID int
	if err := db.Get(&inboxID, `INSERT INTO inboxes (name, channel) VALUES ('Test', 'email') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	var conversation struct {
		ID   int    `db:"id"`
		UUID string `db:"uuid"`
	}
	if err := db.Get(&conversation, `INSERT INTO conversations (contact_id, inbox_id, status_id)
		VALUES ($1, $2, (SELECT id FROM conversation_statuses LIMIT 1))
		RETURNING id, uuid`, userID, inboxID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO integration_scion_issues
		(integration_id, rule_id, conversation_uuid, repo, issue_number)
		VALUES (1, '', $1, 'team/project', 7)`, conversation.UUID); err != nil {
		t.Fatal(err)
	}

	insertMessage := func(messageType, status, senderType, text string, private bool) int64 {
		t.Helper()
		var id int64
		if err := db.Get(&id, `INSERT INTO conversation_messages
			(type, status, private, conversation_id, content_type, content, text_content, sender_id, sender_type)
			VALUES ($1, $2, $3, $4, 'text', $5, $5, $6, $7)
			RETURNING id`,
			messageType, status, private, conversation.ID, text, userID, senderType,
		); err != nil {
			t.Fatal(err)
		}
		return id
	}

	insertMessage("incoming", "received", "contact", "first customer reply", false)
	want := insertMessage("incoming", "received", "contact", "latest customer reply", false)
	insertMessage("incoming", "received", "contact", "private customer message", true)
	insertMessage("outgoing", "sent", "agent", "agent reply", false)

	for run := 1; run <= 2; run++ {
		if err := V2_11_0_RC24(db, nil, nil); err != nil {
			t.Fatalf("run %d: %v", run, err)
		}
		var got int64
		if err := db.Get(&got, `SELECT last_incoming_message_id
			FROM integration_scion_issues
			WHERE conversation_uuid = $1`, conversation.UUID); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("run %d cursor = %d, want %d", run, got, want)
		}
	}

	const stored = 999999
	if _, err := db.Exec(`UPDATE integration_scion_issues
		SET last_incoming_message_id = $2
		WHERE conversation_uuid = $1`, conversation.UUID, stored); err != nil {
		t.Fatal(err)
	}
	if err := V2_11_0_RC24(db, nil, nil); err != nil {
		t.Fatal(err)
	}
	var got int64
	if err := db.Get(&got, `SELECT last_incoming_message_id
		FROM integration_scion_issues
		WHERE conversation_uuid = $1`, conversation.UUID); err != nil {
		t.Fatal(err)
	}
	if got != stored {
		t.Fatalf("cursor moved backwards to %d, want %d", got, stored)
	}
}
