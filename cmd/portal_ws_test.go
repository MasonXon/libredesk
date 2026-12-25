package main

import (
	"encoding/json"
	"net"
	"net/http"
	"strconv"
	"testing"
	"time"

	amodels "github.com/abhinavxd/libredesk/internal/auth/models"
	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/ws"
	wsmodels "github.com/abhinavxd/libredesk/internal/ws/models"
	"github.com/fasthttp/websocket"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
)

func enablePortalWS(f portalAPIFixture) *ws.PortalHub {
	hub := ws.NewPortalHub(f.app.lo)
	hub.SetTicketResolver(f.app.conversation)
	f.app.conversation.SetPortalHub(hub)
	f.app.portalHub = hub
	return hub
}

func startPortalWSTestServer(t *testing.T, f portalAPIFixture) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	handler := portalEnabled(portalContactAuth(handlePortalWS))
	server := &fasthttp.Server{Handler: func(ctx *fasthttp.RequestCtx) {
		_ = handler(&fastglue.Request{RequestCtx: ctx, Context: f.app})
	}}
	go func() {
		_ = server.Serve(listener)
	}()
	t.Cleanup(func() {
		_ = server.Shutdown()
	})
	return listener.Addr().String()
}

func dialPortalWS(addr, cookie, origin string) (*websocket.Conn, *http.Response, error) {
	header := http.Header{}
	if cookie != "" {
		header.Set("Cookie", "libredesk_session="+cookie)
	}
	if origin != "" {
		header.Set("Origin", origin)
	}
	return websocket.DefaultDialer.Dial("ws://"+addr+"/portal/ws", header)
}

type portalTestFrame struct {
	Type string         `json:"type"`
	Data map[string]any `json:"data"`
}

func writePortalTestFrame(t *testing.T, conn *websocket.Conn, payload any) {
	t.Helper()
	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.WriteMessage(websocket.TextMessage, data); err != nil {
		t.Fatal(err)
	}
}

func subscribePortalTestConn(t *testing.T, conn *websocket.Conn, referenceNumber string) {
	t.Helper()
	writePortalTestFrame(t, conn, map[string]any{
		"type": wsmodels.MessageTypePortalTicketSubscribe,
		"data": map[string]string{"reference_number": referenceNumber},
	})
}

// portalTestBarrier sends ping and reads until the matching pong, so earlier frames are guaranteed to have been queued.
func portalTestBarrier(t *testing.T, conn *websocket.Conn) []portalTestFrame {
	t.Helper()
	if err := conn.WriteMessage(websocket.TextMessage, []byte("ping")); err != nil {
		t.Fatal(err)
	}
	if err := conn.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	var frames []portalTestFrame
	for {
		messageType, data, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("reading portal ws frame: %v", err)
		}
		if messageType == websocket.TextMessage && string(data) == "pong" {
			return frames
		}
		var frame portalTestFrame
		if err := json.Unmarshal(data, &frame); err != nil {
			t.Fatalf("decoding portal ws frame %s: %v", data, err)
		}
		frames = append(frames, frame)
	}
}

func assertPortalTestEvent(t *testing.T, frame portalTestFrame, messageType, referenceNumber, kind string) {
	t.Helper()
	if frame.Type != messageType {
		t.Fatalf("event type = %q, want %q", frame.Type, messageType)
	}
	if len(frame.Data) != 2 {
		t.Fatalf("event leaked extra fields: %#v", frame.Data)
	}
	if frame.Data["reference_number"] != referenceNumber || frame.Data["kind"] != kind {
		t.Fatalf("event data = %#v, want reference_number=%s kind=%s", frame.Data, referenceNumber, kind)
	}
}

func expectPortalTestClosed(t *testing.T, conn *websocket.Conn) {
	t.Helper()
	if err := conn.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := conn.ReadMessage(); err == nil {
		t.Fatal("portal websocket connection stayed open")
	}
}

