package integration

import (
	"encoding/json"
	"fmt"
	"strings"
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

func TestConfigFromModelReadsInboundImportSettings(t *testing.T) {
	m := &Manager{}
	gitlab, err := m.configFromModel(models.Integration{
		Provider: providerGitLab,
		Enabled:  true,
		APIToken: "token",
		Config: json.RawMessage(`{
			"projects":["team/project"],
			"inbound_enabled":true,
			"inbound_labels":["Bug","urgent"],
			"opened_status":"Open",
			"redaction_prompt":"custom prompt"
		}`),
	})
	if err != nil {
		t.Fatalf("GitLab configFromModel: %v", err)
	}
	if len(gitlab.GitLabInboundLabels) != 2 || gitlab.GitLabInboundLabels[0] != "Bug" {
		t.Fatalf("GitLab inbound labels = %v", gitlab.GitLabInboundLabels)
	}
	if gitlab.OpenedStatus != "Open" || gitlab.RedactionPrompt != "custom prompt" {
		t.Fatalf("GitLab import settings = opened=%q prompt=%q", gitlab.OpenedStatus, gitlab.RedactionPrompt)
	}

	github, err := m.configFromModel(models.Integration{
		Provider: providerGitHub,
		Enabled:  true,
		APIToken: "token",
		Config: json.RawMessage(`{
			"repositories":["acme/widgets"],
			"inbound_labels":["bug"],
			"opened_status":"Pending",
			"redaction_prompt":"custom prompt"
		}`),
	})
	if err != nil {
		t.Fatalf("GitHub configFromModel: %v", err)
	}
	if len(github.GitHubInboundLabels) != 1 || github.GitHubInboundLabels[0] != "bug" {
		t.Fatalf("GitHub inbound labels = %v", github.GitHubInboundLabels)
	}
	if github.OpenedStatus != "Pending" || github.RedactionPrompt != "custom prompt" {
		t.Fatalf("GitHub import settings = opened=%q prompt=%q", github.OpenedStatus, github.RedactionPrompt)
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

func TestConfigFromModelReadsRuleSLA(t *testing.T) {
	m := &Manager{}
	cfg, err := m.configFromModel(models.Integration{
		Provider:      providerGitLab,
		Enabled:       true,
		APIToken:      "token",
		SLAWarnMode:   slaWarnModeAuto,
		SLAWarnBefore: "45m",
		Config: json.RawMessage(`{
			"projects":["team/project"],
			"outbound_rules":[
				{"id":"rule-a","trigger":{"tags":["vip"]},"target":"team/a","sla_warn_mode":"fixed","sla_warn_before":"10m"},
				{"id":"rule-b","trigger":{"tags":["urgent"]},"target":"team/b"},
				{"id":"rule-c","trigger":{"tags":["normal"]},"target":"team/c","sla_warn_mode":"auto"}
			]
		}`),
	})
	if err != nil {
		t.Fatalf("configFromModel: %v", err)
	}
	if cfg.OutboundRules[0].SLAWarnMode != slaWarnModeFixed || cfg.OutboundRules[0].SLAWarnBefore != "10m" {
		t.Fatalf("rule-a SLA = %+v", cfg.OutboundRules[0])
	}
	if cfg.OutboundRules[1].SLAWarnMode != slaWarnModeAuto || cfg.OutboundRules[1].SLAWarnBefore != "45m" {
		t.Fatalf("rule-b SLA should fall back to the integration values: %+v", cfg.OutboundRules[1])
	}
	if cfg.OutboundRules[2].SLAWarnMode != slaWarnModeAuto || cfg.OutboundRules[2].SLAWarnBefore != "45m" {
		t.Fatalf("rule-c SLA = %+v", cfg.OutboundRules[2])
	}

	ruleCfg := cfg.forRule(cfg.OutboundRules[0])
	if ruleCfg.SLAWarnMode != slaWarnModeFixed || ruleCfg.SLAWarnBefore != 10*time.Minute {
		t.Fatalf("rule-a effective SLA = %q/%v", ruleCfg.SLAWarnMode, ruleCfg.SLAWarnBefore)
	}
	ruleCfg = cfg.forRule(cfg.OutboundRules[1])
	if ruleCfg.SLAWarnMode != slaWarnModeAuto || ruleCfg.SLAWarnBefore != 45*time.Minute {
		t.Fatalf("rule-b effective SLA = %q/%v", ruleCfg.SLAWarnMode, ruleCfg.SLAWarnBefore)
	}
	emptyRule := outboundRule{ID: "empty"}
	cfg.SLAWarnBefore = 60 * time.Minute
	ruleCfg = cfg.forRule(emptyRule)
	if ruleCfg.SLAWarnMode != slaWarnModeAuto || ruleCfg.SLAWarnBefore != 60*time.Minute {
		t.Fatalf("empty rule effective SLA = %q/%v", ruleCfg.SLAWarnMode, ruleCfg.SLAWarnBefore)
	}
}

func TestRuleConfigForMappingSelectsRuleSLA(t *testing.T) {
	m := &Manager{}
	cfg, err := m.configFromModel(models.Integration{
		Provider:      providerGitLab,
		Enabled:       true,
		APIToken:      "token",
		SLAWarnMode:   slaWarnModeFixed,
		SLAWarnBefore: "45m",
		Config: json.RawMessage(`{
			"projects":["team/project"],
			"outbound_rules":[
				{"id":"rule-a","trigger":{"tags":["vip"]},"target":"team/a","sla_warn_mode":"fixed","sla_warn_before":"10m"},
				{"id":"rule-b","trigger":{"tags":["urgent"]},"target":"team/b","sla_warn_mode":"fixed","sla_warn_before":"20m"}
			]
		}`),
	})
	if err != nil {
		t.Fatalf("configFromModel: %v", err)
	}
	if got := cfg.ruleConfigForMapping("rule-b").SLAWarnBefore; got != 20*time.Minute {
		t.Fatalf("rule-b mapping SLA = %v", got)
	}
	if got := cfg.ruleConfigForMapping("").SLAWarnBefore; got != 45*time.Minute {
		t.Fatalf("legacy mapping SLA = %v", got)
	}
}

func TestConfigFromModelReadsGapFillSettings(t *testing.T) {
	m := &Manager{}
	cfg, err := m.configFromModel(models.Integration{
		Provider: providerGitHub,
		Enabled:  true,
		APIToken: "token",
		Config: json.RawMessage(`{
			"repositories":["acme/widgets","acme/other"],
			"base_url":"https://ghe.example.com/api/v3/",
			"outbound_repository":"acme/other",
			"opened_status":"Open",
			"trigger":{"tags":["support"],"statuses":["Open"],"priorities":["High"]},
			"status_map":[{"state":"open","label":"in progress","status":"Open"}]
		}`),
	})
	if err != nil {
		t.Fatalf("configFromModel: %v", err)
	}
	if cfg.GitHubBaseURL != "https://ghe.example.com/api/v3" {
		t.Fatalf("GitHub base URL = %q", cfg.GitHubBaseURL)
	}
	if cfg.GitHubOutboundRepository != "acme/other" {
		t.Fatalf("outbound repository = %q", cfg.GitHubOutboundRepository)
	}
	if len(cfg.Trigger.Tags) != 1 || cfg.Trigger.Tags[0] != "support" ||
		len(cfg.Trigger.Statuses) != 1 || len(cfg.Trigger.Priorities) != 1 {
		t.Fatalf("trigger = %+v", cfg.Trigger)
	}
	if len(cfg.StatusMap) != 1 || cfg.StatusMap[0].Label != "in progress" || cfg.StatusMap[0].Status != "Open" {
		t.Fatalf("status map = %+v", cfg.StatusMap)
	}
}

func TestConfigFromModelLegacyTriggerTag(t *testing.T) {
	m := &Manager{}
	cfg, err := m.configFromModel(models.Integration{
		Provider: providerGitLab,
		Enabled:  true,
		APIToken: "token",
		Config:   json.RawMessage(`{"projects":["team/project"],"trigger_tag":"support"}`),
	})
	if err != nil {
		t.Fatalf("configFromModel: %v", err)
	}
	if len(cfg.Trigger.Tags) != 1 || cfg.Trigger.Tags[0] != "support" {
		t.Fatalf("legacy trigger = %+v, want the old trigger_tag", cfg.Trigger)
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

func TestConfigFromModelRedactionRules(t *testing.T) {
	m := &Manager{}

	missing, err := m.configFromModel(models.Integration{
		Provider: providerGitLab,
		Enabled:  true,
		APIToken: "token",
		Config:   json.RawMessage(`{"projects":["team/project"]}`),
	})
	if err != nil {
		t.Fatalf("configFromModel missing rules: %v", err)
	}
	if len(missing.RedactionRules) != 8 {
		t.Fatalf("missing rules = %+v, want the 8 defaults", missing.RedactionRules)
	}

	empty, err := m.configFromModel(models.Integration{
		Provider: providerGitHub,
		Enabled:  true,
		APIToken: "token",
		Config:   json.RawMessage(`{"repositories":["acme/widgets"],"redaction_rules":[]}`),
	})
	if err != nil {
		t.Fatalf("configFromModel empty rules: %v", err)
	}
	if empty.RedactionRules == nil || len(empty.RedactionRules) != 0 {
		t.Fatalf("explicit empty rules = %#v, want an empty list", empty.RedactionRules)
	}

	custom, err := m.configFromModel(models.Integration{
		Provider: providerGitLab,
		Enabled:  true,
		APIToken: "token",
		Config: json.RawMessage(`{
			"projects":["team/project"],
			"redaction_rules":[{"pattern":"ticket-\\d+","replacement":"#","enabled":false}]
		}`),
	})
	if err != nil {
		t.Fatalf("configFromModel custom rules: %v", err)
	}
	if len(custom.RedactionRules) != 1 {
		t.Fatalf("custom rules = %+v", custom.RedactionRules)
	}
	rule := custom.RedactionRules[0]
	if rule.Pattern != `ticket-\d+` || rule.Replacement != "#" || rule.Enabled {
		t.Fatalf("custom rule = %+v", rule)
	}
}

func TestConfigFromModelScion(t *testing.T) {
	m := &Manager{}
	row := models.Integration{
		ID:       11,
		Provider: providerScion,
		Name:     "Scion",
		Enabled:  true,
		APIToken: "scn_pat_x",
		Config: json.RawMessage(`{
			"base_url":"https://scion.example.com/",
			"repositories":["team/project"],
			"labels":["ticket"],
			"inbound_enabled":true,
			"outbound_enabled":false,
			"sync_comments":true,
			"sync_replies":true
		}`),
		RedactionTerms: pq.StringArray{},
	}

	cfg, err := m.configFromModel(row)
	if err != nil {
		t.Fatalf("configFromModel: %v", err)
	}
	if !cfg.ScionEnabled || cfg.GitLabEnabled || cfg.GitHubEnabled || !cfg.Enabled {
		t.Fatalf("enabled flags = gitlab=%v github=%v scion=%v any=%v",
			cfg.GitLabEnabled, cfg.GitHubEnabled, cfg.ScionEnabled, cfg.Enabled)
	}
	if cfg.ScionBaseURL != "https://scion.example.com" {
		t.Fatalf("base url = %q", cfg.ScionBaseURL)
	}
	if len(cfg.ScionRepositories) != 1 || cfg.ScionRepositories[0] != "team/project" {
		t.Fatalf("repositories = %v", cfg.ScionRepositories)
	}
	if !cfg.ScionInboundEnabled || cfg.ScionOutboundEnabled || !cfg.ScionSyncComments {
		t.Fatalf("direction = inbound=%v outbound=%v comments=%v",
			cfg.ScionInboundEnabled, cfg.ScionOutboundEnabled, cfg.ScionSyncComments)
	}
	if !cfg.ScionSyncReplies {
		t.Fatal("sync_replies = false, want true")
	}
}

func TestScionConfigDefaultsAndRuleTarget(t *testing.T) {
	m := &Manager{}
	cfg, err := m.configFromModel(models.Integration{
		Provider: providerScion,
		Enabled:  true,
		APIToken: "token",
		Config:   json.RawMessage(`{"base_url":"https://scion.example.com","repositories":["team/project"]}`),
	})
	if err != nil {
		t.Fatalf("configFromModel: %v", err)
	}
	if cfg.ScionInboundEnabled || !cfg.ScionOutboundEnabled {
		t.Fatalf("direction defaults = inbound=%v outbound=%v", cfg.ScionInboundEnabled, cfg.ScionOutboundEnabled)
	}
	if !cfg.ScionBaselineOnFirstRun || !cfg.ScionSyncComments {
		t.Fatalf("sync defaults = baseline=%v comments=%v", cfg.ScionBaselineOnFirstRun, cfg.ScionSyncComments)
	}
	if cfg.ScionSyncReplies {
		t.Fatal("sync_replies must default to false")
	}
	if got := cfg.scionOutboundRepository(); got != "team/project" {
		t.Fatalf("outbound repository = %q, want team/project", got)
	}
}

func TestScionReplyModeFallsBackToMailCustomer(t *testing.T) {
	cases := []struct {
		name         string
		replyMode    string
		mailCustomer bool
		want         string
	}{
		{name: "legacy mail customer on", mailCustomer: true, want: replyModeImmediate},
		{name: "legacy mail customer off", mailCustomer: false, want: replyModeManual},
		{name: "explicit immediate", replyMode: replyModeImmediate, want: replyModeImmediate},
		{name: "explicit manual", replyMode: replyModeManual, mailCustomer: true, want: replyModeManual},
		{name: "explicit digest", replyMode: replyModeDigest, want: replyModeDigest},
		{name: "invalid falls back", replyMode: "bogus", mailCustomer: true, want: replyModeImmediate},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Config{ScionReplyMode: tc.replyMode, MailCustomer: tc.mailCustomer}
			if got := cfg.scionReplyMode(); got != tc.want {
				t.Fatalf("scionReplyMode() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestConfigFromModelScionDigestDefaults(t *testing.T) {
	m := &Manager{}
	cfg, err := m.configFromModel(models.Integration{
		Provider: providerScion,
		Enabled:  true,
		APIToken: "token",
		Config:   json.RawMessage(`{"base_url":"https://scion.example.com","repositories":["team/project"]}`),
	})
	if err != nil {
		t.Fatalf("configFromModel: %v", err)
	}
	digest := cfg.ScionDigest
	if digest.SilenceMinutes != defaultDigestSilenceMinutes || digest.MaxWaitMinutes != defaultDigestMaxWaitMinutes || digest.MaxComments != defaultDigestMaxComments {
		t.Fatalf("digest defaults = %+v", digest)
	}
	if !digest.FlushOnClose || digest.FlushOnReopen || digest.SummaryMode != summaryModeTemplate {
		t.Fatalf("digest flags = %+v", digest)
	}
	if len(digest.FlushLabels) != 0 || digest.AIProviderID != 0 || digest.Template != "" || digest.SummaryPrompt != "" {
		t.Fatalf("digest empty defaults = %+v", digest)
	}
}

func TestConfigFromModelScionDigestOverridesAndBounds(t *testing.T) {
	m := &Manager{}
	cfg, err := m.configFromModel(models.Integration{
		Provider: providerScion,
		Enabled:  true,
		APIToken: "token",
		Config: json.RawMessage(`{
			"base_url":"https://scion.example.com",
			"repositories":["team/project"],
			"reply_mode":"digest",
			"digest":{
				"silence_minutes":0,
				"max_wait_minutes":45,
				"max_comments":5,
				"flush_on_close":false,
				"flush_on_state_change":true,
				"flush_labels":[" customer-reply ","customer-reply",""],
				"summary_mode":"ai",
				"ai_provider_id":9,
				"template":"<p>{{.Subject}}</p>",
				"summary_prompt":"  自定义提示词  "
			}
		}`),
	})
	if err != nil {
		t.Fatalf("configFromModel: %v", err)
	}
	if cfg.scionReplyMode() != replyModeDigest {
		t.Fatalf("reply mode = %q, want digest", cfg.scionReplyMode())
	}
	digest := cfg.ScionDigest
	if digest.SilenceMinutes != 0 || digest.MaxWaitMinutes != 45 || digest.MaxComments != 5 {
		t.Fatalf("digest numbers = %+v", digest)
	}
	if !digest.FlushOnClose || !digest.FlushOnReopen {
		t.Fatalf("digest flags = %+v", digest)
	}
	if len(digest.FlushLabels) != 1 || digest.FlushLabels[0] != "customer-reply" {
		t.Fatalf("digest labels = %v", digest.FlushLabels)
	}
	if digest.SummaryMode != summaryModeAI || digest.AIProviderID != 9 || digest.Template != "<p>{{.Subject}}</p>" || digest.SummaryPrompt != "自定义提示词" {
		t.Fatalf("digest summary = %+v", digest)
	}

	dirty, err := m.configFromModel(models.Integration{
		Provider: providerScion,
		Enabled:  true,
		APIToken: "token",
		Config: json.RawMessage(`{
			"base_url":"https://scion.example.com",
			"repositories":["team/project"],
			"reply_mode":"bogus",
			"digest":{"silence_minutes":-1,"max_wait_minutes":99999,"max_comments":999,"summary_mode":"bogus","ai_provider_id":-5}
		}`),
	})
	if err != nil {
		t.Fatalf("configFromModel dirty: %v", err)
	}
	if dirty.ScionReplyMode != "" || dirty.scionReplyMode() != replyModeManual {
		t.Fatalf("dirty reply mode = %q / %q", dirty.ScionReplyMode, dirty.scionReplyMode())
	}
	if dirty.ScionDigest.SilenceMinutes != defaultDigestSilenceMinutes ||
		dirty.ScionDigest.MaxWaitMinutes != defaultDigestMaxWaitMinutes ||
		dirty.ScionDigest.MaxComments != defaultDigestMaxComments ||
		dirty.ScionDigest.SummaryMode != summaryModeTemplate ||
		dirty.ScionDigest.AIProviderID != 0 ||
		dirty.ScionDigest.SummaryPrompt != "" {
		t.Fatalf("dirty digest = %+v", dirty.ScionDigest)
	}
}

func TestConfigFromModelScionDigestReopenCompatibility(t *testing.T) {
	m := &Manager{}
	cases := []struct {
		name       string
		digestJSON string
		wantClose  bool
		wantReopen bool
	}{
		{
			name:       "new field false disables reopen",
			digestJSON: `{"flush_on_close":true,"flush_on_reopen":false,"flush_on_state_change":true}`,
			wantClose:  true,
			wantReopen: false,
		},
		{
			name:       "new field true keeps close disabled",
			digestJSON: `{"flush_on_close":false,"flush_on_reopen":true,"flush_on_state_change":false}`,
			wantClose:  false,
			wantReopen: true,
		},
		{
			name:       "legacy state change keeps close enabled",
			digestJSON: `{"flush_on_close":false,"flush_on_state_change":true}`,
			wantClose:  true,
			wantReopen: true,
		},
		{
			name:       "legacy state change false leaves both disabled",
			digestJSON: `{"flush_on_close":false,"flush_on_state_change":false}`,
			wantClose:  false,
			wantReopen: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := m.configFromModel(models.Integration{
				Provider: providerScion,
				Enabled:  true,
				APIToken: "token",
				Config: json.RawMessage(`{
					"base_url":"https://scion.example.com",
					"repositories":["team/project"],
					"reply_mode":"digest",
					"digest":` + tc.digestJSON + `
				}`),
			})
			if err != nil {
				t.Fatalf("configFromModel: %v", err)
			}
			if cfg.ScionDigest.FlushOnClose != tc.wantClose || cfg.ScionDigest.FlushOnReopen != tc.wantReopen {
				t.Fatalf("digest flags = %+v, want close=%v reopen=%v", cfg.ScionDigest, tc.wantClose, tc.wantReopen)
			}
		})
	}
}

func TestConfigFromModelScionDigestTemplateLengthCountsRunes(t *testing.T) {
	m := &Manager{}
	build := func(template string) Config {
		t.Helper()
		raw, err := json.Marshal(map[string]any{
			"base_url":     "https://scion.example.com",
			"repositories": []string{"team/project"},
			"reply_mode":   "digest",
			"digest":       map[string]any{"template": template},
		})
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := m.configFromModel(models.Integration{
			Provider: providerScion,
			Enabled:  true,
			APIToken: "token",
			Config:   raw,
		})
		if err != nil {
			t.Fatalf("configFromModel: %v", err)
		}
		return cfg
	}

	multibyte := strings.Repeat("中", MaxDigestTemplateLen)
	if got := build(multibyte).ScionDigest.Template; got != multibyte {
		t.Fatalf("template with %d runes was dropped", MaxDigestTemplateLen)
	}
	if got := build(multibyte + "中").ScionDigest.Template; got != "" {
		t.Fatalf("over-limit template was kept: %d bytes", len(got))
	}
}

func TestConfigFromModelScionDigestSummaryPromptLengthCountsRunes(t *testing.T) {
	m := &Manager{}
	build := func(prompt string) Config {
		t.Helper()
		raw, err := json.Marshal(map[string]any{
			"base_url":     "https://scion.example.com",
			"repositories": []string{"team/project"},
			"reply_mode":   "digest",
			"digest":       map[string]any{"summary_prompt": prompt},
		})
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := m.configFromModel(models.Integration{
			Provider: providerScion,
			Enabled:  true,
			APIToken: "token",
			Config:   raw,
		})
		if err != nil {
			t.Fatalf("configFromModel: %v", err)
		}
		return cfg
	}

	multibyte := strings.Repeat("中", MaxDigestSummaryPromptLen)
	if got := build(multibyte).ScionDigest.SummaryPrompt; got != multibyte {
		t.Fatalf("summary prompt with %d runes was dropped", MaxDigestSummaryPromptLen)
	}
	if got := build(multibyte + "中").ScionDigest.SummaryPrompt; got != "" {
		t.Fatalf("over-limit summary prompt was kept: %d bytes", len(got))
	}
	if got := build("  自定义提示词  ").ScionDigest.SummaryPrompt; got != "自定义提示词" {
		t.Fatalf("summary prompt was not trimmed: %q", got)
	}
}
