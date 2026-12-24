package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"github.com/abhinavxd/libredesk/internal/oidc"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"time"

	authpkg "github.com/abhinavxd/libredesk/internal/auth"
	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/alicebob/miniredis/v2"
	"github.com/go-jose/go-jose/v4"
	"github.com/golang-jwt/jwt/v5"
	"github.com/knadh/koanf/v2"
	"github.com/knadh/stuffbin"
	"github.com/redis/go-redis/v9"
	"strings"
	"testing"

	activitylog "github.com/abhinavxd/libredesk/internal/activity_log"
	"github.com/abhinavxd/libredesk/internal/helpcenter"
	hcmodels "github.com/abhinavxd/libredesk/internal/helpcenter/models"
	"github.com/abhinavxd/libredesk/internal/inbox"
	notifier "github.com/abhinavxd/libredesk/internal/notification"
	"github.com/abhinavxd/libredesk/internal/portalform"
	pfmodels "github.com/abhinavxd/libredesk/internal/portalform/models"
	tmpl "github.com/abhinavxd/libredesk/internal/template"
	"github.com/zerodha/logf"

	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/abhinavxd/libredesk/internal/user"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/jmoiron/sqlx"
	"github.com/valyala/fasthttp"
	"github.com/volatiletech/null/v9"
	"github.com/zerodha/fastglue"
)

type portalCredentialRedisHook struct{ fail string }

type portalTestSettings struct{ rootURL string }

func (s portalTestSettings) GetAppRootURL() (string, error) { return s.rootURL, nil }

func (h *portalCredentialRedisHook) DialHook(next redis.DialHook) redis.DialHook { return next }
func (h *portalCredentialRedisHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return next
}

// ProcessHook fails credential reads without interrupting the owning portal-session lookup.
func (h *portalCredentialRedisHook) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		args := cmd.Args()
		if len(args) > 1 && cmd.Name() == h.fail && (h.fail == "hget" || strings.HasPrefix(fmt.Sprint(args[1]), widgetSessionPrefix)) {
			return fmt.Errorf("forced credential lookup failure")
		}
		return next(ctx, cmd)
	}
}

func TestPortalStatusLabel(t *testing.T) {
	lcl := testutil.NewI18n(t)
	tests := []struct {
		category   string
		lastSender string
		wantLabel  string
		wantClass  string
	}{
		{"open", "contact", "In progress", "open"},
		{"open", "", "In progress", "open"},
		{"open", "agent", "Awaiting your reply", "waiting"},
		{"waiting", "agent", "Awaiting your reply", "waiting"},
		{"waiting", "contact", "In progress", "open"},
		{"resolved", "agent", "Resolved", "resolved"},
		{"resolved", "contact", "Resolved", "resolved"},
	}
	for _, tt := range tests {
		label, class := portalStatusLabel(lcl, &constants{}, tt.category, tt.lastSender)
		if label != tt.wantLabel || class != tt.wantClass {
			t.Errorf("portalStatusLabel(%q, %q) = (%q, %q), want (%q, %q)",
				tt.category, tt.lastSender, label, class, tt.wantLabel, tt.wantClass)
		}
	}
}

func TestPortalReturnTo(t *testing.T) {
	const base = "https://support.example.com"
	tests := []struct{ raw, want string }{
		{"", "/portal"},
		{"/portal", "/portal"},
		{"/portal/tickets/42", "/portal/tickets/42"},
		{"/portal/tickets/new?article=refunds", "/portal/tickets/new?article=refunds"},
		{"/portal/tickets/new?article=refunds&article_locale=fr", "/portal/tickets/new?article=refunds&article_locale=fr"},
		{"  /portal  ", "/portal"},
		{"https://support.example.com/portal/tickets/42", "/portal/tickets/42"},
		// Anything outside /portal is not a portal page, so it is not a redirect target.
		{"/hc/docs/en", "/portal"},
		{"https://support.example.com/hc/docs/en", "/portal"},
		{"/portalish", "/portal"},
		{"//evil.example.com/portal", "/portal"},
		{"/\\evil.example.com", "/portal"},
		{"https://support.example.com.evil.com/portal", "/portal"},
		{"https://evil.example.com/portal", "/portal"},
		{"javascript:alert(1)", "/portal"},
		{"/portal/x\r\nSet-Cookie: a=b", "/portal"},
	}
	for _, tt := range tests {
		if got := portalReturnTo(base, tt.raw); got != tt.want {
			t.Errorf("portalReturnTo(%q) = %q, want %q", tt.raw, got, tt.want)
		}
	}
	if got := portalReturnTo("", "https://support.example.com/portal"); got != "/portal" {
		t.Errorf("portalReturnTo with no base URL = %q, want /portal", got)
	}
}

func TestMatchAcceptLanguage(t *testing.T) {
	allowed := []string{"en-US", "fr", "de"}
	tests := []struct {
		header string
		want   string
		wantOK bool
	}{
		{"fr", "fr", true},
		{"FR", "fr", true},
		{"fr-CA", "fr", true},
		{"en-GB,en;q=0.9", "en-US", true},
		{"de;q=0.2,fr;q=0.9", "fr", true},
		{"de;q=0,fr;q=0.1", "fr", true},
		{"ja,ko;q=0.8", "", false},
		{"", "", false},
		{"*", "", false},
	}
	for _, tt := range tests {
		got, ok := matchAcceptLanguage(tt.header, allowed)
		if got != tt.want || ok != tt.wantOK {
			t.Errorf("matchAcceptLanguage(%q) = (%q, %v), want (%q, %v)", tt.header, got, ok, tt.want, tt.wantOK)
		}
	}
}

func TestPortalLocaleUsesOnlyChineseAndEnglish(t *testing.T) {
	fs, err := stuffbin.NewLocalFS("/", "../i18n:i18n")
	if err != nil {
		t.Fatal(err)
	}
	app := &App{fs: fs}
	original := ko
	t.Cleanup(func() { ko = original })
	ko = koanf.New(".")

	codes := portalLocales(app)
	if len(codes) != 2 || !slices.Contains(codes, "zh-CN") || !slices.Contains(codes, "en-US") {
		t.Fatalf("portal locales = %v, want zh-CN and en-US only", codes)
	}

	ko.Set("app.lang", "fr-FR")
	r := request(testAppBaseURL + "/portal")
	if got := portalLocale(app, r); got != "en-US" {
		t.Fatalf("unsupported app language resolved to %q, want en-US", got)
	}

	r.RequestCtx.Request.Header.SetCookie(portalLocaleCookie, "fr-FR")
	r.RequestCtx.Request.Header.Set("Accept-Language", "zh-CN")
	if got := portalLocale(app, r); got != "zh-CN" {
		t.Fatalf("zh-CN Accept-Language resolved to %q", got)
	}

	r.RequestCtx.Request.Header.SetCookie(portalLocaleCookie, "en-GB")
	r.RequestCtx.Request.Header.Set("Accept-Language", "fr-FR")
	if got := portalLocale(app, r); got != "en-US" {
		t.Fatalf("unsupported cookie and Accept-Language resolved to %q, want en-US", got)
	}
}

func TestPortalLocaleCookieUsesRootPath(t *testing.T) {
	original := ko
	t.Cleanup(func() { ko = original })
	ko = koanf.New(".")

	setRequest := request(testAppBaseURL + "/portal/locale?lang=en-US")
	setPortalLocaleCookie(setRequest, "en-US")
	setCookies := responseCookies(setRequest)
	if !slices.ContainsFunc(setCookies, func(cookie string) bool {
		return strings.HasPrefix(cookie, portalLocaleCookie+"=en-US;") && strings.Contains(cookie, "path=/;")
	}) {
		t.Fatalf("locale cookie is not readable on portal APIs: %v", setCookies)
	}
	if !slices.ContainsFunc(setCookies, func(cookie string) bool {
		return strings.HasPrefix(cookie, portalLocaleCookie+"=;") && strings.Contains(cookie, "path=/portal;")
	}) {
		t.Fatalf("old /portal locale cookie was not cleared: %v", setCookies)
	}

	clearRequest := request(testAppBaseURL + "/portal/locale?lang=fr-FR")
	clearPortalLocaleCookie(clearRequest)
	clearCookies := responseCookies(clearRequest)
	for _, path := range []string{"/", "/portal"} {
		if !slices.ContainsFunc(clearCookies, func(cookie string) bool {
			return strings.HasPrefix(cookie, portalLocaleCookie+"=;") && strings.Contains(cookie, "path="+path+";")
		}) {
			t.Fatalf("locale cookie at path %s was not cleared: %v", path, clearCookies)
		}
	}
}

