package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	aimodels "github.com/abhinavxd/libredesk/internal/ai/models"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/integration"
	"github.com/abhinavxd/libredesk/internal/integration/models"
	"github.com/lib/pq"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
)

// maxIntegrationWebhookBody caps the issue tracker webhook payload. The global
// body limit is far larger, and these endpoints are unauthenticated apart from
// the shared secret.
const maxIntegrationWebhookBody = 2 << 20 // 2 MiB

// The directions an instance can run in, and the redaction modes it can use.
const (
	syncDirectionInbound  = "inbound"
	syncDirectionOutbound = "outbound"

	redactionModeOff   = "off"
	redactionModeTerms = "terms"
	redactionModeAI    = "ai"
)

// errInvalidSyncDirection marks a request that does not resolve to exactly one
// sync direction; the handlers translate it for the client.
var errInvalidSyncDirection = errors.New("invalid sync direction")

// errMissingAIProvider marks a request that turns on AI redaction without
// naming a provider. Such an instance would silently fall back to the
// built-in rules, so the write is refused instead.
var errMissingAIProvider = errors.New("ai redaction without a provider")

// Scion reply-mode and digest validation failures. The handlers translate them
// into input errors with the matching UI message.
var (
	errInvalidReplyMode        = errors.New("invalid Scion reply mode")
	errInvalidDigestConfig     = errors.New("invalid Scion digest config")
	errMissingDigestAIProvider = errors.New("Scion digest AI summary without a provider")
)

// integrationWebhookBody returns a copy of the request body, or an error when
// it exceeds the webhook limit. The declared length is checked first so an
// oversized body is not copied or hashed; the server-wide body limit still
// applies before this handler runs.
func integrationWebhookBody(r *fastglue.Request) ([]byte, error) {
	if length := r.RequestCtx.Request.Header.ContentLength(); length > maxIntegrationWebhookBody {
		return nil, envelope.NewError(envelope.InputError, "webhook payload too large", nil)
	}
	body := r.RequestCtx.PostBody()
	if len(body) > maxIntegrationWebhookBody {
		return nil, envelope.NewError(envelope.InputError, "webhook payload too large", nil)
	}
	return append([]byte(nil), body...), nil
}

// handleIntegrationWebhook routes an inbound GitLab, GitHub or Scion webhook to
// the instance named in the URL.
func handleIntegrationWebhook(r *fastglue.Request) error {
	var (
		app      = r.Context.(*App)
		provider = string(r.RequestCtx.UserValue("provider").(string))
		id, _    = strconv.Atoi(r.RequestCtx.UserValue("id").(string))
	)
	if !validIntegrationProvider(provider) || id <= 0 {
		return r.SendErrorEnvelope(fasthttp.StatusNotFound, app.i18n.T("globals.messages.notFound"), nil, envelope.NotFoundError)
	}

	cfg, err := app.integration.GetIntegrationConfig(id)
	if err != nil {
		if e, ok := err.(envelope.Error); ok && e.Code == fasthttp.StatusNotFound {
			return r.SendErrorEnvelope(fasthttp.StatusNotFound, app.i18n.T("globals.messages.notFound"), nil, envelope.NotFoundError)
		}
		app.lo.Error("error loading integration for webhook", "id", id, "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusInternalServerError, app.i18n.T("globals.messages.somethingWentWrong"), nil, envelope.GeneralError)
	}
	if cfg.Provider != provider {
		return r.SendErrorEnvelope(fasthttp.StatusNotFound, app.i18n.T("globals.messages.notFound"), nil, envelope.NotFoundError)
	}
	secret := cfg.GitLabWebhookSecret
	switch provider {
	case "github":
		secret = cfg.GitHubWebhookSecret
	case "scion":
		secret = cfg.ScionWebhookSecret
	}
	if secret == "" {
		app.lo.Warn("integration webhook rejected: no secret configured", "id", id, "provider", provider)
		if provider == "scion" {
			app.integration.RecordScionWebhookRejected(cfg, fasthttp.StatusForbidden, "webhook secret not configured")
		}
		return r.SendErrorEnvelope(fasthttp.StatusForbidden, "webhook secret not configured", nil, envelope.PermissionError)
	}

	body, err := integrationWebhookBody(r)
	if err != nil {
		if provider == "scion" {
			app.integration.RecordScionWebhookRejected(cfg, fasthttp.StatusRequestEntityTooLarge, "webhook payload too large")
		}
		return r.SendErrorEnvelope(fasthttp.StatusRequestEntityTooLarge, "webhook payload too large", nil, envelope.InputError)
	}

	switch provider {
	case "gitlab":
		token := string(r.RequestCtx.Request.Header.Peek("X-Gitlab-Token"))
		if !integration.VerifyGitLabToken(token, secret) {
			app.lo.Warn("GitLab webhook rejected: token mismatch", "id", id)
			return r.SendErrorEnvelope(fasthttp.StatusForbidden, "invalid webhook token", nil, envelope.PermissionError)
		}
		err = app.integration.HandleGitLabWebhook(r.RequestCtx, cfg, body)
	case "github":
		signature := string(r.RequestCtx.Request.Header.Peek("X-Hub-Signature-256"))
		if !integration.VerifyGitHubSignature(body, signature, secret) {
			app.lo.Warn("GitHub webhook rejected: signature mismatch", "id", id)
			return r.SendErrorEnvelope(fasthttp.StatusForbidden, "invalid webhook signature", nil, envelope.PermissionError)
		}
		event := string(r.RequestCtx.Request.Header.Peek("X-GitHub-Event"))
		err = app.integration.HandleGitHubWebhook(r.RequestCtx, cfg, event, body)
	case "scion":
		signature := string(r.RequestCtx.Request.Header.Peek("X-Scion-Signature-256"))
		if !integration.VerifyScionSignature(body, signature, secret) {
			if _, warned := app.scionWebhookRejected.LoadOrStore(id, time.Now()); !warned {
				app.lo.Warn("Scion webhook rejected: signature mismatch", "id", id)
			}
			app.integration.RecordScionWebhookRejected(cfg, fasthttp.StatusForbidden, "invalid webhook signature")
			return r.SendErrorEnvelope(fasthttp.StatusForbidden, "invalid webhook signature", nil, envelope.PermissionError)
		}
		app.scionWebhookRejected.Delete(id)
		err = app.integration.HandleScionWebhook(r.RequestCtx, cfg, body)
	}
	if errors.Is(err, integration.ErrWebhookNotConfigured) {
		return r.SendErrorEnvelope(fasthttp.StatusForbidden, "integration sync is disabled", nil, envelope.PermissionError)
	}
	if err != nil {
		app.lo.Error("error handling integration webhook", "id", id, "provider", provider, "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "could not process webhook", nil, envelope.InputError)
	}
	return r.SendEnvelope(true)
}

// handleGetIntegrations lists instances, optionally filtered by provider.
func handleGetIntegrations(r *fastglue.Request) error {
	var (
		app      = r.Context.(*App)
		provider = string(r.RequestCtx.QueryArgs().Peek("provider"))
	)
	if provider != "" && !validIntegrationProvider(provider) {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("globals.messages.somethingWentWrong"), nil, envelope.InputError)
	}

	rows, err := app.integration.ListIntegrations(provider)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	out := make([]integrationListItem, 0, len(rows))
	for _, row := range rows {
		out = append(out, integrationListItem{
			ID:                 row.ID,
			Provider:           row.Provider,
			Name:               row.Name,
			Enabled:            row.Enabled,
			SyncInterval:       row.SyncInterval,
			RedactionEnabled:   row.RedactionEnabled,
			AIRedactionEnabled: row.AIRedactionEnabled,
			InboxID:            row.InboxID,
			UpdatedAt:          row.UpdatedAt,
			HasToken:           row.HasToken,
		})
	}
	return r.SendEnvelope(out)
}

// handleGetDefaultRedactionRules returns the built-in rules used by the reset
// action and by a new instance that has not saved its own list yet.
func handleGetDefaultRedactionRules(r *fastglue.Request) error {
	return r.SendEnvelope(integration.DefaultRedactionRules())
}

// handleGetIntegration returns the full flat configuration of one instance.
func handleGetIntegration(r *fastglue.Request) error {
	var (
		app   = r.Context.(*App)
		id, _ = strconv.Atoi(r.RequestCtx.UserValue("id").(string))
	)
	if id <= 0 {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("globals.messages.somethingWentWrong"), nil, envelope.InputError)
	}

	row, err := app.integration.GetIntegration(id)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(integrationDetailFrom(app, row))
}

