package main

import (
	"bytes"
	"testing"

	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/valyala/fasthttp"
)

func TestPortalEmailCodeRejectsAgentWithoutTOTP(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_email_code_agent_no_totp")
	const email = "agent-no-totp@example.com"
	f.newUser(t, umodels.UserTypeAgent, email, true, "")

	if portalShouldSendLoginCode(f.app, email) {
		t.Fatal("agent without TOTP would receive a login code")
	}
	send := f.request("POST", testAppBaseURL+"/api/v1/portal/login/code", `{"email":"agent-no-totp@example.com"}`, nil, "csrf")
	if err := portalAPIHandler(handlePortalLoginCode)(send); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, send, fasthttp.StatusForbidden)
	if !bytes.Contains(send.RequestCtx.Response.Body(), []byte(f.app.i18n.T("portal.emailCodeRequiresTwoFactor"))) {
		t.Fatalf("unexpected send response: %s", send.RequestCtx.Response.Body())
	}
	if f.mr.Exists(portalOTPPrefix + email) {
		t.Fatal("agent without TOTP received an OTP")
	}

	if err := f.app.redis.Set(t.Context(), portalOTPPrefix+email, `{"code":"123456"}`, portalOTPTTL).Err(); err != nil {
		t.Fatal(err)
	}
	verify := f.request("POST", testAppBaseURL+"/api/v1/portal/login/verify", `{"email":"agent-no-totp@example.com","code":"123456"}`, nil, "csrf")
	if err := portalAPIHandler(handlePortalLoginVerify)(verify); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, verify, fasthttp.StatusForbidden)
	if !bytes.Contains(verify.RequestCtx.Response.Body(), []byte(f.app.i18n.T("portal.emailCodeRequiresTwoFactor"))) {
		t.Fatalf("unexpected verify response: %s", verify.RequestCtx.Response.Body())
	}
	if len(verify.RequestCtx.Response.Header.PeekCookie("libredesk_session")) > 0 {
		t.Fatal("agent without TOTP received a session cookie")
	}
}

func TestPortalEmailCodeRejectsAmbiguousAgentAndContactEmail(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_email_code_ambiguous")
	const email = "shared@example.com"
	agentID := f.newUser(t, umodels.UserTypeAgent, email, true, "")
	contactID := f.newUser(t, umodels.UserTypeContact, email, true, "")
	f.enableTOTP(t, agentID)
	f.enableTOTP(t, contactID)

	if portalShouldSendLoginCode(f.app, email) {
		t.Fatal("ambiguous agent/contact email would receive a login code")
	}
	send := f.request("POST", testAppBaseURL+"/api/v1/portal/login/code", `{"email":"shared@example.com"}`, nil, "csrf")
	if err := portalAPIHandler(handlePortalLoginCode)(send); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, send, fasthttp.StatusForbidden)
	if !bytes.Contains(send.RequestCtx.Response.Body(), []byte(f.app.i18n.T("portal.emailCodeRequiresTwoFactor"))) {
		t.Fatalf("unexpected send response: %s", send.RequestCtx.Response.Body())
	}
	if f.mr.Exists(portalOTPPrefix + email) {
		t.Fatal("ambiguous email received an OTP")
	}

	if err := f.app.redis.Set(t.Context(), portalOTPPrefix+email, `{"code":"123456"}`, portalOTPTTL).Err(); err != nil {
		t.Fatal(err)
	}
	verify := f.request("POST", testAppBaseURL+"/api/v1/portal/login/verify", `{"email":"shared@example.com","code":"123456"}`, nil, "csrf")
	if err := portalAPIHandler(handlePortalLoginVerify)(verify); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, verify, fasthttp.StatusForbidden)
	if !bytes.Contains(verify.RequestCtx.Response.Body(), []byte(f.app.i18n.T("portal.emailCodeRequiresTwoFactor"))) {
		t.Fatalf("unexpected verify response: %s", verify.RequestCtx.Response.Body())
	}
	if len(verify.RequestCtx.Response.Header.PeekCookie("libredesk_session")) > 0 {
		t.Fatal("ambiguous email received a session cookie")
	}
}

func TestPortalEmailCodeRejectsDisabledAgentWithEnabledContact(t *testing.T) {
	f := newPortalAPIFixture(t, "portal_email_code_disabled_agent_contact")
	const email = "shared-disabled-agent@example.com"
	f.newUser(t, umodels.UserTypeAgent, email, false, "")
	contactID := f.newUser(t, umodels.UserTypeContact, email, true, "")
	f.enableTOTP(t, contactID)

	if portalShouldSendLoginCode(f.app, email) {
		t.Fatal("email shared by disabled agent and enabled contact would receive a login code")
	}
	send := f.request("POST", testAppBaseURL+"/api/v1/portal/login/code", `{"email":"`+email+`"}`, nil, "csrf")
	if err := portalAPIHandler(handlePortalLoginCode)(send); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, send, fasthttp.StatusForbidden)
	if !bytes.Contains(send.RequestCtx.Response.Body(), []byte(f.app.i18n.T("portal.emailCodeRequiresTwoFactor"))) {
		t.Fatalf("unexpected send response: %s", send.RequestCtx.Response.Body())
	}
	if f.mr.Exists(portalOTPPrefix + email) {
		t.Fatal("email shared by disabled agent and enabled contact received an OTP")
	}

	if err := f.app.redis.Set(t.Context(), portalOTPPrefix+email, `{"code":"123456"}`, portalOTPTTL).Err(); err != nil {
		t.Fatal(err)
	}
	verify := f.request("POST", testAppBaseURL+"/api/v1/portal/login/verify", `{"email":"`+email+`","code":"123456"}`, nil, "csrf")
	if err := portalAPIHandler(handlePortalLoginVerify)(verify); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, verify, fasthttp.StatusForbidden)
	if !bytes.Contains(verify.RequestCtx.Response.Body(), []byte(f.app.i18n.T("portal.emailCodeRequiresTwoFactor"))) {
		t.Fatalf("unexpected verify response: %s", verify.RequestCtx.Response.Body())
	}
	if len(verify.RequestCtx.Response.Header.PeekCookie("libredesk_session")) > 0 {
		t.Fatal("email shared by disabled agent and enabled contact received a session cookie")
	}
}
