package conversation

import (
	"testing"

	"github.com/abhinavxd/libredesk/internal/automation"
	"github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/dbutil"
	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/abhinavxd/libredesk/internal/user"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/abhinavxd/libredesk/internal/ws"
	"github.com/jmoiron/sqlx"
	"github.com/volatiletech/null/v9"
	"github.com/zerodha/logf"
)

func newInboundAgentManager(t *testing.T, dbName string) (*Manager, *sqlx.DB) {
	t.Helper()
	db := testutil.NewDB(t, dbName)
	lo := logf.New(logf.Opts{Level: logf.FatalLevel})
	lang := testutil.NewI18n(t)
	users, err := user.New(lang, user.Opts{DB: db, Lo: &lo})
	if err != nil {
		t.Fatal(err)
	}
	engine, err := automation.New(automation.Opts{DB: db, Lo: &lo, I18n: lang})
	if err != nil {
		t.Fatal(err)
	}
	m := &Manager{
		db:           db,
		lo:           &lo,
		i18n:         lang,
		userStore:    users,
		mediaStore:   nilMetaMediaStore{},
		webhookStore: nilMetaWebhookStore{},
		inboxStore:   assigneeInboxStore{},
		wsHub:        ws.NewHub(&lo, nil /** userStore **/),
		automation:   engine,
	}
	if err := dbutil.ScanSQLFile("queries.sql", &m.q, db, efs); err != nil {
		t.Fatal(err)
	}
	return m, db
}

