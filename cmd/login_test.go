package main

import (
	"encoding/json"
	"io"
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
	auth, err := authpkg.New(authpkg.Config{SessionLifetime: time.Hour}, lcl, rd, &lo, nil /** dialControl **/)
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
	app := &App{auth: auth, user: users, activityLog: activities, i18n: lcl, lo: &lo}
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
		})
	}
}

func TestSharedLogoutClearsContactSession(t *testing.T) {
	lo := logf.New(logf.Opts{Writer: io.Discard})
	lcl := testutil.NewI18n(t)
	mr := miniredis.RunT(t)
	rd := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rd.Close() })
	auth, err := authpkg.New(authpkg.Config{SessionLifetime: time.Hour}, lcl, rd, &lo, nil /** dialControl **/)
	if err != nil {
		t.Fatal(err)
	}
	app := &App{auth: auth, i18n: lcl, lo: &lo}

	login := &fasthttp.RequestCtx{}
	login.Init(&fasthttp.Request{}, nil /** remoteAddr **/, nil /** logger **/)
	login.Request.SetRequestURI(testAppBaseURL + "/")
	if err := auth.SaveSession(amodels.User{ID: 5, Type: "contact"}, &fastglue.Request{RequestCtx: login, Context: app}); err != nil {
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
	ctx.Request.Header.SetCookie("csrf_token", "csrf")
	ctx.Request.Header.Set("X-CSRFTOKEN", "csrf")
	r := &fastglue.Request{RequestCtx: ctx, Context: app}
	if err := sharedSessionAuth(handleLogout)(r); err != nil {
		t.Fatal(err)
	}
	if got := ctx.Response.StatusCode(); got != fasthttp.StatusOK {
		t.Fatalf("logout status = %d, body=%s", got, ctx.Response.Body())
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
	auth, err := authpkg.New(authpkg.Config{SessionLifetime: time.Hour}, lcl, rd, &lo, nil /** dialControl **/)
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
	app := &App{auth: auth, user: users, activityLog: activities, i18n: lcl, lo: &lo}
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

func TestContactPasswordLoginAfterPortalPasswordSetup(t *testing.T) {
	db := testutil.NewDB(t, "cmd_login_portal_password")
	lo := logf.New(logf.Opts{Writer: io.Discard})
	lcl := testutil.NewI18n(t)
	mr := miniredis.RunT(t)
	rd := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rd.Close() })
	auth, err := authpkg.New(authpkg.Config{SessionLifetime: time.Hour}, lcl, rd, &lo, nil /** dialControl **/)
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
	app := &App{auth: auth, user: users, activityLog: activities, i18n: lcl, lo: &lo}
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
