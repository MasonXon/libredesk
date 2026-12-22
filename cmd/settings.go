package main

import (
	"encoding/json"
	"net/mail"
	"strconv"
	"strings"
	"time"

	amodels "github.com/abhinavxd/libredesk/internal/auth/models"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/httputil"
	"github.com/abhinavxd/libredesk/internal/inbox"
	"github.com/abhinavxd/libredesk/internal/setting/models"
	"github.com/abhinavxd/libredesk/internal/stringutil"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/microcosm-cc/bluemonday"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
)

type portalHelpCenterOption struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	IsActive bool   `json:"is_active"`
}

var loginFooterPolicy = func() *bluemonday.Policy {
	policy := bluemonday.NewPolicy()
	policy.AllowElements("a", "br", "strong", "em", "span")
	policy.AllowAttrs("href").OnElements("a")
	policy.AllowURLSchemes("http", "https")
	return policy
}()

var publicGeneralSettingKeys = []string{
	"app.lang",
	"app.favicon_url",
	"app.logo_url",
	"app.site_name",
	"app.brand_name",
	"app.root_url",
	"app.update",
	"app.version",
	"app.restart_required",
	"app.show_conversation_subject",
	"app.block_assign_away_reassigning",
	"app.check_updates",
}

// handleGetGeneralSettings returns the full general settings only to agents allowed to manage them; everyone else receives the public subset.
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

	auser, _ := r.RequestCtx.UserValue("user").(amodels.User)
	if auser.ID > 0 && auser.Type == umodels.UserTypeAgent {
		full, err := app.user.GetAgentCachedOrLoad(auser.ID)
		if err != nil {
			app.lo.Error("error loading agent for general settings", "user_id", auser.ID, "error", err)
		} else {
			allowed, err := app.authz.Enforce(full, "general_settings", "manage")
			if err != nil {
				app.lo.Error("error checking general settings permission", "user_id", auser.ID, "error", err)
			} else if allowed {
				return r.SendEnvelope(settings)
			}
		}
	}

	public := make(map[string]interface{}, len(publicGeneralSettingKeys))
	for _, key := range publicGeneralSettingKeys {
		if value, ok := settings[key]; ok {
			public[key] = value
		}
	}
	return r.SendEnvelope(public)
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
	req.LoginFooter = strings.TrimSpace(req.LoginFooter)
	req.LoginFooter = loginFooterPolicy.Sanitize(req.LoginFooter)
	req.FaviconURL = strings.TrimSpace(req.FaviconURL)
	req.LogoURL = strings.TrimSpace(req.LogoURL)
	req.Timezone = strings.TrimSpace(req.Timezone)
	if req.Lang != nil {
		lang := strings.TrimSpace(*req.Lang)
		req.Lang = &lang
	}
	// Logos and favicons are rendered in emails and cross-origin pages, so
	// relative paths are not allowed. Keep this in sync with the admin form.
	if req.LogoURL != "" && !httputil.IsValidHTTPURL(req.LogoURL) {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("validation.invalidUrl"), nil, envelope.InputError)
	}
	if req.FaviconURL != "" && !httputil.IsValidHTTPURL(req.FaviconURL) {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("validation.invalidUrl"), nil, envelope.InputError)
	}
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
	oldForce2FAAdmins := ko.Bool("app.force_2fa_admins")
	oldForce2FAAgents := ko.Bool("app.force_2fa_agents")
	oldForce2FAAll := ko.Bool("app.force_2fa_all")
	oldForce2FAGraceHours := ko.Int("app.force_2fa_grace_hours")
	oldForce2FAEnforcedAt := ko.Int64("app.force_2fa_enforced_at")
	app.Unlock()

	if req.Lang == nil {
		req.Lang = &oldLang
	}
	if req.Force2FAAdmins == nil {
		req.Force2FAAdmins = &oldForce2FAAdmins
	}
	if req.Force2FAAgents == nil {
		req.Force2FAAgents = &oldForce2FAAgents
	}
	if req.Force2FAAll == nil {
		req.Force2FAAll = &oldForce2FAAll
	}
	if req.Force2FAGraceHours == nil {
		req.Force2FAGraceHours = &oldForce2FAGraceHours
	}
	if *req.Force2FAGraceHours < 0 {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("admin.general.force2FAGraceHours.invalid"), nil, envelope.InputError)
	}

	oldScope := umodels.Force2FAScope{All: oldForce2FAAll, Agents: oldForce2FAAgents, Admins: oldForce2FAAdmins}
	newScope := umodels.Force2FAScope{All: *req.Force2FAAll, Agents: *req.Force2FAAgents, Admins: *req.Force2FAAdmins}
	force2FAExpanded := (!oldForce2FAAdmins && *req.Force2FAAdmins) ||
		(!oldForce2FAAgents && *req.Force2FAAgents) ||
		(!oldForce2FAAll && *req.Force2FAAll)

	oldForce2FA := oldForce2FAAdmins || oldForce2FAAgents || oldForce2FAAll
	newForce2FA := *req.Force2FAAdmins || *req.Force2FAAgents || *req.Force2FAAll
	switch {
	case !oldForce2FA && newForce2FA:
		req.Force2FAEnforcedAt = time.Now().Unix()
	case oldForce2FA && !newForce2FA:
		req.Force2FAEnforcedAt = 0
	default:
		req.Force2FAEnforcedAt = oldForce2FAEnforcedAt
	}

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
		if app.portalForm != nil {
			app.portalForm.SetI18n(app.i18n)
		}
		app.lo.Info("reloaded i18n", "old_lang", oldLang, "new_lang", newLang)
	}
	app.Unlock()

	if err := reloadTemplates(app); err != nil {
		app.lo.Error("error reloading templates", "error", err)
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}

	if force2FAExpanded {
		consts := app.consts.Load().(*constants)
		hours := force2FAReminderHours(enrollmentDeadline(consts), time.Now().Unix())
		subject := app.i18n.Ts("email.force2FA.subject", "brand", consts.BrandName)
		tmplMgr := app.tmpl
		go func() {
			recipients, err := app.user.GetForce2FARecipients(oldScope, newScope, consts.PortalEnabled)
			if err != nil {
				app.lo.Error("error fetching force 2FA recipients", "error", err)
				return
			}
			dispatchForce2FAReminders(app, tmplMgr, subject, recipients, hours, app.notifier.Send)
		}()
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

func handleGetPortalSettings(r *fastglue.Request) error {
	var (
		app    = r.Context.(*App)
		portal = models.Portal{}
	)
	out, err := app.setting.GetByPrefix("portal")
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	if err := json.Unmarshal(out, &portal); err != nil {
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}
	portal.MaxAttachments, portal.MaxAttachmentSizeMB = portalAttachmentLimits(app.consts.Load().(*constants))
	return r.SendEnvelope(portal)
}

// handleGetPortalHelpCenters lists selector values without exposing help center configuration.
func handleGetPortalHelpCenters(r *fastglue.Request) error {
	app := r.Context.(*App)
	helpCenters, err := app.helpcenter.GetAllHelpCenters()
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	options := make([]portalHelpCenterOption, 0, len(helpCenters))
	for _, hc := range helpCenters {
		options = append(options, portalHelpCenterOption{ID: hc.ID, Name: hc.Name, IsActive: hc.IsActive})
	}
	return r.SendEnvelope(options)
}

func handleUpdatePortalSettings(r *fastglue.Request) error {
	var (
		app = r.Context.(*App)
		req = models.Portal{}
	)
	if err := r.Decode(&req, "json"); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("globals.messages.badRequest"), nil, envelope.InputError)
	}
	if req.MaxAttachments < 1 || req.MaxAttachments > portalMaxAttachments {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.Ts("validation.minmaxNumber", "min", "1", "max", strconv.Itoa(portalMaxAttachments)), nil /** data **/, envelope.InputError)
	}
	maxSizeMB := app.consts.Load().(*constants).MaxFileUploadSizeMB
	if req.MaxAttachmentSizeMB < 1 || req.MaxAttachmentSizeMB > maxSizeMB {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.Ts("validation.minmaxNumber", "min", "1", "max", strconv.Itoa(maxSizeMB)), nil /** data **/, envelope.InputError)
	}

	req.StatusInProgress = strings.TrimSpace(req.StatusInProgress)
	req.StatusAwaitingReply = strings.TrimSpace(req.StatusAwaitingReply)
	req.StatusResolved = strings.TrimSpace(req.StatusResolved)

	if req.InboxID != 0 {
		inboxRecord, err := app.inbox.GetDBRecord(req.InboxID)
		if err != nil || !inboxRecord.Enabled || inboxRecord.Channel != inbox.ChannelEmail {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("portal.invalidInbox"), nil, envelope.InputError)
		}
	}
	needsArticleHelpCenter := req.Enabled && req.InboxID > 0 && req.TicketsFromArticleOnly
	if req.HelpCenterID == 0 && needsArticleHelpCenter {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("admin.portal.activeHelpCenterRequired"), nil, envelope.InputError)
	}
	if req.HelpCenterID != 0 {
		hc, err := app.helpcenter.GetHelpCenterByID(req.HelpCenterID)
		if err != nil {
			return sendErrorEnvelope(r, err)
		}
		if needsArticleHelpCenter && !hc.IsActive {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("admin.portal.activeHelpCenterRequired"), nil, envelope.InputError)
		}
	}

	if err := app.setting.Update(req); err != nil {
		return sendErrorEnvelope(r, err)
	}
	if err := reloadSettings(app); err != nil {
		return sendErrorEnvelope(r, envelope.NewError(envelope.GeneralError, app.i18n.T("globals.messages.somethingWentWrong"), nil))
	}
	return r.SendEnvelope(true)
}
