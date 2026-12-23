package main

import (
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	amodels "github.com/abhinavxd/libredesk/internal/auth/models"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/image"
	"github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
	"github.com/zerodha/simplesessions/v3"
)

const (
	authMethodAPIKey    = "api_key"
	authMethodSession   = "session"
	authMethodSignedURL = "signed_url"
	authMethodPublic    = "public"

	// rateLimitPaidKey holds the rule name a request was already charged for upstream of the router.
	rateLimitPaidKey = "rate_limit_paid"

	csrfTokenMismatchCode = "csrf_token_mismatch"
)

// authenticateUser handles both API key and session-based authentication.
func authenticateUser(r *fastglue.Request, app *App) (models.User, error) {
	var user models.User

	// Check for Authorization header first (API key authentication)
	apiKey, apiSecret, err := r.ParseAuthHeader(fastglue.AuthBasic | fastglue.AuthToken)
	if err == nil && len(apiKey) > 0 && len(apiSecret) > 0 {
		user, err = app.user.ValidateAPIKey(string(apiKey), string(apiSecret))
		if err != nil {
			return user, err
		}
		r.RequestCtx.SetUserValue("auth_method", authMethodAPIKey)
		return user, nil
	}

	// Help center custom code runs on its custom domain, so agent sessions are never honored there.
	if isHelpCenter, err := isHelpCenterHost(app, r); err != nil {
		return user, err
	} else if isHelpCenter {
		return user, envelope.NewError(envelope.GeneralError, app.i18n.T("auth.invalidOrExpiredSession"), nil)
	}

	if err := validateCSRF(r); err != nil {
		if len(r.RequestCtx.Request.Header.Cookie("libredesk_session")) == 0 {
			return user, envelope.NewError(envelope.GeneralError, app.i18n.T("auth.invalidOrExpiredSession"), nil)
		}
		return user, err
	}

	// Validate session and fetch user.
	sessUser, err := app.auth.ValidateSession(r)
	if err != nil || sessUser.ID <= 0 {
		if err != nil && err != simplesessions.ErrInvalidSession {
			app.lo.Error("error validating session", "error", err)
		}
		return user, envelope.NewError(envelope.GeneralError, app.i18n.T("auth.invalidOrExpiredSession"), nil)
	}

	// Get agent user from cache or load it. Contacts use the same session but must not
	// reach the agent API surface.
	if sessUser.Type != models.UserTypeAgent {
		return user, envelope.NewError(envelope.PermissionError, app.i18n.T("status.deniedPermission"), nil)
	}
	user, err = app.user.GetAgentCachedOrLoad(sessUser.ID)
	if err != nil {
		return user, err
	}

	// Destroy session if user is disabled.
	if !user.Enabled {
		if err := app.auth.DestroySession(r); err != nil {
			app.lo.Error("error destroying session", "error", err)
		}
		return user, envelope.NewError(envelope.PermissionError, app.i18n.T("user.accountDisabled"), nil)
	}

	if force2FAEnrollmentBlocked(r, app.consts.Load().(*constants), user) &&
		!allow2FAEnrollmentPath(string(r.RequestCtx.Method()), string(r.RequestCtx.Path())) {
		return user, twoFactorSetupRequiredError(app)
	}

	r.RequestCtx.SetUserValue("auth_method", authMethodSession)
	return user, nil
}

// tryAuth attempts to authenticate the user and add them to the context but doesn't enforce authentication.
// Handlers can check if user exists in context optionally.
// Supports both API key authentication (Authorization header) and session-based authentication.
func tryAuth(handler fastglue.FastRequestHandler) fastglue.FastRequestHandler {
	return func(r *fastglue.Request) error {
		app := r.Context.(*App)

		// Try to authenticate user using shared authentication logic, but don't return errors
		user, err := authenticateUser(r, app)
		if err != nil {
			if len(r.RequestCtx.Request.Header.Cookie("libredesk_session")) > 0 {
				if csrfErr := validateCSRF(r); csrfErr != nil {
					return sendErrorEnvelope(r, csrfErr)
				}
			}
			// Authentication failed, but this is optional, so continue without user
			return handler(r)
		}

		// Set user in context if authentication succeeded.
		r.RequestCtx.SetUserValue("user", amodels.User{
			ID:        user.ID,
			Email:     user.Email.String,
			FirstName: user.FirstName,
			LastName:  user.LastName,
			Type:      user.Type,
		})

		return handler(r)
	}
}