// handleGetIntegrationHistory returns the webhook and outbound execution log of
// one integration.
func handleGetIntegrationHistory(r *fastglue.Request) error {
	var (
		app   = r.Context.(*App)
		id, _ = strconv.Atoi(r.RequestCtx.UserValue("id").(string))
	)
	if id <= 0 {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("globals.messages.somethingWentWrong"), nil, envelope.InputError)
	}
	// History is only exposed for Scion, the only provider that records triggers.
	provider, err := app.integration.GetIntegrationProvider(id)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	if provider != "scion" {
		return r.SendErrorEnvelope(fasthttp.StatusNotFound, app.i18n.T("globals.messages.notFound"), nil, envelope.NotFoundError)
	}

	page, pageSize := getPagination(r)
	logs, total, err := app.integration.ListTriggerLogs(id, page, pageSize)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(envelope.PageResults{
		Results:    logs,
		Total:      total,
		PerPage:    pageSize,
		TotalPages: (total + pageSize - 1) / pageSize,
		Page:       page,
	})
}

// handleCreateIntegration creates a GitLab or GitHub instance.
func handleCreateIntegration(r *fastglue.Request) error {
	var (
		app = r.Context.(*App)
		req = integrationRequest{}
	)
	if err := r.Decode(&req, "json"); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("errors.parsingRequest"), err.Error(), envelope.InputError)
	}
	provider := strings.TrimSpace(req.Provider)
	if !validIntegrationProvider(provider) {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("globals.messages.somethingWentWrong"), nil, envelope.InputError)
	}

	row, err := req.toModel(provider, nil)
	if err == nil {
		err = app.validateScionDigestAIProvider(row)
	}
	if err != nil {
		if errors.Is(err, errInvalidSyncDirection) {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("admin.integrations.direction.invalid"), nil, envelope.InputError)
		}
		if errors.Is(err, errMissingAIProvider) {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("admin.integrations.aiRedaction.provider.required"), nil, envelope.InputError)
		}
		if errors.Is(err, errInvalidReplyMode) {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("admin.integrations.scion.replyMode.invalid"), nil, envelope.InputError)
		}
		if errors.Is(err, errInvalidDigestConfig) {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("admin.integrations.scion.digest.invalid"), nil, envelope.InputError)
		}
		if errors.Is(err, errMissingDigestAIProvider) {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("admin.integrations.scion.digest.aiProvider.required"), nil, envelope.InputError)
		}
		return sendErrorEnvelope(r, err)
	}
	created, err := app.integration.CreateIntegration(row)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(integrationDetailFrom(app, created))
}

