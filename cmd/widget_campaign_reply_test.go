package main

import (
	"encoding/json"
	"testing"

	"github.com/abhinavxd/libredesk/internal/inbox/channel/livechat"
	"github.com/abhinavxd/libredesk/internal/inbox/channel/livechat/proactive"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
)

func TestWidgetCampaignReplyRejectsUnauthenticatedVisitorDelivery(t *testing.T) {
	f := newPortalAPIFixture(t, "widget_campaign_reply_visitor")
	manager, err := proactive.New(proactive.Opts{DB: f.db, I18n: f.app.i18n, Lo: f.app.lo})
	if err != nil {
		t.Fatal(err)
	}
	f.app.proactive = manager
	var inboxID int
	if err := f.db.Get(&inboxID, `INSERT INTO inboxes (name, channel, "from") VALUES ('Chat', 'livechat', '') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	inbox, err := f.app.inbox.GetDBRecord(inboxID)
	if err != nil {
		t.Fatal(err)
	}
	const (
		browserKey = "00000000-0000-4000-8000-000000000001"
		sessionKey = "00000000-0000-4000-8000-000000000002"
	)

	for _, tc := range []struct {
		name  string
		bound bool
	}{
		{name: "delivery bound to an existing visitor", bound: true},
		{name: "delivery conversation owned by a disabled visitor", bound: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var visitorID int
			enabled := tc.bound
			if err := f.db.Get(&visitorID, `INSERT INTO users (type, first_name, last_name, enabled) VALUES ('visitor', 'Existing', '', $1) RETURNING id`, enabled); err != nil {
				t.Fatal(err)
			}
			var deliveryID string
			if tc.bound {
				if err := f.db.Get(&deliveryID, `
					INSERT INTO widget_campaign_deliveries (campaign_id, inbox_id, browser_key, session_key, contact_id, snapshot, displayed)
					VALUES ('00000000-0000-4000-8000-000000000003', $1, $2, $3, $4, '{"message":"Hi","sender":"Support"}', TRUE)
					RETURNING id`, inboxID, browserKey, sessionKey, visitorID); err != nil {
					t.Fatal(err)
				}
			} else {
				var conversationUUID string
				if err := f.db.Get(&conversationUUID, `
					INSERT INTO conversations (contact_id, inbox_id, status_id)
					VALUES ($1, $2, (SELECT id FROM conversation_statuses WHERE name = 'Open'))
					RETURNING uuid`, visitorID, inboxID); err != nil {
					t.Fatal(err)
				}
				if err := f.db.Get(&deliveryID, `
					INSERT INTO widget_campaign_deliveries (campaign_id, inbox_id, browser_key, session_key, snapshot, displayed, conversation_uuid)
					VALUES ('00000000-0000-4000-8000-000000000003', $1, $2, $3, '{"message":"Hi","sender":"Support"}', TRUE, $4)
					RETURNING id`, inboxID, browserKey, sessionKey, conversationUUID); err != nil {
					t.Fatal(err)
				}
			}

			ctx := &fasthttp.RequestCtx{}
			ctx.Init(&fasthttp.Request{}, nil, nil)
			ctx.Request.Header.SetMethod("POST")
			ctx.Request.SetRequestURI(testAppBaseURL + "/api/v1/widget/chat/conversations/init")
			r := &fastglue.Request{RequestCtx: ctx, Context: f.app}

			var originalConversationUUID string
			var originalReplied bool
			if err := f.db.QueryRow(`SELECT COALESCE(conversation_uuid::text, ''), replied FROM widget_campaign_deliveries WHERE id = $1`, deliveryID).Scan(&originalConversationUUID, &originalReplied); err != nil {
				t.Fatal(err)
			}

			if err := handleWidgetCampaignReply(r, chatInitReq{
				DeliveryID: deliveryID,
				BrowserKey: browserKey,
				Message:    "Hello",
			}, inbox, livechat.Config{}); err != nil {
				t.Fatal(err)
			}

			requireStatus(t, r, fasthttp.StatusForbidden)
			var response struct {
				ErrorType string `json:"error_type"`
			}
			if err := json.Unmarshal(ctx.Response.Body(), &response); err != nil {
				t.Fatal(err)
			}
			if response.ErrorType != "PermissionException" {
				t.Fatalf("error type = %q, want PermissionException", response.ErrorType)
			}
			var conversationUUID string
			var replied bool
			if err := f.db.QueryRow(`SELECT COALESCE(conversation_uuid::text, ''), replied FROM widget_campaign_deliveries WHERE id = $1`, deliveryID).Scan(&conversationUUID, &replied); err != nil {
				t.Fatal(err)
			}
			if conversationUUID != originalConversationUUID || replied != originalReplied {
				t.Fatalf("rejected reply changed delivery: conversation=%q replied=%v, want conversation=%q replied=%v", conversationUUID, replied, originalConversationUUID, originalReplied)
			}
		})
	}
}
