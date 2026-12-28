package main

import (
	"time"

	amodels "github.com/abhinavxd/libredesk/internal/auth/models"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/httputil"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
)

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Audience string `json:"audience"`
}

// handleLogin logs in the user and returns the user.
func handleLogin(r *fastglue.Request) error {
	var (
		app      = r.Context.(*App)
		loginReq loginRequest
	)
	if !hasJSONContentType(r) {
		return r.SendErrorEnvelope(fasthttp.StatusUnsupportedMediaType, app.i18n.T("errors.parsingRequest"), nil, envelope.InputError)
	}

	if localLoginDisabledInConfig() {
		oidcProviders, err := app.oidc.GetAll()
		if err != nil {
			return sendErrorEnvelope(r, err)
		}
		if !isLocalLoginEnabled(oidcProviders) {
			return r.SendErrorEnvelope(fasthttp.StatusForbidden, app.i18n.T("auth.localLoginDisabled"), nil, envelope.PermissionError)
		}
		app.lo.Warn("local login is disabled in config but no OIDC provider is enabled, allowing password login")
	}

	// Decode JSON request.
	if err := r.Decode(&loginReq, "json"); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("errors.parsingRequest"), nil, envelope.InputError)
	}

	if loginReq.Audience != "" && loginReq.Audience != "agent" && loginReq.Audience != "portal" {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("globals.messages.badRequest"), nil, envelope.InputError)
	}

	if loginReq.Email == "" || loginReq.Password == "" {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("globals.messages.badRequest"), nil, envelope.InputError)
	}

	// A locked account is rejected before bcrypt, so a locked account costs the same
	// whether or not it exists.
	if locked, retryAfter := checkLoginLocked(app, loginReq.Email); locked {
		return sendLoginLocked(app, r, retryAfter)
	}

	// Verify email and password.
	user, err := app.user.VerifyPassword(loginReq.Email, []byte(loginReq.Password))
	if err != nil {
		// Only credential failures are the user's; a database or other server error must not
		// burn the account's attempt budget or lock people out during an outage.
		if envErr, ok := err.(envelope.Error); ok && envErr.ErrorType == envelope.InputError {
			if locked, retryAfter := recordLoginFailure(app, loginReq.Email); locked {
				return sendLoginLocked(app, r, retryAfter)
			}
		}
		return sendErrorEnvelope(r, err)
	}
	clearLoginFailures(app, loginReq.Email)

	// Check if user is enabled.
	if !user.Enabled {
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("user.accountDisabled"), nil))
	}

	switch loginReq.Audience {
	case "agent":
		if user.Type != umodels.UserTypeAgent {
			return r.SendErrorEnvelope(fasthttp.StatusForbidden, app.i18n.T("auth.useCustomerSignIn"), nil, envelope.PermissionError)
		}
	case "portal":
		if user.Type != umodels.UserTypeContact {
			return r.SendErrorEnvelope(fasthttp.StatusForbidden, app.i18n.T("auth.useAgentSignIn"), nil, envelope.PermissionError)
		}
	}

	if user.TOTPEnabled {
		token, err := createTOTPChallenge(app, user.ID, user.Type, "")
		if err != nil {
			app.lo.Error("error creating two-factor challenge", "user_id", user.ID, "error", err)
			return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
		}
		return r.SendEnvelope(map[string]any{"two_factor_required": true, "challenge": token})
	}

	consts := app.consts.Load().(*constants)
	if force2FARequired(consts, user) {
		deadline := enrollmentDeadline(consts)
		if deadline > time.Now().Unix() {
			return completeGraceSessionLogin(app, r, user, deadline)
		}
		return completeRestrictedSessionLogin(app, r, user, "")
	}

	return completeSessionLogin(app, r, user)
}

// completeSessionLogin saves the session and records the login after every factor has passed.
func completeSessionLogin(app *App, r *fastglue.Request, user umodels.User) error {
	if err := saveSessionLogin(app, r, user); err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(user)
}

func completeGraceSessionLogin(app *App, r *fastglue.Request, user umodels.User, deadline int64) error {
	if err := saveSessionLogin(app, r, user); err != nil {
		return sendErrorEnvelope(r, err)
	}
	if err := write2FAEnrollmentDeadline(app, r, deadline); err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(map[string]any{
		"user":             user,
		"two_factor_grace": true,
		"deadline":         deadline,
		"redirect_to":      "",
	})
}

func completeRestrictedSessionLogin(app *App, r *fastglue.Request, user umodels.User, next string) error {
	if err := saveSessionLogin(app, r, user); err != nil {
		return sendErrorEnvelope(r, err)
	}
	deadline := enrollmentDeadline(app.consts.Load().(*constants))
	if err := write2FAEnrollmentPending(app, r, deadline); err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(map[string]any{
		"two_factor_setup_required": true,
		"redirect_to":               next,
		"deadline":                  deadline,
	})
}

func saveSessionLogin(app *App, r *fastglue.Request, user umodels.User) error {
	sid, err := app.auth.SaveSession(amodels.User{
		ID:        user.ID,
		Email:     user.Email.String,
		FirstName: user.FirstName,
		LastName:  user.LastName,
		Type:      user.Type,
	}, r)
	if err != nil {
		return envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	if err := app.auth.RotateCSRFCookieForSession(r, sid); err != nil {
		app.lo.Error("error rotating csrf cookie", "error", err)
		return envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil)
	}

	// Update last login time.
	if err := app.user.UpdateLastLoginAt(user.ID); err != nil {
		return err
	}

	if user.Type == umodels.UserTypeAgent {
		app.user.InvalidateAgentCache(user.ID)

		// Insert activity log.
		ip := httputil.ClientIP(r.RequestCtx, app.clientIPHeader)
		if err := app.activityLog.Login(user.ID, user.Email.String, ip); err != nil {
			app.lo.Error("error creating login activity log", "error", err)
		}
	}

	return nil
}

// handleLogout logs out the user and redirects to the dashboard.
func handleLogout(r *fastglue.Request) error {
	var (
		app   = r.Context.(*App)
		auser = r.RequestCtx.UserValue("user").(amodels.User)
		ip    = httputil.ClientIP(r.RequestCtx, app.clientIPHeader)
	)

	// Insert activity log for agents only; contacts have no agent activity feed.
	if auser.Type == umodels.UserTypeAgent {
		if err := app.activityLog.Logout(auser.ID, auser.Email, ip); err != nil {
			app.lo.Error("error creating logout activity log", "error", err)
		}
	}
	// Drop widget credentials minted for this shared contact session.
	if auser.Type == umodels.UserTypeContact {
		if token := string(r.RequestCtx.Request.Header.Cookie("libredesk_session")); token != "" {
			if err := deletePortalWidgetSessions(app, portalSharedWidgetKey(token)); err != nil {
				app.lo.Error("error revoking contact widget session", "error", err)
			}
		}
	}

	if err := app.auth.DestroySession(r); err != nil {
		app.lo.Error("error destroying session", "error", err)
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}
	if auser.Type == umodels.UserTypeContact && app.portalHub != nil {
		app.portalHub.KickContact(auser.ID)
	}
	return r.SendEnvelope(true)
}
