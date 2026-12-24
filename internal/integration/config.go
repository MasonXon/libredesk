package integration

import (
	"cmp"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/abhinavxd/libredesk/internal/integration/models"
	"github.com/abhinavxd/libredesk/internal/ssrf"
)

const (
	providerGitLab = "gitlab"
	providerGitHub = "github"
	providerScion  = "scion"

	defaultSyncInterval  = time.Minute
	defaultSLAWarnBefore = 30 * time.Minute
	minSyncInterval      = 10 * time.Second

	defaultBaselineOnFirstRun = true
	defaultSyncComments       = true
	defaultSyncReplies        = false

	// slaWarnModeFixed uses the instance's own lead time, slaWarnModeAuto takes
	// it from the ticket's SLA policy.
	slaWarnModeFixed = "fixed"
	slaWarnModeAuto  = "auto"
)

// Config is the runtime configuration of one integration instance.
type Config struct {
	ID        int
	Provider  string
	Name      string
	BrandName string

	RootURL       string
	SyncInterval  time.Duration
	Enabled       bool
	InboxID       int
	Trigger       triggerConfig
	StatusMap     []statusRule
	RuleID        string
	OutboundRules []outboundRule
	dialControl   ssrf.Control

	MailCustomer  bool
	CloseOnClose  bool
	ClosedStatus  string
	SLAWarnBefore time.Duration
	SLAWarnMode   string

	GitLabEnabled            bool
	GitLabBaseURL            string
	GitLabToken              string
	GitLabProjects           []string
	GitLabLabels             []string
	GitLabInboundLabels      []string
	GitLabTriggerTag         string
	GitLabWebhookSecret      string
	GitLabInboundEnabled     bool
	GitLabOutboundEnabled    bool
	GitLabBaselineOnFirstRun bool
	GitLabSyncComments       bool
	GitLabTags               []string
	GitLabInboundSince       time.Time
	GitLabOutboundProject    string

	GitHubEnabled            bool
	GitHubBaseURL            string
	GitHubToken              string
	GitHubRepositories       []string
	GitHubInboundLabels      []string
	GitHubTLSInsecure        bool
	GitHubCACert             string
	GitHubBaselineOnFirstRun bool
	GitHubSyncComments       bool
	GitHubTags               []string
	GitHubWebhookSecret      string
	GitHubInboundEnabled     bool
	GitHubOutboundEnabled    bool
	GitHubTriggerTag         string
	GitHubLabels             []string
	GitHubOutboundRepository string

	ScionEnabled            bool
	ScionBaseURL            string
	ScionToken              string
	ScionRepositories       []string
	ScionLabels             []string
	ScionInboundLabels      []string
	ScionTriggerTag         string
	ScionInboundEnabled     bool
	ScionOutboundEnabled    bool
	ScionBaselineOnFirstRun bool
	ScionSyncComments       bool
	ScionSyncReplies        bool
	ScionTags               []string
	ScionInboundSince       time.Time
	ScionOutboundRepository string
	ScionTLSInsecure        bool
	ScionCACert             string
	ScionWebhookSecret      string

	OpenedStatus       string
	RedactionEnabled   bool
	RedactionRules     []RedactionRule
	RedactionTerms     []string
	RedactionPrompt    string
	AIRedactionEnabled bool
	AIProviderID       int
}

// triggerConfig decides which conversations are pushed to the tracker. All
// non-empty dimensions must match; within one dimension any value matches.
type triggerConfig struct {
	Tags       []string `json:"tags,omitempty"`
	Statuses   []string `json:"statuses,omitempty"`
	Priorities []string `json:"priorities,omitempty"`
}

// outboundRule is one independent push target inside an integration.
type outboundRule struct {
	ID      string        `json:"id,omitempty"`
	Trigger triggerConfig `json:"trigger"`
	Target  string        `json:"target"`
	Labels  []string      `json:"labels,omitempty"`

	SLAWarnMode   string `json:"sla_warn_mode,omitempty"`
	SLAWarnBefore string `json:"sla_warn_before,omitempty"`
}

