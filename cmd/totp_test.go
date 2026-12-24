package main

import (
	"encoding/json"
	"io"
	"testing"
	"time"

	activitylog "github.com/abhinavxd/libredesk/internal/activity_log"
	authpkg "github.com/abhinavxd/libredesk/internal/auth"
	amodels "github.com/abhinavxd/libredesk/internal/auth/models"
	"github.com/abhinavxd/libredesk/internal/crypto"
	"github.com/abhinavxd/libredesk/internal/testutil"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/alicebob/miniredis/v2"
	"github.com/lib/pq"
	"github.com/pquerna/otp/totp"
	"github.com/redis/go-redis/v9"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
	"github.com/zerodha/logf"
	"golang.org/x/crypto/bcrypt"
)

const testTOTPSecret = "JBSWY3DPEHPK3PXP"

func TestEnrollmentSessionValuesUseSavedSession(t *testing.T) {
	lo := logf.New(logf.Opts{Writer: io.Discard})
	mr := miniredis.RunT(t)
	rd := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rd.Close() })
	auth, err := authpkg.New(authpkg.Config{SessionLifetime: time.Hour, SigningKey: testCSRFSigningKey}, testutil.NewI18n(t), rd, &lo, nil)
	if err != nil {
		t.Fatal(err)
	}
	app := &App{auth: auth, lo: &lo}

	ctx := &fasthttp.RequestCtx{}
	ctx.Init(&fasthttp.Request{}, nil, nil)
	r := &fastglue.Request{RequestCtx: ctx, Context: app}
	if _, err := auth.SaveSession(amodels.User{ID: 7, Email: "agent@example.com", Type: "agent"}, r); err != nil {
		t.Fatal(err)
	}
	if err := write2FAEnrollmentPending(app, r, 123); err != nil {
		t.Fatal(err)
	}

	var sessionCookies int
	ctx.Response.Header.VisitAllCookie(func(_, value []byte) {
		cookie := fasthttp.AcquireCookie()
		defer fasthttp.ReleaseCookie(cookie)
		if err := cookie.ParseBytes(value); err == nil && string(cookie.Key()) == "libredesk_session" {
			sessionCookies++
		}
	})
	if sessionCookies != 1 {
		t.Fatalf("response set %d login session cookies, want 1", sessionCookies)
	}
	user, err := auth.ValidateSession(r)
	if err != nil || user.ID != 7 {
		t.Fatalf("saved session user = %+v, %v", user, err)
	}
	pending, err := auth.GetSessionValue(r, session2FAEnrollmentPending)
	if err != nil || !sessionBoolValue(pending) {
		t.Fatalf("pending value = %v, %v", pending, err)
	}
}