// handleUpdateIntegration replaces one instance. The provider cannot change.
func handleUpdateIntegration(r *fastglue.Request) error {
	var (
		app   = r.Context.(*App)
		req   = integrationRequest{}
		id, _ = strconv.Atoi(r.RequestCtx.UserValue("id").(string))
	)
	if id <= 0 {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("globals.messages.somethingWentWrong"), nil, envelope.InputError)
	}
	if err := r.Decode(&req, "json"); err != nil {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("errors.parsingRequest"), err.Error(), envelope.InputError)
	}

	existing, err := app.integration.GetIntegration(id)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	row, err := req.toModel(existing.Provider, existing.Config)
	if err == nil {
		err = app.validateScionDigestAIProvider(row)
	}
	if err != nil {
		if errors.Is(err, errInvalidSyncDirection) {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("admin.integrations.direction.invalid"), nil, envelope.InputError)
		}
		if errors.Is(err, errMissingAIProvider) {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("admin.integrations.aiRedaction.provider.required"), nil, envelope.InputError)
		}
		if errors.Is(err, errInvalidReplyMode) {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("admin.integrations.scion.replyMode.invalid"), nil, envelope.InputError)
		}
		if errors.Is(err, errInvalidDigestConfig) {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("admin.integrations.scion.digest.invalid"), nil, envelope.InputError)
		}
		if errors.Is(err, errMissingDigestAIProvider) {
			return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("admin.integrations.scion.digest.aiProvider.required"), nil, envelope.InputError)
		}
		return sendErrorEnvelope(r, err)
	}
	updated, err := app.integration.UpdateIntegration(id, row)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(integrationDetailFrom(app, updated))
}

// handleToggleIntegration flips the enabled flag of one instance.
func handleToggleIntegration(r *fastglue.Request) error {
	var (
		app   = r.Context.(*App)
		id, _ = strconv.Atoi(r.RequestCtx.UserValue("id").(string))
	)
	if id <= 0 {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("globals.messages.somethingWentWrong"), nil, envelope.InputError)
	}
	row, err := app.integration.ToggleIntegration(id)
	if err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(integrationDetailFrom(app, row))
}

// handleDeleteIntegration removes one instance.
func handleDeleteIntegration(r *fastglue.Request) error {
	var (
		app   = r.Context.(*App)
		id, _ = strconv.Atoi(r.RequestCtx.UserValue("id").(string))
	)
	if id <= 0 {
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, app.i18n.T("globals.messages.somethingWentWrong"), nil, envelope.InputError)
	}
	if err := app.integration.DeleteIntegration(id); err != nil {
		return sendErrorEnvelope(r, err)
	}
	return r.SendEnvelope(true)
}

// integrationRequest is the flat create/update body. Exactly one provider's
// connection fields are used, based on the target instance's provider.
type integrationRequest struct {
	Provider     string `json:"provider"`
	Name         string `json:"name"`
	Enabled      bool   `json:"enabled"`
	SyncInterval string `json:"sync_interval"`
	InboxID      int    `json:"inbox_id"`

	// SyncDirection is the single direction the instance runs in. It is
	// translated into the inbound and outbound flags, which stay the only
	// stored truth.
	SyncDirection string `json:"sync_direction"`

	MailCustomer  bool   `json:"mail_customer"`
	CloseOnClose  bool   `json:"close_on_close"`
	ClosedStatus  string `json:"closed_status"`
	SLAWarnBefore string `json:"sla_warn_before"`
	SLAWarnMode   string `json:"sla_warn_mode"`

	ReplyMode string             `json:"reply_mode"`
	Digest    *integrationDigest `json:"digest"`

	InboundLabels   []string                   `json:"inbound_labels"`
	OpenedStatus    *string                    `json:"opened_status"`
	StatusMap       []integrationStatusRule    `json:"status_map"`
	RedactionMode   string                     `json:"redaction_mode"`
	RedactionPrompt *string                    `json:"redaction_prompt"`
	RedactionRules  []integrationRedactionRule `json:"redaction_rules"`

	RedactionEnabled      bool     `json:"redaction_enabled"`
	RedactionTerms        []string `json:"redaction_terms"`
	AIRedactionEnabled    bool     `json:"ai_redaction_enabled"`
	AIRedactionProviderID int      `json:"ai_redaction_provider_id"`

	APIToken      string `json:"api_token"`
	WebhookSecret string `json:"webhook_secret"`

	BaseURL    string              `json:"base_url"`
	Projects   []string            `json:"projects"`
	Labels     []string            `json:"labels"`
	TriggerTag *string             `json:"trigger_tag"`
	Trigger    *integrationTrigger `json:"trigger"`

	Repositories       []string                  `json:"repositories"`
	OutboundProject    string                    `json:"outbound_project"`
	OutboundRepository string                    `json:"outbound_repository"`
	OutboundRules      []integrationOutboundRule `json:"outbound_rules"`
	TLSInsecure        bool                      `json:"tls_insecure"`
	CACert             string                    `json:"ca_cert"`
	BaselineOnFirstRun *bool                     `json:"baseline_on_first_run"`
	SyncComments       *bool                     `json:"sync_comments"`
	SyncReplies        *bool                     `json:"sync_replies"`
	Tags               []string                  `json:"tags"`

	InboundEnabled  *bool `json:"inbound_enabled"`
	OutboundEnabled *bool `json:"outbound_enabled"`
}

type integrationTrigger struct {
	Tags       []string `json:"tags"`
	Statuses   []string `json:"statuses"`
	Priorities []string `json:"priorities"`
}

type integrationDigest struct {
	SilenceMinutes     int      `json:"silence_minutes"`
	MaxWaitMinutes     int      `json:"max_wait_minutes"`
	MaxComments        int      `json:"max_comments"`
	FlushOnClose       bool     `json:"flush_on_close"`
	FlushOnReopen      *bool    `json:"flush_on_reopen"`
	FlushOnStateChange *bool    `json:"flush_on_state_change"`
	FlushLabels        []string `json:"flush_labels"`
	SummaryMode        string   `json:"summary_mode"`
	AIProviderID       int      `json:"ai_provider_id"`
	Template           string   `json:"template"`
	SummaryPrompt      string   `json:"summary_prompt"`
}

