package main

import (
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	activitylog "github.com/abhinavxd/libredesk/internal/activity_log"
	authpkg "github.com/abhinavxd/libredesk/internal/auth"
	amodels "github.com/abhinavxd/libredesk/internal/auth/models"
	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/abhinavxd/libredesk/internal/user"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/alicebob/miniredis/v2"
	"github.com/knadh/koanf/v2"
	"github.com/redis/go-redis/v9"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
	"github.com/zerodha/logf"
	"golang.org/x/crypto/bcrypt"
)

func TestLoginIssuesRoleAwareSharedSession(t *testing.T) {
	db := testutil.NewDB(t, "cmd_login_roles")
	lo := logf.New(logf.Opts{Writer: io.Discard})
	lcl := testutil.NewI18n(t)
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
	activities, err := activitylog.New(activitylog.Opts{DB: db, Lo: &lo, I18n: lcl})
	if err != nil {
		t.Fatal(err)
	}
	app := &App{auth: auth, user: users, activityLog: activities, redis: rd, i18n: lcl, lo: &lo}
	app.consts.Store(&constants{})

	original := ko
	t.Cleanup(func() { ko = original })
	ko = koanf.New(".")

	hash, err := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	for typ, email := range map[string]string{"agent": "agent@example.com", "contact": "customer@example.com"} {
		if _, err := db.Exec(
			`INSERT INTO users (type, email, first_name, last_name, enabled, "password")
			 VALUES ($1, $2, 'Test', '', true, $3)`, typ, email, string(hash)); err != nil {
			t.Fatal(err)
		}
	}

	for _, typ := range []string{"agent", "contact"} {
		t.Run(typ, func(t *testing.T) {
			email := map[string]string{"agent": "agent@example.com", "contact": "customer@example.com"}[typ]
			ctx := &fasthttp.RequestCtx{}
			ctx.Init(&fasthttp.Request{}, nil /** remoteAddr **/, nil /** logger **/)
			ctx.Request.Header.SetMethod("POST")
			ctx.Request.SetRequestURI(testAppBaseURL + "/api/v1/auth/login")
			ctx.Request.Header.SetContentType("application/json")
			ctx.Request.Header.SetCookie("csrf_token", "stale-csrf")
			ctx.Request.SetBodyString(`{"email":"` + email + `","password":"secret"}`)
			r := &fastglue.Request{RequestCtx: ctx, Context: app}

			if err := handleLogin(r); err != nil {
				t.Fatal(err)
			}
			if got := ctx.Response.StatusCode(); got != fasthttp.StatusOK {
				t.Fatalf("login status = %d, body=%s", got, ctx.Response.Body())
			}
			if token := responseCookie(t, r, "csrf_token"); token == "" || token == "stale-csrf" {
				t.Fatalf("login did not rotate the csrf token: %q", token)
			}
			var body struct {
				Data umodels.User `json:"data"`
			}
			if err := json.Unmarshal(ctx.Response.Body(), &body); err != nil {
				t.Fatal(err)
			}
			if body.Data.Type != typ {
				t.Fatalf("login response type = %q, want %q", body.Data.Type, typ)
			}

			var cookie fasthttp.Cookie
			cookie.SetKey("libredesk_session")
			if !ctx.Response.Header.Cookie(&cookie) {
				t.Fatal("missing session cookie")
			}
			sessCtx := &fasthttp.RequestCtx{}
			sessCtx.Init(&fasthttp.Request{}, nil /** remoteAddr **/, nil /** logger **/)
			sessCtx.Request.SetRequestURI(testAppBaseURL + "/")
			sessCtx.Request.Header.SetCookie("libredesk_session", string(cookie.Value()))
			sessUser, err := auth.ValidateSession(&fastglue.Request{RequestCtx: sessCtx, Context: app})
			if err != nil || sessUser.Type != typ {
				t.Fatalf("session user=%+v err=%v, want type %q", sessUser, err, typ)
			}

			csrfToken := responseCookie(t, r, "csrf_token")
			if strings.Count(csrfToken, ".") != 1 {
				t.Fatalf("csrf token = %q, want signed random.mac", csrfToken)
			}
			csrfRequest := func(session, token string) *fastglue.Request {
				csrfCtx := &fasthttp.RequestCtx{}
				csrfCtx.Init(&fasthttp.Request{}, nil /** remoteAddr **/, nil /** logger **/)
				csrfCtx.Request.Header.SetMethod("POST")
				csrfCtx.Request.SetRequestURI(testAppBaseURL + "/api/v1/settings/general")
				csrfCtx.Request.Header.SetCookie("libredesk_session", session)
				csrfCtx.Request.Header.SetCookie("csrf_token", token)
				csrfCtx.Request.Header.Set("X-CSRFTOKEN", token)
				csrfCtx.Request.Header.Set("Origin", testAppBaseURL)
				return &fastglue.Request{RequestCtx: csrfCtx, Context: app}
			}
			if err := validateCSRF(csrfRequest(string(cookie.Value()), csrfToken)); err != nil {
				t.Fatalf("csrf token rejected for its session: %v", err)
			}

			otherLogin := &fasthttp.RequestCtx{}
			otherLogin.Init(&fasthttp.Request{}, nil /** remoteAddr **/, nil /** logger **/)
			otherLogin.Request.SetRequestURI(testAppBaseURL + "/")
			if _, err := auth.SaveSession(amodels.User{ID: 99, Type: typ}, &fastglue.Request{RequestCtx: otherLogin, Context: app}); err != nil {
				t.Fatal(err)
			}
			var otherCookie fasthttp.Cookie
			otherCookie.SetKey("libredesk_session")
			if !otherLogin.Response.Header.Cookie(&otherCookie) {
				t.Fatal("missing second session cookie")
			}
			if err := validateCSRF(csrfRequest(string(otherCookie.Value()), csrfToken)); err == nil {
				t.Fatal("csrf token from one session accepted for another session")
			}
		})
	}
}

