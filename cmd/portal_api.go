package main

import (
	"context"
	"encoding/json"
	"errors"
	"mime/multipart"
	"strconv"
	"strings"
	"unicode/utf8"

	amodels "github.com/abhinavxd/libredesk/internal/auth/models"
	"github.com/abhinavxd/libredesk/internal/envelope"
	notifier "github.com/abhinavxd/libredesk/internal/notification"
	"github.com/abhinavxd/libredesk/internal/stringutil"
	tmpl "github.com/abhinavxd/libredesk/internal/template"
	"github.com/abhinavxd/libredesk/internal/user"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
	"github.com/zerodha/simplesessions/v3"
)

type portalLoginRequest struct {
	Email  string `json:"email"`
	Code   string `json:"code"`
	Return string `json:"return"`
}

type portalAccountEmailRequest struct {
	Email    string `json:"email"`
	Code     string `json:"code"`
	TOTPCode string `json:"totp_code"`
}

type portalAccountPasswordRequest struct {
	Password             string `json:"password"`
	PasswordConfirmation string `json:"password_confirmation"`
	TOTPCode             string `json:"totp_code"`
}

var errPortalOTPSendCap = errors.New("portal otp send cap reached")

// portalJSONUser is the role-aware user shape returned by the portal session APIs.
type portalJSONUser struct {
	ID          int    `json:"id"`
	Email       string `json:"email,omitempty"`
	FirstName   string `json:"first_name"`
	LastName    string `json:"last_name"`
	AvatarURL   string `json:"avatar_url,omitempty"`
	Type        string `json:"type"`
	TOTPEnabled bool   `json:"totp_enabled"`
}

// portalEnabled serves 404 when the customer portal is turned off.
func portalEnabled(handler fastglue.FastRequestHandler) fastglue.FastRequestHandler {
	return func(r *fastglue.Request) error {
		app := r.Context.(*App)
		if !app.consts.Load().(*constants).PortalEnabled {
			r.RequestCtx.NotFound()
			return nil
		}
		return handler(r)
	}
}

// portalCSRF enforces the shared session CSRF cookie/header pair on mutating requests.
func portalCSRF(handler fastglue.FastRequestHandler) fastglue.FastRequestHandler {
	return checkCSRF(handler)
}

// sharedSessionAuth accepts either role for endpoints both sides share, such as logout.
func sharedSessionAuth(handler fastglue.FastRequestHandler) fastglue.FastRequestHandler {
	return checkCSRF(func(r *fastglue.Request) error {
		app := r.Context.(*App)
		sessUser, err := app.auth.ValidateSession(r)
		if err != nil || sessUser.ID <= 0 {
			return r.SendErrorEnvelope(fasthttp.StatusUnauthorized, app.i18n.T("auth.invalidOrExpiredSession"), nil, envelope.GeneralError)
		}
		r.RequestCtx.SetUserValue("user", amodels.User{
			ID:        sessUser.ID,
			Email:     sessUser.Email.String,
			FirstName: sessUser.FirstName,
			LastName:  sessUser.LastName,
			Type:      sessUser.Type,
		})
		return handler(r)
	})
}

