package integration

import (
	"time"
)

const (
	defaultSyncInterval  = time.Minute
	defaultSLAWarnBefore = 30 * time.Minute
	minSyncInterval      = 10 * time.Second
)

// Config is the integration configuration read from settings on every cycle,
// so changes apply without restarting the app.
type Config struct {
	RootURL      string
	SyncInterval time.Duration
	Enabled      bool
	InboxID      int

	MailCustomer  bool
	CloseOnClose  bool
	ClosedStatus  string
	SLAWarnBefore time.Duration

	GitLabEnabled       bool
	GitLabBaseURL       string
	GitLabToken         string
	GitLabProject       string
	GitLabLabels        []string
	GitLabTriggerTag    string
	GitLabWebhookSecret string

	GitHubEnabled            bool
	GitHubToken              string
	GitHubRepositories       []string
	GitHubTLSInsecure        bool
	GitHubCACert             string
	GitHubBaselineOnFirstRun bool
	GitHubSyncComments       bool
	GitHubTags               []string
	GitHubWebhookSecret      string

	RedactionEnabled   bool
	RedactionTerms     []string
	AIRedactionEnabled bool
	AIRedactionURL     string
	AIRedactionKey     string
	AIRedactionModel   string
}

// loadConfig reads the integration settings and normalises them.
func (m *Manager) loadConfig() (Config, error) {
	s, err := m.settings.GetAll()
	if err != nil {
		return Config{}, err
	}

	cfg := Config{
		RootURL:      trimRightSlash(s.RootURL),
		SyncInterval: parseDurationOr(s.SyncInterval, defaultSyncInterval),
		InboxID:      s.InboxID,

		MailCustomer:  s.MailCustomer,
		CloseOnClose:  s.CloseOnClose,
		ClosedStatus:  s.ClosedStatus,
		SLAWarnBefore: parseDurationOr(s.SLAWarnBefore, defaultSLAWarnBefore),

		GitLabEnabled:       s.GitLabEnabled,
		GitLabBaseURL:       trimRightSlash(s.GitLabBaseURL),
		GitLabToken:         s.GitLabToken,
		GitLabProject:       s.GitLabProject,
		GitLabLabels:        nonNil(s.GitLabLabels),
		GitLabTriggerTag:    s.GitLabTriggerTag,
		GitLabWebhookSecret: s.GitLabWebhookSecret,

		GitHubEnabled:            s.GitHubEnabled,
		GitHubToken:              s.GitHubToken,
		GitHubRepositories:       nonNil(s.GitHubRepositories),
		GitHubTLSInsecure:        s.GitHubTLSInsecure,
		GitHubCACert:             s.GitHubCACert,
		GitHubBaselineOnFirstRun: s.GitHubBaselineOnFirstRun,
		GitHubSyncComments:       s.GitHubSyncComments,
		GitHubTags:               nonNil(s.GitHubTags),
		GitHubWebhookSecret:      s.GitHubWebhookSecret,

		RedactionEnabled:   s.RedactionEnabled,
		RedactionTerms:     nonNil(s.RedactionTerms),
		AIRedactionEnabled: s.AIRedactionEnabled,
		AIRedactionURL:     trimRightSlash(s.AIRedactionURL),
		AIRedactionKey:     s.AIRedactionKey,
		AIRedactionModel:   s.AIRedactionModel,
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

	cfg.GitLabEnabled = cfg.GitLabEnabled && cfg.GitLabToken != "" && cfg.GitLabProject != ""
	cfg.GitHubEnabled = cfg.GitHubEnabled && cfg.GitHubToken != "" && len(cfg.GitHubRepositories) > 0
	cfg.Enabled = cfg.GitLabEnabled || cfg.GitHubEnabled

	m.enabled.Store(cfg.Enabled)
	return cfg, nil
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
