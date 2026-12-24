package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	amodels "github.com/abhinavxd/libredesk/internal/auth/models"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/stringutil"
	userpkg "github.com/abhinavxd/libredesk/internal/user"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
)

const (
	totpChallengeTTL         = 5 * time.Minute
	totpChallengeMaxAttempts = 5
	totpCodeReplayTTL        = 90 * time.Second
)

type totpChallenge struct {
	UserID int    `json:"user_id"`
	Type   string `json:"type"`
	Return string `json:"return,omitempty"`
}

type totpCodeRequest struct {
	Code string `json:"code"`
}

type login2FARequest struct {
	Challenge string `json:"challenge"`
	Code      string `json:"code"`
}

const (
	session2FAEnrollmentPending  = "2fa_enrollment_pending"
	session2FAEnrollmentDeadline = "2fa_enrollment_deadline"
	twoFactorSetupRequiredCode   = "two_factor_setup_required"
)

func force2FAScopeFrom(c *constants) umodels.Force2FAScope {
	return umodels.Force2FAScope{
		All:    c.Force2FAAll,
		Agents: c.Force2FAAgents,
		Admins: c.Force2FAAdmins,
	}
}

func force2FARequired(c *constants, u umodels.User) bool {
	return force2FAScopeFrom(c).Covers(u.Type, u.HasAdminRole())
}

func enrollmentDeadline(c *constants) int64 {
	if c.Force2FAGraceHours <= 0 || c.Force2FAEnforcedAt == 0 {
		return 0
	}
	return c.Force2FAEnforcedAt + int64(c.Force2FAGraceHours)*3600
}

func force2FAReminderHours(deadline, now int64) int {
	if deadline <= now {
		return 0
	}
	return int((deadline - now + 3599) / 3600)
}

// Redis sessions come back as strings even when the value was written as a bool or int.
func sessionBoolValue(value any) bool {
	switch v := value.(type) {
	case bool:
		return v
	case string:
		return v == "1" || v == "true"
	case []byte:
		return string(v) == "1" || string(v) == "true"
	case int64:
		return v != 0
	case int:
		return v != 0
	}
	return false
}

func sessionInt64Value(value any) (int64, bool) {
	switch v := value.(type) {
	case int64:
		return v, true
	case int:
		return int64(v), true
	case string:
		n, err := strconv.ParseInt(v, 10, 64)
		return n, err == nil
	case []byte:
		n, err := strconv.ParseInt(string(v), 10, 64)
		return n, err == nil
	}
	return 0, false
}

func is2FAPending(r *fastglue.Request) bool {
	app := r.Context.(*App)
	value, err := app.auth.GetSessionValue(r, session2FAEnrollmentPending)
	if err != nil {
		return false
	}
	return sessionBoolValue(value)
}

func stored2FAEnrollmentDeadline(r *fastglue.Request) (int64, bool) {
	app := r.Context.(*App)
	value, err := app.auth.GetSessionValue(r, session2FAEnrollmentDeadline)
	if err != nil {
		return 0, false
	}
	return sessionInt64Value(value)
}

func effective2FAEnrollmentDeadline(r *fastglue.Request, c *constants) int64 {
	if deadline, ok := stored2FAEnrollmentDeadline(r); ok && deadline > 0 {
		return deadline
	}
	return enrollmentDeadline(c)
}

func is2FAEnrollmentOverdueAt(c *constants, u umodels.User, deadline int64, now time.Time) bool {
	if !force2FARequired(c, u) || u.TOTPEnabled {
		return false
	}
	return deadline == 0 || now.Unix() >= deadline
}

func is2FAEnrollmentOverdue(r *fastglue.Request, c *constants, u umodels.User, now time.Time) bool {
	return is2FAEnrollmentOverdueAt(c, u, effective2FAEnrollmentDeadline(r, c), now)
}

func active2FAEnrollmentDeadline(r *fastglue.Request, c *constants, u umodels.User) int64 {
	if !force2FARequired(c, u) || u.TOTPEnabled {
		return 0
	}
	deadline := effective2FAEnrollmentDeadline(r, c)
	if deadline <= time.Now().Unix() {
		return 0
	}
	return deadline
}

func force2FAEnrollmentBlocked(r *fastglue.Request, c *constants, u umodels.User) bool {
	if !force2FARequired(c, u) || u.TOTPEnabled {
		return false
	}
	return is2FAPending(r) || is2FAEnrollmentOverdue(r, c, u, time.Now())
}

func twoFactorSetupRequiredError(app *App) error {
	return envelope.NewError(envelope.PermissionError, app.i18n.T("account.twoFactorSetupRequired"), map[string]string{
		"code": twoFactorSetupRequiredCode,
	})
}

