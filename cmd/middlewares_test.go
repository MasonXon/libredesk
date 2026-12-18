package main

import (
	"encoding/base64"
	"io"
	"net/url"
	"strings"
	"testing"
	"time"

	auth_ "github.com/abhinavxd/libredesk/internal/auth"
	amodels "github.com/abhinavxd/libredesk/internal/auth/models"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/helpcenter"
	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/abhinavxd/libredesk/internal/user"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
	"github.com/zerodha/logf"
	"golang.org/x/crypto/bcrypt"
)

func TestAuthenticateUserRejectsContactSession(t *testing.T) {
	app := newValidatorTestApp(t)
	mr := miniredis.RunT(t)
	rd := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rd.Close() })
	var err error
	app.auth, err = auth_.New(auth_.Config{SessionLifetime: time.Hour}, app.i18n, rd, app.lo, nil /** dialControl **/)
	if err != nil {
		t.Fatal(err)
	}
	initializedRequest := func(uri string) *fastglue.Request {
		ctx := &fasthttp.RequestCtx{}
		ctx.Init(&fasthttp.Request{}, nil /** remoteAddr **/, nil /** logger **/)
		ctx.Request.SetRequestURI(uri)
		return &fastglue.Request{RequestCtx: ctx, Context: app}
	}
	login := initializedRequest(testAppBaseURL + "/")
	if err := app.auth.SaveSession(amodels.User{ID: 9, Type: "contact"}, login); err != nil {
		t.Fatal(err)
	}
	var cookie fasthttp.Cookie
	cookie.SetKey("libredesk_session")
	if !login.RequestCtx.Response.Header.Cookie(&cookie) {
		t.Fatal("missing session cookie")
	}

	r := initializedRequest(testAppBaseURL + "/api/v1/users/me")
	r.RequestCtx.Request.Header.SetCookie("libredesk_session", string(cookie.Value()))
	_, err = authenticateUser(r, app)
	envErr, ok := err.(envelope.Error)
	if !ok || envErr.ErrorType != envelope.PermissionError {
		t.Fatalf("contact session error = %#v, want PermissionError", err)
	}
}

func TestValidatePageSessionKeepsContactSession(t *testing.T) {
	app := newValidatorTestApp(t)
	mr := miniredis.RunT(t)
	rd := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rd.Close() })
	var err error
	app.auth, err = auth_.New(auth_.Config{SessionLifetime: time.Hour}, app.i18n, rd, app.lo, nil /** dialControl **/)
	if err != nil {
		t.Fatal(err)
	}
	initializedRequest := func(uri string) *fastglue.Request {
		ctx := &fasthttp.RequestCtx{}
		ctx.Init(&fasthttp.Request{}, nil /** remoteAddr **/, nil /** logger **/)
		ctx.Request.SetRequestURI(uri)
		return &fastglue.Request{RequestCtx: ctx, Context: app}
	}
	login := initializedRequest(testAppBaseURL + "/")
	if err := app.auth.SaveSession(amodels.User{ID: 9, Type: "contact"}, login); err != nil {
		t.Fatal(err)
	}
	var cookie fasthttp.Cookie
	cookie.SetKey("libredesk_session")
	if !login.RequestCtx.Response.Header.Cookie(&cookie) {
		t.Fatal("missing session cookie")
	}

	r := initializedRequest(testAppBaseURL + "/")
	r.RequestCtx.Request.Header.SetCookie("libredesk_session", string(cookie.Value()))
	user, err := validatePageSession(r, app)
	if err != nil {
		t.Fatal(err)
	}
	if user.ID != 9 || user.Type != "contact" {
		t.Fatalf("page session user = %+v, want contact 9", user)
	}

	check := initializedRequest(testAppBaseURL + "/")
	check.RequestCtx.Request.Header.SetCookie("libredesk_session", string(cookie.Value()))
	if _, err := app.auth.ValidateSession(check); err != nil {
		t.Fatalf("contact session was destroyed: %v", err)
	}
}

