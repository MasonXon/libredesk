package integration

import (
	"encoding/json"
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