func allow2FAEnrollmentPath(method, path string) bool {
	get := method == http.MethodGet || method == http.MethodHead
	switch path {
	case "/api/v1/agents/me",
		"/api/v1/portal/session",
		"/api/v1/portal/me",
		"/api/v1/config",
		"/api/v1/lang",
		"/account/profile",
		"/portal/account/profile":
		return get
	case "/api/v1/auth/logout", "/portal/logout":
		return method == http.MethodPost
	}
	if get && strings.HasPrefix(path, "/api/v1/lang/") {
		return true
	}
	return method == http.MethodPost &&
		(strings.HasPrefix(path, "/api/v1/agents/me/2fa/") ||
			strings.HasPrefix(path, "/api/v1/portal/account/2fa/"))
}

func write2FAEnrollmentDeadline(app *App, r *fastglue.Request, deadline int64) error {
	_, err := setSessionValues(app, r, map[string]any{session2FAEnrollmentDeadline: deadline})
	return err
}

func write2FAEnrollmentPending(app *App, r *fastglue.Request, deadline int64) error {
	_, err := setSessionValues(app, r, map[string]any{
		session2FAEnrollmentPending:  true,
		session2FAEnrollmentDeadline: deadline,
	})
	return err
}

func clear2FAEnrollmentPending(app *App, r *fastglue.Request) error {
	_, err := setSessionValues(app, r, map[string]any{
		session2FAEnrollmentPending:  false,
		session2FAEnrollmentDeadline: int64(0),
	})
	return err
}

func setSessionValues(app *App, r *fastglue.Request, values map[string]any) (string, error) {
	var sessionCookie fasthttp.Cookie
	sessionCookie.SetKey("libredesk_session")
	// SaveSession writes a new cookie, but SetSessionValues reads the request cookie.
	if r.RequestCtx.Response.Header.Cookie(&sessionCookie) {
		r.RequestCtx.Request.Header.SetCookie("libredesk_session", string(sessionCookie.Value()))
	}
	sid, err := app.auth.SetSessionValues(r, values)
	if err != nil {
		return "", err
	}
	if sid != "" {
		if err := app.auth.RotateCSRFCookieForSession(r, sid); err != nil {
			return "", err
		}
	}
	return sid, nil
}

func totpIssuer(app *App) string {
	if name := strings.TrimSpace(ko.String("app.site_name")); name != "" {
		return name
	}
	return "LibreDesk"
}

func createTOTPChallenge(app *App, userID int, userType, returnPath string) (string, error) {
	token, err := stringutil.RandomAlphanumeric(32)
	if err != nil {
		return "", err
	}
	payload, err := json.Marshal(totpChallenge{UserID: userID, Type: userType, Return: returnPath})
	if err != nil {
		return "", err
	}
	if err := app.redis.Set(context.Background(), totpChallengeKey(token), payload, totpChallengeTTL).Err(); err != nil {
		return "", err
	}
	return token, nil
}

// readTOTPChallenge loads a pending login challenge without consuming it, so a
// mistyped code can be retried against the same 5-minute window.
func readTOTPChallenge(app *App, token string) (totpChallenge, error) {
	var challenge totpChallenge
	token = strings.TrimSpace(token)
	if token == "" {
		return challenge, errInvalidTOTPChallenge
	}
	raw, err := app.redis.Get(context.Background(), totpChallengeKey(token)).Bytes()
	if err != nil {
		return challenge, errInvalidTOTPChallenge
	}
	if err := json.Unmarshal(raw, &challenge); err != nil || challenge.UserID <= 0 {
		return totpChallenge{}, errInvalidTOTPChallenge
	}
	return challenge, nil
}

func deleteTOTPChallenge(app *App, token string) {
	token = strings.TrimSpace(token)
	if err := app.redis.Del(context.Background(), totpChallengeKey(token), totpChallengeAttemptsKey(token)).Err(); err != nil {
		app.lo.Error("error deleting two-factor challenge", "error", err)
	}
}

func totpChallengeKey(token string) string {
	return "totp_challenge:" + token
}

func totpChallengeAttemptsKey(token string) string {
	return "totp_challenge_attempts:" + token
}

func recordTOTPFailure(app *App, token string) {
	token = strings.TrimSpace(token)
	ctx := context.Background()
	key := totpChallengeAttemptsKey(token)
	attempts, err := app.redis.Incr(ctx, key).Result()
	if err != nil {
		app.lo.Error("error recording two-factor challenge failure", "error", err)
		return
	}
	if attempts == 1 {
		if err := app.redis.Expire(ctx, key, totpChallengeTTL).Err(); err != nil {
			app.lo.Error("error expiring two-factor challenge failure count", "error", err)
		}
	}
	if attempts >= totpChallengeMaxAttempts {
		deleteTOTPChallenge(app, token)
	}
}