// portalContactAuth requires a shared session whose role is contact and a still-enabled contact.
func portalContactAuth(handler fastglue.FastRequestHandler) fastglue.FastRequestHandler {
	return func(r *fastglue.Request) error {
		app := r.Context.(*App)
		sessUser, err := app.auth.ValidateSession(r)
		if err != nil || sessUser.ID <= 0 {
			if err != nil && err != simplesessions.ErrInvalidSession {
				app.lo.Error("error validating portal session", "error", err)
			}
			return r.SendErrorEnvelope(fasthttp.StatusUnauthorized, app.i18n.T("auth.invalidOrExpiredSession"), nil, envelope.GeneralError)
		}
		if sessUser.Type != umodels.UserTypeContact {
			return r.SendErrorEnvelope(fasthttp.StatusForbidden, app.i18n.T("status.deniedPermission"), nil, envelope.PermissionError)
		}
		contact, err := app.user.Get(sessUser.ID, "", []string{umodels.UserTypeContact})
		if err != nil && !userNotFound(err) {
			// A transient lookup failure must not sign the customer out.
			app.lo.Error("error loading portal contact", "error", err)
			return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, app.i18n.T("globals.messages.somethingWentWrong"), nil, envelope.GeneralError)
		}
		if err != nil || !contact.Enabled {
			if err := app.auth.DestroySession(r); err != nil {
				app.lo.Error("error destroying disabled portal session", "error", err)
			}
			if app.portalHub != nil {
				app.portalHub.KickContact(sessUser.ID)
			}
			return r.SendErrorEnvelope(fasthttp.StatusUnauthorized, app.i18n.T("auth.invalidOrExpiredSession"), nil, envelope.GeneralError)
		}
		if force2FAEnrollmentBlocked(r, app.consts.Load().(*constants), contact) &&
			!allow2FAEnrollmentPath(string(r.RequestCtx.Method()), string(r.RequestCtx.Path())) {
			return r.SendErrorEnvelope(fasthttp.StatusForbidden, app.i18n.T("account.twoFactorSetupRequired"),
				map[string]string{"code": twoFactorSetupRequiredCode}, envelope.PermissionError)
		}
		r.RequestCtx.SetUserValue(ctxPortalContactID, contact.ID)
		return handler(r)
	}
}

// userNotFound reports whether the lookup failed because the user row is gone,
// as opposed to a transient database failure.
func userNotFound(err error) bool {
	e, ok := err.(envelope.Error)
	return ok && e.ErrorType == envelope.NotFoundError
}

// portalLogoutAuth signs out both legacy portal sessions and shared SPA sessions.
// It reads the CSRF token from the header or the form so old help centre forms still work.
func portalLogoutAuth(handler fastglue.FastRequestHandler) fastglue.FastRequestHandler {
	return func(r *fastglue.Request) error {
		app := r.Context.(*App)
		if !app.consts.Load().(*constants).PortalEnabled {
			r.RequestCtx.NotFound()
			return nil
		}
		if token := string(r.RequestCtx.Request.Header.Cookie(portalSessionCookie)); token != "" {
			if _, csrf, err := loadPortalSession(app, token); err == nil {
				if string(r.RequestCtx.FormValue("csrf")) == csrf {
					return handler(r)
				}
				return r.RedirectURI("/portal/login", fasthttp.StatusSeeOther, nil, "")
			}
		}
		cookieToken := string(r.RequestCtx.Request.Header.Cookie("csrf_token"))
		reqToken := string(r.RequestCtx.Request.Header.Peek("X-CSRFTOKEN"))
		if reqToken == "" {
			reqToken = string(r.RequestCtx.FormValue("csrf"))
		}
		if cookieToken == "" || reqToken == "" || cookieToken != reqToken {
			return r.RedirectURI("/portal/login", fasthttp.StatusSeeOther, nil, "")
		}
		if len(r.RequestCtx.Request.Header.Peek("X-CSRFTOKEN")) == 0 {
			r.RequestCtx.Request.Header.Set("X-CSRFTOKEN", reqToken)
		}
		if err := app.auth.ValidateCSRFToken(r); err != nil {
			return r.RedirectURI("/portal/login", fasthttp.StatusSeeOther, nil, "")
		}
		if sessUser, err := app.auth.ValidateSession(r); err != nil || sessUser.ID <= 0 {
			return r.RedirectURI("/portal/login", fasthttp.StatusSeeOther, nil, "")
		}
		return handler(r)
	}
}