func responseCookies(r *fastglue.Request) []string {
	var cookies []string
	r.RequestCtx.Response.Header.VisitAll(func(key, value []byte) {
		if string(key) == "Set-Cookie" {
			cookies = append(cookies, string(value))
		}
	})
	return cookies
}

func TestPortalLoginRotatesCSRFCookie(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_login_csrf_rotation")
	f.newUser(t, "contact", "rotate@example.com", true, "")

	before := "csrf-before-portal-login"
	r := f.request("GET", testAppBaseURL+"/portal", "", map[string]string{"csrf_token": before}, "")
	if err := startPortalSession(r, "rotate@example.com", portalViaCode, "/portal"); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusSeeOther)
	if token := responseCookie(t, r, "csrf_token"); token == "" || token == before {
		t.Fatalf("portal login did not rotate the csrf token: %q", token)
	}
}

func TestPortalTicketDTOIncludesLocalizableStatusAndAssignee(t *testing.T) {
	assignee, err := json.Marshal(umodels.ChatUser{FirstName: "Mei", LastName: "Zhang"})
	if err != nil {
		t.Fatal(err)
	}
	dto := portalTicketToDTO(testutil.NewI18n(t), &constants{}, time.UTC, cmodels.Conversation{
		ReferenceNumber:       "42",
		Subject:               null.StringFrom("Help"),
		StatusCategory:        null.StringFrom("open"),
		LastInteractionSender: null.StringFrom("agent"),
		CreatedAt:             time.Now(),
		Assignee:              assignee,
	})
	if dto.StatusKey != "waiting" || dto.StatusClass != "waiting" {
		t.Fatalf("status = %q/%q, want waiting", dto.StatusKey, dto.StatusClass)
	}
	if dto.AssigneeFirstName != "Mei" || dto.AssigneeLastName != "Zhang" || dto.AssigneeName != "Mei Zhang" {
		t.Fatalf("assignee = %+v", dto)
	}
}

func TestPortalFormAnswersOptions(t *testing.T) {
	for _, tc := range []struct {
		name, fieldType, value string
		options                []string
		required, wantError    bool
	}{
		{"text with stale options", "text", "new answer", []string{"old"}, false, false},
		{"number with stale options", "number", "0", []string{"old"}, false, false},
		{"not a number", "number", "abc", nil, false, true},
		{"infinite number", "number", "Inf", nil, false, true},
		{"nan number", "number", "NaN", nil, false, true},
		{"negative number", "number", "-12", []string{"old"}, false, false},
		{"select member", "select", "yes", []string{"yes", "no"}, false, false},
		{"select nonmember", "select", "other", []string{"yes", "no"}, false, true},
		{"select empty options", "select", "yes", nil, false, true},
		{"select duplicate options", "select", "yes", []string{"yes", "yes"}, false, false},
		{"optional empty", "select", "", []string{"yes"}, false, false},
		{"required empty", "select", "", []string{"yes"}, true, true},
		{"oversized text", "text", strings.Repeat("x", 501), nil, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := request("/portal/tickets")
			r.RequestCtx.Request.Header.SetMethod("POST")
			r.RequestCtx.Request.PostArgs().Set("field_answer", tc.value)
			form := pfmodels.Form{Fields: []pfmodels.Field{{Key: "answer", Label: "Answer", Type: tc.fieldType, Target: pfmodels.TargetAttribute, AttributeKey: "answer", Options: tc.options, Required: tc.required}}}
			_, _, key, _ := portalFormAnswers(r, form)
			if (key != "") != tc.wantError {
				t.Fatalf("error = %q, wantError %v", key, tc.wantError)
			}
		})
	}
}

func TestPortalArticleLocaleAndPublication(t *testing.T) {
	db := testutil.NewDB(t, "portal_article")
	lo := logf.New(logf.Opts{})
	lcl := testutil.NewI18n(t)
	hc, err := helpcenter.New(helpcenter.Opts{DB: db, Lo: &lo, I18n: lcl})
	if err != nil {
		t.Fatal(err)
	}
	forms, err := portalform.New(portalform.Opts{DB: db, Lo: &lo, I18n: lcl})
	if err != nil {
		t.Fatal(err)
	}
	db.MustExec(`INSERT INTO portal_forms (id, name) VALUES (1, 'Default'), (2, 'French')`)
	db.MustExec(`INSERT INTO help_centers (id, name, slug, default_locale, allowed_locales) VALUES (1, 'Help', 'help', 'en', '["en", "fr"]')`)
	db.MustExec(`INSERT INTO article_collections (id, help_center_id, slug, locale, name, is_published) VALUES (1, 1, 'help', 'fr', 'Help', true), (2, 1, 'hidden', 'fr', 'Hidden', false)`)
	db.MustExec(`INSERT INTO help_articles (collection_id, slug, locale, title, status, portal_form_id) VALUES (1, 'refunds', 'fr', 'Remboursements', 'published', 2), (1, 'draft', 'fr', 'Draft', 'draft', 2), (2, 'hidden', 'fr', 'Hidden', 'published', 2)`)
	app := &App{helpcenter: hc, portalForm: forms}
	app.consts.Store(&constants{PortalHelpCenterID: 1, PortalFormID: 1})
	for _, tc := range []struct {
		slug, locale string
		valid        bool
	}{
		{"refunds", "fr", true}, {"refunds", "en", false}, {"refunds", "", false},
		{"refunds", "de", false}, {"draft", "fr", false}, {"hidden", "fr", false},
		{"missing", "fr", false}, {"", "fr", false},
	} {
		t.Run(tc.slug+"/"+tc.locale, func(t *testing.T) {
			article := portalArticle(app, tc.slug, tc.locale)
			if (article.ID > 0) != tc.valid {
				t.Fatalf("article = %+v", article)
			}
			form, err := portalTicketForm(app, article)
			if err != nil {
				t.Fatal(err)
			}
			if tc.valid && (article.Title != "Remboursements" || form.ID != 2) {
				t.Fatalf("article/form mismatch: %+v / %+v", article, form)
			}
		})
	}
	db.MustExec(`UPDATE help_centers SET is_active = false WHERE id = 1`)
	if article := portalArticle(app, "refunds", "fr"); article.ID != 0 {
		t.Fatal("inactive help center accepted")
	}
	app.consts.Store(&constants{PortalFormID: 9999})
	if form, err := portalTicketForm(app, hcmodels.Article{}); err != nil || !form.AskSubject {
		t.Fatalf("missing form fallback = %+v, %v", form, err)
	}
	app.consts.Store(&constants{PortalFormID: 1})
	db.MustExec(`DROP TABLE portal_forms CASCADE`)
	if _, err := portalTicketForm(app, hcmodels.Article{}); err == nil {
		t.Fatal("database failure became an empty form")
	}
}

