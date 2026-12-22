package main

import (
	"context"
	"errors"
	"net/mail"
	"strings"

	amodels "github.com/abhinavxd/libredesk/internal/auth/models"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/user"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
)

type agentAccountEmailCodeRequest struct {
	Email string `json:"email"`
}

type agentAccountEmailRequest struct {
	Email    string `json:"email"`
	Code     string `json:"code"`
	TOTPCode string `json:"totp_code"`
}

type agentAccountPasswordRequest struct {
	Password             string `json:"password"`
	PasswordConfirmation string `json:"password_confirmation"`
	TOTPCode             string `json:"totp_code"`
}

func handleAgentAccountEmailCode(r *fastglue.Request) error {
	var (
		app = r.Context.(*App)
		req agentAccountEmailCodeRequest
	)
	if r.RequestCtx.UserValue("auth_method") != authMethodSession {
		return r.SendErrorEnvelope(fasthttp.StatusForbidden, app.i18n.T("status.deniedPermission"), nil, envelope.PermissionError)
	}
	if err := r.Decode(&req, "json"); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("errors.parsingRequest"), nil, envelope.InputError)
	}
	auser := r.RequestCtx.UserValue("user").(amodels.User)
	email := normalizePortalEmail(req.Email)
	if _, err := mail.ParseAddress(email); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("portal.invalidEmail"), nil, envelope.InputError)
	}
	available, err := accountEmailAvailable(app, auser.ID, email)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	if !available {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("portal.emailInUse"), nil, envelope.InputError)
	}
	if err := sendPortalAccountOTP(app, auser.ID, email, portalOTPPurposeChangeEmail, ko.String("app.lang")); err != nil {
		if errors.Is(err, errPortalOTPSendCap) {
			return r.SendErrorEnvelope(fasthttp.StatusTooManyRequests, app.i18n.T("portal.tooManyCodeRequests"), nil, envelope.GeneralError)
		}
		app.lo.Error("error sending agent email change code", "agent_id", auser.ID, "error", err)
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}
	return r.SendEnvelope(map[string]any{"sent": true})
}

func handleAgentAccountEmail(r *fastglue.Request) error {
	var (
		app = r.Context.(*App)
		req agentAccountEmailRequest
	)
	if r.RequestCtx.UserValue("auth_method") != authMethodSession {
		return r.SendErrorEnvelope(fasthttp.StatusForbidden, app.i18n.T("status.deniedPermission"), nil, envelope.PermissionError)
	}
	if err := r.Decode(&req, "json"); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("errors.parsingRequest"), nil, envelope.InputError)
	}
	auser := r.RequestCtx.UserValue("user").(amodels.User)
	if err := verifyAgentTOTP(app, r, auser.ID, req.TOTPCode); err != nil {
		return err
	}
	email := normalizePortalEmail(req.Email)
	if _, err := mail.ParseAddress(email); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("portal.invalidEmail"), nil, envelope.InputError)
	}
	available, err := accountEmailAvailable(app, auser.ID, email)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	if !available {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("portal.emailInUse"), nil, envelope.InputError)
	}
	res, err := checkPortalOTPScript.Run(context.Background(), app.redis, []string{portalOTPKey(portalOTPPrefix, portalOTPPurposeChangeEmail, auser.ID, email)}, strings.TrimSpace(req.Code), portalOTPMaxAttempts).Int()
	if err != nil {
		app.lo.Error("error checking agent email change code", "agent_id", auser.ID, "error", err)
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}
	if res != 1 {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("portal.invalidVerificationCode"), nil, envelope.InputError)
	}
	if err := app.user.SetAgentEmail(auser.ID, email); err != nil {
		return sendErrorEnvelope(r, err)
	}
	app.user.InvalidateAgentCache(auser.ID)
	updated, err := app.user.GetAgentCachedOrLoad(auser.ID)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	sid, err := app.auth.SaveSession(portalSessionUser(updated), r)
	if err != nil {
		app.lo.Error("error refreshing agent session after email change", "agent_id", auser.ID, "error", err)
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}
	if err := app.auth.RotateCSRFCookieForSession(r, sid); err != nil {
		app.lo.Error("error rotating csrf cookie after email change", "agent_id", auser.ID, "error", err)
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}
	return r.SendEnvelope(updated)
}

// verifyAgentTOTP checks the second factor before a sensitive self-service change.
func verifyAgentTOTP(app *App, r *fastglue.Request, agentID int, code string) error {
	agent, err := app.user.Get(agentID, "", []string{umodels.UserTypeAgent})
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	if err := verifyTOTPCode(app, agent, code); err != nil {
		return invalidTOTPCodeResponse(app, r)
	}
	return nil
}

func handleAgentAccountPassword(r *fastglue.Request) error {
	var (
		app = r.Context.(*App)
		req agentAccountPasswordRequest
	)
	if r.RequestCtx.UserValue("auth_method") != authMethodSession {
		return r.SendErrorEnvelope(fasthttp.StatusForbidden, app.i18n.T("status.deniedPermission"), nil, envelope.PermissionError)
	}
	if err := r.Decode(&req, "json"); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("errors.parsingRequest"), nil, envelope.InputError)
	}
	auser := r.RequestCtx.UserValue("user").(amodels.User)
	if err := verifyAgentTOTP(app, r, auser.ID, req.TOTPCode); err != nil {
		return err
	}
	if req.Password != req.PasswordConfirmation {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("portal.passwordMismatch"), nil, envelope.InputError)
	}
	if !user.IsStrongPassword(req.Password) {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("portal.weakPassword"), nil, envelope.InputError)
	}
	if err := app.user.SetAgentPassword(auser.ID, req.Password); err != nil {
		return sendErrorEnvelope(r, err)
	}
	app.user.InvalidateAgentCache(auser.ID)
	app.wsHub.KickUser(auser.ID)
	if err := app.auth.DestroyUserSessions(context.Background(), auser.ID); err != nil {
		return sendErrorEnvelope(r, err)
	}
	updated, err := app.user.GetAgentCachedOrLoad(auser.ID)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	sid, err := app.auth.SaveSession(portalSessionUser(updated), r)
	if err != nil {
		app.lo.Error("error refreshing agent session after password change", "agent_id", auser.ID, "error", err)
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}
	if err := app.auth.RotateCSRFCookieForSession(r, sid); err != nil {
		app.lo.Error("error rotating csrf cookie after password change", "agent_id", auser.ID, "error", err)
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}
	return r.SendEnvelope(map[string]any{"password_set": true})
}