// handlePortalLoginCode sends a customer sign-in code to eligible accounts.
func handlePortalLoginCode(r *fastglue.Request) error {
	var (
		app = r.Context.(*App)
	)
	if !hasJSONContentType(r) {
		return r.SendErrorEnvelope(fasthttp.StatusUnsupportedMediaType, app.i18n.T("errors.parsingRequest"), nil, envelope.InputError)
	}
	var (
		lcl = portalI18n(app, r)
		req portalLoginRequest
		ctx = context.Background()
	)
	if err := r.Decode(&req, "json"); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("errors.parsingRequest"), nil, envelope.InputError)
	}
	email := normalizePortalEmail(req.Email)
	if !validPortalEmail(email) {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, lcl.T("portal.invalidEmail"), nil, envelope.InputError)
	}

	reservation, err := stringutil.RandomAlphanumeric(32)
	if err != nil {
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}
	ok, err := app.redis.SetNX(ctx, portalOTPResendPrefix+email, reservation, portalOTPResendTTL).Result()
	if err != nil {
		app.lo.Error("error throttling portal otp sends", "error", err)
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}
	if ok {
		sends, err := incrPortalOTPSendsScript.Run(ctx, app.redis, []string{portalOTPSendsPrefix + email}, int(portalOTPSendsTTL.Seconds())).Int()
		if err != nil {
			app.lo.Error("error counting portal otp sends", "error", err)
			return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
		}
		if sends > portalOTPMaxSends {
			if cleanupErr := releasePortalOTPSendScript.Run(ctx, app.redis, []string{portalOTPResendPrefix + email, portalOTPSendsPrefix + email}, reservation).Err(); cleanupErr != nil {
				app.lo.Error("error releasing capped portal code reservation", "error", cleanupErr)
			}
			return r.SendErrorEnvelope(fasthttp.StatusTooManyRequests, lcl.T("portal.tooManyCodeRequests"), nil, envelope.GeneralError)
		}
		_, lookupErr := portalEmailCodeUser(app, email)
		if errors.Is(lookupErr, errPortalEmailCodeNotEligible) || errors.Is(lookupErr, errPortalEmailCodeNotFound) {
			if cleanupErr := releasePortalOTPSendScript.Run(ctx, app.redis, []string{portalOTPResendPrefix + email, portalOTPSendsPrefix + email}, reservation).Err(); cleanupErr != nil {
				app.lo.Error("error releasing unavailable portal code reservation", "error", cleanupErr)
			}
			return r.SendErrorEnvelope(fasthttp.StatusForbidden, lcl.T("portal.emailCodeUnavailable"), nil, envelope.PermissionError)
		}
		if lookupErr != nil {
			if cleanupErr := releasePortalOTPSendScript.Run(ctx, app.redis, []string{portalOTPResendPrefix + email, portalOTPSendsPrefix + email}, reservation).Err(); cleanupErr != nil {
				app.lo.Error("error releasing failed portal code lookup", "error", cleanupErr)
			}
			app.lo.Error("error checking portal account before sending login code", "error", lookupErr)
			return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
		}
		if lookupErr == nil {
			if err := sendPortalLoginCode(app, email, portalLocale(app, r)); err != nil {
				if cleanupErr := releasePortalOTPSendScript.Run(ctx, app.redis, []string{portalOTPResendPrefix + email, portalOTPSendsPrefix + email}, reservation).Err(); cleanupErr != nil {
					app.lo.Error("error releasing failed portal code reservation", "error", cleanupErr)
				}
				app.lo.Error("error sending portal login code", "error", err)
				return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
			}
		}
	}
	return r.SendEnvelope(map[string]any{"sent": true})
}

