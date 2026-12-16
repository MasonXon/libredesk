package main

import (
	"encoding/json"
	"io"
	"testing"

	tmpl "github.com/abhinavxd/libredesk/internal/template"
	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/knadh/stuffbin"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
	"github.com/zerodha/logf"
)

func newGeneralSettingsFixture(t *testing.T, dbName string) portalAPIFixture {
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
	return f
}

func generalSettingsRequest(t *testing.T, f portalAPIFixture, overrides map[string]any) *fastglue.Request {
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

func force2FAEnforcedAt(t *testing.T, f portalAPIFixture) int64 {
	t.Helper()
	var enforcedAt int64
	if err := f.db.Get(&enforcedAt, `SELECT value::bigint FROM settings WHERE "key" = 'app.force_2fa_enforced_at'`); err != nil {
		t.Fatal(err)
	}
	return enforcedAt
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
