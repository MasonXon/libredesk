package conversation

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/abhinavxd/libredesk/internal/automation"
	"github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/csat"
	"github.com/abhinavxd/libredesk/internal/envelope"
	tmodels "github.com/abhinavxd/libredesk/internal/team/models"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/abhinavxd/libredesk/internal/ws"
	wsmodels "github.com/abhinavxd/libredesk/internal/ws/models"
)

type portalHookFixture struct {
	m                  *Manager
	hub                *ws.PortalHub
	contactA, contactB int
	inboxID            int
	conversationID     int
	conversationUUID   string
	referenceNumber    string
	clientA, clientB   *ws.PortalClient
}

type portalHookEvent struct {
	Type string         `json:"type"`
	Data map[string]any `json:"data"`
}

func newPortalHookFixture(t *testing.T) portalHookFixture {
	t.Helper()
	m := newPortalTestManager(t)
	m.wsHub = ws.NewHub(m.lo, nil)
	f := portalHookFixture{m: m, hub: ws.NewPortalHub(m.lo)}
	f.hub.SetTicketResolver(m)
	m.SetPortalHub(f.hub)

	if err := m.db.Get(&f.contactA, `INSERT INTO users (type, first_name, last_name, email) VALUES ('contact', 'A', '', 'a@example.test') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if err := m.db.Get(&f.contactB, `INSERT INTO users (type, first_name, last_name, email) VALUES ('contact', 'B', '', 'b@example.test') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if err := m.db.Get(&f.inboxID, `INSERT INTO inboxes (name, channel) VALUES ('Support', 'email') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if err := m.db.QueryRow(`INSERT INTO conversations (contact_id, inbox_id, status_id, subject)
		VALUES ($1, $2, (SELECT id FROM conversation_statuses WHERE name = 'Open'), 'Ticket')
		RETURNING id, uuid, reference_number`, f.contactA, f.inboxID).Scan(&f.conversationID, &f.conversationUUID, &f.referenceNumber); err != nil {
		t.Fatal(err)
	}

	f.clientA = &ws.PortalClient{ID: f.contactA, Hub: f.hub, Send: make(chan wsmodels.WSMessage, 64)}
	f.clientB = &ws.PortalClient{ID: f.contactB, Hub: f.hub, Send: make(chan wsmodels.WSMessage, 64)}
	f.hub.AddClient(f.clientA)
	f.hub.AddClient(f.clientB)
	f.hub.SubscribeOpenTicket(f.clientA, f.conversationUUID, f.referenceNumber)
	return f
}

func drainPortalHookEvents(t *testing.T, client *ws.PortalClient) []portalHookEvent {
	t.Helper()
	var events []portalHookEvent
	for {
		select {
		case msg := <-client.Send:
			var event portalHookEvent
			if err := json.Unmarshal(msg.Data, &event); err != nil {
				t.Fatalf("decoding portal event: %v", err)
			}
			events = append(events, event)
		default:
			return events
		}
	}
}

func assertPortalHookEvent(t *testing.T, event portalHookEvent, messageType, reference, kind string) {
	t.Helper()
	if event.Type != messageType || event.Data["reference_number"] != reference || event.Data["kind"] != kind {
		t.Fatalf("portal event = %+v, want type=%s ref=%s kind=%s", event, messageType, reference, kind)
	}
	if len(event.Data) != 2 {
		t.Fatalf("portal event leaked extra fields: %#v", event.Data)
	}
}

func expectPortalTicketAndList(t *testing.T, client *ws.PortalClient, reference, kind string) {
	t.Helper()
	events := drainPortalHookEvents(t, client)
	if len(events) != 2 {
		t.Fatalf("got %d portal events, want 2: %+v", len(events), events)
	}
	assertPortalHookEvent(t, events[0], wsmodels.MessageTypePortalTicketEvent, reference, kind)
	assertPortalHookEvent(t, events[1], wsmodels.MessageTypePortalListEvent, reference, kind)
}

func expectNoPortalHookEvents(t *testing.T, client *ws.PortalClient) {
	t.Helper()
	if events := drainPortalHookEvents(t, client); len(events) != 0 {
		t.Fatalf("unexpected portal events: %+v", events)
	}
}

func TestPortalMessageBroadcastVisibility(t *testing.T) {
	f := newPortalHookFixture(t)
	conv := &models.ConversationListItem{UUID: f.conversationUUID, ReferenceNumber: f.referenceNumber}
	for _, tc := range []struct {
		name  string
		msg   models.Message
		event bool
	}{
		{
			name:  "contact message is visible",
			msg:   models.Message{ConversationUUID: f.conversationUUID, Type: models.MessageIncoming, SenderType: models.SenderTypeContact, Meta: json.RawMessage(`{}`)},
			event: true,
		},
		{
			name:  "agent reply is visible",
			msg:   models.Message{ConversationUUID: f.conversationUUID, Type: models.MessageOutgoing, SenderType: models.SenderTypeAgent, Meta: json.RawMessage(`{}`)},
			event: true,
		},
		{
			name: "private note is hidden",
			msg:  models.Message{ConversationUUID: f.conversationUUID, Type: models.MessageOutgoing, SenderType: models.SenderTypeAgent, Private: true, Meta: json.RawMessage(`{}`)},
		},
		{
			name: "continuity email is hidden",
			msg:  models.Message{ConversationUUID: f.conversationUUID, Type: models.MessageOutgoing, SenderType: models.SenderTypeAgent, Meta: json.RawMessage(`{"continuity_email":true}`)},
		},
		{
			name: "redaction audit is hidden",
			msg:  models.Message{ConversationUUID: f.conversationUUID, Type: models.MessageOutgoing, SenderType: models.SenderTypeAgent, Meta: json.RawMessage(`{"redaction_audit":true}`)},
		},
		{
			name: "activity is hidden",
			msg:  models.Message{ConversationUUID: f.conversationUUID, Type: models.MessageActivity, SenderType: models.SenderTypeAgent, Meta: json.RawMessage(`{}`)},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			drainPortalHookEvents(t, f.clientA)
			drainPortalHookEvents(t, f.clientB)
			f.m.BroadcastNewMessage(&tc.msg, conv, "preview")
			if tc.event {
				expectPortalTicketAndList(t, f.clientA, f.referenceNumber, wsmodels.PortalEventMessage)
			} else {
				expectNoPortalHookEvents(t, f.clientA)
			}
			expectNoPortalHookEvents(t, f.clientB)
		})
	}
}

func TestPortalConversationAndReplyUpdates(t *testing.T) {
	f := newPortalHookFixture(t)
	f.m.BroadcastNewConversation(&models.ConversationListItem{UUID: f.conversationUUID, ReferenceNumber: f.referenceNumber})
	expectPortalTicketAndList(t, f.clientA, f.referenceNumber, wsmodels.PortalEventCreated)
	expectNoPortalHookEvents(t, f.clientB)

	f.m.BroadcastConversationUpdate(f.conversationUUID, map[string]any{"status": "Open"})
	expectPortalTicketAndList(t, f.clientA, f.referenceNumber, wsmodels.PortalEventUpdate)
	expectNoPortalHookEvents(t, f.clientB)

	f.m.BroadcastConversationUpdate(f.conversationUUID, map[string]any{"priority_id": 3})
	expectPortalTicketAndList(t, f.clientA, f.referenceNumber, wsmodels.PortalEventUpdate)

	for _, data := range []map[string]any{
		{"contact_last_seen_at": "2026-01-01T00:00:00Z"},
		{"contact_last_inbound_at": "2026-01-01T00:00:00Z"},
		{"last_message": "internal"},
		{"tags": []string{"vip"}},
		{"custom_attributes": map[string]any{"tier": "gold"}},
		{"sla_policy_id": 4},
	} {
		f.m.BroadcastConversationUpdate(f.conversationUUID, data)
		expectNoPortalHookEvents(t, f.clientA)
		expectNoPortalHookEvents(t, f.clientB)
	}

	visible := models.Message{ConversationUUID: f.conversationUUID, Type: models.MessageOutgoing, SenderType: models.SenderTypeAgent, Meta: json.RawMessage(`{}`)}
	f.m.broadcastReplyUpdate(&visible, map[string]any{"status": models.MessageStatusSent})
	expectPortalTicketAndList(t, f.clientA, f.referenceNumber, wsmodels.PortalEventUpdate)
	expectNoPortalHookEvents(t, f.clientB)

	private := visible
	private.Private = true
	f.m.broadcastReplyUpdate(&private, map[string]any{"status": models.MessageStatusSent})
	expectNoPortalHookEvents(t, f.clientA)
}

func configurePortalAssignmentDependencies(t *testing.T, f portalHookFixture) {
	t.Helper()
	engine, err := automation.New(automation.Opts{DB: f.m.db, Lo: f.m.lo, I18n: f.m.i18n})
	if err != nil {
		t.Fatal(err)
	}
	f.m.automation = engine
	f.m.mediaStore = nilMetaMediaStore{}
	f.m.webhookStore = nilMetaWebhookStore{}
	f.m.settingsStore = assigneeSettingsStore{}
	f.m.inboxStore = assigneeInboxStore{}
}

func TestPortalUserAssignmentNotifies(t *testing.T) {
	f := newPortalHookFixture(t)
	configurePortalAssignmentDependencies(t, f)
	var agentID int
	if err := f.m.db.Get(&agentID, `INSERT INTO users (type, first_name, last_name, enabled, availability_status)
		VALUES ('agent', 'Agent', '', true, 'online') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	f.m.userStore = replyUserStore{agent: umodels.User{
		ID:                 agentID,
		Type:               umodels.UserTypeAgent,
		FirstName:          "Agent",
		Enabled:            true,
		AvailabilityStatus: umodels.Online,
	}}

	if err := f.m.UpdateConversationUserAssignee(f.conversationUUID, agentID, umodels.User{ID: agentID, FirstName: "Agent"}); err != nil {
		t.Fatal(err)
	}
	expectPortalTicketAndList(t, f.clientA, f.referenceNumber, wsmodels.PortalEventUpdate)
	expectNoPortalHookEvents(t, f.clientB)
}

func TestPortalTeamAssignmentNotifies(t *testing.T) {
	f := newPortalHookFixture(t)
	configurePortalAssignmentDependencies(t, f)
	var teamID int
	if err := f.m.db.Get(&teamID, `INSERT INTO teams (name, conversation_assignment_type)
		VALUES ('Team', 'Manual') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	f.m.teamStore = assigneeTeamStore{team: tmodels.Team{ID: teamID, Name: "Team"}}
	f.m.userStore = replyUserStore{agent: umodels.User{
		ID:                 1,
		Type:               umodels.UserTypeAgent,
		Enabled:            true,
		AvailabilityStatus: umodels.Online,
	}}

	if err := f.m.UpdateConversationTeamAssignee(f.conversationUUID, teamID, umodels.User{ID: 1, FirstName: "Agent"}); err != nil {
		t.Fatal(err)
	}
	events := drainPortalHookEvents(t, f.clientA)
	// Team assignment can broadcast for the team change and again from RemoveConversationAssignee, so expect one or more pairs.
	if len(events) < 2 || len(events)%2 != 0 {
		t.Fatalf("team assignment produced %d portal events: %+v", len(events), events)
	}
	for i := 0; i < len(events); i += 2 {
		assertPortalHookEvent(t, events[i], wsmodels.MessageTypePortalTicketEvent, f.referenceNumber, wsmodels.PortalEventUpdate)
		assertPortalHookEvent(t, events[i+1], wsmodels.MessageTypePortalListEvent, f.referenceNumber, wsmodels.PortalEventUpdate)
	}
	expectNoPortalHookEvents(t, f.clientB)
}

func TestPortalCSATUpdateVisibility(t *testing.T) {
	t.Run("visible message", func(t *testing.T) {
		f := newPortalHookFixture(t)
		csats, err := csat.New(csat.Opts{DB: f.m.db, Lo: f.m.lo, I18n: f.m.i18n})
		if err != nil {
			t.Fatal(err)
		}
		f.m.csatStore = csats
		response, err := csats.Create(f.conversationID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.m.db.Exec(`INSERT INTO conversation_messages
			(conversation_id, type, status, sender_id, sender_type, private, meta)
			VALUES ($1, 'outgoing', 'sent', $2, 'agent', false, jsonb_build_object('is_csat', true, 'csat_uuid', $3::text))`,
			f.conversationID, f.contactA, response.UUID); err != nil {
			t.Fatal(err)
		}
		if err := f.m.UpdateCSATResponse(response.UUID, 5, "great", nil); err != nil {
			t.Fatal(err)
		}
		expectPortalTicketAndList(t, f.clientA, f.referenceNumber, wsmodels.PortalEventUpdate)
		expectNoPortalHookEvents(t, f.clientB)
	})

	t.Run("private message", func(t *testing.T) {
		f := newPortalHookFixture(t)
		csats, err := csat.New(csat.Opts{DB: f.m.db, Lo: f.m.lo, I18n: f.m.i18n})
		if err != nil {
			t.Fatal(err)
		}
		f.m.csatStore = csats
		response, err := csats.Create(f.conversationID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.m.db.Exec(`INSERT INTO conversation_messages
			(conversation_id, type, status, sender_id, sender_type, private, meta)
			VALUES ($1, 'outgoing', 'sent', $2, 'agent', true, jsonb_build_object('is_csat', true, 'csat_uuid', $3::text))`,
			f.conversationID, f.contactA, response.UUID); err != nil {
			t.Fatal(err)
		}
		if err := f.m.UpdateCSATResponse(response.UUID, 5, "great", nil); err != nil {
			t.Fatal(err)
		}
		expectNoPortalHookEvents(t, f.clientA)
		expectNoPortalHookEvents(t, f.clientB)
	})
}

func TestPortalDeleteConversationAndPrivateNoteDelete(t *testing.T) {
	f := newPortalHookFixture(t)

	var noteUUID string
	if err := f.m.db.Get(&noteUUID, `INSERT INTO conversation_messages
		(conversation_id, sender_id, sender_type, type, status, private, content, text_content, content_type, meta)
		VALUES ($1, $2, 'agent', 'outgoing', 'sent', true, 'note', 'note', 'text', '{}'::jsonb)
		RETURNING uuid`, f.conversationID, f.contactA); err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.DeletePrivateMessage(f.conversationUUID, noteUUID, 0); err != nil {
		t.Fatal(err)
	}
	expectNoPortalHookEvents(t, f.clientA)
	expectNoPortalHookEvents(t, f.clientB)

	if err := f.m.DeleteConversation(f.conversationUUID); err != nil {
		t.Fatal(err)
	}
	expectPortalTicketAndList(t, f.clientA, f.referenceNumber, wsmodels.PortalEventDelete)
	expectNoPortalHookEvents(t, f.clientB)

	var count int
	if err := f.m.db.Get(&count, `SELECT COUNT(*) FROM conversations WHERE uuid = $1`, f.conversationUUID); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("conversation still exists after delete: %d", count)
	}
}

func TestPortalResolveTicketOwnership(t *testing.T) {
	f := newPortalHookFixture(t)
	uuid, ok, err := f.m.ResolvePortalTicket(f.contactA, f.referenceNumber)
	if err != nil || !ok || uuid != f.conversationUUID {
		t.Fatalf("ResolvePortalTicket(owner) = %q, %v, %v", uuid, ok, err)
	}
	if uuid, ok, err := f.m.ResolvePortalTicket(f.contactB, f.referenceNumber); err != nil || ok || uuid != "" {
		t.Fatalf("ResolvePortalTicket(other contact) = %q, %v, %v", uuid, ok, err)
	}
	if uuid, ok, err := f.m.ResolvePortalTicket(f.contactA, "missing-reference"); err != nil || ok || uuid != "" {
		t.Fatalf("ResolvePortalTicket(missing) = %q, %v, %v", uuid, ok, err)
	}
}

func TestPortalResolveTicketPropagatesDatabaseErrors(t *testing.T) {
	f := newPortalHookFixture(t)
	if err := f.m.db.Close(); err != nil {
		t.Fatal(err)
	}

	uuid, ok, err := f.m.ResolvePortalTicket(f.contactA, f.referenceNumber)
	if err == nil || ok || uuid != "" {
		t.Fatalf("ResolvePortalTicket on closed database = %q, %v, %v", uuid, ok, err)
	}
	var envErr envelope.Error
	if !errors.As(err, &envErr) || envErr.ErrorType != envelope.GeneralError {
		t.Fatalf("ResolvePortalTicket error = %#v, want GeneralError", err)
	}
}

func TestPortalHubNilAndEmptySkipNotifications(t *testing.T) {
	f := newPortalHookFixture(t)
	conv := &models.ConversationListItem{UUID: f.conversationUUID, ReferenceNumber: f.referenceNumber}
	msg := &models.Message{ConversationUUID: f.conversationUUID, Type: models.MessageOutgoing, SenderType: models.SenderTypeAgent, Meta: json.RawMessage(`{}`)}

	f.hub.RemoveClient(f.clientA)
	f.hub.RemoveClient(f.clientB)
	f.m.q.GetConversationPortalTarget = nil

	f.m.BroadcastNewConversation(conv)
	f.m.BroadcastNewMessage(msg, conv, "preview")
	f.m.BroadcastConversationUpdate(f.conversationUUID, map[string]any{"status": "Open"})
	f.m.broadcastReplyUpdate(msg, map[string]any{"status": models.MessageStatusSent})

	f.m.SetPortalHub(nil)
	f.m.BroadcastNewConversation(conv)
	f.m.BroadcastNewMessage(msg, conv, "preview")
	f.m.BroadcastConversationUpdate(f.conversationUUID, map[string]any{"status": "Open"})
	f.m.broadcastReplyUpdate(msg, map[string]any{"status": models.MessageStatusSent})

	var secondUUID string
	if err := f.m.db.Get(&secondUUID, `INSERT INTO conversations (contact_id, inbox_id, status_id)
		VALUES ($1, $2, (SELECT id FROM conversation_statuses WHERE name = 'Open'))
		RETURNING uuid`, f.contactA, f.inboxID); err != nil {
		t.Fatal(err)
	}
	if err := f.m.DeleteConversation(secondUUID); err != nil {
		t.Fatal(err)
	}
}