// handlePortalLoginVerify verifies an emailed login code and creates a TOTP challenge
// for an agent or contact; it does not issue a session directly.
func handlePortalLoginVerify(r *fastglue.Request) error {
	var (
		app = r.Context.(*App)
	)
	if !hasJSONContentType(r) {
		return r.SendErrorEnvelope(fasthttp.StatusUnsupportedMediaType, app.i18n.T("errors.parsingRequest"), nil, envelope.InputError)
	}
	var (
		lcl = portalI18n(app, r)
		req portalLoginRequest
		ctx = context.Background()
	)
	if err := r.Decode(&req, "json"); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("errors.parsingRequest"), nil, envelope.InputError)
	}
	email := normalizePortalEmail(req.Email)
	if !validPortalEmail(email) {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, lcl.T("portal.invalidEmail"), nil, envelope.InputError)
	}
	code := strings.TrimSpace(req.Code)
	if code == "" {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, lcl.T("portal.invalidCode"), nil, envelope.InputError)
	}

	res, err := checkPortalOTPScript.Run(ctx, app.redis, []string{portalOTPPrefix + email}, code, portalOTPMaxAttempts).Int()
	if err != nil {
		app.lo.Error("error checking portal otp", "error", err)
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}
	if res != 1 {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, lcl.T("portal.invalidCode"), nil, envelope.InputError)
	}

	user, err := portalEmailCodeUser(app, email)
	if err != nil {
		if errors.Is(err, errPortalEmailCodeNotEligible) || errors.Is(err, errPortalEmailCodeNotFound) {
			return sendErrorEnvelope(r, envelope.NewError(envelope.PermissionError, lcl.T("portal.emailCodeUnavailable"), nil))
		}
		app.lo.Error("error resolving email code login account", "email", email, "error", err)
		return sendErrorEnvelope(r, err)
	}

	returnPath := ""
	if user.Type == umodels.UserTypeContact {
		returnPath = portalReturnPath(r, req.Return)
	}
	token, err := createTOTPChallenge(app, user.ID, user.Type, returnPath)
	if err != nil {
		app.lo.Error("error creating email code two-factor challenge", "user_id", user.ID, "user_type", user.Type, "error", err)
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}
	return r.SendEnvelope(map[string]any{
		"two_factor_required": true,
		"challenge":           token,
		"user_type":           user.Type,
	})
}

// completePortalLogin issues the shared session after every factor has passed.
func completePortalLogin(app *App, r *fastglue.Request, contact umodels.User, returnPath string) error {
	if err := savePortalLoginSession(app, r, contact); err != nil {
		return sendErrorEnvelope(r, err)
	}
	app.lo.Info("portal login successful", "contact_id", contact.ID)
	return r.SendEnvelope(map[string]any{
		"user":        portalSessionUserJSON(app, contact),
		"redirect_to": portalReturnPath(r, returnPath),
	})
}

func completePortalGraceLogin(app *App, r *fastglue.Request, contact umodels.User, returnPath string, deadline int64) error {
	if err := savePortalLoginSession(app, r, contact); err != nil {
		return sendErrorEnvelope(r, err)
	}
	if err := write2FAEnrollmentDeadline(app, r, deadline); err != nil {
		return sendErrorEnvelope(r, err)
	}
	app.lo.Info("portal login successful", "contact_id", contact.ID)
	return r.SendEnvelope(map[string]any{
		"user":             portalSessionUserJSON(app, contact),
		"redirect_to":      portalReturnPath(r, returnPath),
		"two_factor_grace": true,
		"deadline":         deadline,
	})
}

func completeRestrictedPortalLogin(app *App, r *fastglue.Request, contact umodels.User, returnPath string) error {
	if err := savePortalLoginSession(app, r, contact); err != nil {
		return sendErrorEnvelope(r, err)
	}
	deadline := enrollmentDeadline(app.consts.Load().(*constants))
	if err := write2FAEnrollmentPending(app, r, deadline); err != nil {
		return sendErrorEnvelope(r, err)
	}
	app.lo.Info("portal login successful", "contact_id", contact.ID)
	return r.SendEnvelope(map[string]any{
		"two_factor_setup_required": true,
		"redirect_to":               portalReturnPath(r, returnPath),
		"deadline":                  deadline,
	})
}

