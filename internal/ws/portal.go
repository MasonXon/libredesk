package ws

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/abhinavxd/libredesk/internal/ws/models"
	"github.com/fasthttp/websocket"
	"github.com/zerodha/logf"
)

const portalTicketSubscribeInterval = 100 * time.Millisecond

// portalTicketResolver maps a contact's ticket reference number to its conversation UUID.
type portalTicketResolver interface {
	ResolvePortalTicket(contactID int, referenceNumber string) (conversationUUID string, ok bool, err error)
}

type portalSub struct {
	conversationUUID string
	referenceNumber  string
}

type portalEventPayload struct {
	ReferenceNumber string `json:"reference_number"`
	Kind            string `json:"kind"`
}

// PortalHub maintains customer portal websocket clients separately from agent connections.
type PortalHub struct {
	lo *logf.Logger

	mu         sync.RWMutex
	clients    map[int]map[*PortalClient]struct{}
	ticketSubs map[string]map[*PortalClient]struct{}
	openSub    map[*PortalClient]portalSub

	resolver portalTicketResolver
}

// NewPortalHub creates a portal hub that holds no clients until wired and connected.
func NewPortalHub(lo *logf.Logger) *PortalHub {
	return &PortalHub{
		lo:         lo,
		clients:    make(map[int]map[*PortalClient]struct{}, 64),
		ticketSubs: make(map[string]map[*PortalClient]struct{}, 64),
		openSub:    make(map[*PortalClient]portalSub, 64),
	}
}

// SetTicketResolver wires the conversation store that validates ticket ownership.
func (h *PortalHub) SetTicketResolver(resolver portalTicketResolver) {
	h.resolver = resolver
}

// Empty reports whether any portal connection is registered.
func (h *PortalHub) Empty() bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients) == 0
}

// AddClient registers a connected portal client.
func (h *PortalHub) AddClient(client *PortalClient) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.clients[client.ID] == nil {
		h.clients[client.ID] = make(map[*PortalClient]struct{})
	}
	h.clients[client.ID][client] = struct{}{}
}

// RemoveClient removes a client and its open-ticket subscription.
func (h *PortalHub) RemoveClient(client *PortalClient) {
	client.stopSubscription()
	h.mu.Lock()
	defer h.mu.Unlock()
	if clients, ok := h.clients[client.ID]; ok {
		delete(clients, client)
		if len(clients) == 0 {
			delete(h.clients, client.ID)
		}
	}
	if sub, ok := h.openSub[client]; ok {
		delete(h.ticketSubs[sub.conversationUUID], client)
		if len(h.ticketSubs[sub.conversationUUID]) == 0 {
			delete(h.ticketSubs, sub.conversationUUID)
		}
		delete(h.openSub, client)
	}
}

// SubscribeOpenTicket replaces the client's single open-ticket subscription.
func (h *PortalHub) SubscribeOpenTicket(client *PortalClient, conversationUUID, referenceNumber string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if prev, ok := h.openSub[client]; ok {
		delete(h.ticketSubs[prev.conversationUUID], client)
		if len(h.ticketSubs[prev.conversationUUID]) == 0 {
			delete(h.ticketSubs, prev.conversationUUID)
		}
	}
	h.openSub[client] = portalSub{conversationUUID: conversationUUID, referenceNumber: referenceNumber}
	if h.ticketSubs[conversationUUID] == nil {
		h.ticketSubs[conversationUUID] = make(map[*PortalClient]struct{})
	}
	h.ticketSubs[conversationUUID][client] = struct{}{}
}

// ClearOpenTicket drops the client's open-ticket subscription when it matches the reference number.
func (h *PortalHub) ClearOpenTicket(client *PortalClient, referenceNumber string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	sub, ok := h.openSub[client]
	if !ok || sub.referenceNumber != referenceNumber {
		return
	}
	delete(h.ticketSubs[sub.conversationUUID], client)
	if len(h.ticketSubs[sub.conversationUUID]) == 0 {
		delete(h.ticketSubs, sub.conversationUUID)
	}
	delete(h.openSub, client)
}

// NotifyTicket sends an event to the contact's connections subscribed to the conversation.
func (h *PortalHub) NotifyTicket(contactID int, conversationUUID, referenceNumber, kind string) {
	h.mu.RLock()
	subs := h.ticketSubs[conversationUUID]
	clients := make([]*PortalClient, 0, len(subs))
	for client := range subs {
		if client.ID == contactID {
			clients = append(clients, client)
		}
	}
	h.mu.RUnlock()
	if len(clients) == 0 {
		return
	}
	data := marshalPortalEvent(models.MessageTypePortalTicketEvent, referenceNumber, kind)
	for _, client := range clients {
		client.trySend(models.WSMessage{Data: data, MessageType: websocket.TextMessage})
	}
}