// checkCSRF keeps unauthenticated mutation routes on the same CSRF policy as authenticateUser.
func checkCSRF(handler fastglue.FastRequestHandler) fastglue.FastRequestHandler {
	return func(r *fastglue.Request) error {
		if err := validateCSRF(r); err != nil {
			return sendErrorEnvelope(r, err)
		}
		return handler(r)
	}
}

func validateCSRF(r *fastglue.Request) error {
	switch string(r.RequestCtx.Method()) {
	case http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch:
	default:
		return nil
	}

	app := r.Context.(*App)
	method := string(r.RequestCtx.Method())
	cookieToken := string(r.RequestCtx.Request.Header.Cookie("csrf_token"))
	hdrToken := string(r.RequestCtx.Request.Header.Peek("X-CSRFTOKEN"))
	if cookieToken == "" || hdrToken == "" || cookieToken != hdrToken {
		app.lo.Warn("csrf token mismatch", "method", method, "cookie_present", cookieToken != "", "header_present", hdrToken != "")
		return csrfTokenError(app)
	}
	if err := app.auth.ValidateCSRFToken(r); err != nil {
		app.lo.Warn("csrf token rejected", "method", method)
		return csrfTokenError(app)
	}

	source := string(r.RequestCtx.Request.Header.Peek("Origin"))
	if source == "" {
		source = string(r.RequestCtx.Request.Header.Peek("Referer"))
	}
	if source != "" && !sameOriginHost(app, source, r.RequestCtx.Host()) {
		app.lo.Warn("csrf origin mismatch", "method", method, "host", string(r.RequestCtx.Host()))
		return envelope.NewError(envelope.PermissionError, app.i18n.T("auth.csrfTokenMismatch"), nil)
	}
	return nil
}

func csrfTokenError(app *App) error {
	return envelope.NewError(envelope.PermissionError, app.i18n.T("auth.csrfTokenMismatch"), map[string]string{
		"code": csrfTokenMismatchCode,
	})
}

