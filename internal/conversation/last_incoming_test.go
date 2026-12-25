package conversation

import (
	"testing"
	"time"

	"github.com/abhinavxd/libredesk/internal/dbutil"
	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/zerodha/logf"
)

func TestLastIncomingMessageAt(t *testing.T) {
	db := testutil.NewDB(t, "last_incoming")
	lo := logf.New(logf.Opts{})
	m := &Manager{lo: &lo, i18n: testutil.NewI18n(t)}
	if err := dbutil.ScanSQLFile("queries.sql", &m.q, db, efs); err != nil {
		t.Fatal(err)
	}

	var contactID, agentID, inboxID int
	if err := db.Get(&contactID, `INSERT INTO users (type, first_name, last_name) VALUES ('contact', 'Customer', '') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&agentID, `INSERT INTO users (type, first_name, last_name) VALUES ('agent', 'Agent', '') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&inboxID, `INSERT INTO inboxes (name, channel) VALUES ('Inbox', 'email') RETURNING id`); err != nil {
		t.Fatal(err)
	}

	insertConversation := func(t *testing.T) int {
		t.Helper()
		var id int
		if err := db.Get(&id, `INSERT INTO conversations (contact_id, inbox_id, status_id)
			VALUES ($1, $2, (SELECT id FROM conversation_statuses LIMIT 1)) RETURNING id`, contactID, inboxID); err != nil {
			t.Fatal(err)
		}
		return id
	}
	insertMessage := func(t *testing.T, conversationID, senderID int, messageType, senderType string, private bool, meta string, createdAt time.Time) {
		t.Helper()
		if _, err := db.Exec(`INSERT INTO conversation_messages (conversation_id, sender_id, type, status, sender_type, private, meta, created_at)
			VALUES ($1, $2, $3, 'sent', $4, $5, $6::jsonb, $7)`,
			conversationID, senderID, messageType, senderType, private, meta, createdAt); err != nil {
			t.Fatal(err)
		}
	}

	now := time.Now().UTC().Truncate(time.Second)
	t.Run("latest customer incoming message", func(t *testing.T) {
		convID := insertConversation(t)
		insertMessage(t, convID, contactID, "incoming", "contact", false, `{}`, now.Add(-10*time.Hour))
		insertMessage(t, convID, contactID, "incoming", "contact", false, `{}`, now.Add(-2*time.Hour))
		insertMessage(t, convID, contactID, "incoming", "contact", true, `{}`, now.Add(-30*time.Minute))
		insertMessage(t, convID, agentID, "incoming", "agent", false, `{}`, now.Add(-5*time.Minute))
		insertMessage(t, convID, agentID, "outgoing", "agent", false, `{}`, now.Add(-time.Minute))
		insertMessage(t, convID, contactID, "incoming", "contact", false, `{"continuity_email": true}`, now.Add(-10*time.Second))

		got, err := m.GetConversation(convID, "", "")
		if err != nil {
			t.Fatal(err)
		}
		if !got.LastIncomingMessageAt.Valid || !got.LastIncomingMessageAt.Time.Equal(now.Add(-2*time.Hour)) {
			t.Fatalf("got %v, want %v", got.LastIncomingMessageAt, now.Add(-2*time.Hour))
		}
	})

	t.Run("no customer incoming message", func(t *testing.T) {
		convID := insertConversation(t)
		insertMessage(t, convID, contactID, "incoming", "contact", true, `{}`, now.Add(-30*time.Minute))
		insertMessage(t, convID, agentID, "incoming", "agent", false, `{}`, now.Add(-5*time.Minute))
		insertMessage(t, convID, agentID, "outgoing", "agent", false, `{}`, now.Add(-time.Minute))
		insertMessage(t, convID, contactID, "incoming", "contact", false, `{"continuity_email": true}`, now.Add(-10*time.Second))

		got, err := m.GetConversation(convID, "", "")
		if err != nil {
			t.Fatal(err)
		}
		if !got.LastIncomingMessageAt.IsZero() {
			t.Fatalf("got %v, want null", got.LastIncomingMessageAt)
		}
	})
}