func TestPortalOIDCLoginRedirectsToCallbackOrigin(t *testing.T) {
	db := testutil.NewDB(t, "portal_oidc_origin")
	lo := logf.New(logf.Opts{})
	providers, err := oidc.New(oidc.Opts{DB: db, Lo: &lo, I18n: testutil.NewI18n(t)}, portalTestSettings{rootURL: "https://app.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	db.MustExec(`INSERT INTO oidc (id, name, provider, provider_url, client_id, client_secret, enabled_for_portal) VALUES (1, 'Provider', 'custom', 'https://id.example.com', '', '', true)`)
	app := &App{oidc: providers, lo: &lo}
	app.consts.Store(&constants{PortalEnabled: true, AppBaseURL: "https://app.example.com"})
	for _, returnTo := range []string{"/portal/tickets/new?article=refunds&article_locale=fr", "https://evil.example.com/portal"} {
		r := request("https://help.example.com/portal/oidc/1/login?return=" + url.QueryEscape(returnTo))
		r.Context = app
		r.RequestCtx.SetUserValue("id", "1")
		if err := handlePortalOIDCLogin(r); err != nil {
			t.Fatal(err)
		}
		if r.RequestCtx.Response.StatusCode() != 303 {
			t.Fatal("expected redirect")
		}
		target, err := url.Parse(string(r.RequestCtx.Response.Header.Peek("Location")))
		if err != nil {
			t.Fatal(err)
		}
		if target.Scheme != "https" || target.Host != "app.example.com" || target.Path != "/portal/oidc/1/login" {
			t.Fatalf("wrong callback origin: %s", target)
		}
		if target.Query().Get("return") != portalReturnTo("https://app.example.com", returnTo) {
			t.Fatalf("wrong return path: %s", target)
		}
		if len(r.RequestCtx.Response.Header.Peek("Set-Cookie")) != 0 {
			t.Fatal("state cookie was set before reaching callback origin")
		}
	}
}

func TestPortalOIDCRejectsUnverifiedEmail(t *testing.T) {
	f := newPortalOIDCFixture(t, "portal_oidc_email")
	for _, code := range []string{"unverified", "missing"} {
		t.Run(code, func(t *testing.T) {
			r := f.callback(t, code, "")
			if got := string(r.RequestCtx.Response.Header.Peek("Location")); !strings.HasSuffix(got, "/portal/login?error=oidc_email_unverified") {
				t.Fatalf("unverified email accepted: %s", got)
			}
			if keys := f.mr.Keys(); len(keys) != 0 {
				t.Fatalf("unexpected session state: %v", keys)
			}
		})
	}
}

func TestPortalOIDCVerifiedLogin(t *testing.T) {
	f := newPortalOIDCFixture(t, "portal_oidc_login")
	f.db.MustExec(`INSERT INTO users (type, first_name, last_name, email) VALUES ('agent', 'Agent', '', 'agent@example.com')`)
	f.db.MustExec(`INSERT INTO users (type, first_name, last_name, email, enabled) VALUES ('contact', 'Customer', '', 'customer@example.com', true)`)
	f.db.MustExec(`INSERT INTO users (type, first_name, last_name, email, enabled) VALUES ('contact', 'Off', '', 'disabled@example.com', false)`)

	t.Run("verified email signs in and returns to the page", func(t *testing.T) {
		r := f.callback(t, "verified", "/portal/tickets/new?article=refunds")
		if got := string(r.RequestCtx.Response.Header.Peek("Location")); !strings.HasSuffix(got, "/portal/tickets/new?article=refunds") {
			t.Fatalf("redirect = %q", got)
		}
		token := ""
		r.RequestCtx.Response.Header.VisitAllCookie(func(key, value []byte) {
			c := fasthttp.AcquireCookie()
			defer fasthttp.ReleaseCookie(c)
			if c.ParseBytes(value) == nil && string(key) == "libredesk_session" && len(c.Value()) > 0 {
				token = string(c.Value())
			}
		})
		if token == "" {
			t.Fatal("no shared session cookie issued")
		}
		sessCtx := &fasthttp.RequestCtx{}
		sessCtx.Init(&fasthttp.Request{}, nil /** remoteAddr **/, nil /** logger **/)
		sessCtx.Request.SetRequestURI("https://app.example.com/")
		sessCtx.Request.Header.SetCookie("libredesk_session", token)
		sessUser, err := f.app.auth.ValidateSession(&fastglue.Request{RequestCtx: sessCtx, Context: f.app})
		if err != nil || sessUser.Type != "contact" || sessUser.Email.String != "customer@example.com" {
			t.Fatalf("session user = %+v, %v", sessUser, err)
		}

		again := f.callback(t, "verified", "")
		if got := string(again.RequestCtx.Response.Header.Peek("Location")); !strings.HasSuffix(got, "/portal") {
			t.Fatalf("second login redirect = %q", got)
		}
		var contacts int
		if err := f.db.Get(&contacts, `SELECT COUNT(*) FROM users WHERE email = 'customer@example.com'`); err != nil || contacts != 1 {
			t.Fatalf("second login created %d contacts: %v", contacts, err)
		}
	})

	for code, wantErr := range map[string]string{"agent": "agent_email", "disabled": "disabled"} {
		t.Run(code, func(t *testing.T) {
			before := len(f.mr.Keys())
			r := f.callback(t, code, "")
			if got := string(r.RequestCtx.Response.Header.Peek("Location")); !strings.HasSuffix(got, "/portal/login?error="+wantErr) {
				t.Fatalf("redirect = %q, want error %s", got, wantErr)
			}
			if after := len(f.mr.Keys()); after != before {
				t.Fatalf("refused login left %d new redis keys", after-before)
			}
		})
	}
}

func TestPortalOIDCRejectsFlowWithoutRole(t *testing.T) {
	f := newPortalOIDCFixture(t, "portal_oidc_missing_role")
	state := portalOIDCStatePrefix + "missing-role"
	if err := f.rd.HSet(t.Context(), portalOIDCFlowPrefix+state, map[string]any{
		"nonce":         "test-nonce",
		"provider_id":   "1",
		"code_verifier": "test-verifier",
		"return_to":     "/portal",
	}).Err(); err != nil {
		t.Fatal(err)
	}

	r := request("https://app.example.com/api/v1/oidc/1/finish?code=verified&state=" + state)
	r.RequestCtx.Init2(nil, nil, false)
	r.Context = f.app
	r.RequestCtx.SetUserValue("id", "1")
	r.RequestCtx.Request.Header.SetCookie(portalOIDCStateCookie, state)
	if err := handlePortalOIDCCallback(r); err != nil {
		t.Fatal(err)
	}
	if got := string(r.RequestCtx.Response.Header.Peek("Location")); !strings.HasSuffix(got, "/portal/login?error=oidc") {
		t.Fatalf("redirect = %q", got)
	}
	if len(r.RequestCtx.Response.Header.PeekCookie("libredesk_session")) != 0 {
		t.Fatal("flow without role issued a session")
	}
}

func TestPortalOIDCRequiresTOTP(t *testing.T) {
	f := newPortalOIDCFixture(t, "portal_oidc_totp")
	var contactID int
	if err := f.db.Get(&contactID, `
		INSERT INTO users (type, first_name, last_name, email, enabled, totp_secret, totp_enabled)
		VALUES ('contact', 'Customer', '', 'customer@example.com', true, $1, true)
		RETURNING id
	`, testTOTPSecret); err != nil {
		t.Fatal(err)
	}

	r := f.callback(t, "verified", "/portal/tickets")
	location, err := url.Parse(string(r.RequestCtx.Response.Header.Peek("Location")))
	if err != nil {
		t.Fatal(err)
	}
	if location.Path != "/portal/login" {
		t.Fatalf("redirect = %q", location)
	}
	token := location.Query().Get("two_factor_challenge")
	if token == "" {
		t.Fatalf("redirect = %q, want a two-factor challenge", location)
	}
	if len(r.RequestCtx.Response.Header.PeekCookie("libredesk_session")) != 0 {
		t.Fatal("session cookie issued before the second factor")
	}
	challenge, err := readTOTPChallenge(f.app, token)
	if err != nil || challenge.UserID != contactID || challenge.Type != umodels.UserTypeContact || challenge.Return != "/portal/tickets" {
		t.Fatalf("challenge = %+v, %v", challenge, err)
	}
}

func TestPortalOIDCRespectsForcedTwoFactorWindow(t *testing.T) {
	f := newPortalOIDCFixture(t, "portal_oidc_forced_2fa")
	f.db.MustExec(`INSERT INTO users (type, first_name, last_name, email, enabled) VALUES ('contact', 'Customer', '', 'customer@example.com', true)`)

	t.Run("expired window redirects to setup", func(t *testing.T) {
		f.app.consts.Store(&constants{PortalEnabled: true, AppBaseURL: "https://app.example.com", Force2FAAll: true})
		r := f.callback(t, "verified", "/portal/tickets")
		location := string(r.RequestCtx.Response.Header.Peek("Location"))
		target, err := url.Parse(location)
		if err != nil {
			t.Fatalf("redirect = %q", location)
		}
		if target.Path != "/portal" || target.Query().Get("setup2fa") != "1" || target.Query().Get("next") != "/portal/tickets" {
			t.Fatalf("redirect = %q", location)
		}
		cookies := map[string]string{"libredesk_session": responseCookie(t, r, "libredesk_session")}
		check := request("https://app.example.com/api/v1/portal/session")
		check.RequestCtx.Request.Header.SetCookie("libredesk_session", cookies["libredesk_session"])
		check.Context = f.app
		pending, err := f.app.auth.GetSessionValue(check, session2FAEnrollmentPending)
		if err != nil || !sessionBoolValue(pending) {
			t.Fatalf("pending session value = %v, %v", pending, err)
		}
	})

	t.Run("active window keeps the original redirect", func(t *testing.T) {
		enforcedAt := time.Now().Add(-time.Hour).Unix()
		f.app.consts.Store(&constants{
			PortalEnabled:      true,
			AppBaseURL:         "https://app.example.com",
			Force2FAAll:        true,
			Force2FAGraceHours: 48,
			Force2FAEnforcedAt: enforcedAt,
		})
		r := f.callback(t, "verified", "/portal/tickets")
		if location := string(r.RequestCtx.Response.Header.Peek("Location")); !strings.HasSuffix(location, "/portal/tickets") {
			t.Fatalf("redirect = %q", location)
		}
		cookies := map[string]string{"libredesk_session": responseCookie(t, r, "libredesk_session")}
		check := request("https://app.example.com/api/v1/portal/session")
		check.RequestCtx.Request.Header.SetCookie("libredesk_session", cookies["libredesk_session"])
		check.Context = f.app
		deadline, err := f.app.auth.GetSessionValue(check, session2FAEnrollmentDeadline)
		storedDeadline, ok := sessionInt64Value(deadline)
		if err != nil || !ok || storedDeadline != enforcedAt+48*3600 {
			t.Fatalf("session deadline = %v, %v", deadline, err)
		}
	})
}

func TestAgentOIDCRespectsForcedTwoFactorWindow(t *testing.T) {
	f := newPortalOIDCFixture(t, "agent_oidc_forced_2fa")
	f.db.MustExec(`INSERT INTO users (type, first_name, last_name, email, enabled) VALUES ('agent', 'Agent', '', 'agent@example.com', true)`)
	activities, err := activitylog.New(activitylog.Opts{DB: f.db, Lo: f.app.lo, I18n: f.app.i18n})
	if err != nil {
		t.Fatal(err)
	}
	f.app.activityLog = activities

	sessionToken := func(r *fastglue.Request) string {
		t.Helper()
		var token string
		r.RequestCtx.Response.Header.VisitAllCookie(func(_, value []byte) {
			cookie := fasthttp.AcquireCookie()
			defer fasthttp.ReleaseCookie(cookie)
			if err := cookie.ParseBytes(value); err == nil && string(cookie.Key()) == "libredesk_session" {
				token = string(cookie.Value())
			}
		})
		return token
	}
	callback := func(t *testing.T) *fastglue.Request {
		t.Helper()
		r := request("https://app.example.com/api/v1/oidc/1/finish?code=agent&state=agent-state")
		r.RequestCtx.Init2(nil, nil, false)
		r.Context = f.app
		r.RequestCtx.SetUserValue("id", "1")
		if _, err := setSessionValues(f.app, r, map[string]any{
			oidcStateSessKey:    "agent-state",
			oidcNonceSessKey:    "test-nonce",
			oidcVerifierSessKey: "test-verifier",
			oidcRoleSessKey:     oidcRoleAgent,
			oidcNextSessKey:     "/inboxes/all",
		}); err != nil {
			t.Fatal(err)
		}
		r.RequestCtx.Request.Header.SetCookie("libredesk_session", responseCookie(t, r, "libredesk_session"))
		if err := handleOIDCCallback(r); err != nil {
			t.Fatal(err)
		}
		return r
	}

	t.Run("expired window redirects to setup", func(t *testing.T) {
		f.app.consts.Store(&constants{AppBaseURL: "https://app.example.com", Force2FAAgents: true})
		r := callback(t)
		location, err := url.Parse(string(r.RequestCtx.Response.Header.Peek("Location")))
		if err != nil {
			t.Fatal(err)
		}
		if location.Path != "/account/profile" || location.Query().Get("setup2fa") != "1" || location.Query().Get("next") != "/inboxes/all" {
			t.Fatalf("redirect = %q", location)
		}
		token := sessionToken(r)
		if token == "" {
			t.Fatal("no login session cookie issued")
		}
		check := request("https://app.example.com/api/v1/portal/session")
		check.RequestCtx.Request.Header.SetCookie("libredesk_session", token)
		check.Context = f.app
		pending, err := f.app.auth.GetSessionValue(check, session2FAEnrollmentPending)
		if err != nil || !sessionBoolValue(pending) {
			t.Fatalf("pending agent session value = %v, %v", pending, err)
		}
	})

	t.Run("active window keeps the original redirect", func(t *testing.T) {
		enforcedAt := time.Now().Add(-time.Hour).Unix()
		f.app.consts.Store(&constants{
			AppBaseURL:         "https://app.example.com",
			Force2FAAgents:     true,
			Force2FAGraceHours: 48,
			Force2FAEnforcedAt: enforcedAt,
		})
		r := callback(t)
		if location := string(r.RequestCtx.Response.Header.Peek("Location")); !strings.HasSuffix(location, "/inboxes/all") {
			t.Fatalf("redirect = %q", location)
		}
		token := sessionToken(r)
		if token == "" {
			t.Fatal("no login session cookie issued")
		}
		check := request("https://app.example.com/api/v1/portal/session")
		check.RequestCtx.Request.Header.SetCookie("libredesk_session", token)
		check.Context = f.app
		deadline, err := f.app.auth.GetSessionValue(check, session2FAEnrollmentDeadline)
		storedDeadline, ok := sessionInt64Value(deadline)
		if err != nil || !ok || storedDeadline != enforcedAt+48*3600 {
			t.Fatalf("session deadline = %v, %v", deadline, err)
		}
	})
}

func TestPortalOIDCSelfRegistration(t *testing.T) {
	f := newPortalOIDCFixture(t, "portal_oidc_self_registration")
	f.db.MustExec(`UPDATE oidc SET require_approval = true WHERE id = 1`)
	const email = "new@example.com"

	t.Run("pending request when self-registration is off", func(t *testing.T) {
		before := len(f.mr.Keys())
		r := f.callback(t, "new", "")
		if got := string(r.RequestCtx.Response.Header.Peek("Location")); !strings.HasSuffix(got, "/portal/login?error=oidc_pending_approval") {
			t.Fatalf("redirect = %q", got)
		}
		if after := len(f.mr.Keys()); after != before {
			t.Fatalf("refused login left %d new redis keys", after-before)
		}
		var contacts int
		if err := f.db.Get(&contacts, `SELECT COUNT(*) FROM users WHERE email = $1`, email); err != nil {
			t.Fatal(err)
		}
		if contacts != 0 {
			t.Fatalf("self-registration off created %d contacts", contacts)
		}
		var requests int
		if err := f.db.Get(&requests, `SELECT COUNT(*) FROM sso_access_requests WHERE email = $1 AND status = 'pending'`, email); err != nil {
			t.Fatal(err)
		}
		if requests != 1 {
			t.Fatalf("self-registration off created %d access requests, want 1", requests)
		}
		again := f.callback(t, "new", "")
		if got := string(again.RequestCtx.Response.Header.Peek("Location")); !strings.HasSuffix(got, "/portal/login?error=oidc_pending_approval") {
			t.Fatalf("repeat redirect = %q", got)
		}
		if err := f.db.Get(&requests, `SELECT COUNT(*) FROM sso_access_requests WHERE email = $1 AND status = 'pending'`, email); err != nil {
			t.Fatal(err)
		}
		if requests != 1 {
			t.Fatalf("repeat login created %d access requests, want 1", requests)
		}
	})

	t.Run("self-registration on still requires approval", func(t *testing.T) {
		f.app.consts.Store(&constants{PortalEnabled: true, PortalSelfRegistrationEnabled: true, AppBaseURL: "https://app.example.com"})
		r := f.callback(t, "new", "")
		if got := string(r.RequestCtx.Response.Header.Peek("Location")); !strings.HasSuffix(got, "/portal/login?error=oidc_pending_approval") {
			t.Fatalf("redirect = %q", got)
		}
		var contacts int
		if err := f.db.Get(&contacts, `SELECT COUNT(*) FROM users WHERE email = $1`, email); err != nil {
			t.Fatal(err)
		}
		if contacts != 0 {
			t.Fatalf("self-registration on created %d contacts", contacts)
		}
		var requests int
		if err := f.db.Get(&requests, `SELECT COUNT(*) FROM sso_access_requests WHERE email = $1 AND status = 'pending'`, email); err != nil {
			t.Fatal(err)
		}
		if requests != 1 {
			t.Fatalf("self-registration on created %d access requests, want 1", requests)
		}
	})
}

func TestPortalOIDCDefaultProvisionsWithoutSelfRegistration(t *testing.T) {
	f := newPortalOIDCFixture(t, "portal_oidc_default_provision")
	f.db.MustExec(`INSERT INTO users (type, first_name, last_name, email) VALUES ('agent', 'Agent', '', 'agent@example.com')`)

	t.Run("unknown email creates a contact and signs in", func(t *testing.T) {
		r := f.callback(t, "new", "")
		if got := string(r.RequestCtx.Response.Header.Peek("Location")); !strings.HasSuffix(got, "/portal") {
			t.Fatalf("redirect = %q", got)
		}
		responseCookie(t, r, "libredesk_session")
		var contact struct {
			ID      int    `db:"id"`
			Type    string `db:"type"`
			Enabled bool   `db:"enabled"`
		}
		if err := f.db.Get(&contact, `SELECT id, type, enabled FROM users WHERE email = 'new@example.com'`); err != nil {
			t.Fatal(err)
		}
		if contact.Type != umodels.UserTypeContact || !contact.Enabled {
			t.Fatalf("provisioned contact = %+v", contact)
		}
		var request struct {
			Status        string `db:"status"`
			Decision      string `db:"decision"`
			DecidedByNull bool   `db:"decided_by_null"`
			CreatedUserID int    `db:"created_user_id"`
		}
		if err := f.db.Get(&request, `
			SELECT status, decision, decided_by IS NULL AS decided_by_null, created_user_id
			FROM sso_access_requests WHERE email = 'new@example.com'
		`); err != nil {
			t.Fatal(err)
		}
		if request.Status != umodels.SSOAccessStatusApproved || request.Decision != umodels.SSOAccessDecisionContact ||
			!request.DecidedByNull || request.CreatedUserID != contact.ID {
			t.Fatalf("provisioned request = %+v", request)
		}
		expectNoEmail(t, f.emailMessages)
	})

	t.Run("existing agent still rejected", func(t *testing.T) {
		r := f.callback(t, "agent", "")
		if got := string(r.RequestCtx.Response.Header.Peek("Location")); !strings.HasSuffix(got, "/portal/login?error=agent_email") {
			t.Fatalf("redirect = %q", got)
		}
	})
}

// portalOIDCFixture is a fake OIDC provider whose token endpoint signs an ID token for the email the auth code names.
type portalOIDCFixture struct {
	app           *App
	db            *sqlx.DB
	mr            *miniredis.Miniredis
	rd            *redis.Client
	provider      authpkg.Provider
	emailMessages <-chan notifier.Message
}

// portalOIDCEmails maps each fake auth code to the email claim and email_verified flag it returns.
var portalOIDCEmails = map[string]struct {
	email    string
	verified any
}{
	"unverified":           {"customer@example.com", false},
	"missing":              {"customer@example.com", nil},
	"verified":             {"customer@example.com", true},
	"agent":                {"Agent@Example.com", true},
	"disabled":             {"disabled@example.com", true},
	"new":                  {"new@example.com", true},
	"unknown":              {"unknown@example.com", true},
	"allowlist-agent":      {"allowlisted-agent@example.com", true},
	"allowlist-disabled":   {"allowlisted-disabled@example.com", true},
	"allowlist-contact":    {"allowlisted-contact@example.com", true},
	"allowlist-unverified": {"allowlisted-unverified@example.com", false},
	"allowlist-sub":        {"allowlisted-sub@sub.example.com", true},
}

func newPortalOIDCFixture(t *testing.T, dbName string) portalOIDCFixture {
	t.Helper()
	db := testutil.NewDB(t, dbName)
	lo := logf.New(logf.Opts{})
	lcl := testutil.NewI18n(t)
	fs, err := stuffbin.NewLocalFS("/", "../i18n:i18n", "../static:static")
	if err != nil {
		t.Fatal(err)
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var issuer string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			json.NewEncoder(w).Encode(map[string]any{"issuer": issuer, "authorization_endpoint": issuer + "/auth", "token_endpoint": issuer + "/token", "jwks_uri": issuer + "/keys", "userinfo_endpoint": issuer + "/userinfo", "id_token_signing_alg_values_supported": []string{"RS256"}})
		case "/userinfo":
			json.NewEncoder(w).Encode(map[string]any{"sub": "customer", "email": "customer@example.com", "email_verified": false})
		case "/keys":
			json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "test", Algorithm: "RS256", Use: "sig"}}})
		case "/token":
			who := portalOIDCEmails[r.FormValue("code")]
			claims := jwt.MapClaims{"iss": issuer, "aud": "portal-test", "sub": "customer", "exp": time.Now().Add(time.Minute).Unix(), "nonce": "test-nonce", "email": who.email}
			if who.verified != nil {
				claims["email_verified"] = who.verified
			}
			token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
			token.Header["kid"] = "test"
			signed, err := token.SignedString(key)
			if err != nil {
				t.Error(err)
				w.WriteHeader(500)
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"access_token": "access", "token_type": "Bearer", "id_token": signed})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	issuer = server.URL
	mr := miniredis.RunT(t)
	rd := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rd.Close() })
	provider := authpkg.Provider{ID: 1, ProviderURL: issuer, ClientID: "portal-test", RedirectURL: func() (string, error) { return "https://app.example.com/api/v1/oidc/1/finish", nil }}
	auth, err := authpkg.New(authpkg.Config{Providers: []authpkg.Provider{provider}, SigningKey: testCSRFSigningKey}, lcl, rd, &lo, nil)
	if err != nil {
		t.Fatal(err)
	}
	providers, err := oidc.New(oidc.Opts{DB: db, Lo: &lo, I18n: lcl}, portalTestSettings{rootURL: "https://app.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	users, err := user.New(lcl, user.Opts{DB: db, Lo: &lo, EncryptionKey: "0123456789abcdef0123456789abcdef"})
	if err != nil {
		t.Fatal(err)
	}
	db.MustExec(`INSERT INTO oidc (id, name, provider, provider_url, client_id, client_secret, enabled_for_portal) VALUES (1, 'Provider', 'custom', $1, '', '', true)`, issuer)
	app := &App{oidc: providers, auth: auth, user: users, redis: rd, lo: &lo, i18n: lcl, fs: fs}
	app.consts.Store(&constants{PortalEnabled: true, AppBaseURL: "https://app.example.com"})

	emailTpls, err := stuffbin.ParseTemplatesGlob(getTmplFuncs(app.consts.Load().(*constants), lcl, fs), fs, "/static/email-templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	app.tmpl, err = tmpl.New(&lo, db, nil, emailTpls, getTmplFuncs(app.consts.Load().(*constants), lcl, fs), lcl)
	if err != nil {
		t.Fatal(err)
	}
	emailProvider := &recordingEmailProvider{sent: make(chan notifier.Message, 32)}
	app.notifier = notifier.NewService(map[string]notifier.Notifier{notifier.ProviderEmail: emailProvider}, 1, 32, &lo)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		app.notifier.Run(ctx)
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})

	return portalOIDCFixture{app: app, db: db, mr: mr, rd: rd, provider: provider, emailMessages: emailProvider.sent}
}