func TestSharedLogoutClearsContactSession(t *testing.T) {
	lo := logf.New(logf.Opts{Writer: io.Discard})
	lcl := testutil.NewI18n(t)
	mr := miniredis.RunT(t)
	rd := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rd.Close() })
	auth, err := authpkg.New(authpkg.Config{SessionLifetime: time.Hour, SigningKey: testCSRFSigningKey}, lcl, rd, &lo, nil /** dialControl **/)
	if err != nil {
		t.Fatal(err)
	}
	app := &App{auth: auth, i18n: lcl, lo: &lo}

	login := &fasthttp.RequestCtx{}
	login.Init(&fasthttp.Request{}, nil /** remoteAddr **/, nil /** logger **/)
	login.Request.SetRequestURI(testAppBaseURL + "/")
	if _, err := auth.SaveSession(amodels.User{ID: 5, Type: "contact"}, &fastglue.Request{RequestCtx: login, Context: app}); err != nil {
		t.Fatal(err)
	}
	var sessionCookie fasthttp.Cookie
	sessionCookie.SetKey("libredesk_session")
	if !login.Response.Header.Cookie(&sessionCookie) {
		t.Fatal("missing session cookie")
	}

	ctx := &fasthttp.RequestCtx{}
	ctx.Init(&fasthttp.Request{}, nil /** remoteAddr **/, nil /** logger **/)
	ctx.Request.Header.SetMethod("POST")
	ctx.Request.SetRequestURI(testAppBaseURL + "/api/v1/auth/logout")
	ctx.Request.Header.SetCookie("libredesk_session", string(sessionCookie.Value()))
	csrfToken := signedCSRFToken(t, app, string(sessionCookie.Value()))
	ctx.Request.Header.SetCookie("csrf_token", csrfToken)
	ctx.Request.Header.Set("X-CSRFTOKEN", csrfToken)
	r := &fastglue.Request{RequestCtx: ctx, Context: app}
	if err := sharedSessionAuth(handleLogout)(r); err != nil {
		t.Fatal(err)
	}
	if got := ctx.Response.StatusCode(); got != fasthttp.StatusOK {
		t.Fatalf("logout status = %d, body=%s", got, ctx.Response.Body())
	}
	logoutToken := responseCookie(t, r, "csrf_token")
	if strings.Count(logoutToken, ".") != 1 {
		t.Fatalf("logout csrf token = %q, want signed token", logoutToken)
	}
	anonymous := &fasthttp.RequestCtx{}
	anonymous.Init(&fasthttp.Request{}, nil /** remoteAddr **/, nil /** logger **/)
	anonymous.Request.SetRequestURI(testAppBaseURL + "/")
	anonymous.Request.Header.SetCookie("csrf_token", logoutToken)
	anonymous.Request.Header.Set("X-CSRFTOKEN", logoutToken)
	if err := auth.ValidateCSRFToken(&fastglue.Request{RequestCtx: anonymous, Context: app}); err != nil {
		t.Fatalf("logout csrf token does not validate anonymously: %v", err)
	}

	check := &fasthttp.RequestCtx{}
	check.Init(&fasthttp.Request{}, nil /** remoteAddr **/, nil /** logger **/)
	check.Request.SetRequestURI(testAppBaseURL + "/")
	check.Request.Header.SetCookie("libredesk_session", string(sessionCookie.Value()))
	if _, err := auth.ValidateSession(&fastglue.Request{RequestCtx: check, Context: app}); err == nil {
		t.Fatal("contact session survived logout")
	}
}

