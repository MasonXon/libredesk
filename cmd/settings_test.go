package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	amodels "github.com/abhinavxd/libredesk/internal/auth/models"
	"github.com/abhinavxd/libredesk/internal/authz"
	notifier "github.com/abhinavxd/libredesk/internal/notification"
	tmpl "github.com/abhinavxd/libredesk/internal/template"
	"github.com/abhinavxd/libredesk/internal/testutil"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/knadh/stuffbin"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
	"github.com/zerodha/logf"
)

type generalSettingsFixture struct {
	portalAPIFixture
	reminders <-chan notifier.Message
	provider  *recordingEmailProvider
}

type recordingEmailProvider struct {
	sent chan notifier.Message
	err  error
}

func (p *recordingEmailProvider) Send(message notifier.Message) error {
	p.sent <- message
	return p.err
}

func (p *recordingEmailProvider) Name() string {
	return notifier.ProviderEmail
}

func newGeneralSettingsFixture(t *testing.T, dbName string) generalSettingsFixture {
	t.Helper()
	f := newPortalAPIFixture(t, dbName)
	fs, err := stuffbin.NewLocalFS("/", "../i18n:i18n", "../static:static")
	if err != nil {
		t.Fatal(err)
	}
	funcMap := getTmplFuncs(f.app.consts.Load().(*constants), f.app.i18n, fs)
	webTpls, err := parseWebTemplates(funcMap, fs)
	if err != nil {
		t.Fatal(err)
	}
	emailTpls, err := stuffbin.ParseTemplatesGlob(funcMap, fs, "/static/email-templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	f.app.tmpl, err = tmpl.New(f.app.lo, f.db, webTpls, emailTpls, funcMap, f.app.i18n)
	if err != nil {
		t.Fatal(err)
	}
	f.app.fs = fs
	if err := ko.Set("app.log_level", "info"); err != nil {
		t.Fatal(err)
	}
	if err := ko.Set("app.env", "test"); err != nil {
		t.Fatal(err)
	}
	if err := ko.Set("upload.provider", "local"); err != nil {
		t.Fatal(err)
	}
	provider := &recordingEmailProvider{sent: make(chan notifier.Message, 16)}
	outbound := notifier.NewService(map[string]notifier.Notifier{notifier.ProviderEmail: provider}, 1, 16, f.app.lo)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		outbound.Run(ctx)
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	f.app.notifier = outbound
	return generalSettingsFixture{portalAPIFixture: f, reminders: provider.sent, provider: provider}
}

func generalSettingsRequest(t *testing.T, f generalSettingsFixture, overrides map[string]any) *fastglue.Request {
	t.Helper()
	out, err := f.app.setting.GetByPrefix("app")
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal(out, &payload); err != nil {
		t.Fatal(err)
	}
	for key, value := range overrides {
		payload[key] = value
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	ctx := &fasthttp.RequestCtx{}
	ctx.Init(&fasthttp.Request{}, nil, nil)
	ctx.Request.Header.SetMethod("PUT")
	ctx.Request.SetRequestURI(testAppBaseURL + "/api/v1/settings/general")
	ctx.Request.Header.SetContentType("application/json")
	ctx.Request.SetBody(body)
	return &fastglue.Request{RequestCtx: ctx, Context: f.app}
}

func force2FAEnforcedAt(t *testing.T, f generalSettingsFixture) int64 {
	t.Helper()
	var enforcedAt int64
	if err := f.db.Get(&enforcedAt, `SELECT value::bigint FROM settings WHERE "key" = 'app.force_2fa_enforced_at'`); err != nil {
		t.Fatal(err)
	}
	return enforcedAt
}

func TestHandleGetGeneralSettingsScopesFieldsByPermission(t *testing.T) {
	f := newGeneralSettingsFixture(t, "settings_general_scope")
	enforcer, err := authz.NewEnforcer(f.app.lo, f.app.i18n)
	if err != nil {
		t.Fatal(err)
	}
	f.app.authz = enforcer

	agentID := f.newUser(t, umodels.UserTypeAgent, "agent-settings@example.com", true, "")
	if _, err := f.db.Exec(`INSERT INTO user_roles (user_id, role_id) SELECT $1, id FROM roles WHERE name = 'Agent'`, agentID); err != nil {
		t.Fatal(err)
	}
	adminID := f.newUser(t, umodels.UserTypeAgent, "admin-settings@example.com", true, "")
	if _, err := f.db.Exec(`INSERT INTO user_roles (user_id, role_id) SELECT $1, id FROM roles WHERE name = 'Admin'`, adminID); err != nil {
		t.Fatal(err)
	}
	contactID := f.newUser(t, umodels.UserTypeContact, "contact-settings@example.com", true, "")
	if _, err := f.db.Exec(`INSERT INTO settings ("key", value) VALUES ('app.token', '"public-token-secret"'::jsonb) ON CONFLICT ("key") DO UPDATE SET value = EXCLUDED.value`); err != nil {
		t.Fatal(err)
	}

	saveSession := func(userID int, userType string) string {
		t.Helper()
		login := f.request("GET", testAppBaseURL+"/", "", nil, "")
		if _, err := f.app.auth.SaveSession(amodels.User{ID: userID, Type: userType}, login); err != nil {
			t.Fatal(err)
		}
		return responseCookie(t, login, "libredesk_session")
	}

	get := func(sessionCookie string) map[string]any {
		t.Helper()
		r := f.request("GET", testAppBaseURL+"/api/v1/settings/general", "", map[string]string{"libredesk_session": sessionCookie}, "")
		if err := auth(handleGetGeneralSettings)(r); err != nil {
			t.Fatal(err)
		}
		requireStatus(t, r, fasthttp.StatusOK)
		var body struct {
			Data map[string]any `json:"data"`
		}
		if err := json.Unmarshal(r.RequestCtx.Response.Body(), &body); err != nil {
			t.Fatal(err)
		}
		return body.Data
	}

	anonymous := f.request("GET", testAppBaseURL+"/api/v1/settings/general", "", nil, "")
	if err := auth(handleGetGeneralSettings)(anonymous); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, anonymous, fasthttp.StatusUnauthorized)

	contact := f.request("GET", testAppBaseURL+"/api/v1/settings/general", "", map[string]string{
		"libredesk_session": saveSession(contactID, umodels.UserTypeContact),
	}, "")
	if err := auth(handleGetGeneralSettings)(contact); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, contact, fasthttp.StatusForbidden)

	publicKeys := []string{
		"app.lang",
		"app.favicon_url",
		"app.logo_url",
		"app.site_name",
		"app.brand_name",
		"app.root_url",
		"app.update",
		"app.version",
		"app.restart_required",
		"app.show_conversation_subject",
		"app.block_assign_away_reassigning",
		"app.check_updates",
	}
	publicSet := make(map[string]bool, len(publicKeys))
	for _, key := range publicKeys {
		publicSet[key] = true
	}
	for _, tc := range []struct {
		name     string
		userType string
	}{
		{"agent", umodels.UserTypeAgent},
		{"legacy session without type", ""},
	} {
		settings := get(saveSession(agentID, tc.userType))
		for _, key := range publicKeys {
			if _, ok := settings[key]; !ok {
				t.Fatalf("%s response missing %q: %v", tc.name, key, settings)
			}
		}
		for key := range settings {
			if !publicSet[key] {
				t.Fatalf("%s response leaked non-public setting %q", tc.name, key)
			}
		}
		if _, ok := settings["app.token"]; ok {
			t.Fatalf("%s response leaked app.token", tc.name)
		}
	}

	admin := get(saveSession(adminID, umodels.UserTypeAgent))
	for _, key := range []string{"app.token", "app.login_footer", "app.email_footer", "app.timezone", "app.force_2fa_agents"} {
		if _, ok := admin[key]; !ok {
			t.Fatalf("admin response missing %q: %v", key, admin)
		}
	}
}

