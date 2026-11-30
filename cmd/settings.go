package main

import (
	"encoding/json"
	"net/mail"
	"strings"
	"time"

	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/httputil"
	"github.com/abhinavxd/libredesk/internal/setting/models"
	"github.com/abhinavxd/libredesk/internal/stringutil"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
)

// handleGetGeneralSettings fetches general settings, this endpoint is not behind auth as it has no sensitive data and is required for the app to function.
func handleGetGeneralSettings(r *fastglue.Request) error {
	var (
		app = r.Context.(*App)
	)
	out, err := app.setting.GetByPrefix("app")
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	// Unmarshal to set the app.update to the settings, so the frontend can show that an update is available.
	var settings map[string]interface{}
	if err := json.Unmarshal(out, &settings); err != nil {
		app.lo.Error("error unmarshalling settings", "err", err)
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}
	// Set the app.update to the settings, adding `app` prefix to the key to match the settings structure in db.
	app.Lock()
	update := app.update
	restartRequired := app.restartRequired
	app.Unlock()
	settings["app.update"] = update
	// Set app version.
	settings["app.version"] = versionString
	// Set restart required flag.
	settings["app.restart_required"] = restartRequired
	return r.SendEnvelope(settings)
}

// handleUpdateGeneralSettings updates general settings.
func handleUpdateGeneralSettings(r *fastglue.Request) error {
	var (
		app = r.Context.(*App)
		req = models.General{}
	)

	if err := r.Decode(&req, "json"); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("globals.messages.badRequest"), nil, envelope.InputError)
	}

	// Trim whitespace from string fields.
	req.SiteName = strings.TrimSpace(req.SiteName)
	req.BrandName = strings.TrimSpace(req.BrandName)
	req.EmailFooter = strings.TrimSpace(req.EmailFooter)
	req.FaviconURL = strings.TrimSpace(req.FaviconURL)
	req.LogoURL = strings.TrimSpace(req.LogoURL)
	req.Timezone = strings.TrimSpace(req.Timezone)
	if req.Timezone != "" && !stringutil.IsValidTimezone(req.Timezone) {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Invalid timezone.", nil, envelope.InputError)
	}
	// Keep the current value when the client doesn't send the key. The whole
	// record is replaced on update, so a missing key would otherwise disable checks.
	if req.CheckUpdates == nil {
		app.Lock()
		enabled := ko.Bool("app.check_updates")
		app.Unlock()
		req.CheckUpdates = &enabled
	}
	// Trim whitespace and trailing slash from root URL.
	req.RootURL = strings.TrimRight(strings.TrimSpace(req.RootURL), "/")
	if !httputil.IsValidHTTPURL(req.RootURL) {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("admin.general.rootURL.valid"), nil, envelope.InputError)
	}

	app.Lock()
	oldLang := ko.String("app.lang")
	oldRootURL := ko.String("app.root_url")
	app.Unlock()

	if err := app.setting.Update(req); err != nil {
		return sendErrorEnvelope(r, err)
	}
	// Reload the settings and templates.
	if err := reloadSettings(app); err != nil {
		app.lo.Error("error reloading settings", "error", err)
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}

	// Drop a pending update prompt as soon as update checks are disabled.
	app.Lock()
	if !ko.Bool("app.check_updates") {
		app.update = nil
	}
	app.Unlock()

	// Check if language changed and reload i18n if needed.
	app.Lock()
	newLang := ko.String("app.lang")
	if oldLang != newLang {
		app.lo.Info("language changed, reloading i18n", "old_lang", oldLang, "new_lang", newLang)
		app.i18n = initI18n(app.fs)
		app.lo.Info("reloaded i18n", "old_lang", oldLang, "new_lang", newLang)
	}
	app.Unlock()

	if err := reloadTemplates(app); err != nil {
		app.lo.Error("error reloading templates", "error", err)
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}

	if strings.TrimRight(oldRootURL, "/") != req.RootURL {
		go reconcileWhatsAppRootURL(app)
	}

	return r.SendEnvelope(true)
}