func TestForce2FARequired(t *testing.T) {
	admin := umodels.User{Type: umodels.UserTypeAgent, Roles: pq.StringArray{"Admin"}}
	agent := umodels.User{Type: umodels.UserTypeAgent}
	contact := umodels.User{Type: umodels.UserTypeContact}
	visitor := umodels.User{Type: umodels.UserTypeVisitor}

	cases := []struct {
		name   string
		consts constants
		user   umodels.User
		want   bool
	}{
		{name: "all switches off", user: admin},
		{name: "admin switch ignores non-admin agent", consts: constants{Force2FAAdmins: true}, user: agent},
		{name: "admin switch matches admin", consts: constants{Force2FAAdmins: true}, user: admin, want: true},
		{name: "admin switch ignores contact", consts: constants{Force2FAAdmins: true}, user: contact},
		{name: "agent switch matches agent", consts: constants{Force2FAAgents: true}, user: agent, want: true},
		{name: "agent switch ignores contact", consts: constants{Force2FAAgents: true}, user: contact},
		{name: "all switch matches agent", consts: constants{Force2FAAll: true}, user: agent, want: true},
		{name: "all switch matches contact", consts: constants{Force2FAAll: true}, user: contact, want: true},
		{name: "all switch ignores visitor", consts: constants{Force2FAAll: true}, user: visitor},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := force2FARequired(&tc.consts, tc.user); got != tc.want {
				t.Fatalf("force2FARequired() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestEnrollmentDeadline(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	cases := []struct {
		name   string
		consts constants
		want   int64
	}{
		{name: "default window", consts: constants{Force2FAEnforcedAt: now.Unix(), Force2FAGraceHours: 48}, want: now.Unix() + 48*3600},
		{name: "zero grace", consts: constants{Force2FAEnforcedAt: now.Unix(), Force2FAGraceHours: 0}, want: 0},
		{name: "negative grace", consts: constants{Force2FAEnforcedAt: now.Unix(), Force2FAGraceHours: -1}, want: 0},
		{name: "not started", consts: constants{Force2FAGraceHours: 48}, want: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := enrollmentDeadline(&tc.consts); got != tc.want {
				t.Fatalf("enrollmentDeadline() = %d, want %d", got, tc.want)
			}
		})
	}

	agent := umodels.User{Type: umodels.UserTypeAgent}
	if !is2FAEnrollmentOverdueAt(&constants{Force2FAAgents: true}, agent, now.Add(-time.Hour).Unix(), now) {
		t.Fatal("expired grace window was not overdue")
	}
	if is2FAEnrollmentOverdueAt(&constants{Force2FAAgents: true}, agent, now.Add(time.Hour).Unix(), now) {
		t.Fatal("active grace window was overdue")
	}
	agent.TOTPEnabled = true
	if is2FAEnrollmentOverdueAt(&constants{Force2FAAgents: true}, agent, 0, now) {
		t.Fatal("enabled TOTP user was overdue")
	}
}

func TestAllow2FAEnrollmentPathLanguageRoutes(t *testing.T) {
	cases := []struct {
		method string
		path   string
		want   bool
	}{
		{method: "GET", path: "/api/v1/lang", want: true},
		{method: "GET", path: "/api/v1/lang/en-US", want: true},
		{method: "HEAD", path: "/api/v1/lang/zh-CN", want: true},
		{method: "POST", path: "/api/v1/lang/en-US", want: false},
		{method: "GET", path: "/api/v1/language", want: false},
	}
	for _, tt := range cases {
		if got := allow2FAEnrollmentPath(tt.method, tt.path); got != tt.want {
			t.Errorf("allow2FAEnrollmentPath(%q, %q) = %v, want %v", tt.method, tt.path, got, tt.want)
		}
	}
}

func TestForcedPasswordLoginRestrictsWithoutGrace(t *testing.T) {
	f := newPortalAPIFixture(t, "totp_forced_login_restricted")
	contactID := f.newUser(t, "contact", "forced@example.com", true, "")
	hash, err := bcrypt.GenerateFromPassword([]byte("Aa1!aaaaaa"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`UPDATE users SET "password" = $1, "password_set" = true WHERE id = $2`, string(hash), contactID); err != nil {
		t.Fatal(err)
	}
	f.app.consts.Store(&constants{PortalEnabled: true, AppBaseURL: testAppBaseURL, Force2FAAll: true})

	r := f.request("POST", testAppBaseURL+"/api/v1/auth/login",
		`{"email":"forced@example.com","password":"Aa1!aaaaaa"}`, nil, "")
	if err := sessionLogin(handleLogin)(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)

	var body struct {
		Data struct {
			SetupRequired bool  `json:"two_factor_setup_required"`
			Deadline      int64 `json:"deadline"`
			User          any   `json:"user"`
		} `json:"data"`
	}
	if err := json.Unmarshal(r.RequestCtx.Response.Body(), &body); err != nil {
		t.Fatal(err)
	}
	if !body.Data.SetupRequired || body.Data.Deadline != 0 || body.Data.User != nil {
		t.Fatalf("unexpected restricted login response: %s", r.RequestCtx.Response.Body())
	}
	cookies := map[string]string{"libredesk_session": responseCookie(t, r, "libredesk_session")}
	sess := f.request("GET", testAppBaseURL+"/api/v1/portal/session", "", cookies, "")
	pending, err := f.app.auth.GetSessionValue(sess, session2FAEnrollmentPending)
	if err != nil || !sessionBoolValue(pending) {
		t.Fatalf("pending session value = %v, %v", pending, err)
	}
}

func TestForcedPasswordLoginGrantsGrace(t *testing.T) {
	f := newPortalAPIFixture(t, "totp_forced_login_grace")
	contactID := f.newUser(t, "contact", "grace@example.com", true, "")
	hash, err := bcrypt.GenerateFromPassword([]byte("Aa1!aaaaaa"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`UPDATE users SET "password" = $1, "password_set" = true WHERE id = $2`, string(hash), contactID); err != nil {
		t.Fatal(err)
	}
	enforcedAt := time.Now().Add(-time.Hour).Unix()
	f.app.consts.Store(&constants{PortalEnabled: true, AppBaseURL: testAppBaseURL, Force2FAAll: true, Force2FAGraceHours: 48, Force2FAEnforcedAt: enforcedAt})

	r := f.request("POST", testAppBaseURL+"/api/v1/auth/login",
		`{"email":"grace@example.com","password":"Aa1!aaaaaa"}`, nil, "")
	if err := sessionLogin(handleLogin)(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)

	var body struct {
		Data struct {
			Grace    bool         `json:"two_factor_grace"`
			Deadline int64        `json:"deadline"`
			User     umodels.User `json:"user"`
		} `json:"data"`
	}
	if err := json.Unmarshal(r.RequestCtx.Response.Body(), &body); err != nil {
		t.Fatal(err)
	}
	wantDeadline := enforcedAt + 48*3600
	if !body.Data.Grace || body.Data.Deadline != wantDeadline || body.Data.User.ID != contactID {
		t.Fatalf("unexpected grace login response: %s", r.RequestCtx.Response.Body())
	}
	cookies := map[string]string{"libredesk_session": responseCookie(t, r, "libredesk_session")}
	sess := f.request("GET", testAppBaseURL+"/api/v1/portal/session", "", cookies, "")
	deadline, err := f.app.auth.GetSessionValue(sess, session2FAEnrollmentDeadline)
	storedDeadline, ok := sessionInt64Value(deadline)
	if err != nil || !ok || storedDeadline != wantDeadline {
		t.Fatalf("session deadline = %v, %v, want %d", deadline, err, wantDeadline)
	}
}

func TestForcedLoginKeepsTOTPChallengeForEnabledUser(t *testing.T) {
	f := newPortalAPIFixture(t, "totp_forced_login_enabled")
	contactID := f.newUser(t, "contact", "enabled@example.com", true, "")
	hash, err := bcrypt.GenerateFromPassword([]byte("Aa1!aaaaaa"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`UPDATE users SET "password" = $1, "password_set" = true WHERE id = $2`, string(hash), contactID); err != nil {
		t.Fatal(err)
	}
	f.enableTOTP(t, contactID)
	f.app.consts.Store(&constants{PortalEnabled: true, AppBaseURL: testAppBaseURL, Force2FAAll: true})

	r := f.request("POST", testAppBaseURL+"/api/v1/auth/login",
		`{"email":"enabled@example.com","password":"Aa1!aaaaaa"}`, nil, "")
	if err := sessionLogin(handleLogin)(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)
	var body struct {
		Data struct {
			TwoFactorRequired bool   `json:"two_factor_required"`
			Challenge         string `json:"challenge"`
		} `json:"data"`
	}
	if err := json.Unmarshal(r.RequestCtx.Response.Body(), &body); err != nil {
		t.Fatal(err)
	}
	if !body.Data.TwoFactorRequired || body.Data.Challenge == "" {
		t.Fatalf("enabled TOTP user did not get a challenge: %s", r.RequestCtx.Response.Body())
	}
}

func TestPortalTOTPEnableClearsPending(t *testing.T) {
	f := newPortalAPIFixture(t, "totp_enable_clears_pending")
	contactID := f.newUser(t, "contact", "clearpending@example.com", true, "")
	hash, err := bcrypt.GenerateFromPassword([]byte("Aa1!aaaaaa"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`UPDATE users SET "password" = $1, "password_set" = true, totp_secret = $2 WHERE id = $3`, string(hash), testTOTPSecret, contactID); err != nil {
		t.Fatal(err)
	}
	f.app.consts.Store(&constants{PortalEnabled: true, AppBaseURL: testAppBaseURL, Force2FAAll: true})

	login := f.request("POST", testAppBaseURL+"/api/v1/auth/login",
		`{"email":"clearpending@example.com","password":"Aa1!aaaaaa"}`, nil, "")
	if err := sessionLogin(handleLogin)(login); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, login, fasthttp.StatusOK)
	cookies := map[string]string{"libredesk_session": responseCookie(t, login, "libredesk_session")}

	enable := f.request("POST", testAppBaseURL+"/api/v1/portal/account/2fa/enable",
		`{"code":"`+currentTOTPCode(t)+`"}`, cookies, "csrf")
	if err := portalEnabled(portalCSRF(portalContactAuth(handlePortalTOTPEnable)))(enable); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, enable, fasthttp.StatusOK)

	check := f.request("GET", testAppBaseURL+"/api/v1/portal/session", "", cookies, "")
	pending, err := f.app.auth.GetSessionValue(check, session2FAEnrollmentPending)
	if err != nil || sessionBoolValue(pending) {
		t.Fatalf("pending after enable = %v, %v", pending, err)
	}
}

func TestAgentTOTPEnableClearsPending(t *testing.T) {
	f := newPortalAPIFixture(t, "agent_totp_enable_clears_pending")
	activities, err := activitylog.New(activitylog.Opts{DB: f.db, Lo: f.app.lo, I18n: f.app.i18n})
	if err != nil {
		t.Fatal(err)
	}
	f.app.activityLog = activities

	agentID := f.newUser(t, "agent", "agent-clearpending@example.com", true, "")
	hash, err := bcrypt.GenerateFromPassword([]byte("Aa1!aaaaaa"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`UPDATE users SET "password" = $1, "password_set" = true, totp_secret = $2 WHERE id = $3`, string(hash), testTOTPSecret, agentID); err != nil {
		t.Fatal(err)
	}
	f.app.consts.Store(&constants{PortalEnabled: true, AppBaseURL: testAppBaseURL, Force2FAAgents: true})

	login := f.request("POST", testAppBaseURL+"/api/v1/auth/login",
		`{"email":"agent-clearpending@example.com","password":"Aa1!aaaaaa"}`, nil, "")
	if err := sessionLogin(handleLogin)(login); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, login, fasthttp.StatusOK)
	cookies := map[string]string{"libredesk_session": responseCookie(t, login, "libredesk_session")}

	enable := f.request("POST", testAppBaseURL+"/api/v1/agents/me/2fa/enable",
		`{"code":"`+currentTOTPCode(t)+`"}`, cookies, "csrf")
	if err := auth(handleAgentTOTPEnable)(enable); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, enable, fasthttp.StatusOK)

	check := f.request("GET", testAppBaseURL+"/api/v1/portal/session", "", cookies, "")
	pending, err := f.app.auth.GetSessionValue(check, session2FAEnrollmentPending)
	if err != nil || sessionBoolValue(pending) {
		t.Fatalf("pending after enable = %v, %v", pending, err)
	}
}

type totpSetupResponse struct {
	Secret string
	URI    string
	QRCode string
}

func decodeTOTPSetup(t *testing.T, r *fastglue.Request) totpSetupResponse {
	t.Helper()
	var body struct {
		Data struct {
			Secret string `json:"secret"`
			URI    string `json:"uri"`
			QRCode string `json:"qr_code"`
		} `json:"data"`
	}
	if err := json.Unmarshal(r.RequestCtx.Response.Body(), &body); err != nil {
		t.Fatal(err)
	}
	return totpSetupResponse{Secret: body.Data.Secret, URI: body.Data.URI, QRCode: body.Data.QRCode}
}

func loginSessionCookies(t *testing.T, f portalAPIFixture, email string) map[string]string {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte("Aa1!aaaaaa"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`UPDATE users SET "password" = $1, "password_set" = true WHERE email = $2`, string(hash), email); err != nil {
		t.Fatal(err)
	}
	login := f.request("POST", testAppBaseURL+"/api/v1/auth/login",
		`{"email":"`+email+`","password":"Aa1!aaaaaa"}`, nil, "")
	if err := sessionLogin(handleLogin)(login); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, login, fasthttp.StatusOK)
	return map[string]string{"libredesk_session": responseCookie(t, login, "libredesk_session")}
}

func totpCodeForSecret(t *testing.T, secret string) string {
	t.Helper()
	code, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return code
}

func TestAgentTOTPSetupReusesPendingSecret(t *testing.T) {
	f := newPortalAPIFixture(t, "agent_totp_setup_reuse")
	f.app.consts.Store(&constants{PortalEnabled: true, AppBaseURL: testAppBaseURL})
	email := "agent-setup-reuse@example.com"
	agentID := f.newUser(t, "agent", email, true, "")
	cookies := loginSessionCookies(t, f, email)
	setupURI := testAppBaseURL + "/api/v1/agents/me/2fa/setup"
	setupHandler := auth(handleAgentTOTPSetup)

	firstReq := f.request("POST", setupURI, "", cookies, "csrf")
	if err := setupHandler(firstReq); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, firstReq, fasthttp.StatusOK)
	first := decodeTOTPSetup(t, firstReq)

	secondReq := f.request("POST", setupURI, "", cookies, "csrf")
	if err := setupHandler(secondReq); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, secondReq, fasthttp.StatusOK)
	second := decodeTOTPSetup(t, secondReq)
	if second != first {
		t.Fatalf("second setup = %+v, want %+v", second, first)
	}

	enable := f.request("POST", testAppBaseURL+"/api/v1/agents/me/2fa/enable",
		`{"code":"`+totpCodeForSecret(t, first.Secret)+`"}`, cookies, "csrf")
	if err := auth(handleAgentTOTPEnable)(enable); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, enable, fasthttp.StatusOK)
	agent, err := f.app.user.Get(agentID, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !agent.TOTPEnabled {
		t.Fatal("agent 2FA not enabled after setup and enable")
	}
}