func totpCodeReplayKey(user umodels.User, code string) string {
	return "totp_used:" + user.Type + ":" + strconv.Itoa(user.ID) + ":" + strings.TrimSpace(code)
}

func markTOTPCodeUsed(app *App, user umodels.User, code string) error {
	recorded, err := app.redis.SetNX(context.Background(), totpCodeReplayKey(user, code), "1", totpCodeReplayTTL).Result()
	if err != nil {
		app.lo.Error("error recording used two-factor code", "user_id", user.ID, "user_type", user.Type, "error", err)
		return err
	}
	if !recorded {
		return userpkg.ErrInvalidTOTPCode
	}
	return nil
}

func verifyTOTPCode(app *App, user umodels.User, code string) error {
	if !user.TOTPEnabled {
		return nil
	}
	code = strings.TrimSpace(code)
	if err := app.user.VerifyTOTP(user, code); err != nil {
		return err
	}
	return markTOTPCodeUsed(app, user, code)
}

func rejectUsedTOTPCode(app *App, user umodels.User, code string) error {
	exists, err := app.redis.Exists(context.Background(), totpCodeReplayKey(user, code)).Result()
	if err != nil {
		app.lo.Error("error checking used two-factor code", "user_id", user.ID, "user_type", user.Type, "error", err)
		return err
	}
	if exists > 0 {
		return userpkg.ErrInvalidTOTPCode
	}
	return nil
}

var errInvalidTOTPChallenge = errors.New("invalid two-factor challenge")

func invalidTOTPChallengeResponse(app *App, r *fastglue.Request) error {
	return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("account.twoFactorExpired"), nil, envelope.InputError)
}

func invalidTOTPCodeResponse(app *App, r *fastglue.Request) error {
	return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("account.invalid2FACode"), nil, envelope.InputError)
}

// handleAgentTOTPSetup returns the pending secret and QR code for the signed-in agent.
// The pending secret is reused unless reset is set, so reloading the page does not rotate it.
func handleAgentTOTPSetup(r *fastglue.Request) error {
	var (
		app   = r.Context.(*App)
		auser = r.RequestCtx.UserValue("user").(amodels.User)
	)
	reset, _ := strconv.ParseBool(string(r.RequestCtx.QueryArgs().Peek("reset")))
	agent, err := app.user.GetAgentCachedOrLoad(auser.ID)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	setup, err := app.user.SetupTOTP(auser.ID, totpIssuer(app), agent.Email.String, reset)
	if err != nil {
		if errors.Is(err, userpkg.ErrTOTPAlreadyEnabled) {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("account.twoFactorAlreadyEnabled"), nil, envelope.InputError)
		}
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(map[string]any{
		"secret":  setup.Secret,
		"uri":     setup.URI,
		"qr_code": setup.QRCode,
	})
}

// handleAgentTOTPEnable confirms the pending secret and returns recovery codes once.
func handleAgentTOTPEnable(r *fastglue.Request) error {
	var (
		app   = r.Context.(*App)
		auser = r.RequestCtx.UserValue("user").(amodels.User)
		req   totpCodeRequest
	)
	if err := r.Decode(&req, "json"); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("errors.parsingRequest"), nil, envelope.InputError)
	}
	codes, err := app.user.EnableTOTP(auser.ID, req.Code)
	if err != nil {
		if errors.Is(err, userpkg.ErrInvalidTOTPCode) {
			return invalidTOTPCodeResponse(app, r)
		}
		return sendErrorEnvelope(r, err)
	}
	app.user.InvalidateAgentCache(auser.ID)
	if err := clear2FAEnrollmentPending(app, r); err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(map[string]any{"recovery_codes": codes})
}

// handleAgentTOTPDisable turns 2FA off after checking a code.
func handleAgentTOTPDisable(r *fastglue.Request) error {
	var (
		app   = r.Context.(*App)
		auser = r.RequestCtx.UserValue("user").(amodels.User)
		req   totpCodeRequest
	)
	if err := r.Decode(&req, "json"); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("errors.parsingRequest"), nil, envelope.InputError)
	}
	agent, err := app.user.Get(auser.ID, "", []string{umodels.UserTypeAgent})
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	if agent.TOTPEnabled {
		if err := rejectUsedTOTPCode(app, agent, req.Code); err != nil {
			if errors.Is(err, userpkg.ErrInvalidTOTPCode) {
				return invalidTOTPCodeResponse(app, r)
			}
			return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
		}
	}
	if err := app.user.DisableTOTP(auser.ID, req.Code); err != nil {
		if errors.Is(err, userpkg.ErrInvalidTOTPCode) {
			return invalidTOTPCodeResponse(app, r)
		}
		return sendErrorEnvelope(r, err)
	}
	app.user.InvalidateAgentCache(auser.ID)
	return r.SendEnvelope(map[string]any{"enabled": false})
}

