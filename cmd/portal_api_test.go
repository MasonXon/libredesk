package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	activitylog "github.com/abhinavxd/libredesk/internal/activity_log"
	authpkg "github.com/abhinavxd/libredesk/internal/auth"
	amodels "github.com/abhinavxd/libredesk/internal/auth/models"
	"github.com/abhinavxd/libredesk/internal/conversation"
	"github.com/abhinavxd/libredesk/internal/helpcenter"
	"github.com/abhinavxd/libredesk/internal/inbox"
	"github.com/abhinavxd/libredesk/internal/media"
	notifier "github.com/abhinavxd/libredesk/internal/notification"
	"github.com/abhinavxd/libredesk/internal/setting"
	tmpl "github.com/abhinavxd/libredesk/internal/template"
	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/abhinavxd/libredesk/internal/user"
	"github.com/abhinavxd/libredesk/internal/ws"
	"github.com/alicebob/miniredis/v2"
	"github.com/jmoiron/sqlx"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
	"github.com/redis/go-redis/v9"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
	"github.com/zerodha/logf"
)

type portalAPIFixture struct {
	app           *App
	db            *sqlx.DB
	mr            *miniredis.Miniredis
	t             *testing.T
	emailMessages <-chan notifier.Message
}

func newPortalAPIFixture(t *testing.T, dbName string) portalAPIFixture {
	t.Helper()
	db := testutil.NewDB(t, dbName)
	lo := logf.New(logf.Opts{Writer: io.Discard})
	lcl := testutil.NewI18n(t)
	fs, err := stuffbin.NewLocalFS("/", "../i18n:i18n", "../static:static")
	if err != nil {
		t.Fatalf("creating test filesystem: %v", err)
	}
	mr := miniredis.RunT(t)
	rd := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rd.Close() })
	auth, err := authpkg.New(authpkg.Config{SessionLifetime: time.Hour, SigningKey: testCSRFSigningKey}, lcl, rd, &lo, nil /** dialControl **/)
	if err != nil {
		t.Fatal(err)
	}
	users, err := user.New(lcl, user.Opts{DB: db, Lo: &lo, EncryptionKey: "0123456789abcdef0123456789abcdef"})
	if err != nil {
		t.Fatal(err)
	}
	mediaMgr, err := media.New(media.Opts{Store: portalAPIMediaStore{}, Lo: &lo, DB: db, I18n: lcl, RootURL: func() string { return testAppBaseURL }})
	if err != nil {
		t.Fatal(err)
	}
	conversations, err := conversation.New(
		ws.NewHub(&lo, nil), lcl, nil /** slaStore **/, nil /** statusStore **/, nil, /** priorityStore **/
		nil /** inboxStore **/, nil /** userStore **/, nil /** teamStore **/, mediaMgr, nil, /** settingsStore **/
		nil /** csatStore **/, nil /** automation **/, nil /** template **/, nil, /** webhook **/
		nil /** dispatcher **/, conversation.Opts{DB: db, Lo: &lo})
	if err != nil {
		t.Fatal(err)
	}
	settings, err := setting.New(setting.Opts{DB: db, Lo: &lo})
	if err != nil {
		t.Fatal(err)
	}
	inboxes, err := inbox.New(&lo, db, lcl, "01234567890123456789012345678901")
	if err != nil {
		t.Fatal(err)
	}
	activities, err := activitylog.New(activitylog.Opts{DB: db, Lo: &lo, I18n: lcl})
	if err != nil {
		t.Fatal(err)
	}
	app := &App{auth: auth, user: users, activityLog: activities, conversation: conversations, setting: settings, inbox: inboxes, redis: rd, i18n: lcl, lo: &lo, fs: fs, wsHub: ws.NewHub(&lo, nil)}
	app.consts.Store(&constants{PortalEnabled: true, AppBaseURL: testAppBaseURL})
	funcMap := getTmplFuncs(app.consts.Load().(*constants), lcl, fs)
	emailTpls, err := stuffbin.ParseTemplatesGlob(funcMap, fs, "/static/email-templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	app.tmpl, err = tmpl.New(&lo, db, nil, emailTpls, funcMap, lcl)
	if err != nil {
		t.Fatal(err)
	}
	emailProvider := &recordingEmailProvider{sent: make(chan notifier.Message, 32)}
	outbound := notifier.NewService(map[string]notifier.Notifier{notifier.ProviderEmail: emailProvider}, 1, 32, &lo)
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
	app.notifier = outbound

	original := ko
	t.Cleanup(func() { ko = original })
	ko = koanf.New(".")
	if err := ko.Set("app.lang", "en-US"); err != nil {
		t.Fatal(err)
	}
	return portalAPIFixture{app: app, db: db, mr: mr, t: t, emailMessages: emailProvider.sent}
}

