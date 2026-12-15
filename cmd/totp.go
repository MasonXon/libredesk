package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	amodels "github.com/abhinavxd/libredesk/internal/auth/models"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/stringutil"
	"github.com/abhinavxd/libredesk/internal/user"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
)

const totpChallengeTTL = 5 * time.Minute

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
	if err := app.redis.Del(context.Background(), totpChallengeKey(strings.TrimSpace(token))).Err(); err != nil {
		app.lo.Error("error deleting two-factor challenge", "error", err)
	}
}

func totpChallengeKey(token string) string {
	return "totp_challenge:" + token
}

var errInvalidTOTPChallenge = errors.New("invalid two-factor challenge")

func invalidTOTPChallengeResponse(app *App, r *fastglue.Request) error {
	return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("account.twoFactorExpired"), nil, envelope.InputError)
}

func invalidTOTPCodeResponse(app *App, r *fastglue.Request) error {
	return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("account.invalid2FACode"), nil, envelope.InputError)
}

// handleAgentTOTPSetup returns a new secret and QR code for the signed-in agent.
func handleAgentTOTPSetup(r *fastglue.Request) error {
	var (
		app   = r.Context.(*App)
		auser = r.RequestCtx.UserValue("user").(amodels.User)
	)
	agent, err := app.user.GetAgentCachedOrLoad(auser.ID)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	setup, err := app.user.SetupTOTP(auser.ID, totpIssuer(app), agent.Email.String)
	if err != nil {
		if errors.Is(err, user.ErrTOTPAlreadyEnabled) {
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
		if errors.Is(err, user.ErrInvalidTOTPCode) {
			return invalidTOTPCodeResponse(app, r)
		}
		return sendErrorEnvelope(r, err)
	}
	app.user.InvalidateAgentCache(auser.ID)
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
	if err := app.user.DisableTOTP(auser.ID, req.Code); err != nil {
		if errors.Is(err, user.ErrInvalidTOTPCode) {
			return invalidTOTPCodeResponse(app, r)
		}
		return sendErrorEnvelope(r, err)
	}
	app.user.InvalidateAgentCache(auser.ID)
	return r.SendEnvelope(map[string]any{"enabled": false})
}

// handlePortalTOTPSetup returns a new secret and QR code for the signed-in contact.
func handlePortalTOTPSetup(r *fastglue.Request) error {
	var (
		app       = r.Context.(*App)
		contactID = r.RequestCtx.UserValue(ctxPortalContactID).(int)
	)
	contact, err := app.user.Get(contactID, "", []string{umodels.UserTypeContact})
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	setup, err := app.user.SetupTOTP(contactID, totpIssuer(app), contact.Email.String)
	if err != nil {
		if errors.Is(err, user.ErrTOTPAlreadyEnabled) {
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
		if errors.Is(err, user.ErrInvalidTOTPCode) {
			return invalidTOTPCodeResponse(app, r)
		}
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
	if err := app.user.DisableTOTP(contactID, req.Code); err != nil {
		if errors.Is(err, user.ErrInvalidTOTPCode) {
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
	if err := app.user.VerifyTOTP(user, req.Code); err != nil {
		return invalidTOTPCodeResponse(app, r)
	}
	deleteTOTPChallenge(app, req.Challenge)
	return completeSessionLogin(app, r, user)
}