type integrationOutboundRule struct {
	ID            string              `json:"id"`
	Trigger       *integrationTrigger `json:"trigger"`
	Target        string              `json:"target"`
	Labels        []string            `json:"labels"`
	SLAWarnMode   string              `json:"sla_warn_mode"`
	SLAWarnBefore string              `json:"sla_warn_before"`
}

type integrationStatusRule struct {
	State  string `json:"state"`
	Label  string `json:"label"`
	Status string `json:"status"`
}

type integrationRedactionRule struct {
	Pattern     string `json:"pattern"`
	Replacement string `json:"replacement"`
	Enabled     bool   `json:"enabled"`
}

// toModel splits the flat body into shared columns and provider config.
func (req integrationRequest) toModel(provider string, existingConfig json.RawMessage) (models.Integration, error) {
	providerConfig := map[string]any{}
	if len(existingConfig) > 0 {
		if err := json.Unmarshal(existingConfig, &providerConfig); err != nil {
			return models.Integration{}, err
		}
	}

	inboundDefault, _ := providerDirectionDefaults(provider)
	existingInbound, hasInbound := providerConfig["inbound_enabled"].(bool)
	if !hasInbound {
		existingInbound = inboundDefault
	}
	inbound, outbound, err := resolveDirection(req, provider, providerConfig)
	if err != nil {
		return models.Integration{}, err
	}
	redactionEnabled, aiRedactionEnabled := redactionFlags(req)
	if aiRedactionEnabled && req.AIRedactionProviderID <= 0 {
		return models.Integration{}, errMissingAIProvider
	}
	mailCustomer := req.MailCustomer

	switch provider {
	case "gitlab":
		providerConfig["base_url"] = strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")
		providerConfig["projects"] = nonNilStrings(req.Projects)
		providerConfig["outbound_project"] = strings.TrimSpace(req.OutboundProject)
	case "scion":
		providerConfig["base_url"] = strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")
		providerConfig["repositories"] = nonNilStrings(req.Repositories)
		providerConfig["outbound_repository"] = strings.TrimSpace(req.OutboundRepository)
		providerConfig["tls_insecure"] = req.TLSInsecure
		providerConfig["ca_cert"] = strings.TrimSpace(req.CACert)
		if mode := strings.TrimSpace(req.ReplyMode); mode != "" {
			switch mode {
			case "immediate", "manual", "digest":
			default:
				return models.Integration{}, errInvalidReplyMode
			}
			digestConfig, err := normalizeDigestRequest(req.Digest, mode == "digest")
			if err != nil {
				return models.Integration{}, err
			}
			providerConfig["reply_mode"] = mode
			if digestConfig != nil {
				providerConfig["digest"] = digestConfig
			}
			if mode == "digest" {
				merged, err := json.Marshal(map[string]any{"digest": providerConfig["digest"]})
				if err != nil {
					return models.Integration{}, err
				}
				effective := integration.EffectiveScionDigestConfig(merged)
				if !digestConfigHasTrigger(effective) {
					return models.Integration{}, errInvalidDigestConfig
				}
				if effective.SummaryMode == "ai" && effective.AIProviderID <= 0 {
					return models.Integration{}, errMissingDigestAIProvider
				}
			}
			// Older binaries derive the reply policy from this shared column,
			// so it mirrors the explicit mode.
			mailCustomer = mode == "immediate"
		}
	case "github":
		providerConfig["base_url"] = strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")
		providerConfig["repositories"] = nonNilStrings(req.Repositories)
		providerConfig["outbound_repository"] = strings.TrimSpace(req.OutboundRepository)
		providerConfig["tls_insecure"] = req.TLSInsecure
		providerConfig["ca_cert"] = strings.TrimSpace(req.CACert)
	}
	if req.OutboundRules != nil {
		rules := make([]map[string]any, 0, len(req.OutboundRules))
		for _, rule := range req.OutboundRules {
			trigger := integrationTrigger{}
			if rule.Trigger != nil {
				trigger = *rule.Trigger
			}
			id := strings.TrimSpace(rule.ID)
			if id == "" {
				id = newRuleID()
			}
			rules = append(rules, map[string]any{
				"id":              id,
				"trigger":         normalizedTriggerMap(trigger),
				"target":          strings.TrimSpace(rule.Target),
				"labels":          nonNilStrings(rule.Labels),
				"sla_warn_mode":   strings.TrimSpace(rule.SLAWarnMode),
				"sla_warn_before": strings.TrimSpace(rule.SLAWarnBefore),
			})
		}
		providerConfig["outbound_rules"] = rules
	}
	if req.Trigger != nil {
		providerConfig["trigger"] = map[string]any{
			"tags":       nonNilStrings(req.Trigger.Tags),
			"statuses":   nonNilStrings(req.Trigger.Statuses),
			"priorities": nonNilStrings(req.Trigger.Priorities),
		}
		delete(providerConfig, "trigger_tag")
	}
	if req.StatusMap != nil {
		rules := make([]map[string]string, 0, len(req.StatusMap))
		for _, rule := range req.StatusMap {
			rules = append(rules, map[string]string{
				"state":  strings.TrimSpace(rule.State),
				"label":  strings.TrimSpace(rule.Label),
				"status": strings.TrimSpace(rule.Status),
			})
		}
		providerConfig["status_map"] = rules
	}
	if req.TriggerTag != nil {
		providerConfig["trigger_tag"] = strings.TrimSpace(*req.TriggerTag)
	}
	if req.Labels != nil {
		providerConfig["labels"] = nonNilStrings(req.Labels)
	}
	if req.Tags != nil {
		providerConfig["tags"] = nonNilStrings(req.Tags)
	}
	if req.BaselineOnFirstRun != nil {
		providerConfig["baseline_on_first_run"] = *req.BaselineOnFirstRun
	}
	if req.SyncComments != nil {
		providerConfig["sync_comments"] = *req.SyncComments
	}
	if provider == "scion" && req.SyncReplies != nil {
		providerConfig["sync_replies"] = *req.SyncReplies
	}
	if req.InboundLabels != nil {
		providerConfig["inbound_labels"] = nonNilStrings(req.InboundLabels)
	}
	if req.OpenedStatus != nil {
		providerConfig["opened_status"] = strings.TrimSpace(*req.OpenedStatus)
	}
	if req.RedactionPrompt != nil {
		providerConfig["redaction_prompt"] = strings.TrimSpace(*req.RedactionPrompt)
	}
	if req.RedactionRules != nil {
		rules := make([]integration.RedactionRule, 0, len(req.RedactionRules))
		for _, rule := range req.RedactionRules {
			rules = append(rules, integration.RedactionRule{
				Pattern:     rule.Pattern,
				Replacement: rule.Replacement,
				Enabled:     rule.Enabled,
			})
		}
		providerConfig["redaction_rules"] = rules
	}
	providerConfig["inbound_enabled"] = inbound
	providerConfig["outbound_enabled"] = outbound

	if provider == "gitlab" || provider == "scion" {
		baseline, ok := providerConfig["baseline_on_first_run"].(bool)
		if !ok {
			baseline = true
		}
		turnedOn := !existingInbound && inbound
		if inbound && baseline && (turnedOn || inboundSinceIsZero(providerConfig["inbound_since"])) {
			providerConfig["inbound_since"] = time.Now().UTC()
		}
	}

	raw, err := json.Marshal(providerConfig)
	if err != nil {
		return models.Integration{}, err
	}
	return models.Integration{
		Provider:              provider,
		Name:                  strings.TrimSpace(req.Name),
		Enabled:               req.Enabled,
		SyncInterval:          strings.TrimSpace(req.SyncInterval),
		InboxID:               req.InboxID,
		MailCustomer:          mailCustomer,
		CloseOnClose:          req.CloseOnClose,
		ClosedStatus:          strings.TrimSpace(req.ClosedStatus),
		SLAWarnBefore:         strings.TrimSpace(req.SLAWarnBefore),
		SLAWarnMode:           strings.TrimSpace(req.SLAWarnMode),
		RedactionEnabled:      redactionEnabled,
		RedactionTerms:        pq.StringArray(nonNilStrings(req.RedactionTerms)),
		AIRedactionEnabled:    aiRedactionEnabled,
		AIRedactionProviderID: req.AIRedactionProviderID,
		APIToken:              req.APIToken,
		WebhookSecret:         req.WebhookSecret,
		Config:                raw,
	}, nil
}

