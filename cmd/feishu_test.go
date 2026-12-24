package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/abhinavxd/libredesk/internal/authz"
	"github.com/abhinavxd/libredesk/internal/crypto"
	"github.com/abhinavxd/libredesk/internal/feishu"
	fmodels "github.com/abhinavxd/libredesk/internal/feishu/models"
	notifier "github.com/abhinavxd/libredesk/internal/notification"
	nmodels "github.com/abhinavxd/libredesk/internal/notification/models"
	"github.com/abhinavxd/libredesk/internal/stringutil"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
)

func newFeishuFixture(t *testing.T, dbName string) portalAPIFixture {
	t.Helper()
	f := newPortalAPIFixture(t, dbName)
	enforcer, err := authz.NewEnforcer(f.app.lo, f.app.i18n)
	if err != nil {
		t.Fatal(err)
	}
	f.app.authz = enforcer

	feishuManager, err := feishu.New(feishu.Opts{
		DB:            f.db,
		Lo:            f.app.lo,
		I18n:          f.app.i18n,
		EncryptionKey: "0123456789abcdef0123456789abcdef",
		Settings:      f.app.setting,
		Timeout:       2 * time.Second,
		Workers:       1,
		MaxAttempts:   2,
		RetryBackoff:  time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	f.app.feishu = feishuManager

	prefs, err := notifier.NewPreferenceManager(notifier.PreferenceManagerOpts{
		DB:   f.db,
		Lo:   f.app.lo,
		I18n: f.app.i18n,
	})
	if err != nil {
		t.Fatal(err)
	}
	f.app.notificationPref = prefs

	push, err := notifier.NewPushManager(notifier.PushManagerOpts{
		DB:          f.db,
		Settings:    f.app.setting,
		Lo:          f.app.lo,
		I18n:        f.app.i18n,
		RootURL:     testAppBaseURL,
		Concurrency: 1,
		QueueSize:   1,
	})
	if err != nil {
		t.Fatal(err)
	}
	f.app.pushNotification = push
	return f
}

func decodeEnvelopeData[T any](t *testing.T, r *fastglue.Request) T {
	t.Helper()
	var out struct {
		Data T `json:"data"`
	}
	if err := json.Unmarshal(r.RequestCtx.Response.Body(), &out); err != nil {
		t.Fatalf("decoding response envelope: %v; body=%s", err, r.RequestCtx.Response.Body())
	}
	return out.Data
}

func redirectLocation(t *testing.T, r *fastglue.Request) *url.URL {
	t.Helper()
	location := string(r.RequestCtx.Response.Header.Peek("Location"))
	if location == "" {
		t.Fatalf("missing Location header; status=%d body=%s", r.RequestCtx.Response.StatusCode(), r.RequestCtx.Response.Body())
	}
	parsed, err := url.Parse(location)
	if err != nil {
		t.Fatalf("parsing redirect location %q: %v", location, err)
	}
	return parsed
}

func TestFeishuAdminAppEndpoints(t *testing.T) {
	f := newFeishuFixture(t, "cmd_feishu_admin")
	adminID := f.newUser(t, "agent", "admin@example.com", true, "")
	if _, err := f.db.Exec(`INSERT INTO user_roles (user_id, role_id) SELECT $1, id FROM roles WHERE name = 'Admin'`, adminID); err != nil {
		t.Fatal(err)
	}
	agentID := f.newUser(t, "agent", "agent@example.com", true, "")
	adminSession := f.session(t, adminID, "agent")
	agentSession := f.session(t, agentID, "agent")

	anonymous := f.request("GET", testAppBaseURL+"/api/v1/feishu/app", "", nil, "")
	if err := perm(handleGetFeishuApp, "notification_settings:manage")(anonymous); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, anonymous, fasthttp.StatusUnauthorized)

	nonAdmin := f.request("GET", testAppBaseURL+"/api/v1/feishu/app", "", map[string]string{"libredesk_session": agentSession}, "")
	if err := perm(handleGetFeishuApp, "notification_settings:manage")(nonAdmin); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, nonAdmin, fasthttp.StatusForbidden)

	initial := f.request("GET", testAppBaseURL+"/api/v1/feishu/app", "", map[string]string{"libredesk_session": adminSession}, "")
	if err := perm(handleGetFeishuApp, "notification_settings:manage")(initial); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, initial, fasthttp.StatusOK)
	initialApp := decodeEnvelopeData[fmodels.App](t, initial)
	if initialApp.AppSecret != "" || initialApp.HasSecret {
		t.Fatalf("initial app = %#v, want empty secret", initialApp)
	}
	if initialApp.BaseURL != "https://open.feishu.cn" {
		t.Fatalf("initial base URL = %q", initialApp.BaseURL)
	}
	if !strings.HasSuffix(initialApp.RedirectURI, "/api/v1/feishu/oauth/callback") {
		t.Fatalf("redirect URI = %q", initialApp.RedirectURI)
	}

	nonAdminPut := f.request("PUT", testAppBaseURL+"/api/v1/feishu/app", `{}`,
		map[string]string{"libredesk_session": agentSession}, "csrf")
	if err := perm(handleSaveFeishuApp, "notification_settings:manage")(nonAdminPut); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, nonAdminPut, fasthttp.StatusForbidden)

	badURL := f.request("PUT", testAppBaseURL+"/api/v1/feishu/app",
		`{"name":"Feishu","app_id":"cli_cmd","app_secret":"plain-secret","base_url":"https://evil.example.com","enabled":true}`,
		map[string]string{"libredesk_session": adminSession}, "csrf")
	if err := perm(handleSaveFeishuApp, "notification_settings:manage")(badURL); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, badURL, fasthttp.StatusBadRequest)

	save := f.request("PUT", testAppBaseURL+"/api/v1/feishu/app",
		`{"name":"Feishu","app_id":"cli_cmd","app_secret":"plain-secret","base_url":"https://open.feishu.cn","enabled":true}`,
		map[string]string{"libredesk_session": adminSession}, "csrf")
	if err := perm(handleSaveFeishuApp, "notification_settings:manage")(save); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, save, fasthttp.StatusOK)
	saved := decodeEnvelopeData[fmodels.App](t, save)
	wantMask := strings.Repeat(stringutil.PasswordDummy, 10)
	if saved.AppSecret != wantMask || !saved.HasSecret {
		t.Fatalf("saved app = %#v, want masked secret", saved)
	}
	if !saved.Enabled || saved.AppID != "cli_cmd" {
		t.Fatalf("saved app = %#v", saved)
	}

	var storedSecret string
	if err := f.db.Get(&storedSecret, `SELECT app_secret FROM feishu_apps WHERE app_id = 'cli_cmd'`); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(storedSecret, crypto.EncryptedPrefix) || strings.Contains(storedSecret, "plain-secret") {
		t.Fatalf("stored secret = %q, want encrypted value", storedSecret)
	}

	updateWithMask := f.request("PUT", testAppBaseURL+"/api/v1/feishu/app",
		`{"name":"Feishu Renamed","app_id":"cli_cmd","app_secret":"`+wantMask+`","base_url":"https://open.feishu.cn","enabled":true}`,
		map[string]string{"libredesk_session": adminSession}, "csrf")
	if err := perm(handleSaveFeishuApp, "notification_settings:manage")(updateWithMask); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, updateWithMask, fasthttp.StatusOK)
	updated := decodeEnvelopeData[fmodels.App](t, updateWithMask)
	if updated.Name != "Feishu Renamed" || updated.AppSecret != wantMask {
		t.Fatalf("updated app = %#v", updated)
	}
	if err := f.db.Get(&storedSecret, `SELECT app_secret FROM feishu_apps WHERE app_id = 'cli_cmd'`); err != nil {
		t.Fatal(err)
	}
	decrypted, err := crypto.Decrypt(storedSecret, "0123456789abcdef0123456789abcdef")
	if err != nil || decrypted != "plain-secret" {
		t.Fatalf("masked update changed stored secret: %q, err=%v", decrypted, err)
	}

	var tokenCode atomic.Int32
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/open-apis/auth/v3/tenant_access_token/internal" {
			http.NotFound(w, r)
			return
		}
		if tokenCode.Load() != 0 {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"code": tokenCode.Load(), "msg": "invalid app secret"})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code":                0,
			"msg":                 "ok",
			"tenant_access_token": "tenant-token",
			"expire":              7200,
		})
	}))
	defer mock.Close()
	if _, err := f.db.Exec(`UPDATE feishu_apps SET base_url = $1 WHERE app_id = 'cli_cmd'`, mock.URL); err != nil {
		t.Fatal(err)
	}

	testOK := f.request("POST", testAppBaseURL+"/api/v1/feishu/app/test", `{}`,
		map[string]string{"libredesk_session": adminSession}, "csrf")
	if err := perm(handleTestFeishuApp, "notification_settings:manage")(testOK); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, testOK, fasthttp.StatusOK)

	tokenCode.Store(10003)
	testFail := f.request("POST", testAppBaseURL+"/api/v1/feishu/app/test", `{}`,
		map[string]string{"libredesk_session": adminSession}, "csrf")
	if err := perm(handleTestFeishuApp, "notification_settings:manage")(testFail); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, testFail, fasthttp.StatusBadRequest)
}

