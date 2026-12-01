package main

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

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

// handleIntegrationWebhook routes an inbound GitLab or GitHub webhook to the
// instance named in the URL.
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
	if provider == "github" {
		secret = cfg.GitHubWebhookSecret
	}
	if secret == "" {
		app.lo.Warn("integration webhook rejected: no secret configured", "id", id, "provider", provider)
		return r.SendErrorEnvelope(fasthttp.StatusForbidden, "webhook secret not configured", nil, envelope.PermissionError)
	}

	body, err := integrationWebhookBody(r)
	if err != nil {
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
	if err != nil {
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
	if err != nil {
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

	MailCustomer  bool   `json:"mail_customer"`
	CloseOnClose  bool   `json:"close_on_close"`
	ClosedStatus  string `json:"closed_status"`
	SLAWarnBefore string `json:"sla_warn_before"`
	SLAWarnMode   string `json:"sla_warn_mode"`

	RedactionEnabled      bool     `json:"redaction_enabled"`
	RedactionTerms        []string `json:"redaction_terms"`
	AIRedactionEnabled    bool     `json:"ai_redaction_enabled"`
	AIRedactionProviderID int      `json:"ai_redaction_provider_id"`

	APIToken      string `json:"api_token"`
	WebhookSecret string `json:"webhook_secret"`

	BaseURL    string   `json:"base_url"`
	Projects   []string `json:"projects"`
	Labels     []string `json:"labels"`
	TriggerTag *string  `json:"trigger_tag"`

	Repositories       []string `json:"repositories"`
	TLSInsecure        bool     `json:"tls_insecure"`
	CACert             string   `json:"ca_cert"`
	BaselineOnFirstRun *bool    `json:"baseline_on_first_run"`
	SyncComments       *bool    `json:"sync_comments"`
	Tags               []string `json:"tags"`

	InboundEnabled  *bool `json:"inbound_enabled"`
	OutboundEnabled *bool `json:"outbound_enabled"`
}

// toModel splits the flat body into shared columns and provider config.
func (req integrationRequest) toModel(provider string, existingConfig json.RawMessage) (models.Integration, error) {
	providerConfig := map[string]any{}
	if len(existingConfig) > 0 {
		if err := json.Unmarshal(existingConfig, &providerConfig); err != nil {
			return models.Integration{}, err
		}
	}

	inboundDefault, outboundDefault := providerDirectionDefaults(provider)
	existingInbound, hasInbound := providerConfig["inbound_enabled"].(bool)
	if !hasInbound {
		existingInbound = inboundDefault
	}

	switch provider {
	case "gitlab":
		providerConfig["base_url"] = strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")
		providerConfig["projects"] = nonNilStrings(req.Projects)
	case "github":
		providerConfig["repositories"] = nonNilStrings(req.Repositories)
		providerConfig["tls_insecure"] = req.TLSInsecure
		providerConfig["ca_cert"] = strings.TrimSpace(req.CACert)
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
	if _, ok := providerConfig["inbound_enabled"]; !ok {
		providerConfig["inbound_enabled"] = inboundDefault
	}
	if _, ok := providerConfig["outbound_enabled"]; !ok {
		providerConfig["outbound_enabled"] = outboundDefault
	}
	inbound := existingInbound
	if req.InboundEnabled != nil {
		providerConfig["inbound_enabled"] = *req.InboundEnabled
		inbound = *req.InboundEnabled
	}
	if req.OutboundEnabled != nil {
		providerConfig["outbound_enabled"] = *req.OutboundEnabled
	}

	if provider == "gitlab" {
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
		MailCustomer:          req.MailCustomer,
		CloseOnClose:          req.CloseOnClose,
		ClosedStatus:          strings.TrimSpace(req.ClosedStatus),
		SLAWarnBefore:         strings.TrimSpace(req.SLAWarnBefore),
		SLAWarnMode:           strings.TrimSpace(req.SLAWarnMode),
		RedactionEnabled:      req.RedactionEnabled,
		RedactionTerms:        pq.StringArray(nonNilStrings(req.RedactionTerms)),
		AIRedactionEnabled:    req.AIRedactionEnabled,
		AIRedactionProviderID: req.AIRedactionProviderID,
		APIToken:              req.APIToken,
		WebhookSecret:         req.WebhookSecret,
		Config:                raw,
	}, nil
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

	RedactionEnabled      bool     `json:"redaction_enabled"`
	RedactionTerms        []string `json:"redaction_terms"`
	AIRedactionEnabled    bool     `json:"ai_redaction_enabled"`
	AIRedactionProviderID int      `json:"ai_redaction_provider_id"`

	APIToken      string `json:"api_token"`
	WebhookSecret string `json:"webhook_secret"`
	WebhookURL    string `json:"webhook_url"`
	HasToken      bool   `json:"has_token"`

	BaseURL    string   `json:"base_url"`
	Projects   []string `json:"projects"`
	Labels     []string `json:"labels"`
	TriggerTag string   `json:"trigger_tag"`

	Repositories       []string `json:"repositories"`
	TLSInsecure        bool     `json:"tls_insecure"`
	CACert             string   `json:"ca_cert"`
	BaselineOnFirstRun bool     `json:"baseline_on_first_run"`
	SyncComments       bool     `json:"sync_comments"`
	Tags               []string `json:"tags"`

	InboundEnabled  bool      `json:"inbound_enabled"`
	OutboundEnabled bool      `json:"outbound_enabled"`
	InboundSince    time.Time `json:"inbound_since"`
}

// integrationDetailFrom flattens a stored row and hides the stored token while
// keeping the webhook secret visible for pasting into the tracker.
func integrationDetailFrom(app *App, row models.Integration) integrationDetail {
	var cfg struct {
		BaseURL            string    `json:"base_url"`
		Projects           []string  `json:"projects"`
		Labels             []string  `json:"labels"`
		TriggerTag         string    `json:"trigger_tag"`
		Repositories       []string  `json:"repositories"`
		TLSInsecure        bool      `json:"tls_insecure"`
		CACert             string    `json:"ca_cert"`
		BaselineOnFirstRun *bool     `json:"baseline_on_first_run"`
		SyncComments       *bool     `json:"sync_comments"`
		Tags               []string  `json:"tags"`
		InboundEnabled     *bool     `json:"inbound_enabled"`
		OutboundEnabled    *bool     `json:"outbound_enabled"`
		InboundSince       time.Time `json:"inbound_since"`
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
	root := strings.TrimRight(app.consts.Load().(*constants).AppBaseURL, "/")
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
		RedactionEnabled:      row.RedactionEnabled,
		RedactionTerms:        nonNilStrings([]string(row.RedactionTerms)),
		AIRedactionEnabled:    row.AIRedactionEnabled,
		AIRedactionProviderID: row.AIRedactionProviderID,
		APIToken:              "",
		WebhookSecret:         row.WebhookSecret,
		WebhookURL:            root + "/webhooks/integrations/" + row.Provider + "/" + strconv.Itoa(row.ID),
		HasToken:              row.APIToken != "",
		BaseURL:               cfg.BaseURL,
		Projects:              nonNilStrings(cfg.Projects),
		Labels:                nonNilStrings(cfg.Labels),
		TriggerTag:            cfg.TriggerTag,
		Repositories:          nonNilStrings(cfg.Repositories),
		TLSInsecure:           cfg.TLSInsecure,
		CACert:                cfg.CACert,
		BaselineOnFirstRun:    baseline,
		SyncComments:          syncComments,
		Tags:                  nonNilStrings(cfg.Tags),
		InboundEnabled:        inbound,
		OutboundEnabled:       outbound,
		InboundSince:          cfg.InboundSince,
	}
}

func validIntegrationProvider(provider string) bool {
	return provider == "gitlab" || provider == "github"
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func providerDirectionDefaults(provider string) (inbound, outbound bool) {
	if provider == "gitlab" {
		return false, true
	}
	return true, false
}

func inboundSinceIsZero(value any) bool {
	text, _ := value.(string)
	if text == "" {
		return true
	}
	parsed, err := time.Parse(time.RFC3339Nano, text)
	return err != nil || parsed.IsZero()
}
