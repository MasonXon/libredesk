package models

import "encoding/json"

// Action constants for WebSocket messages.
const (
	MessageTypeMessageUpdate           = "message_update"
	MessageTypeConversationUpdate      = "conversation_update"
	MessageTypeConversationDelete      = "conversation_delete"
	MessageTypeNewMessage              = "new_message"
	MessageTypeNewConversation         = "new_conversation"
	MessageTypeNewNotification         = "new_notification"
	MessageTypeConversationRead        = "conversation_read"
	MessageTypeError                   = "error"
	MessageTypeConversationSubscribe   = "conversation_subscribe"
	MessageTypeTyping                  = "typing"
	MessageTypeListSubscribeReplace    = "list_subscribe_replace"
	MessageTypeAgentAvailability       = "agent_availability_update"
	MessageTypePortalTicketEvent       = "portal_ticket_event"
	MessageTypePortalListEvent         = "portal_list_event"
	MessageTypePortalTicketSubscribe   = "portal_ticket_subscribe"
	MessageTypePortalTicketUnsubscribe = "portal_ticket_unsubscribe"

	PortalEventMessage = "message"
	PortalEventUpdate  = "update"
	PortalEventDelete  = "delete"
	PortalEventCreated = "created"
	PortalEventRead    = "read"
)

// WSMessage represents a WS message.
type WSMessage struct {
	MessageType int
	Data        []byte
}

// Message represents a WebSocket message to be sent.
type Message struct {
	Type string      `json:"type"`
	Data interface{} `json:"data"`
}

// IncomingMessage is an inbound client frame with its payload kept raw for the per-type handlers.
type IncomingMessage struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

// BroadcastMessage represents a message to be pushed to users.
type BroadcastMessage struct {
	Data  []byte `json:"data"`
	Users []int  `json:"users"`
}

// ConversationSubscribe represents a conversation subscription message.
type ConversationSubscribe struct {
	ConversationUUID string `json:"conversation_uuid"`
}

// PortalTicketSubscribe identifies the single portal ticket a connection listens to.
type PortalTicketSubscribe struct {
	ReferenceNumber string `json:"reference_number"`
}

// TypingMessage represents a typing indicator message.
type TypingMessage struct {
	ConversationUUID string `json:"conversation_uuid"`
	IsTyping         bool   `json:"is_typing"`
	IsPrivateMessage bool   `json:"is_private_message"`
}
