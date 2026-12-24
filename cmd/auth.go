package main

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"

	auth_ "github.com/abhinavxd/libredesk/internal/auth"
	amodels "github.com/abhinavxd/libredesk/internal/auth/models"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/httputil"
	"github.com/abhinavxd/libredesk/internal/stringutil"
	"github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/valyala/fasthttp"
	"github.com/volatiletech/null/v9"
	"github.com/zerodha/fastglue"
	"golang.org/x/oauth2"
)

const (
	oidcErrLoginFailed      = "oidc_login_failed"
	oidcErrSessionExpired   = "oidc_session_expired"
	oidcErrInvalidClient    = "oidc_invalid_client"
	oidcErrAccessDenied     = "oidc_access_denied"
	oidcErrNoAccount        = "oidc_no_account"
	oidcErrAccountDisabled  = "oidc_account_disabled"
	oidcErrEmailNotVerified = "oidc_email_not_verified"
	oidcErrPendingApproval  = "oidc_pending_approval"
	oidcErrRequestRejected  = "oidc_request_rejected"
	oidcErrRoleMismatch     = "oidc_role_mismatch"

	agentOIDCStatePrefix = "agent-"
	oidcRoleSessKey      = "oidc_role"
	oidcRoleAgent        = "agent"
	oidcRolePortal       = "portal"
)

var (
	oidcStateSessKey    = "oidc_state"
	oidcNonceSessKey    = "oidc_nonce"
	oidcNextSessKey     = "oidc_next"
	oidcVerifierSessKey = "oidc_code_verifier"
)

// handleCSRFCookie issues or refreshes the signed CSRF cookie for the request's session scope.
func handleCSRFCookie(r *fastglue.Request) error {
	app := r.Context.(*App)
	r.RequestCtx.Response.Header.Set("Cache-Control", "no-store")
	if err := app.auth.SetCSRFCookie(r); err != nil {
		app.lo.Error("error setting csrf cookie", "error", err)
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}
	return r.SendEnvelope(true)
}

// handleOIDCLogin redirects to the OIDC provider for login.
func handleOIDCLogin(r *fastglue.Request) error {
	var (
		app             = r.Context.(*App)
		next            = string(r.RequestCtx.QueryArgs().Peek("next"))
		providerID, err = strconv.Atoi(r.RequestCtx.UserValue("id").(string))
	)
	if err != nil {
		app.lo.Debug("error parsing provider id", "error", err)
		return redirectLoginError(r, oidcErrLoginFailed, next)
	}

	// The nonce binds the ID token to this login attempt, preventing replay.
	nonce, err := stringutil.RandomAlphanumeric(32)
	if err != nil {
		app.lo.Error("error generating nonce", "error", err)
		return redirectLoginError(r, oidcErrLoginFailed, next)
	}
	// The state prefix identifies the agent flow before the callback reads session values.
	state := agentOIDCStatePrefix + nonce
	codeVerifier := oauth2.GenerateVerifier()

	sessionValues := map[string]any{
		oidcStateSessKey:    state,
		oidcNonceSessKey:    nonce,
		oidcVerifierSessKey: codeVerifier,
		oidcRoleSessKey:     oidcRoleAgent,
		// For redirecting after login
		oidcNextSessKey: next,
	}

	authURL, err := app.auth.LoginURL(providerID, state, nonce, codeVerifier)
	if err != nil {
		app.lo.Error("error getting oidc login url", "provider_id", providerID, "error", err)
		return redirectLoginError(r, oidcErrLoginFailed, next)
	}
	sid, err := app.auth.SetSessionValues(r, sessionValues)
	if err != nil {
		app.lo.Error("error saving state in session", "error", err)
		return redirectLoginError(r, oidcErrLoginFailed, next)
	}
	if sid != "" {
		if err := app.auth.RotateCSRFCookieForSession(r, sid); err != nil {
			app.lo.Error("error rotating csrf cookie", "error", err)
			return redirectLoginError(r, oidcErrLoginFailed, next)
		}
	}
	app.lo.Debug("redirecting to oidc provider for login", "provider_id", providerID)
	return r.Redirect(authURL, fasthttp.StatusFound, nil, "")
}

