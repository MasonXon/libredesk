package main

import (
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	activitylog "github.com/abhinavxd/libredesk/internal/activity_log"
	authpkg "github.com/abhinavxd/libredesk/internal/auth"
	amodels "github.com/abhinavxd/libredesk/internal/auth/models"
	"github.com/abhinavxd/libredesk/internal/authz"
	notifier "github.com/abhinavxd/libredesk/internal/notification"
	"github.com/abhinavxd/libredesk/internal/role"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
)

func agentOIDCCallback(t *testing.T, f portalOIDCFixture, code string) *fastglue.Request {
	t.Helper()
	state := "agent-" + code
	r := request("https://app.example.com/api/v1/oidc/1/finish?code=" + code + "&state=" + state)
	r.RequestCtx.Init2(nil, nil, false)
	r.Context = f.app
	r.RequestCtx.SetUserValue("id", "1")
	if _, err := setSessionValues(f.app, r, map[string]any{
		oidcStateSessKey:    state,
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

func loginRedirectError(t *testing.T, r *fastglue.Request) string {
	t.Helper()
	location, err := url.Parse(string(r.RequestCtx.Response.Header.Peek("Location")))
	if err != nil {
		t.Fatal(err)
	}
	return location.Query().Get("error")
}

func waitForEmail(t *testing.T, messages <-chan notifier.Message) notifier.Message {
	t.Helper()
	select {
	case message := <-messages:
		return message
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for email")
		return notifier.Message{}
	}
}

func expectNoEmail(t *testing.T, messages <-chan notifier.Message) {
	t.Helper()
	select {
	case message := <-messages:
		t.Fatalf("unexpected email to %v", message.RecipientEmails)
	case <-time.After(200 * time.Millisecond):
	}
}

func TestAgentOIDCLoginRotatesCSRFCookie(t *testing.T) {
	f := newPortalOIDCFixture(t, "agent_oidc_csrf_rotation")
	f.db.MustExec(`INSERT INTO users (type, first_name, last_name, email, enabled) VALUES ('agent', 'Agent', '', 'agent@example.com', true)`)
	activities, err := activitylog.New(activitylog.Opts{DB: f.db, Lo: f.app.lo, I18n: f.app.i18n})
	if err != nil {
		t.Fatal(err)
	}
	f.app.activityLog = activities

	state := "agent-oidc-csrf-state"
	r := request("https://app.example.com/api/v1/oidc/1/finish?code=agent&state=" + state)
	r.RequestCtx.Init2(nil, nil, false)
	r.Context = f.app
	r.RequestCtx.SetUserValue("id", "1")
	if _, err := setSessionValues(f.app, r, map[string]any{
		oidcStateSessKey:    state,
		oidcNonceSessKey:    "test-nonce",
		oidcVerifierSessKey: "test-verifier",
		oidcRoleSessKey:     oidcRoleAgent,
		oidcNextSessKey:     "/inboxes/all",
	}); err != nil {
		t.Fatal(err)
	}
	r.RequestCtx.Request.Header.SetCookie("libredesk_session", responseCookie(t, r, "libredesk_session"))
	r.RequestCtx.Request.Header.SetCookie("csrf_token", "stale-csrf")
	if err := handleOIDCCallback(r); err != nil {
		t.Fatal(err)
	}
	if location := string(r.RequestCtx.Response.Header.Peek("Location")); !strings.HasSuffix(location, "/inboxes/all") {
		t.Fatalf("redirect = %q", location)
	}
	if token := responseCookie(t, r, "csrf_token"); token == "" || token == "stale-csrf" {
		t.Fatalf("oidc login did not rotate the csrf token: %q", token)
	}
}

func TestAgentOIDCLoginBindsCSRFCookieToNewSession(t *testing.T) {
	f := newPortalOIDCFixture(t, "agent_oidc_login_csrf_binding")

	r := request("https://app.example.com/api/v1/oidc/1/login")
	r.RequestCtx.Init2(nil, nil, false)
	r.Context = f.app
	r.RequestCtx.SetUserValue("id", "1")
	if err := handleOIDCLogin(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusFound)

	sessionCookie := responseCookie(t, r, "libredesk_session")
	csrfToken := responseCookie(t, r, "csrf_token")
	if strings.Count(csrfToken, ".") != 1 {
		t.Fatalf("csrf token = %q, want signed random.mac", csrfToken)
	}

	csrfRequest := func(session string) *fastglue.Request {
		ctx := &fasthttp.RequestCtx{}
		ctx.Init(&fasthttp.Request{}, nil, nil)
		ctx.Request.Header.SetMethod(fasthttp.MethodPost)
		ctx.Request.SetRequestURI("https://app.example.com/api/v1/settings/general")
		ctx.Request.Header.Set("Origin", "https://app.example.com")
		if session != "" {
			ctx.Request.Header.SetCookie("libredesk_session", session)
		}
		ctx.Request.Header.SetCookie("csrf_token", csrfToken)
		ctx.Request.Header.Set("X-CSRFTOKEN", csrfToken)
		return &fastglue.Request{RequestCtx: ctx, Context: f.app}
	}
	if err := validateCSRF(csrfRequest(sessionCookie)); err != nil {
		t.Fatalf("csrf token rejected for the new OIDC session: %v", err)
	}
	if err := validateCSRF(csrfRequest("")); err == nil {
		t.Fatal("session-scoped OIDC csrf token accepted without a session cookie")
	}
}

func insertSSOAccessAdmin(t *testing.T, f portalOIDCFixture) int {
	t.Helper()
	var id int
	if err := f.db.Get(&id, `
		INSERT INTO users (type, email, first_name, enabled)
		VALUES ('agent', 'admin@example.com', 'Admin', true)
		RETURNING id
	`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO user_roles (user_id, role_id) SELECT $1, id FROM roles WHERE name = 'Admin'`, id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestAgentOIDCUnknownSSOCreatesPendingRequestAndNotifies(t *testing.T) {
	f := newPortalOIDCFixture(t, "agent_oidc_unknown_sso")
	f.db.MustExec(`UPDATE oidc SET require_approval = true WHERE id = 1`)
	insertSSOAccessAdmin(t, f)

	r := agentOIDCCallback(t, f, "unknown")
	if got := loginRedirectError(t, r); got != oidcErrPendingApproval {
		t.Fatalf("redirect error = %q, want %s", got, oidcErrPendingApproval)
	}
	location, err := url.Parse(string(r.RequestCtx.Response.Header.Peek("Location")))
	if err != nil {
		t.Fatal(err)
	}
	if location.Query().Get("next") != "/inboxes/all" {
		t.Fatalf("redirect next = %q", location.Query().Get("next"))
	}

	var request struct {
		Email        string `db:"email"`
		Source       string `db:"source"`
		Status       string `db:"status"`
		ProviderName string `db:"provider_name"`
	}
	if err := f.db.Get(&request, `
		SELECT email, source, status, provider_name
		FROM sso_access_requests
		WHERE email = 'unknown@example.com'
	`); err != nil {
		t.Fatal(err)
	}
	if request.Source != umodels.SSOAccessSourceAgent || request.Status != umodels.SSOAccessStatusPending || request.ProviderName != "Provider" {
		t.Fatalf("stored request = %+v", request)
	}
	message := waitForEmail(t, f.emailMessages)
	if len(message.RecipientEmails) != 1 || message.RecipientEmails[0] != "admin@example.com" {
		t.Fatalf("notification recipients = %v", message.RecipientEmails)
	}
	if !strings.Contains(message.Content, "unknown@example.com") || !strings.Contains(message.Content, "/admin/sso/requests") {
		t.Fatalf("notification content = %s", message.Content)
	}

	again := agentOIDCCallback(t, f, "unknown")
	if got := loginRedirectError(t, again); got != oidcErrPendingApproval {
		t.Fatalf("second redirect error = %q", got)
	}
	var count int
	if err := f.db.Get(&count, `SELECT COUNT(*) FROM sso_access_requests WHERE email = 'unknown@example.com'`); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("repeat login stored %d requests, want 1", count)
	}
	expectNoEmail(t, f.emailMessages)
}

func TestAgentOIDCRejectsNonAgentEmails(t *testing.T) {
	f := newPortalOIDCFixture(t, "agent_oidc_non_agent_emails")
	f.db.MustExec(`INSERT INTO users (type, email, first_name) VALUES ('contact', 'unknown@example.com', 'Contact')`)
	f.db.MustExec(`INSERT INTO users (type, email, first_name) VALUES ('visitor', 'customer@example.com', 'Visitor')`)
	f.db.MustExec(`INSERT INTO users (type, email, first_name) VALUES ('ai_assistant', 'agent@example.com', 'Assistant')`)

	for _, tc := range []struct {
		code    string
		account string
		wantErr string
	}{
		{"unknown", "contact", oidcErrRoleMismatch},
		{"verified", "visitor", oidcErrRoleMismatch},
		{"agent", "ai_assistant", oidcErrNoAccount},
	} {
		t.Run(tc.account, func(t *testing.T) {
			r := agentOIDCCallback(t, f, tc.code)
			if got := loginRedirectError(t, r); got != tc.wantErr {
				t.Fatalf("redirect error = %q, want %s", got, tc.wantErr)
			}
			var count int
			if err := f.db.Get(&count, `SELECT COUNT(*) FROM sso_access_requests`); err != nil {
				t.Fatal(err)
			}
			if count != 0 {
				t.Fatalf("non-agent email created %d requests", count)
			}
		})
	}
}

func TestAgentOIDCExistingAgentSignsIn(t *testing.T) {
	f := newPortalOIDCFixture(t, "agent_oidc_existing")
	f.db.MustExec(`INSERT INTO users (type, email, first_name) VALUES ('agent', 'agent@example.com', 'Agent')`)
	activities, err := activitylog.New(activitylog.Opts{DB: f.db, Lo: f.app.lo, I18n: f.app.i18n})
	if err != nil {
		t.Fatal(err)
	}
	f.app.activityLog = activities

	r := agentOIDCCallback(t, f, "agent")
	if got := string(r.RequestCtx.Response.Header.Peek("Location")); !strings.HasSuffix(got, "/inboxes/all") {
		t.Fatalf("redirect = %q", got)
	}
	var count int
	if err := f.db.Get(&count, `SELECT COUNT(*) FROM sso_access_requests`); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("existing agent created %d access requests", count)
	}
}

func TestAgentOIDCRequiresTOTP(t *testing.T) {
	f := newPortalOIDCFixture(t, "agent_oidc_totp")
	var agentID int
	if err := f.db.Get(&agentID, `
		INSERT INTO users (type, email, first_name, enabled, totp_secret, totp_enabled)
		VALUES ('agent', 'agent@example.com', 'Agent', true, $1, true)
		RETURNING id
	`, testTOTPSecret); err != nil {
		t.Fatal(err)
	}
	activities, err := activitylog.New(activitylog.Opts{DB: f.db, Lo: f.app.lo, I18n: f.app.i18n})
	if err != nil {
		t.Fatal(err)
	}
	f.app.activityLog = activities

	state := "agent-oidc-totp-state"
	setup := request("https://app.example.com/")
	setup.RequestCtx.Init2(nil, nil, false)
	setup.Context = f.app
	if _, err := setSessionValues(f.app, setup, map[string]any{
		oidcStateSessKey:    state,
		oidcNonceSessKey:    "test-nonce",
		oidcVerifierSessKey: "test-verifier",
		oidcRoleSessKey:     oidcRoleAgent,
		oidcNextSessKey:     "/inboxes/all",
	}); err != nil {
		t.Fatal(err)
	}
	sessionToken := responseCookie(t, setup, "libredesk_session")

	r := request("https://app.example.com/api/v1/oidc/1/finish?code=agent&state=" + state)
	r.RequestCtx.Init2(nil, nil, false)
	r.Context = f.app
	r.RequestCtx.SetUserValue("id", "1")
	r.RequestCtx.Request.Header.SetCookie("libredesk_session", sessionToken)
	if err := handleOIDCCallback(r); err != nil {
		t.Fatal(err)
	}

	location, err := url.Parse(string(r.RequestCtx.Response.Header.Peek("Location")))
	if err != nil {
		t.Fatal(err)
	}
	if location.Path != "/" || location.Query().Get("next") != "/inboxes/all" {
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
	if err != nil || challenge.UserID != agentID || challenge.Type != umodels.UserTypeAgent || challenge.Return != "/inboxes/all" {
		t.Fatalf("challenge = %+v, %v", challenge, err)
	}
	var lastLogin, activityCount int
	if err := f.db.Get(&lastLogin, `SELECT COUNT(*) FROM users WHERE id = $1 AND last_login_at IS NOT NULL`, agentID); err != nil {
		t.Fatal(err)
	}
	if err := f.db.Get(&activityCount, `SELECT COUNT(*) FROM activity_logs`); err != nil {
		t.Fatal(err)
	}
	if lastLogin != 0 || activityCount != 0 {
		t.Fatalf("login recorded before the second factor: last_login=%d activity=%d", lastLogin, activityCount)
	}
}

func TestAgentOIDCUnknownSSORequiresVerificationWhenConfigured(t *testing.T) {
	f := newPortalOIDCFixture(t, "agent_oidc_verify")
	insertSSOAccessAdmin(t, f)
	provider := f.provider
	provider.VerifyEmail = true
	if err := f.app.auth.Reload(authpkg.Config{Providers: []authpkg.Provider{provider}}); err != nil {
		t.Fatal(err)
	}

	r := agentOIDCCallback(t, f, "unverified")
	if got := loginRedirectError(t, r); got != oidcErrEmailNotVerified {
		t.Fatalf("redirect error = %q, want %s", got, oidcErrEmailNotVerified)
	}
	var count int
	if err := f.db.Get(&count, `SELECT COUNT(*) FROM sso_access_requests WHERE email = 'customer@example.com'`); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("unverified email created %d requests", count)
	}
}

func TestAgentOIDCUnknownSSOAllowsUnverifiedWhenProviderAllows(t *testing.T) {
	f := newPortalOIDCFixture(t, "agent_oidc_unverified_allowed")
	f.db.MustExec(`UPDATE oidc SET verify_email = false WHERE id = 1`)
	f.db.MustExec(`UPDATE oidc SET require_approval = true WHERE id = 1`)
	insertSSOAccessAdmin(t, f)

	r := agentOIDCCallback(t, f, "unverified")
	if got := loginRedirectError(t, r); got != oidcErrPendingApproval {
		t.Fatalf("redirect error = %q, want %s", got, oidcErrPendingApproval)
	}
	var request struct {
		Status        string `db:"status"`
		EmailVerified bool   `db:"email_verified"`
	}
	if err := f.db.Get(&request, `
		SELECT status, email_verified
		FROM sso_access_requests
		WHERE email = 'customer@example.com'
	`); err != nil {
		t.Fatal(err)
	}
	if request.Status != umodels.SSOAccessStatusPending || request.EmailVerified {
		t.Fatalf("stored request = %+v", request)
	}
}

func TestAgentOIDCDefaultProvisionsUnknownAgent(t *testing.T) {
	f := newPortalOIDCFixture(t, "agent_oidc_default_provision")
	var roleID int
	if err := f.db.Get(&roleID, `INSERT INTO roles (name, permissions) VALUES ('Support L2', ARRAY['conversations:read']) RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO sso_access_allowed_domains (domain, role_id) VALUES ('example.com', $1)`, roleID); err != nil {
		t.Fatal(err)
	}
	activities, err := activitylog.New(activitylog.Opts{DB: f.db, Lo: f.app.lo, I18n: f.app.i18n})
	if err != nil {
		t.Fatal(err)
	}
	f.app.activityLog = activities

	r := agentOIDCCallback(t, f, "unknown")
	if got := string(r.RequestCtx.Response.Header.Peek("Location")); !strings.HasSuffix(got, "/inboxes/all") {
		t.Fatalf("redirect = %q", got)
	}
	var agent struct {
		ID      int    `db:"id"`
		Type    string `db:"type"`
		Enabled bool   `db:"enabled"`
	}
	if err := f.db.Get(&agent, `SELECT id, type, enabled FROM users WHERE email = 'unknown@example.com'`); err != nil {
		t.Fatal(err)
	}
	if agent.Type != umodels.UserTypeAgent || !agent.Enabled {
		t.Fatalf("provisioned agent = %+v", agent)
	}
	var roles []string
	if err := f.db.Select(&roles, `
		SELECT r.name FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = $1
	`, agent.ID); err != nil {
		t.Fatal(err)
	}
	if len(roles) != 1 || roles[0] != "Agent" {
		t.Fatalf("provisioned agent roles = %v, want [Agent]", roles)
	}
	var request struct {
		Status        string `db:"status"`
		Decision      string `db:"decision"`
		DecidedByNull bool   `db:"decided_by_null"`
		CreatedUserID int    `db:"created_user_id"`
	}
	if err := f.db.Get(&request, `
		SELECT status, decision, decided_by IS NULL AS decided_by_null, created_user_id
		FROM sso_access_requests WHERE email = 'unknown@example.com'
	`); err != nil {
		t.Fatal(err)
	}
	if request.Status != umodels.SSOAccessStatusApproved || request.Decision != umodels.SSOAccessDecisionAgent ||
		!request.DecidedByNull || request.CreatedUserID != agent.ID {
		t.Fatalf("provisioned request = %+v", request)
	}
	expectNoEmail(t, f.emailMessages)
}

func TestPortalOIDCAllowsUnverifiedWhenProviderAllows(t *testing.T) {
	f := newPortalOIDCFixture(t, "portal_oidc_unverified_allowed")
	f.db.MustExec(`UPDATE oidc SET verify_email = false WHERE id = 1`)
	f.db.MustExec(`UPDATE oidc SET require_approval = true WHERE id = 1`)

	r := f.callback(t, "unverified", "")
	if got := string(r.RequestCtx.Response.Header.Peek("Location")); !strings.HasSuffix(got, "/portal/login?error=oidc_pending_approval") {
		t.Fatalf("redirect = %q", got)
	}
}

func TestPortalOIDCCallbackIsHiddenWhenPortalDisabled(t *testing.T) {
	f := newPortalOIDCFixture(t, "portal_oidc_disabled")
	f.app.consts.Store(&constants{PortalEnabled: false, AppBaseURL: "https://app.example.com"})

	r := f.callback(t, "new", "")
	if got := r.RequestCtx.Response.StatusCode(); got != fasthttp.StatusNotFound {
		t.Fatalf("status = %d, want %d", got, fasthttp.StatusNotFound)
	}
	var count int
	if err := f.db.Get(&count, `SELECT COUNT(*) FROM sso_access_requests`); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("disabled portal created %d access requests", count)
	}
}

func setupSSOAccessAPI(t *testing.T, f portalAPIFixture) int {
	t.Helper()
	roleManager, err := role.New(role.Opts{DB: f.db, Lo: f.app.lo, I18n: f.app.i18n})
	if err != nil {
		t.Fatal(err)
	}
	f.app.role = roleManager
	enforcer, err := authz.NewEnforcer(f.app.lo, f.app.i18n)
	if err != nil {
		t.Fatal(err)
	}
	f.app.authz = enforcer
	adminID := f.newUser(t, "agent", "admin@example.com", true, "")
	f.db.MustExec(`INSERT INTO user_roles (user_id, role_id) SELECT $1, id FROM roles WHERE name = 'Admin'`, adminID)
	return adminID
}

func TestSSOAccessAPIApproveAndReject(t *testing.T) {
	f := newPortalAPIFixture(t, "sso_access_api")
	adminID := setupSSOAccessAPI(t, f)
	request, _, err := f.app.user.CreateSSOAccessRequest(
		"agent-approve@example.com", "Agent", "Request", umodels.SSOAccessSourceAgent, 0, "Provider", true,
	)
	if err != nil {
		t.Fatal(err)
	}
	r := f.request("POST", testAppBaseURL+"/api/v1/sso-access-requests/"+strconv.Itoa(request.ID)+"/approve-agent",
		`{"first_name":"Approved","last_name":"Agent"}`, nil, "")
	r.RequestCtx.SetUserValue("id", strconv.Itoa(request.ID))
	r.RequestCtx.SetUserValue("user", amodels.User{ID: adminID})
	if err := handleApproveSSOAccessAgent(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)
	var agent struct {
		ID        int    `db:"id"`
		FirstName string `db:"first_name"`
	}
	if err := f.db.Get(&agent, `SELECT id, first_name FROM users WHERE email = 'agent-approve@example.com'`); err != nil {
		t.Fatal(err)
	}
	if agent.FirstName != "Approved" {
		t.Fatalf("approved agent first name = %q", agent.FirstName)
	}
	message := waitForEmail(t, f.emailMessages)
	if len(message.RecipientEmails) != 1 || message.RecipientEmails[0] != "agent-approve@example.com" {
		t.Fatalf("approved agent notification recipients = %v", message.RecipientEmails)
	}
	if !strings.Contains(message.Subject, "agent access was approved") {
		t.Fatalf("approved agent notification subject = %q", message.Subject)
	}
	if !strings.Contains(message.Content, `href="`+testAppBaseURL+`/"`) {
		t.Fatalf("approved agent notification missing login link: %s", message.Content)
	}

	r = f.request("POST", testAppBaseURL+"/api/v1/sso-access-requests/"+strconv.Itoa(request.ID)+"/approve-agent", `{}`, nil, "")
	r.RequestCtx.SetUserValue("id", strconv.Itoa(request.ID))
	r.RequestCtx.SetUserValue("user", amodels.User{ID: adminID})
	if err := handleApproveSSOAccessAgent(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusConflict)
	expectNoEmail(t, f.emailMessages)

	conflictRequest, _, err := f.app.user.CreateSSOAccessRequest(
		"email-conflict@example.com", "Email", "Conflict", umodels.SSOAccessSourceAgent, 0, "Provider", true,
	)
	if err != nil {
		t.Fatal(err)
	}
	f.db.MustExec(`INSERT INTO users (type, email, first_name) VALUES ('contact', 'email-conflict@example.com', 'Existing')`)
	r = f.request("POST", testAppBaseURL+"/api/v1/sso-access-requests/"+strconv.Itoa(conflictRequest.ID)+"/approve-agent", `{}`, nil, "")
	r.RequestCtx.SetUserValue("id", strconv.Itoa(conflictRequest.ID))
	r.RequestCtx.SetUserValue("user", amodels.User{ID: adminID})
	if err := handleApproveSSOAccessAgent(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusConflict)
	var conflictStatus string
	if err := f.db.Get(&conflictStatus, `SELECT status FROM sso_access_requests WHERE id = $1`, conflictRequest.ID); err != nil {
		t.Fatal(err)
	}
	if conflictStatus != umodels.SSOAccessStatusPending {
		t.Fatalf("email conflict request status = %q, want pending", conflictStatus)
	}
	expectNoEmail(t, f.emailMessages)

	contactRequest, _, err := f.app.user.CreateSSOAccessRequest(
		"contact-approve@example.com", "Contact", "Request", umodels.SSOAccessSourcePortal, 0, "Provider", true,
	)
	if err != nil {
		t.Fatal(err)
	}
	r = f.request("POST", testAppBaseURL+"/api/v1/sso-access-requests/"+strconv.Itoa(contactRequest.ID)+"/approve-contact", `{}`, nil, "")
	r.RequestCtx.SetUserValue("id", strconv.Itoa(contactRequest.ID))
	r.RequestCtx.SetUserValue("user", amodels.User{ID: adminID})
	if err := handleApproveSSOAccessContact(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)
	message = waitForEmail(t, f.emailMessages)
	if len(message.RecipientEmails) != 1 || message.RecipientEmails[0] != "contact-approve@example.com" {
		t.Fatalf("approved contact notification recipients = %v", message.RecipientEmails)
	}
	if !strings.Contains(message.Subject, "customer portal access was approved") {
		t.Fatalf("approved contact notification subject = %q", message.Subject)
	}
	if !strings.Contains(message.Content, `href="`+testAppBaseURL+`/portal/login"`) {
		t.Fatalf("approved contact notification missing portal login link: %s", message.Content)
	}

	rejectRequest, _, err := f.app.user.CreateSSOAccessRequest(
		"reject-api@example.com", "Reject", "Request", umodels.SSOAccessSourceAgent, 0, "", false,
	)
	if err != nil {
		t.Fatal(err)
	}
	r = f.request("POST", testAppBaseURL+"/api/v1/sso-access-requests/"+strconv.Itoa(rejectRequest.ID)+"/reject", ``, nil, "")
	r.RequestCtx.SetUserValue("id", strconv.Itoa(rejectRequest.ID))
	r.RequestCtx.SetUserValue("user", amodels.User{ID: adminID})
	if err := handleRejectSSOAccessRequest(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)
	var status string
	if err := f.db.Get(&status, `SELECT status FROM sso_access_requests WHERE id = $1`, rejectRequest.ID); err != nil {
		t.Fatal(err)
	}
	if status != umodels.SSOAccessStatusRejected {
		t.Fatalf("rejected request status = %q", status)
	}
	message = waitForEmail(t, f.emailMessages)
	if len(message.RecipientEmails) != 1 || message.RecipientEmails[0] != "reject-api@example.com" {
		t.Fatalf("rejected notification recipients = %v", message.RecipientEmails)
	}
	if !strings.Contains(message.Subject, "was not approved") {
		t.Fatalf("rejected notification subject = %q", message.Subject)
	}
	if strings.Contains(message.Content, testAppBaseURL) || strings.Contains(message.Content, `class="button"`) {
		t.Fatalf("rejected notification contains login link: %s", message.Content)
	}

	r = f.request("POST", testAppBaseURL+"/api/v1/sso-access-requests/"+strconv.Itoa(rejectRequest.ID)+"/reject", ``, nil, "")
	r.RequestCtx.SetUserValue("id", strconv.Itoa(rejectRequest.ID))
	r.RequestCtx.SetUserValue("user", amodels.User{ID: adminID})
	if err := handleRejectSSOAccessRequest(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusConflict)
	expectNoEmail(t, f.emailMessages)
}

func TestSSOAccessDecisionNotificationSkipsInvalidEmail(t *testing.T) {
	f := newPortalAPIFixture(t, "sso_access_invalid_email_notify")
	adminID := setupSSOAccessAPI(t, f)
	request, _, err := f.app.user.CreateSSOAccessRequest(
		"invalid@@example.com", "Invalid", "Email", umodels.SSOAccessSourceAgent, 0, "", false,
	)
	if err != nil {
		t.Fatal(err)
	}

	r := f.request("POST", testAppBaseURL+"/api/v1/sso-access-requests/"+strconv.Itoa(request.ID)+"/approve-agent", `{}`, nil, "")
	r.RequestCtx.SetUserValue("id", strconv.Itoa(request.ID))
	r.RequestCtx.SetUserValue("user", amodels.User{ID: adminID})
	if err := handleApproveSSOAccessAgent(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)
	expectNoEmail(t, f.emailMessages)

	var status string
	if err := f.db.Get(&status, `SELECT status FROM sso_access_requests WHERE id = $1`, request.ID); err != nil {
		t.Fatal(err)
	}
	if status != umodels.SSOAccessStatusApproved {
		t.Fatalf("request status = %q, want approved", status)
	}
}

func TestSSOAccessApprovalSucceedsWhenNotificationFails(t *testing.T) {
	f := newPortalAPIFixture(t, "sso_access_notify_closed")
	adminID := setupSSOAccessAPI(t, f)
	request, _, err := f.app.user.CreateSSOAccessRequest(
		"closed-notifier@example.com", "Closed", "Notifier", umodels.SSOAccessSourceAgent, 0, "", false,
	)
	if err != nil {
		t.Fatal(err)
	}
	closed := notifier.NewService(map[string]notifier.Notifier{
		notifier.ProviderEmail: &recordingEmailProvider{sent: make(chan notifier.Message, 1)},
	}, 1, 1, f.app.lo)
	closed.Close()
	f.app.notifier = closed

	r := f.request("POST", testAppBaseURL+"/api/v1/sso-access-requests/"+strconv.Itoa(request.ID)+"/approve-agent", `{}`, nil, "")
	r.RequestCtx.SetUserValue("id", strconv.Itoa(request.ID))
	r.RequestCtx.SetUserValue("user", amodels.User{ID: adminID})
	if err := handleApproveSSOAccessAgent(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)
	expectNoEmail(t, f.emailMessages)

	var status string
	if err := f.db.Get(&status, `SELECT status FROM sso_access_requests WHERE id = $1`, request.ID); err != nil {
		t.Fatal(err)
	}
	if status != umodels.SSOAccessStatusApproved {
		t.Fatalf("request status = %q, want approved", status)
	}
}

func TestSSOAccessApproveContactDisabledPortalSendsNoEmail(t *testing.T) {
	f := newPortalAPIFixture(t, "sso_access_contact_disabled_portal")
	adminID := setupSSOAccessAPI(t, f)
	request, _, err := f.app.user.CreateSSOAccessRequest(
		"disabled-portal@example.com", "Disabled", "Portal", umodels.SSOAccessSourcePortal, 0, "", false,
	)
	if err != nil {
		t.Fatal(err)
	}
	f.app.consts.Store(&constants{PortalEnabled: false, AppBaseURL: testAppBaseURL})

	r := f.request("POST", testAppBaseURL+"/api/v1/sso-access-requests/"+strconv.Itoa(request.ID)+"/approve-contact", `{}`, nil, "")
	r.RequestCtx.SetUserValue("id", strconv.Itoa(request.ID))
	r.RequestCtx.SetUserValue("user", amodels.User{ID: adminID})
	if err := handleApproveSSOAccessContact(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusConflict)
	expectNoEmail(t, f.emailMessages)

	var status string
	if err := f.db.Get(&status, `SELECT status FROM sso_access_requests WHERE id = $1`, request.ID); err != nil {
		t.Fatal(err)
	}
	if status != umodels.SSOAccessStatusPending {
		t.Fatalf("request status = %q, want pending", status)
	}
}

func TestNotifySSOAccessDecisionContactAfterPortalDisabled(t *testing.T) {
	f := newPortalAPIFixture(t, "sso_access_notify_contact_disabled")
	adminID := f.newUser(t, "agent", "admin@example.com", true, "")
	request, _, err := f.app.user.CreateSSOAccessRequest(
		"contact-disabled@example.com", "Contact", "Person", umodels.SSOAccessSourcePortal, 0, "", true,
	)
	if err != nil {
		t.Fatal(err)
	}
	approved, err := f.app.user.ApproveSSOAccessRequestContact(request.ID, adminID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	f.app.consts.Store(&constants{PortalEnabled: false, AppBaseURL: testAppBaseURL})
	notifySSOAccessDecision(f.app, approved)

	message := waitForEmail(t, f.emailMessages)
	if !strings.Contains(message.Content, "customer portal is currently disabled") {
		t.Fatalf("notification missing disabled portal hint: %s", message.Content)
	}
	if strings.Contains(message.Content, testAppBaseURL) {
		t.Fatalf("notification contains login link while portal disabled: %s", message.Content)
	}
}

func TestNotifySSOAccessDecisionIgnoresUnhandledStatus(t *testing.T) {
	f := newPortalAPIFixture(t, "sso_access_notify_unhandled_status")
	notifySSOAccessDecision(f.app, umodels.SSOAccessRequest{
		ID:     1,
		Email:  "pending@example.com",
		Status: umodels.SSOAccessStatusPending,
	})
	expectNoEmail(t, f.emailMessages)
}

func TestSSOAccessAPIRequiresUsersManageAndContactsWrite(t *testing.T) {
	f := newPortalAPIFixture(t, "sso_access_api_permissions")
	roleManager, err := role.New(role.Opts{DB: f.db, Lo: f.app.lo, I18n: f.app.i18n})
	if err != nil {
		t.Fatal(err)
	}
	f.app.role = roleManager
	enforcer, err := authz.NewEnforcer(f.app.lo, f.app.i18n)
	if err != nil {
		t.Fatal(err)
	}
	f.app.authz = enforcer

	agentID := f.newUser(t, "agent", "agent@example.com", true, "")
	f.db.MustExec(`INSERT INTO user_roles (user_id, role_id) SELECT $1, id FROM roles WHERE name = 'Agent'`, agentID)
	sessionRequest := f.request("GET", testAppBaseURL+"/", "", nil, "")
	if _, err := f.app.auth.SaveSession(amodels.User{ID: agentID, Email: "agent@example.com", Type: "agent"}, sessionRequest); err != nil {
		t.Fatal(err)
	}
	sessionCookie := responseCookie(t, sessionRequest, "libredesk_session")
	r := f.request("GET", testAppBaseURL+"/api/v1/sso-access-requests", "", map[string]string{"libredesk_session": sessionCookie}, "")
	if err := perm(handleGetSSOAccessRequests, "users:manage")(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusForbidden)

	if _, err := f.db.Exec(`INSERT INTO roles (name, permissions) VALUES ('SSO User Manager', ARRAY['users:manage'])`); err != nil {
		t.Fatal(err)
	}
	managerID := f.newUser(t, "agent", "manager@example.com", true, "")
	f.db.MustExec(`INSERT INTO user_roles (user_id, role_id) SELECT $1, id FROM roles WHERE name = 'SSO User Manager'`, managerID)
	request, _, err := f.app.user.CreateSSOAccessRequest(
		"no-contacts-write@example.com", "Contact", "", umodels.SSOAccessSourcePortal, 0, "", true,
	)
	if err != nil {
		t.Fatal(err)
	}
	r = f.request("POST", testAppBaseURL+"/api/v1/sso-access-requests/"+strconv.Itoa(request.ID)+"/approve-contact", `{}`, nil, "")
	r.RequestCtx.SetUserValue("id", strconv.Itoa(request.ID))
	r.RequestCtx.SetUserValue("user", amodels.User{ID: managerID})
	if err := handleApproveSSOAccessContact(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusForbidden)
}

func TestSSOAccessRoutesRequireUsersManageAndCSRF(t *testing.T) {
	f := newPortalAPIFixture(t, "sso_access_middleware_permissions")
	adminID := setupSSOAccessAPI(t, f)
	agentID := f.newUser(t, "agent", "agent@example.com", true, "")
	f.db.MustExec(`INSERT INTO user_roles (user_id, role_id) SELECT $1, id FROM roles WHERE name = 'Agent'`, agentID)

	sessionFor := func(userID int, email string) map[string]string {
		sessionRequest := f.request("GET", testAppBaseURL+"/", "", nil, "")
		if _, err := f.app.auth.SaveSession(amodels.User{ID: userID, Email: email, Type: "agent"}, sessionRequest); err != nil {
			t.Fatal(err)
		}
		return map[string]string{"libredesk_session": responseCookie(t, sessionRequest, "libredesk_session")}
	}
	agentCookies := sessionFor(agentID, "agent@example.com")
	adminCookies := sessionFor(adminID, "admin@example.com")

	for _, tc := range []struct {
		name    string
		method  string
		path    string
		body    string
		csrf    string
		handler fastglue.FastRequestHandler
	}{
		{"approved requests", "GET", "/api/v1/sso-access-requests?status=approved", "", "", handleGetSSOAccessRequests},
		{"list domains", "GET", "/api/v1/sso-access-allowed-domains", "", "", handleListSSOAccessAllowedDomains},
		{"create domain", "POST", "/api/v1/sso-access-allowed-domains", `{"domain":"example.com"}`, "csrf", handleCreateSSOAccessAllowedDomain},
		{"update domain", "PUT", "/api/v1/sso-access-allowed-domains/1", `{"require_email_verified":false}`, "csrf", handleUpdateSSOAccessAllowedDomain},
		{"delete domain", "DELETE", "/api/v1/sso-access-allowed-domains/1", "", "csrf", handleDeleteSSOAccessAllowedDomain},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := f.request(tc.method, testAppBaseURL+tc.path, tc.body, agentCookies, tc.csrf)
			if err := perm(tc.handler, "users:manage")(r); err != nil {
				t.Fatal(err)
			}
			requireStatus(t, r, fasthttp.StatusForbidden)
			if body := string(r.RequestCtx.Response.Body()); !strings.Contains(body, f.app.i18n.T("status.deniedPermission")) {
				t.Fatalf("denied response body = %s", body)
			}
		})
	}
	var domainCount int
	if err := f.db.Get(&domainCount, `SELECT COUNT(*) FROM sso_access_allowed_domains`); err != nil {
		t.Fatal(err)
	}
	if domainCount != 0 {
		t.Fatalf("unauthorized requests created %d domains", domainCount)
	}

	for _, tc := range []struct {
		name    string
		method  string
		path    string
		body    string
		handler fastglue.FastRequestHandler
	}{
		{"create domain without CSRF", "POST", "/api/v1/sso-access-allowed-domains", `{"domain":"example.com"}`, handleCreateSSOAccessAllowedDomain},
		{"update domain without CSRF", "PUT", "/api/v1/sso-access-allowed-domains/1", `{"require_email_verified":false}`, handleUpdateSSOAccessAllowedDomain},
		{"delete domain without CSRF", "DELETE", "/api/v1/sso-access-allowed-domains/1", "", handleDeleteSSOAccessAllowedDomain},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := f.request(tc.method, testAppBaseURL+tc.path, tc.body, adminCookies, "")
			if err := perm(tc.handler, "users:manage")(r); err != nil {
				t.Fatal(err)
			}
			requireStatus(t, r, fasthttp.StatusForbidden)
			if body := string(r.RequestCtx.Response.Body()); !strings.Contains(body, f.app.i18n.T("auth.csrfTokenMismatch")) {
				t.Fatalf("CSRF response body = %s", body)
			}
		})
	}
	if err := f.db.Get(&domainCount, `SELECT COUNT(*) FROM sso_access_allowed_domains`); err != nil {
		t.Fatal(err)
	}
	if domainCount != 0 {
		t.Fatalf("CSRF-less requests created %d domains", domainCount)
	}

	r := f.request("POST", testAppBaseURL+"/api/v1/sso-access-allowed-domains", `{"domain":"example.com"}`, adminCookies, "csrf")
	if err := perm(handleCreateSSOAccessAllowedDomain, "users:manage")(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)
	var domainID int
	if err := f.db.Get(&domainID, `SELECT id FROM sso_access_allowed_domains WHERE domain = 'example.com'`); err != nil {
		t.Fatal(err)
	}

	r = f.request("PUT", testAppBaseURL+"/api/v1/sso-access-allowed-domains/"+strconv.Itoa(domainID), `{"require_email_verified":false}`, adminCookies, "csrf")
	r.RequestCtx.SetUserValue("id", strconv.Itoa(domainID))
	if err := perm(handleUpdateSSOAccessAllowedDomain, "users:manage")(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)
	if body := string(r.RequestCtx.Response.Body()); !strings.Contains(body, `"require_email_verified":false`) {
		t.Fatalf("updated domain body = %s", body)
	}

	r = f.request("GET", testAppBaseURL+"/api/v1/sso-access-allowed-domains", "", adminCookies, "")
	if err := perm(handleListSSOAccessAllowedDomains, "users:manage")(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)
	if body := string(r.RequestCtx.Response.Body()); !strings.Contains(body, `"domain":"example.com"`) {
		t.Fatalf("domain list body = %s", body)
	}
	if body := string(r.RequestCtx.Response.Body()); !strings.Contains(body, `"require_email_verified":false`) {
		t.Fatalf("domain list body = %s", body)
	}

	r = f.request("GET", testAppBaseURL+"/api/v1/sso-access-requests?status=approved", "", adminCookies, "")
	if err := perm(handleGetSSOAccessRequests, "users:manage")(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)

	r = f.request("DELETE", testAppBaseURL+"/api/v1/sso-access-allowed-domains/"+strconv.Itoa(domainID), "", adminCookies, "csrf")
	r.RequestCtx.SetUserValue("id", strconv.Itoa(domainID))
	if err := perm(handleDeleteSSOAccessAllowedDomain, "users:manage")(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)
}

func TestSSOAccessAPIStatusFilter(t *testing.T) {
	f := newPortalAPIFixture(t, "sso_access_status_filter")
	adminID := setupSSOAccessAPI(t, f)
	if _, _, err := f.app.user.CreateSSOAccessRequest(
		"pending@example.com", "Pending", "", umodels.SSOAccessSourceAgent, 0, "", true,
	); err != nil {
		t.Fatal(err)
	}
	approved, _, err := f.app.user.CreateSSOAccessRequest(
		"approved@example.com", "Approved", "", umodels.SSOAccessSourceAgent, 0, "", true,
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.app.user.ApproveSSOAccessRequestAgent(approved.ID, adminID, "", ""); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		query     string
		wantEmail string
		missing   string
	}{
		{"", "pending@example.com", "approved@example.com"},
		{"?status=pending", "pending@example.com", "approved@example.com"},
		{"?status=approved", "approved@example.com", "pending@example.com"},
	} {
		r := f.request("GET", testAppBaseURL+"/api/v1/sso-access-requests"+tc.query, "", nil, "")
		if err := handleGetSSOAccessRequests(r); err != nil {
			t.Fatal(err)
		}
		requireStatus(t, r, fasthttp.StatusOK)
		body := string(r.RequestCtx.Response.Body())
		if !strings.Contains(body, tc.wantEmail) || strings.Contains(body, tc.missing) {
			t.Fatalf("status filter %q returned %s", tc.query, body)
		}
	}

	r := f.request("GET", testAppBaseURL+"/api/v1/sso-access-requests?status=rejected", "", nil, "")
	if err := handleGetSSOAccessRequests(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusBadRequest)
	if body := string(r.RequestCtx.Response.Body()); !strings.Contains(body, f.app.i18n.T("ssoAccess.invalidStatus")) {
		t.Fatalf("invalid status body = %s", body)
	}
}

func TestSSOAccessAllowedDomainsAPI(t *testing.T) {
	f := newPortalAPIFixture(t, "sso_access_allowed_domains_api")
	adminID := setupSSOAccessAPI(t, f)

	create := func(body string) *fastglue.Request {
		r := f.request("POST", testAppBaseURL+"/api/v1/sso-access-allowed-domains", body, nil, "")
		r.RequestCtx.SetUserValue("user", amodels.User{ID: adminID})
		if err := handleCreateSSOAccessAllowedDomain(r); err != nil {
			t.Fatal(err)
		}
		return r
	}

	r := create(`{"domain":"@Example.com"}`)
	requireStatus(t, r, fasthttp.StatusOK)
	if body := string(r.RequestCtx.Response.Body()); !strings.Contains(body, `"domain":"example.com"`) ||
		!strings.Contains(body, `"require_email_verified":true`) {
		t.Fatalf("created domain body = %s", body)
	}
	r = create(`{"domain":"example.com"}`)
	requireStatus(t, r, fasthttp.StatusConflict)
	if body := string(r.RequestCtx.Response.Body()); !strings.Contains(body, f.app.i18n.T("ssoAccess.domainExists")) {
		t.Fatalf("duplicate domain body = %s", body)
	}
	r = create(`{"domain":"user@example.com"}`)
	requireStatus(t, r, fasthttp.StatusBadRequest)
	if body := string(r.RequestCtx.Response.Body()); !strings.Contains(body, f.app.i18n.T("ssoAccess.invalidDomain")) {
		t.Fatalf("invalid domain body = %s", body)
	}

	r = f.request("GET", testAppBaseURL+"/api/v1/sso-access-allowed-domains", "", nil, "")
	if err := handleListSSOAccessAllowedDomains(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)
	if body := string(r.RequestCtx.Response.Body()); !strings.Contains(body, `"domain":"example.com"`) ||
		!strings.Contains(body, `"require_email_verified":true`) {
		t.Fatalf("allowed domains body = %s", body)
	}
	var domainID int
	if err := f.db.Get(&domainID, `SELECT id FROM sso_access_allowed_domains WHERE domain = 'example.com'`); err != nil {
		t.Fatal(err)
	}

	updateDomain := func(body string) *fastglue.Request {
		r := f.request("PUT", testAppBaseURL+"/api/v1/sso-access-allowed-domains/"+strconv.Itoa(domainID), body, nil, "")
		r.RequestCtx.SetUserValue("id", strconv.Itoa(domainID))
		r.RequestCtx.SetUserValue("user", amodels.User{ID: adminID})
		if err := handleUpdateSSOAccessAllowedDomain(r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	r = updateDomain(`{"require_email_verified":false}`)
	requireStatus(t, r, fasthttp.StatusOK)
	if body := string(r.RequestCtx.Response.Body()); !strings.Contains(body, `"require_email_verified":false`) {
		t.Fatalf("updated domain body = %s", body)
	}
	var requireVerified bool
	if err := f.db.Get(&requireVerified, `SELECT require_email_verified FROM sso_access_allowed_domains WHERE id = $1`, domainID); err != nil || requireVerified {
		t.Fatalf("stored require_email_verified after update = %v, %v", requireVerified, err)
	}
	r = updateDomain(`{"require_email_verified":true}`)
	requireStatus(t, r, fasthttp.StatusOK)
	if body := string(r.RequestCtx.Response.Body()); !strings.Contains(body, `"require_email_verified":true`) {
		t.Fatalf("updated domain body = %s", body)
	}
	r = updateDomain(`{}`)
	requireStatus(t, r, fasthttp.StatusBadRequest)
	if body := string(r.RequestCtx.Response.Body()); !strings.Contains(body, f.app.i18n.T("errors.parsingRequest")) {
		t.Fatalf("missing field body = %s", body)
	}
	r = f.request("PUT", testAppBaseURL+"/api/v1/sso-access-allowed-domains/999999", `{"require_email_verified":false}`, nil, "")
	r.RequestCtx.SetUserValue("id", "999999")
	r.RequestCtx.SetUserValue("user", amodels.User{ID: adminID})
	if err := handleUpdateSSOAccessAllowedDomain(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusNotFound)
	if body := string(r.RequestCtx.Response.Body()); !strings.Contains(body, f.app.i18n.T("ssoAccess.domainNotFound")) {
		t.Fatalf("missing domain body = %s", body)
	}

	deleteDomain := func(id string) *fastglue.Request {
		r := f.request("DELETE", testAppBaseURL+"/api/v1/sso-access-allowed-domains/"+id, "", nil, "")
		r.RequestCtx.SetUserValue("id", id)
		if err := handleDeleteSSOAccessAllowedDomain(r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	requireStatus(t, deleteDomain("bad"), fasthttp.StatusBadRequest)
	requireStatus(t, deleteDomain("999999"), fasthttp.StatusNotFound)
	r = deleteDomain(strconv.Itoa(domainID))
	requireStatus(t, r, fasthttp.StatusOK)
	var count int
	if err := f.db.Get(&count, `SELECT COUNT(*) FROM sso_access_allowed_domains`); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("allowed domains after delete = %d, want 0", count)
	}

	r = create(`{"domain":"unverified.example.com","require_email_verified":false}`)
	requireStatus(t, r, fasthttp.StatusOK)
	if body := string(r.RequestCtx.Response.Body()); !strings.Contains(body, `"require_email_verified":false`) {
		t.Fatalf("created unverified-allowed domain body = %s", body)
	}
	if err := f.db.Get(&requireVerified, `SELECT require_email_verified FROM sso_access_allowed_domains WHERE domain = 'unverified.example.com'`); err != nil || requireVerified {
		t.Fatalf("stored require_email_verified for explicit false = %v, %v", requireVerified, err)
	}
}

func TestSSOAccessAllowedDomainsRoleAPI(t *testing.T) {
	f := newPortalAPIFixture(t, "sso_access_allowed_domains_role_api")
	adminID := setupSSOAccessAPI(t, f)

	var customRoleID, adminRoleID int
	if err := f.db.Get(&customRoleID, `INSERT INTO roles (name, description, permissions) VALUES ('Support L2', '', ARRAY['conversations:read']) RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if err := f.db.Get(&adminRoleID, `SELECT id FROM roles WHERE name = 'Admin'`); err != nil {
		t.Fatal(err)
	}
	customRole := strconv.Itoa(customRoleID)
	adminRole := strconv.Itoa(adminRoleID)

	create := func(actorID int, body string) *fastglue.Request {
		r := f.request("POST", testAppBaseURL+"/api/v1/sso-access-allowed-domains", body, nil, "")
		r.RequestCtx.SetUserValue("user", amodels.User{ID: actorID})
		if err := handleCreateSSOAccessAllowedDomain(r); err != nil {
			t.Fatal(err)
		}
		return r
	}

	r := create(adminID, `{"domain":"role.example.com","role_id":`+customRole+`}`)
	requireStatus(t, r, fasthttp.StatusOK)
	if body := string(r.RequestCtx.Response.Body()); !strings.Contains(body, `"role_id":`+customRole) ||
		!strings.Contains(body, `"role_name":"Support L2"`) {
		t.Fatalf("created domain with role body = %s", body)
	}
	var domainID int
	if err := f.db.Get(&domainID, `SELECT id FROM sso_access_allowed_domains WHERE domain = 'role.example.com'`); err != nil {
		t.Fatal(err)
	}

	updateWithID := func(body string) *fastglue.Request {
		r := f.request("PUT", testAppBaseURL+"/api/v1/sso-access-allowed-domains/"+strconv.Itoa(domainID), body, nil, "")
		r.RequestCtx.SetUserValue("id", strconv.Itoa(domainID))
		r.RequestCtx.SetUserValue("user", amodels.User{ID: adminID})
		if err := handleUpdateSSOAccessAllowedDomain(r); err != nil {
			t.Fatal(err)
		}
		return r
	}

	r = create(adminID, `{"domain":"default.example.com"}`)
	requireStatus(t, r, fasthttp.StatusOK)
	if body := string(r.RequestCtx.Response.Body()); !strings.Contains(body, `"role_id":null`) ||
		!strings.Contains(body, `"role_name":null`) {
		t.Fatalf("created default role body = %s", body)
	}
	r = create(adminID, `{"domain":"null.example.com","role_id":null}`)
	requireStatus(t, r, fasthttp.StatusOK)
	if body := string(r.RequestCtx.Response.Body()); !strings.Contains(body, `"role_id":null`) {
		t.Fatalf("created null role body = %s", body)
	}

	for _, tc := range []struct {
		body    string
		message string
	}{
		{`{"domain":"zero.example.com","role_id":0}`, f.app.i18n.T("ssoAccess.invalidRole")},
		{`{"domain":"negative.example.com","role_id":-1}`, f.app.i18n.T("ssoAccess.invalidRole")},
		{`{"domain":"missing.example.com","role_id":999999}`, f.app.i18n.T("ssoAccess.invalidRole")},
		{`{"domain":"admin.example.com","role_id":` + adminRole + `}`, f.app.i18n.T("ssoAccess.adminRoleNotAllowed")},
	} {
		r = create(adminID, tc.body)
		requireStatus(t, r, fasthttp.StatusBadRequest)
		if body := string(r.RequestCtx.Response.Body()); !strings.Contains(body, tc.message) {
			t.Fatalf("create %s body = %s", tc.body, body)
		}
	}

	r = updateWithID(`{"require_email_verified":false,"role_id":null}`)
	requireStatus(t, r, fasthttp.StatusOK)
	if body := string(r.RequestCtx.Response.Body()); !strings.Contains(body, `"role_id":null`) ||
		!strings.Contains(body, `"role_name":null`) || !strings.Contains(body, `"require_email_verified":false`) {
		t.Fatalf("cleared role body = %s", body)
	}
	r = updateWithID(`{"require_email_verified":true,"role_id":` + customRole + `}`)
	requireStatus(t, r, fasthttp.StatusOK)
	if body := string(r.RequestCtx.Response.Body()); !strings.Contains(body, `"role_id":`+customRole) ||
		!strings.Contains(body, `"role_name":"Support L2"`) {
		t.Fatalf("assigned role body = %s", body)
	}
	r = updateWithID(`{"require_email_verified":false}`)
	requireStatus(t, r, fasthttp.StatusOK)
	if body := string(r.RequestCtx.Response.Body()); !strings.Contains(body, `"role_id":`+customRole) ||
		!strings.Contains(body, `"role_name":"Support L2"`) {
		t.Fatalf("legacy update body = %s", body)
	}
	var storedRoleID int
	if err := f.db.Get(&storedRoleID, `SELECT role_id FROM sso_access_allowed_domains WHERE id = $1`, domainID); err != nil || storedRoleID != customRoleID {
		t.Fatalf("legacy update stored role_id = %d, %v; want %d", storedRoleID, err, customRoleID)
	}

	for _, tc := range []struct {
		body    string
		message string
	}{
		{`{"require_email_verified":true,"role_id":0}`, f.app.i18n.T("ssoAccess.invalidRole")},
		{`{"require_email_verified":true,"role_id":-1}`, f.app.i18n.T("ssoAccess.invalidRole")},
		{`{"require_email_verified":true,"role_id":999999}`, f.app.i18n.T("ssoAccess.invalidRole")},
		{`{"require_email_verified":true,"role_id":` + adminRole + `}`, f.app.i18n.T("ssoAccess.adminRoleNotAllowed")},
	} {
		r = updateWithID(tc.body)
		requireStatus(t, r, fasthttp.StatusBadRequest)
		if body := string(r.RequestCtx.Response.Body()); !strings.Contains(body, tc.message) {
			t.Fatalf("update %s body = %s", tc.body, body)
		}
	}

	if _, err := f.db.Exec(`INSERT INTO roles (name, description, permissions) VALUES ('SSO Domain Manager', '', ARRAY['users:manage'])`); err != nil {
		t.Fatal(err)
	}
	var elevatedRoleID int
	if err := f.db.Get(&elevatedRoleID, `INSERT INTO roles (name, description, permissions) VALUES ('Elevated Support', '', ARRAY['users:manage','contacts:delete']) RETURNING id`); err != nil {
		t.Fatal(err)
	}
	managerID := f.newUser(t, "agent", "domain-role-manager@example.com", true, "")
	f.db.MustExec(`INSERT INTO user_roles (user_id, role_id) SELECT $1, id FROM roles WHERE name = 'SSO Domain Manager'`, managerID)
	r = create(managerID, `{"domain":"forbidden.example.com","role_id":`+strconv.Itoa(elevatedRoleID)+`}`)
	requireStatus(t, r, fasthttp.StatusForbidden)
	if body := string(r.RequestCtx.Response.Body()); !strings.Contains(body, f.app.i18n.T("status.deniedPermission")) {
		t.Fatalf("forbidden role grant body = %s", body)
	}
}

func TestSSOAccessAllowedDomainsLegacyUpdateRolePermissions(t *testing.T) {
	f := newPortalAPIFixture(t, "sso_access_allowed_domains_legacy_update")
	adminID := setupSSOAccessAPI(t, f)

	var customRoleID int
	if err := f.db.Get(&customRoleID, `INSERT INTO roles (name, description, permissions) VALUES ('Support L2', '', ARRAY['contacts:delete']) RETURNING id`); err != nil {
		t.Fatal(err)
	}
	customRole := strconv.Itoa(customRoleID)

	r := f.request("POST", testAppBaseURL+"/api/v1/sso-access-allowed-domains", `{"domain":"support.example.com","role_id":`+customRole+`}`, nil, "")
	r.RequestCtx.SetUserValue("user", amodels.User{ID: adminID})
	if err := handleCreateSSOAccessAllowedDomain(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)
	var domainID int
	if err := f.db.Get(&domainID, `SELECT id FROM sso_access_allowed_domains WHERE domain = 'support.example.com'`); err != nil {
		t.Fatal(err)
	}

	if _, err := f.db.Exec(`INSERT INTO roles (name, description, permissions) VALUES ('SSO Domain Manager', '', ARRAY['users:manage','contacts:delete'])`); err != nil {
		t.Fatal(err)
	}
	managerID := f.newUser(t, "agent", "legacy-domain-manager@example.com", true, "")
	f.db.MustExec(`INSERT INTO user_roles (user_id, role_id) SELECT $1, id FROM roles WHERE name = 'SSO Domain Manager'`, managerID)

	var agentManagerRoleID int
	if err := f.db.Get(&agentManagerRoleID, `
		INSERT INTO roles (name, description, permissions)
		SELECT 'SSO Agent Manager', '', array_append(permissions, 'users:manage')
		FROM roles WHERE name = 'Agent'
		RETURNING id
	`); err != nil {
		t.Fatal(err)
	}
	agentManagerID := f.newUser(t, "agent", "legacy-agent-manager@example.com", true, "")
	f.db.MustExec(`INSERT INTO user_roles (user_id, role_id) VALUES ($1, $2)`, agentManagerID, agentManagerRoleID)

	update := func(actorID, id int, body string) *fastglue.Request {
		r := f.request("PUT", testAppBaseURL+"/api/v1/sso-access-allowed-domains/"+strconv.Itoa(id), body, nil, "")
		r.RequestCtx.SetUserValue("id", strconv.Itoa(id))
		r.RequestCtx.SetUserValue("user", amodels.User{ID: actorID})
		if err := handleUpdateSSOAccessAllowedDomain(r); err != nil {
			t.Fatal(err)
		}
		return r
	}

	r = update(managerID, domainID, `{"require_email_verified":false}`)
	requireStatus(t, r, fasthttp.StatusOK)
	if body := string(r.RequestCtx.Response.Body()); !strings.Contains(body, `"role_id":`+customRole) ||
		!strings.Contains(body, `"require_email_verified":false`) {
		t.Fatalf("in-scope legacy update body = %s", body)
	}

	r = update(agentManagerID, domainID, `{"require_email_verified":true}`)
	requireStatus(t, r, fasthttp.StatusForbidden)
	var requireVerified bool
	if err := f.db.Get(&requireVerified, `SELECT require_email_verified FROM sso_access_allowed_domains WHERE id = $1`, domainID); err != nil || requireVerified {
		t.Fatalf("forbidden legacy update changed require_email_verified = %v, %v; want false", requireVerified, err)
	}

	r = update(agentManagerID, domainID, `{"require_email_verified":true,"role_id":`+customRole+`}`)
	requireStatus(t, r, fasthttp.StatusForbidden)

	r = update(adminID, 999999, `{"require_email_verified":true}`)
	requireStatus(t, r, fasthttp.StatusNotFound)
	if body := string(r.RequestCtx.Response.Body()); !strings.Contains(body, f.app.i18n.T("ssoAccess.domainNotFound")) {
		t.Fatalf("missing domain legacy update body = %s", body)
	}

	r = f.request("POST", testAppBaseURL+"/api/v1/sso-access-allowed-domains", `{"domain":"default.example.com"}`, nil, "")
	r.RequestCtx.SetUserValue("user", amodels.User{ID: adminID})
	if err := handleCreateSSOAccessAllowedDomain(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)
	var defaultDomainID int
	if err := f.db.Get(&defaultDomainID, `SELECT id FROM sso_access_allowed_domains WHERE domain = 'default.example.com'`); err != nil {
		t.Fatal(err)
	}

	r = update(managerID, defaultDomainID, `{"require_email_verified":false}`)
	requireStatus(t, r, fasthttp.StatusForbidden)

	r = update(managerID, defaultDomainID, `{"require_email_verified":true,"role_id":`+customRole+`}`)
	requireStatus(t, r, fasthttp.StatusOK)
	if body := string(r.RequestCtx.Response.Body()); !strings.Contains(body, `"role_id":`+customRole) ||
		!strings.Contains(body, `"role_name":"Support L2"`) {
		t.Fatalf("in-scope explicit role update body = %s", body)
	}
}

func TestSSOAccessAllowedDomainCreationRequiresAgentRoleGrant(t *testing.T) {
	f := newPortalAPIFixture(t, "sso_access_allowed_domains_permission")
	setupSSOAccessAPI(t, f)
	if _, err := f.db.Exec(`INSERT INTO roles (name, description, permissions) VALUES ('SSO Domain Manager', '', ARRAY['users:manage'])`); err != nil {
		t.Fatal(err)
	}
	managerID := f.newUser(t, "agent", "domain-manager@example.com", true, "")
	f.db.MustExec(`INSERT INTO user_roles (user_id, role_id) SELECT $1, id FROM roles WHERE name = 'SSO Domain Manager'`, managerID)

	r := f.request("POST", testAppBaseURL+"/api/v1/sso-access-allowed-domains", `{"domain":"other.example.com"}`, nil, "")
	r.RequestCtx.SetUserValue("user", amodels.User{ID: managerID})
	if err := handleCreateSSOAccessAllowedDomain(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusForbidden)
	var count int
	if err := f.db.Get(&count, `SELECT COUNT(*) FROM sso_access_allowed_domains`); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("denied actor created %d domains", count)
	}
	var domainID int
	if err := f.db.Get(&domainID, `INSERT INTO sso_access_allowed_domains (domain) VALUES ('agent.example.com') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	r = f.request("PUT", testAppBaseURL+"/api/v1/sso-access-allowed-domains/"+strconv.Itoa(domainID), `{"require_email_verified":false}`, nil, "")
	r.RequestCtx.SetUserValue("id", strconv.Itoa(domainID))
	r.RequestCtx.SetUserValue("user", amodels.User{ID: managerID})
	if err := handleUpdateSSOAccessAllowedDomain(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusForbidden)
}

func TestAgentOIDCLoginProvisionsAllowlistedVerifiedEmail(t *testing.T) {
	f := newPortalOIDCFixture(t, "agent_oidc_allowlist")
	f.db.MustExec(`UPDATE oidc SET require_approval = true WHERE id = 1`)
	var roleID int
	if err := f.db.Get(&roleID, `INSERT INTO roles (name, permissions) VALUES ('Support L2', ARRAY['conversations:read']) RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO sso_access_allowed_domains (domain, role_id) VALUES ('example.com', $1)`, roleID); err != nil {
		t.Fatal(err)
	}
	activities, err := activitylog.New(activitylog.Opts{DB: f.db, Lo: f.app.lo, I18n: f.app.i18n})
	if err != nil {
		t.Fatal(err)
	}
	f.app.activityLog = activities

	r := agentOIDCCallback(t, f, "allowlist-agent")
	if got := string(r.RequestCtx.Response.Header.Peek("Location")); !strings.HasSuffix(got, "/inboxes/all") {
		t.Fatalf("redirect = %q", got)
	}
	var agent struct {
		ID      int    `db:"id"`
		Type    string `db:"type"`
		Enabled bool   `db:"enabled"`
	}
	if err := f.db.Get(&agent, `
		SELECT id, type, enabled FROM users WHERE email = 'allowlisted-agent@example.com'
	`); err != nil {
		t.Fatal(err)
	}
	if agent.Type != umodels.UserTypeAgent || !agent.Enabled {
		t.Fatalf("provisioned agent = %+v", agent)
	}
	var roles []string
	if err := f.db.Select(&roles, `
		SELECT r.name FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = $1
	`, agent.ID); err != nil {
		t.Fatal(err)
	}
	if len(roles) != 1 || roles[0] != "Support L2" {
		t.Fatalf("provisioned agent roles = %v", roles)
	}
	var request struct {
		Status        string `db:"status"`
		Decision      string `db:"decision"`
		DecidedByNull bool   `db:"decided_by_null"`
		CreatedUserID int    `db:"created_user_id"`
	}
	if err := f.db.Get(&request, `
		SELECT status, decision, decided_by IS NULL AS decided_by_null, created_user_id
		FROM sso_access_requests WHERE email = 'allowlisted-agent@example.com'
	`); err != nil {
		t.Fatal(err)
	}
	if request.Status != umodels.SSOAccessStatusApproved || request.Decision != umodels.SSOAccessDecisionAgent ||
		!request.DecidedByNull || request.CreatedUserID != agent.ID {
		t.Fatalf("provisioned request = %+v", request)
	}
	expectNoEmail(t, f.emailMessages)
}

func TestAgentOIDCAllowlistRequiresVerifiedEmail(t *testing.T) {
	f := newPortalOIDCFixture(t, "agent_oidc_allowlist_unverified")
	f.db.MustExec(`UPDATE oidc SET require_approval = true WHERE id = 1`)
	f.db.MustExec(`INSERT INTO sso_access_allowed_domains (domain) VALUES ('example.com')`)
	f.db.MustExec(`UPDATE oidc SET verify_email = false WHERE id = 1`)

	r := agentOIDCCallback(t, f, "allowlist-unverified")
	if got := loginRedirectError(t, r); got != oidcErrPendingApproval {
		t.Fatalf("redirect error = %q, want %s", got, oidcErrPendingApproval)
	}
	var userCount int
	if err := f.db.Get(&userCount, `SELECT COUNT(*) FROM users WHERE email = 'allowlisted-unverified@example.com'`); err != nil {
		t.Fatal(err)
	}
	if userCount != 0 {
		t.Fatalf("unverified allowlisted email created %d users", userCount)
	}
	var status string
	if err := f.db.Get(&status, `SELECT status FROM sso_access_requests WHERE email = 'allowlisted-unverified@example.com'`); err != nil {
		t.Fatal(err)
	}
	if status != umodels.SSOAccessStatusPending {
		t.Fatalf("request status = %q, want pending", status)
	}
	var verified bool
	if err := f.db.Get(&verified, `SELECT email_verified FROM sso_access_requests WHERE email = 'allowlisted-unverified@example.com'`); err != nil || verified {
		t.Fatalf("pending request email_verified = %v, %v; want false", verified, err)
	}
}

func TestAgentOIDCAllowlistProvisionsUnverifiedEmail(t *testing.T) {
	f := newPortalOIDCFixture(t, "agent_oidc_allowlist_unverified_auto")
	f.db.MustExec(`UPDATE oidc SET require_approval = true WHERE id = 1`)
	f.db.MustExec(`INSERT INTO sso_access_allowed_domains (domain, require_email_verified) VALUES ('example.com', false)`)
	// Reproduce a provider initialized with verification before the admin disables it.
	provider := f.provider
	provider.VerifyEmail = true
	if err := f.app.auth.Reload(authpkg.Config{Providers: []authpkg.Provider{provider}}); err != nil {
		t.Fatal(err)
	}
	f.db.MustExec(`UPDATE oidc SET verify_email = false, client_id = 'portal-test' WHERE id = 1`)
	if err := reloadAuth(f.app); err != nil {
		t.Fatal(err)
	}
	activities, err := activitylog.New(activitylog.Opts{DB: f.db, Lo: f.app.lo, I18n: f.app.i18n})
	if err != nil {
		t.Fatal(err)
	}
	f.app.activityLog = activities

	r := agentOIDCCallback(t, f, "allowlist-unverified")
	if got := string(r.RequestCtx.Response.Header.Peek("Location")); !strings.HasSuffix(got, "/inboxes/all") {
		t.Fatalf("redirect = %q", got)
	}
	var agent struct {
		ID      int    `db:"id"`
		Type    string `db:"type"`
		Enabled bool   `db:"enabled"`
	}
	if err := f.db.Get(&agent, `SELECT id, type, enabled FROM users WHERE email = 'allowlisted-unverified@example.com'`); err != nil {
		t.Fatal(err)
	}
	if agent.Type != umodels.UserTypeAgent || !agent.Enabled {
		t.Fatalf("provisioned agent = %+v", agent)
	}
	var request struct {
		Status        string `db:"status"`
		Decision      string `db:"decision"`
		EmailVerified bool   `db:"email_verified"`
		DecidedByNull bool   `db:"decided_by_null"`
		CreatedUserID int    `db:"created_user_id"`
	}
	if err := f.db.Get(&request, `
		SELECT status, decision, email_verified, decided_by IS NULL AS decided_by_null, created_user_id
		FROM sso_access_requests WHERE email = 'allowlisted-unverified@example.com'
	`); err != nil {
		t.Fatal(err)
	}
	if request.Status != umodels.SSOAccessStatusApproved || request.Decision != umodels.SSOAccessDecisionAgent ||
		request.EmailVerified || !request.DecidedByNull || request.CreatedUserID != agent.ID {
		t.Fatalf("provisioned request = %+v", request)
	}
	expectNoEmail(t, f.emailMessages)
}

func TestAgentOIDCAllowlistDoesNotMatchSubdomains(t *testing.T) {
	f := newPortalOIDCFixture(t, "agent_oidc_allowlist_subdomain")
	f.db.MustExec(`UPDATE oidc SET require_approval = true WHERE id = 1`)
	f.db.MustExec(`INSERT INTO sso_access_allowed_domains (domain) VALUES ('example.com')`)

	r := agentOIDCCallback(t, f, "allowlist-sub")
	if got := loginRedirectError(t, r); got != oidcErrPendingApproval {
		t.Fatalf("redirect error = %q, want %s", got, oidcErrPendingApproval)
	}
	var userCount int
	if err := f.db.Get(&userCount, `SELECT COUNT(*) FROM users WHERE email = 'allowlisted-sub@sub.example.com'`); err != nil {
		t.Fatal(err)
	}
	if userCount != 0 {
		t.Fatalf("subdomain created %d users", userCount)
	}
	var status string
	if err := f.db.Get(&status, `SELECT status FROM sso_access_requests WHERE email = 'allowlisted-sub@sub.example.com'`); err != nil {
		t.Fatal(err)
	}
	if status != umodels.SSOAccessStatusPending {
		t.Fatalf("request status = %q, want pending", status)
	}
}

func TestAgentOIDCAllowlistRespectsExistingAccounts(t *testing.T) {
	f := newPortalOIDCFixture(t, "agent_oidc_allowlist_existing")
	f.db.MustExec(`UPDATE oidc SET require_approval = true WHERE id = 1`)
	f.db.MustExec(`INSERT INTO sso_access_allowed_domains (domain) VALUES ('example.com')`)
	f.db.MustExec(`INSERT INTO users (type, email, first_name) VALUES ('contact', 'allowlisted-contact@example.com', 'Contact')`)
	f.db.MustExec(`INSERT INTO users (type, email, first_name, enabled) VALUES ('agent', 'allowlisted-disabled@example.com', 'Disabled', false)`)

	for _, tc := range []struct {
		code    string
		wantErr string
	}{
		{"allowlist-contact", oidcErrRoleMismatch},
		{"allowlist-disabled", oidcErrAccountDisabled},
	} {
		t.Run(tc.code, func(t *testing.T) {
			r := agentOIDCCallback(t, f, tc.code)
			if got := loginRedirectError(t, r); got != tc.wantErr {
				t.Fatalf("redirect error = %q, want %s", got, tc.wantErr)
			}
			var count int
			if err := f.db.Get(&count, `SELECT COUNT(*) FROM sso_access_requests`); err != nil {
				t.Fatal(err)
			}
			if count != 0 {
				t.Fatalf("existing account created %d requests", count)
			}
		})
	}
}

func TestPortalOIDCLoginProvisionsAllowlistedContact(t *testing.T) {
	f := newPortalOIDCFixture(t, "portal_oidc_allowlist")
	f.db.MustExec(`UPDATE oidc SET require_approval = true WHERE id = 1`)
	f.db.MustExec(`INSERT INTO sso_access_allowed_domains (domain) VALUES ('example.com')`)

	r := f.callback(t, "allowlist-contact", "")
	location, err := url.Parse(string(r.RequestCtx.Response.Header.Peek("Location")))
	if err != nil {
		t.Fatal(err)
	}
	if location.Path != "/portal" {
		t.Fatalf("redirect = %q", location)
	}
	var contact struct {
		ID      int    `db:"id"`
		Type    string `db:"type"`
		Enabled bool   `db:"enabled"`
	}
	if err := f.db.Get(&contact, `
		SELECT id, type, enabled FROM users WHERE email = 'allowlisted-contact@example.com'
	`); err != nil {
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
		FROM sso_access_requests WHERE email = 'allowlisted-contact@example.com'
	`); err != nil {
		t.Fatal(err)
	}
	if request.Status != umodels.SSOAccessStatusApproved || request.Decision != umodels.SSOAccessDecisionContact ||
		!request.DecidedByNull || request.CreatedUserID != contact.ID {
		t.Fatalf("provisioned request = %+v", request)
	}
	expectNoEmail(t, f.emailMessages)
}

func TestPortalOIDCAllowlistRequiresVerifiedEmail(t *testing.T) {
	f := newPortalOIDCFixture(t, "portal_oidc_allowlist_unverified")
	f.db.MustExec(`UPDATE oidc SET require_approval = true WHERE id = 1`)
	f.db.MustExec(`INSERT INTO sso_access_allowed_domains (domain) VALUES ('example.com')`)
	f.db.MustExec(`UPDATE oidc SET verify_email = false WHERE id = 1`)

	r := f.callback(t, "allowlist-unverified", "")
	if got := string(r.RequestCtx.Response.Header.Peek("Location")); !strings.HasSuffix(got, "/portal/login?error=oidc_pending_approval") {
		t.Fatalf("redirect = %q", got)
	}
	var userCount int
	if err := f.db.Get(&userCount, `SELECT COUNT(*) FROM users WHERE email = 'allowlisted-unverified@example.com'`); err != nil {
		t.Fatal(err)
	}
	if userCount != 0 {
		t.Fatalf("unverified allowlisted email created %d contacts", userCount)
	}
	var status string
	if err := f.db.Get(&status, `SELECT status FROM sso_access_requests WHERE email = 'allowlisted-unverified@example.com'`); err != nil {
		t.Fatal(err)
	}
	if status != umodels.SSOAccessStatusPending {
		t.Fatalf("request status = %q, want pending", status)
	}
	var verified bool
	if err := f.db.Get(&verified, `SELECT email_verified FROM sso_access_requests WHERE email = 'allowlisted-unverified@example.com'`); err != nil || verified {
		t.Fatalf("pending request email_verified = %v, %v; want false", verified, err)
	}
}

func TestPortalOIDCAllowlistProvisionsUnverifiedEmail(t *testing.T) {
	f := newPortalOIDCFixture(t, "portal_oidc_allowlist_unverified_auto")
	f.db.MustExec(`UPDATE oidc SET require_approval = true WHERE id = 1`)
	f.db.MustExec(`INSERT INTO sso_access_allowed_domains (domain, require_email_verified) VALUES ('example.com', false)`)
	// Reproduce a provider initialized with verification before the admin disables it.
	provider := f.provider
	provider.VerifyEmail = true
	if err := f.app.auth.Reload(authpkg.Config{Providers: []authpkg.Provider{provider}}); err != nil {
		t.Fatal(err)
	}
	f.db.MustExec(`UPDATE oidc SET verify_email = false, client_id = 'portal-test' WHERE id = 1`)
	if err := reloadAuth(f.app); err != nil {
		t.Fatal(err)
	}

	r := f.callback(t, "allowlist-unverified", "")
	if got := string(r.RequestCtx.Response.Header.Peek("Location")); !strings.HasSuffix(got, "/portal") {
		t.Fatalf("redirect = %q, want /portal", got)
	}
	var contact struct {
		ID      int    `db:"id"`
		Type    string `db:"type"`
		Enabled bool   `db:"enabled"`
	}
	if err := f.db.Get(&contact, `SELECT id, type, enabled FROM users WHERE email = 'allowlisted-unverified@example.com'`); err != nil {
		t.Fatal(err)
	}
	if contact.Type != umodels.UserTypeContact || !contact.Enabled {
		t.Fatalf("provisioned contact = %+v", contact)
	}
	var request struct {
		Status        string `db:"status"`
		Decision      string `db:"decision"`
		EmailVerified bool   `db:"email_verified"`
		DecidedByNull bool   `db:"decided_by_null"`
		CreatedUserID int    `db:"created_user_id"`
	}
	if err := f.db.Get(&request, `
		SELECT status, decision, email_verified, decided_by IS NULL AS decided_by_null, created_user_id
		FROM sso_access_requests WHERE email = 'allowlisted-unverified@example.com'
	`); err != nil {
		t.Fatal(err)
	}
	if request.Status != umodels.SSOAccessStatusApproved || request.Decision != umodels.SSOAccessDecisionContact ||
		request.EmailVerified || !request.DecidedByNull || request.CreatedUserID != contact.ID {
		t.Fatalf("provisioned request = %+v", request)
	}
	expectNoEmail(t, f.emailMessages)
}

func TestPortalOIDCAllowlistRespectsExistingAgentAndRemovedDomain(t *testing.T) {
	f := newPortalOIDCFixture(t, "portal_oidc_allowlist_existing")
	f.db.MustExec(`UPDATE oidc SET require_approval = true WHERE id = 1`)
	var domainID int
	if err := f.db.Get(&domainID, `INSERT INTO sso_access_allowed_domains (domain) VALUES ('example.com') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	f.db.MustExec(`INSERT INTO users (type, email, first_name) VALUES ('agent', 'allowlisted-agent@example.com', 'Agent')`)

	r := f.callback(t, "allowlist-agent", "")
	if got := string(r.RequestCtx.Response.Header.Peek("Location")); !strings.HasSuffix(got, "/portal/login?error=agent_email") {
		t.Fatalf("existing agent redirect = %q", got)
	}
	var contactCount int
	if err := f.db.Get(&contactCount, `SELECT COUNT(*) FROM users WHERE email = 'allowlisted-agent@example.com' AND type = 'contact'`); err != nil {
		t.Fatal(err)
	}
	if contactCount != 0 {
		t.Fatalf("existing agent email created %d contacts", contactCount)
	}

	if err := f.app.user.DeleteSSOAllowedDomain(domainID); err != nil {
		t.Fatal(err)
	}
	r = f.callback(t, "allowlist-contact", "")
	if got := string(r.RequestCtx.Response.Header.Peek("Location")); !strings.HasSuffix(got, "/portal/login?error=oidc_pending_approval") {
		t.Fatalf("removed domain redirect = %q", got)
	}
	var status string
	if err := f.db.Get(&status, `SELECT status FROM sso_access_requests WHERE email = 'allowlisted-contact@example.com'`); err != nil {
		t.Fatal(err)
	}
	if status != umodels.SSOAccessStatusPending {
		t.Fatalf("request status = %q, want pending", status)
	}
}
