package integration

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/abhinavxd/libredesk/internal/crypto"
	"github.com/abhinavxd/libredesk/internal/dbutil"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/httputil"
	"github.com/abhinavxd/libredesk/internal/integration/models"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

// ListIntegrations returns the secret-free rows for the API list, optionally
// limited to one provider.
func (m *Manager) ListIntegrations(provider string) ([]models.IntegrationSummary, error) {
	rows := []models.IntegrationSummary{}
	if err := m.q.ListIntegrationSummaries.Select(&rows, provider); err != nil {
		m.lo.Error("error listing integrations", "provider", provider, "error", err)
		return nil, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return rows, nil
}

// getIntegrationsWithSecrets returns every instance with its secrets decrypted
// for the sync runtime.
func (m *Manager) getIntegrationsWithSecrets(provider string) ([]models.Integration, error) {
	rows := []models.Integration{}
	if err := m.q.ListIntegrations.Select(&rows, provider); err != nil {
		m.lo.Error("error listing integrations", "provider", provider, "error", err)
		return nil, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	for i := range rows {
		if err := m.decryptIntegration(&rows[i]); err != nil {
			return nil, err
		}
	}
	return rows, nil
}

// GetIntegration returns one instance with its secrets decrypted.
func (m *Manager) GetIntegration(id int) (models.Integration, error) {
	var row models.Integration
	if err := m.q.GetIntegration.Get(&row, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return row, envelope.NewError(envelope.NotFoundError, m.i18n.T("globals.messages.notFound"), nil)
		}
		m.lo.Error("error fetching integration", "id", id, "error", err)
		return row, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	if err := m.decryptIntegration(&row); err != nil {
		return row, err
	}
	return row, nil
}

// GetIntegrationProvider returns only the provider, so callers that do not need
// secrets are immune to a damaged or rotated encryption key.
func (m *Manager) GetIntegrationProvider(id int) (string, error) {
	var provider string
	if err := m.q.GetIntegrationProvider.Get(&provider, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", envelope.NewError(envelope.NotFoundError, m.i18n.T("globals.messages.notFound"), nil)
		}
		m.lo.Error("error fetching integration provider", "id", id, "error", err)
		return "", envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return provider, nil
}

// CreateIntegration stores a new GitLab, GitHub or Scion connection.
func (m *Manager) CreateIntegration(row models.Integration) (models.Integration, error) {
	if err := m.normalizeIntegration(&row); err != nil {
		return models.Integration{}, err
	}
	if row.WebhookSecret == "" {
		secret, err := newWebhookSecret()
		if err != nil {
			m.lo.Error("error generating integration webhook secret", "error", err)
			return models.Integration{}, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
		}
		row.WebhookSecret = secret
	}

	tx, err := m.db.Beginx()
	if err != nil {
		m.lo.Error("error starting integration transaction", "error", err)
		return models.Integration{}, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtext('integrations'))`); err != nil {
		m.lo.Error("error locking integrations for create", "error", err)
		return models.Integration{}, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	if err := m.checkIntegrationConflicts(tx, row, 0); err != nil {
		return models.Integration{}, err
	}

	encrypted, err := m.encryptIntegration(row)
	if err != nil {
		return models.Integration{}, err
	}

	var created models.Integration
	if err := tx.Stmtx(m.q.InsertIntegration).Get(&created, integrationArgs(encrypted)...); err != nil {
		m.lo.Error("error inserting integration", "provider", row.Provider, "error", err)
		if dbutil.IsUniqueViolationError(err) {
			return models.Integration{}, envelope.NewError(envelope.ConflictError, m.i18n.T("globals.messages.errorAlreadyExists"), nil)
		}
		return models.Integration{}, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	if err := tx.Commit(); err != nil {
		m.lo.Error("error committing integration create", "error", err)
		return models.Integration{}, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	if err := m.decryptIntegration(&created); err != nil {
		return models.Integration{}, err
	}
	m.InvalidateConfigCache()
	return created, nil
}

// UpdateIntegration replaces one instance. An empty API token, AI key or
// webhook secret keeps the stored value.
func (m *Manager) UpdateIntegration(id int, row models.Integration) (models.Integration, error) {
	existing, err := m.GetIntegration(id)
	if err != nil {
		return models.Integration{}, err
	}

	row.ID = id
	row.Provider = existing.Provider
	if row.APIToken == "" {
		row.APIToken = existing.APIToken
	}
	if row.WebhookSecret == "" {
		row.WebhookSecret = existing.WebhookSecret
	}
	// The AI redaction endpoint is no longer configured here; the redaction now
	// runs through a configured AI provider. The old columns are kept as they
	// are so an upgrade does not lose them.
	row.AIRedactionURL = existing.AIRedactionURL
	row.AIRedactionKey = existing.AIRedactionKey
	row.AIRedactionModel = existing.AIRedactionModel
	if err := m.normalizeIntegration(&row); err != nil {
		return models.Integration{}, err
	}

	baselineScionReplies := false
	if row.Provider == providerScion {
		previousReplies := defaultSyncReplies
		var previousConfig scionConfig
		if err := json.Unmarshal(existing.Config, &previousConfig); err == nil {
			previousReplies = boolValue(previousConfig.SyncReplies, defaultSyncReplies)
		}
		nextReplies := defaultSyncReplies
		var nextConfig scionConfig
		if err := json.Unmarshal(row.Config, &nextConfig); err == nil {
			nextReplies = boolValue(nextConfig.SyncReplies, defaultSyncReplies)
		}
		baselineScionReplies = !previousReplies && nextReplies
	}

	tx, err := m.db.Beginx()
	if err != nil {
		m.lo.Error("error starting integration transaction", "error", err)
		return models.Integration{}, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtext('integrations'))`); err != nil {
		m.lo.Error("error locking integrations for update", "error", err)
		return models.Integration{}, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	if err := m.checkIntegrationConflicts(tx, row, id); err != nil {
		return models.Integration{}, err
	}

	encrypted, err := m.encryptIntegration(row)
	if err != nil {
		return models.Integration{}, err
	}

	var updated models.Integration
	args := append([]any{id}, integrationArgs(encrypted)[1:]...)
	if err := tx.Stmtx(m.q.UpdateIntegration).Get(&updated, args...); err != nil {
		m.lo.Error("error updating integration", "id", id, "error", err)
		if dbutil.IsUniqueViolationError(err) {
			return models.Integration{}, envelope.NewError(envelope.ConflictError, m.i18n.T("globals.messages.errorAlreadyExists"), nil)
		}
		return models.Integration{}, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	if baselineScionReplies {
		if _, err := tx.Exec(`
			UPDATE integration_scion_issues si
			SET last_outgoing_message_id = GREATEST(
					si.last_outgoing_message_id,
					COALESCE((
						SELECT MAX(m.id)
						FROM conversation_messages m
						JOIN conversations c ON c.id = m.conversation_id
						WHERE c.uuid = si.conversation_uuid
						  AND m.type = 'outgoing'
						  AND m.private = FALSE
					), 0)
				),
				last_incoming_message_id = GREATEST(
					si.last_incoming_message_id,
					COALESCE((
						SELECT MAX(m.id)
						FROM conversation_messages m
						JOIN conversations c ON c.id = m.conversation_id
						WHERE c.uuid = si.conversation_uuid
						  AND m.type = 'incoming'
						  AND m.private = FALSE
					), 0)
				)
			WHERE si.integration_id = $1`, id); err != nil {
			m.lo.Error("error baselining Scion reply cursor", "id", id, "error", err)
			return models.Integration{}, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
		}
	}
	if err := tx.Commit(); err != nil {
		m.lo.Error("error committing integration update", "error", err)
		return models.Integration{}, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	if err := m.decryptIntegration(&updated); err != nil {
		return models.Integration{}, err
	}
	m.InvalidateConfigCache()
	return updated, nil
}

// DeleteIntegration removes an instance without touching its mappings.
func (m *Manager) DeleteIntegration(id int) error {
	existing, err := m.GetIntegration(id)
	if err != nil {
		return err
	}

	// Mappings outlive the integration row unless they are removed here; a
	// stale mapping would keep syncing a tracker nobody manages any more.
	var cfg struct {
		OutboundRules []outboundRule `json:"outbound_rules"`
	}
	ruleIDs := []string{}
	if len(existing.Config) > 0 {
		if err := json.Unmarshal(existing.Config, &cfg); err != nil {
			m.lo.Warn("error decoding integration config before delete", "id", id, "error", err)
		}
	}
	for _, rule := range cfg.OutboundRules {
		if rule.ID != "" {
			ruleIDs = append(ruleIDs, rule.ID)
		}
	}
	if _, err := m.q.DeleteIntegrationMappings.Exec(id, pq.Array(ruleIDs)); err != nil {
		m.lo.Error("error deleting integration mappings", "id", id, "error", err)
		return envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}

	result, err := m.q.DeleteIntegration.Exec(id)
	if err != nil {
		m.lo.Error("error deleting integration", "id", id, "error", err)
		return envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		m.lo.Error("error reading deleted integration count", "id", id, "error", err)
		return envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	if affected == 0 {
		return envelope.NewError(envelope.NotFoundError, m.i18n.T("globals.messages.notFound"), nil)
	}
	m.InvalidateConfigCache()
	return nil
}

// ToggleIntegration flips the enabled flag of one instance.
func (m *Manager) ToggleIntegration(id int) (models.Integration, error) {
	existing, err := m.GetIntegration(id)
	if err != nil {
		return models.Integration{}, err
	}
	if !existing.Enabled {
		candidate := existing
		candidate.Enabled = true
		if err := m.normalizeIntegration(&candidate); err != nil {
			return models.Integration{}, err
		}
	}

	var row models.Integration
	if err := m.q.ToggleIntegration.Get(&row, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return row, envelope.NewError(envelope.NotFoundError, m.i18n.T("globals.messages.notFound"), nil)
		}
		m.lo.Error("error toggling integration", "id", id, "error", err)
		return row, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	if err := m.decryptIntegration(&row); err != nil {
		return row, err
	}
	m.InvalidateConfigCache()
	return row, nil
}

// integrationArgs returns the insert arguments in table-column order.
func integrationArgs(row models.Integration) []any {
	return []any{
		row.Provider,
		row.Name,
		row.Enabled,
		row.SyncInterval,
		row.InboxID,
		row.MailCustomer,
		row.CloseOnClose,
		row.ClosedStatus,
		row.SLAWarnBefore,
		row.SLAWarnMode,
		row.RedactionEnabled,
		row.RedactionTerms,
		row.AIRedactionEnabled,
		row.AIRedactionURL,
		row.AIRedactionKey,
		row.AIRedactionModel,
		row.AIRedactionProviderID,
		row.APIToken,
		row.WebhookSecret,
		row.Config,
	}
}

// checkIntegrationConflicts rejects a GitLab project or GitHub repository
// already claimed by another instance.
func (m *Manager) checkIntegrationConflicts(tx *sqlx.Tx, row models.Integration, excludeID int) error {
	switch row.Provider {
	case providerGitLab:
		var cfg gitlabConfig
		if err := json.Unmarshal(row.Config, &cfg); err != nil {
			return envelope.NewError(envelope.InputError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
		}
		projects := gitLabProjects(cfg)
		if len(projects) == 0 {
			return nil
		}
		var conflicts int
		if err := tx.Get(&conflicts, `SELECT count(*) FROM integrations
			WHERE provider = 'gitlab' AND id <> $2
			  AND jsonb_exists_any(COALESCE(config->'projects', '[]'::jsonb), $1::text[])`,
			pq.Array(projects), excludeID); err != nil {
			m.lo.Error("error checking GitLab project conflict", "projects", projects, "error", err)
			return envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
		}
		if conflicts > 0 {
			return envelope.NewError(envelope.ConflictError, m.i18n.T("globals.messages.errorAlreadyExists"), nil)
		}
	case providerGitHub:
		var cfg githubConfig
		if err := json.Unmarshal(row.Config, &cfg); err != nil {
			return envelope.NewError(envelope.InputError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
		}
		if len(cfg.Repositories) == 0 {
			return nil
		}
		var conflicts int
		if err := tx.Get(&conflicts, `SELECT count(*) FROM integrations
			WHERE provider = 'github' AND id <> $2
			  AND jsonb_exists_any(COALESCE(config->'repositories', '[]'::jsonb), $1::text[])`,
			pq.Array(cfg.Repositories), excludeID); err != nil {
			m.lo.Error("error checking GitHub repository conflict", "error", err)
			return envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
		}
		if conflicts > 0 {
			return envelope.NewError(envelope.ConflictError, m.i18n.T("globals.messages.errorAlreadyExists"), nil)
		}
	case providerScion:
		var cfg scionConfig
		if err := json.Unmarshal(row.Config, &cfg); err != nil {
			return envelope.NewError(envelope.InputError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
		}
		if len(cfg.Repositories) == 0 {
			return nil
		}
		var conflicts int
		if err := tx.Get(&conflicts, `SELECT count(*) FROM integrations
			WHERE provider = 'scion' AND id <> $2
			  AND jsonb_exists_any(COALESCE(config->'repositories', '[]'::jsonb), $1::text[])`,
			pq.Array(cfg.Repositories), excludeID); err != nil {
			m.lo.Error("error checking Scion repository conflict", "error", err)
			return envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
		}
		if conflicts > 0 {
			return envelope.NewError(envelope.ConflictError, m.i18n.T("globals.messages.errorAlreadyExists"), nil)
		}
	}
	return nil
}

// normalizeIntegration trims and defaults the shared columns and the provider
// specific config before validation and storage.
func (m *Manager) normalizeIntegration(row *models.Integration) error {
	row.Provider = strings.TrimSpace(row.Provider)
	row.Name = strings.TrimSpace(row.Name)
	if row.Name == "" {
		return envelope.NewError(envelope.InputError, m.i18n.Ts("globals.messages.empty", "name", "`name`"), nil)
	}

	row.SyncInterval = strings.TrimSpace(row.SyncInterval)
	if row.SyncInterval == "" {
		row.SyncInterval = "60s"
	}
	interval, err := time.ParseDuration(row.SyncInterval)
	if err != nil || interval < minSyncInterval {
		return envelope.NewError(envelope.InputError, m.i18n.T("validation.invalidDuration"), nil)
	}

	row.ClosedStatus = strings.TrimSpace(row.ClosedStatus)
	if row.ClosedStatus == "" {
		row.ClosedStatus = "Closed"
	}
	row.SLAWarnBefore = strings.TrimSpace(row.SLAWarnBefore)
	if row.SLAWarnBefore == "" {
		row.SLAWarnBefore = "30m"
	}
	warnBefore, err := time.ParseDuration(row.SLAWarnBefore)
	if err != nil || warnBefore <= 0 {
		return envelope.NewError(envelope.InputError, m.i18n.T("validation.invalidDuration"), nil)
	}
	row.SLAWarnMode = strings.TrimSpace(row.SLAWarnMode)
	if row.SLAWarnMode == "" {
		row.SLAWarnMode = slaWarnModeFixed
	}
	if row.SLAWarnMode != slaWarnModeFixed && row.SLAWarnMode != slaWarnModeAuto {
		return envelope.NewError(envelope.InputError, m.i18n.T("validation.invalidValue"), nil)
	}

	row.InboxID = max(row.InboxID, 0)
	row.AIRedactionURL = trimRightSlash(row.AIRedactionURL)
	row.AIRedactionModel = strings.TrimSpace(row.AIRedactionModel)
	row.AIRedactionProviderID = max(row.AIRedactionProviderID, 0)
	if row.RedactionTerms == nil {
		row.RedactionTerms = pq.StringArray{}
	}

	switch row.Provider {
	case providerGitLab:
		cfg := gitlabConfig{}
		if len(row.Config) > 0 {
			if err := json.Unmarshal(row.Config, &cfg); err != nil {
				return envelope.NewError(envelope.InputError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
			}
		}
		rules, err := normalizeRedactionRules(cfg.RedactionRules)
		if err != nil {
			return m.redactionRulesInputError(err)
		}
		cfg.RedactionRules = rules
		cfg.BaseURL = trimRightSlash(cfg.BaseURL)
		if cfg.BaseURL == "" {
			cfg.BaseURL = "https://gitlab.com"
		}
		if !httputil.IsValidHTTPURL(cfg.BaseURL) {
			return envelope.NewError(envelope.InputError, m.i18n.T("validation.invalidUrl"), nil)
		}
		cfg.Projects = trimProjects(cfg.Projects)
		if len(cfg.Projects) == 0 {
			cfg.Projects = trimProjects([]string{cfg.Project})
		}
		cfg.Project = ""
		cfg.Labels = nonNil(cfg.Labels)
		cfg.TriggerTag = strings.TrimSpace(cfg.TriggerTag)
		cfg.OutboundProject = strings.TrimSpace(cfg.OutboundProject)
		inboundOn := cfg.InboundEnabled != nil && *cfg.InboundEnabled
		outboundOn := cfg.OutboundEnabled != nil && *cfg.OutboundEnabled
		if outboundOn && !inboundOn {
			cfg.Projects = outboundOnlyTargets(cfg.outboundRulesEffective(), cfg.Projects)
		}
		cfg.OpenedStatus = strings.TrimSpace(cfg.OpenedStatus)
		normalizeTrigger(cfg.Trigger)
		if err := m.normalizeStatusMap(cfg.StatusMap, cfg.OpenedStatus); err != nil {
			return err
		}
		if row.Enabled && row.APIToken == "" {
			return envelope.NewError(envelope.InputError, m.i18n.Ts("globals.messages.empty", "name", "`api_token`"), nil)
		}
		if row.Enabled && len(cfg.Projects) == 0 {
			return envelope.NewError(envelope.InputError, m.i18n.T("admin.integrations.sync.projects.required"), nil)
		}
		if row.Enabled && inboundOn && row.InboxID <= 0 {
			return envelope.NewError(envelope.InputError, m.i18n.T("admin.integrations.inbound.inboxRequired"), nil)
		}
		if row.Enabled && outboundOn {
			for _, rule := range cfg.outboundRulesEffective() {
				if triggerEmpty(rule.Trigger) {
					return envelope.NewError(envelope.InputError, m.i18n.T("admin.integrations.outbound.trigger.required"), nil)
				}
				if rule.Target == "" {
					return envelope.NewError(envelope.InputError, m.i18n.T("admin.integrations.outbound.target.required"), nil)
				}
				if !slices.Contains(cfg.Projects, rule.Target) {
					return envelope.NewError(envelope.InputError, m.i18n.T("admin.integrations.outbound.target.invalid"), nil)
				}
			}
		}
		raw, err := json.Marshal(cfg)
		if err != nil {
			return envelope.NewError(envelope.InputError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
		}
		row.Config = raw
	case providerGitHub:
		cfg := githubConfig{}
		if len(row.Config) > 0 {
			if err := json.Unmarshal(row.Config, &cfg); err != nil {
				return envelope.NewError(envelope.InputError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
			}
		}
		rules, err := normalizeRedactionRules(cfg.RedactionRules)
		if err != nil {
			return m.redactionRulesInputError(err)
		}
		cfg.RedactionRules = rules
		cfg.Repositories = nonNil(cfg.Repositories)
		cfg.CACert = strings.TrimSpace(cfg.CACert)
		cfg.Tags = nonNil(cfg.Tags)
		cfg.BaseURL = trimRightSlash(cfg.BaseURL)
		cfg.OutboundRepository = strings.TrimSpace(cfg.OutboundRepository)
		inboundOn := cfg.InboundEnabled != nil && *cfg.InboundEnabled
		outboundOn := cfg.OutboundEnabled != nil && *cfg.OutboundEnabled
		if outboundOn && !inboundOn {
			cfg.Repositories = outboundOnlyTargets(cfg.outboundRulesEffective(), cfg.Repositories)
		}
		cfg.OpenedStatus = strings.TrimSpace(cfg.OpenedStatus)
		if cfg.BaseURL != "" && !httputil.IsValidHTTPURL(cfg.BaseURL) {
			return envelope.NewError(envelope.InputError, m.i18n.T("validation.invalidUrl"), nil)
		}
		normalizeTrigger(cfg.Trigger)
		if err := m.normalizeStatusMap(cfg.StatusMap, cfg.OpenedStatus); err != nil {
			return err
		}
		if row.Enabled && row.APIToken == "" {
			return envelope.NewError(envelope.InputError, m.i18n.Ts("globals.messages.empty", "name", "`api_token`"), nil)
		}
		if row.Enabled && len(cfg.Repositories) == 0 {
			return envelope.NewError(envelope.InputError, m.i18n.T("admin.integrations.sync.repositories.required"), nil)
		}
		if row.Enabled && inboundOn && row.InboxID <= 0 {
			return envelope.NewError(envelope.InputError, m.i18n.T("admin.integrations.inbound.inboxRequired"), nil)
		}
		if row.Enabled && outboundOn {
			for _, rule := range cfg.outboundRulesEffective() {
				if triggerEmpty(rule.Trigger) {
					return envelope.NewError(envelope.InputError, m.i18n.T("admin.integrations.outbound.trigger.required"), nil)
				}
				if rule.Target == "" {
					return envelope.NewError(envelope.InputError, m.i18n.T("admin.integrations.outbound.target.required"), nil)
				}
				if !slices.Contains(cfg.Repositories, rule.Target) {
					return envelope.NewError(envelope.InputError, m.i18n.T("admin.integrations.outbound.target.invalid"), nil)
				}
			}
		}
		raw, err := json.Marshal(cfg)
		if err != nil {
			return envelope.NewError(envelope.InputError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
		}
		row.Config = raw
	case providerScion:
		cfg := scionConfig{}
		if len(row.Config) > 0 {
			if err := json.Unmarshal(row.Config, &cfg); err != nil {
				return envelope.NewError(envelope.InputError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
			}
		}
		rules, err := normalizeRedactionRules(cfg.RedactionRules)
		if err != nil {
			return m.redactionRulesInputError(err)
		}
		cfg.RedactionRules = rules
		cfg.BaseURL = trimScionBaseURL(cfg.BaseURL)
		// Organization scopes are stored in one form so conflict checks and
		// outbound target validation compare like with like.
		cfg.Repositories = trimProjects(normalizeScionScopes(cfg.Repositories))
		cfg.Labels = nonNil(cfg.Labels)
		cfg.TriggerTag = strings.TrimSpace(cfg.TriggerTag)
		cfg.OutboundRepository = normalizeScionScope(cfg.OutboundRepository)
		for i := range cfg.OutboundRules {
			cfg.OutboundRules[i].Target = normalizeScionScope(cfg.OutboundRules[i].Target)
		}
		cfg.Tags = nonNil(cfg.Tags)
		cfg.CACert = strings.TrimSpace(cfg.CACert)
		if cfg.BaseURL != "" && !httputil.IsValidHTTPURL(cfg.BaseURL) {
			return envelope.NewError(envelope.InputError, m.i18n.T("validation.invalidUrl"), nil)
		}
		inboundOn := cfg.InboundEnabled != nil && *cfg.InboundEnabled
		outboundOn := cfg.OutboundEnabled != nil && *cfg.OutboundEnabled
		if outboundOn && !inboundOn {
			cfg.Repositories = outboundOnlyTargets(cfg.outboundRulesEffective(), cfg.Repositories)
		}
		cfg.OpenedStatus = strings.TrimSpace(cfg.OpenedStatus)
		normalizeTrigger(cfg.Trigger)
		if err := m.normalizeStatusMap(cfg.StatusMap, cfg.OpenedStatus); err != nil {
			return err
		}
		if row.Enabled && row.APIToken == "" {
			return envelope.NewError(envelope.InputError, m.i18n.Ts("globals.messages.empty", "name", "`api_token`"), nil)
		}
		if row.Enabled && cfg.BaseURL == "" {
			return envelope.NewError(envelope.InputError, m.i18n.T("validation.invalidUrl"), nil)
		}
		if row.Enabled && len(cfg.Repositories) == 0 {
			return envelope.NewError(envelope.InputError, m.i18n.T("admin.integrations.sync.repositories.required"), nil)
		}
		if row.Enabled && inboundOn && row.InboxID <= 0 {
			return envelope.NewError(envelope.InputError, m.i18n.T("admin.integrations.inbound.inboxRequired"), nil)
		}
		if row.Enabled && outboundOn {
			for _, rule := range cfg.outboundRulesEffective() {
				if triggerEmpty(rule.Trigger) {
					return envelope.NewError(envelope.InputError, m.i18n.T("admin.integrations.outbound.trigger.required"), nil)
				}
				if rule.Target == "" {
					return envelope.NewError(envelope.InputError, m.i18n.T("admin.integrations.outbound.target.required"), nil)
				}
				if !slices.Contains(cfg.Repositories, rule.Target) {
					return envelope.NewError(envelope.InputError, m.i18n.T("admin.integrations.outbound.target.invalid"), nil)
				}
			}
		}
		raw, err := json.Marshal(cfg)
		if err != nil {
			return envelope.NewError(envelope.InputError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
		}
		row.Config = raw
	default:
		return envelope.NewError(envelope.InputError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return nil
}

// outboundOnlyTargets narrows the sync scope to the outbound destinations when
// inbound sync is off, so the integration does not accept events from projects
// it only writes to.
func outboundOnlyTargets(rules []outboundRule, scope []string) []string {
	targets := []string{}
	for _, rule := range rules {
		if rule.Target != "" {
			targets = append(targets, rule.Target)
		}
	}
	if len(targets) == 0 {
		return scope
	}
	return trimProjects(targets)
}

func (m *Manager) redactionRulesInputError(err error) error {
	ruleErr, ok := err.(redactionRuleError)
	if !ok {
		return envelope.NewError(envelope.InputError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	params := []string{}
	if ruleErr.number > 0 {
		params = append(params, "number", strconv.Itoa(ruleErr.number))
	}
	if ruleErr.max > 0 {
		params = append(params, "max", strconv.Itoa(ruleErr.max))
	}
	return envelope.NewError(envelope.InputError, m.i18n.Ts(ruleErr.key, params...), nil)
}

// normalizeTrigger trims and de-duplicates the values of every dimension.
func normalizeTrigger(trigger *triggerConfig) {
	if trigger == nil {
		return
	}
	trigger.Tags = trimProjects(trigger.Tags)
	trigger.Statuses = trimProjects(trigger.Statuses)
	trigger.Priorities = trimProjects(trigger.Priorities)
}

// normalizeStatusMap validates the mapping rules and the fallback opened
// status. A nil status store is skipped so unit fixtures without one still
// exercise the rest of the validation.
func (m *Manager) normalizeStatusMap(rules []statusRule, openedStatus string) error {
	if m.statuses == nil {
		return nil
	}
	statuses, err := m.statuses.GetAll()
	if err != nil {
		m.lo.Error("error loading statuses for integration validation", "error", err)
		return envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	known := make(map[string]bool, len(statuses))
	for _, status := range statuses {
		known[strings.ToLower(strings.TrimSpace(status.Name))] = true
	}

	if openedStatus != "" && !known[strings.ToLower(openedStatus)] {
		return envelope.NewError(envelope.InputError, m.i18n.T("admin.integrations.inbound.openedStatus.invalid"), nil)
	}
	for _, rule := range rules {
		state := strings.ToLower(strings.TrimSpace(rule.State))
		if state != "" && state != "open" && state != "closed" {
			return envelope.NewError(envelope.InputError, m.i18n.T("admin.integrations.statusMap.stateInvalid"), nil)
		}
		if strings.TrimSpace(rule.Status) == "" {
			return envelope.NewError(envelope.InputError, m.i18n.T("admin.integrations.statusMap.statusRequired"), nil)
		}
		if !known[strings.ToLower(strings.TrimSpace(rule.Status))] {
			return envelope.NewError(envelope.InputError, m.i18n.T("admin.integrations.statusMap.statusInvalid"), nil)
		}
	}
	return nil
}

// trimProjects drops empty and duplicate project entries.
func trimProjects(projects []string) []string {
	out := make([]string, 0, len(projects))
	seen := map[string]bool{}
	for _, project := range projects {
		project = strings.TrimSpace(project)
		if project == "" || seen[project] {
			continue
		}
		seen[project] = true
		out = append(out, project)
	}
	return out
}

// encryptIntegration encrypts the three secret columns in-place.
func (m *Manager) encryptIntegration(row models.Integration) (models.Integration, error) {
	var err error
	if row.APIToken, err = crypto.Encrypt(row.APIToken, m.encryptionKey); err != nil {
		m.lo.Error("error encrypting integration API token", "error", err)
		return models.Integration{}, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	if row.WebhookSecret, err = crypto.Encrypt(row.WebhookSecret, m.encryptionKey); err != nil {
		m.lo.Error("error encrypting integration webhook secret", "error", err)
		return models.Integration{}, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	if row.AIRedactionKey, err = crypto.Encrypt(row.AIRedactionKey, m.encryptionKey); err != nil {
		m.lo.Error("error encrypting integration AI redaction key", "error", err)
		return models.Integration{}, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return row, nil
}

// decryptIntegration decrypts the three secret columns in-place.
func (m *Manager) decryptIntegration(row *models.Integration) error {
	var err error
	if row.APIToken, err = crypto.Decrypt(row.APIToken, m.encryptionKey); err != nil {
		m.lo.Error("error decrypting integration API token", "id", row.ID, "error", err)
		return envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	if row.WebhookSecret, err = crypto.Decrypt(row.WebhookSecret, m.encryptionKey); err != nil {
		m.lo.Error("error decrypting integration webhook secret", "id", row.ID, "error", err)
		return envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	if row.AIRedactionKey, err = crypto.Decrypt(row.AIRedactionKey, m.encryptionKey); err != nil {
		m.lo.Error("error decrypting integration AI redaction key", "id", row.ID, "error", err)
		return envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return nil
}

// newWebhookSecret returns a random secret for an instance's inbound webhook.
func newWebhookSecret() (string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