func insertInboundAgentInbox(t *testing.T, db *sqlx.DB) int {
	t.Helper()
	var inboxID int
	if err := db.Get(&inboxID, `INSERT INTO inboxes (name, channel, "from") VALUES ('Support', 'email', 'support@example.com') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	return inboxID
}

func TestProcessIncomingMessageSkipsAgentEmailAndRecordsDedup(t *testing.T) {
	m, db := newInboundAgentManager(t, "inbound_agent_skip")
	inboxID := insertInboundAgentInbox(t, db)

	const (
		email    = "agent-requester@example.com"
		sourceID = "agent-msg-1@example.com"
	)
	var agentID int
	if err := db.Get(&agentID, `INSERT INTO users (type, email, first_name, last_name) VALUES ('agent', $1, 'Agent', 'Requester') RETURNING id`, email); err != nil {
		t.Fatal(err)
	}

	in := models.IncomingMessage{
		Channel: "email",
		InboxID: inboxID,
		Contact: models.IncomingContact{
			Email:     null.StringFrom("  Agent-Requester@Example.COM  "),
			FirstName: "Agent",
			LastName:  "Requester",
		},
		Subject:  "Help",
		SourceID: null.StringFrom(sourceID),
	}
	for run := 1; run <= 2; run++ {
		if _, err := m.ProcessIncomingMessage(in); err != nil {
			t.Fatalf("ProcessIncomingMessage run %d: %v", run, err)
		}
	}

	exists, err := m.MessageExists(sourceID)
	if err != nil {
		t.Fatalf("MessageExists: %v", err)
	}
	if !exists {
		t.Fatal("MessageExists = false, want true for ignored source ID")
	}

	var ignoredCount int
	if err := db.Get(&ignoredCount, `SELECT COUNT(*) FROM ignored_incoming_messages`); err != nil {
		t.Fatal(err)
	}
	if ignoredCount != 1 {
		t.Fatalf("ignored rows = %d, want 1", ignoredCount)
	}
	var ignored struct {
		InboxID     int    `db:"inbox_id"`
		Channel     string `db:"channel"`
		SenderEmail string `db:"sender_email"`
		Reason      string `db:"reason"`
	}
	if err := db.Get(&ignored, `SELECT COALESCE(inbox_id, 0) AS inbox_id, channel, sender_email, reason
		FROM ignored_incoming_messages WHERE source_id = $1`, sourceID); err != nil {
		t.Fatal(err)
	}
	if ignored.InboxID != inboxID || ignored.Channel != "email" || ignored.SenderEmail != email || ignored.Reason != ignoredReasonAgentEmail {
		t.Fatalf("ignored row = %+v, want inbox %d, email %s, channel email, reason %s", ignored, inboxID, email, ignoredReasonAgentEmail)
	}

	var contacts, conversations, messages int
	if err := db.Get(&contacts, `SELECT COUNT(*) FROM users WHERE type = 'contact' AND email = $1`, email); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&conversations, `SELECT COUNT(*) FROM conversations`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&messages, `SELECT COUNT(*) FROM conversation_messages`); err != nil {
		t.Fatal(err)
	}
	if contacts != 0 || conversations != 0 || messages != 0 {
		t.Fatalf("created contacts=%d conversations=%d messages=%d, want 0", contacts, conversations, messages)
	}

	var agentType string
	if err := db.Get(&agentType, `SELECT type FROM users WHERE id = $1 AND email = $2`, agentID, email); err != nil {
		t.Fatal(err)
	}
	if agentType != umodels.UserTypeAgent {
		t.Fatalf("agent type changed to %q", agentType)
	}
}

func TestProcessIncomingMessageProcessesLegacyContactWithAgentEmail(t *testing.T) {
	m, db := newInboundAgentManager(t, "inbound_agent_legacy_contact")
	inboxID := insertInboundAgentInbox(t, db)

	const (
		email    = "legacy-agent-contact@example.com"
		sourceID = "legacy-msg-1@example.com"
	)
	if _, err := db.Exec(`INSERT INTO users (type, email, first_name, last_name) VALUES ('agent', $1, 'Agent', '')`, email); err != nil {
		t.Fatal(err)
	}
	var contactID int
	if err := db.Get(&contactID, `INSERT INTO users (type, email, first_name, last_name) VALUES ('contact', $1, 'Legacy', 'Contact') RETURNING id`, email); err != nil {
		t.Fatal(err)
	}

	in := models.IncomingMessage{
		Channel: "email",
		InboxID: inboxID,
		Contact: models.IncomingContact{
			Email:     null.StringFrom("LEGACY-AGENT-CONTACT@Example.COM"),
			FirstName: "Updated",
			LastName:  "Name",
		},
		Subject:  "Help",
		Content:  "hello",
		SourceID: null.StringFrom(sourceID),
	}
	msg, err := m.ProcessIncomingMessage(in)
	if err != nil {
		t.Fatalf("ProcessIncomingMessage: %v", err)
	}
	if msg.ConversationID == 0 || msg.SenderID != contactID {
		t.Fatalf("message = conversation %d sender %d, want conversation and legacy contact %d", msg.ConversationID, msg.SenderID, contactID)
	}

	var conversationContactID int
	if err := db.Get(&conversationContactID, `SELECT contact_id FROM conversations WHERE id = $1`, msg.ConversationID); err != nil {
		t.Fatal(err)
	}
	if conversationContactID != contactID {
		t.Fatalf("conversation contact = %d, want %d", conversationContactID, contactID)
	}

	var sender struct {
		ID   int    `db:"sender_id"`
		Type string `db:"sender_type"`
	}
	if err := db.Get(&sender, `SELECT sender_id, sender_type FROM conversation_messages WHERE conversation_id = $1`, msg.ConversationID); err != nil {
		t.Fatal(err)
	}
	if sender.ID != contactID || sender.Type != "contact" {
		t.Fatalf("stored sender = %+v, want contact %d", sender, contactID)
	}

	var ignored int
	if err := db.Get(&ignored, `SELECT COUNT(*) FROM ignored_incoming_messages`); err != nil {
		t.Fatal(err)
	}
	if ignored != 0 {
		t.Fatalf("ignored rows = %d, want 0", ignored)
	}

	if _, err := m.ProcessIncomingMessage(in); err != nil {
		t.Fatalf("second ProcessIncomingMessage: %v", err)
	}
	var conversations, messages int
	if err := db.Get(&conversations, `SELECT COUNT(*) FROM conversations`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&messages, `SELECT COUNT(*) FROM conversation_messages`); err != nil {
		t.Fatal(err)
	}
	if conversations != 1 || messages != 1 {
		t.Fatalf("after duplicate: conversations=%d messages=%d, want 1 and 1", conversations, messages)
	}
}

func TestProcessIncomingMessageSkipsAgentEmailReplyOnPlusAddress(t *testing.T) {
	m, db := newInboundAgentManager(t, "inbound_agent_plus_address")
	inboxID := insertInboundAgentInbox(t, db)

	const agentEmail = "agent-replier@example.com"
	var contactID int
	if err := db.Get(&contactID, `INSERT INTO users (type, email, first_name, last_name) VALUES ('contact', 'customer@example.com', 'Customer', '') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users (type, email, first_name, last_name) VALUES ('agent', $1, 'Agent', 'Replier')`, agentEmail); err != nil {
		t.Fatal(err)
	}
	var conversationID int
	var conversationUUID string
	if err := db.QueryRow(`INSERT INTO conversations (contact_id, inbox_id, status_id, subject)
		VALUES ($1, $2, (SELECT id FROM conversation_statuses WHERE category = 'open' LIMIT 1), 'Help')
		RETURNING id, uuid`, contactID, inboxID).Scan(&conversationID, &conversationUUID); err != nil {
		t.Fatal(err)
	}

	in := models.IncomingMessage{
		Channel:                     "email",
		InboxID:                     inboxID,
		Contact:                     models.IncomingContact{Email: null.StringFrom(agentEmail)},
		Subject:                     "Re: Help",
		Content:                     "agent reply",
		SourceID:                    null.StringFrom("agent-reply-1@example.com"),
		ConversationUUIDFromReplyTo: conversationUUID,
	}
	if _, err := m.ProcessIncomingMessage(in); err != nil {
		t.Fatalf("ProcessIncomingMessage: %v", err)
	}

	var ignored, messages int
	if err := db.Get(&ignored, `SELECT COUNT(*) FROM ignored_incoming_messages`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&messages, `SELECT COUNT(*) FROM conversation_messages WHERE conversation_id = $1`, conversationID); err != nil {
		t.Fatal(err)
	}
	if ignored != 1 || messages != 0 {
		t.Fatalf("ignored=%d messages=%d, want 1 and 0", ignored, messages)
	}
	var gotContactID int
	if err := db.Get(&gotContactID, `SELECT contact_id FROM conversations WHERE id = $1`, conversationID); err != nil {
		t.Fatal(err)
	}
	if gotContactID != contactID {
		t.Fatalf("conversation contact = %d, want %d", gotContactID, contactID)
	}
}

func TestProcessIncomingMessageDoesNotUpgradeVisitorToAgentEmail(t *testing.T) {
	m, db := newInboundAgentManager(t, "inbound_agent_visitor")
	inboxID := insertInboundAgentInbox(t, db)

	const email = "shared-visitor-agent@example.com"
	if _, err := db.Exec(`INSERT INTO users (type, email, first_name, last_name) VALUES ('agent', $1, 'Agent', '')`, email); err != nil {
		t.Fatal(err)
	}
	var visitorID int
	if err := db.Get(&visitorID, `INSERT INTO users (type, email, first_name, last_name) VALUES ('visitor', $1, 'Visitor', '') RETURNING id`, email); err != nil {
		t.Fatal(err)
	}
	var conversationID int
	var conversationUUID string
	if err := db.QueryRow(`INSERT INTO conversations (contact_id, inbox_id, status_id, subject)
		VALUES ($1, $2, (SELECT id FROM conversation_statuses WHERE category = 'open' LIMIT 1), 'Chat')
		RETURNING id, uuid`, visitorID, inboxID).Scan(&conversationID, &conversationUUID); err != nil {
		t.Fatal(err)
	}

	in := models.IncomingMessage{
		Channel:                     "email",
		InboxID:                     inboxID,
		Contact:                     models.IncomingContact{Email: null.StringFrom(email)},
		Subject:                     "Re: Chat",
		Content:                     "visitor reply",
		SourceID:                    null.StringFrom("visitor-agent-1@example.com"),
		ConversationUUIDFromReplyTo: conversationUUID,
	}
	if _, err := m.ProcessIncomingMessage(in); err != nil {
		t.Fatalf("ProcessIncomingMessage: %v", err)
	}

	var visitorType string
	if err := db.Get(&visitorType, `SELECT type FROM users WHERE id = $1`, visitorID); err != nil {
		t.Fatal(err)
	}
	if visitorType != umodels.UserTypeVisitor {
		t.Fatalf("visitor type changed to %q", visitorType)
	}
	var contacts, ignored, messages int
	if err := db.Get(&contacts, `SELECT COUNT(*) FROM users WHERE type = 'contact' AND email = $1`, email); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&ignored, `SELECT COUNT(*) FROM ignored_incoming_messages`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&messages, `SELECT COUNT(*) FROM conversation_messages WHERE conversation_id = $1`, conversationID); err != nil {
		t.Fatal(err)
	}
	if contacts != 0 || ignored != 1 || messages != 0 {
		t.Fatalf("contacts=%d ignored=%d messages=%d, want 0, 1 and 0", contacts, ignored, messages)
	}
}