func TestLoginRejectsWrongPassword(t *testing.T) {
	db := testutil.NewDB(t, "cmd_login_wrong")
	lo := logf.New(logf.Opts{Writer: io.Discard})
	lcl := testutil.NewI18n(t)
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
	activities, err := activitylog.New(activitylog.Opts{DB: db, Lo: &lo, I18n: lcl})
	if err != nil {
		t.Fatal(err)
	}
	app := &App{auth: auth, user: users, activityLog: activities, redis: rd, i18n: lcl, lo: &lo}
	app.consts.Store(&constants{})

	original := ko
	t.Cleanup(func() { ko = original })
	ko = koanf.New(".")

	hash, err := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(
		`INSERT INTO users (type, email, first_name, last_name, enabled, "password")
		 VALUES ('contact', 'customer@example.com', 'Test', '', true, $1)`, string(hash)); err != nil {
		t.Fatal(err)
	}

	ctx := &fasthttp.RequestCtx{}
	ctx.Init(&fasthttp.Request{}, nil /** remoteAddr **/, nil /** logger **/)
	ctx.Request.Header.SetMethod("POST")
	ctx.Request.SetRequestURI(testAppBaseURL + "/api/v1/auth/login")
	ctx.Request.Header.SetContentType("application/json")
	ctx.Request.SetBodyString(`{"email":"customer@example.com","password":"wrong"}`)
	r := &fastglue.Request{RequestCtx: ctx, Context: app}
	if err := handleLogin(r); err != nil {
		t.Fatal(err)
	}
	if got := ctx.Response.StatusCode(); got != fasthttp.StatusBadRequest {
		t.Fatalf("wrong password status = %d, body=%s", got, ctx.Response.Body())
	}
	if len(ctx.Response.Header.Peek("Set-Cookie")) > 0 {
		t.Fatal("failed login issued a session cookie")
	}
}