func TestPortalTOTPSetupReusesPendingSecret(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_totp_setup_reuse")
	f.app.consts.Store(&constants{PortalEnabled: true, AppBaseURL: testAppBaseURL})
	email := "contact-setup-reuse@example.com"
	contactID := f.newUser(t, "contact", email, true, "")
	cookies := loginSessionCookies(t, f, email)
	setupURI := testAppBaseURL + "/api/v1/portal/account/2fa/setup"
	setupHandler := portalEnabled(portalCSRF(portalContactAuth(handlePortalTOTPSetup)))

	firstReq := f.request("POST", setupURI, "", cookies, "csrf")
	if err := setupHandler(firstReq); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, firstReq, fasthttp.StatusOK)
	first := decodeTOTPSetup(t, firstReq)

	secondReq := f.request("POST", setupURI, "", cookies, "csrf")
	if err := setupHandler(secondReq); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, secondReq, fasthttp.StatusOK)
	second := decodeTOTPSetup(t, secondReq)
	if second != first {
		t.Fatalf("second setup = %+v, want %+v", second, first)
	}

	enable := f.request("POST", testAppBaseURL+"/api/v1/portal/account/2fa/enable",
		`{"code":"`+totpCodeForSecret(t, first.Secret)+`"}`, cookies, "csrf")
	if err := portalEnabled(portalCSRF(portalContactAuth(handlePortalTOTPEnable)))(enable); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, enable, fasthttp.StatusOK)
	contact, err := f.app.user.Get(contactID, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !contact.TOTPEnabled {
		t.Fatal("contact 2FA not enabled after setup and enable")
	}
}

