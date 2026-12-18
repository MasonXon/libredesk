package main

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"

	tmpl "github.com/abhinavxd/libredesk/internal/template"
	"github.com/jmoiron/sqlx"
	"github.com/knadh/stuffbin"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
)

func TestCSATPagesSendSecurityHeaders(t *testing.T) {
	app := newValidatorTestApp(t)
	fs, err := stuffbin.NewLocalFS("/", "../static:static")
	if err != nil {
		t.Fatal(err)
	}
	funcMap := getTmplFuncs(app.consts.Load().(*constants), app.i18n, fs)
	webTpls, err := parseWebTemplates(funcMap, fs)
	if err != nil {
		t.Fatal(err)
	}
	db := sqlx.NewDb(sql.OpenDB(templateTestConnector{}), "postgres")
	t.Cleanup(func() { db.Close() })
	app.tmpl, err = tmpl.New(app.lo, db, webTpls, nil /** email templates **/, funcMap, app.i18n)
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"csat", "csat-widget"} {
		t.Run(name, func(t *testing.T) {
			ctx := &fasthttp.RequestCtx{}
			ctx.Init(&fasthttp.Request{}, nil /** remoteAddr **/, nil /** logger **/)
			ctx.Request.Header.SetMethod("GET")
			ctx.Request.SetRequestURI(testAppBaseURL + "/csat/test-uuid")
			r := &fastglue.Request{RequestCtx: ctx, Context: app}
			data := map[string]any{
				"Data": map[string]any{
					"Title": "CSAT",
					"CSAT": map[string]any{
						"UUID":      "test-uuid",
						"Responded": false,
					},
				},
			}
			if err := renderCSATPage(r, name, data); err != nil {
				t.Fatal(err)
			}
			if got := r.RequestCtx.Response.StatusCode(); got != fasthttp.StatusOK {
				t.Fatalf("status = %d, body=%s", got, r.RequestCtx.Response.Body())
			}
			headers := map[string]string{
				"X-Content-Type-Options":  "nosniff",
				"Referrer-Policy":         "strict-origin-when-cross-origin",
				"X-Frame-Options":         "SAMEORIGIN",
				"Content-Security-Policy": "frame-ancestors 'self'",
			}
			for key, want := range headers {
				if got := string(r.RequestCtx.Response.Header.Peek(key)); got != want {
					t.Fatalf("%s = %q, want %q", key, got, want)
				}
			}
		})
	}
}

type templateTestConnector struct{}

func (templateTestConnector) Connect(context.Context) (driver.Conn, error) {
	return templateTestConn{}, nil
}

func (templateTestConnector) Driver() driver.Driver {
	return templateTestDriver{}
}

type templateTestDriver struct{}

func (templateTestDriver) Open(string) (driver.Conn, error) {
	return templateTestConn{}, nil
}

type templateTestConn struct{}

func (templateTestConn) Prepare(string) (driver.Stmt, error) {
	return templateTestStmt{}, nil
}

func (templateTestConn) Close() error {
	return nil
}

func (templateTestConn) Begin() (driver.Tx, error) {
	return nil, errors.New("transactions are not supported")
}

type templateTestStmt struct{}

func (templateTestStmt) Close() error {
	return nil
}

func (templateTestStmt) NumInput() int {
	return -1
}

func (templateTestStmt) Exec([]driver.Value) (driver.Result, error) {
	return nil, errors.New("exec is not supported")
}

func (templateTestStmt) Query([]driver.Value) (driver.Rows, error) {
	return nil, errors.New("query is not supported")
}