func TestPortalWSHandshakeAuth(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_ws_handshake_auth")
	enablePortalWS(f)
	addr := startPortalWSTestServer(t, f)
	sameOrigin := "https://" + addr

	contactID := f.newUser(t, "contact", "ws-ok@example.com", true, "")
	disabledID := f.newUser(t, "contact", "ws-disabled@example.com", false, "")
	agentID := f.newUser(t, "agent", "ws-agent@example.com", true, "")
	contactCookie := f.session(t, contactID, "contact")
	disabledCookie := f.session(t, disabledID, "contact")
	agentCookie := f.session(t, agentID, "agent")

	statusForRejectedDial := func(t *testing.T, cookie, origin string) int {
		t.Helper()
		conn, resp, err := dialPortalWS(addr, cookie, origin)
		if err == nil {
			conn.Close()
			t.Fatal("dial succeeded, want rejected handshake")
		}
		if resp == nil {
			t.Fatalf("dial failed without HTTP response: %v", err)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}

	t.Run("missing session", func(t *testing.T) {
		if status := statusForRejectedDial(t, "", sameOrigin); status != fasthttp.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", status)
		}
	})

	t.Run("agent session", func(t *testing.T) {
		if status := statusForRejectedDial(t, agentCookie, sameOrigin); status != fasthttp.StatusForbidden {
			t.Fatalf("status = %d, want 403", status)
		}
	})

	t.Run("forced 2fa pending", func(t *testing.T) {
		f.app.consts.Store(&constants{
			PortalEnabled:      true,
			AppBaseURL:         testAppBaseURL,
			Force2FAAll:        true,
			Force2FAEnforcedAt: time.Now().Unix(),
		})
		t.Cleanup(func() {
			f.app.consts.Store(&constants{PortalEnabled: true, AppBaseURL: testAppBaseURL})
		})
		if status := statusForRejectedDial(t, contactCookie, sameOrigin); status != fasthttp.StatusForbidden {
			t.Fatalf("status = %d, want 403", status)
		}
	})

	t.Run("disabled contact destroys session", func(t *testing.T) {
		if status := statusForRejectedDial(t, disabledCookie, sameOrigin); status != fasthttp.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", status)
		}
		r := f.request("GET", testAppBaseURL+"/", "", map[string]string{"libredesk_session": disabledCookie}, "")
		if _, err := f.app.auth.ValidateSession(r); err == nil {
			t.Fatal("disabled contact session was not destroyed")
		}
	})

	t.Run("cross origin", func(t *testing.T) {
		if status := statusForRejectedDial(t, contactCookie, "https://evil.example"); status != fasthttp.StatusForbidden {
			t.Fatalf("status = %d, want 403", status)
		}
	})

	t.Run("missing origin", func(t *testing.T) {
		if status := statusForRejectedDial(t, contactCookie, ""); status != fasthttp.StatusForbidden {
			t.Fatalf("status = %d, want 403", status)
		}
	})

	t.Run("same origin", func(t *testing.T) {
		conn, resp, err := dialPortalWS(addr, contactCookie, sameOrigin)
		if err != nil {
			t.Fatalf("dial failed: %v (status %v)", err, resp)
		}
		defer conn.Close()
		portalTestBarrier(t, conn)
	})

	t.Run("localhost dev origin", func(t *testing.T) {
		conn, resp, err := dialPortalWS(addr, contactCookie, "http://localhost:3000")
		if err != nil {
			t.Fatalf("dial failed: %v (status %v)", err, resp)
		}
		defer conn.Close()
		portalTestBarrier(t, conn)
	})

	t.Run("portal disabled", func(t *testing.T) {
		f.app.consts.Store(&constants{PortalEnabled: false, AppBaseURL: testAppBaseURL})
		t.Cleanup(func() {
			f.app.consts.Store(&constants{PortalEnabled: true, AppBaseURL: testAppBaseURL})
		})
		if status := statusForRejectedDial(t, contactCookie, sameOrigin); status != fasthttp.StatusNotFound {
			t.Fatalf("status = %d, want 404", status)
		}
	})
}