func (f portalAPIFixture) newUser(t *testing.T, typ, email string, enabled bool, password string) int {
	t.Helper()
	var id int
	err := f.db.Get(&id,
		`INSERT INTO users (type, email, first_name, last_name, enabled, "password", "password_set")
		 VALUES ($1, $2, 'Test', '', $3, NULLIF($4, ''), ($4 <> '')) RETURNING id`,
		typ, email, enabled, password)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (f portalAPIFixture) request(method, uri, body string, cookies map[string]string, csrf string) *fastglue.Request {
	ctx := &fasthttp.RequestCtx{}
	ctx.Init(&fasthttp.Request{}, nil /** remoteAddr **/, nil /** logger **/)
	ctx.Request.Header.SetMethod(method)
	ctx.Request.SetRequestURI(uri)
	if body != "" {
		ctx.Request.Header.SetContentType("application/json")
		ctx.Request.SetBodyString(body)
	}
	for name, value := range cookies {
		ctx.Request.Header.SetCookie(name, value)
	}
	if csrf == "csrf" {
		csrf = signedCSRFToken(f.t, f.app, cookies["libredesk_session"])
	}
	if csrf != "" {
		ctx.Request.Header.SetCookie("csrf_token", csrf)
		ctx.Request.Header.Set("X-CSRFTOKEN", csrf)
	}
	return &fastglue.Request{RequestCtx: ctx, Context: f.app}
}

func portalAPIHandler(h fastglue.FastRequestHandler) fastglue.FastRequestHandler {
	return portalEnabled(portalCSRF(h))
}

func requireStatus(t *testing.T, r *fastglue.Request, want int) {
	t.Helper()
	if got := r.RequestCtx.Response.StatusCode(); got != want {
		t.Fatalf("status = %d, want %d; body=%s", got, want, r.RequestCtx.Response.Body())
	}
}

func responseCookie(t *testing.T, r *fastglue.Request, key string) string {
	t.Helper()
	var cookie fasthttp.Cookie
	cookie.SetKey(key)
	if !r.RequestCtx.Response.Header.Cookie(&cookie) {
		t.Fatalf("missing %s cookie", key)
	}
	return string(cookie.Value())
}

func TestPortalAPILoginSessionRotatesCSRFCookie(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_api_csrf_rotation")
	f.newUser(t, "contact", "rotate@example.com", true, "")
	found, err := f.app.user.GetContactByEmail("rotate@example.com")
	if err != nil {
		t.Fatal(err)
	}
	contact, err := f.app.user.Get(found.ID, "", []string{"contact"})
	if err != nil {
		t.Fatal(err)
	}

	before := "csrf-before-portal-api-login"
	r := f.request("POST", testAppBaseURL+"/api/v1/portal/login/verify", "", map[string]string{"csrf_token": before}, "")
	if err := savePortalLoginSession(f.app, r, contact); err != nil {
		t.Fatal(err)
	}
	if token := responseCookie(t, r, "csrf_token"); token == "" || token == before {
		t.Fatalf("portal login did not rotate the csrf token: %q", token)
	}
}

func TestPortalAPILoginVerifyCreatesSharedSession(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_api_verify")
	contactID := f.newUser(t, "contact", "jane@example.com", true, "")
	f.enableTOTP(t, contactID)
	if err := f.app.redis.Set(t.Context(), portalOTPPrefix+"jane@example.com", `{"code":"123456"}`, portalOTPTTL).Err(); err != nil {
		t.Fatal(err)
	}

	r := f.request("POST", testAppBaseURL+"/api/v1/portal/login/verify",
		`{"email":" Jane@Example.com ","code":"123456"}`, nil, "csrf")
	if err := portalAPIHandler(handlePortalLoginVerify)(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)

	var challengeBody struct {
		Data struct {
			TwoFactorRequired bool   `json:"two_factor_required"`
			Challenge         string `json:"challenge"`
			UserType          string `json:"user_type"`
		} `json:"data"`
	}
	if err := json.Unmarshal(r.RequestCtx.Response.Body(), &challengeBody); err != nil {
		t.Fatal(err)
	}
	if !challengeBody.Data.TwoFactorRequired || challengeBody.Data.Challenge == "" || challengeBody.Data.UserType != "contact" {
		t.Fatalf("login did not start a contact TOTP challenge: %s", r.RequestCtx.Response.Body())
	}
	if len(r.RequestCtx.Response.Header.PeekCookie("libredesk_session")) > 0 {
		t.Fatal("session cookie issued before the second factor")
	}

	verify := f.request("POST", testAppBaseURL+"/api/v1/portal/login/2fa",
		`{"challenge":"`+challengeBody.Data.Challenge+`","code":"`+currentTOTPCode(t)+`"}`, nil, "csrf")
	if err := portalAPIHandler(handlePortalLogin2FA)(verify); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, verify, fasthttp.StatusOK)

	var body struct {
		Data struct {
			User       portalJSONUser `json:"user"`
			RedirectTo string         `json:"redirect_to"`
		} `json:"data"`
	}
	if err := json.Unmarshal(verify.RequestCtx.Response.Body(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Data.User.ID != contactID || body.Data.User.Type != "contact" || body.Data.RedirectTo != "/portal" {
		t.Fatalf("unexpected response: %+v", body.Data)
	}

	sessionCookie := responseCookie(t, verify, "libredesk_session")
	user, err := f.app.auth.ValidateSession(f.request("GET", testAppBaseURL+"/", "", map[string]string{"libredesk_session": sessionCookie}, ""))
	if err != nil || user.ID != contactID || user.Type != "contact" {
		t.Fatalf("shared session user=%+v err=%v", user, err)
	}
}

func TestPortalAPILoginVerifyRejectsContactWithoutTOTP(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_api_no_totp")
	f.newUser(t, "contact", "no-totp@example.com", true, "")
	if portalShouldSendLoginCode(f.app, "no-totp@example.com") {
		t.Fatal("contact without TOTP would receive a login code")
	}
	send := f.request("POST", testAppBaseURL+"/api/v1/portal/login/code", `{"email":"no-totp@example.com"}`, nil, "csrf")
	if err := portalAPIHandler(handlePortalLoginCode)(send); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, send, fasthttp.StatusForbidden)
	if !bytes.Contains(send.RequestCtx.Response.Body(), []byte(f.app.i18n.T("portal.emailCodeUnavailable"))) {
		t.Fatalf("unexpected send response: %s", send.RequestCtx.Response.Body())
	}
	if f.mr.Exists(portalOTPPrefix + "no-totp@example.com") {
		t.Fatal("contact without TOTP received an OTP")
	}

	if err := f.app.redis.Set(t.Context(), portalOTPPrefix+"no-totp@example.com", `{"code":"123456"}`, portalOTPTTL).Err(); err != nil {
		t.Fatal(err)
	}
	verify := f.request("POST", testAppBaseURL+"/api/v1/portal/login/verify",
		`{"email":"no-totp@example.com","code":"123456"}`, nil, "csrf")
	if err := portalAPIHandler(handlePortalLoginVerify)(verify); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, verify, fasthttp.StatusForbidden)
	if !bytes.Contains(verify.RequestCtx.Response.Body(), []byte(f.app.i18n.T("portal.emailCodeUnavailable"))) {
		t.Fatalf("unexpected verify response: %s", verify.RequestCtx.Response.Body())
	}
	if len(verify.RequestCtx.Response.Header.PeekCookie("libredesk_session")) > 0 {
		t.Fatal("contact without TOTP received a session cookie")
	}
}