func TestTOTPSetupResetQueryRotatesSecret(t *testing.T) {
	f := newPortalAPIFixture(t, "totp_setup_reset_query")
	f.app.consts.Store(&constants{PortalEnabled: true, AppBaseURL: testAppBaseURL})
	email := "agent-setup-reset@example.com"
	f.newUser(t, "agent", email, true, "")
	cookies := loginSessionCookies(t, f, email)
	setupURI := testAppBaseURL + "/api/v1/agents/me/2fa/setup"
	setupHandler := auth(handleAgentTOTPSetup)

	firstReq := f.request("POST", setupURI, "", cookies, "csrf")
	if err := setupHandler(firstReq); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, firstReq, fasthttp.StatusOK)
	first := decodeTOTPSetup(t, firstReq)

	resetReq := f.request("POST", setupURI+"?reset=1", "", cookies, "csrf")
	if err := setupHandler(resetReq); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, resetReq, fasthttp.StatusOK)
	second := decodeTOTPSetup(t, resetReq)
	if second.Secret == first.Secret {
		t.Fatal("reset=1 returned the same secret")
	}

	oldEnable := f.request("POST", testAppBaseURL+"/api/v1/agents/me/2fa/enable",
		`{"code":"`+totpCodeForSecret(t, first.Secret)+`"}`, cookies, "csrf")
	if err := auth(handleAgentTOTPEnable)(oldEnable); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, oldEnable, fasthttp.StatusBadRequest)
	var oldEnableBody struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(oldEnable.RequestCtx.Response.Body(), &oldEnableBody); err != nil {
		t.Fatal(err)
	}
	if want := f.app.i18n.T("account.invalid2FACode"); oldEnableBody.Message != want {
		t.Fatalf("old code enable message = %q, want %q", oldEnableBody.Message, want)
	}

	newEnable := f.request("POST", testAppBaseURL+"/api/v1/agents/me/2fa/enable",
		`{"code":"`+totpCodeForSecret(t, second.Secret)+`"}`, cookies, "csrf")
	if err := auth(handleAgentTOTPEnable)(newEnable); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, newEnable, fasthttp.StatusOK)
}

