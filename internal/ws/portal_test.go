package ws

import (
	"encoding/json"
	"net"
	"sync"
	"testing"
	"time"

	wsmodels "github.com/abhinavxd/libredesk/internal/ws/models"
	"github.com/fasthttp/websocket"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/logf"
)

type stubPortalResolver struct {
	mu      sync.Mutex
	calls   int
	resolve func(contactID int, referenceNumber string) (string, bool, error)
}

func (s *stubPortalResolver) ResolvePortalTicket(contactID int, referenceNumber string) (string, bool, error) {
	s.mu.Lock()
	s.calls++
	resolve := s.resolve
	s.mu.Unlock()
	if resolve == nil {
		return "", false, nil
	}
	return resolve(contactID, referenceNumber)
}

func (s *stubPortalResolver) callCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

func newPortalTestHub(resolver *stubPortalResolver) *PortalHub {
	lo := logf.New(logf.Opts{})
	hub := NewPortalHub(&lo)
	hub.SetTicketResolver(resolver)
	return hub
}

func newPortalTestClient(hub *PortalHub, id int) *PortalClient {
	client := &PortalClient{
		ID:   id,
		Hub:  hub,
		Send: make(chan wsmodels.WSMessage, 16),
	}
	hub.AddClient(client)
	return client
}

func subscribePortalTestClient(t *testing.T, client *PortalClient, referenceNumber string) {
	t.Helper()
	client.subscribeMu.Lock()
	client.lastSubscribeAt = time.Time{}
	client.subscribeMu.Unlock()
	client.processIncomingMessage([]byte(`{"type":"portal_ticket_subscribe","data":{"reference_number":"` + referenceNumber + `"}}`))
}

func portalOpenSubscription(hub *PortalHub, client *PortalClient) (portalSub, bool) {
	hub.mu.RLock()
	defer hub.mu.RUnlock()
	sub, ok := hub.openSub[client]
	return sub, ok
}

func resetPortalSubscribeWindow(client *PortalClient) {
	client.subscribeMu.Lock()
	client.lastSubscribeAt = time.Now()
	client.subscribeMu.Unlock()
}