// NotifyList sends an event to every connection of the contact.
func (h *PortalHub) NotifyList(contactID int, referenceNumber, kind string) {
	h.mu.RLock()
	clients := make([]*PortalClient, 0, len(h.clients[contactID]))
	for client := range h.clients[contactID] {
		clients = append(clients, client)
	}
	h.mu.RUnlock()
	if len(clients) == 0 {
		return
	}
	data := marshalPortalEvent(models.MessageTypePortalListEvent, referenceNumber, kind)
	for _, client := range clients {
		client.trySend(models.WSMessage{Data: data, MessageType: websocket.TextMessage})
	}
}

// Notify sends both the open-ticket and list events for a contact's conversation.
func (h *PortalHub) Notify(contactID int, conversationUUID, referenceNumber, kind string) {
	h.NotifyTicket(contactID, conversationUUID, referenceNumber, kind)
	h.NotifyList(contactID, referenceNumber, kind)
}

// KickContact closes every connection of a contact after their session or account is invalidated.
func (h *PortalHub) KickContact(contactID int) {
	h.mu.RLock()
	clients := make([]*PortalClient, 0, len(h.clients[contactID]))
	for client := range h.clients[contactID] {
		clients = append(clients, client)
	}
	h.mu.RUnlock()
	if len(clients) == 0 {
		return
	}
	h.lo.Debug("kicking portal ws connections", "contact_id", contactID, "connections", len(clients))
	closePortalClients(clients, websocket.CloseNormalClosure, "kicked")
}

// CloseAll sends a close frame to every connected portal client and returns the number closed.
func (h *PortalHub) CloseAll() int {
	h.mu.RLock()
	clients := make([]*PortalClient, 0)
	for _, contactClients := range h.clients {
		for client := range contactClients {
			clients = append(clients, client)
		}
	}
	h.mu.RUnlock()
	closePortalClients(clients, websocket.CloseGoingAway, "server shutting down")
	return len(clients)
}

func marshalPortalEvent(messageType, referenceNumber, kind string) []byte {
	data, _ := json.Marshal(models.Message{
		Type: messageType,
		Data: portalEventPayload{ReferenceNumber: referenceNumber, Kind: kind},
	})
	return data
}

func closePortalClients(clients []*PortalClient, closeCode int, reason string) {
	closeMsg := websocket.FormatCloseMessage(closeCode, reason)
	deadline := time.Now().Add(closeFrameWait)
	for _, client := range clients {
		_ = client.Conn.WriteControl(websocket.CloseMessage, closeMsg, deadline)
		_ = client.Conn.SetReadDeadline(time.Now())
		_ = client.Conn.Close()
		client.Hub.RemoveClient(client)
		client.close()
	}
}

// PortalClient is a single connected customer portal websocket.
type PortalClient struct {
	ID   int
	Hub  *PortalHub
	Conn *websocket.Conn
	Send chan models.WSMessage

	sendMu sync.Mutex
	closed bool

	subscribeMu         sync.Mutex
	lastSubscribeAt     time.Time
	pendingSubscribeRef string
	subscribeTimer      *time.Timer
	subscribeTimerGen   uint64
	subscribeClosed     bool
}

// Serve handles heartbeats and sending messages to the portal client.
func (c *PortalClient) Serve() {
	var heartBeatTicker = time.NewTicker(pingPeriod)
	defer heartBeatTicker.Stop()
	defer c.Conn.Close()

	for {
		select {
		case <-heartBeatTicker.C:
			c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.Conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		case msg, ok := <-c.Send:
			if !ok {
				return
			}
			c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.Conn.WriteMessage(msg.MessageType, msg.Data); err != nil {
				return
			}
		}
	}
}

// Listen reads incoming frames from the portal client.
func (c *PortalClient) Listen() {
	c.Conn.SetReadLimit(maxMessageSize)
	c.Conn.SetReadDeadline(time.Now().Add(pongWait))
	c.Conn.SetPongHandler(func(string) error {
		return c.Conn.SetReadDeadline(time.Now().Add(pongWait))
	})

	for {
		msgType, msg, err := c.Conn.ReadMessage()
		if err != nil {
			break
		}
		if msgType != websocket.TextMessage {
			break
		}
		c.processIncomingMessage(msg)
	}
	c.Hub.RemoveClient(c)
	c.close()
}

func (c *PortalClient) processIncomingMessage(data []byte) {
	if string(data) == "ping" {
		c.SendMessage([]byte("pong"), websocket.TextMessage)
		return
	}

	var msg models.IncomingMessage
	if err := json.Unmarshal(data, &msg); err != nil {
		c.SendError("invalid message format")
		return
	}

	switch msg.Type {
	case models.MessageTypePortalTicketSubscribe:
		c.handlePortalTicketSubscribe(msg.Data)
	case models.MessageTypePortalTicketUnsubscribe:
		c.handlePortalTicketUnsubscribe(msg.Data)
	default:
		c.SendError("unknown message type")
	}
}