// handlePortalTOTPSetup returns the pending secret and QR code for the signed-in contact.
// The pending secret is reused unless reset is set, so reloading the page does not rotate it.
func handlePortalTOTPSetup(r *fastglue.Request) error {
	var (
		app       = r.Context.(*App)
		contactID = r.RequestCtx.UserValue(ctxPortalContactID).(int)
	)
	reset, _ := strconv.ParseBool(string(r.RequestCtx.QueryArgs().Peek("reset")))
	contact, err := app.user.Get(contactID, "", []string{umodels.UserTypeContact})
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	setup, err := app.user.SetupTOTP(contactID, totpIssuer(app), contact.Email.String, reset)
	if err != nil {
		if errors.Is(err, userpkg.ErrTOTPAlreadyEnabled) {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("account.twoFactorAlreadyEnabled"), nil, envelope.InputError)
		}
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(map[string]any{
		"secret":  setup.Secret,
		"uri":     setup.URI,
		"qr_code": setup.QRCode,
	})
}

// handlePortalTOTPEnable confirms the pending secret and returns recovery codes once.
func handlePortalTOTPEnable(r *fastglue.Request) error {
	var (
		app       = r.Context.(*App)
		contactID = r.RequestCtx.UserValue(ctxPortalContactID).(int)
		req       totpCodeRequest
	)
	if err := r.Decode(&req, "json"); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("errors.parsingRequest"), nil, envelope.InputError)
	}
	codes, err := app.user.EnableTOTP(contactID, req.Code)
	if err != nil {
		if errors.Is(err, userpkg.ErrInvalidTOTPCode) {
			return invalidTOTPCodeResponse(app, r)
		}
		return sendErrorEnvelope(r, err)
	}
	if err := clear2FAEnrollmentPending(app, r); err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(map[string]any{"recovery_codes": codes})
}

// handlePortalTOTPDisable turns 2FA off after checking a code.
func handlePortalTOTPDisable(r *fastglue.Request) error {
	var (
		app       = r.Context.(*App)
		contactID = r.RequestCtx.UserValue(ctxPortalContactID).(int)
		req       totpCodeRequest
	)
	if err := r.Decode(&req, "json"); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("errors.parsingRequest"), nil, envelope.InputError)
	}
	contact, err := app.user.Get(contactID, "", []string{umodels.UserTypeContact})
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	if contact.TOTPEnabled {
		if err := rejectUsedTOTPCode(app, contact, req.Code); err != nil {
			if errors.Is(err, userpkg.ErrInvalidTOTPCode) {
				return invalidTOTPCodeResponse(app, r)
			}
			return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
		}
	}
	if err := app.user.DisableTOTP(contactID, req.Code); err != nil {
		if errors.Is(err, userpkg.ErrInvalidTOTPCode) {
			return invalidTOTPCodeResponse(app, r)
		}
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(map[string]any{"enabled": false})
}

// handleLogin2FA completes an agent login after the dynamic code is verified.
func handleLogin2FA(r *fastglue.Request) error {
	var (
		app = r.Context.(*App)
		req login2FARequest
	)
	if !hasJSONContentType(r) {
		return r.SendErrorEnvelope(fasthttp.StatusUnsupportedMediaType, app.i18n.T("errors.parsingRequest"), nil, envelope.InputError)
	}
	if err := r.Decode(&req, "json"); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("errors.parsingRequest"), nil, envelope.InputError)
	}
	challenge, err := readTOTPChallenge(app, req.Challenge)
	if err != nil {
		return invalidTOTPChallengeResponse(app, r)
	}
	// Customers can also sign in with an email and password through the shared login form.
	if challenge.Type != umodels.UserTypeAgent && challenge.Type != umodels.UserTypeContact {
		return invalidTOTPChallengeResponse(app, r)
	}
	user, err := app.user.Get(challenge.UserID, "", []string{challenge.Type})
	if err != nil {
		return invalidTOTPChallengeResponse(app, r)
	}
	if !user.Enabled {
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("user.accountDisabled"), nil))
	}
	if !user.TOTPEnabled {
		recordTOTPFailure(app, req.Challenge)
		return invalidTOTPCodeResponse(app, r)
	}
	if err := verifyTOTPCode(app, user, req.Code); err != nil {
		recordTOTPFailure(app, req.Challenge)
		return invalidTOTPCodeResponse(app, r)
	}
	deleteTOTPChallenge(app, req.Challenge)
	return completeSessionLogin(app, r, user)
}