// callback runs the portal OIDC callback for a fake auth code, with the flow state a login would have stored.
func (f portalOIDCFixture) callback(t *testing.T, code, returnTo string) *fastglue.Request {
	t.Helper()
	state := portalOIDCStatePrefix + code
	if err := f.rd.HSet(t.Context(), portalOIDCFlowPrefix+state, map[string]any{
		"role":          oidcRolePortal,
		"nonce":         "test-nonce",
		"provider_id":   "1",
		"code_verifier": "test-verifier",
		"return_to":     returnTo,
	}).Err(); err != nil {
		t.Fatal(err)
	}
	r := request("https://app.example.com/api/v1/oidc/1/finish?code=" + code + "&state=" + state)
	r.RequestCtx.Init2(nil, nil, false)
	r.Context = f.app
	r.RequestCtx.SetUserValue("id", "1")
	r.RequestCtx.Request.Header.SetCookie(portalOIDCStateCookie, state)
	if err := handlePortalOIDCCallback(r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestPortalOTPCheckScript(t *testing.T) {
	mr := miniredis.RunT(t)
	rd := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rd.Close() })
	const key = portalOTPPrefix + "jane@example.com"
	pending := func(t *testing.T, raw string) {
		t.Helper()
		if err := rd.Set(t.Context(), key, raw, portalOTPTTL).Err(); err != nil {
			t.Fatal(err)
		}
	}
	check := func(t *testing.T, code string) int {
		t.Helper()
		res, err := checkPortalOTPScript.Run(t.Context(), rd, []string{key}, code, portalOTPMaxAttempts).Int()
		if err != nil {
			t.Fatal(err)
		}
		return res
	}

	t.Run("correct code works once", func(t *testing.T) {
		pending(t, `{"code":"123456"}`)
		if check(t, "123456") != 1 {
			t.Fatal("correct code rejected")
		}
		if check(t, "123456") != 0 {
			t.Fatal("code accepted a second time")
		}
	})

	t.Run("wrong guesses keep ttl and hit the attempt cap", func(t *testing.T) {
		pending(t, `{"code":"123456"}`)
		mr.FastForward(time.Minute)
		for i := 1; i < portalOTPMaxAttempts; i++ {
			if check(t, "000000") != 0 {
				t.Fatal("wrong code accepted")
			}
			if ttl := mr.TTL(key); ttl <= 0 || ttl > portalOTPTTL-time.Minute {
				t.Fatalf("wrong guess %d reset or dropped the expiry: %v", i, ttl)
			}
		}
		if check(t, "000000") != 0 || mr.Exists(key) {
			t.Fatal("code survived the last allowed wrong guess")
		}
		if check(t, "123456") != 0 {
			t.Fatal("correct code accepted after the attempt cap")
		}
	})

	t.Run("expired code", func(t *testing.T) {
		pending(t, `{"code":"123456"}`)
		mr.FastForward(portalOTPTTL + time.Second)
		if check(t, "123456") != 0 {
			t.Fatal("expired code accepted")
		}
	})

}

