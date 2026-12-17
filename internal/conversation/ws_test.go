package conversation

import (
	"encoding/json"
	"strings"
	"testing"

	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/dbutil"
	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/abhinavxd/libredesk/internal/ws"
	wsmodels "github.com/abhinavxd/libredesk/internal/ws/models"
	"github.com/volatiletech/null/v9"
	"github.com/zerodha/logf"
)

func TestConvToBroadcastOmitsPerUserFields(t *testing.T) {
	c := &cmodels.ConversationListItem{
		ID:                   42,
		UnreadMessageCount:   7,
		MentionedMessageUUID: null.StringFrom("abc-123"),
		Subject:              null.StringFrom("hello"),
		AssignedUserID:       null.IntFrom(7),
		Assignee:             json.RawMessage(`{"id":7,"first_name":"Agent","last_name":"One","avatar_url":"/avatar.png","type":"agent","availability_status":"online"}`),
	}
	b, err := json.Marshal(convToBroadcast(c))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if strings.Contains(s, "unread_message_count") || strings.Contains(s, "mentioned_message_uuid") {
		t.Fatalf("per-user field leaked: %s", s)
	}
	if !strings.Contains(s, `"id":42`) || !strings.Contains(s, "hello") {
		t.Fatalf("normal fields missing: %s", s)
	}
	var payload struct {
		Assignee json.RawMessage `json:"assignee"`
	}
	if err := json.Unmarshal(b, &payload); err != nil {
		t.Fatal(err)
	}
	wantAssignee, err := json.Marshal(c.Assignee)
	if err != nil {
		t.Fatal(err)
	}
	if string(payload.Assignee) != string(wantAssignee) {
		t.Fatalf("assignee details missing: %s", payload.Assignee)
	}
	for _, assignee := range []json.RawMessage{nil, json.RawMessage(`null`)} {
		c.Assignee = assignee
		b, err := json.Marshal(convToBroadcast(c))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), `"assignee":null`) {
			t.Fatalf("unassigned conversation has a non-null assignee: %s", b)
		}
	}
	if got, _ := json.Marshal(convToBroadcast(nil)); string(got) != "null" {
		t.Fatalf("nil conv = %s", got)
	}
}

func TestDeleteConversationBroadcastsDelete(t *testing.T) {
	db := testutil.NewDB(t, "conversation_delete_broadcast")
	lo := logf.New(logf.Opts{})
	m := &Manager{lo: &lo, i18n: testutil.NewI18n(t), wsHub: ws.NewHub(&lo, nil /** userStore **/)}
	if err := dbutil.ScanSQLFile("queries.sql", &m.q, db, efs); err != nil {
		t.Fatal(err)
	}

	var contactID, inboxID int
	if err := db.Get(&contactID, `INSERT INTO users (type, first_name, last_name) VALUES ('contact', 'Customer', '') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&inboxID, `INSERT INTO inboxes (name, channel) VALUES ('Email', 'email') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	var conversationUUID string
	if err := db.Get(&conversationUUID, `INSERT INTO conversations (contact_id, inbox_id, status_id)
		VALUES ($1, $2, (SELECT id FROM conversation_statuses LIMIT 1)) RETURNING uuid`, contactID, inboxID); err != nil {
		t.Fatal(err)
	}

	client := &ws.Client{Send: make(chan wsmodels.WSMessage, 2)}
	m.wsHub.SubscribeOpenConv(client, conversationUUID)
	if err := m.DeleteConversation(conversationUUID); err != nil {
		t.Fatal(err)
	}

	select {
	case update := <-client.Send:
		var payload struct {
			Type string `json:"type"`
			Data struct {
				UUID string `json:"uuid"`
			} `json:"data"`
		}
		if err := json.Unmarshal(update.Data, &payload); err != nil {
			t.Fatal(err)
		}
		if payload.Type != wsmodels.MessageTypeConversationDelete || payload.Data.UUID != conversationUUID {
			t.Fatalf("wrong conversation delete broadcast: %+v", payload)
		}
	default:
		t.Fatal("no conversation delete broadcast")
	}
}
