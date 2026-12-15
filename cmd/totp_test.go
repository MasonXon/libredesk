package main

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/valyala/fasthttp"
	"golang.org/x/crypto/bcrypt"
)

const testTOTPSecret = "JBSWY3DPEHPK3PXP"

func (f portalAPIFixture) enableTOTP(t *testing.T, userID int) {
	t.Helper()
	if _, err := f.db.Exec(`UPDATE users SET totp_secret = $1, totp_enabled = true WHERE id = $2`, testTOTPSecret, userID); err != nil {
		t.Fatal(err)
	}
}

func currentTOTPCode(t *testing.T) string {
	t.Helper()
	code, err := totp.GenerateCode(testTOTPSecret, time.Now())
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
		`{"password":"Aa1!aaaaaa","password_confirmation":"Aa1!aaaaaa","totp_code":"`+currentTOTPCode(t)+`"}`, cookies, "csrf")
	if err := handler(r); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, r, fasthttp.StatusOK)
}