// statusRule maps an issue state and label to a conversation status. Rules are
// evaluated in order and the first match wins.
type statusRule struct {
	State  string `json:"state,omitempty"`
	Label  string `json:"label,omitempty"`
	Status string `json:"status"`
}

// RedactionRule is one ordered redaction rule. The replacement is a Go
// ReplaceAllString template and may be empty to delete the match.
type RedactionRule struct {
	Pattern     string `json:"pattern"`
	Replacement string `json:"replacement"`
	Enabled     bool   `json:"enabled"`
}

// gitlabConfig is the provider-specific part of a GitLab instance.
type gitlabConfig struct {
	BaseURL  string   `json:"base_url"`
	Projects []string `json:"projects"`
	// Project is the pre-multi-project key, read once so an instance stored
	// before the upgrade keeps working.
	Project    string   `json:"project,omitempty"`
	Labels     []string `json:"labels"`
	TriggerTag string   `json:"trigger_tag"`
	// InboundLabels filters the imported issues by their labels. The filter
	// is an OR: an issue passes when it carries any of the listed labels.
	InboundLabels   []string       `json:"inbound_labels,omitempty"`
	OpenedStatus    string         `json:"opened_status,omitempty"`
	OutboundProject string         `json:"outbound_project,omitempty"`
	StatusMap       []statusRule   `json:"status_map,omitempty"`
	Trigger         *triggerConfig `json:"trigger,omitempty"`
	OutboundRules   []outboundRule `json:"outbound_rules,omitempty"`
	// RedactionPrompt replaces the built-in AI redaction prompt.
	RedactionPrompt string `json:"redaction_prompt,omitempty"`
	// The field has no omitempty so an explicit empty list stays empty instead
	// of being read back as a missing key with its default rules.
	RedactionRules []RedactionRule `json:"redaction_rules"`

	InboundEnabled     *bool     `json:"inbound_enabled,omitempty"`
	OutboundEnabled    *bool     `json:"outbound_enabled,omitempty"`
	BaselineOnFirstRun *bool     `json:"baseline_on_first_run,omitempty"`
	SyncComments       *bool     `json:"sync_comments,omitempty"`
	Tags               []string  `json:"tags,omitempty"`
	InboundSince       time.Time `json:"inbound_since"`
}

// githubConfig is the provider-specific part of a GitHub instance.
type githubConfig struct {
	BaseURL            string          `json:"base_url,omitempty"`
	Repositories       []string        `json:"repositories"`
	InboundLabels      []string        `json:"inbound_labels,omitempty"`
	OpenedStatus       string          `json:"opened_status,omitempty"`
	OutboundRepository string          `json:"outbound_repository,omitempty"`
	StatusMap          []statusRule    `json:"status_map,omitempty"`
	Trigger            *triggerConfig  `json:"trigger,omitempty"`
	OutboundRules      []outboundRule  `json:"outbound_rules,omitempty"`
	RedactionPrompt    string          `json:"redaction_prompt,omitempty"`
	RedactionRules     []RedactionRule `json:"redaction_rules"`
	TLSInsecure        bool            `json:"tls_insecure"`
	CACert             string          `json:"ca_cert"`
	BaselineOnFirstRun *bool           `json:"baseline_on_first_run,omitempty"`
	SyncComments       *bool           `json:"sync_comments,omitempty"`
	Tags               []string        `json:"tags,omitempty"`

	InboundEnabled  *bool    `json:"inbound_enabled,omitempty"`
	OutboundEnabled *bool    `json:"outbound_enabled,omitempty"`
	TriggerTag      string   `json:"trigger_tag,omitempty"`
	Labels          []string `json:"labels,omitempty"`
}

