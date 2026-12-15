package main

import (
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
}

// handleLogin logs in the user and returns the user.
func handleLogin(r *fastglue.Request) error {
	var (
		app      = r.Context.(*App)
		loginReq loginRequest
	)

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

	if loginReq.Email == "" || loginReq.Password == "" {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("globals.messages.badRequest"), nil, envelope.InputError)
	}

	// Verify email and password.
	user, err := app.user.VerifyPassword(loginReq.Email, []byte(loginReq.Password))
	if err != nil {
		return sendErrorEnvelope(r, err)
	}

	// Check if user is enabled.
	if !user.Enabled {
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("user.accountDisabled"), nil))
	}

	if user.TOTPEnabled {
		token, err := createTOTPChallenge(app, user.ID, user.Type, "")
		if err != nil {
			app.lo.Error("error creating two-factor challenge", "user_id", user.ID, "error", err)
			return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
		}
		return r.SendEnvelope(map[string]any{"two_factor_required": true, "challenge": token})
	}

	return completeSessionLogin(app, r, user)
}

// completeSessionLogin saves the session and records the login after every factor has passed.
func completeSessionLogin(app *App, r *fastglue.Request, user umodels.User) error {
	if err := app.auth.SaveSession(amodels.User{
		ID:        user.ID,
		Email:     user.Email.String,
		FirstName: user.FirstName,
		LastName:  user.LastName,
		Type:      user.Type,
	}, r); err != nil {
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}
	// Set CSRF cookie if not already set.
	if err := app.auth.SetCSRFCookie(r); err != nil {
		app.lo.Error("error setting csrf cookie", "error", err)
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}

	// Update last login time.
	if err := app.user.UpdateLastLoginAt(user.ID); err != nil {
		return sendErrorEnvelope(r, err)
	}

	if user.Type == umodels.UserTypeAgent {
		app.user.InvalidateAgentCache(user.ID)

		// Insert activity log.
		ip := httputil.ClientIP(r.RequestCtx, app.clientIPHeader)
		if err := app.activityLog.Login(user.ID, user.Email.String, ip); err != nil {
			app.lo.Error("error creating login activity log", "error", err)
		}
	}

	return r.SendEnvelope(user)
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
	return r.SendEnvelope(true)
}