// handleGetEmailNotificationSettings fetches email notification settings.
func handleGetEmailNotificationSettings(r *fastglue.Request) error {
	var (
		app   = r.Context.(*App)
		notif = models.EmailNotification{}
	)

	out, err := app.setting.GetByPrefix("notification.email")
	if err != nil {
		return sendErrorEnvelope(r, err)
	}

	// Unmarshal and filter out password.
	if err := json.Unmarshal(out, &notif); err != nil {
		app.lo.Error("error decoding notification settings", "error", err)
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}
	if notif.Password != "" {
		notif.Password = strings.Repeat(stringutil.PasswordDummy, 10)
	}
	return r.SendEnvelope(notif)
}

// handleUpdateEmailNotificationSettings updates email notification settings.
func handleUpdateEmailNotificationSettings(r *fastglue.Request) error {
	var (
		app = r.Context.(*App)
		req = models.EmailNotification{}
		cur = models.EmailNotification{}
	)

	if err := r.Decode(&req, "json"); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("globals.messages.badRequest"), nil, envelope.InputError)
	}

	// Trim whitespace from string fields (Password intentionally NOT trimmed).
	req.Host = strings.TrimSpace(req.Host)
	req.Username = strings.TrimSpace(req.Username)
	req.EmailAddress = strings.TrimSpace(req.EmailAddress)
	req.HelloHostname = strings.TrimSpace(req.HelloHostname)
	req.IdleTimeout = strings.TrimSpace(req.IdleTimeout)
	req.WaitTimeout = strings.TrimSpace(req.WaitTimeout)

	out, err := app.setting.GetByPrefix("notification.email")
	if err != nil {
		return sendErrorEnvelope(r, err)
	}

	if err := json.Unmarshal(out, &cur); err != nil {
		app.lo.Error("error decoding notification settings", "error", err)
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}

	// Make sure it's a valid from email address.
	if _, err := mail.ParseAddress(req.EmailAddress); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("validation.invalidFromAddress"), nil, envelope.InputError)
	}

	// Retain current password if not changed.
	if req.Password == "" {
		req.Password = cur.Password
	}

	if err := app.setting.Update(req); err != nil {
		return sendErrorEnvelope(r, err)
	}

	// Email notification settings require app restart to take effect.
	app.Lock()
	app.restartRequired = true
	app.Unlock()

	return r.SendEnvelope(true)
}

// secretMaskLength is the number of mask characters returned in place of a stored secret.
const secretMaskLength = 10

// maskSecret replaces a stored secret with a fixed placeholder so it is never sent to the browser.
func maskSecret(secret string) string {
	if secret == "" {
		return ""
	}
	return strings.Repeat(stringutil.PasswordDummy, secretMaskLength)
}

// isMaskedSecret reports whether the value is the placeholder returned by maskSecret.
func isMaskedSecret(value string) bool {
	return value == strings.Repeat(stringutil.PasswordDummy, secretMaskLength)
}

// handleGetIntegrationSettings fetches the external integration settings.
func handleGetIntegrationSettings(r *fastglue.Request) error {
	var (
		app = r.Context.(*App)
	)

	out, err := app.setting.GetByPrefix("integration.")
	if err != nil {
		return sendErrorEnvelope(r, err)
	}

	integrations := models.Integrations{}
	if err := json.Unmarshal(out, &integrations); err != nil {
		app.lo.Error("error decoding integration settings", "error", err)
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}

	integrations.GitLabToken = maskSecret(integrations.GitLabToken)
	integrations.GitLabWebhookSecret = maskSecret(integrations.GitLabWebhookSecret)
	integrations.GitHubToken = maskSecret(integrations.GitHubToken)
	integrations.GitHubWebhookSecret = maskSecret(integrations.GitHubWebhookSecret)
	integrations.AIRedactionKey = maskSecret(integrations.AIRedactionKey)

	return r.SendEnvelope(integrations)
}