func savePortalLoginSession(app *App, r *fastglue.Request, contact umodels.User) error {
	dropLegacyPortalSession(r)
	sid, err := app.auth.SaveSession(portalSessionUser(contact), r)
	if err != nil {
		return envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	if err := app.auth.RotateCSRFCookieForSession(r, sid); err != nil {
		app.lo.Error("error rotating csrf cookie", "error", err)
		return envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return nil
}

// handlePortalLogin2FA completes a customer login after the dynamic code is verified.
func handlePortalLogin2FA(r *fastglue.Request) error {
	var (
		app = r.Context.(*App)
	)
	if !hasJSONContentType(r) {
		return r.SendErrorEnvelope(fasthttp.StatusUnsupportedMediaType, app.i18n.T("errors.parsingRequest"), nil, envelope.InputError)
	}
	var (
		lcl = portalI18n(app, r)
		req login2FARequest
	)
	if err := r.Decode(&req, "json"); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("errors.parsingRequest"), nil, envelope.InputError)
	}
	challenge, err := readTOTPChallenge(app, req.Challenge)
	if err != nil {
		return invalidTOTPChallengeResponse(app, r)
	}
	if challenge.Type != umodels.UserTypeContact {
		return invalidTOTPChallengeResponse(app, r)
	}
	contact, err := app.user.Get(challenge.UserID, "", []string{umodels.UserTypeContact})
	if err != nil || !contact.Enabled {
		return r.SendErrorEnvelope(fasthttp.StatusForbidden, lcl.T("portal.accountDisabled"), nil, envelope.PermissionError)
	}
	if !contact.TOTPEnabled {
		recordTOTPFailure(app, req.Challenge)
		return invalidTOTPCodeResponse(app, r)
	}
	if err := verifyTOTPCode(app, contact, req.Code); err != nil {
		recordTOTPFailure(app, req.Challenge)
		return invalidTOTPCodeResponse(app, r)
	}
	deleteTOTPChallenge(app, req.Challenge)
	return completePortalLogin(app, r, contact, challenge.Return)
}

// handlePortalSession reports the current shared session role for the SPA and mints the CSRF cookie.
func handlePortalSession(r *fastglue.Request) error {
	app := r.Context.(*App)
	if err := app.auth.SetCSRFCookie(r); err != nil {
		app.lo.Error("error setting csrf cookie", "error", err)
	}
	sessUser, err := app.auth.ValidateSession(r)
	if err != nil || sessUser.ID <= 0 {
		return r.SendEnvelope(map[string]any{"authenticated": false})
	}
	switch sessUser.Type {
	case umodels.UserTypeAgent:
		agent, err := app.user.GetAgentCachedOrLoad(sessUser.ID)
		if err != nil && !userNotFound(err) {
			app.lo.Error("error loading agent session user", "error", err)
			return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, app.i18n.T("globals.messages.somethingWentWrong"), nil, envelope.GeneralError)
		}
		if err != nil || !agent.Enabled {
			app.auth.DestroySession(r)
			return r.SendEnvelope(map[string]any{"authenticated": false})
		}
		redirectTo := "/inboxes/assigned"
		consts := app.consts.Load().(*constants)
		if force2FAEnrollmentBlocked(r, consts, agent) {
			redirectTo = "/account/profile?setup2fa=1"
		}
		out := map[string]any{
			"authenticated": true,
			"user":          portalSessionUserJSON(app, agent),
			"redirect_to":   redirectTo,
		}
		if deadline := active2FAEnrollmentDeadline(r, consts, agent); deadline > 0 {
			out["two_factor_deadline"] = deadline
		}
		return r.SendEnvelope(out)
	case umodels.UserTypeContact:
		contact, err := app.user.Get(sessUser.ID, "", []string{umodels.UserTypeContact})
		if err != nil && !userNotFound(err) {
			app.lo.Error("error loading contact session user", "error", err)
			return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, app.i18n.T("globals.messages.somethingWentWrong"), nil, envelope.GeneralError)
		}
		if err != nil || !contact.Enabled {
			app.auth.DestroySession(r)
			if app.portalHub != nil {
				app.portalHub.KickContact(sessUser.ID)
			}
			return r.SendEnvelope(map[string]any{"authenticated": false})
		}
		redirectTo := "/portal"
		consts := app.consts.Load().(*constants)
		if force2FAEnrollmentBlocked(r, consts, contact) {
			redirectTo = "/portal?setup2fa=1"
		}
		out := map[string]any{
			"authenticated": true,
			"user":          portalSessionUserJSON(app, contact),
			"redirect_to":   redirectTo,
		}
		if deadline := active2FAEnrollmentDeadline(r, consts, contact); deadline > 0 {
			out["two_factor_deadline"] = deadline
		}
		return r.SendEnvelope(out)
	default:
		app.auth.DestroySession(r)
		return r.SendEnvelope(map[string]any{"authenticated": false})
	}
}