func TestUpdateGeneralSettingsSanitizesLoginFooter(t *testing.T) {
	f := newGeneralSettingsFixture(t, "settings_login_footer")
	const raw = `Welcome <strong>back</strong><br><span onclick="evil()">friend</span><em>!</em> <a href="https://example.com/help" target="_blank">Help</a> <a href="http://example.com">HTTP</a> <a href="javascript:alert(1)">bad</a> <a href="/relative">relative</a><script>alert(1)</script><img src=x onerror=alert(1)>`
	const want = `Welcome <strong>back</strong><br><span>friend</span><em>!</em> <a href="https://example.com/help">Help</a> <a href="http://example.com">HTTP</a> bad relative`

	r := generalSettingsRequest(t, f, map[string]any{"app.login_footer": raw})
	if err := handleUpdateGeneralSettings(r); err != nil {
		t.Fatal(err)
	}
	if got := r.RequestCtx.Response.StatusCode(); got != fasthttp.StatusOK {
		t.Fatalf("status = %d, body=%s", got, r.RequestCtx.Response.Body())
	}

	var stored string
	if err := f.db.Get(&stored, `SELECT value #>> '{}' FROM settings WHERE "key" = 'app.login_footer'`); err != nil {
		t.Fatal(err)
	}
	if stored != want {
		t.Fatalf("stored login footer = %q, want %q", stored, want)
	}
	if got := f.app.consts.Load().(*constants).LoginFooter; got != want {
		t.Fatalf("reloaded login footer = %q, want %q", got, want)
	}
}