// scionConfig is the provider-specific part of a Scion instance.
type scionConfig struct {
	BaseURL            string          `json:"base_url"`
	Repositories       []string        `json:"repositories"`
	InboundLabels      []string        `json:"inbound_labels,omitempty"`
	OpenedStatus       string          `json:"opened_status,omitempty"`
	OutboundRepository string          `json:"outbound_repository,omitempty"`
	StatusMap          []statusRule    `json:"status_map,omitempty"`
	Trigger            *triggerConfig  `json:"trigger,omitempty"`
	OutboundRules      []outboundRule  `json:"outbound_rules,omitempty"`
	RedactionPrompt    string          `json:"redaction_prompt,omitempty"`
	RedactionRules     []RedactionRule `json:"redaction_rules"`
	TLSInsecure        bool            `json:"tls_insecure"`
	CACert             string          `json:"ca_cert"`
	BaselineOnFirstRun *bool           `json:"baseline_on_first_run,omitempty"`
	SyncComments       *bool           `json:"sync_comments,omitempty"`
	SyncReplies        *bool           `json:"sync_replies,omitempty"`
	Tags               []string        `json:"tags,omitempty"`

	InboundEnabled  *bool     `json:"inbound_enabled,omitempty"`
	OutboundEnabled *bool     `json:"outbound_enabled,omitempty"`
	TriggerTag      string    `json:"trigger_tag,omitempty"`
	Labels          []string  `json:"labels,omitempty"`
	InboundSince    time.Time `json:"inbound_since"`
}

// loadIntegrations reads every instance and turns it into a runtime config.
func (m *Manager) loadIntegrations() ([]Config, error) {
	rootURL, err := m.settings.GetAppRootURL()
	if err != nil {
		return nil, err
	}

	rows, err := m.getIntegrationsWithSecrets("")
	if err != nil {
		return nil, err
	}

	cfgs := make([]Config, 0, len(rows))
	for _, row := range rows {
		cfg, err := m.configFromModel(row)
		if err != nil {
			return nil, err
		}
		cfg.RootURL = trimRightSlash(rootURL)
		cfg.BrandName = m.settings.GetAppBrandName()
		rememberMarkerBrand(cfg.BrandName)
		cfgs = append(cfgs, cfg)
	}
	return cfgs, nil
}

// GetIntegrationConfig returns the runtime config of one instance.
func (m *Manager) GetIntegrationConfig(id int) (Config, error) {
	row, err := m.GetIntegration(id)
	if err != nil {
		return Config{}, err
	}
	cfg, err := m.configFromModel(row)
	if err != nil {
		return Config{}, err
	}
	rootURL, err := m.settings.GetAppRootURL()
	if err != nil {
		return Config{}, err
	}
	cfg.RootURL = trimRightSlash(rootURL)
	cfg.BrandName = m.settings.GetAppBrandName()
	rememberMarkerBrand(cfg.BrandName)
	return cfg, nil
}

