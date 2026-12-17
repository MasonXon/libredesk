package main

import (
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"strings"
	"testing"

	amodels "github.com/abhinavxd/libredesk/internal/auth/models"
	"github.com/abhinavxd/libredesk/internal/role"
	"github.com/abhinavxd/libredesk/internal/testutil"
	usermgr "github.com/abhinavxd/libredesk/internal/user"
	"github.com/jmoiron/sqlx"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
	"github.com/zerodha/logf"
)

func newCreateTestApp(t *testing.T, dbName string) (*App, *sqlx.DB) {
	t.Helper()
	db := testutil.NewDB(t, dbName)
	lo := logf.New(logf.Opts{Writer: io.Discard})
	lcl := testutil.NewI18n(t)
	users, err := usermgr.New(lcl, usermgr.Opts{DB: db, Lo: &lo})
	if err != nil {
		t.Fatal(err)
	}
	roles, err := role.New(role.Opts{DB: db, Lo: &lo, I18n: lcl})
	if err != nil {
		t.Fatal(err)
	}
	app := &App{user: users, role: roles, i18n: lcl, lo: &lo}
	app.consts.Store(&constants{PortalEnabled: true, AppBaseURL: testAppBaseURL})
	return app, db
}

func newCreateRequest(app *App, method, uri string) *fastglue.Request {
	ctx := &fasthttp.RequestCtx{}
	ctx.Init(&fasthttp.Request{}, nil, nil)
	ctx.Request.Header.SetMethod(method)
	ctx.Request.SetRequestURI(uri)
	return &fastglue.Request{RequestCtx: ctx, Context: app}
}

func TestCreateAgentWithInitialPassword(t *testing.T) {
	app, db := newCreateTestApp(t, "create_agent_password")
	var adminID int
	if err := db.Get(&adminID, `INSERT INTO users (type, email, first_name) VALUES ('agent', 'admin@example.com', 'Admin') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	db.MustExec(`INSERT INTO user_roles (user_id, role_id) SELECT $1, id FROM roles WHERE name = 'Admin'`, adminID)

	create := func(email, newPassword string) *fastglue.Request {
		t.Helper()
		body := fmt.Sprintf(`{"first_name":"Ada","last_name":"Lovelace","email":%q,"roles":["Agent"],"new_password":%q}`, email, newPassword)
		if newPassword == "" {
			body = fmt.Sprintf(`{"first_name":"Ada","last_name":"Lovelace","email":%q,"roles":["Agent"]}`, email)
		}
		r := newCreateRequest(app, "POST", testAppBaseURL+"/api/v1/agents")
		r.RequestCtx.Request.Header.SetContentType("application/json")
		r.RequestCtx.Request.SetBodyString(body)
		r.RequestCtx.SetUserValue("user", amodels.User{ID: adminID})
		if err := handleCreateAgent(r); err != nil {
			t.Fatal(err)
		}
		return r
	}

	const password = "Test-Password-123!"
	r := create("new-agent@example.com", password)
	requireStatus(t, r, fasthttp.StatusOK)
	if _, err := app.user.VerifyPassword("new-agent@example.com", []byte(password)); err != nil {
		t.Fatalf("VerifyPassword: %v", err)
	}
	var passwordSet bool
	if err := db.Get(&passwordSet, `SELECT "password_set" FROM users WHERE email = $1`, "new-agent@example.com"); err != nil {
		t.Fatal(err)
	}
	if !passwordSet {
		t.Fatal("password_set = false, want true")
	}
	if body := string(r.RequestCtx.Response.Body()); strings.Contains(body, password) || strings.Contains(body, "new_password") {
		t.Fatalf("response exposes password: %s", body)
	}

	r = create("weak-agent@example.com", "weak")
	requireStatus(t, r, fasthttp.StatusBadRequest)
	var count int
	if err := db.Get(&count, `SELECT COUNT(*) FROM users WHERE email = $1`, "weak-agent@example.com"); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("created %d agents for weak password", count)
	}

	r = create("random-agent@example.com", "")
	requireStatus(t, r, fasthttp.StatusOK)
	if err := db.Get(&passwordSet, `SELECT "password_set" FROM users WHERE email = $1`, "random-agent@example.com"); err != nil {
		t.Fatal(err)
	}
	if passwordSet {
		t.Fatal("password_set = true for empty initial password")
	}
	if _, err := app.user.VerifyPassword("random-agent@example.com", []byte("")); err == nil {
		t.Fatal("empty password authenticated against random hash")
	}
}

func TestCreateContactWithInitialPassword(t *testing.T) {
	app, db := newCreateTestApp(t, "create_contact_password")
	create := func(fields map[string]string) *fastglue.Request {
		t.Helper()
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		for key, value := range fields {
			if err := w.WriteField(key, value); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		r := newCreateRequest(app, "POST", testAppBaseURL+"/api/v1/contacts")
		r.RequestCtx.Request.Header.SetContentType(w.FormDataContentType())
		r.RequestCtx.Request.SetBody(buf.Bytes())
		if err := handleCreateContact(r); err != nil {
			t.Fatal(err)
		}
		return r
	}

	const password = "Test-Password-123!"
	r := create(map[string]string{
		"first_name":   "Customer",
		"email":        "new-contact@example.com",
		"new_password": password,
	})
	requireStatus(t, r, fasthttp.StatusOK)
	if _, err := app.user.VerifyPassword("new-contact@example.com", []byte(password)); err != nil {
		t.Fatalf("VerifyPassword: %v", err)
	}
	var passwordSet bool
	if err := db.Get(&passwordSet, `SELECT "password_set" FROM users WHERE email = $1`, "new-contact@example.com"); err != nil {
		t.Fatal(err)
	}
	if !passwordSet {
		t.Fatal("password_set = false, want true")
	}
	if body := string(r.RequestCtx.Response.Body()); strings.Contains(body, password) || strings.Contains(body, "new_password") {
		t.Fatalf("response exposes password: %s", body)
	}

	r = create(map[string]string{
		"first_name":   "Weak",
		"email":        "weak-contact@example.com",
		"new_password": "weak",
	})
	requireStatus(t, r, fasthttp.StatusBadRequest)
	var count int
	if err := db.Get(&count, `SELECT COUNT(*) FROM users WHERE email = $1`, "weak-contact@example.com"); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("created %d contacts for weak password", count)
	}

	r = create(map[string]string{
		"first_name": "Random",
		"email":      "random-contact@example.com",
	})
	requireStatus(t, r, fasthttp.StatusOK)
	if err := db.Get(&passwordSet, `SELECT "password_set" FROM users WHERE email = $1`, "random-contact@example.com"); err != nil {
		t.Fatal(err)
	}
	if passwordSet {
		t.Fatal("password_set = true for empty initial password")
	}
	if _, err := app.user.VerifyPassword("random-contact@example.com", []byte("")); err == nil {
		t.Fatal("empty password authenticated against random hash")
	}
}