// handleUpdateIntegrationSettings updates the external integration settings.
func handleUpdateIntegrationSettings(r *fastglue.Request) error {
	var (
		app = r.Context.(*App)
		req = models.Integrations{}
		cur = models.Integrations{}
	)

	if err := r.Decode(&req, "json"); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("globals.messages.badRequest"), nil, envelope.InputError)
	}

	req.SyncInterval = strings.TrimSpace(req.SyncInterval)
	req.GitLabBaseURL = strings.TrimRight(strings.TrimSpace(req.GitLabBaseURL), "/")
	req.GitLabProject = strings.TrimSpace(req.GitLabProject)
	req.GitLabTriggerTag = strings.TrimSpace(req.GitLabTriggerTag)
	req.GitHubCACert = strings.TrimSpace(req.GitHubCACert)
	req.AIRedactionURL = strings.TrimRight(strings.TrimSpace(req.AIRedactionURL), "/")
	req.AIRedactionModel = strings.TrimSpace(req.AIRedactionModel)
	req.ClosedStatus = strings.TrimSpace(req.ClosedStatus)
	req.SLAWarnBefore = strings.TrimSpace(req.SLAWarnBefore)
	req.InboxID = max(req.InboxID, 0)

	if interval, err := time.ParseDuration(req.SyncInterval); err != nil || interval <= 0 {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("validation.invalidDuration"), nil, envelope.InputError)
	}
	if req.SLAWarnBefore != "" {
		if warn, err := time.ParseDuration(req.SLAWarnBefore); err != nil || warn <= 0 {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("validation.invalidDuration"), nil, envelope.InputError)
		}
	}

	validURLs := []string{req.GitLabBaseURL, req.AIRedactionURL}
	for _, u := range validURLs {
		if u != "" && !httputil.IsValidHTTPURL(u) {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("validation.invalidUrl"), nil, envelope.InputError)
		}
	}

	out, err := app.setting.GetByPrefix("integration.")
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	if err := json.Unmarshal(out, &cur); err != nil {
		app.lo.Error("error decoding integration settings", "error", err)
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}

	// Retain stored secrets when the client leaves them blank or echoes the mask back.
	if req.GitLabToken == "" || isMaskedSecret(req.GitLabToken) {
		req.GitLabToken = cur.GitLabToken
	}
	if req.GitLabWebhookSecret == "" || isMaskedSecret(req.GitLabWebhookSecret) {
		req.GitLabWebhookSecret = cur.GitLabWebhookSecret
	}
	if req.GitHubToken == "" || isMaskedSecret(req.GitHubToken) {
		req.GitHubToken = cur.GitHubToken
	}
	if req.GitHubWebhookSecret == "" || isMaskedSecret(req.GitHubWebhookSecret) {
		req.GitHubWebhookSecret = cur.GitHubWebhookSecret
	}
	if req.AIRedactionKey == "" || isMaskedSecret(req.AIRedactionKey) {
		req.AIRedactionKey = cur.AIRedactionKey
	}

	// JSON null would overwrite the stored arrays; keep lists empty instead.
	if req.GitLabLabels == nil {
		req.GitLabLabels = []string{}
	}
	if req.GitHubRepositories == nil {
		req.GitHubRepositories = []string{}
	}
	if req.RedactionTerms == nil {
		req.RedactionTerms = []string{}
	}
	if req.GitHubTags == nil {
		req.GitHubTags = []string{}
	}

	if err := app.setting.Update(req); err != nil {
		return sendErrorEnvelope(r, err)
	}

	if err := reloadSettings(app); err != nil {
		app.lo.Error("error reloading settings", "error", err)
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}

	// The integration manager caches its config for a few seconds; drop the
	// cache so webhooks and label pushes see the new settings immediately.
	app.integration.InvalidateConfigCache()

	return r.SendEnvelope(true)
}