// configFromModel maps one stored instance to its runtime config. Only the
// fields of the row's own provider are enabled.
func (m *Manager) configFromModel(row models.Integration) (Config, error) {
	cfg := Config{
		ID:           row.ID,
		Provider:     row.Provider,
		Name:         row.Name,
		SyncInterval: parseDurationOr(row.SyncInterval, defaultSyncInterval),
		InboxID:      row.InboxID,
		dialControl:  m.dialControl,

		MailCustomer:  row.MailCustomer,
		CloseOnClose:  row.CloseOnClose,
		ClosedStatus:  row.ClosedStatus,
		SLAWarnBefore: parseDurationOr(row.SLAWarnBefore, defaultSLAWarnBefore),
		SLAWarnMode:   cmp.Or(row.SLAWarnMode, slaWarnModeFixed),

		RedactionEnabled:   row.RedactionEnabled,
		RedactionTerms:     nonNil([]string(row.RedactionTerms)),
		AIRedactionEnabled: row.AIRedactionEnabled,
		AIProviderID:       row.AIRedactionProviderID,
	}

	switch row.Provider {
	case providerGitLab:
		var providerCfg gitlabConfig
		if err := json.Unmarshal(row.Config, &providerCfg); err != nil {
			return Config{}, err
		}
		cfg.GitLabEnabled = row.Enabled
		cfg.GitLabBaseURL = trimRightSlash(providerCfg.BaseURL)
		cfg.GitLabToken = row.APIToken
		cfg.GitLabProjects = gitLabProjects(providerCfg)
		cfg.GitLabLabels = nonNil(providerCfg.Labels)
		cfg.GitLabInboundLabels = nonNil(providerCfg.InboundLabels)
		cfg.GitLabTriggerTag = providerCfg.TriggerTag
		cfg.GitLabWebhookSecret = row.WebhookSecret
		cfg.GitLabInboundEnabled = boolValue(providerCfg.InboundEnabled, false)
		cfg.GitLabOutboundEnabled = boolValue(providerCfg.OutboundEnabled, true)
		cfg.GitLabBaselineOnFirstRun = boolValue(providerCfg.BaselineOnFirstRun, defaultBaselineOnFirstRun)
		cfg.GitLabSyncComments = boolValue(providerCfg.SyncComments, defaultSyncComments)
		cfg.GitLabTags = nonNil(providerCfg.Tags)
		cfg.GitLabInboundSince = providerCfg.InboundSince
		cfg.GitLabOutboundProject = strings.TrimSpace(providerCfg.OutboundProject)
		cfg.OpenedStatus = providerCfg.OpenedStatus
		cfg.StatusMap = providerCfg.StatusMap
		cfg.Trigger = triggerFromConfig(providerCfg.Trigger, providerCfg.TriggerTag)
		cfg.OutboundRules = providerCfg.OutboundRules
		cfg.RedactionPrompt = providerCfg.RedactionPrompt
		cfg.RedactionRules = providerCfg.RedactionRules
	case providerGitHub:
		var providerCfg githubConfig
		if err := json.Unmarshal(row.Config, &providerCfg); err != nil {
			return Config{}, err
		}
		cfg.GitHubEnabled = row.Enabled
		cfg.GitHubBaseURL = trimRightSlash(providerCfg.BaseURL)
		cfg.GitHubToken = row.APIToken
		cfg.GitHubRepositories = nonNil(providerCfg.Repositories)
		cfg.GitHubInboundLabels = nonNil(providerCfg.InboundLabels)
		cfg.GitHubTLSInsecure = providerCfg.TLSInsecure
		cfg.GitHubCACert = providerCfg.CACert
		cfg.GitHubBaselineOnFirstRun = boolValue(providerCfg.BaselineOnFirstRun, defaultBaselineOnFirstRun)
		cfg.GitHubSyncComments = boolValue(providerCfg.SyncComments, defaultSyncComments)
		cfg.GitHubTags = nonNil(providerCfg.Tags)
		cfg.GitHubWebhookSecret = row.WebhookSecret
		cfg.GitHubInboundEnabled = boolValue(providerCfg.InboundEnabled, true)
		cfg.GitHubOutboundEnabled = boolValue(providerCfg.OutboundEnabled, false)
		cfg.GitHubTriggerTag = providerCfg.TriggerTag
		cfg.GitHubLabels = nonNil(providerCfg.Labels)
		cfg.GitHubOutboundRepository = strings.TrimSpace(providerCfg.OutboundRepository)
		cfg.OpenedStatus = providerCfg.OpenedStatus
		cfg.StatusMap = providerCfg.StatusMap
		cfg.Trigger = triggerFromConfig(providerCfg.Trigger, providerCfg.TriggerTag)
		cfg.OutboundRules = providerCfg.OutboundRules
		cfg.RedactionPrompt = providerCfg.RedactionPrompt
		cfg.RedactionRules = providerCfg.RedactionRules
	case providerScion:
		var providerCfg scionConfig
		if err := json.Unmarshal(row.Config, &providerCfg); err != nil {
			return Config{}, err
		}
		cfg.ScionEnabled = row.Enabled
		cfg.ScionBaseURL = trimScionBaseURL(providerCfg.BaseURL)
		cfg.ScionToken = row.APIToken
		cfg.ScionRepositories = normalizeScionScopes(nonNil(providerCfg.Repositories))
		cfg.ScionLabels = nonNil(providerCfg.Labels)
		cfg.ScionInboundLabels = nonNil(providerCfg.InboundLabels)
		cfg.ScionTriggerTag = providerCfg.TriggerTag
		cfg.ScionInboundEnabled = boolValue(providerCfg.InboundEnabled, false)
		cfg.ScionOutboundEnabled = boolValue(providerCfg.OutboundEnabled, true)
		cfg.ScionBaselineOnFirstRun = boolValue(providerCfg.BaselineOnFirstRun, defaultBaselineOnFirstRun)
		cfg.ScionSyncComments = boolValue(providerCfg.SyncComments, defaultSyncComments)
		cfg.ScionSyncReplies = boolValue(providerCfg.SyncReplies, defaultSyncReplies)
		cfg.ScionTags = nonNil(providerCfg.Tags)
		cfg.ScionInboundSince = providerCfg.InboundSince
		cfg.ScionOutboundRepository = normalizeScionScope(providerCfg.OutboundRepository)
		cfg.ScionTLSInsecure = providerCfg.TLSInsecure
		cfg.ScionCACert = providerCfg.CACert
		cfg.ScionWebhookSecret = row.WebhookSecret
		cfg.OpenedStatus = providerCfg.OpenedStatus
		cfg.StatusMap = providerCfg.StatusMap
		cfg.Trigger = triggerFromConfig(providerCfg.Trigger, providerCfg.TriggerTag)
		cfg.OutboundRules = providerCfg.OutboundRules
		cfg.RedactionPrompt = providerCfg.RedactionPrompt
		cfg.RedactionRules = providerCfg.RedactionRules
	default:
		return Config{}, fmt.Errorf("invalid integration provider: %s", row.Provider)
	}

	for index := range cfg.OutboundRules {
		if cfg.OutboundRules[index].SLAWarnMode == "" {
			cfg.OutboundRules[index].SLAWarnMode = row.SLAWarnMode
		}
		if cfg.OutboundRules[index].SLAWarnBefore == "" {
			cfg.OutboundRules[index].SLAWarnBefore = row.SLAWarnBefore
		}
	}

	if cfg.SyncInterval < minSyncInterval {
		cfg.SyncInterval = minSyncInterval
	}
	if cfg.ClosedStatus == "" {
		cfg.ClosedStatus = "Closed"
	}
	if cfg.GitLabBaseURL == "" {
		cfg.GitLabBaseURL = "https://gitlab.com"
	}
	if cfg.RedactionRules == nil {
		cfg.RedactionRules = DefaultRedactionRules()
	}

	cfg.GitLabEnabled = cfg.GitLabEnabled && cfg.GitLabToken != "" && len(cfg.GitLabProjects) > 0
	cfg.GitHubEnabled = cfg.GitHubEnabled && cfg.GitHubToken != "" && len(cfg.GitHubRepositories) > 0
	cfg.ScionEnabled = cfg.ScionEnabled && cfg.ScionToken != "" && cfg.ScionBaseURL != "" && len(cfg.ScionRepositories) > 0
	cfg.Enabled = cfg.GitLabEnabled || cfg.GitHubEnabled || cfg.ScionEnabled
	return cfg, nil
}