// handlePortalDataAccount returns the signed-in contact's own profile.
func handlePortalDataAccount(r *fastglue.Request) error {
	var (
		app       = r.Context.(*App)
		contactID = r.RequestCtx.UserValue(ctxPortalContactID).(int)
	)
	contact, err := app.user.Get(contactID, "", []string{umodels.UserTypeContact})
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(map[string]any{"user": portalSessionUserJSON(app, contact)})
}

// handlePortalDataUpdateAccount updates only the contact's own name and avatar.
func handlePortalDataUpdateAccount(r *fastglue.Request) error {
	var (
		app       = r.Context.(*App)
		contactID = r.RequestCtx.UserValue(ctxPortalContactID).(int)
		lcl       = portalI18n(app, r)
	)
	contact, err := app.user.Get(contactID, "", []string{umodels.UserTypeContact})
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	form, err := r.RequestCtx.MultipartForm()
	if err != nil {
		app.lo.Debug("error parsing portal profile form", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("errors.parsingRequest"), nil, envelope.InputError)
	}
	firstName := strings.TrimSpace(formValue(form, "first_name"))
	lastName := strings.TrimSpace(formValue(form, "last_name"))
	if firstName == "" {
		firstName = contact.FirstName
	}
	for _, field := range []struct {
		label string
		value string
	}{{"globals.terms.firstName", firstName}, {"globals.terms.lastName", lastName}} {
		if utf8.RuneCountInString(field.value) > 100 {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, lcl.Ts("globals.messages.fieldTooLong", "field", lcl.T(field.label), "max", "100"), nil, envelope.InputError)
		}
	}
	if files := form.File["files"]; len(files) > 0 {
		if err := uploadUserAvatar(r, contact, files); err != nil {
			return sendErrorEnvelope(r, err)
		}
	}
	if err := app.user.UpdateContactBasicInfo(contactID, firstName, lastName, contact.Email.String, contact.PhoneNumber.String, contact.PhoneNumberCountryCode.String); err != nil {
		return sendErrorEnvelope(r, err)
	}
	updated, err := app.user.Get(contactID, "", []string{umodels.UserTypeContact})
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(map[string]any{"user": portalSessionUserJSON(app, updated)})
}

// handlePortalAccountEmailCode sends a code to the address the contact wants to switch to.
func handlePortalAccountEmailCode(r *fastglue.Request) error {
	var (
		app = r.Context.(*App)
		lcl = portalI18n(app, r)
		req portalAccountEmailRequest
	)
	if err := r.Decode(&req, "json"); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("errors.parsingRequest"), nil, envelope.InputError)
	}
	contactID := r.RequestCtx.UserValue(ctxPortalContactID).(int)
	email := normalizePortalEmail(req.Email)
	if !validPortalEmail(email) {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, lcl.T("portal.invalidEmail"), nil, envelope.InputError)
	}
	available, err := accountEmailAvailable(app, contactID, email)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	if !available {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, lcl.T("portal.emailInUse"), nil, envelope.InputError)
	}
	if err := sendPortalAccountOTP(app, contactID, email, portalOTPPurposeChangeEmail, portalLocale(app, r)); err != nil {
		if errors.Is(err, errPortalOTPSendCap) {
			return r.SendErrorEnvelope(fasthttp.StatusTooManyRequests, lcl.T("portal.tooManyCodeRequests"), nil, envelope.GeneralError)
		}
		app.lo.Error("error sending portal email change code", "contact_id", contactID, "error", err)
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}
	return r.SendEnvelope(map[string]any{"sent": true})
}

