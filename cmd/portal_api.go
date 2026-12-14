package main

import (
	"context"
	"mime/multipart"
	"net/http"
	"net/mail"
	"strings"
	"unicode/utf8"

	amodels "github.com/abhinavxd/libredesk/internal/auth/models"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/stringutil"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/valyala/fasthttp"
	"github.com/volatiletech/null/v9"
	"github.com/zerodha/fastglue"
	"github.com/zerodha/simplesessions/v3"
)

type portalLoginRequest struct {
	Email  string `json:"email"`
	Code   string `json:"code"`
	Return string `json:"return"`
}

// portalJSONUser is the role-aware user shape returned by the portal session APIs.
type portalJSONUser struct {
	ID        int    `json:"id"`
	Email     string `json:"email,omitempty"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	AvatarURL string `json:"avatar_url,omitempty"`
	Type      string `json:"type"`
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
	return func(r *fastglue.Request) error {
		app := r.Context.(*App)
		method := string(r.RequestCtx.Method())
		if method == http.MethodPost || method == http.MethodPut || method == http.MethodDelete {
			cookieToken := string(r.RequestCtx.Request.Header.Cookie("csrf_token"))
			hdrToken := string(r.RequestCtx.Request.Header.Peek("X-CSRFTOKEN"))
			if cookieToken == "" || hdrToken == "" || cookieToken != hdrToken {
				return r.SendErrorEnvelope(fasthttp.StatusForbidden, app.i18n.T("auth.csrfTokenMismatch"), nil, envelope.PermissionError)
			}
		}
		return handler(r)
	}
}

// sharedSessionAuth accepts either role for endpoints both sides share, such as logout.
func sharedSessionAuth(handler fastglue.FastRequestHandler) fastglue.FastRequestHandler {
	return func(r *fastglue.Request) error {
		app := r.Context.(*App)
		method := string(r.RequestCtx.Method())
		if method == http.MethodPost || method == http.MethodPut || method == http.MethodDelete {
			cookieToken := string(r.RequestCtx.Request.Header.Cookie("csrf_token"))
			hdrToken := string(r.RequestCtx.Request.Header.Peek("X-CSRFTOKEN"))
			if cookieToken == "" || hdrToken == "" || cookieToken != hdrToken {
				return r.SendErrorEnvelope(fasthttp.StatusForbidden, app.i18n.T("auth.csrfTokenMismatch"), nil, envelope.PermissionError)
			}
		}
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
	}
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
			return r.SendErrorEnvelope(fasthttp.StatusUnauthorized, app.i18n.T("auth.invalidOrExpiredSession"), nil, envelope.GeneralError)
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
		if sessUser, err := app.auth.ValidateSession(r); err != nil || sessUser.ID <= 0 {
			return r.RedirectURI("/portal/login", fasthttp.StatusSeeOther, nil, "")
		}
		return handler(r)
	}
}

// handlePortalLoginCode sends a customer sign-in code. The response never reveals whether the address exists.
func handlePortalLoginCode(r *fastglue.Request) error {
	var (
		app = r.Context.(*App)
		lcl = portalI18n(app, r)
		req portalLoginRequest
		ctx = context.Background()
	)
	if err := r.Decode(&req, "json"); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("errors.parsingRequest"), nil, envelope.InputError)
	}
	email := normalizePortalEmail(req.Email)
	if _, err := mail.ParseAddress(email); err != nil {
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
			return r.SendErrorEnvelope(fasthttp.StatusTooManyRequests, lcl.T("portal.tooManyCodeRequests"), nil, envelope.GeneralError)
		}
		if err := sendPortalLoginCode(app, email, portalLocale(app, r)); err != nil {
			if cleanupErr := releasePortalOTPSendScript.Run(ctx, app.redis, []string{portalOTPResendPrefix + email, portalOTPSendsPrefix + email}, reservation).Err(); cleanupErr != nil {
				app.lo.Error("error releasing failed portal code reservation", "error", cleanupErr)
			}
			app.lo.Error("error sending portal login code", "error", err)
			return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
		}
	}
	return r.SendEnvelope(map[string]any{"sent": true})
}

// handlePortalLoginVerify exchanges a customer sign-in code for the shared session.
func handlePortalLoginVerify(r *fastglue.Request) error {
	var (
		app = r.Context.(*App)
		lcl = portalI18n(app, r)
		req portalLoginRequest
		ctx = context.Background()
	)
	if err := r.Decode(&req, "json"); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("errors.parsingRequest"), nil, envelope.InputError)
	}
	email := normalizePortalEmail(req.Email)
	if _, err := mail.ParseAddress(email); err != nil {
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

	// Agent emails never get a customer session, even through the code flow.
	if agent, err := app.user.GetAgent(0, email); err == nil && agent.ID > 0 {
		return r.SendErrorEnvelope(fasthttp.StatusForbidden, lcl.T("portal.agentEmail"), nil, envelope.PermissionError)
	}

	user := umodels.User{Email: null.StringFrom(email), FirstName: portalContactFirstName(email)}
	if err := app.user.ResolveContact(&user, umodels.ContactReuse); err != nil {
		app.lo.Error("error resolving portal contact", "error", err)
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}
	contact, err := app.user.Get(user.ID, "", []string{umodels.UserTypeContact})
	if err != nil || !contact.Enabled {
		app.lo.Warn("portal login rejected for disabled or missing contact", "contact_id", user.ID)
		return r.SendErrorEnvelope(fasthttp.StatusForbidden, lcl.T("portal.accountDisabled"), nil, envelope.PermissionError)
	}

	dropLegacyPortalSession(r)
	if err := app.auth.SaveSession(portalSessionUser(contact), r); err != nil {
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}
	if err := app.auth.SetCSRFCookie(r); err != nil {
		app.lo.Error("error setting csrf cookie", "error", err)
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}
	app.lo.Info("portal login successful", "contact_id", contact.ID)
	return r.SendEnvelope(map[string]any{
		"user":        portalSessionUserJSON(app, contact),
		"redirect_to": portalReturnPath(r, req.Return),
	})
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
		return r.SendEnvelope(map[string]any{
			"authenticated": true,
			"user":          portalSessionUserJSON(app, agent),
			"redirect_to":   "/inboxes/assigned",
		})
	case umodels.UserTypeContact:
		contact, err := app.user.Get(sessUser.ID, "", []string{umodels.UserTypeContact})
		if err != nil && !userNotFound(err) {
			app.lo.Error("error loading contact session user", "error", err)
			return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, app.i18n.T("globals.messages.somethingWentWrong"), nil, envelope.GeneralError)
		}
		if err != nil || !contact.Enabled {
			app.auth.DestroySession(r)
			return r.SendEnvelope(map[string]any{"authenticated": false})
		}
		return r.SendEnvelope(map[string]any{
			"authenticated": true,
			"user":          portalSessionUserJSON(app, contact),
			"redirect_to":   "/portal",
		})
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
		ID:        u.ID,
		Email:     u.Email.String,
		FirstName: u.FirstName,
		LastName:  u.LastName,
		AvatarURL: u.AvatarURL.String,
		Type:      u.Type,
	}
}