// gitLabProjects returns the instance's projects, falling back to the legacy
// single project key for instances stored before the multi-project upgrade.
func gitLabProjects(cfg gitlabConfig) []string {
	if len(cfg.Projects) > 0 {
		return nonNil(cfg.Projects)
	}
	if project := strings.TrimSpace(cfg.Project); project != "" {
		return []string{project}
	}
	return []string{}
}

func (cfg Config) gitLabOutboundProject() string {
	if project := strings.TrimSpace(cfg.GitLabOutboundProject); project != "" {
		return project
	}
	if len(cfg.GitLabProjects) > 0 {
		return cfg.GitLabProjects[0]
	}
	return ""
}

// The empty legacy rule id matches mappings written before outbound rules.
func (cfg Config) outboundRulesEffective() []outboundRule {
	if len(cfg.OutboundRules) > 0 {
		return cfg.OutboundRules
	}
	legacy := outboundRule{Trigger: cfg.Trigger}
	legacy.SLAWarnMode = cmp.Or(cfg.SLAWarnMode, slaWarnModeFixed)
	switch cfg.Provider {
	case providerGitLab:
		legacy.Target = cfg.gitLabOutboundProject()
		legacy.Labels = cfg.GitLabLabels
	case providerGitHub:
		legacy.Target = cfg.gitHubOutboundRepository()
		legacy.Labels = cfg.GitHubLabels
	case providerScion:
		legacy.Target = cfg.scionOutboundRepository()
		legacy.Labels = cfg.ScionLabels
	}
	legacy.Labels = nonNil(legacy.Labels)
	return []outboundRule{legacy}
}

