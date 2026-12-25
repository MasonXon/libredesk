package ai

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/abhinavxd/libredesk/internal/ai/models"
	"github.com/abhinavxd/libredesk/internal/crypto"
	"github.com/abhinavxd/libredesk/internal/dbutil"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/stringutil"
	"github.com/jmoiron/sqlx/types"
)

// DefaultRedactionPrompt instructs the AI redaction pass.
const DefaultRedactionPrompt = "你是工单回复脱敏器。删除或替换所有客户标识、其他客户名称、其他环境名称、" +
	"IP/域名、账号、邮箱、手机号、密码、token、密钥、内网地址。保留技术问题的可操作描述。" +
	"只输出脱敏后的文本，不要解释。"

// ProviderView is a provider row for the admin UI. The API key is masked and
// only its presence is reported.
type ProviderView struct {
	ID        int                   `json:"id"`
	CreatedAt time.Time             `json:"created_at"`
	UpdatedAt time.Time             `json:"updated_at"`
	Name      string                `json:"name"`
	Provider  string                `json:"provider"`
	Type      string                `json:"type"`
	IsDefault bool                  `json:"is_default"`
	Config    models.ProviderConfig `json:"config"`
	HasAPIKey bool                  `json:"has_api_key"`
}

// ListProviders returns every provider of a type, default first.
func (m *Manager) ListProviders(providerType string) ([]ProviderView, error) {
	if !validProviderType(providerType) {
		return nil, envelope.NewError(envelope.InputError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	rows := []models.Provider{}
	if err := m.q.ListProvidersByType.Select(&rows, providerType); err != nil {
		m.lo.Error("error listing AI providers", "type", providerType, "error", err)
		return nil, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	views := make([]ProviderView, 0, len(rows))
	for _, row := range rows {
		view, err := m.providerView(row)
		if err != nil {
			return nil, err
		}
		views = append(views, view)
	}
	return views, nil
}

// GetProviderByID returns one provider.
func (m *Manager) GetProviderByID(id int) (ProviderView, error) {
	row, err := m.getProviderRow(id)
	if err != nil {
		return ProviderView{}, err
	}
	return m.providerView(row)
}

// CreateProvider stores a new provider of a type.
func (m *Manager) CreateProvider(name, providerType string, cfg models.ProviderConfig, isDefault bool) (ProviderView, error) {
	if !validProviderType(providerType) {
		return ProviderView{}, envelope.NewError(envelope.InputError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return ProviderView{}, envelope.NewError(envelope.InputError, m.i18n.Ts("globals.messages.empty", "name", m.i18n.T("globals.terms.name")), nil)
	}
	stored, err := m.providerConfigForSave(cfg, "")
	if err != nil {
		return ProviderView{}, err
	}
	raw, err := json.Marshal(stored)
	if err != nil {
		m.lo.Error("error marshaling provider config", "error", err)
		return ProviderView{}, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}

	var row models.Provider
	if err := m.q.InsertProvider.Get(&row, name, "openai", providerType, raw, false); err != nil {
		if dbutil.IsUniqueViolationError(err) {
			return ProviderView{}, envelope.NewError(envelope.ConflictError, m.i18n.T("globals.messages.errorAlreadyExists"), nil)
		}
		m.lo.Error("error creating AI provider", "type", providerType, "error", err)
		return ProviderView{}, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	// The row is inserted without the default flag so the previous default of
	// the type can be cleared first, without tripping the one-default-per-type
	// index. The first provider of a type always becomes its default.
	if isDefault {
		return m.SetDefaultProvider(row.ID)
	}
	if _, hadDefault := m.defaultProviderRow(providerType); !hadDefault {
		return m.SetDefaultProvider(row.ID)
	}
	return m.providerView(row)
}

// UpdateProvider replaces a provider's name and config.
func (m *Manager) UpdateProvider(id int, name string, cfg models.ProviderConfig, isDefault bool) (ProviderView, error) {
	existing, err := m.getProviderRow(id)
	if err != nil {
		return ProviderView{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return ProviderView{}, envelope.NewError(envelope.InputError, m.i18n.Ts("globals.messages.empty", "name", m.i18n.T("globals.terms.name")), nil)
	}
	storedCfg, err := m.decodeProviderConfig(existing.Config)
	if err != nil {
		return ProviderView{}, err
	}
	stored, err := m.providerConfigForSave(cfg, storedCfg.APIKey)
	if err != nil {
		return ProviderView{}, err
	}
	raw, err := json.Marshal(stored)
	if err != nil {
		m.lo.Error("error marshaling provider config", "error", err)
		return ProviderView{}, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}

	var row models.Provider
	if err := m.q.UpdateProvider.Get(&row, id, name, raw); err != nil {
		if dbutil.IsUniqueViolationError(err) {
			return ProviderView{}, envelope.NewError(envelope.ConflictError, m.i18n.T("globals.messages.errorAlreadyExists"), nil)
		}
		m.lo.Error("error updating AI provider", "id", id, "error", err)
		return ProviderView{}, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	switch {
	case isDefault && !row.IsDefault:
		return m.SetDefaultProvider(id)
	case !isDefault && row.IsDefault:
		return m.clearDefaultProvider(id)
	}
	return m.providerView(row)
}

// SetDefaultProvider makes a provider the default of its type.
func (m *Manager) SetDefaultProvider(id int) (ProviderView, error) {
	row, err := m.getProviderRow(id)
	if err != nil {
		return ProviderView{}, err
	}
	if row.IsDefault {
		return m.providerView(row)
	}
	previous, hadDefault := m.defaultProviderRow(row.Type)

	if hadDefault {
		if _, err := m.q.ClearProviderDefault.Exec(previous.ID); err != nil {
			m.lo.Error("error clearing the previous AI provider default", "id", id, "error", err)
			return ProviderView{}, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
		}
	}
	var updated models.Provider
	if err := m.q.MarkProviderDefault.Get(&updated, id); err != nil {
		m.lo.Error("error marking the AI provider default", "id", id, "error", err)
		return ProviderView{}, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	if hadDefault {
		m.reindexIfEmbeddingProviderChanged(previous, updated)
	}
	return m.providerView(updated)
}

// DeleteProvider removes a provider. The default of its type falls back to
// another provider of that type.
func (m *Manager) DeleteProvider(id int) error {
	row, err := m.getProviderRow(id)
	if err != nil {
		return err
	}
	if _, err := m.q.DeleteProvider.Exec(id); err != nil {
		m.lo.Error("error deleting AI provider", "id", id, "error", err)
		return envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	if !row.IsDefault {
		return nil
	}

	views, err := m.ListProviders(row.Type)
	if err != nil {
		return err
	}
	for _, view := range views {
		if view.IsDefault {
			continue
		}
		if _, err := m.SetDefaultProvider(view.ID); err != nil {
			return err
		}
		fallback, err := m.getProviderRow(view.ID)
		if err != nil {
			return err
		}
		m.reindexIfEmbeddingProviderChanged(row, fallback)
		break
	}
	return nil
}

// Redact runs the redaction prompt through the given completion provider.
func (m *Manager) Redact(ctx context.Context, providerID int, text string) (string, error) {
	return m.RedactWithPrompt(ctx, providerID, DefaultRedactionPrompt, text)
}

// RedactWithPrompt runs a custom redaction prompt through the given completion
// provider.
func (m *Manager) RedactWithPrompt(ctx context.Context, providerID int, systemPrompt, text string) (string, error) {
	client, err := m.getProviderClientByID(providerID)
	if err != nil {
		return "", err
	}
	response, err := client.SendPrompt(ctx, models.PromptPayload{SystemPrompt: systemPrompt, UserPrompt: text})
	if err != nil {
		return "", m.providerError(err)
	}
	return strings.TrimSpace(response), nil
}

// TestProviderByID makes one live provider request with the given config; a
// masked api_key uses the key stored for that provider.
func (m *Manager) TestProviderByID(providerID int, in models.ProviderConfig) error {
	row, err := m.getProviderRow(providerID)
	if err != nil {
		return err
	}
	storedKey := ""
	if strings.Contains(in.APIKey, stringutil.PasswordDummy) {
		cfg, err := m.decodeProviderConfig(row.Config)
		if err != nil {
			return err
		}
		// A masked key is only reused for the endpoint it was saved for.
		if in.BaseURL != cfg.BaseURL {
			return envelope.NewError(envelope.InputError, m.i18n.T("ai.invalidAPIKey"), nil)
		}
		if cfg.APIKey != "" {
			decrypted, err := crypto.Decrypt(cfg.APIKey, m.encryptionKey)
			if err != nil {
				m.lo.Error("error decrypting API key", "id", providerID, "error", err)
				return envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
			}
			storedKey = decrypted
		}
	}
	return m.testProviderConfig(row.Type, in, storedKey)
}

// ListProviderModels fetches an OpenAI-compatible provider's model catalog; a
// masked api_key uses the key stored for that provider.
func (m *Manager) ListProviderModels(providerID int, providerType string, in models.ProviderConfig) ([]models.ModelInfo, error) {
	if providerType != models.ProviderTypeCompletion && providerType != models.ProviderTypeEmbedding {
		return nil, envelope.NewError(envelope.InputError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	if strings.TrimSpace(in.BaseURL) == "" {
		return nil, envelope.NewError(envelope.InputError, m.i18n.Ts("globals.messages.empty", "name", m.i18n.T("admin.ai.baseUrl")), nil)
	}

	cfg := in
	cfg.Provider = "openai"
	if strings.Contains(cfg.APIKey, stringutil.PasswordDummy) {
		key, baseURL, err := m.storedProviderAPIKey(providerID, providerType)
		if err != nil {
			return nil, err
		}
		// A masked key is only reused for the endpoint it was saved for.
		if in.BaseURL != baseURL {
			return nil, envelope.NewError(envelope.InputError, m.i18n.T("ai.invalidAPIKey"), nil)
		}
		cfg.APIKey = key
	}

	client := NewOpenAIClient(cfg, m.lo, m.providerHTTPClient, m.WorkspaceLocation())
	modelList, err := client.ListModels(context.Background())
	if err != nil {
		return nil, m.testProviderError(err)
	}
	return modelList, nil
}

// storedProviderAPIKey returns the decrypted key of one provider, or of the
// type's configured provider when providerID is zero.
func (m *Manager) storedProviderAPIKey(providerID int, providerType string) (string, string, error) {
	if providerID <= 0 {
		cfg, err := m.getProviderConfig(providerType)
		if err != nil {
			return "", "", err
		}
		return cfg.APIKey, cfg.BaseURL, nil
	}

	row, err := m.getProviderRow(providerID)
	if err != nil {
		return "", "", err
	}
	cfg, err := m.decodeProviderConfig(row.Config)
	if err != nil {
		return "", "", err
	}
	if cfg.APIKey == "" {
		return "", cfg.BaseURL, nil
	}
	key, err := crypto.Decrypt(cfg.APIKey, m.encryptionKey)
	if err != nil {
		m.lo.Error("error decrypting API key", "id", providerID, "error", err)
		return "", "", envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return key, cfg.BaseURL, nil
}

// getProviderRow returns the stored row of one provider.
func (m *Manager) getProviderRow(id int) (models.Provider, error) {
	var row models.Provider
	if err := m.q.GetProviderByID.Get(&row, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return row, envelope.NewError(envelope.NotFoundError, m.i18n.T("globals.messages.notFound"), nil)
		}
		m.lo.Error("error fetching AI provider", "id", id, "error", err)
		return row, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return row, nil
}

// defaultProviderRow returns the current default provider of a type.
func (m *Manager) defaultProviderRow(providerType string) (models.Provider, bool) {
	var row models.Provider
	if err := m.q.GetProviderByType.Get(&row, providerType); err != nil {
		return models.Provider{}, false
	}
	return row, row.IsDefault
}

// providerView turns a stored row into its API representation with a masked
// API key.
func (m *Manager) providerView(row models.Provider) (ProviderView, error) {
	cfg, err := m.decodeProviderConfig(row.Config)
	if err != nil {
		return ProviderView{}, err
	}
	view := ProviderView{
		ID:        row.ID,
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
		Name:      row.Name,
		Provider:  row.Provider,
		Type:      row.Type,
		IsDefault: row.IsDefault,
		Config:    cfg,
		HasAPIKey: cfg.APIKey != "",
	}
	if view.HasAPIKey {
		view.Config.APIKey = strings.Repeat(stringutil.PasswordDummy, 10)
	}
	return view, nil
}

// providerConfigForSave encrypts the API key of a submitted config. A masked
// key keeps the stored one, so a masked submission does not wipe it.
func (m *Manager) providerConfigForSave(in models.ProviderConfig, storedKey string) (models.ProviderConfig, error) {
	cfg := in
	cfg.Provider = "openai"
	switch {
	case strings.Contains(in.APIKey, stringutil.PasswordDummy):
		cfg.APIKey = storedKey
	case in.APIKey == "":
	case crypto.IsEncrypted(in.APIKey):
		return cfg, envelope.NewError(envelope.InputError, m.i18n.T("admin.ai.reservedSecretPrefix"), nil)
	default:
		enc, err := crypto.Encrypt(in.APIKey, m.encryptionKey)
		if err != nil {
			m.lo.Error("error encrypting API key", "error", err)
			return cfg, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
		}
		cfg.APIKey = enc
	}
	return cfg, nil
}

// decodeProviderConfig decodes a stored provider config.
func (m *Manager) decodeProviderConfig(raw types.JSONText) (models.ProviderConfig, error) {
	var cfg models.ProviderConfig
	if len(raw) == 0 {
		return cfg, nil
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		m.lo.Error("error parsing provider config", "error", err)
		return cfg, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return cfg, nil
}

// getProviderClientByID returns a client for one specific provider.
func (m *Manager) getProviderClientByID(id int) (ProviderClient, error) {
	row, err := m.getProviderRow(id)
	if err != nil {
		return nil, err
	}
	if row.Type != models.ProviderTypeCompletion {
		return nil, envelope.NewError(envelope.InputError, m.i18n.T("ai.providerNotCompletion"), nil)
	}
	cfg, err := m.decodeProviderConfig(row.Config)
	if err != nil {
		return nil, err
	}
	if cfg.APIKey != "" {
		decrypted, err := crypto.Decrypt(cfg.APIKey, m.encryptionKey)
		if err != nil {
			m.lo.Error("error decrypting API key", "id", id, "error", err)
			return nil, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
		}
		cfg.APIKey = decrypted
	}
	// An all-empty provider would post the content to the default OpenAI host without a key.
	if !providerConfigured(cfg) {
		return nil, envelope.NewError(envelope.GeneralError, m.i18n.T("ai.providerUnavailable"), nil)
	}
	return NewOpenAIClient(cfg, m.lo, m.providerHTTPClient, m.WorkspaceLocation()), nil
}

// clearDefaultProvider drops the default flag from a provider.
func (m *Manager) clearDefaultProvider(id int) (ProviderView, error) {
	if _, err := m.q.ClearProviderDefault.Exec(id); err != nil {
		m.lo.Error("error clearing the AI provider default", "id", id, "error", err)
		return ProviderView{}, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return m.GetProviderByID(id)
}

// reindexIfEmbeddingProviderChanged reindexes the knowledge base when the
// default embedding provider changed, because the stored vectors were produced
// by the previous one.
func (m *Manager) reindexIfEmbeddingProviderChanged(old, updated models.Provider) {
	if updated.Type != models.ProviderTypeEmbedding {
		return
	}
	oldCfg, err := m.decodeProviderConfig(old.Config)
	if err != nil {
		return
	}
	newCfg, err := m.decodeProviderConfig(updated.Config)
	if err != nil {
		return
	}
	if oldCfg.Model == newCfg.Model && oldCfg.Dimensions == newCfg.Dimensions && oldCfg.BaseURL == newCfg.BaseURL {
		return
	}
	m.lo.Info("embedding provider changed, reindexing knowledge base",
		"old_model", oldCfg.Model, "new_model", newCfg.Model,
		"old_base_url", oldCfg.BaseURL, "new_base_url", newCfg.BaseURL)
	m.purgeTagEmbeddings()
	m.ReindexAll()
}

// validProviderType reports whether a provider type is known.
func validProviderType(providerType string) bool {
	return providerType == models.ProviderTypeCompletion || providerType == models.ProviderTypeEmbedding
}