func TestPortalSessionLifecycle(t *testing.T) {
	mr := miniredis.RunT(t)
	rd := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rd.Close() })
	app := &App{redis: rd}

	token, err := createPortalSession(app, 42, portalViaCode)
	if err != nil {
		t.Fatal(err)
	}
	other, err := createPortalSession(app, 43, portalViaOIDC)
	if err != nil {
		t.Fatal(err)
	}
	if contactID, _, err := loadPortalSession(app, token); err != nil || contactID != 42 {
		t.Fatalf("loadPortalSession = (%d, %v)", contactID, err)
	}

	// Each load restarts the 30 day expiry, so an active customer stays signed in.
	mr.FastForward(portalSessionTTL - time.Hour)
	if _, _, err := loadPortalSession(app, token); err != nil {
		t.Fatalf("active session expired: %v", err)
	}
	mr.FastForward(2 * time.Hour)
	if _, _, err := loadPortalSession(app, token); err != nil {
		t.Fatalf("session did not slide: %v", err)
	}
	if _, _, err := loadPortalSession(app, other); err == nil {
		t.Fatal("idle session outlived its expiry")
	}

	if err := deletePortalSession(app, token); err != nil {
		t.Fatal(err)
	}
	if _, _, err := loadPortalSession(app, token); err == nil {
		t.Fatal("deleted session still loads")
	}
}