func TestPortalAPILoginVerifyAgentCreatesAgentChallenge(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_api_agent")
	agentID := f.newUser(t, "agent", "agent@example.com", true, "")
	f.enableTOTP(t, agentID)
	if !portalShouldSendLoginCode(f.app, "agent@example.com") {
		t.Fatal("agent with TOTP should receive a login code")
	}
	if err := f.app.redis.Set(t.Context(), portalOTPPrefix+"agent@example.com", `{"code":"123456"}`, portalOTPTTL).Err(); err != nil {
		t.Fatal(err)
	}

	r := f.request("POST", testAppBaseURL+"/api/v1/portal/login/verify", `{"email":"agent@example.com","code":"123456"}`, nil, "csrf")
	if err := portalAPIHandler(handlePortalLoginVerify)(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)
	if len(r.RequestCtx.Response.Header.PeekCookie("libredesk_session")) > 0 {
		t.Fatal("agent received a session cookie before the TOTP step")
	}

	var challengeBody struct {
		Data struct {
			TwoFactorRequired bool   `json:"two_factor_required"`
			Challenge         string `json:"challenge"`
			UserType          string `json:"user_type"`
		} `json:"data"`
	}
	if err := json.Unmarshal(r.RequestCtx.Response.Body(), &challengeBody); err != nil {
		t.Fatal(err)
	}
	if !challengeBody.Data.TwoFactorRequired || challengeBody.Data.Challenge == "" || challengeBody.Data.UserType != "agent" {
		t.Fatalf("agent email code did not start an agent TOTP challenge: %s", r.RequestCtx.Response.Body())
	}

	verify := f.request("POST", testAppBaseURL+"/api/v1/auth/login/2fa",
		`{"challenge":"`+challengeBody.Data.Challenge+`","code":"`+currentTOTPCode(t)+`"}`, nil, "")
	if err := sessionLogin(handleLogin2FA)(verify); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, verify, fasthttp.StatusOK)

	var loginBody struct {
		Data struct {
			ID   int    `json:"id"`
			Type string `json:"type"`
		} `json:"data"`
	}
	if err := json.Unmarshal(verify.RequestCtx.Response.Body(), &loginBody); err != nil {
		t.Fatal(err)
	}
	if loginBody.Data.ID != agentID || loginBody.Data.Type != "agent" {
		t.Fatalf("unexpected agent login response: %s", verify.RequestCtx.Response.Body())
	}
	sessionCookie := responseCookie(t, verify, "libredesk_session")
	sessionUser, err := f.app.auth.ValidateSession(f.request("GET", testAppBaseURL+"/", "", map[string]string{"libredesk_session": sessionCookie}, ""))
	if err != nil || sessionUser.ID != agentID || sessionUser.Type != "agent" {
		t.Fatalf("agent session user=%+v err=%v", sessionUser, err)
	}
}

func TestPortalAPILoginVerifyRejectsDisabledContact(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_api_disabled")
	f.newUser(t, "contact", "disabled@example.com", false, "")
	send := f.request("POST", testAppBaseURL+"/api/v1/portal/login/code", `{"email":"disabled@example.com"}`, nil, "csrf")
	if err := portalAPIHandler(handlePortalLoginCode)(send); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, send, fasthttp.StatusForbidden)
	if !bytes.Contains(send.RequestCtx.Response.Body(), []byte(f.app.i18n.T("portal.emailCodeUnavailable"))) {
		t.Fatalf("unexpected send response: %s", send.RequestCtx.Response.Body())
	}
	if f.mr.Exists(portalOTPPrefix + "disabled@example.com") {
		t.Fatal("disabled contact received an OTP")
	}
	if err := f.app.redis.Set(t.Context(), portalOTPPrefix+"disabled@example.com", `{"code":"123456"}`, portalOTPTTL).Err(); err != nil {
		t.Fatal(err)
	}

	r := f.request("POST", testAppBaseURL+"/api/v1/portal/login/verify", `{"email":"disabled@example.com","code":"123456"}`, nil, "csrf")
	if err := portalAPIHandler(handlePortalLoginVerify)(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusForbidden)
	if !bytes.Contains(r.RequestCtx.Response.Body(), []byte(f.app.i18n.T("portal.emailCodeUnavailable"))) {
		t.Fatalf("unexpected verify response: %s", r.RequestCtx.Response.Body())
	}
}

func TestPortalAPISelfRegistrationDisabledSkipsUnknownContact(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_api_self_registration_off")
	const email = "new@example.com"

	if portalShouldSendLoginCode(f.app, email) {
		t.Fatal("unknown contact would receive a login code while self-registration is off")
	}

	send := f.request("POST", testAppBaseURL+"/api/v1/portal/login/code", `{"email":"new@example.com"}`, nil, "csrf")
	if err := portalAPIHandler(handlePortalLoginCode)(send); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, send, fasthttp.StatusForbidden)
	if !bytes.Contains(send.RequestCtx.Response.Body(), []byte(f.app.i18n.T("portal.emailCodeUnavailable"))) {
		t.Fatalf("unexpected send response: %s", send.RequestCtx.Response.Body())
	}
	if f.mr.Exists(portalOTPPrefix + email) {
		t.Fatal("unknown contact received an OTP while self-registration is off")
	}
	if f.mr.Exists(portalOTPResendPrefix + email) {
		t.Fatal("resend reservation was not released")
	}
	if sends, err := f.mr.Get(portalOTPSendsPrefix + email); err == nil && sends != "0" {
		t.Fatalf("send counter = %s, want 0", sends)
	}

	if err := f.app.redis.Set(t.Context(), portalOTPPrefix+email, `{"code":"123456"}`, portalOTPTTL).Err(); err != nil {
		t.Fatal(err)
	}
	verify := f.request("POST", testAppBaseURL+"/api/v1/portal/login/verify", `{"email":"new@example.com","code":"123456"}`, nil, "csrf")
	if err := portalAPIHandler(handlePortalLoginVerify)(verify); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, verify, fasthttp.StatusForbidden)
	if !bytes.Contains(verify.RequestCtx.Response.Body(), []byte(f.app.i18n.T("portal.emailCodeUnavailable"))) {
		t.Fatalf("unexpected verify response: %s", verify.RequestCtx.Response.Body())
	}
	if len(verify.RequestCtx.Response.Header.Peek("Set-Cookie")) > 0 {
		t.Fatalf("unknown contact received a session cookie: %s", verify.RequestCtx.Response.Header.Peek("Set-Cookie"))
	}
	var contacts int
	if err := f.db.Get(&contacts, `SELECT COUNT(*) FROM users WHERE email = $1`, email); err != nil {
		t.Fatal(err)
	}
	if contacts != 0 {
		t.Fatalf("self-registration off created %d contacts", contacts)
	}
}

