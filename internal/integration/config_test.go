package integration

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/abhinavxd/libredesk/internal/integration/models"
	"github.com/lib/pq"
)

func TestConfigFromModelGitLab(t *testing.T) {
	m := &Manager{}
	row := models.Integration{
		ID:               7,
		Provider:         providerGitLab,
		Name:             "GitLab",
		Enabled:          true,
		SyncInterval:     "5s",
		InboxID:          3,
		MailCustomer:     true,
		CloseOnClose:     true,
		ClosedStatus:     "",
		SLAWarnBefore:    "5m",
		RedactionEnabled: true,
		RedactionTerms:   pq.StringArray{"secret"},
		APIToken:         "token",
		WebhookSecret:    "webhook",
		Config:           json.RawMessage(`{"base_url":"","project":"team/project","labels":["bug"],"trigger_tag":"go"}`),
	}

	cfg, err := m.configFromModel(row)
	if err != nil {
		t.Fatalf("configFromModel: %v", err)
	}
	if cfg.ID != 7 || cfg.Provider != providerGitLab || cfg.Name != "GitLab" {
		t.Fatalf("identity fields = %+v", cfg)
	}
	if cfg.SyncInterval != 10*time.Second {
		t.Fatalf("sync interval = %v, want the 10s minimum", cfg.SyncInterval)
	}
	if cfg.ClosedStatus != "Closed" || cfg.GitLabBaseURL != "https://gitlab.com" {
		t.Fatalf("defaults = closed=%q base_url=%q", cfg.ClosedStatus, cfg.GitLabBaseURL)
	}
	if !cfg.GitLabEnabled || cfg.GitHubEnabled || !cfg.Enabled {
		t.Fatalf("enabled flags = gitlab=%v github=%v any=%v", cfg.GitLabEnabled, cfg.GitHubEnabled, cfg.Enabled)
	}
	if len(cfg.GitLabProjects) != 1 || cfg.GitLabProjects[0] != "team/project" || cfg.GitLabTriggerTag != "go" {
		t.Fatalf("provider config = %+v", cfg)
	}
	if cfg.GitLabInboundEnabled || !cfg.GitLabOutboundEnabled {
		t.Fatalf("direction defaults = inbound=%v outbound=%v", cfg.GitLabInboundEnabled, cfg.GitLabOutboundEnabled)
	}
	if !cfg.GitLabBaselineOnFirstRun || !cfg.GitLabSyncComments {
		t.Fatalf("sync defaults = baseline=%v comments=%v", cfg.GitLabBaselineOnFirstRun, cfg.GitLabSyncComments)
	}
}

func TestConfigFromModelGitHub(t *testing.T) {
	m := &Manager{}
	row := models.Integration{
		ID:             9,
		Provider:       providerGitHub,
		Name:           "GitHub",
		Enabled:        true,
		APIToken:       "token",
		Config:         json.RawMessage(`{"repositories":["acme/widgets"],"sync_comments":true,"tags":["GitHub"]}`),
		RedactionTerms: pq.StringArray{},
	}

	cfg, err := m.configFromModel(row)
	if err != nil {
		t.Fatalf("configFromModel: %v", err)
	}
	if !cfg.GitHubEnabled || cfg.GitLabEnabled || !cfg.Enabled {
		t.Fatalf("enabled flags = gitlab=%v github=%v any=%v", cfg.GitLabEnabled, cfg.GitHubEnabled, cfg.Enabled)
	}
	if !cfg.GitHubSyncComments || len(cfg.GitHubRepositories) != 1 {
		t.Fatalf("GitHub config = %+v", cfg)
	}
	if !cfg.GitHubInboundEnabled || cfg.GitHubOutboundEnabled {
		t.Fatalf("direction defaults = inbound=%v outbound=%v", cfg.GitHubInboundEnabled, cfg.GitHubOutboundEnabled)
	}
	if !cfg.GitHubBaselineOnFirstRun {
		t.Fatalf("baseline default = %v, want true", cfg.GitHubBaselineOnFirstRun)
	}
}

func TestConfigFromModelKeepsExplicitFalseDirections(t *testing.T) {
	m := &Manager{}
	gitlab, err := m.configFromModel(models.Integration{
		Provider: providerGitLab,
		Enabled:  true,
		APIToken: "token",
		Config: json.RawMessage(`{
			"projects":["team/project"],
			"inbound_enabled":false,
			"outbound_enabled":false,
			"baseline_on_first_run":false,
			"sync_comments":false
		}`),
	})
	if err != nil {
		t.Fatalf("GitLab configFromModel: %v", err)
	}
	if gitlab.GitLabInboundEnabled || gitlab.GitLabOutboundEnabled ||
		gitlab.GitLabBaselineOnFirstRun || gitlab.GitLabSyncComments {
		t.Fatalf("explicit false values were not kept: %+v", gitlab)
	}

	github, err := m.configFromModel(models.Integration{
		Provider: providerGitHub,
		Enabled:  true,
		APIToken: "token",
		Config: json.RawMessage(`{
			"repositories":["acme/widgets"],
			"inbound_enabled":false,
			"outbound_enabled":true
		}`),
	})
	if err != nil {
		t.Fatalf("GitHub configFromModel: %v", err)
	}
	if github.GitHubInboundEnabled || !github.GitHubOutboundEnabled {
		t.Fatalf("GitHub directions = inbound=%v outbound=%v", github.GitHubInboundEnabled, github.GitHubOutboundEnabled)
	}
}