func (c *PortalClient) handlePortalTicketSubscribe(data json.RawMessage) {
	var payload models.PortalTicketSubscribe
	if err := json.Unmarshal(data, &payload); err != nil || payload.ReferenceNumber == "" {
		c.SendError("invalid portal_ticket_subscribe payload")
		return
	}

	c.subscribeMu.Lock()
	defer c.subscribeMu.Unlock()
	if c.subscribeClosed {
		return
	}

	now := time.Now()
	if !c.lastSubscribeAt.IsZero() && now.Sub(c.lastSubscribeAt) < portalTicketSubscribeInterval {
		c.pendingSubscribeRef = payload.ReferenceNumber
		c.schedulePendingTicketSubscribeLocked(now)
		return
	}

	c.pendingSubscribeRef = ""
	c.subscribeTimerGen++
	if c.subscribeTimer != nil {
		c.subscribeTimer.Stop()
		c.subscribeTimer = nil
	}
	c.lastSubscribeAt = now
	c.resolveAndSubscribeLocked(payload.ReferenceNumber)
}

func (c *PortalClient) schedulePendingTicketSubscribeLocked(now time.Time) {
	if c.subscribeTimer != nil {
		return
	}
	delay := portalTicketSubscribeInterval - now.Sub(c.lastSubscribeAt)
	if delay <= 0 {
		delay = time.Millisecond
	}
	c.subscribeTimerGen++
	gen := c.subscribeTimerGen
	c.subscribeTimer = time.AfterFunc(delay, func() {
		c.processPendingTicketSubscribe(gen)
	})
}

func (c *PortalClient) processPendingTicketSubscribe(gen uint64) {
	c.subscribeMu.Lock()
	defer c.subscribeMu.Unlock()
	if c.subscribeClosed || c.subscribeTimerGen != gen {
		return
	}
	c.subscribeTimer = nil
	if c.pendingSubscribeRef == "" {
		return
	}
	ref := c.pendingSubscribeRef
	c.pendingSubscribeRef = ""
	now := time.Now()
	if now.Sub(c.lastSubscribeAt) < portalTicketSubscribeInterval {
		c.pendingSubscribeRef = ref
		c.schedulePendingTicketSubscribeLocked(now)
		return
	}
	c.lastSubscribeAt = now
	c.resolveAndSubscribeLocked(ref)
}

func (c *PortalClient) resolveAndSubscribeLocked(referenceNumber string) {
	conversationUUID, ok, err := c.Hub.resolver.ResolvePortalTicket(c.ID, referenceNumber)
	if err != nil || !ok {
		return
	}
	c.Hub.SubscribeOpenTicket(c, conversationUUID, referenceNumber)
}

func (c *PortalClient) handlePortalTicketUnsubscribe(data json.RawMessage) {
	var payload models.PortalTicketSubscribe
	if err := json.Unmarshal(data, &payload); err != nil || payload.ReferenceNumber == "" {
		c.SendError("invalid portal_ticket_unsubscribe payload")
		return
	}

	c.subscribeMu.Lock()
	if c.pendingSubscribeRef == payload.ReferenceNumber {
		c.pendingSubscribeRef = ""
		c.subscribeTimerGen++
		if c.subscribeTimer != nil {
			c.subscribeTimer.Stop()
			c.subscribeTimer = nil
		}
	}
	c.subscribeMu.Unlock()
	c.Hub.ClearOpenTicket(c, payload.ReferenceNumber)
}

func (c *PortalClient) stopSubscription() {
	c.subscribeMu.Lock()
	defer c.subscribeMu.Unlock()
	c.subscribeClosed = true
	c.pendingSubscribeRef = ""
	c.subscribeTimerGen++
	if c.subscribeTimer != nil {
		c.subscribeTimer.Stop()
		c.subscribeTimer = nil
	}
}

func (c *PortalClient) close() {
	c.stopSubscription()
	c.sendMu.Lock()
	defer c.sendMu.Unlock()
	if c.closed {
		return
	}
	c.closed = true
	close(c.Send)
}

func (c *PortalClient) trySend(msg models.WSMessage) bool {
	c.sendMu.Lock()
	defer c.sendMu.Unlock()
	if c.closed {
		return false
	}
	select {
	case c.Send <- msg:
		return true
	default:
		c.Hub.lo.Warn("portal client outgoing buffer full, dropping update", "client_id", c.ID, "queue_length", len(c.Send))
		return false
	}
}

// SendError sends an error message to the portal client.
func (c *PortalClient) SendError(msg string) {
	out := models.Message{
		Type: models.MessageTypeError,
		Data: msg,
	}
	data, _ := json.Marshal(out)
	if !c.trySend(models.WSMessage{Data: data, MessageType: websocket.TextMessage}) {
		c.Hub.lo.Warn("could not queue error message to portal client, closing connection", "client_id", c.ID)
		c.Hub.RemoveClient(c)
		c.close()
	}
}

// SendMessage queues a raw message for the portal client.
func (c *PortalClient) SendMessage(b []byte, typ int) {
	c.trySend(models.WSMessage{Data: b, MessageType: typ})
}