func TestPortalAPISelfRegistrationEnabledDoesNotCreateEmailCodeContact(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_api_self_registration_on")
	const email = "new@example.com"
	f.app.consts.Store(&constants{PortalEnabled: true, PortalSelfRegistrationEnabled: true, AppBaseURL: testAppBaseURL})

	if portalShouldSendLoginCode(f.app, email) {
		t.Fatal("unknown contact would receive a login code while self-registration is on")
	}
	send := f.request("POST", testAppBaseURL+"/api/v1/portal/login/code", `{"email":"new@example.com"}`, nil, "csrf")
	if err := portalAPIHandler(handlePortalLoginCode)(send); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, send, fasthttp.StatusForbidden)
	if !bytes.Contains(send.RequestCtx.Response.Body(), []byte(f.app.i18n.T("portal.emailCodeUnavailable"))) {
		t.Fatalf("unexpected send response: %s", send.RequestCtx.Response.Body())
	}
	if f.mr.Exists(portalOTPPrefix + email) {
		t.Fatal("unknown contact received an OTP")
	}
	if f.mr.Exists(portalOTPResendPrefix + email) {
		t.Fatal("resend reservation was not released")
	}
	if sends, err := f.mr.Get(portalOTPSendsPrefix + email); err == nil && sends != "0" {
		t.Fatalf("send counter = %s, want 0", sends)
	}

	if err := f.app.redis.Set(t.Context(), portalOTPPrefix+email, `{"code":"123456"}`, portalOTPTTL).Err(); err != nil {
		t.Fatal(err)
	}
	verify := f.request("POST", testAppBaseURL+"/api/v1/portal/login/verify", `{"email":"new@example.com","code":"123456"}`, nil, "csrf")
	if err := portalAPIHandler(handlePortalLoginVerify)(verify); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, verify, fasthttp.StatusForbidden)
	if !bytes.Contains(verify.RequestCtx.Response.Body(), []byte(f.app.i18n.T("portal.emailCodeUnavailable"))) {
		t.Fatalf("unexpected verify response: %s", verify.RequestCtx.Response.Body())
	}
	if len(verify.RequestCtx.Response.Header.PeekCookie("libredesk_session")) > 0 {
		t.Fatal("unknown contact received a session cookie")
	}

	var contacts int
	if err := f.db.Get(&contacts, `SELECT COUNT(*) FROM users WHERE email = $1`, email); err != nil {
		t.Fatal(err)
	}
	if contacts != 0 {
		t.Fatalf("email code login created %d contacts, want 0", contacts)
	}
}

func TestPortalAPILoginVerifyAttemptLimit(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_api_attempts")
	f.newUser(t, "contact", "jane@example.com", true, "")
	if err := f.app.redis.Set(t.Context(), portalOTPPrefix+"jane@example.com", `{"code":"123456","attempts":2}`, portalOTPTTL).Err(); err != nil {
		t.Fatal(err)
	}

	wrong := f.request("POST", testAppBaseURL+"/api/v1/portal/login/verify", `{"email":"jane@example.com","code":"000000"}`, nil, "csrf")
	if err := portalAPIHandler(handlePortalLoginVerify)(wrong); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, wrong, fasthttp.StatusBadRequest)

	// The third wrong guess exhausts the code, so the correct one no longer works.
	right := f.request("POST", testAppBaseURL+"/api/v1/portal/login/verify", `{"email":"jane@example.com","code":"123456"}`, nil, "csrf")
	if err := portalAPIHandler(handlePortalLoginVerify)(right); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, right, fasthttp.StatusBadRequest)
}

func TestPortalAPILoginVerifyRequiresCSRF(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_api_csrf")
	r := f.request("POST", testAppBaseURL+"/api/v1/portal/login/verify", `{"email":"jane@example.com","code":"123456"}`, nil, "")
	if err := portalAPIHandler(handlePortalLoginVerify)(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusForbidden)
}

func TestPortalLoginEndpointsRequireJSONAndCSRF(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_login_endpoint_hardening")
	endpoints := []struct {
		name    string
		path    string
		handler fastglue.FastRequestHandler
	}{
		{"code", "/api/v1/portal/login/code", portalAPIHandler(handlePortalLoginCode)},
		{"verify", "/api/v1/portal/login/verify", portalAPIHandler(handlePortalLoginVerify)},
		{"2FA", "/api/v1/portal/login/2fa", portalAPIHandler(handlePortalLogin2FA)},
	}
	for _, endpoint := range endpoints {
		t.Run(endpoint.name, func(t *testing.T) {
			r := f.request("POST", testAppBaseURL+endpoint.path, `{"email":"jane@example.com","code":"123456"}`, nil, "csrf")
			r.RequestCtx.Request.Header.SetContentType("application/x-www-form-urlencoded")
			r.RequestCtx.Request.Header.Set("Origin", testAppBaseURL)
			if err := endpoint.handler(r); err != nil {
				t.Fatal(err)
			}
			requireStatus(t, r, fasthttp.StatusUnsupportedMediaType)

			for _, csrf := range []string{"", "wrong"} {
				r := f.request("POST", testAppBaseURL+endpoint.path, `{"email":"jane@example.com","code":"123456"}`, nil, csrf)
				if csrf == "wrong" {
					r.RequestCtx.Request.Header.Set("X-CSRFTOKEN", "other")
				}
				if err := endpoint.handler(r); err != nil {
					t.Fatal(err)
				}
				requireStatus(t, r, fasthttp.StatusForbidden)
			}
		})
	}
}

func TestPortalAPILoginCodeRejectsInvalidEmail(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_api_email")
	r := f.request("POST", testAppBaseURL+"/api/v1/portal/login/code", `{"email":"not-an-email"}`, nil, "csrf")
	if err := portalAPIHandler(handlePortalLoginCode)(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusBadRequest)
}