func TestPortalWSEventsIsolation(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_ws_events_isolation")
	enablePortalWS(f)
	addr := startPortalWSTestServer(t, f)
	origin := "https://" + addr

	contactA := f.newUser(t, "contact", "ws-a@example.com", true, "")
	contactB := f.newUser(t, "contact", "ws-b@example.com", true, "")
	cookieA := f.session(t, contactA, "contact")
	cookieB := f.session(t, contactB, "contact")
	_, convAUUID, refA := f.conversation(t, contactA, "A ticket")
	_, convBUUID, refB := f.conversation(t, contactB, "B ticket")

	openConn := func(cookie string) *websocket.Conn {
		t.Helper()
		conn, resp, err := dialPortalWS(addr, cookie, origin)
		if err != nil {
			t.Fatalf("dial failed: %v (status %v)", err, resp)
		}
		t.Cleanup(func() { conn.Close() })
		return conn
	}

	aSubscribed := openConn(cookieA)
	subscribePortalTestConn(t, aSubscribed, refA)
	if frames := portalTestBarrier(t, aSubscribed); len(frames) != 0 {
		t.Fatalf("subscribed client got unexpected frames: %+v", frames)
	}

	aListOnly := openConn(cookieA)
	portalTestBarrier(t, aListOnly)

	bConn := openConn(cookieB)
	subscribePortalTestConn(t, bConn, refA)
	if frames := portalTestBarrier(t, bConn); len(frames) != 0 {
		t.Fatalf("contact B got frames after subscribing to A's ticket: %+v", frames)
	}

	convA := &cmodels.ConversationListItem{UUID: convAUUID, ReferenceNumber: refA}
	f.app.conversation.BroadcastNewMessage(&cmodels.Message{
		ConversationUUID: convAUUID,
		Type:             cmodels.MessageIncoming,
		SenderType:       cmodels.SenderTypeContact,
		Meta:             json.RawMessage(`{}`),
	}, convA, "preview")

	subscribedFrames := portalTestBarrier(t, aSubscribed)
	if len(subscribedFrames) != 2 {
		t.Fatalf("subscribed client got %d frames, want 2: %+v", len(subscribedFrames), subscribedFrames)
	}
	assertPortalTestEvent(t, subscribedFrames[0], wsmodels.MessageTypePortalTicketEvent, refA, wsmodels.PortalEventMessage)
	assertPortalTestEvent(t, subscribedFrames[1], wsmodels.MessageTypePortalListEvent, refA, wsmodels.PortalEventMessage)

	listFrames := portalTestBarrier(t, aListOnly)
	if len(listFrames) != 1 {
		t.Fatalf("unsubscribed same-contact client got %d frames, want 1: %+v", len(listFrames), listFrames)
	}
	assertPortalTestEvent(t, listFrames[0], wsmodels.MessageTypePortalListEvent, refA, wsmodels.PortalEventMessage)

	if frames := portalTestBarrier(t, bConn); len(frames) != 0 {
		t.Fatalf("contact B got contact A's events: %+v", frames)
	}

	convB := &cmodels.ConversationListItem{UUID: convBUUID, ReferenceNumber: refB}
	f.app.conversation.BroadcastNewMessage(&cmodels.Message{
		ConversationUUID: convBUUID,
		Type:             cmodels.MessageOutgoing,
		SenderType:       cmodels.SenderTypeAgent,
		Meta:             json.RawMessage(`{}`),
	}, convB, "preview")

	bFrames := portalTestBarrier(t, bConn)
	if len(bFrames) != 1 {
		t.Fatalf("contact B got %d frames, want 1: %+v", len(bFrames), bFrames)
	}
	assertPortalTestEvent(t, bFrames[0], wsmodels.MessageTypePortalListEvent, refB, wsmodels.PortalEventMessage)

	if frames := portalTestBarrier(t, aSubscribed); len(frames) != 0 {
		t.Fatalf("contact A got contact B's events: %+v", frames)
	}
	if frames := portalTestBarrier(t, aListOnly); len(frames) != 0 {
		t.Fatalf("contact A list client got contact B's events: %+v", frames)
	}

	f.app.conversation.BroadcastConversationUpdate(convAUUID, map[string]any{"status": "Open"})
	updateFrames := portalTestBarrier(t, aSubscribed)
	if len(updateFrames) != 2 {
		t.Fatalf("subscribed client got %d update frames, want 2: %+v", len(updateFrames), updateFrames)
	}
	assertPortalTestEvent(t, updateFrames[0], wsmodels.MessageTypePortalTicketEvent, refA, wsmodels.PortalEventUpdate)
	assertPortalTestEvent(t, updateFrames[1], wsmodels.MessageTypePortalListEvent, refA, wsmodels.PortalEventUpdate)
	if frames := portalTestBarrier(t, bConn); len(frames) != 0 {
		t.Fatalf("contact B got contact A's update: %+v", frames)
	}

	f.app.conversation.BroadcastConversationUpdate(convAUUID, map[string]any{"contact_last_seen_at": time.Now().UTC().Format(time.RFC3339Nano)})
	if frames := portalTestBarrier(t, aSubscribed); len(frames) != 0 {
		t.Fatalf("internal conversation update produced portal frames: %+v", frames)
	}
}

