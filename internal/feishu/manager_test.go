package feishu

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/abhinavxd/libredesk/internal/crypto"
	"github.com/abhinavxd/libredesk/internal/envelope"
	fmodels "github.com/abhinavxd/libredesk/internal/feishu/models"
	notificationchannels "github.com/abhinavxd/libredesk/internal/notification/channels"
	nmodels "github.com/abhinavxd/libredesk/internal/notification/models"
	"github.com/abhinavxd/libredesk/internal/stringutil"
	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/jmoiron/sqlx"
	"github.com/knadh/go-i18n"
	"github.com/zerodha/logf"
)

const managerTestEncryptionKey = "0123456789abcdef0123456789abcdef"

type managerTestSettings struct{}

func (managerTestSettings) GetAppRootURL() (string, error) {
	return "https://desk.example.com", nil
}

func newTestManager(t *testing.T, db *sqlx.DB, maxAttempts int) *Manager {
	t.Helper()
	lo := logf.New(logf.Opts{Writer: io.Discard})
	manager, err := New(Opts{
		DB:            db,
		Lo:            &lo,
		I18n:          testutil.NewI18n(t),
		EncryptionKey: managerTestEncryptionKey,
		Settings:      managerTestSettings{},
		MaxAttempts:   maxAttempts,
		RetryBackoff:  5 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	return manager
}

func insertTestAgent(t *testing.T, db *sqlx.DB, email string) int {
	t.Helper()
	var id int
	if err := db.Get(&id, `
		INSERT INTO users (type, email, first_name, last_name, enabled)
		VALUES ('agent', $1, 'Agent', '', true)
		RETURNING id
	`, email); err != nil {
		t.Fatal(err)
	}
	return id
}

func insertTestFeishuApp(t *testing.T, db *sqlx.DB, baseURL string, enabled bool) int {
	t.Helper()
	encrypted, err := crypto.Encrypt("app-secret", managerTestEncryptionKey)
	if err != nil {
		t.Fatal(err)
	}
	var id int
	if err := db.Get(&id, `
		INSERT INTO feishu_apps (name, app_id, app_secret, base_url, enabled, is_default)
		VALUES ('Feishu', 'cli_test', $1, $2, $3, true)
		RETURNING id
	`, encrypted, baseURL, enabled); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestManagerSaveAppEncryptsSecretAndMasksAPI(t *testing.T) {
	db := testutil.NewDB(t, "feishu_manager_save_app")
	manager := newTestManager(t, db, 2)

	saved, err := manager.SaveApp(fmodels.App{
		Name:      "Feishu",
		AppID:     "cli_saved",
		AppSecret: "plain-secret",
		BaseURL:   defaultBaseURL,
		Enabled:   true,
	})
	if err != nil {
		t.Fatal(err)
	}
	wantMask := strings.Repeat(stringutil.PasswordDummy, 10)
	if !saved.HasSecret || saved.AppSecret != wantMask {
		t.Fatalf("saved app secret = %q, has_secret = %v, want masked", saved.AppSecret, saved.HasSecret)
	}
	if saved.RedirectURI != "https://desk.example.com/api/v1/feishu/oauth/callback" {
		t.Fatalf("redirect URI = %q", saved.RedirectURI)
	}

	var storedSecret string
	if err := db.Get(&storedSecret, `SELECT app_secret FROM feishu_apps WHERE id = $1`, saved.ID); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(storedSecret, crypto.EncryptedPrefix) || strings.Contains(storedSecret, "plain-secret") {
		t.Fatalf("stored secret is not encrypted: %q", storedSecret)
	}
	decrypted, err := crypto.Decrypt(storedSecret, managerTestEncryptionKey)
	if err != nil || decrypted != "plain-secret" {
		t.Fatalf("decrypted secret = %q, err = %v", decrypted, err)
	}

	adminApp, err := manager.GetAdminApp()
	if err != nil {
		t.Fatal(err)
	}
	if adminApp.AppSecret != wantMask || !adminApp.HasSecret {
		t.Fatalf("admin app secret = %q, has_secret = %v", adminApp.AppSecret, adminApp.HasSecret)
	}

	internalApp, found, err := manager.GetApp(saved.ID)
	if err != nil || !found {
		t.Fatalf("GetApp found=%v err=%v", found, err)
	}
	if internalApp.AppSecret != "plain-secret" {
		t.Fatalf("internal app secret = %q", internalApp.AppSecret)
	}

	updated, err := manager.SaveApp(fmodels.App{
		Name:      "Feishu Updated",
		AppID:     "cli_saved",
		AppSecret: wantMask,
		BaseURL:   larkBaseURL,
		Enabled:   false,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.AppSecret != wantMask || updated.BaseURL != larkBaseURL || updated.Enabled {
		t.Fatalf("updated app = %#v", updated)
	}
	if err := db.Get(&storedSecret, `SELECT app_secret FROM feishu_apps WHERE id = $1`, saved.ID); err != nil {
		t.Fatal(err)
	}
	decrypted, err = crypto.Decrypt(storedSecret, managerTestEncryptionKey)
	if err != nil || decrypted != "plain-secret" {
		t.Fatalf("masked update replaced the stored secret: %q, err = %v", decrypted, err)
	}

	if _, err := manager.SaveApp(fmodels.App{AppID: "cli_bad_url", AppSecret: "secret", BaseURL: "https://evil.example.com"}); err == nil {
		t.Fatal("SaveApp accepted a non-Feishu base URL")
	}
	if _, err := manager.SaveApp(fmodels.App{AppSecret: "secret", BaseURL: defaultBaseURL}); err == nil {
		t.Fatal("SaveApp accepted an empty app ID")
	}
}

func TestManagerSaveAppRejectsMaskWithoutStoredSecret(t *testing.T) {
	db := testutil.NewDB(t, "feishu_manager_mask_only")
	manager := newTestManager(t, db, 2)
	_, err := manager.SaveApp(fmodels.App{
		AppID:     "cli_mask",
		AppSecret: strings.Repeat(stringutil.PasswordDummy, 10),
		BaseURL:   defaultBaseURL,
	})
	if err == nil {
		t.Fatal("SaveApp accepted a masked secret without a stored secret")
	}
	var count int
	if err := db.Get(&count, `SELECT COUNT(*) FROM feishu_apps`); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("apps created = %d, want 0", count)
	}
}

func TestManagerDecryptFailureClearsHasSecret(t *testing.T) {
	db := testutil.NewDB(t, "feishu_manager_bad_secret")
	manager := newTestManager(t, db, 2)
	if _, err := db.Exec(`
		INSERT INTO feishu_apps (name, app_id, app_secret, base_url, enabled, is_default)
		VALUES ('Feishu', 'cli_corrupt', 'enc:invalid', $1, true, true)
	`, defaultBaseURL); err != nil {
		t.Fatal(err)
	}
	adminApp, err := manager.GetAdminApp()
	if err != nil {
		t.Fatal(err)
	}
	if adminApp.HasSecret || adminApp.AppSecret != "" {
		t.Fatalf("corrupt secret app = %#v, want has_secret=false and empty secret", adminApp)
	}
}

func TestManagerEnabledAppCache(t *testing.T) {
	db := testutil.NewDB(t, "feishu_manager_enabled_cache")
	manager := newTestManager(t, db, 2)
	fake := newFakeFeishuServer(t, nil)

	if _, enabled, err := manager.EnabledApp(); err != nil || enabled {
		t.Fatalf("EnabledApp before save = enabled %v, err %v", enabled, err)
	}
	insertTestFeishuApp(t, db, fake.server.URL, true)
	if _, enabled, err := manager.EnabledApp(); err != nil || enabled {
		t.Fatalf("negative cache was not used: enabled=%v err=%v", enabled, err)
	}

	manager.enabledCache.mu.Lock()
	manager.enabledCache.expiresAt = time.Now().Add(-time.Second)
	manager.enabledCache.mu.Unlock()
	if _, enabled, err := manager.EnabledApp(); err != nil || !enabled {
		t.Fatalf("EnabledApp after cache expiry = enabled %v, err %v", enabled, err)
	}

	if _, err := db.Exec(`UPDATE feishu_apps SET enabled = false`); err != nil {
		t.Fatal(err)
	}
	if _, enabled, err := manager.EnabledApp(); err != nil || !enabled {
		t.Fatalf("cached enabled app was not reused: enabled=%v err=%v", enabled, err)
	}
	manager.enabledCache.mu.Lock()
	manager.enabledCache.expiresAt = time.Now().Add(-time.Second)
	manager.enabledCache.mu.Unlock()
	if _, enabled, err := manager.EnabledApp(); err != nil || enabled {
		t.Fatalf("EnabledApp after disabling and expiry = enabled %v, err %v", enabled, err)
	}

	if _, err := manager.SaveApp(fmodels.App{
		AppID: "cli_cache_invalidate", AppSecret: "secret", BaseURL: defaultBaseURL, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	if _, enabled, err := manager.EnabledApp(); err != nil || !enabled {
		t.Fatalf("SaveApp did not invalidate negative cache: enabled=%v err=%v", enabled, err)
	}
}

func TestManagerBuildCardLocalizesButton(t *testing.T) {
	zhI18n, err := i18n.NewFromFile(filepath.Join("..", "..", "i18n", "zh-CN.json"))
	if err != nil {
		t.Fatal(err)
	}
	item := fmodels.QueueItem{
		Title:            "Assigned",
		Body:             "Body",
		LinkURL:          "https://desk.example.com/inboxes/assigned/conversation/1",
		NotificationType: nmodels.NotificationTypeAssignment,
	}
	tests := []struct {
		name   string
		i18n   *i18n.I18n
		button string
	}{
		{name: "english", i18n: testutil.NewI18n(t), button: "Open conversation"},
		{name: "chinese", i18n: zhI18n, button: "打开会话"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			card := (&Manager{i18n: tt.i18n}).buildCard(item)
			action := card.Elements[1].(map[string]any)
			button := action["actions"].([]any)[0].(map[string]any)
			if got := button["text"].(map[string]any)["content"]; got != tt.button {
				t.Fatalf("button text = %v, want %q", got, tt.button)
			}
		})
	}
}

func TestManagerNotificationBodyLabelsCustomerReply(t *testing.T) {
	manager := &Manager{i18n: testutil.NewI18n(t)}
	body := manager.notificationBody(notificationchannels.FeishuPayload{
		NotificationType:    nmodels.NotificationTypeNewReply,
		Title:               "New reply on #215",
		Body:                "Please help",
		ConversationSubject: "Login button unresponsive",
		ContactName:         "Alice Chen",
	})
	want := "**Ticket title**\nLogin button unresponsive\n\n**Customer**\nAlice Chen\n\n---\n\n**Customer reply**\nPlease help"
	if body != want {
		t.Fatalf("body = %q, want %q", body, want)
	}
}

func TestManagerBindingLifecycle(t *testing.T) {
	db := testutil.NewDB(t, "feishu_manager_bindings")
	manager := newTestManager(t, db, 2)
	app, err := manager.SaveApp(fmodels.App{
		AppID:     "cli_bind",
		AppSecret: "secret",
		BaseURL:   defaultBaseURL,
		Enabled:   true,
	})
	if err != nil {
		t.Fatal(err)
	}
	user1 := insertTestAgent(t, db, "agent1@example.com")
	user2 := insertTestAgent(t, db, "agent2@example.com")

	first, err := manager.UpsertBinding(user1, app.ID, UserInfo{
		OpenID:    "ou_1",
		UnionID:   "on_1",
		UserID:    "u_1",
		TenantKey: "tenant",
		Name:      "Alice",
		AvatarURL: "https://avatar.example.com/alice.png",
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.DisplayName != "Alice" || first.OpenID != "ou_1" {
		t.Fatalf("binding = %#v", first)
	}

	updated, err := manager.UpsertBinding(user1, app.ID, UserInfo{OpenID: "ou_1", Name: "Alice Updated"})
	if err != nil {
		t.Fatal(err)
	}
	if updated.ID != first.ID || updated.DisplayName != "Alice Updated" {
		t.Fatalf("updated binding = %#v, first = %#v", updated, first)
	}
	var count int
	if err := db.Get(&count, `SELECT COUNT(*) FROM feishu_user_bindings WHERE user_id = $1`, user1); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("bindings for user = %d, want 1", count)
	}

	if _, err := manager.UpsertBinding(user2, app.ID, UserInfo{OpenID: "ou_1", Name: "Bob"}); err == nil {
		t.Fatal("second agent bound the same open_id")
	} else {
		var envErr envelope.Error
		if !errors.As(err, &envErr) || envErr.ErrorType != envelope.ConflictError {
			t.Fatalf("conflict error = %#v, want ConflictError", err)
		}
	}

	binding, found, err := manager.BindingForUser(user1)
	if err != nil || !found || binding.DisplayName != "Alice Updated" {
		t.Fatalf("BindingForUser found=%v binding=%#v err=%v", found, binding, err)
	}
	status, err := manager.BindingStatus(user1)
	if err != nil {
		t.Fatal(err)
	}
	if !status.Configured || !status.Bound || !status.FeishuEnabled || status.Binding == nil || status.Binding.DisplayName != "Alice Updated" {
		t.Fatalf("binding status = %#v", status)
	}

	if err := manager.DeleteBinding(user1); err != nil {
		t.Fatal(err)
	}
	if _, found, err := manager.BindingForUser(user1); err != nil || found {
		t.Fatalf("binding survived delete: found=%v err=%v", found, err)
	}
	status, err = manager.BindingStatus(user1)
	if err != nil || status.Bound {
		t.Fatalf("binding status after delete = %#v, err=%v", status, err)
	}
}

type fakeMessageRequest struct {
	ReceiveID string
	MsgType   string
	Content   string
	UUID      string
	Auth      string
}

type fakeFeishuServer struct {
	server *httptest.Server
	mu     sync.Mutex
	calls  []fakeMessageRequest

	messageHandler func(call int, w http.ResponseWriter)
}

func newFakeFeishuServer(t *testing.T, messageHandler func(call int, w http.ResponseWriter)) *fakeFeishuServer {
	t.Helper()
	f := &fakeFeishuServer{messageHandler: messageHandler}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/open-apis/auth/v3/tenant_access_token/internal":
			writeJSON(w, http.StatusOK, map[string]any{
				"code":                0,
				"msg":                 "ok",
				"tenant_access_token": "tenant-token",
				"expire":              7200,
			})
		case "/open-apis/im/v1/messages":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decoding message body: %v", err)
			}
			f.mu.Lock()
			f.calls = append(f.calls, fakeMessageRequest{
				ReceiveID: body["receive_id"].(string),
				MsgType:   body["msg_type"].(string),
				Content:   body["content"].(string),
				UUID:      body["uuid"].(string),
				Auth:      r.Header.Get("Authorization"),
			})
			call := len(f.calls)
			f.mu.Unlock()
			if f.messageHandler != nil {
				f.messageHandler(call, w)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"code": 0, "msg": "ok"})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeFeishuServer) messageCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

func (f *fakeFeishuServer) call(index int) fakeMessageRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[index]
}

func TestManagerQueueDeliversAndDeletes(t *testing.T) {
	db := testutil.NewDB(t, "feishu_manager_delivery")
	manager := newTestManager(t, db, 2)
	fake := newFakeFeishuServer(t, nil)
	appID := insertTestFeishuApp(t, db, fake.server.URL, true)
	userID := insertTestAgent(t, db, "deliver@example.com")
	if _, err := manager.UpsertBinding(userID, appID, UserInfo{OpenID: "ou_deliver", Name: "Deliver"}); err != nil {
		t.Fatal(err)
	}

	if !manager.Enqueue(notificationchannels.FeishuPayload{
		UserID:              userID,
		NotificationType:    nmodels.NotificationTypeMention,
		Title:               "You were mentioned",
		Body:                "Please take a look",
		LinkURL:             "/inboxes/mentioned/conversation/conv-1?scrollTo=msg-1",
		ConversationSubject: "Login button unresponsive",
		ContactName:         "Alice Chen",
	}) {
		t.Fatal("Enqueue rejected a bound user")
	}

	var linkURL string
	var queueID int64
	if err := db.Get(&queueID, `SELECT id FROM feishu_notification_queue WHERE user_id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&linkURL, `SELECT link_url FROM feishu_notification_queue WHERE id = $1`, queueID); err != nil {
		t.Fatal(err)
	}
	if linkURL != "https://desk.example.com/inboxes/mentioned/conversation/conv-1?scrollTo=msg-1" {
		t.Fatalf("queued link_url = %q", linkURL)
	}

	if processed := manager.processDue(context.Background()); processed != 1 {
		t.Fatalf("processed = %d, want 1", processed)
	}
	if fake.messageCalls() != 1 {
		t.Fatalf("message calls = %d, want 1", fake.messageCalls())
	}
	got := fake.call(0)
	if got.ReceiveID != "ou_deliver" || got.MsgType != "interactive" || got.UUID != "libredesk-"+strconv.FormatInt(queueID, 10) {
		t.Fatalf("message request = %#v", got)
	}
	if got.Auth != "Bearer tenant-token" {
		t.Fatalf("authorization = %q", got.Auth)
	}
	var card Card
	if err := json.Unmarshal([]byte(got.Content), &card); err != nil {
		t.Fatalf("card content: %v", err)
	}
	if card.Header.Title.Content != "You were mentioned" {
		t.Fatalf("card title = %q", card.Header.Title.Content)
	}
	body := card.Elements[0].(map[string]any)["text"].(map[string]any)["content"]
	wantBody := "**Ticket title**\nLogin button unresponsive\n\n**Customer**\nAlice Chen\n\nPlease take a look"
	if body != wantBody {
		t.Fatalf("card body = %q, want %q", body, wantBody)
	}
	action := card.Elements[1].(map[string]any)["actions"].([]any)[0].(map[string]any)
	if action["url"] != linkURL {
		t.Fatalf("card link = %v, want %q", action["url"], linkURL)
	}

	var remaining int
	if err := db.Get(&remaining, `SELECT COUNT(*) FROM feishu_notification_queue`); err != nil {
		t.Fatal(err)
	}
	if remaining != 0 {
		t.Fatalf("queue rows remaining = %d, want 0", remaining)
	}
}

func TestManagerQueueRetriesTransientAndFailsPermanent(t *testing.T) {
	t.Run("transient error retries then delivers", func(t *testing.T) {
		db := testutil.NewDB(t, "feishu_manager_retry")
		manager := newTestManager(t, db, 2)
		fake := newFakeFeishuServer(t, func(call int, w http.ResponseWriter) {
			if call == 1 {
				writeJSON(w, http.StatusInternalServerError, map[string]any{"msg": "try again"})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"code": 0, "msg": "ok"})
		})
		appID := insertTestFeishuApp(t, db, fake.server.URL, true)
		userID := insertTestAgent(t, db, "retry@example.com")
		if _, err := manager.UpsertBinding(userID, appID, UserInfo{OpenID: "ou_retry"}); err != nil {
			t.Fatal(err)
		}
		if !manager.Enqueue(notificationchannels.FeishuPayload{
			UserID: userID, NotificationType: nmodels.NotificationTypeAssignment, Title: "Assigned",
		}) {
			t.Fatal("Enqueue rejected a bound user")
		}

		if processed := manager.processDue(context.Background()); processed != 1 {
			t.Fatalf("first processed = %d, want 1", processed)
		}
		var row struct {
			Attempts  int       `db:"attempts"`
			LastError string    `db:"last_error"`
			SendAt    time.Time `db:"send_at"`
		}
		if err := db.Get(&row, `SELECT attempts, last_error, send_at FROM feishu_notification_queue`); err != nil {
			t.Fatal(err)
		}
		if row.Attempts != 1 || row.LastError == "" || !row.SendAt.After(time.Now()) {
			t.Fatalf("retry row = %#v", row)
		}
		if processed := manager.processDue(context.Background()); processed != 0 {
			t.Fatalf("processed before retry due = %d, want 0", processed)
		}

		if _, err := db.Exec(`UPDATE feishu_notification_queue SET send_at = NOW()`); err != nil {
			t.Fatal(err)
		}
		if processed := manager.processDue(context.Background()); processed != 1 {
			t.Fatalf("second processed = %d, want 1", processed)
		}
		var remaining int
		if err := db.Get(&remaining, `SELECT COUNT(*) FROM feishu_notification_queue`); err != nil {
			t.Fatal(err)
		}
		if remaining != 0 {
			t.Fatalf("queue rows remaining = %d, want 0", remaining)
		}
		if fake.messageCalls() != 2 {
			t.Fatalf("message calls = %d, want 2", fake.messageCalls())
		}
	})

	t.Run("permanent error marks failed and cleanup removes old rows", func(t *testing.T) {
		db := testutil.NewDB(t, "feishu_manager_permanent")
		manager := newTestManager(t, db, 2)
		fake := newFakeFeishuServer(t, func(call int, w http.ResponseWriter) {
			writeJSON(w, http.StatusOK, map[string]any{"code": 230001, "msg": "invalid receive_id"})
		})
		appID := insertTestFeishuApp(t, db, fake.server.URL, true)
		userID := insertTestAgent(t, db, "permanent@example.com")
		if _, err := manager.UpsertBinding(userID, appID, UserInfo{OpenID: "ou_invalid"}); err != nil {
			t.Fatal(err)
		}
		if !manager.Enqueue(notificationchannels.FeishuPayload{
			UserID: userID, NotificationType: nmodels.NotificationTypeAssignment, Title: "Assigned",
		}) {
			t.Fatal("Enqueue rejected a bound user")
		}

		if processed := manager.processDue(context.Background()); processed != 1 {
			t.Fatalf("processed = %d, want 1", processed)
		}
		var row struct {
			Attempts  int    `db:"attempts"`
			LastError string `db:"last_error"`
		}
		if err := db.Get(&row, `SELECT attempts, last_error FROM feishu_notification_queue`); err != nil {
			t.Fatal(err)
		}
		if row.Attempts != 2 || !strings.Contains(row.LastError, "230001") {
			t.Fatalf("failed row = %#v", row)
		}
		if fake.messageCalls() != 1 {
			t.Fatalf("message calls = %d, want 1", fake.messageCalls())
		}
		if processed := manager.processDue(context.Background()); processed != 0 {
			t.Fatalf("failed row was claimed again: processed = %d", processed)
		}

		if _, err := db.Exec(`UPDATE feishu_notification_queue SET created_at = NOW() - INTERVAL '31 days'`); err != nil {
			t.Fatal(err)
		}
		if err := manager.cleanup(context.Background()); err != nil {
			t.Fatal(err)
		}
		var remaining int
		if err := db.Get(&remaining, `SELECT COUNT(*) FROM feishu_notification_queue`); err != nil {
			t.Fatal(err)
		}
		if remaining != 0 {
			t.Fatalf("cleanup left %d rows", remaining)
		}
	})
}

func TestManagerQueueDiscardsWhenUnboundOrDisabled(t *testing.T) {
	t.Run("unbound after enqueue", func(t *testing.T) {
		db := testutil.NewDB(t, "feishu_manager_unbound")
		manager := newTestManager(t, db, 2)
		fake := newFakeFeishuServer(t, nil)
		appID := insertTestFeishuApp(t, db, fake.server.URL, true)
		userID := insertTestAgent(t, db, "unbound@example.com")
		if _, err := manager.UpsertBinding(userID, appID, UserInfo{OpenID: "ou_unbound"}); err != nil {
			t.Fatal(err)
		}
		if !manager.Enqueue(notificationchannels.FeishuPayload{
			UserID: userID, NotificationType: nmodels.NotificationTypeAssignment, Title: "Assigned",
		}) {
			t.Fatal("Enqueue rejected a bound user")
		}
		if _, err := db.Exec(`DELETE FROM feishu_user_bindings WHERE user_id = $1`, userID); err != nil {
			t.Fatal(err)
		}
		if processed := manager.processDue(context.Background()); processed != 1 {
			t.Fatalf("processed = %d, want 1", processed)
		}
		var remaining int
		if err := db.Get(&remaining, `SELECT COUNT(*) FROM feishu_notification_queue`); err != nil {
			t.Fatal(err)
		}
		if remaining != 0 || fake.messageCalls() != 0 {
			t.Fatalf("remaining = %d, message calls = %d; want 0, 0", remaining, fake.messageCalls())
		}
	})

	t.Run("disabled after enqueue", func(t *testing.T) {
		db := testutil.NewDB(t, "feishu_manager_disabled")
		manager := newTestManager(t, db, 2)
		fake := newFakeFeishuServer(t, nil)
		appID := insertTestFeishuApp(t, db, fake.server.URL, true)
		userID := insertTestAgent(t, db, "disabled@example.com")
		if _, err := manager.UpsertBinding(userID, appID, UserInfo{OpenID: "ou_disabled"}); err != nil {
			t.Fatal(err)
		}
		if !manager.Enqueue(notificationchannels.FeishuPayload{
			UserID: userID, NotificationType: nmodels.NotificationTypeAssignment, Title: "Assigned",
		}) {
			t.Fatal("Enqueue rejected a bound user")
		}
		if _, err := db.Exec(`UPDATE feishu_apps SET enabled = false WHERE id = $1`, appID); err != nil {
			t.Fatal(err)
		}
		if processed := manager.processDue(context.Background()); processed != 1 {
			t.Fatalf("processed = %d, want 1", processed)
		}
		var remaining int
		if err := db.Get(&remaining, `SELECT COUNT(*) FROM feishu_notification_queue`); err != nil {
			t.Fatal(err)
		}
		if remaining != 0 || fake.messageCalls() != 0 {
			t.Fatalf("remaining = %d, message calls = %d; want 0, 0", remaining, fake.messageCalls())
		}
	})

	t.Run("enqueue skips unbound user and disabled app", func(t *testing.T) {
		db := testutil.NewDB(t, "feishu_manager_enqueue_skip")
		manager := newTestManager(t, db, 2)
		fake := newFakeFeishuServer(t, nil)
		appID := insertTestFeishuApp(t, db, fake.server.URL, true)
		userID := insertTestAgent(t, db, "skip@example.com")
		if manager.Enqueue(notificationchannels.FeishuPayload{
			UserID: userID, NotificationType: nmodels.NotificationTypeAssignment, Title: "Assigned",
		}) {
			t.Fatal("Enqueue accepted an unbound user")
		}
		if _, err := manager.UpsertBinding(userID, appID, UserInfo{OpenID: "ou_skip"}); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`UPDATE feishu_apps SET enabled = false WHERE id = $1`, appID); err != nil {
			t.Fatal(err)
		}
		manager.invalidateEnabledAppCache()
		if manager.Enqueue(notificationchannels.FeishuPayload{
			UserID: userID, NotificationType: nmodels.NotificationTypeAssignment, Title: "Assigned",
		}) {
			t.Fatal("Enqueue accepted a disabled app")
		}
		var count int
		if err := db.Get(&count, `SELECT COUNT(*) FROM feishu_notification_queue`); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatalf("queue rows = %d, want 0", count)
		}
	})
}

func TestManagerDeleteBindingClearsPendingQueue(t *testing.T) {
	db := testutil.NewDB(t, "feishu_manager_unbind_clears_queue")
	manager := newTestManager(t, db, 2)
	fake := newFakeFeishuServer(t, nil)
	appID := insertTestFeishuApp(t, db, fake.server.URL, true)
	userID := insertTestAgent(t, db, "rebind@example.com")
	if _, err := manager.UpsertBinding(userID, appID, UserInfo{OpenID: "ou_old"}); err != nil {
		t.Fatal(err)
	}
	if !manager.Enqueue(notificationchannels.FeishuPayload{
		UserID: userID, NotificationType: nmodels.NotificationTypeAssignment, Title: "Assigned",
	}) {
		t.Fatal("Enqueue rejected a bound user")
	}
	if err := manager.DeleteBinding(userID); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.Get(&count, `SELECT COUNT(*) FROM feishu_notification_queue WHERE user_id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("pending queue rows after unbind = %d, want 0", count)
	}
	if _, err := manager.UpsertBinding(userID, appID, UserInfo{OpenID: "ou_new"}); err != nil {
		t.Fatal(err)
	}
	if processed := manager.processDue(context.Background()); processed != 0 {
		t.Fatalf("processed = %d, want 0", processed)
	}
	if fake.messageCalls() != 0 {
		t.Fatalf("message calls = %d, want 0", fake.messageCalls())
	}
}

func TestManagerContextCancellationLeavesQueueUnchanged(t *testing.T) {
	db := testutil.NewDB(t, "feishu_manager_cancel")
	manager := newTestManager(t, db, 1)
	fake := newFakeFeishuServer(t, nil)
	appID := insertTestFeishuApp(t, db, fake.server.URL, true)
	userID := insertTestAgent(t, db, "cancel@example.com")
	if _, err := manager.UpsertBinding(userID, appID, UserInfo{OpenID: "ou_cancel"}); err != nil {
		t.Fatal(err)
	}
	if !manager.Enqueue(notificationchannels.FeishuPayload{
		UserID: userID, NotificationType: nmodels.NotificationTypeAssignment, Title: "Assigned",
	}) {
		t.Fatal("Enqueue rejected a bound user")
	}

	var items []fmodels.QueueItem
	if err := manager.q.ClaimDue.Select(&items, queueBatch, manager.maxAttempts, time.Now().Add(queueLease)); err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("claimed items = %d, want 1", len(items))
	}
	var before struct {
		Attempts  int       `db:"attempts"`
		LastError string    `db:"last_error"`
		SendAt    time.Time `db:"send_at"`
	}
	if err := db.Get(&before, `SELECT attempts, last_error, send_at FROM feishu_notification_queue WHERE id = $1`, items[0].ID); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	manager.processItem(ctx, items[0])

	var after struct {
		Attempts  int       `db:"attempts"`
		LastError string    `db:"last_error"`
		SendAt    time.Time `db:"send_at"`
	}
	if err := db.Get(&after, `SELECT attempts, last_error, send_at FROM feishu_notification_queue WHERE id = $1`, items[0].ID); err != nil {
		t.Fatal(err)
	}
	if after.Attempts != before.Attempts || after.LastError != before.LastError || !after.SendAt.Equal(before.SendAt) {
		t.Fatalf("queue row changed after cancellation: before=%#v after=%#v", before, after)
	}
	if fake.messageCalls() != 0 {
		t.Fatalf("message calls = %d, want 0", fake.messageCalls())
	}
}

func TestManagerTestConnection(t *testing.T) {
	db := testutil.NewDB(t, "feishu_manager_test_connection")
	manager := newTestManager(t, db, 2)
	var tokenCode atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/open-apis/auth/v3/tenant_access_token/internal" {
			http.NotFound(w, r)
			return
		}
		if tokenCode.Load() != 0 {
			writeJSON(w, http.StatusOK, map[string]any{"code": tokenCode.Load(), "msg": "invalid app secret"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"code":                0,
			"msg":                 "ok",
			"tenant_access_token": "tenant-token",
			"expire":              7200,
		})
	}))
	defer server.Close()
	insertTestFeishuApp(t, db, server.URL, true)

	if err := manager.TestConnection(context.Background(), fmodels.App{}); err != nil {
		t.Fatalf("TestConnection failed for valid credentials: %v", err)
	}
	tokenCode.Store(10003)
	if err := manager.TestConnection(context.Background(), fmodels.App{}); err == nil {
		t.Fatal("TestConnection succeeded for invalid credentials")
	}
	if err := manager.TestConnection(context.Background(), fmodels.App{BaseURL: "https://evil.example.com"}); err == nil {
		t.Fatal("TestConnection accepted a non-Feishu base URL")
	}
}
