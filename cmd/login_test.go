package main

import (
	"encoding/json"
	"io"
	"testing"
	"time"

	activitylog "github.com/abhinavxd/libredesk/internal/activity_log"
	authpkg "github.com/abhinavxd/libredesk/internal/auth"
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
	users, err := user.New(lcl, user.Opts{DB: db, Lo: &lo})
	if err != nil {
		t.Fatal(err)
	}
	activities, err := activitylog.New(activitylog.Opts{DB: db, Lo: &lo, I18n: lcl})
	if err != nil {
		t.Fatal(err)
	}
	app := &App{auth: auth, user: users, activityLog: activities, i18n: lcl, lo: &lo}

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
			ctx.Request.SetBodyString(`{"email":"` + email + `","password":"secret"}`)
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
	users, err := user.New(lcl, user.Opts{DB: db, Lo: &lo})
	if err != nil {
		t.Fatal(err)
	}
	activities, err := activitylog.New(activitylog.Opts{DB: db, Lo: &lo, I18n: lcl})
	if err != nil {
		t.Fatal(err)
	}
	app := &App{auth: auth, user: users, activityLog: activities, i18n: lcl, lo: &lo}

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