func TestPortalWSAgentHubIsolation(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_ws_agent_isolation")
	enablePortalWS(f)
	addr := startPortalWSTestServer(t, f)
	origin := "https://" + addr

	contactID := f.newUser(t, "contact", "ws-agent-isolation@example.com", true, "")
	cookie := f.session(t, contactID, "contact")
	_, convUUID, ref := f.conversation(t, contactID, "Agent isolation")

	agentClient := &ws.Client{ID: 9001, Hub: f.app.wsHub, Send: make(chan wsmodels.WSMessage, 16)}
	f.app.wsHub.AddClient(agentClient)
	f.app.wsHub.SubscribeOpenConv(agentClient, convUUID)
	t.Cleanup(func() { f.app.wsHub.RemoveClient(agentClient) })

	conn, resp, err := dialPortalWS(addr, cookie, origin)
	if err != nil {
		t.Fatalf("dial failed: %v (status %v)", err, resp)
	}
	defer conn.Close()
	subscribePortalTestConn(t, conn, ref)
	portalTestBarrier(t, conn)

	f.app.conversation.BroadcastConversationUpdate(convUUID, map[string]any{"subject": "Updated"})

	portalFrames := portalTestBarrier(t, conn)
	if len(portalFrames) != 2 {
		t.Fatalf("portal client got %d frames, want 2: %+v", len(portalFrames), portalFrames)
	}
	for _, frame := range portalFrames {
		if frame.Type != wsmodels.MessageTypePortalTicketEvent && frame.Type != wsmodels.MessageTypePortalListEvent {
			t.Fatalf("unexpected portal frame type %q", frame.Type)
		}
	}

	select {
	case msg := <-agentClient.Send:
		var frame portalTestFrame
		if err := json.Unmarshal(msg.Data, &frame); err != nil {
			t.Fatal(err)
		}
		if frame.Type == wsmodels.MessageTypePortalTicketEvent || frame.Type == wsmodels.MessageTypePortalListEvent {
			t.Fatalf("agent hub received portal event: %s", msg.Data)
		}
	case <-time.After(100 * time.Millisecond):
	}
}