func TestPortalAPILoginCodeHonorsSendCapAndResendThrottle(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_api_sends")

	if err := f.app.redis.Set(t.Context(), portalOTPSendsPrefix+"capped@example.com", 3, portalOTPSendsTTL).Err(); err != nil {
		t.Fatal(err)
	}
	capped := f.request("POST", testAppBaseURL+"/api/v1/portal/login/code", `{"email":"capped@example.com"}`, nil, "csrf")
	if err := portalAPIHandler(handlePortalLoginCode)(capped); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, capped, fasthttp.StatusTooManyRequests)

	// A held resend reservation answers success without sending anything new.
	if err := f.app.redis.Set(t.Context(), portalOTPResendPrefix+"throttled@example.com", "held", portalOTPResendTTL).Err(); err != nil {
		t.Fatal(err)
	}
	throttled := f.request("POST", testAppBaseURL+"/api/v1/portal/login/code", `{"email":"throttled@example.com"}`, nil, "csrf")
	if err := portalAPIHandler(handlePortalLoginCode)(throttled); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, throttled, fasthttp.StatusOK)
}

func TestPortalAPISessionReportsRole(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_api_session")
	contactID := f.newUser(t, "contact", "jane@example.com", true, "")
	agentID := f.newUser(t, "agent", "agent@example.com", true, "")

	anonymous := f.request("GET", testAppBaseURL+"/api/v1/portal/session", "", nil, "")
	if err := portalEnabled(handlePortalSession)(anonymous); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, anonymous, fasthttp.StatusOK)
	if !jsonHasField(t, anonymous, "authenticated", false) {
		t.Fatalf("anonymous session reported as authenticated: %s", anonymous.RequestCtx.Response.Body())
	}

	save := func(id int, typ string) string {
		t.Helper()
		r := f.request("GET", testAppBaseURL+"/", "", nil, "")
		if _, err := f.app.auth.SaveSession(amodels.User{ID: id, Type: typ}, r); err != nil {
			t.Fatal(err)
		}
		return responseCookie(t, r, "libredesk_session")
	}

	check := func(cookie, wantType string, wantID int) {
		t.Helper()
		r := f.request("GET", testAppBaseURL+"/api/v1/portal/session", "", map[string]string{"libredesk_session": cookie}, "")
		if err := portalEnabled(handlePortalSession)(r); err != nil {
			t.Fatal(err)
		}
		requireStatus(t, r, fasthttp.StatusOK)
		var body struct {
			Data struct {
				Authenticated bool           `json:"authenticated"`
				User          portalJSONUser `json:"user"`
				RedirectTo    string         `json:"redirect_to"`
			} `json:"data"`
		}
		if err := json.Unmarshal(r.RequestCtx.Response.Body(), &body); err != nil {
			t.Fatal(err)
		}
		if !body.Data.Authenticated || body.Data.User.ID != wantID || body.Data.User.Type != wantType {
			t.Fatalf("session = %+v, want type %s id %d", body.Data, wantType, wantID)
		}
	}
	check(save(contactID, "contact"), "contact", contactID)
	check(save(agentID, "agent"), "agent", agentID)
}

func (f portalAPIFixture) session(t *testing.T, id int, typ string) string {
	t.Helper()
	r := f.request("GET", testAppBaseURL+"/", "", nil, "")
	if _, err := f.app.auth.SaveSession(amodels.User{ID: id, Type: typ}, r); err != nil {
		t.Fatal(err)
	}
	return responseCookie(t, r, "libredesk_session")
}

func (f portalAPIFixture) conversation(t *testing.T, contactID int, subject string) (int, string, string) {
	t.Helper()
	inboxID := 0
	if err := f.db.Get(&inboxID, `SELECT id FROM inboxes WHERE channel = 'email' LIMIT 1`); err != nil {
		if _, insertErr := f.db.Exec(`INSERT INTO inboxes (name, channel) VALUES ('Support', 'email')`); insertErr != nil {
			t.Fatal(insertErr)
		}
		if err := f.db.Get(&inboxID, `SELECT id FROM inboxes WHERE channel = 'email' LIMIT 1`); err != nil {
			t.Fatal(err)
		}
	}
	var (
		id   int
		uuid string
		ref  string
	)
	if err := f.db.QueryRow(`INSERT INTO conversations (contact_id, inbox_id, subject, status_id)
		VALUES ($1, $2, $3, (SELECT id FROM conversation_statuses LIMIT 1)) RETURNING id, uuid, reference_number`,
		contactID, inboxID, subject).Scan(&id, &uuid, &ref); err != nil {
		t.Fatal(err)
	}
	return id, uuid, ref
}

func (f portalAPIFixture) message(t *testing.T, conversationID, senderID int, senderType, typ, content string, private bool, meta string) {
	t.Helper()
	if meta == "" {
		meta = "{}"
	}
	if _, err := f.db.Exec(`INSERT INTO conversation_messages
		(conversation_id, sender_id, sender_type, type, status, private, content, text_content, content_type, meta, created_at)
		VALUES ($1, $2, $3, $4, 'sent', $5, $6, $6, 'text', $7, NOW())`,
		conversationID, senderID, senderType, typ, private, content, meta); err != nil {
		t.Fatal(err)
	}
}

func TestPortalSPARoutes(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_spa_routes")
	dir := t.TempDir()
	index := []byte(`<!doctype html><html><body><div id="app"></div></body></html>`)
	if err := os.WriteFile(filepath.Join(dir, "index.html"), index, 0o600); err != nil {
		t.Fatal(err)
	}
	fs, err := stuffbin.NewLocalFS("/", dir+":frontend/dist/main")
	if err != nil {
		t.Fatal(err)
	}
	f.app.fs = fs

	for _, uri := range []string{
		"/portal",
		"/portal/login",
		"/portal/verify",
		"/portal/tickets",
		"/portal/tickets/new",
		"/portal/tickets/123",
	} {
		t.Run(uri, func(t *testing.T) {
			r := f.request("GET", testAppBaseURL+uri, "", nil, "")
			if err := portalEnabled(serveIndexPage)(r); err != nil {
				t.Fatal(err)
			}
			requireStatus(t, r, fasthttp.StatusOK)
			if got := string(r.RequestCtx.Response.Header.ContentType()); !strings.HasPrefix(got, "text/html") {
				t.Fatalf("content type = %q, want text/html", got)
			}
			body := string(r.RequestCtx.Response.Body())
			if !strings.Contains(body, `id="app"`) {
				t.Fatalf("portal route did not serve the SPA shell: %s", body)
			}
			if strings.Contains(body, "pt-auth-card") {
				t.Fatalf("portal route still renders the legacy template: %s", body)
			}
		})
	}
}

