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

func TestPortalOIDCAllowsUnverifiedWhenProviderAllows(t *testing.T) {
	f := newPortalOIDCFixture(t, "portal_oidc_unverified_allowed")
	f.db.MustExec(`UPDATE oidc SET verify_email = false WHERE id = 1`)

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
