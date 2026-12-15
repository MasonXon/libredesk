package main

import (
	"encoding/base64"
	"testing"

	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
	"golang.org/x/crypto/bcrypt"
)

func TestAgentAccountPassword(t *testing.T) {
	f := newPortalAPIFixture(t, "agent_account_password")
	oldPassword := "Aa1!" + "oldpass99"
	hash, err := bcrypt.GenerateFromPassword([]byte(oldPassword), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	agentID := f.newUser(t, "agent", "agent@example.com", true, string(hash))
	cookie := f.session(t, agentID, "agent")
	secondCookie := f.session(t, agentID, "agent")
	const newPassword = "Aa1!" + "newpass99"

	post := func(body string) *fastglue.Request {
		t.Helper()
		r := f.request("POST", testAppBaseURL+"/api/v1/agents/me/password", body, map[string]string{"libredesk_session": cookie}, "csrf")
		if err := auth(handleAgentAccountPassword)(r); err != nil {
			t.Fatal(err)
		}
		return r
	}

	requireStatus(t, post(`{"current_password":"wrong","password":"`+newPassword+`","password_confirmation":"`+newPassword+`"}`), fasthttp.StatusBadRequest)
	requireStatus(t, post(`{"current_password":"`+oldPassword+`","password":"`+newPassword+`","password_confirmation":"different"}`), fasthttp.StatusBadRequest)
	requireStatus(t, post(`{"current_password":"`+oldPassword+`","password":"short","password_confirmation":"short"}`), fasthttp.StatusBadRequest)

	success := post(`{"current_password":"` + oldPassword + `","password":"` + newPassword + `","password_confirmation":"` + newPassword + `"}`)
	requireStatus(t, success, fasthttp.StatusOK)
	if _, err := f.app.user.VerifyPassword("agent@example.com", []byte(newPassword)); err != nil {
		t.Fatalf("new password does not verify: %v", err)
	}
	var passwordSet bool
	if err := f.db.Get(&passwordSet, `SELECT "password_set" FROM users WHERE id = $1`, agentID); err != nil {
		t.Fatal(err)
	}
	if !passwordSet {
		t.Fatal("password_set was not set after password change")
	}
	refreshed := responseCookie(t, success, "libredesk_session")
	if _, err := f.app.auth.ValidateSession(f.request("GET", testAppBaseURL+"/", "", map[string]string{"libredesk_session": refreshed}, "")); err != nil {
		t.Fatalf("refreshed session is invalid: %v", err)
	}
	if _, err := f.app.auth.ValidateSession(f.request("GET", testAppBaseURL+"/", "", map[string]string{"libredesk_session": secondCookie}, "")); err == nil {
		t.Fatal("pre-change session is still valid after password change")
	}
}

func TestAgentAccountPasswordFirstSetupWithoutCurrentPassword(t *testing.T) {
	f := newPortalAPIFixture(t, "agent_account_password_first")
	initialPassword := "Aa1!" + "oldpass99"
	hash, err := bcrypt.GenerateFromPassword([]byte(initialPassword), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	agentID := f.newUser(t, "agent", "oidc@example.com", true, string(hash))
	if _, err := f.db.Exec(`UPDATE users SET password_set = false WHERE id = $1`, agentID); err != nil {
		t.Fatal(err)
	}
	var initialHash string
	if err := f.db.Get(&initialHash, `SELECT "password" FROM users WHERE id = $1`, agentID); err != nil {
		t.Fatal(err)
	}
	if initialHash == "" {
		t.Fatal("fixture agent must have a non-empty password")
	}
	cookie := f.session(t, agentID, "agent")
	const newPassword = "Aa1!" + "newpass99"

	r := f.request("POST", testAppBaseURL+"/api/v1/agents/me/password",
		`{"current_password":"","password":"`+newPassword+`","password_confirmation":"`+newPassword+`"}`,
		map[string]string{"libredesk_session": cookie}, "csrf")
	if err := auth(handleAgentAccountPassword)(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)
	if _, err := f.app.user.VerifyPassword("oidc@example.com", []byte(newPassword)); err != nil {
		t.Fatalf("first password setup does not verify: %v", err)
	}
	var passwordSet bool
	if err := f.db.Get(&passwordSet, `SELECT "password_set" FROM users WHERE id = $1`, agentID); err != nil {
		t.Fatal(err)
	}
	if !passwordSet {
		t.Fatal("password_set was not set after first password setup")
	}
}

func TestAgentAccountEmail(t *testing.T) {
	f := newPortalAPIFixture(t, "agent_account_email")
	currentPassword := "Aa1!" + "oldpass99"
	hash, err := bcrypt.GenerateFromPassword([]byte(currentPassword), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	agentID := f.newUser(t, "agent", "agent@example.com", true, string(hash))
	f.newUser(t, "agent", "taken@example.com", true, "")
	f.newUser(t, "contact", "contact@example.com", true, "")
	cookie := f.session(t, agentID, "agent")

	codeRequest := func(email string) *fastglue.Request {
		t.Helper()
		r := f.request("POST", testAppBaseURL+"/api/v1/agents/me/email/code",
			`{"email":"`+email+`"}`, map[string]string{"libredesk_session": cookie}, "csrf")
		if err := auth(handleAgentAccountEmailCode)(r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	requireStatus(t, codeRequest("not-an-email"), fasthttp.StatusBadRequest)
	requireStatus(t, codeRequest("taken@example.com"), fasthttp.StatusBadRequest)
	requireStatus(t, codeRequest("contact@example.com"), fasthttp.StatusBadRequest)

	changeRequest := func(email, code, current string) *fastglue.Request {
		t.Helper()
		r := f.request("POST", testAppBaseURL+"/api/v1/agents/me/email",
			`{"email":"`+email+`","code":"`+code+`","current_password":"`+current+`"}`,
			map[string]string{"libredesk_session": cookie}, "csrf")
		if err := auth(handleAgentAccountEmail)(r); err != nil {
			t.Fatal(err)
		}
		return r
	}

	if err := f.app.redis.Set(t.Context(), portalOTPKey(portalOTPPrefix, portalOTPPurposeChangeEmail, agentID, "new@example.com"), `{"code":"654321"}`, portalOTPTTL).Err(); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, changeRequest("new@example.com", "654321", "wrong"), fasthttp.StatusBadRequest)
	requireStatus(t, changeRequest("new@example.com", "123456", currentPassword), fasthttp.StatusBadRequest)

	success := changeRequest("new@example.com", "654321", currentPassword)
	requireStatus(t, success, fasthttp.StatusOK)
	var email string
	if err := f.db.Get(&email, `SELECT email FROM users WHERE id = $1`, agentID); err != nil {
		t.Fatal(err)
	}
	if email != "new@example.com" {
		t.Fatalf("stored email = %q", email)
	}
	cached, err := f.app.user.GetAgentCachedOrLoad(agentID)
	if err != nil {
		t.Fatal(err)
	}
	if cached.Email.String != "new@example.com" {
		t.Fatalf("cached email = %q", cached.Email.String)
	}

	oidcPassword := "Aa1!" + "newpass99"
	oidcHash, err := bcrypt.GenerateFromPassword([]byte(oidcPassword), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	passwordlessID := f.newUser(t, "agent", "passwordless@example.com", true, string(oidcHash))
	if _, err := f.db.Exec(`UPDATE users SET password_set = false WHERE id = $1`, passwordlessID); err != nil {
		t.Fatal(err)
	}
	passwordlessCookie := f.session(t, passwordlessID, "agent")
	if err := f.app.redis.Set(t.Context(), portalOTPKey(portalOTPPrefix, portalOTPPurposeChangeEmail, passwordlessID, "passwordless-new@example.com"), `{"code":"654321"}`, portalOTPTTL).Err(); err != nil {
		t.Fatal(err)
	}
	passwordless := f.request("POST", testAppBaseURL+"/api/v1/agents/me/email",
		`{"email":"passwordless-new@example.com","code":"654321","current_password":""}`,
		map[string]string{"libredesk_session": passwordlessCookie}, "csrf")
	if err := auth(handleAgentAccountEmail)(passwordless); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, passwordless, fasthttp.StatusOK)
	if err := f.db.Get(&email, `SELECT email FROM users WHERE id = $1`, passwordlessID); err != nil {
		t.Fatal(err)
	}
	if email != "passwordless-new@example.com" {
		t.Fatalf("stored email = %q", email)
	}
}

func TestAgentAccountRejectsAPIKey(t *testing.T) {
	f := newPortalAPIFixture(t, "agent_account_api_key")
	agentID := f.newUser(t, "agent", "agent@example.com", true, "")
	key, secret, err := f.app.user.GenerateAPIKey(agentID)
	if err != nil {
		t.Fatal(err)
	}

	handlers := []struct {
		name string
		path string
		h    fastglue.FastRequestHandler
	}{
		{"email code", "/api/v1/agents/me/email/code", handleAgentAccountEmailCode},
		{"email", "/api/v1/agents/me/email", handleAgentAccountEmail},
		{"password", "/api/v1/agents/me/password", handleAgentAccountPassword},
	}
	for _, tc := range handlers {
		t.Run(tc.name, func(t *testing.T) {
			r := f.request("POST", testAppBaseURL+tc.path, `{}`, nil, "")
			r.RequestCtx.Request.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(key+":"+secret)))
			if err := auth(tc.h)(r); err != nil {
				t.Fatal(err)
			}
			requireStatus(t, r, fasthttp.StatusForbidden)
		})
	}
}