// normalizeDigestRequest validates the digest settings and returns the map
// stored in the provider config. A nil request leaves the stored value alone.
// Checks that only matter when digest is active are skipped in other modes so
// switching away from digest never fails on hidden fields.
func normalizeDigestRequest(digest *integrationDigest, requireRules bool) (map[string]any, error) {
	if digest == nil {
		return nil, nil
	}
	if digest.SilenceMinutes < 0 || digest.SilenceMinutes > integration.MaxDigestMinutes ||
		digest.MaxWaitMinutes < 0 || digest.MaxWaitMinutes > integration.MaxDigestMinutes ||
		digest.MaxComments < 0 || digest.MaxComments > integration.MaxDigestComments {
		return nil, errInvalidDigestConfig
	}
	if digest.AIProviderID < 0 {
		return nil, errInvalidDigestConfig
	}
	summaryMode := strings.TrimSpace(digest.SummaryMode)
	switch summaryMode {
	case "":
		summaryMode = "template"
	case "template", "ai":
	default:
		return nil, errInvalidDigestConfig
	}
	if utf8.RuneCountInString(digest.Template) > integration.MaxDigestTemplateLen {
		return nil, errInvalidDigestConfig
	}
	summaryPrompt := strings.TrimSpace(digest.SummaryPrompt)
	if utf8.RuneCountInString(summaryPrompt) > integration.MaxDigestSummaryPromptLen {
		return nil, errInvalidDigestConfig
	}
	labels := make([]string, 0, len(digest.FlushLabels))
	seen := make(map[string]bool, len(digest.FlushLabels))
	for _, label := range digest.FlushLabels {
		label = strings.TrimSpace(label)
		if label == "" {
			if requireRules {
				return nil, errInvalidDigestConfig
			}
			continue
		}
		if seen[label] {
			continue
		}
		seen[label] = true
		labels = append(labels, label)
	}
	if len(labels) > integration.MaxDigestFlushLabels {
		if requireRules {
			return nil, errInvalidDigestConfig
		}
		labels = labels[:integration.MaxDigestFlushLabels]
	}
	if requireRules && summaryMode == "ai" && digest.AIProviderID <= 0 {
		return nil, errMissingDigestAIProvider
	}
	flushOnReopen := false
	flushOnClose := digest.FlushOnClose
	switch {
	case digest.FlushOnReopen != nil:
		flushOnReopen = *digest.FlushOnReopen
	case digest.FlushOnStateChange != nil && *digest.FlushOnStateChange:
		// Legacy state_change covered both closing and reopening.
		flushOnReopen = true
		flushOnClose = true
	}
	return map[string]any{
		"silence_minutes":       digest.SilenceMinutes,
		"max_wait_minutes":      digest.MaxWaitMinutes,
		"max_comments":          digest.MaxComments,
		"flush_on_close":        flushOnClose,
		"flush_on_reopen":       flushOnReopen,
		"flush_on_state_change": flushOnReopen,
		"flush_labels":          labels,
		"summary_mode":          summaryMode,
		"ai_provider_id":        digest.AIProviderID,
		"template":              digest.Template,
		"summary_prompt":        summaryPrompt,
	}, nil
}