func TestTOTPSetupRejectsEnabledUser(t *testing.T) {
	f := newPortalAPIFixture(t, "totp_setup_enabled_user")
	f.app.consts.Store(&constants{PortalEnabled: true, AppBaseURL: testAppBaseURL})
	email := "agent-setup-enabled@example.com"
	agentID := f.newUser(t, "agent", email, true, "")
	cookies := loginSessionCookies(t, f, email)
	f.enableTOTP(t, agentID)
	setupURI := testAppBaseURL + "/api/v1/agents/me/2fa/setup"
	setupHandler := auth(handleAgentTOTPSetup)

	for _, uri := range []string{setupURI, setupURI + "?reset=1"} {
		r := f.request("POST", uri, "", cookies, "csrf")
		if err := setupHandler(r); err != nil {
			t.Fatal(err)
		}
		requireStatus(t, r, fasthttp.StatusBadRequest)
		var body struct {
			Message string `json:"message"`
		}
		if err := json.Unmarshal(r.RequestCtx.Response.Body(), &body); err != nil {
			t.Fatal(err)
		}
		if want := f.app.i18n.T("account.twoFactorAlreadyEnabled"); body.Message != want {
			t.Fatalf("message = %q, want %q", body.Message, want)
		}
	}
}

func TestTOTPSetupReplacesCorruptPendingSecret(t *testing.T) {
	f := newPortalAPIFixture(t, "totp_setup_corrupt_pending")
	f.app.consts.Store(&constants{PortalEnabled: true, AppBaseURL: testAppBaseURL})
	email := "agent-setup-corrupt@example.com"
	agentID := f.newUser(t, "agent", email, true, "")
	if _, err := f.db.Exec(`UPDATE users SET totp_secret = $1 WHERE id = $2`, crypto.EncryptedPrefix+"not-ciphertext", agentID); err != nil {
		t.Fatal(err)
	}
	cookies := loginSessionCookies(t, f, email)

	setup := f.request("POST", testAppBaseURL+"/api/v1/agents/me/2fa/setup", "", cookies, "csrf")
	if err := auth(handleAgentTOTPSetup)(setup); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, setup, fasthttp.StatusOK)
	payload := decodeTOTPSetup(t, setup)
	if payload.Secret == "" {
		t.Fatal("setup returned an empty secret")
	}

	enable := f.request("POST", testAppBaseURL+"/api/v1/agents/me/2fa/enable",
		`{"code":"`+totpCodeForSecret(t, payload.Secret)+`"}`, cookies, "csrf")
	if err := auth(handleAgentTOTPEnable)(enable); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, enable, fasthttp.StatusOK)
}