func TestPortalPageAuth(t *testing.T) {
	db := testutil.NewDB(t, "portal_page_auth")
	lo := logf.New(logf.Opts{})
	lcl := testutil.NewI18n(t)
	users, err := user.New(lcl, user.Opts{DB: db, Lo: &lo, EncryptionKey: "0123456789abcdef0123456789abcdef"})
	if err != nil {
		t.Fatal(err)
	}
	mr := miniredis.RunT(t)
	rd := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rd.Close() })
	app := &App{user: users, redis: rd, lo: &lo}
	app.consts.Store(&constants{PortalEnabled: true, AppBaseURL: "https://support.example.com"})

	var contactID, disabledID, agentID int
	for _, u := range []struct {
		id       *int
		userType string
		enabled  bool
	}{{&contactID, "contact", true}, {&disabledID, "contact", false}, {&agentID, "agent", true}} {
		if err := db.Get(u.id, `INSERT INTO users (type, first_name, last_name, enabled) VALUES ($1, 'Jane', '', $2) RETURNING id`, u.userType, u.enabled); err != nil {
			t.Fatal(err)
		}
	}
	session := func(t *testing.T, userID int) (string, string) {
		t.Helper()
		token, err := createPortalSession(app, userID, portalViaCode)
		if err != nil {
			t.Fatal(err)
		}
		_, csrf, err := loadPortalSession(app, token)
		if err != nil {
			t.Fatal(err)
		}
		return token, csrf
	}
	serve := func(t *testing.T, method, uri, token string, csrf *string) (*fastglue.Request, bool) {
		t.Helper()
		r := request("https://support.example.com" + uri)
		r.Context = app
		r.RequestCtx.Request.Header.SetMethod(method)
		if token != "" {
			r.RequestCtx.Request.Header.SetCookie(portalSessionCookie, token)
		}
		if csrf != nil {
			r.RequestCtx.Request.PostArgs().Set("csrf", *csrf)
		}
		called := false
		if err := portalPage(func(r *fastglue.Request) error {
			called = true
			if got := r.RequestCtx.UserValue(ctxPortalContactID); got != contactID {
				t.Fatalf("handler got contact %v, want %d", got, contactID)
			}
			return nil
		})(r); err != nil {
			t.Fatal(err)
		}
		return r, called
	}
	location := func(r *fastglue.Request) string {
		return string(r.RequestCtx.Response.Header.Peek("Location"))
	}

	token, csrf := session(t, contactID)
	wrong := "wrong"

	t.Run("valid session", func(t *testing.T) {
		if _, called := serve(t, "GET", "/portal", token, nil); !called {
			t.Fatal("GET with a valid session was refused")
		}
		if _, called := serve(t, "POST", "/portal/tickets", token, &csrf); !called {
			t.Fatal("POST with the session csrf was refused")
		}
	})

	for name, value := range map[string]*string{"missing csrf": nil, "wrong csrf": &wrong} {
		t.Run(name, func(t *testing.T) {
			r, called := serve(t, "POST", "/portal/tickets", token, value)
			if called || !strings.HasSuffix(location(r), "/portal/login") {
				t.Fatalf("POST ran or did not redirect to login: called=%v location=%q", called, location(r))
			}
		})
	}

	t.Run("no session keeps the requested page", func(t *testing.T) {
		r, called := serve(t, "GET", "/portal/tickets/42", "", nil)
		if called || !strings.HasSuffix(location(r), "/portal/login?return=%2Fportal%2Ftickets%2F42") {
			t.Fatalf("called=%v location=%q", called, location(r))
		}
		r, _ = serve(t, "POST", "/portal/tickets/42/reply", "unknown-token", &csrf)
		if !strings.HasSuffix(location(r), "/portal/login") {
			t.Fatalf("POST without a session redirected to %q", location(r))
		}
	})

	for name, userID := range map[string]int{"disabled contact": disabledID, "agent user": agentID} {
		t.Run(name, func(t *testing.T) {
			stale, _ := session(t, userID)
			r, called := serve(t, "GET", "/portal", stale, nil)
			if called || !strings.HasSuffix(location(r), "/portal/login") {
				t.Fatalf("called=%v location=%q", called, location(r))
			}
			if mr.Exists(portalSessionPrefix + stale) {
				t.Fatal("session kept after its user was refused")
			}
			var cleared int
			r.RequestCtx.Response.Header.VisitAllCookie(func(key, value []byte) {
				if string(key) == portalSessionCookie && strings.HasPrefix(string(value), portalSessionCookie+"=;") {
					cleared++
				}
			})
			if cleared != 2 {
				t.Fatalf("session cookie not cleared: %s", r.RequestCtx.Response.Header.String())
			}
		})
	}

	t.Run("portal disabled", func(t *testing.T) {
		app.consts.Store(&constants{PortalEnabled: false})
		r, called := serve(t, "GET", "/portal", token, nil)
		if called || r.RequestCtx.Response.StatusCode() != 404 {
			t.Fatalf("called=%v status=%d", called, r.RequestCtx.Response.StatusCode())
		}
	})
}