func digestConfigHasTrigger(digest integration.DigestConfig) bool {
	return digest.SilenceMinutes > 0 || digest.MaxWaitMinutes > 0 || digest.MaxComments > 0 ||
		digest.FlushOnClose || digest.FlushOnReopen || len(digest.FlushLabels) > 0
}

// validateScionDigestAIProvider rejects a digest AI summary whose provider is
// missing or is not a completion provider, so the problem surfaces at save time.
func (app *App) validateScionDigestAIProvider(row models.Integration) error {
	if row.Provider != "scion" {
		return nil
	}
	var cfg struct {
		ReplyMode string `json:"reply_mode"`
	}
	if err := json.Unmarshal(row.Config, &cfg); err != nil {
		return err
	}
	if integration.EffectiveScionReplyMode(cfg.ReplyMode, row.MailCustomer) != "digest" {
		return nil
	}
	digest := integration.EffectiveScionDigestConfig(row.Config)
	if digest.SummaryMode != "ai" {
		return nil
	}
	if digest.AIProviderID <= 0 {
		return errMissingDigestAIProvider
	}
	provider, err := app.ai.GetProviderByID(digest.AIProviderID)
	if err != nil || provider.Type != aimodels.ProviderTypeCompletion {
		return errMissingDigestAIProvider
	}
	return nil
}

// integrationListItem is the compact row used by the instance list.
type integrationListItem struct {
	ID                 int       `json:"id"`
	Provider           string    `json:"provider"`
	Name               string    `json:"name"`
	Enabled            bool      `json:"enabled"`
	SyncInterval       string    `json:"sync_interval"`
	RedactionEnabled   bool      `json:"redaction_enabled"`
	AIRedactionEnabled bool      `json:"ai_redaction_enabled"`
	InboxID            int       `json:"inbox_id"`
	UpdatedAt          time.Time `json:"updated_at"`
	HasToken           bool      `json:"has_token"`
}