func TestFeishuOAuthStartRequiresConfiguredApp(t *testing.T) {
	f := newFeishuFixture(t, "cmd_feishu_oauth_unconfigured")
	agentID := f.newUser(t, "agent", "unconfigured@example.com", true, "")
	session := f.session(t, agentID, "agent")

	unauthenticated := f.request("GET", testAppBaseURL+"/api/v1/feishu/oauth/start", "", nil, "")
	if err := auth(handleFeishuOAuthStart)(unauthenticated); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, unauthenticated, fasthttp.StatusUnauthorized)

	unconfigured := f.request("GET", testAppBaseURL+"/api/v1/feishu/oauth/start", "",
		map[string]string{"libredesk_session": session}, "")
	if err := auth(handleFeishuOAuthStart)(unconfigured); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, unconfigured, fasthttp.StatusBadRequest)
}

func TestFeishuOAuthBindingFlow(t *testing.T) {
	f := newFeishuFixture(t, "cmd_feishu_oauth_flow")
	app, err := f.app.feishu.SaveApp(fmodels.App{
		Name:      "Feishu",
		AppID:     "cli_oauth",
		AppSecret: "oauth-secret",
		BaseURL:   "https://open.feishu.cn",
		Enabled:   true,
	})
	if err != nil {
		t.Fatal(err)
	}

	var userInfoOpenID atomic.Value
	userInfoOpenID.Store("ou_cmd_agent")
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/open-apis/authen/v2/oauth/token":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "access_token": "user-token"})
		case "/open-apis/authen/v1/user_info":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"msg":  "ok",
				"data": map[string]any{
					"open_id":    userInfoOpenID.Load().(string),
					"union_id":   "on_cmd_agent",
					"user_id":    "u_cmd_agent",
					"tenant_key": "tenant",
					"name":       "Command Agent",
					"avatar_url": "https://avatar.example.com/agent.png",
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer mock.Close()
	if _, err := f.db.Exec(`UPDATE feishu_apps SET base_url = $1 WHERE id = $2`, mock.URL, app.ID); err != nil {
		t.Fatal(err)
	}

	agentID := f.newUser(t, "agent", "oauth-agent@example.com", true, "")
	session := f.session(t, agentID, "agent")
	startOAuth := func() (string, string) {
		t.Helper()
		r := f.request("GET", testAppBaseURL+"/api/v1/feishu/oauth/start", "",
			map[string]string{"libredesk_session": session}, "")
		if err := auth(handleFeishuOAuthStart)(r); err != nil {
			t.Fatal(err)
		}
		requireStatus(t, r, fasthttp.StatusOK)
		data := decodeEnvelopeData[struct {
			URL string `json:"url"`
		}](t, r)
		parsed, err := url.Parse(data.URL)
		if err != nil {
			t.Fatal(err)
		}
		if parsed.Path != "/open-apis/authen/v1/authorize" {
			t.Fatalf("authorize URL path = %q", parsed.Path)
		}
		if parsed.Query().Get("app_id") != "cli_oauth" {
			t.Fatalf("authorize URL = %q", data.URL)
		}
		if !strings.HasSuffix(parsed.Query().Get("redirect_uri"), "/api/v1/feishu/oauth/callback") {
			t.Fatalf("redirect_uri = %q", parsed.Query().Get("redirect_uri"))
		}
		state := parsed.Query().Get("state")
		if state == "" {
			t.Fatal("authorize URL has empty state")
		}
		check := f.request("GET", testAppBaseURL+"/", "", map[string]string{"libredesk_session": session}, "")
		storedState, err := f.app.auth.GetSessionValue(check, feishuOAuthStateSessKey)
		if err != nil {
			t.Fatal(err)
		}
		if storedState != state {
			t.Fatalf("session state = %v, want %q", storedState, state)
		}
		return state, data.URL
	}

	state, _ := startOAuth()

	mismatch := f.request("GET", testAppBaseURL+"/api/v1/feishu/oauth/callback?code=code-1&state=wrong",
		"", map[string]string{"libredesk_session": session}, "")
	if err := auth(handleFeishuOAuthCallback)(mismatch); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, mismatch, fasthttp.StatusFound)
	mismatchLocation := redirectLocation(t, mismatch)
	if mismatchLocation.Path != "/account/notifications" ||
		mismatchLocation.Query().Get("feishu") != "error" ||
		mismatchLocation.Query().Get("reason") != "state" {
		t.Fatalf("mismatch redirect = %q", mismatchLocation.String())
	}
	var bindingCount int
	if err := f.db.Get(&bindingCount, `SELECT COUNT(*) FROM feishu_user_bindings WHERE user_id = $1`, agentID); err != nil {
		t.Fatal(err)
	}
	if bindingCount != 0 {
		t.Fatalf("binding created after state mismatch: %d", bindingCount)
	}

	unauthenticated := f.request("GET", testAppBaseURL+"/api/v1/feishu/oauth/callback?code=code-1&state="+state,
		"", nil, "")
	if err := auth(handleFeishuOAuthCallback)(unauthenticated); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, unauthenticated, fasthttp.StatusUnauthorized)

	state, _ = startOAuth()
	callback := f.request("GET", testAppBaseURL+"/api/v1/feishu/oauth/callback?code=code-1&state="+state,
		"", map[string]string{"libredesk_session": session}, "")
	if err := auth(handleFeishuOAuthCallback)(callback); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, callback, fasthttp.StatusFound)
	callbackLocation := redirectLocation(t, callback)
	if callbackLocation.Path != "/account/notifications" || callbackLocation.Query().Get("feishu") != "bound" {
		t.Fatalf("callback redirect = %q", callbackLocation.String())
	}
	var binding struct {
		OpenID      string `db:"open_id"`
		DisplayName string `db:"display_name"`
		UnionID     string `db:"union_id"`
		TenantKey   string `db:"tenant_key"`
	}
	if err := f.db.Get(&binding, `
		SELECT open_id, display_name, union_id, tenant_key
		FROM feishu_user_bindings
		WHERE user_id = $1
	`, agentID); err != nil {
		t.Fatal(err)
	}
	if binding.OpenID != "ou_cmd_agent" || binding.DisplayName != "Command Agent" ||
		binding.UnionID != "on_cmd_agent" || binding.TenantKey != "tenant" {
		t.Fatalf("binding = %#v", binding)
	}

	check := f.request("GET", testAppBaseURL+"/", "", map[string]string{"libredesk_session": session}, "")
	clearedState, err := f.app.auth.GetSessionValue(check, feishuOAuthStateSessKey)
	if err != nil {
		t.Fatal(err)
	}
	if clearedState != "" {
		t.Fatalf("oauth state was not cleared: %v", clearedState)
	}

	bindingStatus := f.request("GET", testAppBaseURL+"/api/v1/feishu/binding", "",
		map[string]string{"libredesk_session": session}, "")
	if err := auth(handleGetFeishuBinding)(bindingStatus); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, bindingStatus, fasthttp.StatusOK)
	status := decodeEnvelopeData[fmodels.BindingStatus](t, bindingStatus)
	if !status.Configured || !status.Bound || !status.FeishuEnabled ||
		status.Binding == nil || status.Binding.DisplayName != "Command Agent" {
		t.Fatalf("binding status = %#v", status)
	}

	secondAgentID := f.newUser(t, "agent", "oauth-agent-2@example.com", true, "")
	secondSession := f.session(t, secondAgentID, "agent")
	secondState, _ := func() (string, string) {
		r := f.request("GET", testAppBaseURL+"/api/v1/feishu/oauth/start", "",
			map[string]string{"libredesk_session": secondSession}, "")
		if err := auth(handleFeishuOAuthStart)(r); err != nil {
			t.Fatal(err)
		}
		requireStatus(t, r, fasthttp.StatusOK)
		data := decodeEnvelopeData[struct {
			URL string `json:"url"`
		}](t, r)
		parsed, err := url.Parse(data.URL)
		if err != nil {
			t.Fatal(err)
		}
		return parsed.Query().Get("state"), data.URL
	}()
	conflict := f.request("GET", testAppBaseURL+"/api/v1/feishu/oauth/callback?code=code-2&state="+secondState,
		"", map[string]string{"libredesk_session": secondSession}, "")
	if err := auth(handleFeishuOAuthCallback)(conflict); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, conflict, fasthttp.StatusFound)
	conflictLocation := redirectLocation(t, conflict)
	if conflictLocation.Query().Get("feishu") != "error" ||
		conflictLocation.Query().Get("reason") != "already_bound" {
		t.Fatalf("conflict redirect = %q", conflictLocation.String())
	}

	unbind := f.request("DELETE", testAppBaseURL+"/api/v1/feishu/binding", "",
		map[string]string{"libredesk_session": session}, "csrf")
	if err := auth(handleUnbindFeishu)(unbind); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, unbind, fasthttp.StatusOK)
	if err := f.db.Get(&bindingCount, `SELECT COUNT(*) FROM feishu_user_bindings WHERE user_id = $1`, agentID); err != nil {
		t.Fatal(err)
	}
	if bindingCount != 0 {
		t.Fatalf("binding rows after unbind = %d, want 0", bindingCount)
	}
}

