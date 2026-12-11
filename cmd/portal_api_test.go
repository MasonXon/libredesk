package main

import (
	"encoding/json"
	"io"
	"testing"
	"time"

	authpkg "github.com/abhinavxd/libredesk/internal/auth"
	amodels "github.com/abhinavxd/libredesk/internal/auth/models"
	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/abhinavxd/libredesk/internal/user"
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
	app *App
	db  *sqlx.DB
	mr  *miniredis.Miniredis
}

func newPortalAPIFixture(t *testing.T, dbName string) portalAPIFixture {
	t.Helper()
	db := testutil.NewDB(t, dbName)
	lo := logf.New(logf.Opts{Writer: io.Discard})
	lcl := testutil.NewI18n(t)
	fs, err := stuffbin.NewLocalFS("/", "../i18n:i18n")
	if err != nil {
		t.Fatalf("creating test filesystem: %v", err)
	}
	mr := miniredis.RunT(t)
	rd := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rd.Close() })
	auth, err := authpkg.New(authpkg.Config{SessionLifetime: time.Hour}, lcl, rd, &lo, nil /** dialControl **/)
	if err != nil {
		t.Fatal(err)
	}
	users, err := user.New(lcl, user.Opts{DB: db, Lo: &lo})
	if err != nil {
		t.Fatal(err)
	}
	app := &App{auth: auth, user: users, redis: rd, i18n: lcl, lo: &lo, fs: fs}
	app.consts.Store(&constants{PortalEnabled: true, AppBaseURL: testAppBaseURL})

	original := ko
	t.Cleanup(func() { ko = original })
	ko = koanf.New(".")
	if err := ko.Set("app.lang", "en-US"); err != nil {
		t.Fatal(err)
	}
	return portalAPIFixture{app: app, db: db, mr: mr}
}

func (f portalAPIFixture) newUser(t *testing.T, typ, email string, enabled bool, password string) int {
	t.Helper()
	var id int
	err := f.db.Get(&id,
		`INSERT INTO users (type, email, first_name, last_name, enabled, "password")
		 VALUES ($1, $2, 'Test', '', $3, NULLIF($4, '')) RETURNING id`,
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

func TestPortalAPILoginVerifyCreatesSharedSession(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_api_verify")
	contactID := f.newUser(t, "contact", "jane@example.com", true, "")
	if err := f.app.redis.Set(t.Context(), portalOTPPrefix+"jane@example.com", `{"code":"123456"}`, portalOTPTTL).Err(); err != nil {
		t.Fatal(err)
	}

	r := f.request("POST", testAppBaseURL+"/api/v1/portal/login/verify",
		`{"email":" Jane@Example.com ","code":"123456"}`, nil, "csrf")
	if err := portalAPIHandler(handlePortalLoginVerify)(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)

	var body struct {
		Data struct {
			User       portalJSONUser `json:"user"`
			RedirectTo string         `json:"redirect_to"`
		} `json:"data"`
	}
	if err := json.Unmarshal(r.RequestCtx.Response.Body(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Data.User.ID != contactID || body.Data.User.Type != "contact" || body.Data.RedirectTo != "/portal" {
		t.Fatalf("unexpected response: %+v", body.Data)
	}

	sessionCookie := responseCookie(t, r, "libredesk_session")
	user, err := f.app.auth.ValidateSession(f.request("GET", testAppBaseURL+"/", "", map[string]string{"libredesk_session": sessionCookie}, ""))
	if err != nil || user.ID != contactID || user.Type != "contact" {
		t.Fatalf("shared session user=%+v err=%v", user, err)
	}
}

func TestPortalAPILoginVerifyRejectsAgentEmail(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_api_agent")
	f.newUser(t, "agent", "agent@example.com", true, "")
	if err := f.app.redis.Set(t.Context(), portalOTPPrefix+"agent@example.com", `{"code":"123456"}`, portalOTPTTL).Err(); err != nil {
		t.Fatal(err)
	}

	r := f.request("POST", testAppBaseURL+"/api/v1/portal/login/verify", `{"email":"agent@example.com","code":"123456"}`, nil, "csrf")
	if err := portalAPIHandler(handlePortalLoginVerify)(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusForbidden)
	if len(r.RequestCtx.Response.Header.Peek("Set-Cookie")) > 0 {
		t.Fatalf("agent email received a session cookie: %s", r.RequestCtx.Response.Header.Peek("Set-Cookie"))
	}
}

func TestPortalAPILoginVerifyRejectsDisabledContact(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_api_disabled")
	f.newUser(t, "contact", "disabled@example.com", false, "")
	if err := f.app.redis.Set(t.Context(), portalOTPPrefix+"disabled@example.com", `{"code":"123456"}`, portalOTPTTL).Err(); err != nil {
		t.Fatal(err)
	}

	r := f.request("POST", testAppBaseURL+"/api/v1/portal/login/verify", `{"email":"disabled@example.com","code":"123456"}`, nil, "csrf")
	if err := portalAPIHandler(handlePortalLoginVerify)(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusForbidden)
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
		if err := f.app.auth.SaveSession(amodels.User{ID: id, Type: typ}, r); err != nil {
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