func TestHandleUpdateGeneralSettingsTracksForce2FAWindow(t *testing.T) {
	f := newGeneralSettingsFixture(t, "settings_force_2fa_window")

	r := generalSettingsRequest(t, f, map[string]any{"app.force_2fa_admins": true})
	if err := handleUpdateGeneralSettings(r); err != nil {
		t.Fatal(err)
	}
	if got := r.RequestCtx.Response.StatusCode(); got != fasthttp.StatusOK {
		t.Fatalf("enable status = %d, body=%s", got, r.RequestCtx.Response.Body())
	}
	started := force2FAEnforcedAt(t, f)
	if started <= 0 {
		t.Fatalf("enforcement start = %d, want a Unix timestamp", started)
	}

	// A client that omits the new fields must not silently disable enforcement.
	omitted := &fasthttp.RequestCtx{}
	omitted.Init(&fasthttp.Request{}, nil, nil)
	omitted.Request.Header.SetMethod("PUT")
	omitted.Request.SetRequestURI(testAppBaseURL + "/api/v1/settings/general")
	omitted.Request.Header.SetContentType("application/json")
	omitted.Request.SetBodyString(`{"app.root_url":"http://localhost:9000"}`)
	or := &fastglue.Request{RequestCtx: omitted, Context: f.app}
	if err := handleUpdateGeneralSettings(or); err != nil {
		t.Fatal(err)
	}
	if got := or.RequestCtx.Response.StatusCode(); got != fasthttp.StatusOK {
		t.Fatalf("omitted fields status = %d, body=%s", got, or.RequestCtx.Response.Body())
	}
	var lang string
	if err := f.db.Get(&lang, `SELECT value #>> '{}' FROM settings WHERE "key" = 'app.lang'`); err != nil {
		t.Fatal(err)
	}
	if lang != "en-US" {
		t.Fatalf("omitted app.lang = %q, want en-US", lang)
	}
	var stillEnabled bool
	if err := f.db.Get(&stillEnabled, `SELECT value::boolean FROM settings WHERE "key" = 'app.force_2fa_admins'`); err != nil {
		t.Fatal(err)
	}
	if !stillEnabled || force2FAEnforcedAt(t, f) != started {
		t.Fatal("omitted fields changed the enforcement window")
	}

	r = generalSettingsRequest(t, f, map[string]any{"app.force_2fa_admins": false})
	if err := handleUpdateGeneralSettings(r); err != nil {
		t.Fatal(err)
	}
	if got := force2FAEnforcedAt(t, f); got != 0 {
		t.Fatalf("cleared enforcement start = %d, want 0", got)
	}

	r = generalSettingsRequest(t, f, map[string]any{"app.force_2fa_admins": true})
	if err := handleUpdateGeneralSettings(r); err != nil {
		t.Fatal(err)
	}
	if got := force2FAEnforcedAt(t, f); got <= 0 {
		t.Fatalf("restarted enforcement start = %d, want a Unix timestamp", got)
	}
}

