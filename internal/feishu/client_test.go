package feishu

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	fmodels "github.com/abhinavxd/libredesk/internal/feishu/models"
	nmodels "github.com/abhinavxd/libredesk/internal/notification/models"
	"github.com/zerodha/logf"
)

func newTestClient(t *testing.T) *Client {
	t.Helper()
	lo := logf.New(logf.Opts{Writer: io.Discard})
	return NewClient(&lo, nil, 2*time.Second)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func TestClientTenantTokenCacheAndRefresh(t *testing.T) {
	var tokenCalls atomic.Int32
	var mu sync.Mutex
	var authHeaders []string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/open-apis/auth/v3/tenant_access_token/internal":
			call := tokenCalls.Add(1)
			writeJSON(w, http.StatusOK, map[string]any{
				"code":                0,
				"msg":                 "ok",
				"tenant_access_token": fmt.Sprintf("token-%d", call),
				"expire":              7200,
			})
		case "/open-apis/im/v1/messages":
			mu.Lock()
			authHeaders = append(authHeaders, r.Header.Get("Authorization"))
			mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"code": 0, "msg": "ok"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := newTestClient(t)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	client.now = func() time.Time { return now }
	app := fmodels.App{AppID: "cli_cache", AppSecret: "secret", BaseURL: server.URL}
	card := BuildCard("Title", "Body", "https://app.example.com/inboxes/assigned/conversation/1", "Open conversation", nmodels.NotificationTypeAssignment)

	if err := client.SendCard(context.Background(), app, "ou_1", card, "libredesk-1"); err != nil {
		t.Fatal(err)
	}
	if err := client.SendCard(context.Background(), app, "ou_1", card, "libredesk-2"); err != nil {
		t.Fatal(err)
	}
	if got := tokenCalls.Load(); got != 1 {
		t.Fatalf("token endpoint calls = %d, want 1", got)
	}

	now = now.Add(6901 * time.Second)
	if err := client.SendCard(context.Background(), app, "ou_1", card, "libredesk-3"); err != nil {
		t.Fatal(err)
	}
	if got := tokenCalls.Load(); got != 2 {
		t.Fatalf("token endpoint calls after expiry = %d, want 2", got)
	}

	mu.Lock()
	defer mu.Unlock()
	want := []string{"Bearer token-1", "Bearer token-1", "Bearer token-2"}
	if len(authHeaders) != len(want) {
		t.Fatalf("authorization headers = %v, want %v", authHeaders, want)
	}
	for i := range want {
		if authHeaders[i] != want[i] {
			t.Fatalf("authorization header %d = %q, want %q", i, authHeaders[i], want[i])
		}
	}
}

func TestClientRetriesOnceOnInvalidTenantToken(t *testing.T) {
	var tokenCalls atomic.Int32
	var messageCalls atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/open-apis/auth/v3/tenant_access_token/internal":
			call := tokenCalls.Add(1)
			writeJSON(w, http.StatusOK, map[string]any{
				"code":                0,
				"msg":                 "ok",
				"tenant_access_token": fmt.Sprintf("token-%d", call),
				"expire":              7200,
			})
		case "/open-apis/im/v1/messages":
			call := messageCalls.Add(1)
			if call == 1 {
				if got := r.Header.Get("Authorization"); got != "Bearer token-1" {
					t.Errorf("first authorization header = %q, want Bearer token-1", got)
				}
				writeJSON(w, http.StatusOK, map[string]any{"code": 99991663, "msg": "tenant access token invalid"})
				return
			}
			if got := r.Header.Get("Authorization"); got != "Bearer token-2" {
				t.Errorf("second authorization header = %q, want Bearer token-2", got)
			}
			writeJSON(w, http.StatusOK, map[string]any{"code": 0, "msg": "ok"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := newTestClient(t)
	app := fmodels.App{AppID: "cli_retry", AppSecret: "secret", BaseURL: server.URL}
	card := BuildCard("Title", "Body", "", "Open conversation", nmodels.NotificationTypeMention)
	if err := client.SendCard(context.Background(), app, "ou_1", card, "libredesk-2"); err != nil {
		t.Fatal(err)
	}
	if got := tokenCalls.Load(); got != 2 {
		t.Fatalf("token endpoint calls = %d, want 2", got)
	}
	if got := messageCalls.Load(); got != 2 {
		t.Fatalf("message endpoint calls = %d, want 2", got)
	}
}

func TestClientSendCardRequestShape(t *testing.T) {
	var gotMethod string
	var gotPath string
	var gotQuery url.Values
	var gotAuth string
	var gotContentType string
	var gotBody map[string]any

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/open-apis/auth/v3/tenant_access_token/internal":
			writeJSON(w, http.StatusOK, map[string]any{
				"code":                0,
				"msg":                 "ok",
				"tenant_access_token": "tenant-token",
				"expire":              7200,
			})
		case "/open-apis/im/v1/messages":
			gotMethod = r.Method
			gotPath = r.URL.Path
			gotQuery = r.URL.Query()
			gotAuth = r.Header.Get("Authorization")
			gotContentType = r.Header.Get("Content-Type")
			if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
				t.Errorf("decoding request body: %v", err)
			}
			writeJSON(w, http.StatusOK, map[string]any{"code": 0, "msg": "ok"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := newTestClient(t)
	app := fmodels.App{AppID: "cli_shape", AppSecret: "secret", BaseURL: server.URL}
	link := "https://app.example.com/inboxes/assigned/conversation/conv-1?scrollTo=msg-1"
	card := BuildCard("Conversation assigned", "A customer replied", link, "Open conversation", nmodels.NotificationTypeAssignment)
	if err := client.SendCard(context.Background(), app, "ou_123", card, "libredesk-77"); err != nil {
		t.Fatal(err)
	}

	if gotMethod != http.MethodPost {
		t.Fatalf("method = %q, want POST", gotMethod)
	}
	if gotPath != "/open-apis/im/v1/messages" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotQuery.Get("receive_id_type") != "open_id" {
		t.Fatalf("receive_id_type = %q, want open_id", gotQuery.Get("receive_id_type"))
	}
	if gotAuth != "Bearer tenant-token" {
		t.Fatalf("authorization = %q", gotAuth)
	}
	if !strings.HasPrefix(gotContentType, "application/json") {
		t.Fatalf("content type = %q, want application/json", gotContentType)
	}
	if gotBody["receive_id"] != "ou_123" {
		t.Fatalf("receive_id = %v", gotBody["receive_id"])
	}
	if gotBody["msg_type"] != "interactive" {
		t.Fatalf("msg_type = %v", gotBody["msg_type"])
	}
	if gotBody["uuid"] != "libredesk-77" {
		t.Fatalf("uuid = %v", gotBody["uuid"])
	}
	content, ok := gotBody["content"].(string)
	if !ok {
		t.Fatalf("content type = %T, want JSON string", gotBody["content"])
	}
	var decoded Card
	if err := json.Unmarshal([]byte(content), &decoded); err != nil {
		t.Fatalf("content is not valid card JSON: %v", err)
	}
	if decoded.Header.Title.Content != "Conversation assigned" {
		t.Fatalf("card title = %q", decoded.Header.Title.Content)
	}
	if len(decoded.Elements) != 2 {
		t.Fatalf("card elements = %d, want 2", len(decoded.Elements))
	}
	action, ok := decoded.Elements[1].(map[string]any)
	if !ok {
		t.Fatalf("action element type = %T", decoded.Elements[1])
	}
	actions, ok := action["actions"].([]any)
	if !ok || len(actions) != 1 {
		t.Fatalf("actions = %#v", action["actions"])
	}
	button := actions[0].(map[string]any)
	if button["url"] != link {
		t.Fatalf("button url = %v, want %q", button["url"], link)
	}
	if text := button["text"].(map[string]any); text["content"] != "Open conversation" {
		t.Fatalf("button text = %v, want Open conversation", text["content"])
	}
}

func TestClientClassifiesFeishuErrors(t *testing.T) {
	tests := []struct {
		name      string
		status    int
		response  map[string]any
		retryable bool
	}{
		{
			name:      "permanent invalid receive id",
			status:    http.StatusOK,
			response:  map[string]any{"code": 230001, "msg": "invalid receive_id"},
			retryable: false,
		},
		{
			name:      "rate limited code",
			status:    http.StatusOK,
			response:  map[string]any{"code": 99991400, "msg": "rate limited"},
			retryable: true,
		},
		{
			name:      "server error",
			status:    http.StatusInternalServerError,
			response:  map[string]any{"msg": "internal error"},
			retryable: true,
		},
		{
			name:      "bad gateway",
			status:    http.StatusBadGateway,
			response:  map[string]any{"msg": "bad gateway"},
			retryable: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/open-apis/auth/v3/tenant_access_token/internal":
					writeJSON(w, http.StatusOK, map[string]any{
						"code":                0,
						"msg":                 "ok",
						"tenant_access_token": "tenant-token",
						"expire":              7200,
					})
				case "/open-apis/im/v1/messages":
					writeJSON(w, tt.status, tt.response)
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()

			client := newTestClient(t)
			app := fmodels.App{AppID: "cli_errors", AppSecret: "secret", BaseURL: server.URL}
			err := client.SendCard(context.Background(), app, "ou_1", BuildCard("Title", "", "", "Open conversation", nmodels.NotificationTypeAssignment), "libredesk-3")
			if err == nil {
				t.Fatal("SendCard succeeded, want error")
			}
			var apiErr *APIError
			if !errors.As(err, &apiErr) {
				t.Fatalf("error type = %T, want *APIError: %v", err, err)
			}
			if got := IsRetryable(err); got != tt.retryable {
				t.Fatalf("IsRetryable(%v) = %v, want %v", err, got, tt.retryable)
			}
		})
	}
}

func TestClientNetworkFailureIsRetryable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	serverURL := server.URL
	server.Close()

	client := newTestClient(t)
	app := fmodels.App{AppID: "cli_network", AppSecret: "secret", BaseURL: serverURL}
	err := client.SendCard(context.Background(), app, "ou_1", BuildCard("Title", "", "", "Open conversation", nmodels.NotificationTypeAssignment), "libredesk-4")
	if err == nil {
		t.Fatal("SendCard succeeded against a closed server")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) || !apiErr.Network {
		t.Fatalf("error = %#v, want network APIError", err)
	}
	if !IsRetryable(err) {
		t.Fatalf("network error is not retryable: %v", err)
	}
}

func TestClientOAuthExchangeCodeAndUserInfo(t *testing.T) {
	var tokenRequest map[string]string
	var userInfoAuth string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/open-apis/authen/v2/oauth/token":
			if err := json.NewDecoder(r.Body).Decode(&tokenRequest); err != nil {
				t.Errorf("decoding token request: %v", err)
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"code":         0,
				"access_token": "user-access-token",
			})
		case "/open-apis/authen/v1/user_info":
			userInfoAuth = r.Header.Get("Authorization")
			writeJSON(w, http.StatusOK, map[string]any{
				"code": 0,
				"msg":  "ok",
				"data": map[string]any{
					"open_id":    "ou_123",
					"union_id":   "on_123",
					"user_id":    "u_123",
					"tenant_key": "tenant-123",
					"name":       "Feishu Agent",
					"avatar_url": "https://avatar.example.com/agent.png",
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := newTestClient(t)
	app := fmodels.App{AppID: "cli_oauth", AppSecret: "oauth-secret", BaseURL: server.URL}
	token, err := client.ExchangeCode(context.Background(), app, "auth-code", "https://app.example.com/api/v1/feishu/oauth/callback")
	if err != nil {
		t.Fatal(err)
	}
	if token != "user-access-token" {
		t.Fatalf("user access token = %q", token)
	}
	if tokenRequest["grant_type"] != "authorization_code" ||
		tokenRequest["client_id"] != "cli_oauth" ||
		tokenRequest["client_secret"] != "oauth-secret" ||
		tokenRequest["code"] != "auth-code" ||
		tokenRequest["redirect_uri"] != "https://app.example.com/api/v1/feishu/oauth/callback" {
		t.Fatalf("token request = %#v", tokenRequest)
	}

	info, err := client.GetUserInfo(context.Background(), app, token)
	if err != nil {
		t.Fatal(err)
	}
	if userInfoAuth != "Bearer user-access-token" {
		t.Fatalf("user info authorization = %q", userInfoAuth)
	}
	want := UserInfo{
		OpenID:    "ou_123",
		UnionID:   "on_123",
		UserID:    "u_123",
		TenantKey: "tenant-123",
		Name:      "Feishu Agent",
		AvatarURL: "https://avatar.example.com/agent.png",
	}
	if info != want {
		t.Fatalf("user info = %#v, want %#v", info, want)
	}
}

func TestClientContextCancellationPropagates(t *testing.T) {
	client := newTestClient(t)
	app := fmodels.App{AppID: "cli_cancel", AppSecret: "secret", BaseURL: "http://127.0.0.1:1"}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := client.SendCard(ctx, app, "ou_1", BuildCard("Title", "", "", "Open conversation", nmodels.NotificationTypeAssignment), "libredesk-5")
	if err == nil {
		t.Fatal("SendCard succeeded with a canceled context")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
}

func TestClientOAuthNestedAccessTokenAndErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/open-apis/authen/v2/oauth/token":
			writeJSON(w, http.StatusOK, map[string]any{
				"code": 0,
				"data": map[string]any{"access_token": "nested-token"},
			})
		case "/open-apis/authen/v1/user_info":
			writeJSON(w, http.StatusOK, map[string]any{"code": 20001, "msg": "invalid user token"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := newTestClient(t)
	app := fmodels.App{AppID: "cli_oauth", AppSecret: "oauth-secret", BaseURL: server.URL}
	token, err := client.ExchangeCode(context.Background(), app, "code", "https://app.example.com/callback")
	if err != nil {
		t.Fatal(err)
	}
	if token != "nested-token" {
		t.Fatalf("token = %q, want nested-token", token)
	}
	if _, err := client.GetUserInfo(context.Background(), app, token); err == nil {
		t.Fatal("GetUserInfo succeeded on an error response")
	} else if IsRetryable(err) {
		t.Fatalf("invalid user token should not be retryable: %v", err)
	}
}

func TestAuthorizeURL(t *testing.T) {
	app := fmodels.App{AppID: "cli_authorize", BaseURL: "https://open.larksuite.com/"}
	raw := AuthorizeURL(app, "state-123", "https://desk.example.com/api/v1/feishu/oauth/callback")
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Scheme != "https" || parsed.Host != "open.larksuite.com" || parsed.Path != "/open-apis/authen/v1/authorize" {
		t.Fatalf("authorize URL = %q", raw)
	}
	query := parsed.Query()
	if query.Get("app_id") != "cli_authorize" ||
		query.Get("redirect_uri") != "https://desk.example.com/api/v1/feishu/oauth/callback" ||
		query.Get("state") != "state-123" {
		t.Fatalf("authorize query = %v", query)
	}
}

func TestBuildCardRendersDividerBetweenSections(t *testing.T) {
	body := "**Customer**\nAlice\n\n---\n\n**Customer reply**\nPlease help"
	card := BuildCard("New reply on #215", body, "https://desk.example.com/inboxes/assigned/conversation/1", "Open conversation", nmodels.NotificationTypeNewReply)
	if len(card.Elements) != 4 {
		t.Fatalf("elements = %d, want 4", len(card.Elements))
	}
	if tag := card.Elements[1].(map[string]any)["tag"]; tag != "hr" {
		t.Fatalf("divider tag = %v, want hr", tag)
	}
	first := card.Elements[0].(map[string]any)["text"].(map[string]any)["content"]
	if first != "**Customer**\nAlice" {
		t.Fatalf("first section = %q", first)
	}
	reply := card.Elements[2].(map[string]any)["text"].(map[string]any)["content"]
	if reply != "**Customer reply**\nPlease help" {
		t.Fatalf("reply section = %q", reply)
	}
}

func TestBuildCardTruncatesBodyAndUsesTemplate(t *testing.T) {
	longBody := strings.Repeat("中", cardBodyRunes+1)
	card := BuildCard("SLA breached", longBody, "https://desk.example.com/inboxes/assigned/conversation/1", "打开会话", nmodels.NotificationTypeSLAFirstResponseBreach)
	if card.Header.Template != "red" {
		t.Fatalf("template = %q, want red", card.Header.Template)
	}
	if card.Header.Title.Tag != "plain_text" || card.Header.Title.Content != "SLA breached" {
		t.Fatalf("title = %#v", card.Header.Title)
	}
	bodyElement := card.Elements[0].(map[string]any)
	text := bodyElement["text"].(map[string]any)
	content := text["content"].(string)
	if content != strings.Repeat("中", cardBodyRunes)+"…" {
		t.Fatalf("truncated body length = %d runes, want %d plus ellipsis", len([]rune(content)), cardBodyRunes)
	}
	action := card.Elements[1].(map[string]any)
	button := action["actions"].([]any)[0].(map[string]any)
	if button["text"].(map[string]any)["content"] != "打开会话" {
		t.Fatalf("button text = %v, want 打开会话", button["text"])
	}
}