func TestPortalDataAPIRequiresContactSession(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_data_auth")
	contactID := f.newUser(t, "contact", "jane@example.com", true, "")
	agentID := f.newUser(t, "agent", "agent@example.com", true, "")

	call := func(cookie string) *fastglue.Request {
		r := f.request("GET", testAppBaseURL+"/api/v1/portal/tickets", "", nil, "")
		if cookie != "" {
			r.RequestCtx.Request.Header.SetCookie("libredesk_session", cookie)
		}
		if err := portalEnabled(portalContactAuth(handlePortalDataTickets))(r); err != nil {
			t.Fatal(err)
		}
		return r
	}

	requireStatus(t, call(""), fasthttp.StatusUnauthorized)
	requireStatus(t, call(f.session(t, agentID, "agent")), fasthttp.StatusForbidden)
	requireStatus(t, call(f.session(t, contactID, "contact")), fasthttp.StatusOK)
}

func TestPortalDataAPIScopesTicketsToContact(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_data_scope")
	contactA := f.newUser(t, "contact", "a@example.com", true, "")
	contactB := f.newUser(t, "contact", "b@example.com", true, "")
	f.conversation(t, contactA, "Mine")
	_, _, otherRef := f.conversation(t, contactB, "Theirs")

	list := f.request("GET", testAppBaseURL+"/api/v1/portal/tickets", "", map[string]string{"libredesk_session": f.session(t, contactA, "contact")}, "")
	if err := portalEnabled(portalContactAuth(handlePortalDataTickets))(list); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, list, fasthttp.StatusOK)
	var body struct {
		Data struct {
			Tickets []portalTicketDTO `json:"tickets"`
		} `json:"data"`
	}
	if err := json.Unmarshal(list.RequestCtx.Response.Body(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Data.Tickets) != 1 || body.Data.Tickets[0].Subject != "Mine" {
		t.Fatalf("tickets = %+v, want only the caller's ticket", body.Data.Tickets)
	}

	detail := f.request("GET", testAppBaseURL+"/api/v1/portal/tickets/"+otherRef, "", map[string]string{"libredesk_session": f.session(t, contactA, "contact")}, "")
	detail.RequestCtx.SetUserValue("number", otherRef)
	if err := portalEnabled(portalContactAuth(handlePortalDataTicket))(detail); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, detail, fasthttp.StatusNotFound)
}

func TestPortalDataAPIHidesPrivateAndContinuityMessages(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_data_messages")
	contactID := f.newUser(t, "contact", "jane@example.com", true, "")
	agentID := f.newUser(t, "agent", "agent@example.com", true, "")
	conversationID, _, ref := f.conversation(t, contactID, "Help")
	f.message(t, conversationID, contactID, "contact", "incoming", "hello", false, "")
	f.message(t, conversationID, agentID, "agent", "outgoing", "visible reply", false, "")
	f.message(t, conversationID, agentID, "agent", "outgoing", "private secret", true, "")
	f.message(t, conversationID, agentID, "agent", "outgoing", "email copy", false, `{"continuity_email":true}`)

	r := f.request("GET", testAppBaseURL+"/api/v1/portal/tickets/"+ref, "", map[string]string{"libredesk_session": f.session(t, contactID, "contact")}, "")
	r.RequestCtx.SetUserValue("number", ref)
	if err := portalEnabled(portalContactAuth(handlePortalDataTicket))(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)
	raw := string(r.RequestCtx.Response.Body())
	for _, hidden := range []string{"private secret", "email copy"} {
		if strings.Contains(raw, hidden) {
			t.Fatalf("response leaked %q: %s", hidden, raw)
		}
	}
	for _, visible := range []string{"hello", "visible reply"} {
		if !strings.Contains(raw, visible) {
			t.Fatalf("response missing %q: %s", visible, raw)
		}
	}
}

func TestPortalDataAPIMutationsRequireCSRF(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_data_csrf")
	contactID := f.newUser(t, "contact", "jane@example.com", true, "")
	_, _, ref := f.conversation(t, contactID, "Help")
	cookie := f.session(t, contactID, "contact")

	r := f.request("POST", testAppBaseURL+"/api/v1/portal/tickets/"+ref+"/reply", "message=hi", map[string]string{"libredesk_session": cookie}, "")
	r.RequestCtx.SetUserValue("number", ref)
	if err := portalEnabled(portalCSRF(portalContactAuth(handlePortalDataReply)))(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusForbidden)
}