// handlePortalAccountEmail verifies the new address and refreshes the shared session with it.
func handlePortalAccountEmail(r *fastglue.Request) error {
	var (
		app = r.Context.(*App)
		lcl = portalI18n(app, r)
		req portalAccountEmailRequest
	)
	if err := r.Decode(&req, "json"); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("errors.parsingRequest"), nil, envelope.InputError)
	}
	contactID := r.RequestCtx.UserValue(ctxPortalContactID).(int)
	contact, err := app.user.Get(contactID, "", []string{umodels.UserTypeContact})
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	if err := verifyTOTPCode(app, contact, req.TOTPCode); err != nil {
		return invalidTOTPCodeResponse(app, r)
	}
	email := normalizePortalEmail(req.Email)
	if !validPortalEmail(email) {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, lcl.T("portal.invalidEmail"), nil, envelope.InputError)
	}
	available, err := accountEmailAvailable(app, contactID, email)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	if !available {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, lcl.T("portal.emailInUse"), nil, envelope.InputError)
	}
	res, err := checkPortalOTPScript.Run(context.Background(), app.redis, []string{portalOTPKey(portalOTPPrefix, portalOTPPurposeChangeEmail, contactID, email)}, strings.TrimSpace(req.Code), portalOTPMaxAttempts).Int()
	if err != nil {
		app.lo.Error("error checking portal email change code", "contact_id", contactID, "error", err)
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}
	if res != 1 {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, lcl.T("portal.invalidVerificationCode"), nil, envelope.InputError)
	}
	if err := app.user.SetContactEmail(contactID, email); err != nil {
		return sendErrorEnvelope(r, err)
	}
	updated, err := app.user.Get(contactID, "", []string{umodels.UserTypeContact})
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	sid, err := app.auth.SaveSession(portalSessionUser(updated), r)
	if err != nil {
		app.lo.Error("error refreshing portal session after email change", "contact_id", contactID, "error", err)
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}
	if err := app.auth.RotateCSRFCookieForSession(r, sid); err != nil {
		app.lo.Error("error rotating csrf cookie after email change", "contact_id", contactID, "error", err)
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}
	return r.SendEnvelope(map[string]any{"user": portalSessionUserJSON(app, updated)})
}

// handlePortalAccountPassword sets a contact password.
func handlePortalAccountPassword(r *fastglue.Request) error {
	var (
		app = r.Context.(*App)
		lcl = portalI18n(app, r)
		req portalAccountPasswordRequest
	)
	if err := r.Decode(&req, "json"); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("errors.parsingRequest"), nil, envelope.InputError)
	}
	contactID := r.RequestCtx.UserValue(ctxPortalContactID).(int)
	contact, err := app.user.Get(contactID, "", []string{umodels.UserTypeContact})
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	if err := verifyTOTPCode(app, contact, req.TOTPCode); err != nil {
		return invalidTOTPCodeResponse(app, r)
	}
	if req.Password != req.PasswordConfirmation {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, lcl.T("portal.passwordMismatch"), nil, envelope.InputError)
	}
	if !user.IsStrongPassword(req.Password) {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, lcl.T("portal.weakPassword"), nil, envelope.InputError)
	}
	if err := app.user.SetContactPassword(contactID, req.Password); err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(map[string]any{"password_set": true})
}

func accountEmailAvailable(app *App, userID int, email string) (bool, error) {
	agent, err := app.user.GetAgent(0, email)
	if err == nil && agent.ID > 0 && agent.ID != userID {
		return false, nil
	}
	if err != nil && !userNotFound(err) {
		return false, err
	}
	contact, err := app.user.GetContactByEmail(email)
	if err == nil && contact.ID > 0 && contact.ID != userID {
		return false, nil
	}
	if err != nil && !userNotFound(err) {
		return false, err
	}
	return true, nil
}

func portalOTPKey(prefix, purpose string, contactID int, email string) string {
	return prefix + purpose + ":" + strconv.Itoa(contactID) + ":" + email
}