func TestPortalGuestPageCSRF(t *testing.T) {
	mr := miniredis.RunT(t)
	rd := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rd.Close() })
	lo := logf.New(logf.Opts{})
	app := &App{redis: rd, lo: &lo}
	app.consts.Store(&constants{PortalEnabled: true})
	live, err := createPortalSession(app, 7, portalViaCode)
	if err != nil {
		t.Fatal(err)
	}

	serve := func(t *testing.T, method, guest, session string, csrf *string) (*fastglue.Request, string, bool) {
		t.Helper()
		r := request("https://support.example.com/portal/login")
		r.Context = app
		r.RequestCtx.Request.Header.SetMethod(method)
		if guest != "" {
			r.RequestCtx.Request.Header.SetCookie(portalGuestCookie, guest)
		}
		if session != "" {
			r.RequestCtx.Request.Header.SetCookie(portalSessionCookie, session)
		}
		if csrf != nil {
			r.RequestCtx.Request.PostArgs().Set("csrf", *csrf)
		}
		var token string
		called := false
		if err := portalGuestPage(func(r *fastglue.Request) error {
			called = true
			token, _ = r.RequestCtx.UserValue(ctxPortalCSRF).(string)
			return nil
		})(r); err != nil {
			t.Fatal(err)
		}
		return r, token, called
	}
	refused := func(t *testing.T, r *fastglue.Request, called bool) {
		t.Helper()
		if called || !strings.HasSuffix(string(r.RequestCtx.Response.Header.Peek("Location")), "/portal/login") {
			t.Fatalf("POST was not refused: called=%v location=%q", called, r.RequestCtx.Response.Header.Peek("Location"))
		}
	}

	t.Run("first visit mints a token and its cookie", func(t *testing.T) {
		r, token, called := serve(t, "GET", "", "", nil)
		if !called || len(token) != 32 {
			t.Fatalf("called=%v token=%q", called, token)
		}
		if cookie := string(r.RequestCtx.Response.Header.PeekCookie(portalGuestCookie)); !strings.Contains(cookie, "="+token+";") || !strings.Contains(cookie, "path=/portal") {
			t.Fatalf("guest cookie = %q", cookie)
		}
		if _, again, _ := serve(t, "GET", token, "", nil); again != token {
			t.Fatalf("returning visit minted %q, want the existing %q", again, token)
		}
	})

	guest, wrong, empty := "guest-token", "other-token", ""
	t.Run("matching token", func(t *testing.T) {
		if _, _, called := serve(t, "POST", guest, "", &guest); !called {
			t.Fatal("POST with the matching guest token was refused")
		}
	})
	t.Run("wrong token", func(t *testing.T) {
		r, _, called := serve(t, "POST", guest, "", &wrong)
		refused(t, r, called)
	})
	t.Run("no guest cookie and empty token", func(t *testing.T) {
		r, _, called := serve(t, "POST", "", "", &empty)
		refused(t, r, called)
	})

	t.Run("signed-in GET goes to tickets", func(t *testing.T) {
		r, _, called := serve(t, "GET", "", live, nil)
		if called || !strings.HasSuffix(string(r.RequestCtx.Response.Header.Peek("Location")), "example.com/portal") {
			t.Fatalf("called=%v location=%q", called, r.RequestCtx.Response.Header.Peek("Location"))
		}
	})

}

