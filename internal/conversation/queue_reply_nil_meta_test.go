package conversation

import (
	"encoding/json"
	"testing"

	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/dbutil"
	"github.com/abhinavxd/libredesk/internal/inbox"
	mmodels "github.com/abhinavxd/libredesk/internal/media/models"
	"github.com/abhinavxd/libredesk/internal/template"
	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/abhinavxd/libredesk/internal/user"
	wmodels "github.com/abhinavxd/libredesk/internal/webhook/models"
	"github.com/abhinavxd/libredesk/internal/ws"
	"github.com/jmoiron/sqlx"
	"github.com/zerodha/logf"
)

type nilMetaMediaStore struct{ mediaStore }

func (nilMetaMediaStore) LinkMessageMediaTx(*sqlx.Tx, int, []mmodels.Media, []string, int) error {
	return nil
}

func (nilMetaMediaStore) InlineMediaUUID(string) string { return "" }

type nilMetaWebhookStore struct{ webhookStore }

func (nilMetaWebhookStore) TriggerEvent(wmodels.WebhookEvent, any) {}

func TestQueueReplyAcceptsNilMetaMap(t *testing.T) {
	db := testutil.NewDB(t, "queue_reply_nil_meta")
	lo := logf.New(logf.Opts{Level: logf.FatalLevel})
	lang := testutil.NewI18n(t)
	inboxes, err := inbox.New(&lo, db, lang, "secret")
	if err != nil {
		t.Fatal(err)
	}
	users, err := user.New(lang, user.Opts{DB: db, Lo: &lo})
	if err != nil {
		t.Fatal(err)
	}
	m := &Manager{
		db: db, lo: &lo, i18n: lang, inboxStore: inboxes, userStore: users,
		template: &template.Manager{}, mediaStore: nilMetaMediaStore{},
		webhookStore: nilMetaWebhookStore{}, wsHub: ws.NewHub(&lo, nil),
		settingsStore: stubSettingsStore{},
	}
	if err := dbutil.ScanSQLFile("queries.sql", &m.q, db, efs); err != nil {
		t.Fatal(err)
	}

	var contactID, senderID, inboxID int
	if err := db.Get(&contactID, `INSERT INTO users (type, first_name, last_name) VALUES ('contact', 'Customer', '') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&senderID, `INSERT INTO users (type, email, first_name, last_name) VALUES ('agent', 'agent@example.com', 'Agent', '') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&inboxID, `INSERT INTO inboxes (channel, name, "from") VALUES ('email', 'Support', 'support@example.com') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	var conv cmodels.Conversation
	if err := db.Get(&conv, `INSERT INTO conversations (contact_id, inbox_id, status_id, subject)
		VALUES ($1, $2, (SELECT id FROM conversation_statuses WHERE category = 'open' LIMIT 1), 'Support') RETURNING id, uuid`,
		contactID, inboxID); err != nil {
		t.Fatal(err)
	}

	message, err := m.QueueReply(nil,
		inboxID, senderID, contactID, conv.UUID, "hello",
		[]string{"customer@example.com"}, nil, nil, "", nil)
	if err != nil {
		t.Fatalf("QueueReply with nil meta: %v", err)
	}

	var got map[string]any
	if err := json.Unmarshal(message.Meta, &got); err != nil {
		t.Fatalf("invalid message meta: %v", err)
	}
	if _, ok := got["send_from"]; !ok {
		t.Fatalf("send_from missing: %v", got)
	}
}