func TestLoginAudienceMatrix(t *testing.T) {
	f := newPortalAPIFixture(t, "login_audience_matrix")
	hash, err := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	f.newUser(t, umodels.UserTypeAgent, "agent@example.com", true, string(hash))
	f.newUser(t, umodels.UserTypeContact, "customer@example.com", true, string(hash))

	login := func(t *testing.T, email, audience, credential string) *fastglue.Request {
		t.Helper()
		payload := map[string]string{"email": email, "password": credential}
		if audience != "" {
			payload["audience"] = audience
		}
		body, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		r := f.request("POST", testAppBaseURL+"/api/v1/auth/login", string(body), nil, "")
		if err := handleLogin(r); err != nil {
			t.Fatal(err)
		}
		return r
	}

	for _, tc := range []struct {
		name           string
		email          string
		audience       string
		Password       string
		wantStatus     int
		wantType       string
		wantErrorType  string
		wantMessageKey string
	}{
		{"agent signs in on agent tab", "agent@example.com", "agent", "secret", fasthttp.StatusOK, "agent", "", ""},
		{"contact signs in on portal tab", "customer@example.com", "portal", "secret", fasthttp.StatusOK, "contact", "", ""},
		{"portal tab rejects agent", "agent@example.com", "portal", "secret", fasthttp.StatusForbidden, "", "PermissionException", "auth.useAgentSignIn"},
		{"agent tab rejects contact", "customer@example.com", "agent", "secret", fasthttp.StatusForbidden, "", "PermissionException", "auth.useCustomerSignIn"},
		{"empty audience keeps legacy agent login", "agent@example.com", "", "secret", fasthttp.StatusOK, "agent", "", ""},
		{"empty audience keeps legacy contact login", "customer@example.com", "", "secret", fasthttp.StatusOK, "contact", "", ""},
		{"invalid audience rejected", "agent@example.com", "admin", "secret", fasthttp.StatusBadRequest, "", "InputException", "globals.messages.badRequest"},
		{"wrong password hides agent role on portal tab", "agent@example.com", "portal", "wrong", fasthttp.StatusBadRequest, "", "InputException", "user.invalidEmailPassword"},
		{"wrong password hides contact role on agent tab", "customer@example.com", "agent", "wrong", fasthttp.StatusBadRequest, "", "InputException", "user.invalidEmailPassword"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := login(t, tc.email, tc.audience, tc.Password)
			requireStatus(t, r, tc.wantStatus)
			if tc.wantStatus == fasthttp.StatusOK {
				if len(r.RequestCtx.Response.Header.PeekCookie("libredesk_session")) == 0 {
					t.Fatal("successful login issued no session cookie")
				}
				var body struct {
					Data umodels.User `json:"data"`
				}
				if err := json.Unmarshal(r.RequestCtx.Response.Body(), &body); err != nil {
					t.Fatal(err)
				}
				if body.Data.Type != tc.wantType {
					t.Fatalf("login type = %q, want %q", body.Data.Type, tc.wantType)
				}
				return
			}
			if len(r.RequestCtx.Response.Header.PeekCookie("libredesk_session")) != 0 {
				t.Fatal("rejected login issued a session cookie")
			}
			var body struct {
				Message   string `json:"message"`
				ErrorType string `json:"error_type"`
			}
			if err := json.Unmarshal(r.RequestCtx.Response.Body(), &body); err != nil {
				t.Fatal(err)
			}
			if body.ErrorType != tc.wantErrorType {
				t.Fatalf("error type = %q, want %q", body.ErrorType, tc.wantErrorType)
			}
			if want := f.app.i18n.T(tc.wantMessageKey); body.Message != want {
				t.Fatalf("error message = %q, want %q", body.Message, want)
			}
		})
	}
}