func TestHandleUpdateGeneralSettingsSendsForce2FAReminders(t *testing.T) {
	f := newGeneralSettingsFixture(t, "settings_force_2fa_reminders")
	f.db.MustExec(`UPDATE settings SET value = 'true'::jsonb WHERE "key" = 'portal.enabled'`)

	adminID := f.newUser(t, "agent", "admin@example.com", true, "")
	if _, err := f.db.Exec(`INSERT INTO user_roles (user_id, role_id) SELECT $1, id FROM roles WHERE name = 'Admin'`, adminID); err != nil {
		t.Fatal(err)
	}
	f.newUser(t, "agent", "agent@example.com", true, "")
	totpID := f.newUser(t, "agent", "totp@example.com", true, "")
	f.db.MustExec(`UPDATE users SET totp_enabled = true WHERE id = $1`, totpID)
	f.newUser(t, "contact", "contact@example.com", true, "")

	r := generalSettingsRequest(t, f, map[string]any{
		"app.root_url":         testAppBaseURL,
		"app.force_2fa_admins": true,
		"app.force_2fa_agents": true,
		"app.force_2fa_all":    true,
	})
	if err := handleUpdateGeneralSettings(r); err != nil {
		t.Fatal(err)
	}
	if got := r.RequestCtx.Response.StatusCode(); got != fasthttp.StatusOK {
		t.Fatalf("enable status = %d, body=%s", got, r.RequestCtx.Response.Body())
	}

	messages := collectForce2FAReminders(t, f.reminders, 3)
	byEmail := make(map[string]notifier.Message, len(messages))
	for _, message := range messages {
		if len(message.RecipientEmails) != 1 {
			t.Fatalf("recipient emails = %v, want one recipient per message", message.RecipientEmails)
		}
		byEmail[message.RecipientEmails[0]] = message
	}
	if _, ok := byEmail["totp@example.com"]; ok {
		t.Fatal("agent with TOTP enabled received a reminder")
	}
	for _, email := range []string{"admin@example.com", "agent@example.com"} {
		message, ok := byEmail[email]
		if !ok {
			t.Fatalf("missing reminder for %s", email)
		}
		if !strings.Contains(message.Content, "within 48 hours.") {
			t.Fatalf("reminder for %s does not show the grace deadline: %s", email, message.Content)
		}
		if !strings.Contains(message.Content, testAppBaseURL+"/account/profile?setup2fa=1") {
			t.Fatalf("reminder for %s has the wrong setup link: %s", email, message.Content)
		}
	}
	contactMessage, ok := byEmail["contact@example.com"]
	if !ok {
		t.Fatal("missing reminder for contact")
	}
	if !strings.Contains(contactMessage.Content, testAppBaseURL+"/portal/account/profile?setup2fa=1") {
		t.Fatalf("contact reminder has the wrong setup link: %s", contactMessage.Content)
	}

	r = generalSettingsRequest(t, f, map[string]any{
		"app.force_2fa_admins": true,
		"app.force_2fa_agents": true,
		"app.force_2fa_all":    true,
	})
	if err := handleUpdateGeneralSettings(r); err != nil {
		t.Fatal(err)
	}
	assertNoForce2FAReminders(t, f.reminders)

	r = generalSettingsRequest(t, f, map[string]any{
		"app.force_2fa_admins":      true,
		"app.force_2fa_agents":      true,
		"app.force_2fa_all":         true,
		"app.force_2fa_grace_hours": 24,
	})
	if err := handleUpdateGeneralSettings(r); err != nil {
		t.Fatal(err)
	}
	assertNoForce2FAReminders(t, f.reminders)

	r = generalSettingsRequest(t, f, map[string]any{
		"app.force_2fa_admins": false,
		"app.force_2fa_agents": false,
		"app.force_2fa_all":    false,
	})
	if err := handleUpdateGeneralSettings(r); err != nil {
		t.Fatal(err)
	}
	assertNoForce2FAReminders(t, f.reminders)
}