func TestFeishuNotificationPreferencesEndpoints(t *testing.T) {
	f := newFeishuFixture(t, "cmd_feishu_preferences")
	app, err := f.app.feishu.SaveApp(fmodels.App{
		Name:      "Feishu",
		AppID:     "cli_prefs",
		AppSecret: "prefs-secret",
		BaseURL:   "https://open.feishu.cn",
		Enabled:   true,
	})
	if err != nil {
		t.Fatal(err)
	}
	agentID := f.newUser(t, "agent", "prefs-agent@example.com", true, "")
	if _, err := f.app.feishu.UpsertBinding(agentID, app.ID, feishu.UserInfo{
		OpenID: "ou_prefs",
		Name:   "Prefs Agent",
	}); err != nil {
		t.Fatal(err)
	}
	session := f.session(t, agentID, "agent")

	get := func() map[string]any {
		t.Helper()
		r := f.request("GET", testAppBaseURL+"/api/v1/notifications/preferences", "",
			map[string]string{"libredesk_session": session}, "")
		if err := auth(handleGetNotificationPreferences)(r); err != nil {
			t.Fatal(err)
		}
		requireStatus(t, r, fasthttp.StatusOK)
		return decodeEnvelopeData[map[string]any](t, r)
	}

	body := get()
	if body["feishu_enabled"] != true || body["feishu_bound"] != true {
		t.Fatalf("feishu flags = enabled:%v bound:%v", body["feishu_enabled"], body["feishu_bound"])
	}
	preferences, ok := body["preferences"].([]any)
	if !ok {
		t.Fatalf("preferences type = %T", body["preferences"])
	}
	if len(preferences) != len(nmodels.AgentNotificationTypes)*len(nmodels.NotificationChannels) {
		t.Fatalf("preferences count = %d, want %d", len(preferences), len(nmodels.AgentNotificationTypes)*len(nmodels.NotificationChannels))
	}
	foundAssignmentFeishu := false
	foundNewReplyFeishu := false
	for _, raw := range preferences {
		pref := raw.(map[string]any)
		if pref["channel"] != string(nmodels.NotificationChannelFeishu) {
			continue
		}
		switch pref["notification_type"] {
		case string(nmodels.NotificationTypeAssignment):
			foundAssignmentFeishu = true
			if pref["enabled"] != true {
				t.Fatalf("assignment feishu default = %v, want true", pref["enabled"])
			}
		case string(nmodels.NotificationTypeNewReply):
			foundNewReplyFeishu = true
			if pref["enabled"] != false {
				t.Fatalf("new reply feishu default = %v, want false", pref["enabled"])
			}
		}
	}
	if !foundAssignmentFeishu || !foundNewReplyFeishu {
		t.Fatalf("feishu preferences missing: assignment=%v new_reply=%v", foundAssignmentFeishu, foundNewReplyFeishu)
	}

	update := f.request("PUT", testAppBaseURL+"/api/v1/notifications/preferences",
		`[{"notification_type":"assignment","channel":"feishu","enabled":false}]`,
		map[string]string{"libredesk_session": session}, "csrf")
	if err := auth(handleUpdateNotificationPreferences)(update); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, update, fasthttp.StatusOK)

	body = get()
	for _, raw := range body["preferences"].([]any) {
		pref := raw.(map[string]any)
		if pref["notification_type"] == string(nmodels.NotificationTypeAssignment) &&
			pref["channel"] == string(nmodels.NotificationChannelFeishu) {
			if pref["enabled"] != false {
				t.Fatalf("saved assignment feishu = %v, want false", pref["enabled"])
			}
		}
	}
}
