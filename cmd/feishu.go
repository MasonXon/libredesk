package main

import (
	"crypto/subtle"
	"errors"
	"strconv"

	amodels "github.com/abhinavxd/libredesk/internal/auth/models"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/feishu"
	fmodels "github.com/abhinavxd/libredesk/internal/feishu/models"
	"github.com/abhinavxd/libredesk/internal/stringutil"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
)

const (
	feishuOAuthStateSessKey = "feishu_oauth_state"
	feishuOAuthAppIDSessKey = "feishu_oauth_app_id"
)

func handleGetFeishuApp(r *fastglue.Request) error {
	app := r.Context.(*App)
	out, err := app.feishu.GetAdminApp()
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(out)
}

func handleSaveFeishuApp(r *fastglue.Request) error {
	app := r.Context.(*App)
	var req fmodels.App
	if err := r.Decode(&req, "json"); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("errors.parsingRequest"), nil, envelope.InputError)
	}
	saved, err := app.feishu.SaveApp(req)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(saved)
}

func handleTestFeishuApp(r *fastglue.Request) error {
	app := r.Context.(*App)
	var req fmodels.App
	if len(r.RequestCtx.PostBody()) > 0 {
		if err := r.Decode(&req, "json"); err != nil {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("errors.parsingRequest"), nil, envelope.InputError)
		}
	}
	if err := app.feishu.TestConnection(r.RequestCtx, req); err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(true)
}

func handleGetFeishuBinding(r *fastglue.Request) error {
	app := r.Context.(*App)
	auser := r.RequestCtx.UserValue("user").(amodels.User)
	status, err := app.feishu.BindingStatus(auser.ID)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(status)
}

func handleFeishuOAuthStart(r *fastglue.Request) error {
	app := r.Context.(*App)
	feishuApp, enabled, err := app.feishu.EnabledApp()
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	if !enabled {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("notification.feishu.notConfigured"), nil, envelope.InputError)
	}
	state, err := stringutil.RandomAlphanumeric(32)
	if err != nil {
		app.lo.Error("error generating feishu oauth state", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, app.i18n.T("globals.messages.somethingWentWrong"), nil, envelope.GeneralError)
	}
	redirectURI, err := app.feishu.RedirectURI()
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	if _, err := app.auth.SetSessionValues(r, map[string]any{
		feishuOAuthStateSessKey: state,
		feishuOAuthAppIDSessKey: strconv.Itoa(feishuApp.ID),
	}); err != nil {
		app.lo.Error("error saving feishu oauth state in session", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, app.i18n.T("globals.messages.somethingWentWrong"), nil, envelope.GeneralError)
	}
	return r.SendEnvelope(map[string]string{
		"url": feishu.AuthorizeURL(feishuApp, state, redirectURI),
	})
}

func handleFeishuOAuthCallback(r *fastglue.Request) error {
	app := r.Context.(*App)
	auser := r.RequestCtx.UserValue("user").(amodels.User)
	code := string(r.RequestCtx.QueryArgs().Peek("code"))
	state := string(r.RequestCtx.QueryArgs().Peek("state"))
	if oauthErr := string(r.RequestCtx.QueryArgs().Peek("error")); oauthErr != "" {
		app.lo.Warn("feishu oauth callback rejected at provider", "user_id", auser.ID, "oauth_error", oauthErr)
		return redirectFeishuError(r, "denied")
	}

	sessionStateVal, _ := app.auth.GetSessionValue(r, feishuOAuthStateSessKey)
	sessionAppIDVal, _ := app.auth.GetSessionValue(r, feishuOAuthAppIDSessKey)
	_, _ = app.auth.SetSessionValues(r, map[string]any{
		feishuOAuthStateSessKey: "",
		feishuOAuthAppIDSessKey: "",
	})
	sessionState, _ := sessionStateVal.(string)
	sessionAppID, _ := sessionAppIDVal.(string)
	if state == "" || sessionState == "" || subtle.ConstantTimeCompare([]byte(state), []byte(sessionState)) != 1 {
		app.lo.Warn("feishu oauth callback rejected: state mismatch", "user_id", auser.ID)
		return redirectFeishuError(r, "state")
	}

	appID, err := strconv.Atoi(sessionAppID)
	if err != nil || appID <= 0 {
		return redirectFeishuError(r, "state")
	}
	feishuApp, found, err := app.feishu.GetApp(appID)
	if err != nil {
		app.lo.Error("error loading feishu app during oauth callback", "feishu_app_id", appID, "error", err)
		return redirectFeishuError(r, "config")
	}
	if !found || !feishuApp.Enabled || feishuApp.AppID == "" || feishuApp.AppSecret == "" {
		return redirectFeishuError(r, "config")
	}
	if code == "" {
		return redirectFeishuError(r, "exchange")
	}
	redirectURI, err := app.feishu.RedirectURI()
	if err != nil {
		app.lo.Error("error resolving feishu redirect URI", "error", err)
		return redirectFeishuError(r, "config")
	}
	userAccessToken, err := app.feishu.ExchangeCode(r.RequestCtx, feishuApp, code, redirectURI)
	if err != nil {
		app.lo.Error("error exchanging feishu oauth code", "user_id", auser.ID, "feishu_app_id", appID, "error", err)
		return redirectFeishuError(r, "exchange")
	}
	info, err := app.feishu.GetUserInfo(r.RequestCtx, feishuApp, userAccessToken)
	if err != nil {
		app.lo.Error("error fetching feishu user info", "user_id", auser.ID, "feishu_app_id", appID, "error", err)
		return redirectFeishuError(r, "user_info")
	}
	if _, err := app.feishu.UpsertBinding(auser.ID, feishuApp.ID, info); err != nil {
		app.lo.Error("error saving feishu binding", "user_id", auser.ID, "feishu_app_id", appID, "error", err)
		var envErr envelope.Error
		if errors.As(err, &envErr) && envErr.ErrorType == envelope.ConflictError {
			return redirectFeishuError(r, "already_bound")
		}
		return redirectFeishuError(r, "save")
	}
	return r.RedirectURI("/account/notifications", fasthttp.StatusFound, map[string]any{"feishu": "bound"}, "")
}

func handleUnbindFeishu(r *fastglue.Request) error {
	app := r.Context.(*App)
	auser := r.RequestCtx.UserValue("user").(amodels.User)
	if err := app.feishu.DeleteBinding(auser.ID); err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(true)
}

func redirectFeishuError(r *fastglue.Request, reason string) error {
	return r.RedirectURI("/account/notifications", fasthttp.StatusFound, map[string]any{
		"feishu": "error",
		"reason": reason,
	}, "")
}