func TestHandleUpdateGeneralSettingsReturnsOKWhenForce2FASendFails(t *testing.T) {
	f := newGeneralSettingsFixture(t, "settings_force_2fa_send_failure")
	f.provider.err = errors.New("send failed")
	f.newUser(t, "agent", "agent@example.com", true, "")

	r := generalSettingsRequest(t, f, map[string]any{"app.force_2fa_agents": true})
	if err := handleUpdateGeneralSettings(r); err != nil {
		t.Fatal(err)
	}
	if got := r.RequestCtx.Response.StatusCode(); got != fasthttp.StatusOK {
		t.Fatalf("enable status = %d, body=%s", got, r.RequestCtx.Response.Body())
	}

	select {
	case <-f.reminders:
	case <-time.After(2 * time.Second):
		t.Fatal("force 2FA reminder was not attempted")
	}
}

func collectForce2FAReminders(t *testing.T, reminders <-chan notifier.Message, want int) []notifier.Message {
	t.Helper()
	messages := make([]notifier.Message, 0, want)
	timeout := time.After(2 * time.Second)
	for len(messages) < want {
		select {
		case message := <-reminders:
			messages = append(messages, message)
		case <-timeout:
			t.Fatalf("received %d reminders, want %d", len(messages), want)
		}
	}
	return messages
}

func assertNoForce2FAReminders(t *testing.T, reminders <-chan notifier.Message) {
	t.Helper()
	select {
	case message := <-reminders:
		t.Fatalf("unexpected reminder: recipients=%v subject=%q", message.RecipientEmails, message.Subject)
	case <-time.After(200 * time.Millisecond):
	}
}

func TestForce2FAReminderHours(t *testing.T) {
	const now = int64(1_700_000_000)
	for _, tc := range []struct {
		name     string
		deadline int64
		want     int
	}{
		{name: "partial hour rounds up", deadline: now + 1, want: 1},
		{name: "full hour", deadline: now + 3600, want: 1},
		{name: "over one hour rounds up", deadline: now + 3601, want: 2},
		{name: "grace window", deadline: now + 48*3600, want: 48},
		{name: "deadline now", deadline: now, want: 0},
		{name: "expired", deadline: now - 1, want: 0},
		{name: "no deadline", deadline: 0, want: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := force2FAReminderHours(tc.deadline, now); got != tc.want {
				t.Fatalf("force2FAReminderHours(%d, %d) = %d, want %d", tc.deadline, now, got, tc.want)
			}
		})
	}
}

func TestHandleUpdateGeneralSettingsRejectsNegativeGrace(t *testing.T) {
	lo := logf.New(logf.Opts{Writer: io.Discard})
	app := &App{i18n: testutil.NewI18n(t), lo: &lo}
	app.consts.Store(&constants{})

	ctx := &fasthttp.RequestCtx{}
	ctx.Init(&fasthttp.Request{}, nil, nil)
	ctx.Request.Header.SetMethod("PUT")
	ctx.Request.SetRequestURI(testAppBaseURL + "/api/v1/settings/general")
	ctx.Request.Header.SetContentType("application/json")
	ctx.Request.SetBodyString(`{"app.root_url":"http://localhost:9000","app.force_2fa_grace_hours":-1}`)
	r := &fastglue.Request{RequestCtx: ctx, Context: app}
	if err := handleUpdateGeneralSettings(r); err != nil {
		t.Fatal(err)
	}
	if got := ctx.Response.StatusCode(); got != fasthttp.StatusBadRequest {
		t.Fatalf("negative grace status = %d, want %d", got, fasthttp.StatusBadRequest)
	}
	if body := string(ctx.Response.Body()); body == "" || body == `"admin.general.force2FAGraceHours.description"` {
		t.Fatalf("negative grace body = %s", body)
	}
}