func TestForcedTwoFactorMiddlewareBlocksPendingSessions(t *testing.T) {
	db := testutil.NewDB(t, "cmd_middlewares_forced_2fa")
	lo := logf.New(logf.Opts{Writer: io.Discard})
	lcl := testutil.NewI18n(t)
	users, err := user.New(lcl, user.Opts{DB: db, Lo: &lo})
	if err != nil {
		t.Fatal(err)
	}
	hc, err := helpcenter.New(helpcenter.Opts{DB: db, Lo: &lo, I18n: lcl})
	if err != nil {
		t.Fatal(err)
	}
	mr := miniredis.RunT(t)
	rd := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rd.Close() })
	auth, err := auth_.New(auth_.Config{SessionLifetime: time.Hour}, lcl, rd, &lo, nil /** dialControl **/)
	if err != nil {
		t.Fatal(err)
	}
	app := newValidatorTestApp(t)
	app.auth = auth
	app.user = users
	app.helpcenter = hc
	app.consts.Store(&constants{
		AppBaseURL:         testAppBaseURL,
		PortalEnabled:      true,
		Force2FAAgents:     true,
		Force2FAAll:        true,
		Force2FAEnforcedAt: time.Now().Add(-time.Hour).Unix(),
		Force2FAGraceHours: 48,
	})

	var agentID int
	if err := db.Get(&agentID, `INSERT INTO users (type, email, first_name, last_name, enabled) VALUES ('agent', 'agent@example.com', 'Agent', '', true) RETURNING id`); err != nil {
		t.Fatal(err)
	}
	request := func(uri string) *fastglue.Request {
		ctx := &fasthttp.RequestCtx{}
		ctx.Init(&fasthttp.Request{}, nil /** remoteAddr **/, nil /** logger **/)
		ctx.Request.SetRequestURI(uri)
		return &fastglue.Request{RequestCtx: ctx, Context: app}
	}
	login := request(testAppBaseURL + "/")
	if err := auth.SaveSession(amodels.User{ID: agentID, Email: "agent@example.com", Type: "agent"}, login); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(time.Hour).Unix()
	if err := write2FAEnrollmentPending(app, login, future); err != nil {
		t.Fatal(err)
	}
	sessionCookie := responseCookie(t, login, "libredesk_session")
	sessionRequest := func(uri string) *fastglue.Request {
		r := request(uri)
		r.RequestCtx.Request.Header.SetCookie("libredesk_session", sessionCookie)
		return r
	}

	if _, err := authenticateUser(sessionRequest(testAppBaseURL+"/api/v1/tickets"), app); err == nil {
		t.Fatal("pending session reached a business API")
	} else if envErr, ok := err.(envelope.Error); !ok || envErr.ErrorType != envelope.PermissionError {
		t.Fatalf("business API error = %#v", err)
	}
	if _, err := authenticateUser(sessionRequest(testAppBaseURL+"/api/v1/agents/me"), app); err != nil {
		t.Fatalf("allowlisted profile API rejected: %v", err)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE users SET api_key = 'api-key', api_secret = $1 WHERE id = $2`, string(hash), agentID); err != nil {
		t.Fatal(err)
	}
	apiKeyRequest := request(testAppBaseURL + "/api/v1/tickets")
	apiKeyRequest.RequestCtx.Request.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("api-key:secret")))
	apiKeyUser, err := authenticateUser(apiKeyRequest, app)
	if err != nil || apiKeyUser.ID != agentID {
		t.Fatalf("API key auth = %+v, %v", apiKeyUser, err)
	}

	handlerCalled := false
	page := authPage(func(*fastglue.Request) error {
		handlerCalled = true
		return nil
	})
	blockedPage := sessionRequest(testAppBaseURL + "/inboxes/assigned")
	if err := page(blockedPage); err != nil {
		t.Fatal(err)
	}
	location, err := url.Parse(string(blockedPage.RequestCtx.Response.Header.Peek("Location")))
	if err != nil {
		t.Fatal(err)
	}
	if location.Path != "/account/profile" || location.Query().Get("setup2fa") != "1" {
		t.Fatalf("pending page redirect = %q", location)
	}
	if handlerCalled {
		t.Fatal("pending session reached a business page")
	}
	allowedPage := sessionRequest(testAppBaseURL + "/account/profile")
	if err := page(allowedPage); err != nil {
		t.Fatal(err)
	}
	if !handlerCalled {
		t.Fatal("allowlisted setup page was rejected")
	}

	var contactID int
	if err := db.Get(&contactID, `INSERT INTO users (type, email, first_name, last_name, enabled) VALUES ('contact', 'contact@example.com', 'Contact', '', true) RETURNING id`); err != nil {
		t.Fatal(err)
	}
	contactLogin := request(testAppBaseURL + "/")
	if err := auth.SaveSession(amodels.User{ID: contactID, Email: "contact@example.com", Type: "contact"}, contactLogin); err != nil {
		t.Fatal(err)
	}
	if err := write2FAEnrollmentPending(app, contactLogin, future); err != nil {
		t.Fatal(err)
	}
	contactCookie := responseCookie(t, contactLogin, "libredesk_session")
	contactRequest := func(uri string) *fastglue.Request {
		r := request(uri)
		r.RequestCtx.Request.Header.SetCookie("libredesk_session", contactCookie)
		return r
	}
	portalHandlerCalled := false
	portal := portalContactAuth(func(*fastglue.Request) error {
		portalHandlerCalled = true
		return nil
	})
	blocked := contactRequest(testAppBaseURL + "/api/v1/portal/tickets")
	if err := portal(blocked); err != nil {
		t.Fatal(err)
	}
	if portalHandlerCalled {
		t.Fatal("pending contact reached a portal business API")
	}
	if got := blocked.RequestCtx.Response.StatusCode(); got != fasthttp.StatusForbidden {
		t.Fatalf("pending portal API status = %d", got)
	}
	if !strings.Contains(string(blocked.RequestCtx.Response.Body()), `"code":"two_factor_setup_required"`) {
		t.Fatalf("pending portal API body = %s", blocked.RequestCtx.Response.Body())
	}
	allowed := contactRequest(testAppBaseURL + "/api/v1/portal/me")
	if err := portal(allowed); err != nil {
		t.Fatal(err)
	}
	if !portalHandlerCalled {
		t.Fatal("allowlisted portal API was rejected")
	}
}

func TestAgentAccessRefusedOnHelpCenterDomain(t *testing.T) {
	db := testutil.NewDB(t, "cmd_middlewares")
	db.MustExec(`INSERT INTO help_centers (name, slug, custom_domain) VALUES ('Docs', 'docs', 'https://help.example.com')`)
	var agentID int
	if err := db.Get(&agentID, `INSERT INTO users (type, email, first_name, last_name, enabled) VALUES ('agent', 'agent@example.com', 'Agent', '', true) RETURNING id`); err != nil {
		t.Fatal(err)
	}
	app := newValidatorTestApp(t)
	hc, err := helpcenter.New(helpcenter.Opts{DB: db, Lo: app.lo, I18n: app.i18n})
	if err != nil {
		t.Fatal(err)
	}
	app.helpcenter = hc
	app.user, err = user.New(app.i18n, user.Opts{DB: db, Lo: app.lo})
	if err != nil {
		t.Fatal(err)
	}
	mr := miniredis.RunT(t)
	rd := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rd.Close() })
	app.auth, err = auth_.New(auth_.Config{SessionLifetime: time.Hour}, app.i18n, rd, app.lo, nil /** dialControl **/)
	if err != nil {
		t.Fatal(err)
	}
	initializedRequest := func(uri string) *fastglue.Request {
		ctx := &fasthttp.RequestCtx{}
		ctx.Init(&fasthttp.Request{}, nil /** remoteAddr **/, nil /** logger **/)
		ctx.Request.SetRequestURI(uri)
		return &fastglue.Request{RequestCtx: ctx, Context: app}
	}
	login := initializedRequest(testAppBaseURL + "/")
	if err := app.auth.SaveSession(amodels.User{ID: agentID, Email: "agent@example.com"}, login); err != nil {
		t.Fatal(err)
	}
	var cookie fasthttp.Cookie
	cookie.SetKey("libredesk_session")
	if !login.RequestCtx.Response.Header.Cookie(&cookie) {
		t.Fatal("missing session cookie")
	}
	sessionRequest := func(uri string) *fastglue.Request {
		r := initializedRequest(uri)
		r.RequestCtx.Request.Header.SetCookie("libredesk_session", string(cookie.Value()))
		return r
	}
	checkAppSession := func(t *testing.T) {
		t.Helper()
		u, err := authenticateUser(sessionRequest(testAppBaseURL+"/api/v1/users/me"), app)
		if err != nil || u.ID != agentID {
			t.Fatalf("app host rejected valid session: user=%d err=%v", u.ID, err)
		}
	}
	checkAppSession(t)
	page := func(r *fastglue.Request) error {
		t.Errorf("agent page served on %s", r.RequestCtx.Host())
		return nil
	}
	checkBlocked := func(t *testing.T, origin string) {
		t.Helper()
		for name, h := range map[string]fastglue.FastRequestHandler{"authPage": authPage(page), "notAuthPage": notAuthPage(page)} {
			r := sessionRequest(origin + "/reset-password")
			if err := h(r); err != nil {
				t.Fatal(err)
			}
			if got := r.RequestCtx.Response.StatusCode(); got != fasthttp.StatusNotFound {
				t.Errorf("%s status = %d, want %d", name, got, fasthttp.StatusNotFound)
			}
		}
		if _, err := authenticateUser(sessionRequest(origin+"/api/v1/users/me"), app); err == nil {
			t.Error("help center host accepted a valid agent session")
		}
	}
	for _, active := range []bool{true, false} {
		db.MustExec(`UPDATE help_centers SET is_active = $1`, active)
		for _, origin := range []string{"https://help.example.com", "https://HELP.EXAMPLE.COM:8443"} {
			checkBlocked(t, origin)
		}
		if _, ok := helpCenterByHost(app, "help.example.com"); ok != active {
			t.Fatalf("custom domain routing active=%v, want %v", ok, active)
		}
		checkAppSession(t)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := authenticateUser(sessionRequest("https://help.example.com/api/v1/users/me"), app); err == nil {
		t.Error("host lookup failure accepted an agent session")
	}
	for _, h := range []fastglue.FastRequestHandler{authPage(page), notAuthPage(page)} {
		r := sessionRequest("https://help.example.com/reset-password")
		if err := h(r); err != nil {
			t.Fatal(err)
		}
		if got := r.RequestCtx.Response.StatusCode(); got < 400 {
			t.Errorf("host lookup failure status = %d, want error response", got)
		}
	}
	checkAppSession(t)
}

func TestCheckCSRFOriginAndReferer(t *testing.T) {
	app := newValidatorTestApp(t)
	tests := []struct {
		name       string
		method     string
		origin     string
		referer    string
		cookie     string
		header     string
		wantStatus int
		wantCalled bool
	}{
		{"same origin", fasthttp.MethodPost, testAppBaseURL, "", "csrf", "csrf", fasthttp.StatusOK, true},
		{"same-site referer", fasthttp.MethodPost, "", testAppBaseURL + "/inboxes/assigned", "csrf", "csrf", fasthttp.StatusOK, true},
		{"no browser source", fasthttp.MethodPost, "", "", "csrf", "csrf", fasthttp.StatusOK, true},
		{"cross-site origin", fasthttp.MethodPost, "https://evil.example.com", "", "csrf", "csrf", fasthttp.StatusForbidden, false},
		{"cross-site referer", fasthttp.MethodPost, "", "https://evil.example.com/inboxes", "csrf", "csrf", fasthttp.StatusForbidden, false},
		{"origin null", fasthttp.MethodPost, "null", "", "csrf", "csrf", fasthttp.StatusForbidden, false},
		{"missing token", fasthttp.MethodPost, testAppBaseURL, "", "", "", fasthttp.StatusForbidden, false},
		{"mismatched token", fasthttp.MethodPost, testAppBaseURL, "", "cookie", "header", fasthttp.StatusForbidden, false},
		{"cross-site patch", fasthttp.MethodPatch, "https://evil.example.com", "", "csrf", "csrf", fasthttp.StatusForbidden, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			handler := checkCSRF(func(r *fastglue.Request) error {
				called = true
				r.RequestCtx.SetStatusCode(fasthttp.StatusOK)
				return nil
			})
			ctx := &fasthttp.RequestCtx{}
			ctx.Init(&fasthttp.Request{}, nil /** remoteAddr **/, nil /** logger **/)
			ctx.Request.Header.SetMethod(tc.method)
			ctx.Request.SetRequestURI(testAppBaseURL + "/api/v1/settings/general")
			if tc.origin != "" {
				ctx.Request.Header.Set("Origin", tc.origin)
			}
			if tc.referer != "" {
				ctx.Request.Header.Set("Referer", tc.referer)
			}
			if tc.cookie != "" {
				ctx.Request.Header.SetCookie("csrf_token", tc.cookie)
			}
			if tc.header != "" {
				ctx.Request.Header.Set("X-CSRFTOKEN", tc.header)
			}
			if err := handler(&fastglue.Request{RequestCtx: ctx, Context: app}); err != nil {
				t.Fatal(err)
			}
			if got := ctx.Response.StatusCode(); got != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", got, tc.wantStatus, ctx.Response.Body())
			}
			if called != tc.wantCalled {
				t.Fatalf("handler called = %v, want %v", called, tc.wantCalled)
			}
		})
	}
}

func TestSameOriginHost(t *testing.T) {
	app := newValidatorTestApp(t)
	tests := []struct {
		name        string
		source      string
		requestHost string
		want        bool
	}{
		{"same host different ports", "https://desk.example.com:8443", "desk.example.com:9443", true},
		{"app base url behind proxy", "https://desk.example.com", "internal-app:9000", true},
		{"localhost to ipv4 loopback", "http://localhost:8000", "127.0.0.1:9000", true},
		{"ipv4 loopback to ipv6 loopback", "http://127.0.0.1:8000", "[::1]:9000", true},
		{"localhost to ipv6 loopback", "http://localhost:5173", "[::1]:9000", true},
		{"cross-site host", "https://evil.example.com", "desk.example.com", false},
		{"origin null", "null", "desk.example.com", false},
		{"empty source host", "https:///path", "desk.example.com", false},
		{"empty request host", "https://desk.example.com", "", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := sameOriginHost(app, tc.source, []byte(tc.requestHost)); got != tc.want {
				t.Fatalf("sameOriginHost(%q, %q) = %v, want %v", tc.source, tc.requestHost, got, tc.want)
			}
		})
	}
}

func TestAuthenticateUserAllowsAPIKeyWithoutCSRF(t *testing.T) {
	f := newPortalAPIFixture(t, "csrf_api_key")
	agentID := f.newUser(t, "agent", "api-key@example.com", true, "")
	hash, err := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`UPDATE users SET api_key = 'api-key', api_secret = $1 WHERE id = $2`, string(hash), agentID); err != nil {
		t.Fatal(err)
	}

	r := f.request("POST", testAppBaseURL+"/api/v1/settings/general", "", nil, "")
	r.RequestCtx.Request.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("api-key:secret")))
	user, err := authenticateUser(r, f.app)
	if err != nil || user.ID != agentID {
		t.Fatalf("API key auth = %+v, %v", user, err)
	}
}

func TestTryAuthRejectsSessionWithBadCSRF(t *testing.T) {
	app := newValidatorTestApp(t)
	called := false
	handler := tryAuth(func(r *fastglue.Request) error {
		called = true
		return r.SendEnvelope(true)
	})

	ctx := &fasthttp.RequestCtx{}
	ctx.Init(&fasthttp.Request{}, nil /** remoteAddr **/, nil /** logger **/)
	ctx.Request.Header.SetMethod(fasthttp.MethodPost)
	ctx.Request.SetRequestURI(testAppBaseURL + "/api/v1/agents/reset-password")
	ctx.Request.Header.SetCookie("libredesk_session", "session")
	ctx.Request.Header.SetCookie("csrf_token", "cookie")
	ctx.Request.Header.Set("X-CSRFTOKEN", "wrong")
	if err := handler(&fastglue.Request{RequestCtx: ctx, Context: app}); err != nil {
		t.Fatal(err)
	}
	if got := ctx.Response.StatusCode(); got != fasthttp.StatusForbidden {
		t.Fatalf("status = %d, want %d; body=%s", got, fasthttp.StatusForbidden, ctx.Response.Body())
	}
	if called {
		t.Fatal("handler ran after CSRF rejection")
	}
}
