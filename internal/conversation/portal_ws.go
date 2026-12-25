package conversation

import (
	"database/sql"
	"errors"

	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/ws"
)

var portalConversationUpdateKeys = []string{
	"status",
	"subject",
	"priority",
	"priority_id",
	"waiting_since",
}

// SetPortalHub wires the customer portal websocket hub after construction. Nil disables portal pushes.
func (m *Manager) SetPortalHub(h *ws.PortalHub) {
	m.portalHub = h
}

// ResolvePortalTicket maps a contact's ticket reference number to its conversation UUID.
func (m *Manager) ResolvePortalTicket(contactID int, referenceNumber string) (string, bool, error) {
	conversation, err := m.GetConversation(0, "", referenceNumber)
	if err != nil {
		if envErr, ok := errors.AsType[envelope.Error](err); ok && envErr.ErrorType == envelope.NotFoundError {
			return "", false, nil
		}
		m.lo.Error("error resolving portal ticket", "contact_id", contactID, "reference_number", referenceNumber, "error", err)
		return "", false, err
	}
	if conversation.ContactID != contactID {
		return "", false, nil
	}
	return conversation.UUID, true, nil
}

func (m *Manager) portalTarget(conversationUUID string) (int, string, bool) {
	var target struct {
		ContactID       int    `db:"contact_id"`
		ReferenceNumber string `db:"reference_number"`
	}
	if err := m.q.GetConversationPortalTarget.Get(&target, conversationUUID); err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			m.lo.Debug("portal target lookup failed", "conversation_uuid", conversationUUID, "error", err)
		}
		return 0, "", false
	}
	if target.ContactID <= 0 {
		return 0, "", false
	}
	return target.ContactID, target.ReferenceNumber, true
}

func (m *Manager) notifyPortalTarget(contactID int, conversationUUID, referenceNumber, kind string) {
	if m.portalHub == nil || m.portalHub.Empty() {
		return
	}
	m.portalHub.Notify(contactID, conversationUUID, referenceNumber, kind)
}

func (m *Manager) notifyPortal(conversationUUID, kind string) {
	if m.portalHub == nil || m.portalHub.Empty() {
		return
	}
	contactID, referenceNumber, ok := m.portalTarget(conversationUUID)
	if !ok {
		return
	}
	m.portalHub.Notify(contactID, conversationUUID, referenceNumber, kind)
}

func portalVisibleMessage(message *cmodels.Message) bool {
	return !message.Private &&
		!message.IsContinuityMessage() &&
		!message.IsRedactionAudit() &&
		(message.Type == cmodels.MessageIncoming || message.Type == cmodels.MessageOutgoing)
}

func portalConversationUpdateVisible(data map[string]any) bool {
	for _, key := range portalConversationUpdateKeys {
		if _, ok := data[key]; ok {
			return true
		}
	}
	return false
}