func waitForPortalSubscription(t *testing.T, hub *PortalHub, client *PortalClient, resolver *stubPortalResolver, wantCalls int, wantRef string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		sub, ok := portalOpenSubscription(hub, client)
		if resolver.callCount() >= wantCalls && ok && sub.referenceNumber == wantRef {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("resolver calls = %d, open subscription = %+v, ok = %v; want calls=%d ref=%s", resolver.callCount(), sub, ok, wantCalls, wantRef)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func drainPortalWS(t *testing.T, client *PortalClient) []wsmodels.WSMessage {
	t.Helper()
	var out []wsmodels.WSMessage
	for {
		select {
		case msg := <-client.Send:
			out = append(out, msg)
		default:
			return out
		}
	}
}

type decodedPortalEvent struct {
	Type string         `json:"type"`
	Data map[string]any `json:"data"`
}

func decodePortalEvent(t *testing.T, msg wsmodels.WSMessage) decodedPortalEvent {
	t.Helper()
	var event decodedPortalEvent
	if err := json.Unmarshal(msg.Data, &event); err != nil {
		t.Fatalf("decoding portal event: %v", err)
	}
	return event
}

func TestPortalSubscribeAuthorizationAndReplacement(t *testing.T) {
	resolver := &stubPortalResolver{}
	resolver.resolve = func(contactID int, referenceNumber string) (string, bool, error) {
		switch referenceNumber {
		case "mine":
			return "conv-a", true, nil
		case "mine-2":
			return "conv-b", true, nil
		default:
			return "", false, nil
		}
	}
	hub := newPortalTestHub(resolver)
	client := newPortalTestClient(hub, 7)

	subscribePortalTestClient(t, client, "other")
	if _, ok := hub.openSub[client]; ok {
		t.Fatal("unauthorized ticket created a subscription")
	}
	hub.NotifyTicket(7, "conv-a", "other", wsmodels.PortalEventMessage)
	if got := drainPortalWS(t, client); len(got) != 0 {
		t.Fatalf("unauthorized subscription received %d messages", len(got))
	}

	subscribePortalTestClient(t, client, "mine")
	if sub := hub.openSub[client]; sub.conversationUUID != "conv-a" || sub.referenceNumber != "mine" {
		t.Fatalf("subscription = %+v, want conv-a/mine", sub)
	}

	subscribePortalTestClient(t, client, "mine-2")
	if sub := hub.openSub[client]; sub.conversationUUID != "conv-b" || sub.referenceNumber != "mine-2" {
		t.Fatalf("replacement subscription = %+v, want conv-b/mine-2", sub)
	}
	if _, ok := hub.ticketSubs["conv-a"]; ok {
		t.Fatal("old conversation subscription was retained")
	}
	hub.NotifyTicket(7, "conv-a", "mine", wsmodels.PortalEventMessage)
	if got := drainPortalWS(t, client); len(got) != 0 {
		t.Fatalf("old subscription received %d messages", len(got))
	}
	hub.NotifyTicket(7, "conv-b", "mine-2", wsmodels.PortalEventMessage)
	if got := drainPortalWS(t, client); len(got) != 1 {
		t.Fatalf("new subscription received %d messages, want 1", len(got))
	}

	client.processIncomingMessage([]byte(`{"type":"portal_ticket_unsubscribe","data":{"reference_number":"wrong"}}`))
	if _, ok := hub.openSub[client]; !ok {
		t.Fatal("mismatched unsubscribe cleared the subscription")
	}
	client.processIncomingMessage([]byte(`{"type":"portal_ticket_unsubscribe","data":{"reference_number":"mine-2"}}`))
	if _, ok := hub.openSub[client]; ok {
		t.Fatal("unsubscribe did not clear the subscription")
	}
	if _, ok := hub.ticketSubs["conv-b"]; ok {
		t.Fatal("unsubscribe did not clear the ticket subscriber set")
	}
}

func TestPortalBroadcastIsolationAndPayload(t *testing.T) {
	resolver := &stubPortalResolver{}
	resolver.resolve = func(int, string) (string, bool, error) {
		return "conv-a", true, nil
	}
	hub := newPortalTestHub(resolver)
	aSubscribed := newPortalTestClient(hub, 1)
	aOther := newPortalTestClient(hub, 1)
	bOther := newPortalTestClient(hub, 2)
	subscribePortalTestClient(t, aSubscribed, "ref-a")
	hub.SubscribeOpenTicket(bOther, "conv-a", "ref-a")

	hub.Notify(1, "conv-a", "ref-a", wsmodels.PortalEventMessage)

	aMessages := drainPortalWS(t, aSubscribed)
	if len(aMessages) != 2 {
		t.Fatalf("subscribed client received %d messages, want 2", len(aMessages))
	}
	ticketEvent := decodePortalEvent(t, aMessages[0])
	listEvent := decodePortalEvent(t, aMessages[1])
	if ticketEvent.Type != wsmodels.MessageTypePortalTicketEvent || listEvent.Type != wsmodels.MessageTypePortalListEvent {
		t.Fatalf("event types = %q, %q", ticketEvent.Type, listEvent.Type)
	}
	for _, event := range []decodedPortalEvent{ticketEvent, listEvent} {
		if len(event.Data) != 2 {
			t.Fatalf("event payload has extra fields: %#v", event.Data)
		}
		if event.Data["reference_number"] != "ref-a" || event.Data["kind"] != wsmodels.PortalEventMessage {
			t.Fatalf("event payload = %#v", event.Data)
		}
	}

	otherMessages := drainPortalWS(t, aOther)
	if len(otherMessages) != 1 {
		t.Fatalf("unsubscribed same-contact client received %d messages, want 1", len(otherMessages))
	}
	if event := decodePortalEvent(t, otherMessages[0]); event.Type != wsmodels.MessageTypePortalListEvent {
		t.Fatalf("unsubscribed client event = %q", event.Type)
	}
	if got := drainPortalWS(t, bOther); len(got) != 0 {
		t.Fatalf("other contact received %d messages", len(got))
	}
}

func TestPortalClientProtocol(t *testing.T) {
	hub := newPortalTestHub(&stubPortalResolver{})
	client := newPortalTestClient(hub, 7)

	client.processIncomingMessage([]byte("ping"))
	messages := drainPortalWS(t, client)
	if len(messages) != 1 || string(messages[0].Data) != "pong" || messages[0].MessageType != websocket.TextMessage {
		t.Fatalf("ping response = %+v", messages)
	}

	client.processIncomingMessage([]byte("{"))
	messages = drainPortalWS(t, client)
	if len(messages) != 1 {
		t.Fatalf("invalid JSON produced %d messages", len(messages))
	}
	var errMsg struct {
		Type string `json:"type"`
		Data string `json:"data"`
	}
	if err := json.Unmarshal(messages[0].Data, &errMsg); err != nil {
		t.Fatal(err)
	}
	if errMsg.Type != wsmodels.MessageTypeError || errMsg.Data == "" {
		t.Fatalf("invalid JSON error = %+v", errMsg)
	}

	client.processIncomingMessage([]byte(`{"type":"unknown","data":{}}`))
	if got := drainPortalWS(t, client); len(got) != 1 {
		t.Fatalf("unknown type produced %d messages", len(got))
	}

	client.processIncomingMessage([]byte(`{"type":"portal_ticket_subscribe","data":{}}`))
	if got := drainPortalWS(t, client); len(got) != 1 {
		t.Fatalf("malformed subscribe produced %d messages", len(got))
	}
}

func TestPortalSubscribeThrottle(t *testing.T) {
	resolver := &stubPortalResolver{}
	resolver.resolve = func(_ int, referenceNumber string) (string, bool, error) {
		return "conv-" + referenceNumber, true, nil
	}
	hub := newPortalTestHub(resolver)
	client := newPortalTestClient(hub, 7)
	defer client.close()

	client.processIncomingMessage([]byte(`{"type":"portal_ticket_subscribe","data":{"reference_number":"a"}}`))
	if resolver.callCount() != 1 {
		t.Fatalf("initial subscribe called resolver %d times, want 1", resolver.callCount())
	}
	if sub, ok := portalOpenSubscription(hub, client); !ok || sub.referenceNumber != "a" {
		t.Fatalf("initial subscription = %+v, ok = %v; want a", sub, ok)
	}

	resetPortalSubscribeWindow(client)
	client.processIncomingMessage([]byte(`{"type":"portal_ticket_subscribe","data":{"reference_number":"a"}}`))
	client.processIncomingMessage([]byte(`{"type":"portal_ticket_subscribe","data":{"reference_number":"b"}}`))
	if resolver.callCount() != 1 {
		t.Fatalf("throttled subscribes called resolver %d times during window, want 1", resolver.callCount())
	}
	if sub, ok := portalOpenSubscription(hub, client); !ok || sub.referenceNumber != "a" {
		t.Fatalf("subscription before replay = %+v, ok = %v; want a", sub, ok)
	}

	waitForPortalSubscription(t, hub, client, resolver, 2, "b")
	if resolver.callCount() != 2 {
		t.Fatalf("replayed subscription resolver calls = %d, want 2", resolver.callCount())
	}
}

func TestPortalSubscribeRateLimitAlternatingReferences(t *testing.T) {
	resolver := &stubPortalResolver{}
	resolver.resolve = func(_ int, referenceNumber string) (string, bool, error) {
		return "conv-" + referenceNumber, true, nil
	}
	hub := newPortalTestHub(resolver)
	client := newPortalTestClient(hub, 7)
	defer client.close()

	client.processIncomingMessage([]byte(`{"type":"portal_ticket_subscribe","data":{"reference_number":"a"}}`))
	resetPortalSubscribeWindow(client)
	for _, referenceNumber := range []string{"b", "a", "b"} {
		client.processIncomingMessage([]byte(`{"type":"portal_ticket_subscribe","data":{"reference_number":"` + referenceNumber + `"}}`))
	}
	if resolver.callCount() != 1 {
		t.Fatalf("alternating subscribes called resolver %d times during window, want 1", resolver.callCount())
	}

	waitForPortalSubscription(t, hub, client, resolver, 2, "b")
	if resolver.callCount() != 2 {
		t.Fatalf("alternating subscribes resolver calls = %d, want 2 after replay", resolver.callCount())
	}
}

func TestPortalSubscribeRateLimitUnsubscribeDoesNotResetWindow(t *testing.T) {
	resolver := &stubPortalResolver{}
	resolver.resolve = func(_ int, referenceNumber string) (string, bool, error) {
		return "conv-" + referenceNumber, true, nil
	}
	hub := newPortalTestHub(resolver)
	client := newPortalTestClient(hub, 7)
	defer client.close()

	client.processIncomingMessage([]byte(`{"type":"portal_ticket_subscribe","data":{"reference_number":"a"}}`))
	resetPortalSubscribeWindow(client)
	client.processIncomingMessage([]byte(`{"type":"portal_ticket_unsubscribe","data":{"reference_number":"a"}}`))
	if _, ok := portalOpenSubscription(hub, client); ok {
		t.Fatal("unsubscribe did not clear the open subscription")
	}
	client.processIncomingMessage([]byte(`{"type":"portal_ticket_subscribe","data":{"reference_number":"a"}}`))
	if resolver.callCount() != 1 {
		t.Fatalf("subscribe/unsubscribe/subscribe called resolver %d times during window, want 1", resolver.callCount())
	}
	if _, ok := portalOpenSubscription(hub, client); ok {
		t.Fatal("pending subscription applied before the rate-limit window elapsed")
	}

	waitForPortalSubscription(t, hub, client, resolver, 2, "a")
	if resolver.callCount() != 2 {
		t.Fatalf("subscribe/unsubscribe/subscribe resolver calls = %d, want 2 after replay", resolver.callCount())
	}
}

func TestPortalRemoveClientCleansSubscriptions(t *testing.T) {
	resolver := &stubPortalResolver{}
	resolver.resolve = func(int, string) (string, bool, error) {
		return "conv-a", true, nil
	}
	hub := newPortalTestHub(resolver)
	if !hub.Empty() {
		t.Fatal("new hub is not empty")
	}
	client := newPortalTestClient(hub, 7)
	if hub.Empty() {
		t.Fatal("hub is empty after adding a client")
	}
	subscribePortalTestClient(t, client, "ref-a")

	hub.RemoveClient(client)
	if !hub.Empty() {
		t.Fatal("hub is not empty after removing the only client")
	}
	if _, ok := hub.clients[7]; ok {
		t.Fatal("contact client map retained")
	}
	if _, ok := hub.ticketSubs["conv-a"]; ok {
		t.Fatal("ticket subscription retained")
	}
	if _, ok := hub.openSub[client]; ok {
		t.Fatal("open subscription retained")
	}
	hub.RemoveClient(client)
}

func TestPortalKickContactAndCloseAll(t *testing.T) {
	hub := newPortalTestHub(&stubPortalResolver{})
	firstConn, firstPeer := newPortalTestConn(t)
	secondConn, secondPeer := newPortalTestConn(t)
	thirdConn, thirdPeer := newPortalTestConn(t)
	first := &PortalClient{ID: 1, Hub: hub, Conn: firstConn, Send: make(chan wsmodels.WSMessage, 4)}
	second := &PortalClient{ID: 1, Hub: hub, Conn: secondConn, Send: make(chan wsmodels.WSMessage, 4)}
	third := &PortalClient{ID: 2, Hub: hub, Conn: thirdConn, Send: make(chan wsmodels.WSMessage, 4)}
	for _, client := range []*PortalClient{first, second, third} {
		hub.AddClient(client)
	}
	hub.SubscribeOpenTicket(first, "conv-a", "ref-a")

	hub.KickContact(1)
	if len(hub.clients[1]) != 0 {
		t.Fatal("kicked contact still has clients")
	}
	if _, ok := hub.ticketSubs["conv-a"]; ok {
		t.Fatal("kicked contact's ticket subscription retained")
	}
	if _, ok := hub.openSub[first]; ok {
		t.Fatal("kicked contact's open subscription retained")
	}
	for _, peer := range []*websocket.Conn{firstPeer, secondPeer} {
		peer.SetReadDeadline(time.Now().Add(2 * time.Second))
		if _, _, err := peer.ReadMessage(); err == nil {
			t.Fatal("kicked portal connection was not closed")
		}
	}
	if hub.Empty() {
		t.Fatal("kicking contact 1 also closed contact 2")
	}

	if closed := hub.CloseAll(); closed != 1 {
		t.Fatalf("CloseAll closed %d connections, want 1", closed)
	}
	thirdPeer.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := thirdPeer.ReadMessage(); err == nil {
		t.Fatal("CloseAll did not close the remaining connection")
	}
	if !hub.Empty() {
		t.Fatal("hub is not empty after CloseAll")
	}
}

func TestPortalHubConcurrentAccess(t *testing.T) {
	hub := newPortalTestHub(&stubPortalResolver{})
	clients := make([]*PortalClient, 16)
	for i := range clients {
		clients[i] = &PortalClient{
			ID:   i%4 + 1,
			Hub:  hub,
			Send: make(chan wsmodels.WSMessage, 1024),
		}
		hub.AddClient(clients[i])
	}

	var wg sync.WaitGroup
	for _, client := range clients {
		wg.Add(1)
		go func(client *PortalClient) {
			defer wg.Done()
			for range 100 {
				hub.SubscribeOpenTicket(client, "conv", "ref")
				hub.Notify(client.ID, "conv", "ref", wsmodels.PortalEventMessage)
				hub.NotifyList(client.ID, "ref", wsmodels.PortalEventUpdate)
				hub.ClearOpenTicket(client, "ref")
			}
		}(client)
	}
	wg.Wait()

	for _, client := range clients {
		hub.RemoveClient(client)
		client.close()
	}
	if !hub.Empty() {
		t.Fatal("hub not empty after concurrent access")
	}
}

var testPortalUpgrader = websocket.FastHTTPUpgrader{}

func newPortalTestConn(t *testing.T) (*websocket.Conn, *websocket.Conn) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	serverConns := make(chan *websocket.Conn, 1)
	server := &fasthttp.Server{Handler: func(ctx *fasthttp.RequestCtx) {
		_ = testPortalUpgrader.Upgrade(ctx, func(conn *websocket.Conn) {
			serverConns <- conn
			for {
				if _, _, err := conn.ReadMessage(); err != nil {
					return
				}
			}
		})
	}}
	go func() {
		_ = server.Serve(listener)
	}()
	t.Cleanup(func() {
		_ = server.Shutdown()
		_ = listener.Close()
	})

	peer, _, err := websocket.DefaultDialer.Dial("ws://"+listener.Addr().String()+"/", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = peer.Close() })
	select {
	case conn := <-serverConns:
		return conn, peer
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for portal websocket upgrade")
		return nil, nil
	}
}