func (f portalAPIFixture) enableTOTP(t *testing.T, userID int) {
	t.Helper()
	if _, err := f.db.Exec(`UPDATE users SET totp_secret = $1, totp_enabled = true WHERE id = $2`, testTOTPSecret, userID); err != nil {
		t.Fatal(err)
	}
}

func currentTOTPCode(t *testing.T) string {
	t.Helper()
	return totpCodeAt(t, time.Now())
}

func nextTOTPCode(t *testing.T) string {
	t.Helper()
	return totpCodeAt(t, time.Now().Add(30*time.Second))
}

func totpCodeAt(t *testing.T, at time.Time) string {
	t.Helper()
	code, err := totp.GenerateCode(testTOTPSecret, at)
	if err != nil {
		t.Fatal(err)
	}
	return code
}

// portalLoginWithTOTP runs the emailed-code step and returns the pending challenge.
func portalLoginWithTOTP(t *testing.T, f portalAPIFixture, email string) string {
	t.Helper()
	if err := f.app.redis.Set(t.Context(), portalOTPPrefix+email, `{"code":"123456"}`, portalOTPTTL).Err(); err != nil {
		t.Fatal(err)
	}
	r := f.request("POST", testAppBaseURL+"/api/v1/portal/login/verify",
		`{"email":"`+email+`","code":"123456"}`, nil, "csrf")
	if err := portalAPIHandler(handlePortalLoginVerify)(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)

	var body struct {
		Data struct {
			TwoFactorRequired bool   `json:"two_factor_required"`
			Challenge         string `json:"challenge"`
		} `json:"data"`
	}
	if err := json.Unmarshal(r.RequestCtx.Response.Body(), &body); err != nil {
		t.Fatal(err)
	}
	if !body.Data.TwoFactorRequired || body.Data.Challenge == "" {
		t.Fatalf("login did not ask for a second factor: %s", r.RequestCtx.Response.Body())
	}
	return body.Data.Challenge
}