func sameOriginHost(app *App, source string, requestHost []byte) bool {
	u, err := url.Parse(strings.TrimSpace(source))
	if err != nil || u.Host == "" || len(requestHost) == 0 {
		return false
	}
	sourceHost := u.Hostname()
	requestHostname := hostWithoutPort(string(requestHost))
	if sourceHost == "" || requestHostname == "" {
		return false
	}
	if strings.EqualFold(sourceHost, requestHostname) {
		return true
	}
	if baseURL := app.consts.Load().(*constants).AppBaseURL; baseURL != "" {
		if base, err := url.Parse(baseURL); err == nil && base.Hostname() != "" && strings.EqualFold(sourceHost, base.Hostname()) {
			return true
		}
	}
	return isLoopbackHost(sourceHost) && isLoopbackHost(requestHostname)
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func hasJSONContentType(r *fastglue.Request) bool {
	mediaType, _, err := mime.ParseMediaType(string(r.RequestCtx.Request.Header.ContentType()))
	return err == nil && strings.EqualFold(mediaType, "application/json")
}

// auth validates the session or API key and adds the user to the request context.
// Supports both API key authentication (Authorization header) and session-based authentication.
func auth(handler fastglue.FastRequestHandler) fastglue.FastRequestHandler {
	return func(r *fastglue.Request) error {
		var app = r.Context.(*App)

		// Authenticate user using shared authentication logic
		user, err := authenticateUser(r, app)
		if err != nil {
			if envErr, ok := err.(envelope.Error); ok {
				if envErr.ErrorType == envelope.PermissionError {
					return r.SendErrorEnvelope(http.StatusForbidden, envErr.Message, envErr.Data, envelope.PermissionError)
				}
				return r.SendErrorEnvelope(http.StatusUnauthorized, envErr.Message, nil, envelope.GeneralError)
			}
			return sendErrorEnvelope(r, err)
		}

		// Set user in the request context.
		r.RequestCtx.SetUserValue("user", amodels.User{
			ID:        user.ID,
			Email:     user.Email.String,
			FirstName: user.FirstName,
			LastName:  user.LastName,
			Type:      user.Type,
		})

		return handler(r)
	}
}

// perm checks if the user has the required permission to access the endpoint.
// Supports both API key authentication (Authorization header) and session-based authentication.
func perm(handler fastglue.FastRequestHandler, perm string) fastglue.FastRequestHandler {
	return func(r *fastglue.Request) error {
		var app = r.Context.(*App)

		// Authenticate user using shared authentication logic
		user, err := authenticateUser(r, app)
		if err != nil {
			if envErr, ok := err.(envelope.Error); ok {
				if envErr.ErrorType == envelope.PermissionError {
					return r.SendErrorEnvelope(http.StatusForbidden, envErr.Message, envErr.Data, envelope.PermissionError)
				}
				return r.SendErrorEnvelope(http.StatusUnauthorized, envErr.Message, nil, envelope.GeneralError)
			}
			return sendErrorEnvelope(r, err)
		}

		// Split the permission string into object and action and enforce it.
		parts := strings.Split(perm, ":")
		if len(parts) != 2 {
			return r.SendErrorEnvelope(http.StatusInternalServerError, app.i18n.T("validation.invalidPermission"), nil, envelope.GeneralError)
		}
		object, action := parts[0], parts[1]
		ok, err := app.authz.Enforce(user, object, action)
		if err != nil {
			app.lo.Error("error checking permission", "error", err)
			return r.SendErrorEnvelope(http.StatusInternalServerError, app.i18n.T("globals.messages.somethingWentWrong"), nil, envelope.GeneralError)
		}
		if !ok {
			return r.SendErrorEnvelope(http.StatusForbidden, app.i18n.T("status.deniedPermission"), nil, envelope.PermissionError)
		}

		// Set user in the request context.
		r.RequestCtx.SetUserValue("user", amodels.User{
			ID:        user.ID,
			Email:     user.Email.String,
			FirstName: user.FirstName,
			LastName:  user.LastName,
			Type:      user.Type,
		})

		return handler(r)
	}
}

// authPage ensures the user is logged in; otherwise, redirects to the login page.
func authPage(handler fastglue.FastRequestHandler) fastglue.FastRequestHandler {
	return func(r *fastglue.Request) error {
		app := r.Context.(*App)
		if isHelpCenter, err := isHelpCenterHost(app, r); err != nil {
			return sendErrorEnvelope(r, err)
		} else if isHelpCenter {
			fastglue.NotFoundHandler(r.RequestCtx)
			return nil
		}

		user, err := validatePageSession(r, app)
		if err != nil {
			return r.SendErrorEnvelope(http.StatusUnauthorized, app.i18n.T("globals.messages.somethingWentWrong"), nil, envelope.GeneralError)
		}

		// User is authenticated.
		if user.ID > 0 {
			consts := app.consts.Load().(*constants)
			if consts.Force2FAAdmins || consts.Force2FAAgents || consts.Force2FAAll {
				var (
					fullUser models.User
					err      error
				)
				switch user.Type {
				case models.UserTypeAgent:
					fullUser, err = app.user.GetAgentCachedOrLoad(user.ID)
				case models.UserTypeContact:
					fullUser, err = app.user.Get(user.ID, "", []string{models.UserTypeContact})
				}
				if err != nil {
					return sendErrorEnvelope(r, err)
				}
				if force2FAEnrollmentBlocked(r, consts, fullUser) &&
					!allow2FAEnrollmentPath(string(r.RequestCtx.Method()), string(r.RequestCtx.Path())) {
					nextURI := r.RequestCtx.RequestURI()
					target := "/account/profile"
					if fullUser.Type == models.UserTypeContact {
						target = "/portal"
					}
					return r.RedirectURI(target, fasthttp.StatusFound, map[string]any{
						"setup2fa": "1",
						"next":     string(nextURI),
					}, "")
				}
			}
			return handler(r)
		}

		nextURI := r.RequestCtx.QueryArgs().Peek("next")
		if len(nextURI) == 0 {
			nextURI = r.RequestCtx.RequestURI()
		}
		return r.RedirectURI("/", fasthttp.StatusFound, map[string]any{
			"next": string(nextURI),
		}, "")
	}
}

// notAuthPage allows access only if the user is not authenticated; otherwise, redirects to the user inbox.
func notAuthPage(handler fastglue.FastRequestHandler) fastglue.FastRequestHandler {
	return func(r *fastglue.Request) error {
		app := r.Context.(*App)
		if isHelpCenter, err := isHelpCenterHost(app, r); err != nil {
			return sendErrorEnvelope(r, err)
		} else if isHelpCenter {
			fastglue.NotFoundHandler(r.RequestCtx)
			return nil
		}

		user, err := validatePageSession(r, app)
		if err != nil {
			return r.SendErrorEnvelope(http.StatusUnauthorized, app.i18n.T("auth.invalidOrExpiredSessionClearCookie"), nil, envelope.GeneralError)
		}

		if user.ID != 0 {
			nextURI := string(r.RequestCtx.QueryArgs().Peek("next"))
			if user.Type == models.UserTypeContact {
				nextURI = "/portal"
			} else if nextURI == "" {
				nextURI = "/inboxes/assigned"
			}
			return r.RedirectURI(nextURI, fasthttp.StatusFound, nil, "")
		}
		return handler(r)
	}
}

// rateLimit applies rate limiting for the given rule name.
func rateLimit(handler fastglue.FastRequestHandler, ruleName string) fastglue.FastRequestHandler {
	return func(r *fastglue.Request) error {
		app := r.Context.(*App)
		if r.RequestCtx.UserValue(rateLimitPaidKey) != ruleName {
			if err := app.rateLimit.Check(r.RequestCtx, ruleName); err != nil {
				return err
			}
		}
		return handler(r)
	}
}

// authOrSignedURL allows access if user is authenticated OR if URL has valid signature.
// Used for media endpoints that support both access methods.
func authOrSignedURL(handler fastglue.FastRequestHandler) fastglue.FastRequestHandler {
	return func(r *fastglue.Request) error {
		app := r.Context.(*App)

		// First, try to authenticate normally.
		user, err := authenticateUser(r, app)
		if err == nil && user.ID > 0 {
			r.RequestCtx.SetUserValue("user", amodels.User{
				ID:        user.ID,
				Email:     user.Email.String,
				FirstName: user.FirstName,
				LastName:  user.LastName,
				Type:      user.Type,
			})
			r.RequestCtx.SetUserValue("auth_method", authMethodSession)
			return handler(r)
		}

		// Authentication failed, check for signed URL, parse signature and expiry from query params.
		validator := app.media.SignedURLValidator()
		sig := string(r.RequestCtx.QueryArgs().Peek("sig"))
		expStr := string(r.RequestCtx.QueryArgs().Peek("exp"))

		// No signature (or store doesn't support them) - let the handler through without
		// a user; it serves public media and rejects private media.
		if validator == nil || sig == "" || expStr == "" {
			if err := app.rateLimit.Check(r.RequestCtx, "media"); err != nil {
				return err
			}
			r.RequestCtx.SetUserValue("auth_method", authMethodPublic)
			return handler(r)
		}

		exp, err := strconv.ParseInt(expStr, 10, 64)
		if err != nil {
			return r.SendErrorEnvelope(http.StatusBadRequest, app.i18n.T("globals.messages.somethingWentWrong"), nil, envelope.InputError)
		}

		// Get the UUID from the route.
		uuid := r.RequestCtx.UserValue("uuid").(string)

		// Strip thumb prefix for signature validation (thumbnails use the same signature as the original).
		signatureUUID := strings.TrimPrefix(uuid, image.ThumbPrefix)

		// Validate signature.
		if !validator(signatureUUID, sig, exp) {
			return r.SendErrorEnvelope(http.StatusForbidden, app.i18n.T("media.invalidOrExpiredURL"), nil, envelope.PermissionError)
		}

		// Mark as signed URL access (no user context).
		r.RequestCtx.SetUserValue("auth_method", authMethodSignedURL)
		return handler(r)
	}
}

// validatePageSession returns the session user and clears a revoked or expired session.
// Contact sessions are left untouched: the SPA routes them to the portal.
func validatePageSession(r *fastglue.Request, app *App) (models.User, error) {
	user, err := app.auth.ValidateSession(r)
	if err == nil && user.ID > 0 && user.Type == models.UserTypeAgent {
		agent, lookupErr := app.user.GetAgentCachedOrLoad(user.ID)
		if lookupErr != nil {
			if e, ok := lookupErr.(envelope.Error); ok && e.ErrorType == envelope.NotFoundError {
				err = simplesessions.ErrInvalidSession
			} else {
				return models.User{}, lookupErr
			}
		} else if !agent.Enabled {
			err = simplesessions.ErrInvalidSession
		}
	}
	if err == nil {
		return user, nil
	}
	if err != simplesessions.ErrInvalidSession {
		app.lo.Error("error validating session", "error", err)
		return user, err
	}
	if err := app.auth.DestroySession(r); err != nil {
		app.lo.Error("error destroying session", "error", err)
	}
	return models.User{}, nil
}

func sessionLogin(handler fastglue.FastRequestHandler) fastglue.FastRequestHandler {
	return func(r *fastglue.Request) error {
		app := r.Context.(*App)
		app.sessionsMu.RLock()
		defer app.sessionsMu.RUnlock()
		return handler(r)
	}
}

func sessionChange(handler fastglue.FastRequestHandler) fastglue.FastRequestHandler {
	return func(r *fastglue.Request) error {
		app := r.Context.(*App)
		app.sessionsMu.Lock()
		defer app.sessionsMu.Unlock()
		return handler(r)
	}
}