func TestConfigFromModelDirectionCombinations(t *testing.T) {
	m := &Manager{}
	for _, provider := range []string{providerGitLab, providerGitHub} {
		for _, inbound := range []bool{false, true} {
			for _, outbound := range []bool{false, true} {
				name := fmt.Sprintf("%s inbound=%v outbound=%v", provider, inbound, outbound)
				t.Run(name, func(t *testing.T) {
					config := fmt.Sprintf(
						`{"inbound_enabled":%v,"outbound_enabled":%v,"projects":["team/project"],"repositories":["acme/widgets"]}`,
						inbound,
						outbound,
					)
					cfg, err := m.configFromModel(models.Integration{
						Provider: provider,
						Enabled:  true,
						APIToken: "token",
						Config:   json.RawMessage(config),
					})
					if err != nil {
						t.Fatalf("configFromModel: %v", err)
					}
					if provider == providerGitLab {
						if cfg.GitLabInboundEnabled != inbound || cfg.GitLabOutboundEnabled != outbound {
							t.Fatalf("GitLab directions = inbound=%v outbound=%v", cfg.GitLabInboundEnabled, cfg.GitLabOutboundEnabled)
						}
						return
					}
					if cfg.GitHubInboundEnabled != inbound || cfg.GitHubOutboundEnabled != outbound {
						t.Fatalf("GitHub directions = inbound=%v outbound=%v", cfg.GitHubInboundEnabled, cfg.GitHubOutboundEnabled)
					}
				})
			}
		}
	}
}

func TestConfigFromModelGitLabInboundFields(t *testing.T) {
	m := &Manager{}
	since := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	cfg, err := m.configFromModel(models.Integration{
		Provider: providerGitLab,
		Enabled:  true,
		APIToken: "token",
		Config: json.RawMessage(fmt.Sprintf(
			`{"projects":["team/project"],"inbound_enabled":true,"tags":["GitLab"],"inbound_since":%q}`,
			since.Format(time.RFC3339),
		)),
	})
	if err != nil {
		t.Fatalf("configFromModel: %v", err)
	}
	if !cfg.GitLabInboundEnabled || len(cfg.GitLabTags) != 1 || !cfg.GitLabInboundSince.Equal(since) {
		t.Fatalf("GitLab inbound config = %+v", cfg)
	}
}

func TestConfigFromModelDisablesIncompleteInstance(t *testing.T) {
	m := &Manager{}

	gitlab, err := m.configFromModel(models.Integration{
		Provider: providerGitLab,
		Enabled:  true,
		Config:   json.RawMessage(`{"project":"team/project"}`),
	})
	if err != nil {
		t.Fatalf("GitLab configFromModel: %v", err)
	}
	if gitlab.GitLabEnabled || gitlab.Enabled {
		t.Fatalf("GitLab without a token was enabled: %+v", gitlab)
	}

	github, err := m.configFromModel(models.Integration{
		Provider: providerGitHub,
		Enabled:  true,
		APIToken: "token",
		Config:   json.RawMessage(`{"repositories":[]}`),
	})
	if err != nil {
		t.Fatalf("GitHub configFromModel: %v", err)
	}
	if github.GitHubEnabled || github.Enabled {
		t.Fatalf("GitHub without repositories was enabled: %+v", github)
	}
}

func TestConfigFromModelLegacyDirectionDefaults(t *testing.T) {
	m := &Manager{}

	gitlab, err := m.configFromModel(models.Integration{
		Provider: providerGitLab,
		Enabled:  true,
		APIToken: "token",
		Config:   json.RawMessage(`{"projects":["team/project"]}`),
	})
	if err != nil {
		t.Fatalf("GitLab configFromModel: %v", err)
	}
	if gitlab.GitLabInboundEnabled || !gitlab.GitLabOutboundEnabled {
		t.Fatalf("legacy GitLab directions = inbound=%v outbound=%v, want false/true",
			gitlab.GitLabInboundEnabled, gitlab.GitLabOutboundEnabled)
	}

	github, err := m.configFromModel(models.Integration{
		Provider: providerGitHub,
		Enabled:  true,
		APIToken: "token",
		Config:   json.RawMessage(`{"repositories":["acme/widgets"]}`),
	})
	if err != nil {
		t.Fatalf("GitHub configFromModel: %v", err)
	}
	if !github.GitHubInboundEnabled || github.GitHubOutboundEnabled {
		t.Fatalf("legacy GitHub directions = inbound=%v outbound=%v, want true/false",
			github.GitHubInboundEnabled, github.GitHubOutboundEnabled)
	}
}