// integrationDetail is the flat configuration returned by the detail endpoints.
type integrationDetail struct {
	ID        int       `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Provider  string    `json:"provider"`
	Name      string    `json:"name"`
	Enabled   bool      `json:"enabled"`

	SyncInterval string `json:"sync_interval"`
	InboxID      int    `json:"inbox_id"`

	MailCustomer  bool   `json:"mail_customer"`
	CloseOnClose  bool   `json:"close_on_close"`
	ClosedStatus  string `json:"closed_status"`
	SLAWarnBefore string `json:"sla_warn_before"`
	SLAWarnMode   string `json:"sla_warn_mode"`

	ReplyMode string             `json:"reply_mode"`
	Digest    *integrationDigest `json:"digest"`

	// SyncDirection is derived from the two flags below, and tells the UI
	// which direction the instance runs in.
	SyncDirection      string   `json:"sync_direction"`
	DirectionAmbiguous bool     `json:"direction_ambiguous"`
	InboundLabels      []string `json:"inbound_labels"`
	OpenedStatus       string   `json:"opened_status"`

	RedactionEnabled      bool                        `json:"redaction_enabled"`
	RedactionTerms        []string                    `json:"redaction_terms"`
	AIRedactionEnabled    bool                        `json:"ai_redaction_enabled"`
	AIRedactionProviderID int                         `json:"ai_redaction_provider_id"`
	RedactionMode         string                      `json:"redaction_mode"`
	RedactionPrompt       string                      `json:"redaction_prompt"`
	RedactionRules        []integration.RedactionRule `json:"redaction_rules"`

	APIToken      string `json:"api_token"`
	WebhookSecret string `json:"webhook_secret"`
	WebhookURL    string `json:"webhook_url"`
	HasToken      bool   `json:"has_token"`

	BaseURL    string                  `json:"base_url"`
	Projects   []string                `json:"projects"`
	Labels     []string                `json:"labels"`
	TriggerTag string                  `json:"trigger_tag"`
	Trigger    *integrationTrigger     `json:"trigger"`
	StatusMap  []integrationStatusRule `json:"status_map"`

	Repositories       []string                  `json:"repositories"`
	OutboundProject    string                    `json:"outbound_project"`
	OutboundRepository string                    `json:"outbound_repository"`
	OutboundRules      []integrationOutboundRule `json:"outbound_rules"`
	TLSInsecure        bool                      `json:"tls_insecure"`
	CACert             string                    `json:"ca_cert"`
	BaselineOnFirstRun bool                      `json:"baseline_on_first_run"`
	SyncComments       bool                      `json:"sync_comments"`
	SyncReplies        bool                      `json:"sync_replies"`
	Tags               []string                  `json:"tags"`

	InboundEnabled  bool      `json:"inbound_enabled"`
	OutboundEnabled bool      `json:"outbound_enabled"`
	InboundSince    time.Time `json:"inbound_since"`
}

// integrationDetailFrom flattens a stored row and hides the stored token while
// keeping the webhook secret visible for pasting into the tracker.
func integrationDetailFrom(app *App, row models.Integration) integrationDetail {
	var cfg struct {
		BaseURL            string                      `json:"base_url"`
		Projects           []string                    `json:"projects"`
		Labels             []string                    `json:"labels"`
		InboundLabels      []string                    `json:"inbound_labels"`
		OpenedStatus       string                      `json:"opened_status"`
		OutboundProject    string                      `json:"outbound_project"`
		OutboundRepository string                      `json:"outbound_repository"`
		OutboundRules      []integrationOutboundRule   `json:"outbound_rules"`
		StatusMap          []integrationStatusRule     `json:"status_map"`
		Trigger            *integrationTrigger         `json:"trigger"`
		RedactionPrompt    string                      `json:"redaction_prompt"`
		RedactionRules     []integration.RedactionRule `json:"redaction_rules"`
		TriggerTag         string                      `json:"trigger_tag"`
		Repositories       []string                    `json:"repositories"`
		TLSInsecure        bool                        `json:"tls_insecure"`
		CACert             string                      `json:"ca_cert"`
		BaselineOnFirstRun *bool                       `json:"baseline_on_first_run"`
		SyncComments       *bool                       `json:"sync_comments"`
		SyncReplies        *bool                       `json:"sync_replies"`
		Tags               []string                    `json:"tags"`
		InboundEnabled     *bool                       `json:"inbound_enabled"`
		OutboundEnabled    *bool                       `json:"outbound_enabled"`
		InboundSince       time.Time                   `json:"inbound_since"`
		ReplyMode          string                      `json:"reply_mode"`
	}
	if err := json.Unmarshal(row.Config, &cfg); err != nil {
		app.lo.Warn("error decoding integration config", "id", row.ID, "provider", row.Provider, "error", err)
	}
	inbound, outbound := providerDirectionDefaults(row.Provider)
	if cfg.InboundEnabled != nil {
		inbound = *cfg.InboundEnabled
	}
	if cfg.OutboundEnabled != nil {
		outbound = *cfg.OutboundEnabled
	}
	baseline := true
	if cfg.BaselineOnFirstRun != nil {
		baseline = *cfg.BaselineOnFirstRun
	}
	syncComments := true
	if cfg.SyncComments != nil {
		syncComments = *cfg.SyncComments
	}
	syncReplies := false
	if row.Provider == "scion" && cfg.SyncReplies != nil {
		syncReplies = *cfg.SyncReplies
	}
	direction, ambiguous := syncDirectionFrom(inbound, outbound)
	if outbound {
		if row.Provider == "gitlab" && cfg.OutboundProject == "" && len(cfg.Projects) > 0 {
			cfg.OutboundProject = cfg.Projects[0]
		}
		if (row.Provider == "github" || row.Provider == "scion") && cfg.OutboundRepository == "" && len(cfg.Repositories) > 0 {
			cfg.OutboundRepository = cfg.Repositories[0]
		}
	}
	trigger := cfg.Trigger
	if trigger == nil && cfg.TriggerTag != "" {
		trigger = &integrationTrigger{Tags: []string{cfg.TriggerTag}}
	}
	if trigger == nil {
		trigger = &integrationTrigger{}
	}
	trigger = &integrationTrigger{
		Tags:       nonNilStrings(trigger.Tags),
		Statuses:   nonNilStrings(trigger.Statuses),
		Priorities: nonNilStrings(trigger.Priorities),
	}
	outboundRules := cfg.OutboundRules
	if len(outboundRules) == 0 {
		target := cfg.OutboundProject
		if row.Provider == "github" || row.Provider == "scion" {
			target = cfg.OutboundRepository
		}
		if target != "" {
			outboundRules = []integrationOutboundRule{{
				Trigger: trigger,
				Target:  target,
				Labels:  nonNilStrings(cfg.Labels),
			}}
		}
	}
	for index := range outboundRules {
		if outboundRules[index].Trigger == nil {
			outboundRules[index].Trigger = &integrationTrigger{}
		}
		outboundRules[index].Trigger.Tags = nonNilStrings(outboundRules[index].Trigger.Tags)
		outboundRules[index].Trigger.Statuses = nonNilStrings(outboundRules[index].Trigger.Statuses)
		outboundRules[index].Trigger.Priorities = nonNilStrings(outboundRules[index].Trigger.Priorities)
		outboundRules[index].Labels = nonNilStrings(outboundRules[index].Labels)
		if outboundRules[index].SLAWarnMode == "" {
			outboundRules[index].SLAWarnMode = row.SLAWarnMode
		}
		if outboundRules[index].SLAWarnBefore == "" {
			outboundRules[index].SLAWarnBefore = row.SLAWarnBefore
		}
	}
	root := strings.TrimRight(app.consts.Load().(*constants).AppBaseURL, "/")
	redactionRules := cfg.RedactionRules
	if redactionRules == nil {
		redactionRules = integration.DefaultRedactionRules()
	}
	var (
		replyMode string
		digest    *integrationDigest
	)
	if row.Provider == "scion" {
		replyMode = integration.EffectiveScionReplyMode(cfg.ReplyMode, row.MailCustomer)
		effective := integration.EffectiveScionDigestConfig(row.Config)
		flushOnReopen := effective.FlushOnReopen
		digest = &integrationDigest{
			SilenceMinutes:     effective.SilenceMinutes,
			MaxWaitMinutes:     effective.MaxWaitMinutes,
			MaxComments:        effective.MaxComments,
			FlushOnClose:       effective.FlushOnClose,
			FlushOnReopen:      &flushOnReopen,
			FlushOnStateChange: &flushOnReopen,
			FlushLabels:        effective.FlushLabels,
			SummaryMode:        effective.SummaryMode,
			AIProviderID:       effective.AIProviderID,
			Template:           effective.Template,
			SummaryPrompt:      effective.SummaryPrompt,
		}
	}
	return integrationDetail{
		ID:                    row.ID,
		CreatedAt:             row.CreatedAt,
		UpdatedAt:             row.UpdatedAt,
		Provider:              row.Provider,
		Name:                  row.Name,
		Enabled:               row.Enabled,
		SyncInterval:          row.SyncInterval,
		InboxID:               row.InboxID,
		MailCustomer:          row.MailCustomer,
		CloseOnClose:          row.CloseOnClose,
		ClosedStatus:          row.ClosedStatus,
		SLAWarnBefore:         row.SLAWarnBefore,
		SLAWarnMode:           row.SLAWarnMode,
		ReplyMode:             replyMode,
		Digest:                digest,
		RedactionEnabled:      row.RedactionEnabled,
		RedactionTerms:        nonNilStrings([]string(row.RedactionTerms)),
		AIRedactionEnabled:    row.AIRedactionEnabled,
		AIRedactionProviderID: row.AIRedactionProviderID,
		RedactionMode:         redactionModeFrom(row.RedactionEnabled, row.AIRedactionEnabled),
		RedactionPrompt:       cfg.RedactionPrompt,
		RedactionRules:        redactionRules,
		APIToken:              "",
		WebhookSecret:         row.WebhookSecret,
		WebhookURL:            root + "/webhooks/integrations/" + row.Provider + "/" + strconv.Itoa(row.ID),
		HasToken:              row.APIToken != "",
		BaseURL:               cfg.BaseURL,
		Projects:              nonNilStrings(cfg.Projects),
		Labels:                nonNilStrings(cfg.Labels),
		InboundLabels:         nonNilStrings(cfg.InboundLabels),
		OpenedStatus:          cfg.OpenedStatus,
		TriggerTag:            cfg.TriggerTag,
		Trigger:               trigger,
		StatusMap:             nonNilStatusRules(cfg.StatusMap),
		Repositories:          nonNilStrings(cfg.Repositories),
		OutboundProject:       cfg.OutboundProject,
		OutboundRepository:    cfg.OutboundRepository,
		OutboundRules:         outboundRules,
		TLSInsecure:           cfg.TLSInsecure,
		CACert:                cfg.CACert,
		BaselineOnFirstRun:    baseline,
		SyncComments:          syncComments,
		SyncReplies:           syncReplies,
		Tags:                  nonNilStrings(cfg.Tags),
		InboundEnabled:        inbound,
		OutboundEnabled:       outbound,
		SyncDirection:         direction,
		DirectionAmbiguous:    ambiguous,
		InboundSince:          cfg.InboundSince,
	}
}

func validIntegrationProvider(provider string) bool {
	return provider == "gitlab" || provider == "github" || provider == "scion"
}

func newRuleID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("rule-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}

func normalizedTriggerMap(trigger integrationTrigger) map[string]any {
	return map[string]any{
		"tags":       nonNilStrings(trigger.Tags),
		"statuses":   nonNilStrings(trigger.Statuses),
		"priorities": nonNilStrings(trigger.Priorities),
	}
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func nonNilStatusRules(in []integrationStatusRule) []integrationStatusRule {
	if in == nil {
		return []integrationStatusRule{}
	}
	return in
}

func providerDirectionDefaults(provider string) (inbound, outbound bool) {
	if provider == "gitlab" || provider == "scion" {
		return false, true
	}
	return true, false
}

// resolveDirection returns the inbound and outbound flags of the instance. The
// sync direction of the request wins; the legacy flags are only read when no
// direction is sent, and they must then point at one direction only.
func resolveDirection(req integrationRequest, provider string, providerConfig map[string]any) (inbound, outbound bool, err error) {
	switch strings.TrimSpace(req.SyncDirection) {
	case syncDirectionInbound:
		return true, false, nil
	case syncDirectionOutbound:
		return false, true, nil
	case "":
	default:
		return false, false, errInvalidSyncDirection
	}

	inboundDefault, outboundDefault := providerDirectionDefaults(provider)
	storedInbound, hasInbound := providerConfig["inbound_enabled"].(bool)
	if !hasInbound {
		storedInbound = inboundDefault
	}
	storedOutbound, hasOutbound := providerConfig["outbound_enabled"].(bool)
	if !hasOutbound {
		storedOutbound = outboundDefault
	}

	switch {
	case req.InboundEnabled != nil && req.OutboundEnabled != nil:
		if *req.InboundEnabled == *req.OutboundEnabled {
			return false, false, errInvalidSyncDirection
		}
		return *req.InboundEnabled, *req.OutboundEnabled, nil
	case req.InboundEnabled != nil:
		return *req.InboundEnabled, !*req.InboundEnabled, nil
	case req.OutboundEnabled != nil:
		return !*req.OutboundEnabled, *req.OutboundEnabled, nil
	}
	return storedInbound, storedOutbound, nil
}

// redactionFlags returns the redaction flags of the instance. The mode of the
// request picks the AI pass; without a mode the legacy flag is kept.
func redactionFlags(req integrationRequest) (enabled, aiEnabled bool) {
	enabled = req.RedactionEnabled
	aiEnabled = req.AIRedactionEnabled
	switch {
	case !enabled:
		return false, false
	case req.RedactionMode == redactionModeOff:
		return false, false
	case req.RedactionMode == redactionModeAI:
		return true, true
	case req.RedactionMode == redactionModeTerms:
		return true, false
	}
	return enabled, aiEnabled
}

// syncDirectionFrom derives the direction shown in the UI. An instance with
// both directions on keeps running both and is reported as ambiguous.
func syncDirectionFrom(inbound, outbound bool) (direction string, ambiguous bool) {
	switch {
	case inbound && outbound:
		return syncDirectionInbound, true
	case outbound:
		return syncDirectionOutbound, false
	default:
		return syncDirectionInbound, false
	}
}

// redactionModeFrom derives the redaction mode from the stored flags.
func redactionModeFrom(enabled, aiEnabled bool) string {
	switch {
	case !enabled:
		return redactionModeOff
	case aiEnabled:
		return redactionModeAI
	default:
		return redactionModeTerms
	}
}

func inboundSinceIsZero(value any) bool {
	text, _ := value.(string)
	if text == "" {
		return true
	}
	parsed, err := time.Parse(time.RFC3339Nano, text)
	return err != nil || parsed.IsZero()
}