func TestPortalLoginRequiresTOTP(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_api_totp_login")
	contactID := f.newUser(t, "contact", "twofa@example.com", true, "")
	f.enableTOTP(t, contactID)
	challenge := portalLoginWithTOTP(t, f, "twofa@example.com")

	bad := "000000"
	if bad == currentTOTPCode(t) {
		bad = "111111"
	}
	r := f.request("POST", testAppBaseURL+"/api/v1/portal/login/2fa",
		`{"challenge":"`+challenge+`","code":"`+bad+`"}`, nil, "csrf")
	if err := portalAPIHandler(handlePortalLogin2FA)(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusBadRequest)

	// A mistyped code must not burn the challenge.
	code := currentTOTPCode(t)
	r = f.request("POST", testAppBaseURL+"/api/v1/portal/login/2fa",
		`{"challenge":"`+challenge+`","code":"`+code+`"}`, nil, "csrf")
	if err := portalAPIHandler(handlePortalLogin2FA)(r); err != nil {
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
	if body.Data.User.ID != contactID || !body.Data.User.TOTPEnabled {
		t.Fatalf("unexpected login response: %s", r.RequestCtx.Response.Body())
	}
	sessionCookie := responseCookie(t, r, "libredesk_session")
	user, err := f.app.auth.ValidateSession(f.request("GET", testAppBaseURL+"/", "", map[string]string{"libredesk_session": sessionCookie}, ""))
	if err != nil || user.ID != contactID {
		t.Fatalf("shared session user=%+v err=%v", user, err)
	}

	// The challenge is single use.
	r = f.request("POST", testAppBaseURL+"/api/v1/portal/login/2fa",
		`{"challenge":"`+challenge+`","code":"`+currentTOTPCode(t)+`"}`, nil, "csrf")
	if err := portalAPIHandler(handlePortalLogin2FA)(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusBadRequest)
}

func TestTOTPChallengeDeletedAfterFiveFailures(t *testing.T) {
	f := newPortalAPIFixture(t, "totp_challenge_lockout")
	contactID := f.newUser(t, "contact", "lockout@example.com", true, "")
	f.enableTOTP(t, contactID)
	challenge := portalLoginWithTOTP(t, f, "lockout@example.com")

	bad := "000000"
	if bad == currentTOTPCode(t) {
		bad = "111111"
	}
	for attempt := 1; attempt <= totpChallengeMaxAttempts; attempt++ {
		r := f.request("POST", testAppBaseURL+"/api/v1/portal/login/2fa",
			`{"challenge":"`+challenge+`","code":"`+bad+`"}`, nil, "csrf")
		if err := portalAPIHandler(handlePortalLogin2FA)(r); err != nil {
			t.Fatal(err)
		}
		requireStatus(t, r, fasthttp.StatusBadRequest)
	}

	if _, err := readTOTPChallenge(f.app, challenge); err == nil {
		t.Fatal("challenge survived five failed attempts")
	}
}

func TestTOTPCodeCannotBeReplayed(t *testing.T) {
	f := newPortalAPIFixture(t, "totp_code_replay")
	contactID := f.newUser(t, "contact", "replay@example.com", true, "")
	f.enableTOTP(t, contactID)
	first := portalLoginWithTOTP(t, f, "replay@example.com")
	second := portalLoginWithTOTP(t, f, "replay@example.com")
	code := currentTOTPCode(t)

	r := f.request("POST", testAppBaseURL+"/api/v1/portal/login/2fa",
		`{"challenge":"`+first+`","code":"`+code+`"}`, nil, "csrf")
	if err := portalAPIHandler(handlePortalLogin2FA)(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)

	r = f.request("POST", testAppBaseURL+"/api/v1/portal/login/2fa",
		`{"challenge":"`+second+`","code":"`+code+`"}`, nil, "csrf")
	if err := portalAPIHandler(handlePortalLogin2FA)(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusBadRequest)
}

func TestPasswordLoginRequiresTOTPForContacts(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_api_totp_password_login")
	contactID := f.newUser(t, "contact", "twofa-login@example.com", true, "")
	hash, err := bcrypt.GenerateFromPassword([]byte("Aa1!aaaaaa"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`UPDATE users SET "password" = $1, "password_set" = true WHERE id = $2`, string(hash), contactID); err != nil {
		t.Fatal(err)
	}
	f.enableTOTP(t, contactID)

	r := f.request("POST", testAppBaseURL+"/api/v1/auth/login",
		`{"email":"twofa-login@example.com","password":"Aa1!aaaaaa"}`, nil, "")
	if err := sessionLogin(handleLogin)(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)

	var body struct {
		Data struct {
			TwoFactorRequired bool   `json:"two_factor_required"`
			Challenge         string `json:"challenge"`
		} `json:"data"`
	}
	if err := json.Unmarshal(r.RequestCtx.Response.Body(), &body); err != nil {
		t.Fatal(err)
	}
	if !body.Data.TwoFactorRequired || body.Data.Challenge == "" {
		t.Fatalf("login did not ask for a second factor: %s", r.RequestCtx.Response.Body())
	}
	if len(r.RequestCtx.Response.Header.PeekCookie("libredesk_session")) > 0 {
		t.Fatal("session cookie issued before the second factor")
	}

	r = f.request("POST", testAppBaseURL+"/api/v1/auth/login/2fa",
		`{"challenge":"`+body.Data.Challenge+`","code":"`+currentTOTPCode(t)+`"}`, nil, "")
	if err := sessionLogin(handleLogin2FA)(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)
	sessionCookie := responseCookie(t, r, "libredesk_session")
	user, err := f.app.auth.ValidateSession(f.request("GET", testAppBaseURL+"/", "", map[string]string{"libredesk_session": sessionCookie}, ""))
	if err != nil || user.ID != contactID || user.Type != "contact" {
		t.Fatalf("shared session user=%+v err=%v", user, err)
	}
}

func TestPortalPasswordChangeRequiresTOTP(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_api_totp_password")
	contactID := f.newUser(t, "contact", "twofa-password@example.com", true, "")
	f.enableTOTP(t, contactID)
	challenge := portalLoginWithTOTP(t, f, "twofa-password@example.com")

	r := f.request("POST", testAppBaseURL+"/api/v1/portal/login/2fa",
		`{"challenge":"`+challenge+`","code":"`+currentTOTPCode(t)+`"}`, nil, "csrf")
	if err := portalAPIHandler(handlePortalLogin2FA)(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)
	cookies := map[string]string{"libredesk_session": responseCookie(t, r, "libredesk_session")}

	handler := portalEnabled(portalCSRF(portalContactAuth(handlePortalAccountPassword)))
	r = f.request("POST", testAppBaseURL+"/api/v1/portal/account/password",
		`{"password":"Aa1!aaaaaa","password_confirmation":"Aa1!aaaaaa"}`, cookies, "csrf")
	if err := handler(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusBadRequest)

	r = f.request("POST", testAppBaseURL+"/api/v1/portal/account/password",
		`{"password":"Aa1!aaaaaa","password_confirmation":"Aa1!aaaaaa","totp_code":"`+nextTOTPCode(t)+`"}`, cookies, "csrf")
	if err := handler(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)
}

func TestLogin2FARejectsAccountWithoutTOTP(t *testing.T) {
	f := newPortalAPIFixture(t, "login_2fa_without_totp")
	for _, typ := range []string{umodels.UserTypeAgent, umodels.UserTypeContact} {
		t.Run(typ, func(t *testing.T) {
			userID := f.newUser(t, typ, "no-totp-"+typ+"@example.com", true, "")
			challenge, err := createTOTPChallenge(f.app, userID, typ, "")
			if err != nil {
				t.Fatal(err)
			}

			var r *fastglue.Request
			if typ == umodels.UserTypeAgent {
				r = f.request("POST", testAppBaseURL+"/api/v1/auth/login/2fa",
					`{"challenge":"`+challenge+`","code":""}`, nil, "")
				if err := sessionLogin(handleLogin2FA)(r); err != nil {
					t.Fatal(err)
				}
			} else {
				r = f.request("POST", testAppBaseURL+"/api/v1/portal/login/2fa",
					`{"challenge":"`+challenge+`","code":""}`, nil, "csrf")
				if err := portalAPIHandler(handlePortalLogin2FA)(r); err != nil {
					t.Fatal(err)
				}
			}
			requireStatus(t, r, fasthttp.StatusBadRequest)
			if len(r.RequestCtx.Response.Header.PeekCookie("libredesk_session")) > 0 {
				t.Fatal("session cookie issued without two-factor authentication")
			}
			attempts, err := f.app.redis.Get(t.Context(), totpChallengeAttemptsKey(challenge)).Int()
			if err != nil || attempts != 1 {
				t.Fatalf("challenge failures = %d, %v; want 1", attempts, err)
			}
			if _, err := readTOTPChallenge(f.app, challenge); err != nil {
				t.Fatalf("challenge removed after one failed code: %v", err)
			}
		})
	}
}

func TestVerifyTOTPCodeDisabledSkipsReplayKey(t *testing.T) {
	f := newPortalAPIFixture(t, "verify_totp_disabled_replay")
	userID := f.newUser(t, umodels.UserTypeContact, "no-totp-replay@example.com", true, "")
	user, err := f.app.user.Get(userID, "", []string{umodels.UserTypeContact})
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyTOTPCode(f.app, user, ""); err != nil {
		t.Fatalf("verifyTOTPCode(disabled) = %v, want nil", err)
	}
	if f.mr.Exists(totpCodeReplayKey(user, "")) {
		t.Fatal("disabled account wrote a TOTP replay key")
	}
}