func TestPortalDataAPISearchScopesTicketsToContact(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_data_search")
	contactA := f.newUser(t, "contact", "a@example.com", true, "")
	contactB := f.newUser(t, "contact", "b@example.com", true, "")
	f.conversation(t, contactA, "Billing issue")
	f.conversation(t, contactA, "Login problem")
	f.conversation(t, contactB, "Billing secret")

	r := f.request("GET", testAppBaseURL+"/api/v1/portal/search?query=billing", "", map[string]string{"libredesk_session": f.session(t, contactA, "contact")}, "")
	if err := portalEnabled(portalContactAuth(handlePortalDataSearch))(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)
	var body struct {
		Data struct {
			Tickets []portalTicketDTO `json:"tickets"`
		} `json:"data"`
	}
	if err := json.Unmarshal(r.RequestCtx.Response.Body(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Data.Tickets) != 1 || body.Data.Tickets[0].Subject != "Billing issue" {
		t.Fatalf("tickets = %+v, want only the caller's billing ticket", body.Data.Tickets)
	}
}

func TestPortalDataAPISearchTreatsWildcardsLiterally(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_data_search_wildcards")
	contactA := f.newUser(t, "contact", "a@example.com", true, "")
	contactB := f.newUser(t, "contact", "b@example.com", true, "")
	for _, subject := range []string{"Refund 100% approved", "Refund 1000 approved", "Login_error", "LoginXerror"} {
		f.conversation(t, contactA, subject)
	}
	f.conversation(t, contactB, "Refund 100% secret")
	cookie := f.session(t, contactA, "contact")

	search := func(query string) []portalTicketDTO {
		t.Helper()
		r := f.request("GET", testAppBaseURL+"/api/v1/portal/search?query="+url.QueryEscape(query), "", map[string]string{"libredesk_session": cookie}, "")
		if err := portalEnabled(portalContactAuth(handlePortalDataSearch))(r); err != nil {
			t.Fatal(err)
		}
		requireStatus(t, r, fasthttp.StatusOK)
		var body struct {
			Data struct {
				Tickets []portalTicketDTO `json:"tickets"`
			} `json:"data"`
		}
		if err := json.Unmarshal(r.RequestCtx.Response.Body(), &body); err != nil {
			t.Fatal(err)
		}
		return body.Data.Tickets
	}

	for _, tt := range []struct {
		query string
		want  string
	}{
		{"100%", "Refund 100% approved"},
		{"_", "Login_error"},
	} {
		t.Run(tt.query, func(t *testing.T) {
			tickets := search(tt.query)
			if len(tickets) != 1 || tickets[0].Subject != tt.want {
				t.Fatalf("tickets = %+v, want only %q", tickets, tt.want)
			}
		})
	}
}

func TestPortalDataAPIAccountUpdatesOwnProfile(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_data_account")
	contactID := f.newUser(t, "contact", "jane@example.com", true, "")
	cookie := f.session(t, contactID, "contact")
	csrf := signedCSRFToken(t, f.app, cookie)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("first_name", "Janet"); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("last_name", "Doe"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	ctx := &fasthttp.RequestCtx{}
	ctx.Init(&fasthttp.Request{}, nil, nil)
	ctx.Request.Header.SetMethod("PUT")
	ctx.Request.SetRequestURI(testAppBaseURL + "/api/v1/portal/me")
	ctx.Request.Header.SetContentType(writer.FormDataContentType())
	ctx.Request.SetBody(body.Bytes())
	ctx.Request.Header.SetCookie("libredesk_session", cookie)
	ctx.Request.Header.SetCookie("csrf_token", csrf)
	ctx.Request.Header.Set("X-CSRFTOKEN", csrf)
	r := &fastglue.Request{RequestCtx: ctx, Context: f.app}

	if err := portalEnabled(portalCSRF(portalContactAuth(handlePortalDataUpdateAccount)))(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)

	var first, last, email string
	if err := f.db.QueryRow(`SELECT first_name, last_name, email FROM users WHERE id = $1`, contactID).Scan(&first, &last, &email); err != nil {
		t.Fatal(err)
	}
	if first != "Janet" || last != "Doe" || email != "jane@example.com" {
		t.Fatalf("profile = %q %q %q, want Janet Doe jane@example.com", first, last, email)
	}
}

func TestPortalDataAPIAccountEmailChangeRefreshesSession(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_data_email_change")
	contactID := f.newUser(t, "contact", "old@example.com", true, "")
	cookie := f.session(t, contactID, "contact")
	if err := f.app.redis.Set(t.Context(), portalOTPKey(portalOTPPrefix, portalOTPPurposeChangeEmail, contactID, "new@example.com"), `{"code":"654321"}`, portalOTPTTL).Err(); err != nil {
		t.Fatal(err)
	}

	r := f.request("POST", testAppBaseURL+"/api/v1/portal/account/email",
		`{"email":"new@example.com","code":"654321"}`, map[string]string{"libredesk_session": cookie}, "csrf")
	if err := portalEnabled(portalCSRF(portalContactAuth(handlePortalAccountEmail)))(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)

	var body struct {
		Data struct {
			User portalJSONUser `json:"user"`
		} `json:"data"`
	}
	if err := json.Unmarshal(r.RequestCtx.Response.Body(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Data.User.Email != "new@example.com" {
		t.Fatalf("response email = %q", body.Data.User.Email)
	}
	var email string
	if err := f.db.Get(&email, `SELECT email FROM users WHERE id = $1`, contactID); err != nil {
		t.Fatal(err)
	}
	if email != "new@example.com" {
		t.Fatalf("stored email = %q", email)
	}

	refreshed := responseCookie(t, r, "libredesk_session")
	sessionUser, err := f.app.auth.ValidateSession(f.request("GET", testAppBaseURL+"/", "", map[string]string{"libredesk_session": refreshed}, ""))
	if err != nil || sessionUser.Email.String != "new@example.com" {
		t.Fatalf("refreshed session email = %q, err = %v", sessionUser.Email.String, err)
	}
}

func TestPortalAccountEmailCodeRejectsUsedAddressAndHonorsThrottle(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_account_email_code")
	contactID := f.newUser(t, "contact", "jane@example.com", true, "")
	f.newUser(t, "contact", "taken@example.com", true, "")
	cookie := f.session(t, contactID, "contact")

	used := f.request("POST", testAppBaseURL+"/api/v1/portal/account/email/code",
		`{"email":"taken@example.com"}`, map[string]string{"libredesk_session": cookie}, "csrf")
	if err := portalEnabled(portalCSRF(portalContactAuth(handlePortalAccountEmailCode)))(used); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, used, fasthttp.StatusBadRequest)

	if err := f.app.redis.Set(t.Context(), portalOTPKey(portalOTPResendPrefix, portalOTPPurposeChangeEmail, contactID, "fresh@example.com"), "held", portalOTPResendTTL).Err(); err != nil {
		t.Fatal(err)
	}
	throttled := f.request("POST", testAppBaseURL+"/api/v1/portal/account/email/code",
		`{"email":"fresh@example.com"}`, map[string]string{"libredesk_session": cookie}, "csrf")
	if err := portalEnabled(portalCSRF(portalContactAuth(handlePortalAccountEmailCode)))(throttled); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, throttled, fasthttp.StatusOK)
}

func TestPortalDataAPIAccountSetsPassword(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_data_password")
	contactID := f.newUser(t, "contact", "jane@example.com", true, "")
	cookie := f.session(t, contactID, "contact")
	const newPassword = "Aa1!" + "abcdefghij"

	r := f.request("POST", testAppBaseURL+"/api/v1/portal/account/password",
		`{"password":"`+newPassword+`","password_confirmation":"different"}`,
		map[string]string{"libredesk_session": cookie}, "csrf")
	if err := portalEnabled(portalCSRF(portalContactAuth(handlePortalAccountPassword)))(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusBadRequest)

	r = f.request("POST", testAppBaseURL+"/api/v1/portal/account/password",
		`{"password":"short","password_confirmation":"short"}`,
		map[string]string{"libredesk_session": cookie}, "csrf")
	if err := portalEnabled(portalCSRF(portalContactAuth(handlePortalAccountPassword)))(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusBadRequest)

	r = f.request("POST", testAppBaseURL+"/api/v1/portal/account/password",
		`{"password":"`+newPassword+`","password_confirmation":"`+newPassword+`"}`,
		map[string]string{"libredesk_session": cookie}, "csrf")
	if err := portalEnabled(portalCSRF(portalContactAuth(handlePortalAccountPassword)))(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)

	if _, err := f.app.user.VerifyPassword("jane@example.com", []byte(newPassword)); err != nil {
		t.Fatalf("password login failed after portal password setup: %v", err)
	}
}

func TestPortalWidgetSessionBlocksForcedTwoFactorEnrollment(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_widget_forced_2fa")
	hc, err := helpcenter.New(helpcenter.Opts{DB: f.db, Lo: f.app.lo, I18n: f.app.i18n})
	if err != nil {
		t.Fatal(err)
	}
	f.app.helpcenter = hc
	contactID := f.newUser(t, "contact", "widget-2fa@example.com", true, "")
	var inboxID int
	if err := f.db.Get(&inboxID, `INSERT INTO inboxes (name, channel, "from", config) VALUES ('Chat', 'livechat', '', '{}') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	f.db.MustExec(`INSERT INTO help_centers (id, name, slug, livechat_inbox_id) VALUES (1, 'Help', 'help', $1)`, inboxID)
	f.app.consts.Store(&constants{PortalEnabled: true, AppBaseURL: testAppBaseURL, PortalHelpCenterID: 1})

	widgetKeyCount := func() int {
		count := 0
		for _, key := range f.mr.Keys() {
			if strings.HasPrefix(key, widgetSessionPrefix) {
				count++
			}
		}
		return count
	}
	widgetSessionToken := func(t *testing.T, cookies map[string]string) string {
		t.Helper()
		r := f.request("GET", testAppBaseURL+"/portal/widget-session", "", cookies, "")
		if err := handlePortalWidgetSession(r); err != nil {
			t.Fatal(err)
		}
		requireStatus(t, r, fasthttp.StatusOK)
		var body struct {
			Data struct {
				SessionToken string `json:"session_token"`
			} `json:"data"`
		}
		if err := json.Unmarshal(r.RequestCtx.Response.Body(), &body); err != nil {
			t.Fatalf("decoding widget session response: %v", err)
		}
		return body.Data.SessionToken
	}

	t.Run("control shared session gets a widget token", func(t *testing.T) {
		cookie := f.session(t, contactID, "contact")
		token := widgetSessionToken(t, map[string]string{"libredesk_session": cookie})
		if token == "" {
			t.Fatal("unrestricted contact did not receive a widget token")
		}
		if !f.mr.Exists(widgetSessionPrefix + token) {
			t.Fatal("widget token was not backed by a widget session")
		}
	})

	t.Run("pending shared session is blocked", func(t *testing.T) {
		f.app.consts.Store(&constants{PortalEnabled: true, AppBaseURL: testAppBaseURL, PortalHelpCenterID: 1, Force2FAAll: true})
		cookie := f.session(t, contactID, "contact")
		pending := f.request("GET", testAppBaseURL+"/portal/widget-session", "", map[string]string{"libredesk_session": cookie}, "")
		if err := write2FAEnrollmentPending(f.app, pending, time.Now().Add(time.Hour).Unix()); err != nil {
			t.Fatal(err)
		}
		before := widgetKeyCount()
		token := widgetSessionToken(t, map[string]string{"libredesk_session": cookie})
		if token != "" {
			t.Fatalf("pending contact received a widget token: %q", token)
		}
		if after := widgetKeyCount(); after != before {
			t.Fatalf("pending contact generated %d widget sessions", after-before)
		}
	})

	t.Run("overdue legacy portal session is blocked", func(t *testing.T) {
		f.app.consts.Store(&constants{PortalEnabled: true, AppBaseURL: testAppBaseURL, PortalHelpCenterID: 1, Force2FAAll: true, Force2FAEnforcedAt: time.Now().Unix()})
		token, err := createPortalSession(f.app, contactID, portalViaCode)
		if err != nil {
			t.Fatal(err)
		}
		before := widgetKeyCount()
		got := widgetSessionToken(t, map[string]string{portalSessionCookie: token})
		if got != "" {
			t.Fatalf("overdue legacy contact received a widget token: %q", got)
		}
		if after := widgetKeyCount(); after != before {
			t.Fatalf("overdue legacy contact generated %d widget sessions", after-before)
		}
	})
}

func TestPortalWidgetSessionRejectsDisabledContact(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_widget_disabled_contact")
	contactID := f.newUser(t, "contact", "disabled-widget@example.com", false, "")
	token, err := createPortalSession(f.app, contactID, portalViaCode)
	if err != nil {
		t.Fatal(err)
	}

	r := f.request("GET", testAppBaseURL+"/portal/widget-session", "", map[string]string{portalSessionCookie: token}, "")
	if err := handlePortalWidgetSession(r); err != nil {
		t.Fatal(err)
	}

	requireStatus(t, r, fasthttp.StatusOK)
	var body struct {
		Data struct {
			SessionToken string `json:"session_token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(r.RequestCtx.Response.Body(), &body); err != nil {
		t.Fatalf("decoding widget session response: %v", err)
	}
	if body.Data.SessionToken != "" {
		t.Fatalf("disabled contact received a widget token: %q", body.Data.SessionToken)
	}
	for _, key := range f.mr.Keys() {
		if strings.HasPrefix(key, widgetSessionPrefix) {
			t.Fatalf("disabled contact generated a widget session: %s", key)
		}
	}
}

type portalAPIMediaStore struct{}

func (portalAPIMediaStore) Put(name, contentType string, content io.ReadSeeker) (string, error) {
	return name, nil
}
func (portalAPIMediaStore) Delete(name string) error { return nil }
func (portalAPIMediaStore) GetURL(name, disposition, fileName string) string {
	return testAppBaseURL + "/uploads/" + name
}
func (portalAPIMediaStore) GetBlob(name string) ([]byte, error) { return nil, nil }
func (portalAPIMediaStore) Name() string                        { return "test" }
func (portalAPIMediaStore) SignedURLValidator() func(name, sig string, exp int64) bool {
	return nil
}

func jsonHasField(t *testing.T, r *fastglue.Request, field string, want any) bool {
	t.Helper()
	var body struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(r.RequestCtx.Response.Body(), &body); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	return body.Data[field] == want
}