func TestPortalFormSavedOptionsMatchAnswers(t *testing.T) {
	db := testutil.NewDB(t, "portal_form_roundtrip")
	lo := logf.New(logf.Opts{})
	forms, err := portalform.New(portalform.Opts{DB: db, Lo: &lo, I18n: testutil.NewI18n(t)})
	if err != nil {
		t.Fatal(err)
	}
	created, err := forms.Create(pfmodels.Form{Name: "Support", Fields: []pfmodels.Field{{
		Key: "category", Label: "Category", Type: pfmodels.FieldTypeSelect, Target: pfmodels.TargetMessage, Required: true,
		Options: []string{"Billing ", " Account access", "Billing"},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	form, err := forms.Get(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, answer := range []string{"Billing", "Account access", " Billing "} {
		r := request("/portal/tickets")
		r.RequestCtx.Request.Header.SetMethod("POST")
		r.RequestCtx.Request.PostArgs().Set("field_category", answer)
		_, lines, errKey, _ := portalFormAnswers(r, form)
		if errKey != "" || len(lines) != 1 || lines[0][1] != strings.TrimSpace(answer) {
			t.Fatalf("answer %q rejected against saved options %q: %s %v", answer, form.Fields[0].Options, errKey, lines)
		}
	}
}

func TestPortalAttachmentLimits(t *testing.T) {
	const mb = 1024 * 1024
	for _, tc := range []struct {
		name                                             string
		count, size, globalSize, portalSize, portalCount int
		wantCount                                        int
		wantError                                        string
	}{
		{"at both limits with repeated filenames", 2, mb, 5, 1, 2, 2, ""},
		{"too many repeated files", 3, 1, 5, 1, 2, 0, "portal.tooManyAttachments"},
		{"one byte too large", 1, mb + 1, 5, 1, 2, 0, "portal.attachmentTooLarge"},
		{"application ceiling", 1, mb + 1, 1, 5, 2, 0, "portal.attachmentTooLarge"},
		{"inherited size", 1, mb, 1, 0, 2, 1, ""},
		{"default count", 6, 1, 1, 0, 0, 0, "portal.tooManyAttachments"},
		{"empty file", 1, 0, 1, 1, 2, 0, ""},
		{"no files", 0, 0, 1, 1, 2, 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := &App{}
			app.consts.Store(&constants{MaxFileUploadSizeMB: tc.globalSize, PortalMaxAttachmentSizeMB: tc.portalSize, PortalMaxAttachments: tc.portalCount, AllowedUploadFileExtensions: []string{"txt"}})
			var body bytes.Buffer
			writer := multipart.NewWriter(&body)
			for range tc.count {
				part, err := writer.CreateFormFile("files", "proof.txt")
				if err != nil {
					t.Fatal(err)
				}
				if _, err = part.Write(bytes.Repeat([]byte("x"), tc.size)); err != nil {
					t.Fatal(err)
				}
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			r := request("http://localhost/portal/tickets/42/reply")
			r.Context = app
			r.RequestCtx.Request.Header.SetMethod("POST")
			r.RequestCtx.Request.Header.SetContentType(writer.FormDataContentType())
			r.RequestCtx.Request.SetBody(body.Bytes())
			defer r.RequestCtx.Request.RemoveMultipartFormFiles()
			files, key := portalFormAttachments(r)
			if key != tc.wantError || len(files) != tc.wantCount {
				t.Fatalf("files=%d error=%q, want %d %q", len(files), key, tc.wantCount, tc.wantError)
			}
			if len(files) > 0 && (files[0].Size != tc.size || len(files[0].Content) != tc.size) {
				t.Fatal("attachment content changed")
			}
		})
	}
}

func TestPortalSettingsRejectInvalidAttachmentLimits(t *testing.T) {
	app := &App{i18n: testutil.NewI18n(t)}
	app.consts.Store(&constants{MaxFileUploadSizeMB: 20})
	for _, tc := range []struct{ count, size any }{
		{0, 1}, {-1, 1}, {101, 1}, {1, 0}, {1, -1}, {1, 21}, {1.5, 1}, {1, 1.5},
	} {
		payload, err := json.Marshal(map[string]any{"portal.max_attachments": tc.count, "portal.max_attachment_size_mb": tc.size})
		if err != nil {
			t.Fatal(err)
		}
		r := request("http://localhost/api/v1/settings/portal")
		r.Context = app
		r.RequestCtx.Request.Header.SetMethod("PUT")
		r.RequestCtx.Request.Header.SetContentType("application/json")
		r.RequestCtx.Request.SetBody(payload)
		if err := handleUpdatePortalSettings(r); err != nil {
			t.Fatal(err)
		}
		if r.RequestCtx.Response.StatusCode() != 400 || !bytes.Contains(r.RequestCtx.Response.Body(), []byte(`"error"`)) {
			t.Fatalf("invalid limits %v/%v accepted: %s", tc.count, tc.size, r.RequestCtx.Response.Body())
		}
	}
}

func TestPortalSettingsEnableSelfRegistration(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_settings_self_registration")
	f.app.consts.Store(&constants{PortalEnabled: true, MaxFileUploadSizeMB: 20, AppBaseURL: testAppBaseURL})
	if err := ko.Set("upload.provider", "fs"); err != nil {
		t.Fatal(err)
	}

	payload := `{
		"portal.enabled": true,
		"portal.self_registration_enabled": true,
		"portal.inbox_id": 0,
		"portal.help_center_id": 0,
		"portal.tickets_from_article_only": false,
		"portal.form_id": 0,
		"portal.max_attachments": 5,
		"portal.max_attachment_size_mb": 5,
		"portal.status_in_progress": "",
		"portal.status_awaiting_reply": "",
		"portal.status_resolved": ""
	}`
	r := f.request("PUT", testAppBaseURL+"/api/v1/settings/portal", payload, nil, "")
	if err := handleUpdatePortalSettings(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)
	if !f.app.consts.Load().(*constants).PortalSelfRegistrationEnabled {
		t.Fatal("self-registration setting did not reload")
	}
}

func TestPortalLogoutRevokesOnlyOwnedWidgetCredentials(t *testing.T) {
	mr := miniredis.RunT(t)
	rd := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rd.Close() })
	app := &App{redis: rd}
	token, err := createPortalSession(app, 7, portalViaCode)
	if err != nil {
		t.Fatal(err)
	}
	other, err := createPortalSession(app, 7, portalViaCode)
	if err != nil {
		t.Fatal(err)
	}
	mr.HSet(portalSessionPrefix+token, "widget_1", "first-inbox", "widget_2", "second-inbox")
	for _, widget := range []string{"first-inbox", "second-inbox", "standalone"} {
		mr.HSet(widgetSessionPrefix+widget, "user_id", "7")
	}
	if err := deletePortalSession(app, token); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{portalSessionPrefix + token, widgetSessionPrefix + "first-inbox", widgetSessionPrefix + "second-inbox"} {
		if mr.Exists(key) {
			t.Fatalf("logout left %s usable", key)
		}
	}
	if !mr.Exists(portalSessionPrefix+other) || !mr.Exists(widgetSessionPrefix+"standalone") {
		t.Fatal("logout revoked an independent login")
	}
	if err := deletePortalSession(app, token); err != nil {
		t.Fatalf("repeated logout: %v", err)
	}
	mr.SetError("redis unavailable")
	if err := deletePortalSession(app, other); err == nil {
		t.Fatal("logout hid a Redis failure")
	}
}

func TestPortalFailedCodeDeliveryCleanup(t *testing.T) {
	mr := miniredis.RunT(t)
	rd := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rd.Close() })
	for _, newer := range []bool{false, true} {
		mr.Set("resend", "attempt")
		mr.Set("sends", "1")
		mr.Set("code", "failed-code")
		if newer {
			mr.Set("resend", "newer-attempt")
			mr.Set("sends", "2")
			mr.Set("code", "newer-code")
		}
		if err := releasePortalOTPSendScript.Run(t.Context(), rd, []string{"resend", "sends"}, "attempt").Err(); err != nil {
			t.Fatal(err)
		}
		if err := deletePortalOTPIfMatchScript.Run(t.Context(), rd, []string{"code"}, "failed-code").Err(); err != nil {
			t.Fatal(err)
		}
		if newer {
			count, _ := mr.Get("sends")
			code, _ := mr.Get("code")
			if count != "2" || code != "newer-code" || !mr.Exists("resend") {
				t.Fatal("failed send removed newer state")
			}
		} else {
			count, _ := mr.Get("sends")
			if count != "0" || mr.Exists("resend") || mr.Exists("code") {
				t.Fatal("failed send cannot be retried immediately")
			}
		}
	}
}

func TestPortalTicketInboxReadinessUsesSavedConfiguration(t *testing.T) {
	db := testutil.NewDB(t, "portal_inbox_ready")
	lo := logf.New(logf.Opts{})
	manager, err := inbox.New(&lo, db, testutil.NewI18n(t), "01234567890123456789012345678901")
	if err != nil {
		t.Fatal(err)
	}
	app := &App{inbox: manager}
	var id int
	if err := db.Get(&id, `INSERT INTO inboxes (name,channel,enabled,"from") VALUES ('Support','email',true,'') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	app.consts.Store(&constants{PortalInboxID: id})
	if !portalTicketInboxReady(app) {
		t.Fatal("saved enabled inbox requires a runtime SMTP connection")
	}
	db.MustExec(`UPDATE inboxes SET enabled=false WHERE id=$1`, id)
	if portalTicketInboxReady(app) {
		t.Fatal("disabled inbox accepts portal tickets")
	}
	db.MustExec(`UPDATE inboxes SET enabled=true,channel='livechat' WHERE id=$1`, id)
	if portalTicketInboxReady(app) {
		t.Fatal("livechat inbox accepts portal tickets")
	}
}

func TestPortalTicketInboxFallsBackToOldestEnabledEmailInbox(t *testing.T) {
	db := testutil.NewDB(t, "portal_inbox_fallback")
	lo := logf.New(logf.Opts{})
	manager, err := inbox.New(&lo, db, testutil.NewI18n(t), "01234567890123456789012345678901")
	if err != nil {
		t.Fatal(err)
	}
	var disabledID, livechatID, firstEmailID, secondEmailID int
	for query, target := range map[string]*int{
		`INSERT INTO inboxes (name,channel,enabled,"from") VALUES ('Disabled','email',false,'') RETURNING id`: &disabledID,
		`INSERT INTO inboxes (name,channel,enabled,"from") VALUES ('Chat','livechat',true,'') RETURNING id`:   &livechatID,
		`INSERT INTO inboxes (name,channel,enabled,"from") VALUES ('First','email',true,'') RETURNING id`:     &firstEmailID,
		`INSERT INTO inboxes (name,channel,enabled,"from") VALUES ('Second','email',true,'') RETURNING id`:    &secondEmailID,
	} {
		if err := db.Get(target, query); err != nil {
			t.Fatal(err)
		}
	}
	app := &App{inbox: manager, lo: &lo}
	app.consts.Store(&constants{})

	got, ok := portalTicketInbox(app)
	if !ok || got.ID != min(firstEmailID, secondEmailID) {
		t.Fatalf("fallback inbox = %d/%v, want %d", got.ID, ok, min(firstEmailID, secondEmailID))
	}
	if got.ID == disabledID || got.ID == livechatID {
		t.Fatalf("fallback picked a disabled or livechat inbox: %d", got.ID)
	}

	app.consts.Store(&constants{PortalInboxID: disabledID})
	got, ok = portalTicketInbox(app)
	if !ok || got.ID != min(firstEmailID, secondEmailID) {
		t.Fatalf("configured disabled inbox did not fall back: %d/%v", got.ID, ok)
	}

	app.consts.Store(&constants{PortalInboxID: secondEmailID})
	got, ok = portalTicketInbox(app)
	if !ok || got.ID != secondEmailID {
		t.Fatalf("configured inbox = %d/%v, want %d", got.ID, ok, secondEmailID)
	}
}

func TestPortalWidgetCredentialLookupFailureKeepsRevocationIndex(t *testing.T) {
	db := testutil.NewDB(t, "portal_widget_redis")
	lo := logf.New(logf.Opts{})
	lang := testutil.NewI18n(t)
	users, err := user.New(lang, user.Opts{DB: db, Lo: &lo, EncryptionKey: "0123456789abcdef0123456789abcdef"})
	if err != nil {
		t.Fatal(err)
	}
	inboxes, err := inbox.New(&lo, db, lang, "01234567890123456789012345678901")
	if err != nil {
		t.Fatal(err)
	}
	hc, err := helpcenter.New(helpcenter.Opts{DB: db, Lo: &lo, I18n: lang})
	if err != nil {
		t.Fatal(err)
	}
	var contact, inboxID int
	if err := db.Get(&contact, `INSERT INTO users (type,first_name,last_name,email) VALUES ('contact','Customer','','customer@example.test') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&inboxID, `INSERT INTO inboxes (name,channel,"from",config) VALUES ('Chat','livechat','','{}') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	db.MustExec(`INSERT INTO help_centers (id,name,slug,livechat_inbox_id) VALUES (1,'Help','help',$1)`, inboxID)
	mr := miniredis.RunT(t)
	rd := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rd.Close() })
	hook := &portalCredentialRedisHook{}
	rd.AddHook(hook)
	app := &App{user: users, inbox: inboxes, helpcenter: hc, redis: rd, lo: &lo}
	app.consts.Store(&constants{PortalHelpCenterID: 1})
	portalToken, err := createPortalSession(app, contact, portalViaCode)
	if err != nil {
		t.Fatal(err)
	}
	original := portalWidgetSessionToken(app, portalToken)
	if original == "" {
		t.Fatal("initial widget session was not created")
	}
	field := "widget_" + strconv.Itoa(inboxID)
	for _, fail := range []string{"hget", "hgetall"} {
		hook.fail = fail
		if got := portalWidgetSessionToken(app, portalToken); got != "" {
			t.Fatal("credential backend failure still returned a token")
		}
		if mr.HGet(portalSessionPrefix+portalToken, field) != original || !mr.Exists(widgetSessionPrefix+original) {
			t.Fatal("backend failure replaced a valid credential")
		}
	}
	hook.fail = ""
	mr.Del(widgetSessionPrefix + original)
	replacement := portalWidgetSessionToken(app, portalToken)
	if replacement == "" || replacement == original {
		t.Fatal("confirmed expiry did not regenerate a credential")
	}
	if err := deletePortalSession(app, portalToken); err != nil {
		t.Fatal(err)
	}
	if mr.Exists(widgetSessionPrefix + replacement) {
		t.Fatal("logout left the regenerated credential usable")
	}
}