// handleOIDCCallback receives the redirect callback from the OIDC provider and completes the handshake.
func handleOIDCCallback(r *fastglue.Request) error {
	var (
		app             = r.Context.(*App)
		code            = string(r.RequestCtx.QueryArgs().Peek("code"))
		state           = string(r.RequestCtx.QueryArgs().Peek("state"))
		providerID, err = strconv.Atoi(r.RequestCtx.UserValue("id").(string))
		ip              = httputil.ClientIP(r.RequestCtx, app.clientIPHeader)
	)
	// Flows started from the customer portal login page finish there.
	if strings.HasPrefix(state, portalOIDCStatePrefix) {
		return handlePortalOIDCCallback(r)
	}

	next, _ := app.auth.GetSessionValue(r, oidcNextSessKey)
	nextStr, _ := next.(string)

	if err != nil {
		app.lo.Debug("OIDC callback rejected: invalid provider ID", "error", err)
		return redirectLoginError(r, oidcErrLoginFailed, nextStr)
	}
	if !strings.HasPrefix(state, agentOIDCStatePrefix) {
		app.lo.Warn("OIDC login rejected: callback is not an agent flow", "provider_id", providerID, "ip", ip)
		return redirectLoginError(r, oidcErrSessionExpired, nextStr)
	}
	role, err := app.auth.GetSessionValue(r, oidcRoleSessKey)
	if err != nil || role != oidcRoleAgent {
		app.lo.Warn("OIDC login rejected: session is not an agent flow", "provider_id", providerID, "ip", ip)
		return redirectLoginError(r, oidcErrSessionExpired, nextStr)
	}

	app.lo.Debug("oidc callback received", "provider_id", providerID, "has_code", code != "")

	// Providers redirect back with an error param instead of a code when the handshake fails on their side (RFC 6749 4.1.2.1).
	if oauthErr := string(r.RequestCtx.QueryArgs().Peek("error")); oauthErr != "" {
		desc := string(r.RequestCtx.QueryArgs().Peek("error_description"))
		if oauthErr == "access_denied" {
			app.lo.Warn("oidc sign-in cancelled or denied at provider", "provider_id", providerID, "description", desc)
			return redirectLoginError(r, oidcErrAccessDenied, nextStr)
		}
		app.lo.Error("oidc provider returned an error on callback", "provider_id", providerID, "oauth_error", oauthErr, "description", desc)
		return redirectLoginError(r, oidcErrLoginFailed, nextStr)
	}

	// Compare the state from the session with the state from the query.
	sessionState, err := app.auth.GetSessionValue(r, oidcStateSessKey)
	if err != nil {
		app.lo.Error("error getting oidc state from session, the session cookie may be missing or expired", "provider_id", providerID, "error", err)
		return redirectLoginError(r, oidcErrSessionExpired, nextStr)
	}
	if state != sessionState {
		app.lo.Warn("OIDC login rejected: state mismatch, session may have expired", "provider_id", providerID, "ip", ip)
		return redirectLoginError(r, oidcErrSessionExpired, nextStr)
	}

	sessionNonce, err := app.auth.GetSessionValue(r, oidcNonceSessKey)
	if err != nil {
		app.lo.Error("error getting oidc nonce from session", "provider_id", providerID, "error", err)
		return redirectLoginError(r, oidcErrSessionExpired, nextStr)
	}
	sessionVerifier, err := app.auth.GetSessionValue(r, oidcVerifierSessKey)
	if err != nil {
		app.lo.Error("error getting oidc code verifier from session", "provider_id", providerID, "error", err)
		return redirectLoginError(r, oidcErrSessionExpired, nextStr)
	}
	nonceStr, _ := sessionNonce.(string)
	verifierStr, _ := sessionVerifier.(string)
	if verifierStr == "" {
		return redirectLoginError(r, oidcErrSessionExpired, nextStr)
	}

	_, claims, err := app.auth.ExchangeOIDCToken(r.RequestCtx, providerID, code, verifierStr, nonceStr)
	if err != nil {
		if errors.Is(err, auth_.ErrOIDCInvalidClient) {
			return redirectLoginError(r, oidcErrInvalidClient, nextStr)
		}
		if errors.Is(err, auth_.ErrOIDCEmailNotVerified) {
			return redirectLoginError(r, oidcErrEmailNotVerified, nextStr)
		}
		return redirectLoginError(r, oidcErrLoginFailed, nextStr)
	}

	email := strings.ToLower(strings.TrimSpace(claims.Email))
	if !stringutil.ValidEmail(email) || len(email) > 320 {
		app.lo.Warn("oidc login rejected because the email claim is not usable", "provider_id", providerID)
		return redirectLoginError(r, oidcErrNoAccount, nextStr)
	}

	user, err := app.user.GetAgent(0, email)
	if err != nil {
		if !userNotFound(err) {
			return redirectLoginError(r, oidcErrLoginFailed, nextStr)
		}
		account, accountErr := app.user.GetContactOrVisitor(0, email)
		if accountErr == nil {
			app.lo.Warn("oidc email belongs to a non-agent account", "provider_id", providerID, "account_type", account.Type)
			return redirectLoginError(r, oidcErrRoleMismatch, nextStr)
		}
		if !userNotFound(accountErr) {
			return redirectLoginError(r, oidcErrLoginFailed, nextStr)
		}

		firstName, lastName := ssoAccessNames(claims, email)
		verified := claims.EmailVerified != nil && *claims.EmailVerified
		provider, providerErr := app.oidc.Get(providerID)
		if providerErr != nil {
			app.lo.Error("error loading SSO provider during agent login", "provider_id", providerID, "error", providerErr)
			return redirectLoginError(r, oidcErrLoginFailed, nextStr)
		}
		provisioned := !provider.RequireApproval
		provisionRoleID := null.Int{}
		if provider.RequireApproval {
			entry, allowed, allowErr := app.user.LookupSSOAllowedDomain(ssoAccessEmailDomain(email))
			if allowErr != nil {
				app.lo.Error("error checking SSO allowlist during agent login", "provider_id", providerID, "error", allowErr)
				return redirectLoginError(r, oidcErrLoginFailed, nextStr)
			}
			if allowed && (!entry.RequireEmailVerified || verified) {
				provisionRoleID = entry.RoleID
				provisioned = true
			}
		}
		if provisioned {
			request, provisionErr := app.user.ProvisionSSOAccountFromAllowlist(
				email, firstName, lastName, models.SSOAccessSourceAgent, providerID, provider.Name,
				verified, provisionRoleID,
			)
			switch {
			case provisionErr == nil:
				app.lo.Info("SSO agent provisioned", "provider_id", providerID, "user_id", request.CreatedUserID.Int)
				user, err = app.user.GetAgent(0, email)
				if err != nil {
					app.lo.Error("error loading provisioned agent", "provider_id", providerID, "email", email, "error", err)
					return redirectLoginError(r, oidcErrLoginFailed, nextStr)
				}
			case isSSOAccessConflict(provisionErr):
				user, err = app.user.GetAgent(0, email)
				if err != nil {
					if userNotFound(err) {
						account, accountErr := app.user.GetContactOrVisitor(0, email)
						if accountErr == nil {
							app.lo.Warn("oidc email belongs to a non-agent account", "provider_id", providerID, "account_type", account.Type)
							return redirectLoginError(r, oidcErrRoleMismatch, nextStr)
						}
						if !userNotFound(accountErr) {
							app.lo.Error("error resolving account after provisioning conflict", "provider_id", providerID, "email", email, "error", accountErr)
							return redirectLoginError(r, oidcErrLoginFailed, nextStr)
						}
					}
					app.lo.Error("error resolving agent after provisioning conflict", "provider_id", providerID, "email", email, "error", err)
					return redirectLoginError(r, oidcErrLoginFailed, nextStr)
				}
			default:
				app.lo.Error("error provisioning SSO agent", "provider_id", providerID, "email", email, "error", provisionErr)
				return redirectLoginError(r, oidcErrLoginFailed, nextStr)
			}
		}
		if !provisioned {
			request, created, err := app.user.CreateSSOAccessRequest(
				email, firstName, lastName, models.SSOAccessSourceAgent, providerID,
				provider.Name, verified,
			)
			if err != nil {
				return redirectLoginError(r, oidcErrLoginFailed, nextStr)
			}
			if created {
				app.lo.Info("SSO access request created", "request_id", request.ID, "email", email)
				notifySSOAccessRequest(app, request)
			}
			switch request.Status {
			case models.SSOAccessStatusPending:
				app.lo.Warn("oidc login waiting for access approval", "provider_id", providerID, "email", email)
				return redirectLoginError(r, oidcErrPendingApproval, nextStr)
			case models.SSOAccessStatusRejected:
				app.lo.Warn("oidc login rejected by an administrator", "provider_id", providerID, "email", email)
				return redirectLoginError(r, oidcErrRequestRejected, nextStr)
			case models.SSOAccessStatusApproved:
				app.lo.Error("approved SSO access request has no matching account", "provider_id", providerID, "request_id", request.ID, "email", email)
				return redirectLoginError(r, oidcErrNoAccount, nextStr)
			}
		}
	}

	if !user.Enabled {
		app.lo.Warn("oidc login rejected for disabled account", "provider_id", providerID, "user_id", user.ID)
		return redirectLoginError(r, oidcErrAccountDisabled, nextStr)
	}
	// Only agents can log in; GetAgent also resolves ai_assistant identity users.
	if user.Type != models.UserTypeAgent {
		app.lo.Warn("oidc login rejected for non-agent user", "provider_id", providerID, "user_id", user.ID)
		return redirectLoginError(r, oidcErrNoAccount, nextStr)
	}
	if user.TOTPEnabled {
		token, err := createTOTPChallenge(app, user.ID, user.Type, nextStr)
		if err != nil {
			app.lo.Error("error creating oidc two-factor challenge", "user_id", user.ID, "error", err)
			return redirectLoginError(r, oidcErrLoginFailed, nextStr)
		}
		args := map[string]any{"two_factor_challenge": token}
		if nextStr != "" {
			args["next"] = nextStr
		}
		return r.RedirectURI("/", fasthttp.StatusFound, args, "")
	}

	sid, err := app.auth.SaveSession(amodels.User{
		ID:        user.ID,
		Email:     user.Email.String,
		FirstName: user.FirstName,
		LastName:  user.LastName,
		Type:      user.Type,
	}, r)
	if err != nil {
		return redirectLoginError(r, oidcErrLoginFailed, nextStr)
	}
	if err := app.auth.RotateCSRFCookieForSession(r, sid); err != nil {
		app.lo.Error("error rotating csrf cookie", "error", err)
		return redirectLoginError(r, oidcErrLoginFailed, nextStr)
	}

	restricted2FA := false
	consts := app.consts.Load().(*constants)
	if force2FARequired(consts, user) && !user.TOTPEnabled {
		deadline := enrollmentDeadline(consts)
		if deadline > time.Now().Unix() {
			if err := write2FAEnrollmentDeadline(app, r, deadline); err != nil {
				return redirectLoginError(r, oidcErrLoginFailed, nextStr)
			}
		} else {
			if err := write2FAEnrollmentPending(app, r, deadline); err != nil {
				return redirectLoginError(r, oidcErrLoginFailed, nextStr)
			}
			restricted2FA = true
		}
	}

	if err := app.user.UpdateLastLoginAt(user.ID); err != nil {
		app.lo.Error("error updating last login at for oidc login", "user_id", user.ID, "error", err)
	}

	app.user.InvalidateAgentCache(user.ID)

	// Insert activity log.
	if err := app.activityLog.Login(user.ID, user.Email.String, ip); err != nil {
		app.lo.Error("error creating login activity log", "error", err)
	}

	app.lo.Info("oidc login successful", "provider_id", providerID, "user_id", user.ID, "email", user.Email.String)

	redirectURL := "/"
	if nextStr != "" {
		redirectURL = nextStr
	}
	if restricted2FA {
		redirectURL = "/account/profile?setup2fa=1"
		if nextStr != "" {
			redirectURL += "&next=" + url.QueryEscape(nextStr)
		}
	}

	return r.RedirectURI(redirectURL, fasthttp.StatusFound, nil, "")
}

func redirectLoginError(r *fastglue.Request, code, next string) error {
	args := map[string]any{"error": code}
	if next != "" {
		args["next"] = next
	}
	return r.RedirectURI("/", fasthttp.StatusFound, args, "")
}
