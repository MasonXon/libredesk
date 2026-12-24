package aiagent

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/abhinavxd/libredesk/internal/aiagent/models"
	"github.com/abhinavxd/libredesk/internal/conversation"
	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/inbox"
	"github.com/abhinavxd/libredesk/internal/media"
	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/abhinavxd/libredesk/internal/user"
	"github.com/abhinavxd/libredesk/internal/webhook"
	"github.com/abhinavxd/libredesk/internal/ws"
	"github.com/zerodha/logf"
)

func TestPostReplyRedactsSuggestedReplies(t *testing.T) {
	db := testutil.NewDB(t, "aiagent_post_reply_redaction")
	lo := logf.New(logf.Opts{Level: logf.FatalLevel})
	lang := testutil.NewI18n(t)
	inboxManager, err := inbox.New(&lo, db, lang, "secret")
	if err != nil {
		t.Fatal(err)
	}
	userManager, err := user.New(lang, user.Opts{DB: db, Lo: &lo})
	if err != nil {
		t.Fatal(err)
	}
	mediaManager, err := media.New(media.Opts{DB: db, Lo: &lo, I18n: lang})
	if err != nil {
		t.Fatal(err)
	}
	webhookManager, err := webhook.New(webhook.Opts{DB: db, Lo: &lo, I18n: lang, QueueSize: 1, Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	convo, err := conversation.New(
		ws.NewHub(&lo, nil), lang,
		nil, nil, nil,
		inboxManager, userManager, nil, mediaManager,
		nil, nil, nil, nil,
		webhookManager, nil,
		conversation.Opts{DB: db, Lo: &lo},
	)
	if err != nil {
		t.Fatal(err)
	}

	var contactID, assistantUserID, inboxID int
	if err := db.Get(&contactID, `INSERT INTO users (type, first_name, last_name) VALUES ('contact', 'Customer', '') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&assistantUserID, `INSERT INTO users (type, email, first_name, last_name) VALUES ('ai_assistant', 'assistant@example.com', 'Assistant', '') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&inboxID, `INSERT INTO inboxes (channel, name, "from") VALUES ('livechat', 'Support', '') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	var conv cmodels.Conversation
	if err := db.Get(&conv, `INSERT INTO conversations (contact_id, inbox_id, status_id)
		VALUES ($1, $2, (SELECT id FROM conversation_statuses WHERE category = 'open' LIMIT 1))
		RETURNING id, uuid`, contactID, inboxID); err != nil {
		t.Fatal(err)
	}
	conv.ContactID = contactID
	conv.InboxID = inboxID
	conv.InboxChannel = inbox.ChannelLiveChat

	manager := &Manager{convo: convo, lo: &lo}
	assistant := models.Assistant{ID: 1, UserID: assistantUserID}
	meta := map[string]any{
		"suggested_replies": []string{"Email alice@example.com", "Call 13800138000"},
	}
	if err := manager.postReply(conv, assistant, "Contact alice@example.com", meta); err != nil {
		t.Fatalf("postReply: %v", err)
	}

	var stored struct {
		Content string          `db:"content"`
		Meta    json.RawMessage `db:"meta"`
	}
	if err := db.Get(&stored, `SELECT content, meta FROM conversation_messages WHERE conversation_id = $1 ORDER BY id DESC LIMIT 1`, conv.ID); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored.Content, "alice@example.com") || !strings.Contains(stored.Content, "[邮箱已脱敏]") {
		t.Fatalf("stored content = %q, want redacted email", stored.Content)
	}
	var got map[string]any
	if err := json.Unmarshal(stored.Meta, &got); err != nil {
		t.Fatalf("invalid stored meta: %v", err)
	}
	want := []any{"Email [邮箱已脱敏]", "Call [电话已脱敏]"}
	if !reflect.DeepEqual(got["suggested_replies"], want) {
		t.Fatalf("suggested_replies = %#v, want %#v", got["suggested_replies"], want)
	}
}