func TestPortalWSReadSync(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_ws_read_sync")
	enablePortalWS(f)
	addr := startPortalWSTestServer(t, f)
	origin := "https://" + addr

	contactID := f.newUser(t, "contact", "ws-read@example.com", true, "")
	cookie := f.session(t, contactID, "contact")
	conversationID, _, ref := f.conversation(t, contactID, "Read sync")
	f.message(t, conversationID, contactID, "contact", "incoming", "hello", false, "")

	conn, resp, err := dialPortalWS(addr, cookie, origin)
	if err != nil {
		t.Fatalf("dial failed: %v (status %v)", err, resp)
	}
	defer conn.Close()
	portalTestBarrier(t, conn)

	r := f.request("POST", testAppBaseURL+"/api/v1/portal/tickets/"+ref+"/read", "", map[string]string{"libredesk_session": cookie}, "csrf")
	r.RequestCtx.SetUserValue(ctxPortalContactID, contactID)
	r.RequestCtx.SetUserValue("number", ref)
	if err := handlePortalDataRead(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)

	frames := portalTestBarrier(t, conn)
	if len(frames) != 1 {
		t.Fatalf("portal client got %d frames after read, want 1: %+v", len(frames), frames)
	}
	assertPortalTestEvent(t, frames[0], wsmodels.MessageTypePortalListEvent, ref, wsmodels.PortalEventRead)

	detailConversationID, _, detailRef := f.conversation(t, contactID, "Detail read sync")
	f.message(t, detailConversationID, contactID, "contact", "incoming", "detail hello", false, "")
	detail := f.request("GET", testAppBaseURL+"/api/v1/portal/tickets/"+detailRef+"?page=1", "", map[string]string{"libredesk_session": cookie}, "")
	detail.RequestCtx.SetUserValue("number", detailRef)
	if err := portalEnabled(portalContactAuth(handlePortalDataTicket))(detail); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, detail, fasthttp.StatusOK)

	frames = portalTestBarrier(t, conn)
	if len(frames) != 1 {
		t.Fatalf("portal client got %d frames after ticket detail read, want 1: %+v", len(frames), frames)
	}
	assertPortalTestEvent(t, frames[0], wsmodels.MessageTypePortalListEvent, detailRef, wsmodels.PortalEventRead)
}

func TestPortalWSKickOnInvalidation(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_ws_kick")
	hub := enablePortalWS(f)
	addr := startPortalWSTestServer(t, f)
	origin := "https://" + addr

	openPortalConn := func(t *testing.T, contactID int) (*websocket.Conn, string) {
		t.Helper()
		cookie := f.session(t, contactID, "contact")
		conn, resp, err := dialPortalWS(addr, cookie, origin)
		if err != nil {
			t.Fatalf("dial failed: %v (status %v)", err, resp)
		}
		portalTestBarrier(t, conn)
		return conn, cookie
	}

	t.Run("logout", func(t *testing.T) {
		contactID := f.newUser(t, "contact", "ws-logout@example.com", true, "")
		conn, cookie := openPortalConn(t, contactID)
		defer conn.Close()

		r := f.request("POST", testAppBaseURL+"/api/v1/auth/logout", "", map[string]string{"libredesk_session": cookie}, "csrf")
		if err := sharedSessionAuth(handleLogout)(r); err != nil {
			t.Fatal(err)
		}
		requireStatus(t, r, fasthttp.StatusOK)
		expectPortalTestClosed(t, conn)
	})

	t.Run("block", func(t *testing.T) {
		contactID := f.newUser(t, "contact", "ws-block@example.com", true, "")
		conn, _ := openPortalConn(t, contactID)
		defer conn.Close()

		r := f.request("POST", testAppBaseURL+"/api/v1/contacts/"+strconv.Itoa(contactID)+"/block", `{"enabled":false}`, nil, "")
		r.RequestCtx.SetUserValue("id", strconv.Itoa(contactID))
		r.RequestCtx.SetUserValue("user", amodels.User{ID: 1, Type: "agent"})
		if err := handleBlockContact(r); err != nil {
			t.Fatal(err)
		}
		requireStatus(t, r, fasthttp.StatusOK)
		expectPortalTestClosed(t, conn)
	})

	t.Run("delete", func(t *testing.T) {
		contactID := f.newUser(t, "contact", "ws-delete@example.com", true, "")
		conn, _ := openPortalConn(t, contactID)
		defer conn.Close()

		r := f.request("DELETE", testAppBaseURL+"/api/v1/contacts/"+strconv.Itoa(contactID), "", nil, "")
		r.RequestCtx.SetUserValue("id", strconv.Itoa(contactID))
		r.RequestCtx.SetUserValue("user", amodels.User{ID: 1, Type: "agent"})
		if err := handleDeleteContact(r); err != nil {
			t.Fatal(err)
		}
		requireStatus(t, r, fasthttp.StatusOK)
		expectPortalTestClosed(t, conn)
	})

	if !hub.Empty() {
		t.Fatal("portal hub still holds clients after all invalidation kicks")
	}
}