// Validation runs before config is flattened, so it reads provider rules here.
func (cfg gitlabConfig) outboundRulesEffective() []outboundRule {
	if len(cfg.OutboundRules) > 0 {
		return cfg.OutboundRules
	}
	trigger := triggerFromConfig(cfg.Trigger, cfg.TriggerTag)
	return []outboundRule{{
		Trigger: trigger,
		Target:  strings.TrimSpace(cfg.OutboundProject),
		Labels:  nonNil(cfg.Labels),
	}}
}

func (cfg scionConfig) outboundRulesEffective() []outboundRule {
	if len(cfg.OutboundRules) > 0 {
		return cfg.OutboundRules
	}
	trigger := triggerFromConfig(cfg.Trigger, cfg.TriggerTag)
	return []outboundRule{{
		Trigger: trigger,
		Target:  strings.TrimSpace(cfg.OutboundRepository),
		Labels:  nonNil(cfg.Labels),
	}}
}

func (cfg githubConfig) outboundRulesEffective() []outboundRule {
	if len(cfg.OutboundRules) > 0 {
		return cfg.OutboundRules
	}
	trigger := triggerFromConfig(cfg.Trigger, cfg.TriggerTag)
	return []outboundRule{{
		Trigger: trigger,
		Target:  strings.TrimSpace(cfg.OutboundRepository),
		Labels:  nonNil(cfg.Labels),
	}}
}

// Status mapping and redaction stay instance-level while the target narrows.
func (cfg Config) forRule(rule outboundRule) Config {
	ruleCfg := cfg
	ruleCfg.RuleID = rule.ID
	ruleCfg.Trigger = rule.Trigger
	ruleCfg.SLAWarnMode = cmp.Or(rule.SLAWarnMode, cfg.SLAWarnMode)
	ruleCfg.SLAWarnBefore = parseDurationOr(rule.SLAWarnBefore, cfg.SLAWarnBefore)
	switch cfg.Provider {
	case providerGitLab:
		ruleCfg.GitLabLabels = nonNil(rule.Labels)
		ruleCfg.GitLabOutboundProject = rule.Target
	case providerGitHub:
		ruleCfg.GitHubLabels = nonNil(rule.Labels)
		ruleCfg.GitHubOutboundRepository = rule.Target
	case providerScion:
		ruleCfg.ScionLabels = nonNil(rule.Labels)
		ruleCfg.ScionOutboundRepository = normalizeScionScope(rule.Target)
	}
	return ruleCfg
}

// ruleConfigForMapping selects the rule that created an issue mapping so SLA
// notices use that rule's lead time. Legacy mappings carry an empty rule id,
// which matches the single synthesized legacy rule.
func (cfg Config) ruleConfigForMapping(ruleID string) Config {
	for _, rule := range cfg.outboundRulesEffective() {
		if rule.ID == ruleID {
			return cfg.forRule(rule)
		}
	}
	return cfg
}

func (cfg Config) gitHubOutboundRepository() string {
	if repo := strings.TrimSpace(cfg.GitHubOutboundRepository); repo != "" {
		return repo
	}
	if len(cfg.GitHubRepositories) > 0 {
		return cfg.GitHubRepositories[0]
	}
	return ""
}

// trimScionBaseURL normalises the instance root, tolerating a pasted /api/v1
// suffix instead of appending it twice.
func trimScionBaseURL(raw string) string {
	return strings.TrimSuffix(trimRightSlash(raw), "/api/v1")
}

func (cfg Config) scionOutboundRepository() string {
	if repo := strings.TrimSpace(cfg.ScionOutboundRepository); repo != "" {
		return repo
	}
	if len(cfg.ScionRepositories) > 0 {
		return cfg.ScionRepositories[0]
	}
	return ""
}

func parseDurationOr(value string, fallback time.Duration) time.Duration {
	d, err := time.ParseDuration(value)
	if err != nil || d <= 0 {
		return fallback
	}
	return d
}

func nonNil(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func boolValue(value *bool, fallback bool) bool {
	if value == nil {
		return fallback
	}
	return *value
}