func sendPortalAccountOTP(app *App, contactID int, email, purpose, locale string) error {
	var (
		ctx       = context.Background()
		otpKey    = portalOTPKey(portalOTPPrefix, purpose, contactID, email)
		sendsKey  = portalOTPKey(portalOTPSendsPrefix, purpose, contactID, email)
		resendKey = portalOTPKey(portalOTPResendPrefix, purpose, contactID, email)
	)
	reservation, err := stringutil.RandomAlphanumeric(32)
	if err != nil {
		return err
	}
	ok, err := app.redis.SetNX(ctx, resendKey, reservation, portalOTPResendTTL).Result()
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	sends, err := incrPortalOTPSendsScript.Run(ctx, app.redis, []string{sendsKey}, int(portalOTPSendsTTL.Seconds())).Int()
	if err != nil {
		return err
	}
	if sends > portalOTPMaxSends {
		if cleanupErr := releasePortalOTPSendScript.Run(ctx, app.redis, []string{resendKey, sendsKey}, reservation).Err(); cleanupErr != nil {
			app.lo.Error("error releasing capped portal account code reservation", "error", cleanupErr)
		}
		return errPortalOTPSendCap
	}
	if err := sendPortalAccountOTPEmail(app, otpKey, email, locale); err != nil {
		if cleanupErr := releasePortalOTPSendScript.Run(ctx, app.redis, []string{resendKey, sendsKey}, reservation).Err(); cleanupErr != nil {
			app.lo.Error("error releasing failed portal account code reservation", "error", cleanupErr)
		}
		return err
	}
	return nil
}

func sendPortalAccountOTPEmail(app *App, otpKey, email, locale string) error {
	code, err := stringutil.RandomNumeric(6)
	if err != nil {
		return err
	}
	b, err := json.Marshal(portalPendingOTP{Code: code})
	if err != nil {
		return err
	}
	subjectKey, bodyKey, ignoreKey := portalAccountOTPEmailKeys()
	lcl := localeI18n(app, locale)
	content, err := app.tmpl.RenderInMemoryTemplate(tmpl.TmplPortalLoginCode, map[string]string{
		"Code":    code,
		"Heading": lcl.T(subjectKey),
		"Body":    lcl.T(bodyKey),
		"Ignore":  lcl.T(ignoreKey),
	})
	if err != nil {
		return err
	}
	ctx := context.Background()
	if err := app.redis.Set(ctx, otpKey, b, portalOTPTTL).Err(); err != nil {
		return err
	}
	if err := app.notifier.SendSync(notifier.Message{
		RecipientEmails: []string{email},
		Subject:         lcl.T(subjectKey),
		Content:         content,
		Provider:        notifier.ProviderEmail,
	}); err != nil {
		if cleanupErr := deletePortalOTPIfMatchScript.Run(ctx, app.redis, []string{otpKey}, string(b)).Err(); cleanupErr != nil {
			app.lo.Error("error removing undelivered portal account code", "error", cleanupErr)
		}
		return err
	}
	return nil
}

func portalAccountOTPEmailKeys() (subjectKey, bodyKey, ignoreKey string) {
	return "portal.emailChangeCodeEmailSubject", "portal.emailChangeCodeEmailBody", "portal.emailChangeCodeEmailIgnore"
}

func formValue(form *multipart.Form, key string) string {
	if form == nil || len(form.Value[key]) == 0 {
		return ""
	}
	return form.Value[key][0]
}

func portalSessionUser(u umodels.User) amodels.User {
	return amodels.User{
		ID:        u.ID,
		Email:     u.Email.String,
		FirstName: u.FirstName,
		LastName:  u.LastName,
		Type:      u.Type,
	}
}

func portalSessionUserJSON(app *App, u umodels.User) portalJSONUser {
	// Contact avatars are private media, so the stored path becomes a signed URL.
	app.conversation.SignAvatarURL(&u.AvatarURL)
	return portalJSONUser{
		ID:          u.ID,
		Email:       u.Email.String,
		FirstName:   u.FirstName,
		LastName:    u.LastName,
		AvatarURL:   u.AvatarURL.String,
		Type:        u.Type,
		TOTPEnabled: u.TOTPEnabled,
	}
}
