package channels

import (
	"testing"

	"github.com/abhinavxd/libredesk/internal/notification/models"
	"github.com/volatiletech/null/v9"
)

type feishuSenderStub struct {
	accepted bool
	payloads []FeishuPayload
}

func (s *feishuSenderStub) Enqueue(payload FeishuPayload) bool {
	s.payloads = append(s.payloads, payload)
	return s.accepted
}

func TestFeishuProviderSkipsRejectedDelivery(t *testing.T) {
	sender := &feishuSenderStub{accepted: false}
	provider := NewFeishu(sender)
	result := provider.Send(Delivery{
		Recipient:    models.Recipient{UserID: 42},
		Notification: models.Notification{Type: models.NotificationTypeAssignment, Title: "Assigned"},
	})
	if result.Sent {
		t.Fatal("provider reported delivery when the sender rejected the notification")
	}
	if provider.Channel() != models.NotificationChannelFeishu {
		t.Fatalf("channel = %q, want %q", provider.Channel(), models.NotificationChannelFeishu)
	}
}

func TestFeishuProviderSendsPayloadWithRoute(t *testing.T) {
	tests := []struct {
		name         string
		notification models.Notification
		wantLink     string
	}{
		{
			name: "mention with message scroll",
			notification: models.Notification{
				Type:                models.NotificationTypeMention,
				Title:               "You were mentioned",
				Body:                null.StringFrom("Please take a look"),
				ConversationUUID:    "conversation-1",
				MessageUUID:         "message-1",
				ConversationSubject: "Login button unresponsive",
				ContactName:         "Alice Chen",
			},
			wantLink: "/inboxes/mentioned/conversation/conversation-1?scrollTo=message-1",
		},
		{
			name: "assignment without message",
			notification: models.Notification{
				Type:             models.NotificationTypeAssignment,
				Title:            "Assigned to you",
				ConversationUUID: "conversation-2",
			},
			wantLink: "/inboxes/assigned/conversation/conversation-2",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sender := &feishuSenderStub{accepted: true}
			result := NewFeishu(sender).Send(Delivery{
				Recipient:    models.Recipient{UserID: 42},
				Notification: tt.notification,
			})
			if !result.Sent {
				t.Fatal("provider did not report delivery")
			}
			if len(sender.payloads) != 1 {
				t.Fatalf("enqueued payloads = %d, want 1", len(sender.payloads))
			}
			got := sender.payloads[0]
			want := FeishuPayload{
				UserID:              42,
				NotificationType:    tt.notification.Type,
				Title:               tt.notification.Title,
				Body:                tt.notification.Body.String,
				LinkURL:             tt.wantLink,
				ConversationSubject: tt.notification.ConversationSubject,
				ContactName:         tt.notification.ContactName,
			}
			if got != want {
				t.Fatalf("payload = %#v, want %#v", got, want)
			}
		})
	}
}