func TestContactPasswordLoginAfterPortalPasswordSetup(t *testing.T) {
	db := testutil.NewDB(t, "cmd_login_portal_password")
	lo := logf.New(logf.Opts{Writer: io.Discard})
	lcl := testutil.NewI18n(t)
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
	activities, err := activitylog.New(activitylog.Opts{DB: db, Lo: &lo, I18n: lcl})
	if err != nil {
		t.Fatal(err)
	}
	app := &App{auth: auth, user: users, activityLog: activities, redis: rd, i18n: lcl, lo: &lo}
	app.consts.Store(&constants{})

	original := ko
	t.Cleanup(func() { ko = original })
	ko = koanf.New(".")

	var contactID int
	if err := db.Get(&contactID, `INSERT INTO users (type, email, first_name, last_name, enabled) VALUES ('contact', 'customer@example.com', 'Test', '', true) RETURNING id`); err != nil {
		t.Fatal(err)
	}
	const portalPassword = "Aa1!" + "abcdefghij"
	if err := users.SetContactPassword(contactID, portalPassword); err != nil {
		t.Fatal(err)
	}

	ctx := &fasthttp.RequestCtx{}
	ctx.Init(&fasthttp.Request{}, nil /** remoteAddr **/, nil /** logger **/)
	ctx.Request.Header.SetMethod("POST")
	ctx.Request.SetRequestURI(testAppBaseURL + "/api/v1/auth/login")
	ctx.Request.Header.SetContentType("application/json")
	ctx.Request.SetBodyString(`{"email":"customer@example.com","password":"` + portalPassword + `"}`)
	r := &fastglue.Request{RequestCtx: ctx, Context: app}
	if err := handleLogin(r); err != nil {
		t.Fatal(err)
	}
	if got := ctx.Response.StatusCode(); got != fasthttp.StatusOK {
		t.Fatalf("login status = %d, body=%s", got, ctx.Response.Body())
	}
	var body struct {
		Data umodels.User `json:"data"`
	}
	if err := json.Unmarshal(ctx.Response.Body(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Data.Type != umodels.UserTypeContact {
		t.Fatalf("login type = %q, want contact", body.Data.Type)
	}

	var cookie fasthttp.Cookie
	cookie.SetKey("libredesk_session")
	if !ctx.Response.Header.Cookie(&cookie) {
		t.Fatal("missing contact session cookie")
	}
	sessCtx := &fasthttp.RequestCtx{}
	sessCtx.Init(&fasthttp.Request{}, nil /** remoteAddr **/, nil /** logger **/)
	sessCtx.Request.SetRequestURI(testAppBaseURL + "/")
	sessCtx.Request.Header.SetCookie("libredesk_session", string(cookie.Value()))
	sessUser, err := auth.ValidateSession(&fastglue.Request{RequestCtx: sessCtx, Context: app})
	if err != nil || sessUser.Type != umodels.UserTypeContact {
		t.Fatalf("session user=%+v err=%v", sessUser, err)
	}
}

func TestLoginEndpointsRequireJSONAndCSRF(t *testing.T) {
	app := newAuthTestApp(t)
	app.consts.Store(&constants{AppBaseURL: testAppBaseURL, PortalEnabled: true})
	csrfToken := signedCSRFToken(t, app, "")
	request := func(path, body, csrf string) *fastglue.Request {
		ctx := &fasthttp.RequestCtx{}
		ctx.Init(&fasthttp.Request{}, nil /** remoteAddr **/, nil /** logger **/)
		ctx.Request.Header.SetMethod("POST")
		ctx.Request.SetRequestURI(testAppBaseURL + path)
		ctx.Request.Header.SetContentType("application/json")
		ctx.Request.SetBodyString(body)
		if csrf != "" {
			ctx.Request.Header.SetCookie("csrf_token", csrf)
			ctx.Request.Header.Set("X-CSRFTOKEN", csrf)
		}
		return &fastglue.Request{RequestCtx: ctx, Context: app}
	}
	endpoints := []struct {
		name    string
		path    string
		handler fastglue.FastRequestHandler
	}{
		{"portal login code", "/api/v1/portal/login/code", portalEnabled(checkCSRF(handlePortalLoginCode))},
		{"portal login verify", "/api/v1/portal/login/verify", portalEnabled(checkCSRF(handlePortalLoginVerify))},
		{"portal login 2FA", "/api/v1/portal/login/2fa", portalEnabled(checkCSRF(handlePortalLogin2FA))},
		{"agent login", "/api/v1/auth/login", checkCSRF(sessionLogin(handleLogin))},
		{"agent login 2FA", "/api/v1/auth/login/2fa", checkCSRF(sessionLogin(handleLogin2FA))},
	}

	for _, endpoint := range endpoints {
		t.Run(endpoint.name, func(t *testing.T) {
			t.Run("form-urlencoded", func(t *testing.T) {
				r := request(endpoint.path, `{"email":"x@example.com","code":"123456"}`, csrfToken)
				r.RequestCtx.Request.Header.SetContentType("application/x-www-form-urlencoded")
				r.RequestCtx.Request.Header.Set("Origin", testAppBaseURL)
				if err := endpoint.handler(r); err != nil {
					t.Fatal(err)
				}
				requireStatus(t, r, fasthttp.StatusUnsupportedMediaType)
			})

			t.Run("missing token", func(t *testing.T) {
				r := request(endpoint.path, `{"email":"x@example.com","code":"123456"}`, "")
				if err := endpoint.handler(r); err != nil {
					t.Fatal(err)
				}
				requireStatus(t, r, fasthttp.StatusForbidden)
			})

			t.Run("mismatched token", func(t *testing.T) {
				r := request(endpoint.path, `{"email":"x@example.com","code":"123456"}`, csrfToken)
				r.RequestCtx.Request.Header.Set("X-CSRFTOKEN", "other")
				if err := endpoint.handler(r); err != nil {
					t.Fatal(err)
				}
				requireStatus(t, r, fasthttp.StatusForbidden)
			})
		})
	}
}

func TestLoginEndpointsAcceptSameOriginJSON(t *testing.T) {
	f := newPortalAPIFixture(t, "login_endpoint_same_origin")
	request := func(path, body string) *fastglue.Request {
		r := f.request("POST", testAppBaseURL+path, body, nil, "csrf")
		r.RequestCtx.Request.Header.Set("Origin", testAppBaseURL)
		return r
	}
	setPassword := func(id int) {
		t.Helper()
		hash, err := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.MinCost)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.db.Exec(`UPDATE users SET "password" = $1, "password_set" = true WHERE id = $2`, string(hash), id); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("agent login", func(t *testing.T) {
		agentID := f.newUser(t, "agent", "same-origin-agent@example.com", true, "")
		setPassword(agentID)
		r := request("/api/v1/auth/login", `{"email":"same-origin-agent@example.com","password":"secret"}`)
		if err := checkCSRF(sessionLogin(handleLogin))(r); err != nil {
			t.Fatal(err)
		}
		requireStatus(t, r, fasthttp.StatusOK)
	})

	t.Run("agent login 2FA", func(t *testing.T) {
		agentID := f.newUser(t, "agent", "same-origin-agent-2fa@example.com", true, "")
		setPassword(agentID)
		f.enableTOTP(t, agentID)

		login := request("/api/v1/auth/login", `{"email":"same-origin-agent-2fa@example.com","password":"secret"}`)
		if err := checkCSRF(sessionLogin(handleLogin))(login); err != nil {
			t.Fatal(err)
		}
		requireStatus(t, login, fasthttp.StatusOK)
		challenge := loginChallenge(t, login)

		verify := request("/api/v1/auth/login/2fa", `{"challenge":"`+challenge+`","code":"`+currentTOTPCode(t)+`"}`)
		if err := checkCSRF(sessionLogin(handleLogin2FA))(verify); err != nil {
			t.Fatal(err)
		}
		requireStatus(t, verify, fasthttp.StatusOK)
	})

	t.Run("portal login code", func(t *testing.T) {
		const email = "same-origin-code@example.com"
		if err := f.app.redis.Set(t.Context(), portalOTPResendPrefix+email, "held", portalOTPResendTTL).Err(); err != nil {
			t.Fatal(err)
		}
		r := request("/api/v1/portal/login/code", `{"email":"`+email+`"}`)
		if err := portalEnabled(checkCSRF(handlePortalLoginCode))(r); err != nil {
			t.Fatal(err)
		}
		requireStatus(t, r, fasthttp.StatusOK)
	})

	t.Run("portal login verify and 2FA", func(t *testing.T) {
		const email = "same-origin-contact@example.com"
		contactID := f.newUser(t, "contact", email, true, "")
		f.enableTOTP(t, contactID)
		if err := f.app.redis.Set(t.Context(), portalOTPPrefix+email, `{"code":"123456"}`, portalOTPTTL).Err(); err != nil {
			t.Fatal(err)
		}

		verify := request("/api/v1/portal/login/verify", `{"email":"`+email+`","code":"123456"}`)
		if err := portalEnabled(checkCSRF(handlePortalLoginVerify))(verify); err != nil {
			t.Fatal(err)
		}
		requireStatus(t, verify, fasthttp.StatusOK)
		challenge := loginChallenge(t, verify)

		login := request("/api/v1/portal/login/2fa", `{"challenge":"`+challenge+`","code":"`+currentTOTPCode(t)+`"}`)
		if err := portalEnabled(checkCSRF(handlePortalLogin2FA))(login); err != nil {
			t.Fatal(err)
		}
		requireStatus(t, login, fasthttp.StatusOK)
	})
}

func loginChallenge(t *testing.T, r *fastglue.Request) string {
	t.Helper()
	var body struct {
		Data struct {
			Challenge string `json:"challenge"`
		} `json:"data"`
	}
	if err := json.Unmarshal(r.RequestCtx.Response.Body(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Data.Challenge == "" {
		t.Fatalf("login response has no challenge: %s", r.RequestCtx.Response.Body())
	}
	return body.Data.Challenge
}
