package channels

import "github.com/abhinavxd/libredesk/internal/notification/models"

type FeishuPayload struct {
	UserID              int
	NotificationType    models.NotificationType
	Title               string
	Body                string
	LinkURL             string
	ConversationSubject string
	ContactName         string
}

type FeishuSender interface {
	Enqueue(FeishuPayload) bool
}

type feishu struct {
	sender FeishuSender
}

func NewFeishu(sender FeishuSender) Provider {
	return &feishu{sender: sender}
}

func (p *feishu) Channel() models.NotificationChannel {
	return models.NotificationChannelFeishu
}

func (p *feishu) Send(delivery Delivery) Result {
	n := delivery.Notification
	sent := p.sender.Enqueue(FeishuPayload{
		UserID:              delivery.Recipient.UserID,
		NotificationType:    n.Type,
		Title:               n.Title,
		Body:                n.Body.String,
		LinkURL:             Route(n.Type, n.ConversationUUID, n.MessageUUID),
		ConversationSubject: n.ConversationSubject,
		ContactName:         n.ContactName,
	})
	return Result{Sent: sent}
}
