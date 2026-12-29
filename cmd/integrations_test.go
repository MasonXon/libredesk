package main

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/abhinavxd/libredesk/internal/ai"
	aimodels "github.com/abhinavxd/libredesk/internal/ai/models"
	"github.com/abhinavxd/libredesk/internal/integration"
	"github.com/abhinavxd/libredesk/internal/integration/models"
	"github.com/abhinavxd/libredesk/internal/setting"
	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
	"github.com/zerodha/logf"
)

func boolPtr(value bool) *bool {
	return &value
}

func digestBool(value *bool) bool {
	if value == nil {
		return false
	}
	return *value
}

func decodedIntegrationConfig(t *testing.T, raw json.RawMessage) map[string]any {
	t.Helper()
	config := map[string]any{}
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatalf("decode integration config: %v", err)
	}
	return config
}

func TestIntegrationToModelKeepsUnsubmittedDirectionsAndSince(t *testing.T) {
	since := time.Date(2026, 11, 1, 9, 30, 0, 0, time.UTC)
	row, err := integrationRequest{
		BaseURL:  "https://gitlab.example.com",
		Projects: []string{"team/project"},
	}.toModel("gitlab", json.RawMessage(`{
		"inbound_enabled":true,
		"outbound_enabled":false,
		"inbound_since":"`+since.Format(time.RFC3339Nano)+`"
	}`))
	if err != nil {
		t.Fatalf("toModel: %v", err)
	}

	config := decodedIntegrationConfig(t, row.Config)
	if config["inbound_enabled"] != true || config["outbound_enabled"] != false {
		t.Fatalf("direction keys were overwritten: %+v", config)
	}
	if got := config["inbound_since"]; got != since.Format(time.RFC3339Nano) {
		t.Fatalf("inbound_since = %v, want %v", got, since.Format(time.RFC3339Nano))
	}
}

func TestIntegrationToModelRejectsTwoDirections(t *testing.T) {
	cases := []struct {
		name     string
		inbound  bool
		outbound bool
	}{
		{name: "both off", inbound: false, outbound: false},
		{name: "both on", inbound: true, outbound: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := integrationRequest{
				BaseURL:         "https://gitlab.example.com",
				Projects:        []string{"team/project"},
				InboundEnabled:  boolPointer(tc.inbound),
				OutboundEnabled: boolPointer(tc.outbound),
			}.toModel("gitlab", nil)
			if !errors.Is(err, errInvalidSyncDirection) {
				t.Fatalf("toModel error = %v, want errInvalidSyncDirection for inbound=%v outbound=%v", err, tc.inbound, tc.outbound)
			}
		})
	}
}

func TestIntegrationToModelRefreshesInboundSinceWhenTurnedOn(t *testing.T) {
	since := time.Date(2026, 11, 1, 9, 30, 0, 0, time.UTC)
	row, err := integrationRequest{
		BaseURL:        "https://gitlab.example.com",
		Projects:       []string{"team/project"},
		InboundEnabled: boolPointer(true),
	}.toModel("gitlab", json.RawMessage(`{
		"inbound_enabled":false,
		"inbound_since":"`+since.Format(time.RFC3339Nano)+`"
	}`))
	if err != nil {
		t.Fatalf("toModel: %v", err)
	}

	config := decodedIntegrationConfig(t, row.Config)
	text, _ := config["inbound_since"].(string)
	refreshed, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		t.Fatalf("parse refreshed inbound_since %q: %v", text, err)
	}
	if !refreshed.After(since) {
		t.Fatalf("inbound_since = %v, want a value after %v", refreshed, since)
	}
}

func TestIntegrationToModelKeepsInboundSinceWhileEnabled(t *testing.T) {
	since := time.Date(2026, 11, 1, 9, 30, 0, 0, time.UTC)
	row, err := integrationRequest{
		BaseURL:        "https://gitlab.example.com",
		Projects:       []string{"team/project"},
		InboundEnabled: boolPointer(true),
	}.toModel("gitlab", json.RawMessage(`{
		"inbound_enabled":true,
		"inbound_since":"`+since.Format(time.RFC3339Nano)+`"
	}`))
	if err != nil {
		t.Fatalf("toModel: %v", err)
	}

	config := decodedIntegrationConfig(t, row.Config)
	if got := config["inbound_since"]; got != since.Format(time.RFC3339Nano) {
		t.Fatalf("inbound_since = %v, want %v", got, since.Format(time.RFC3339Nano))
	}
}

func TestIntegrationToModelCreateUsesProviderDirectionDefaults(t *testing.T) {
	cases := []struct {
		provider string
		inbound  bool
		outbound bool
	}{
		{provider: "gitlab", inbound: false, outbound: true},
		{provider: "github", inbound: true, outbound: false},
	}

	for _, tc := range cases {
		t.Run(tc.provider, func(t *testing.T) {
			row, err := integrationRequest{}.toModel(tc.provider, nil)
			if err != nil {
				t.Fatalf("toModel: %v", err)
			}
			config := decodedIntegrationConfig(t, row.Config)
			if config["inbound_enabled"] != tc.inbound || config["outbound_enabled"] != tc.outbound {
				t.Fatalf("directions = inbound=%v outbound=%v, want %v/%v",
					config["inbound_enabled"], config["outbound_enabled"], tc.inbound, tc.outbound)
			}
		})
	}
}

func TestIntegrationToModelKeepsTriggerTagWhenUnsubmitted(t *testing.T) {
	row, err := integrationRequest{
		BaseURL:  "https://gitlab.example.com",
		Projects: []string{"team/project"},
	}.toModel("gitlab", json.RawMessage(`{
		"projects":["team/project"],
		"trigger_tag":"转研发"
	}`))
	if err != nil {
		t.Fatalf("toModel: %v", err)
	}
	if got := decodedIntegrationConfig(t, row.Config)["trigger_tag"]; got != "转研发" {
		t.Fatalf("trigger_tag = %v, want the stored value", got)
	}

	empty := ""
	row, err = integrationRequest{
		BaseURL:    "https://gitlab.example.com",
		Projects:   []string{"team/project"},
		TriggerTag: &empty,
	}.toModel("gitlab", json.RawMessage(`{
		"projects":["team/project"],
		"trigger_tag":"转研发"
	}`))
	if err != nil {
		t.Fatalf("toModel: %v", err)
	}
	if got := decodedIntegrationConfig(t, row.Config)["trigger_tag"]; got != "" {
		t.Fatalf("trigger_tag = %v, want an explicit clear", got)
	}
}

func TestIntegrationToModelLegacyConfigKeepsInboundOffWithoutSince(t *testing.T) {
	row, err := integrationRequest{
		BaseURL:  "https://gitlab.example.com",
		Projects: []string{"team/project"},
	}.toModel("gitlab", json.RawMessage(`{
		"projects":["team/project"],
		"outbound_enabled":true
	}`))
	if err != nil {
		t.Fatalf("toModel: %v", err)
	}

	config := decodedIntegrationConfig(t, row.Config)
	if config["inbound_enabled"] != false {
		t.Fatalf("inbound_enabled = %v, want false", config["inbound_enabled"])
	}
	if _, ok := config["inbound_since"]; ok {
		t.Fatalf("inbound_since was written while inbound is off: %+v", config)
	}
}

func TestIntegrationToModelFirstInboundEnableWritesSince(t *testing.T) {
	row, err := integrationRequest{
		BaseURL:        "https://gitlab.example.com",
		Projects:       []string{"team/project"},
		InboundEnabled: boolPointer(true),
	}.toModel("gitlab", json.RawMessage(`{"projects":["team/project"]}`))
	if err != nil {
		t.Fatalf("toModel: %v", err)
	}

	config := decodedIntegrationConfig(t, row.Config)
	if config["inbound_enabled"] != true {
		t.Fatalf("inbound_enabled = %v, want true", config["inbound_enabled"])
	}
	text, _ := config["inbound_since"].(string)
	since, err := time.Parse(time.RFC3339Nano, text)
	if err != nil || since.IsZero() {
		t.Fatalf("inbound_since = %q, want a non-zero timestamp (err=%v)", text, err)
	}
}

func TestIntegrationToModelSkipsInboundSinceWhenBaselineDisabled(t *testing.T) {
	row, err := integrationRequest{
		BaseURL:            "https://gitlab.example.com",
		Projects:           []string{"team/project"},
		InboundEnabled:     boolPointer(true),
		BaselineOnFirstRun: boolPointer(false),
	}.toModel("gitlab", json.RawMessage(`{"inbound_enabled":false}`))
	if err != nil {
		t.Fatalf("toModel: %v", err)
	}

	config := decodedIntegrationConfig(t, row.Config)
	if _, ok := config["inbound_since"]; ok {
		t.Fatalf("inbound_since was written while baseline is disabled: %+v", config)
	}
}

func TestIntegrationToModelUsesExistingBaselineWhenRequestOmitsIt(t *testing.T) {
	row, err := integrationRequest{
		BaseURL:        "https://gitlab.example.com",
		Projects:       []string{"team/project"},
		InboundEnabled: boolPointer(true),
	}.toModel("gitlab", json.RawMessage(`{
		"inbound_enabled":false,
		"baseline_on_first_run":false
	}`))
	if err != nil {
		t.Fatalf("toModel: %v", err)
	}

	config := decodedIntegrationConfig(t, row.Config)
	if _, ok := config["inbound_since"]; ok {
		t.Fatalf("inbound_since was written while the stored baseline is disabled: %+v", config)
	}
}

func TestIntegrationToModelTranslatesSyncDirection(t *testing.T) {
	cases := []struct {
		direction string
		inbound   bool
		outbound  bool
	}{
		{direction: syncDirectionInbound, inbound: true, outbound: false},
		{direction: syncDirectionOutbound, inbound: false, outbound: true},
	}

	for _, tc := range cases {
		t.Run(tc.direction, func(t *testing.T) {
			row, err := integrationRequest{
				SyncDirection: tc.direction,
				BaseURL:       "https://gitlab.example.com",
				Projects:      []string{"team/project"},
			}.toModel("gitlab", json.RawMessage(`{"inbound_enabled":false,"outbound_enabled":true}`))
			if err != nil {
				t.Fatalf("toModel: %v", err)
			}
			config := decodedIntegrationConfig(t, row.Config)
			if config["inbound_enabled"] != tc.inbound || config["outbound_enabled"] != tc.outbound {
				t.Fatalf("directions = inbound=%v outbound=%v, want %v/%v",
					config["inbound_enabled"], config["outbound_enabled"], tc.inbound, tc.outbound)
			}
		})
	}
}

func TestIntegrationToModelSyncDirectionWinsOverLegacyFlags(t *testing.T) {
	row, err := integrationRequest{
		SyncDirection:   syncDirectionInbound,
		InboundEnabled:  boolPointer(false),
		OutboundEnabled: boolPointer(false),
		BaseURL:         "https://gitlab.example.com",
		Projects:        []string{"team/project"},
	}.toModel("gitlab", nil)
	if err != nil {
		t.Fatalf("toModel: %v", err)
	}

	config := decodedIntegrationConfig(t, row.Config)
	if config["inbound_enabled"] != true || config["outbound_enabled"] != false {
		t.Fatalf("sync direction did not win: %+v", config)
	}
}

func TestIntegrationToModelRejectsUnknownSyncDirection(t *testing.T) {
	_, err := integrationRequest{
		SyncDirection: "both",
		BaseURL:       "https://gitlab.example.com",
		Projects:      []string{"team/project"},
	}.toModel("gitlab", nil)
	if !errors.Is(err, errInvalidSyncDirection) {
		t.Fatalf("toModel error = %v, want errInvalidSyncDirection", err)
	}
}

func TestIntegrationToModelTranslatesRedactionMode(t *testing.T) {
	cases := []struct {
		name        string
		mode        string
		enabled     bool
		aiEnabled   bool
		providerID  int
		wantEnabled bool
		wantAI      bool
	}{
		{name: "terms", mode: redactionModeTerms, enabled: true, aiEnabled: true, wantEnabled: true, wantAI: false},
		{name: "ai", mode: redactionModeAI, enabled: true, aiEnabled: false, providerID: 12, wantEnabled: true, wantAI: true},
		{name: "off", mode: redactionModeOff, enabled: true, aiEnabled: true, wantEnabled: false, wantAI: false},
		{name: "disabled switch", mode: redactionModeAI, enabled: false, aiEnabled: true, wantEnabled: false, wantAI: false},
		{name: "legacy ai flag", mode: "", enabled: true, aiEnabled: true, providerID: 12, wantEnabled: true, wantAI: true},
		{name: "legacy terms flag", mode: "", enabled: true, aiEnabled: false, wantEnabled: true, wantAI: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			row, err := integrationRequest{
				BaseURL:               "https://gitlab.example.com",
				Projects:              []string{"team/project"},
				RedactionEnabled:      tc.enabled,
				AIRedactionEnabled:    tc.aiEnabled,
				AIRedactionProviderID: tc.providerID,
				RedactionMode:         tc.mode,
			}.toModel("gitlab", nil)
			if err != nil {
				t.Fatalf("toModel: %v", err)
			}
			if row.RedactionEnabled != tc.wantEnabled || row.AIRedactionEnabled != tc.wantAI {
				t.Fatalf("redaction = enabled:%v ai:%v, want %v/%v",
					row.RedactionEnabled, row.AIRedactionEnabled, tc.wantEnabled, tc.wantAI)
			}
		})
	}
}

func TestIntegrationToModelRejectsAIRedactionWithoutProvider(t *testing.T) {
	cases := []struct {
		name       string
		mode       string
		providerID int
	}{
		{name: "zero provider", mode: redactionModeAI, providerID: 0},
		{name: "negative provider", mode: redactionModeAI, providerID: -1},
		{name: "legacy ai flag without provider", mode: "", providerID: 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := integrationRequest{
				BaseURL:               "https://gitlab.example.com",
				Projects:              []string{"team/project"},
				RedactionEnabled:      true,
				AIRedactionEnabled:    true,
				RedactionMode:         tc.mode,
				AIRedactionProviderID: tc.providerID,
			}.toModel("gitlab", nil)
			if !errors.Is(err, errMissingAIProvider) {
				t.Fatalf("toModel error = %v, want errMissingAIProvider", err)
			}
		})
	}
}

func TestIntegrationToModelStoresInboundSettings(t *testing.T) {
	openedStatus := "Open"
	redactionPrompt := " be careful "
	row, err := integrationRequest{
		SyncDirection:         syncDirectionInbound,
		BaseURL:               "https://gitlab.example.com",
		Projects:              []string{"team/project"},
		InboundLabels:         []string{"bug", "urgent"},
		OpenedStatus:          &openedStatus,
		RedactionPrompt:       &redactionPrompt,
		RedactionEnabled:      true,
		RedactionMode:         redactionModeAI,
		AIRedactionProviderID: 12,
	}.toModel("gitlab", nil)
	if err != nil {
		t.Fatalf("toModel: %v", err)
	}

	config := decodedIntegrationConfig(t, row.Config)
	labels, _ := config["inbound_labels"].([]any)
	if len(labels) != 2 || labels[0] != "bug" {
		t.Fatalf("inbound_labels = %v", config["inbound_labels"])
	}
	if config["opened_status"] != "Open" {
		t.Fatalf("opened_status = %v", config["opened_status"])
	}
	if config["redaction_prompt"] != "be careful" {
		t.Fatalf("redaction_prompt = %v", config["redaction_prompt"])
	}
}

func TestSyncDirectionFrom(t *testing.T) {
	cases := []struct {
		name          string
		inbound       bool
		outbound      bool
		wantDirection string
		wantAmbiguous bool
	}{
		{name: "inbound only", inbound: true, outbound: false, wantDirection: syncDirectionInbound},
		{name: "outbound only", inbound: false, outbound: true, wantDirection: syncDirectionOutbound},
		{name: "both on", inbound: true, outbound: true, wantDirection: syncDirectionInbound, wantAmbiguous: true},
		{name: "both off", inbound: false, outbound: false, wantDirection: syncDirectionInbound},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			direction, ambiguous := syncDirectionFrom(tc.inbound, tc.outbound)
			if direction != tc.wantDirection || ambiguous != tc.wantAmbiguous {
				t.Fatalf("syncDirectionFrom(%v, %v) = %q/%v, want %q/%v",
					tc.inbound, tc.outbound, direction, ambiguous, tc.wantDirection, tc.wantAmbiguous)
			}
		})
	}
}

func TestIntegrationDetailDerivesNewFields(t *testing.T) {
	lo := logf.New(logf.Opts{})
	app := &App{lo: &lo}
	app.consts.Store(&constants{AppBaseURL: "https://desk.example.com"})

	row := models.Integration{
		ID:                 4,
		Provider:           "gitlab",
		RedactionEnabled:   true,
		AIRedactionEnabled: true,
		Config: json.RawMessage(`{
			"inbound_enabled":true,
			"outbound_enabled":true,
			"inbound_labels":["bug"],
			"opened_status":"Open",
			"redaction_prompt":"custom"
		}`),
	}
	detail := integrationDetailFrom(app, row)
	if detail.SyncDirection != syncDirectionInbound || !detail.DirectionAmbiguous {
		t.Fatalf("direction = %q ambiguous=%v", detail.SyncDirection, detail.DirectionAmbiguous)
	}
	if detail.RedactionMode != redactionModeAI {
		t.Fatalf("redaction mode = %q, want ai", detail.RedactionMode)
	}
	if len(detail.InboundLabels) != 1 || detail.OpenedStatus != "Open" || detail.RedactionPrompt != "custom" {
		t.Fatalf("inbound settings = %+v", detail)
	}

	row.Config = json.RawMessage(`{"inbound_enabled":false,"outbound_enabled":false}`)
	row.RedactionEnabled = false
	row.AIRedactionEnabled = true
	detail = integrationDetailFrom(app, row)
	if detail.SyncDirection != syncDirectionInbound || detail.DirectionAmbiguous {
		t.Fatalf("both off direction = %q ambiguous=%v", detail.SyncDirection, detail.DirectionAmbiguous)
	}
	if detail.RedactionMode != redactionModeOff {
		t.Fatalf("redaction mode = %q, want off", detail.RedactionMode)
	}
}

func TestIntegrationRuleSLARoundTrip(t *testing.T) {
	lo := logf.New(logf.Opts{})
	app := &App{lo: &lo}
	app.consts.Store(&constants{AppBaseURL: "https://desk.example.com"})

	row, err := integrationRequest{
		Provider:        "gitlab",
		SyncDirection:   syncDirectionOutbound,
		SLAWarnMode:     "fixed",
		SLAWarnBefore:   "30m",
		Projects:        []string{"team/project"},
		OutboundProject: "team/project",
		OutboundRules: []integrationOutboundRule{
			{
				ID:            "rule-a",
				Trigger:       &integrationTrigger{Tags: []string{"vip"}},
				Target:        "team/a",
				SLAWarnMode:   "fixed",
				SLAWarnBefore: "10m",
			},
			{
				ID:            "rule-b",
				Trigger:       &integrationTrigger{Tags: []string{"urgent"}},
				Target:        "team/b",
				SLAWarnMode:   "auto",
				SLAWarnBefore: "20m",
			},
		},
	}.toModel("gitlab", nil)
	if err != nil {
		t.Fatalf("toModel: %v", err)
	}
	if row.SLAWarnMode != "fixed" || row.SLAWarnBefore != "30m" {
		t.Fatalf("top-level SLA = %q/%q", row.SLAWarnMode, row.SLAWarnBefore)
	}

	detail := integrationDetailFrom(app, row)
	if len(detail.OutboundRules) != 2 {
		t.Fatalf("outbound rules = %+v", detail.OutboundRules)
	}
	if detail.OutboundRules[0].SLAWarnMode != "fixed" || detail.OutboundRules[0].SLAWarnBefore != "10m" {
		t.Fatalf("rule-a SLA = %+v", detail.OutboundRules[0])
	}
	if detail.OutboundRules[1].SLAWarnMode != "auto" || detail.OutboundRules[1].SLAWarnBefore != "20m" {
		t.Fatalf("rule-b SLA = %+v", detail.OutboundRules[1])
	}

	row.Config = json.RawMessage(`{"outbound_rules":[{"id":"rule-old","trigger":{"tags":["vip"]},"target":"team/a"}]}`)
	row.SLAWarnMode = "auto"
	row.SLAWarnBefore = "45m"
	detail = integrationDetailFrom(app, row)
	if detail.OutboundRules[0].SLAWarnMode != "auto" || detail.OutboundRules[0].SLAWarnBefore != "45m" {
		t.Fatalf("legacy rule SLA = %+v", detail.OutboundRules[0])
	}
}

func TestIntegrationToModelWritesRedactionRules(t *testing.T) {
	row, err := integrationRequest{
		BaseURL:  "https://gitlab.example.com",
		Projects: []string{"team/project"},
		RedactionRules: []integrationRedactionRule{{
			Pattern:     `ticket-\d+`,
			Replacement: "#",
			Enabled:     true,
		}},
	}.toModel("gitlab", json.RawMessage(`{
		"redaction_rules":[{"pattern":"old","replacement":"x","enabled":false}]
	}`))
	if err != nil {
		t.Fatalf("toModel: %v", err)
	}

	rules, ok := decodedIntegrationConfig(t, row.Config)["redaction_rules"].([]any)
	if !ok || len(rules) != 1 {
		t.Fatalf("redaction_rules = %#v", decodedIntegrationConfig(t, row.Config)["redaction_rules"])
	}
	rule, _ := rules[0].(map[string]any)
	if rule["pattern"] != `ticket-\d+` || rule["replacement"] != "#" || rule["enabled"] != true {
		t.Fatalf("rule = %#v", rule)
	}
}

func TestIntegrationToModelKeepsStoredRedactionRulesWhenUnsubmitted(t *testing.T) {
	row, err := integrationRequest{
		BaseURL:  "https://gitlab.example.com",
		Projects: []string{"team/project"},
	}.toModel("gitlab", json.RawMessage(`{
		"redaction_rules":[{"pattern":"stored","replacement":"x","enabled":true}]
	}`))
	if err != nil {
		t.Fatalf("toModel: %v", err)
	}

	rules, ok := decodedIntegrationConfig(t, row.Config)["redaction_rules"].([]any)
	if !ok || len(rules) != 1 {
		t.Fatalf("redaction_rules = %#v", decodedIntegrationConfig(t, row.Config)["redaction_rules"])
	}
	rule, _ := rules[0].(map[string]any)
	if rule["pattern"] != "stored" {
		t.Fatalf("rule = %#v, want the stored rule", rule)
	}
}

func TestIntegrationDetailReturnsDefaultRedactionRulesForOldInstances(t *testing.T) {
	lo := logf.New(logf.Opts{})
	app := &App{lo: &lo}
	app.consts.Store(&constants{AppBaseURL: "https://desk.example.com"})

	detail := integrationDetailFrom(app, models.Integration{
		ID:       8,
		Provider: "gitlab",
		Config:   json.RawMessage(`{"projects":["team/project"]}`),
	})
	if len(detail.RedactionRules) != 8 {
		t.Fatalf("detail rules = %+v, want the 8 defaults", detail.RedactionRules)
	}

	detail = integrationDetailFrom(app, models.Integration{
		ID:       9,
		Provider: "github",
		Config:   json.RawMessage(`{"repositories":["acme/widgets"],"redaction_rules":[]}`),
	})
	if detail.RedactionRules == nil || len(detail.RedactionRules) != 0 {
		t.Fatalf("detail rules = %#v, want an empty list", detail.RedactionRules)
	}
}

func TestGetDefaultRedactionRulesEndpoint(t *testing.T) {
	ctx := &fasthttp.RequestCtx{}
	r := &fastglue.Request{RequestCtx: ctx}
	if err := handleGetDefaultRedactionRules(r); err != nil {
		t.Fatalf("handleGetDefaultRedactionRules: %v", err)
	}

	var response struct {
		Data []struct {
			Pattern     string `json:"pattern"`
			Replacement string `json:"replacement"`
			Enabled     bool   `json:"enabled"`
		} `json:"data"`
	}
	if err := json.Unmarshal(ctx.Response.Body(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(response.Data) != 8 {
		t.Fatalf("default rules = %d, want 8", len(response.Data))
	}
	for _, rule := range response.Data {
		if rule.Pattern == "" || !rule.Enabled {
			t.Fatalf("default rule = %+v", rule)
		}
	}
}

func TestIntegrationDetailBackfillsLegacyOutboundTarget(t *testing.T) {
	lo := logf.New(logf.Opts{})
	app := &App{lo: &lo}
	app.consts.Store(&constants{AppBaseURL: "https://desk.example.com"})

	row := models.Integration{
		ID:       6,
		Provider: "gitlab",
		Config: json.RawMessage(`{
			"inbound_enabled":false,
			"outbound_enabled":true,
			"projects":["team/legacy"],
			"outbound_project":""
		}`),
	}
	detail := integrationDetailFrom(app, row)
	if detail.OutboundProject != "team/legacy" {
		t.Fatalf("outbound project = %q, want team/legacy", detail.OutboundProject)
	}

	row.Provider = "github"
	row.Config = json.RawMessage(`{
		"inbound_enabled":false,
		"outbound_enabled":true,
		"repositories":["acme/legacy"],
		"outbound_repository":""
	}`)
	detail = integrationDetailFrom(app, row)
	if detail.OutboundRepository != "acme/legacy" {
		t.Fatalf("outbound repository = %q, want acme/legacy", detail.OutboundRepository)
	}

	row.Provider = "gitlab"
	row.Config = json.RawMessage(`{
		"inbound_enabled":false,
		"outbound_enabled":true,
		"projects":["team/legacy"],
		"outbound_project":"team/chosen"
	}`)
	detail = integrationDetailFrom(app, row)
	if detail.OutboundProject != "team/chosen" {
		t.Fatalf("outbound project = %q, want the configured team/chosen", detail.OutboundProject)
	}

	row.Config = json.RawMessage(`{
		"inbound_enabled":true,
		"outbound_enabled":false,
		"projects":["team/legacy"],
		"outbound_project":""
	}`)
	detail = integrationDetailFrom(app, row)
	if detail.OutboundProject != "" {
		t.Fatalf("outbound project = %q, want it empty for a pure inbound instance", detail.OutboundProject)
	}
}

func TestIntegrationToModelScionReplyModeSyncsMailCustomer(t *testing.T) {
	digest := &integrationDigest{
		SilenceMinutes: 30,
		MaxWaitMinutes: 240,
		MaxComments:    10,
		FlushOnClose:   true,
		FlushOnReopen:  boolPtr(false),
		FlushLabels:    []string{" customer-reply ", "customer-reply"},
		SummaryMode:    "template",
		AIProviderID:   0,
		Template:       "",
		SummaryPrompt:  "  自定义提示词  ",
	}
	row, err := integrationRequest{
		BaseURL:      "https://scion.example.com",
		Repositories: []string{"team/project"},
		MailCustomer: true,
		ReplyMode:    "digest",
		Digest:       digest,
	}.toModel("scion", nil)
	if err != nil {
		t.Fatalf("toModel digest: %v", err)
	}
	if row.MailCustomer {
		t.Fatal("digest mode must clear mail_customer for older binaries")
	}
	config := decodedIntegrationConfig(t, row.Config)
	if config["reply_mode"] != "digest" {
		t.Fatalf("reply_mode = %v, want digest", config["reply_mode"])
	}
	stored, ok := config["digest"].(map[string]any)
	if !ok {
		t.Fatalf("digest = %#v", config["digest"])
	}
	labels, _ := stored["flush_labels"].([]any)
	if len(labels) != 1 || labels[0] != "customer-reply" {
		t.Fatalf("flush_labels = %#v, want a deduplicated label", stored["flush_labels"])
	}
	if stored["silence_minutes"] != float64(30) || stored["flush_on_close"] != true ||
		stored["flush_on_reopen"] != false || stored["flush_on_state_change"] != false {
		t.Fatalf("digest fields = %#v", stored)
	}
	if stored["summary_prompt"] != "自定义提示词" {
		t.Fatalf("summary_prompt = %#v, want trimmed prompt", stored["summary_prompt"])
	}

	immediate, err := integrationRequest{
		BaseURL:      "https://scion.example.com",
		Repositories: []string{"team/project"},
		MailCustomer: false,
		ReplyMode:    "immediate",
	}.toModel("scion", nil)
	if err != nil {
		t.Fatalf("toModel immediate: %v", err)
	}
	if !immediate.MailCustomer {
		t.Fatal("immediate mode must set mail_customer")
	}
	if decodedIntegrationConfig(t, immediate.Config)["reply_mode"] != "immediate" {
		t.Fatalf("reply_mode = %v, want immediate", decodedIntegrationConfig(t, immediate.Config)["reply_mode"])
	}

	manual, err := integrationRequest{
		BaseURL:      "https://scion.example.com",
		Repositories: []string{"team/project"},
		MailCustomer: true,
		ReplyMode:    "manual",
	}.toModel("scion", nil)
	if err != nil {
		t.Fatalf("toModel manual: %v", err)
	}
	if manual.MailCustomer {
		t.Fatal("manual mode must clear mail_customer")
	}
}

func TestIntegrationToModelTrimsSummaryPromptBeforeLengthCheck(t *testing.T) {
	prompt := strings.Repeat("中", integration.MaxDigestSummaryPromptLen) + "   "
	row, err := integrationRequest{
		BaseURL:      "https://scion.example.com",
		Repositories: []string{"team/project"},
		ReplyMode:    "digest",
		Digest: &integrationDigest{
			SilenceMinutes: 30,
			MaxWaitMinutes: 240,
			MaxComments:    10,
			FlushOnClose:   true,
			FlushOnReopen:  boolPtr(false),
			FlushLabels:    []string{},
			SummaryMode:    "template",
			SummaryPrompt:  prompt,
		},
	}.toModel("scion", nil)
	if err != nil {
		t.Fatalf("toModel with padded summary prompt: %v", err)
	}
	stored, _ := decodedIntegrationConfig(t, row.Config)["digest"].(map[string]any)
	if stored["summary_prompt"] != strings.Repeat("中", integration.MaxDigestSummaryPromptLen) {
		t.Fatalf("summary_prompt = %#v, want trimmed prompt", stored["summary_prompt"])
	}
}

func TestIntegrationToModelScionLegacyKeepsReplyModeAndDigest(t *testing.T) {
	existing := json.RawMessage(`{
		"reply_mode":"digest",
		"digest":{"silence_minutes":12,"summary_mode":"template"}
	}`)
	row, err := integrationRequest{
		BaseURL:      "https://scion.example.com",
		Repositories: []string{"team/project"},
		MailCustomer: true,
	}.toModel("scion", existing)
	if err != nil {
		t.Fatalf("toModel: %v", err)
	}
	if !row.MailCustomer {
		t.Fatal("legacy request must keep mail_customer")
	}
	config := decodedIntegrationConfig(t, row.Config)
	if config["reply_mode"] != "digest" {
		t.Fatalf("reply_mode = %v, want the stored digest", config["reply_mode"])
	}
	digest, _ := config["digest"].(map[string]any)
	if digest["silence_minutes"] != float64(12) {
		t.Fatalf("digest = %#v, want the stored digest", digest)
	}
}

func TestIntegrationToModelRejectsInvalidScionReplyMode(t *testing.T) {
	_, err := integrationRequest{
		BaseURL:      "https://scion.example.com",
		Repositories: []string{"team/project"},
		ReplyMode:    "sometimes",
	}.toModel("scion", nil)
	if !errors.Is(err, errInvalidReplyMode) {
		t.Fatalf("toModel error = %v, want errInvalidReplyMode", err)
	}
}

func TestIntegrationToModelValidatesScionDigest(t *testing.T) {
	valid := func() *integrationDigest {
		return &integrationDigest{
			SilenceMinutes: 30,
			MaxWaitMinutes: 240,
			MaxComments:    10,
			FlushOnClose:   true,
			FlushOnReopen:  boolPtr(false),
			FlushLabels:    []string{},
			SummaryMode:    "template",
			AIProviderID:   0,
			Template:       "",
		}
	}
	cases := []struct {
		name    string
		mutate  func(*integrationDigest)
		wantErr error
	}{
		{name: "negative silence", mutate: func(d *integrationDigest) { d.SilenceMinutes = -1 }, wantErr: errInvalidDigestConfig},
		{name: "silence too large", mutate: func(d *integrationDigest) { d.SilenceMinutes = integration.MaxDigestMinutes + 1 }, wantErr: errInvalidDigestConfig},
		{name: "max wait too large", mutate: func(d *integrationDigest) { d.MaxWaitMinutes = integration.MaxDigestMinutes + 1 }, wantErr: errInvalidDigestConfig},
		{name: "max comments too large", mutate: func(d *integrationDigest) { d.MaxComments = integration.MaxDigestComments + 1 }, wantErr: errInvalidDigestConfig},
		{name: "invalid summary mode", mutate: func(d *integrationDigest) { d.SummaryMode = "magic" }, wantErr: errInvalidDigestConfig},
		{name: "template too long", mutate: func(d *integrationDigest) { d.Template = strings.Repeat("a", integration.MaxDigestTemplateLen+1) }, wantErr: errInvalidDigestConfig},
		{name: "multibyte template too long", mutate: func(d *integrationDigest) { d.Template = strings.Repeat("中", integration.MaxDigestTemplateLen+1) }, wantErr: errInvalidDigestConfig},
		{name: "summary prompt too long", mutate: func(d *integrationDigest) {
			d.SummaryPrompt = strings.Repeat("a", integration.MaxDigestSummaryPromptLen+1)
		}, wantErr: errInvalidDigestConfig},
		{name: "multibyte summary prompt too long", mutate: func(d *integrationDigest) {
			d.SummaryPrompt = strings.Repeat("中", integration.MaxDigestSummaryPromptLen+1)
		}, wantErr: errInvalidDigestConfig},
		{name: "empty flush label", mutate: func(d *integrationDigest) { d.FlushLabels = []string{" "} }, wantErr: errInvalidDigestConfig},
		{name: "too many flush labels", mutate: func(d *integrationDigest) {
			labels := make([]string, integration.MaxDigestFlushLabels+1)
			for i := range labels {
				labels[i] = "label-" + strings.Repeat("x", i+1)
			}
			d.FlushLabels = labels
		}, wantErr: errInvalidDigestConfig},
		{name: "ai without provider", mutate: func(d *integrationDigest) { d.SummaryMode = "ai" }, wantErr: errMissingDigestAIProvider},
		{name: "negative ai provider", mutate: func(d *integrationDigest) { d.AIProviderID = -1 }, wantErr: errInvalidDigestConfig},
		{name: "no trigger in digest mode", mutate: func(d *integrationDigest) {
			d.SilenceMinutes = 0
			d.MaxWaitMinutes = 0
			d.MaxComments = 0
			d.FlushOnClose = false
			d.FlushOnReopen = boolPtr(false)
		}, wantErr: errInvalidDigestConfig},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			digest := valid()
			tc.mutate(digest)
			_, err := integrationRequest{
				BaseURL:      "https://scion.example.com",
				Repositories: []string{"team/project"},
				ReplyMode:    "digest",
				Digest:       digest,
			}.toModel("scion", nil)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("toModel error = %v, want %v", err, tc.wantErr)
			}
		})
	}

	manual := valid()
	manual.SilenceMinutes = 0
	manual.MaxWaitMinutes = 0
	manual.MaxComments = 0
	manual.FlushOnClose = false
	manual.SummaryMode = "ai"
	manual.AIProviderID = 3
	if _, err := (integrationRequest{
		BaseURL:      "https://scion.example.com",
		Repositories: []string{"team/project"},
		ReplyMode:    "manual",
		Digest:       manual,
	}).toModel("scion", nil); err != nil {
		t.Fatalf("manual mode should not require a digest trigger: %v", err)
	}

	reopenOnly := valid()
	reopenOnly.SilenceMinutes = 0
	reopenOnly.MaxWaitMinutes = 0
	reopenOnly.MaxComments = 0
	reopenOnly.FlushOnClose = false
	reopenOnly.FlushOnReopen = boolPtr(true)
	if _, err := (integrationRequest{
		BaseURL:      "https://scion.example.com",
		Repositories: []string{"team/project"},
		ReplyMode:    "digest",
		Digest:       reopenOnly,
	}).toModel("scion", nil); err != nil {
		t.Fatalf("reopen-only digest should satisfy the trigger check: %v", err)
	}
}

func TestIntegrationToModelDigestModeValidatesMergedDigest(t *testing.T) {
	base := integrationRequest{
		BaseURL:      "https://scion.example.com",
		Repositories: []string{"team/project"},
		ReplyMode:    "digest",
	}

	noTrigger := json.RawMessage(`{"reply_mode":"manual","digest":{"silence_minutes":0,"max_wait_minutes":0,"max_comments":0,"flush_on_close":false,"flush_on_state_change":false,"flush_labels":[],"summary_mode":"template","ai_provider_id":0}}`)
	if _, err := base.toModel("scion", noTrigger); !errors.Is(err, errInvalidDigestConfig) {
		t.Fatalf("digest mode with stored no-trigger digest error = %v, want errInvalidDigestConfig", err)
	}

	missingAI := json.RawMessage(`{"reply_mode":"manual","digest":{"silence_minutes":0,"max_wait_minutes":0,"max_comments":0,"flush_on_close":true,"flush_on_state_change":false,"flush_labels":[],"summary_mode":"ai","ai_provider_id":0}}`)
	if _, err := base.toModel("scion", missingAI); !errors.Is(err, errMissingDigestAIProvider) {
		t.Fatalf("digest mode with stored AI digest error = %v, want errMissingDigestAIProvider", err)
	}

	reopenOnly := json.RawMessage(`{"reply_mode":"manual","digest":{"silence_minutes":0,"max_wait_minutes":0,"max_comments":0,"flush_on_close":false,"flush_on_reopen":true,"flush_on_state_change":true,"flush_labels":[],"summary_mode":"template","ai_provider_id":0}}`)
	if _, err := base.toModel("scion", reopenOnly); err != nil {
		t.Fatalf("digest mode with stored reopen-only digest: %v", err)
	}

	row, err := base.toModel("scion", json.RawMessage(`{"reply_mode":"manual"}`))
	if err != nil {
		t.Fatalf("digest mode with default digest: %v", err)
	}
	if decodedIntegrationConfig(t, row.Config)["reply_mode"] != "digest" {
		t.Fatalf("reply_mode = %v, want digest", decodedIntegrationConfig(t, row.Config)["reply_mode"])
	}
}

func TestIntegrationToModelNonDigestSkipsDigestOnlyChecks(t *testing.T) {
	for _, mode := range []string{"immediate", "manual"} {
		t.Run(mode, func(t *testing.T) {
			digest := &integrationDigest{
				SilenceMinutes: 0,
				MaxWaitMinutes: 0,
				MaxComments:    0,
				FlushOnClose:   false,
				SummaryMode:    "ai",
				AIProviderID:   0,
				FlushLabels:    append([]string{" ", "customer-reply", "customer-reply"}, manyDigestLabels()...),
			}
			row, err := integrationRequest{
				BaseURL:      "https://scion.example.com",
				Repositories: []string{"team/project"},
				ReplyMode:    mode,
				Digest:       digest,
			}.toModel("scion", nil)
			if err != nil {
				t.Fatalf("toModel %s: %v", mode, err)
			}
			stored, ok := decodedIntegrationConfig(t, row.Config)["digest"].(map[string]any)
			if !ok {
				t.Fatalf("digest not stored: %s", row.Config)
			}
			if stored["summary_mode"] != "ai" || stored["ai_provider_id"] != float64(0) {
				t.Fatalf("digest summary = %#v", stored)
			}
			labels, _ := stored["flush_labels"].([]any)
			if len(labels) != integration.MaxDigestFlushLabels || labels[0] != "customer-reply" {
				t.Fatalf("flush_labels = %d items, want the empty label dropped and the list capped at %d", len(labels), integration.MaxDigestFlushLabels)
			}
		})
	}
}

func manyDigestLabels() []string {
	labels := make([]string, integration.MaxDigestFlushLabels)
	for i := range labels {
		labels[i] = "label-" + strconv.Itoa(i)
	}
	return labels
}

func TestValidateScionDigestAIProvider(t *testing.T) {
	db := testutil.NewDB(t, "integration_scion_digest_ai_provider")
	lo := logf.New(logf.Opts{})
	lang := testutil.NewI18n(t)
	settings, err := setting.New(setting.Opts{DB: db, Lo: &lo})
	if err != nil {
		t.Fatal(err)
	}
	aiManager, err := ai.New(ai.Opts{Ctx: t.Context(), DB: db, Lo: &lo, I18n: lang, Settings: settings})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(aiManager.Close)
	app := &App{ai: aiManager, lo: &lo}

	completion, err := aiManager.CreateProvider("digest completion", aimodels.ProviderTypeCompletion, aimodels.ProviderConfig{Model: "gpt"}, false)
	if err != nil {
		t.Fatal(err)
	}
	embedding, err := aiManager.CreateProvider("digest embedding", aimodels.ProviderTypeEmbedding, aimodels.ProviderConfig{Model: "embed"}, false)
	if err != nil {
		t.Fatal(err)
	}

	digestRow := func(providerID int) models.Integration {
		t.Helper()
		row, err := integrationRequest{
			BaseURL:      "https://scion.example.com",
			Repositories: []string{"team/project"},
			ReplyMode:    "digest",
			Digest: &integrationDigest{
				SilenceMinutes: 30,
				FlushOnClose:   true,
				SummaryMode:    "ai",
				AIProviderID:   providerID,
			},
		}.toModel("scion", nil)
		if err != nil {
			t.Fatalf("toModel: %v", err)
		}
		return row
	}

	if err := app.validateScionDigestAIProvider(digestRow(completion.ID)); err != nil {
		t.Fatalf("completion provider rejected: %v", err)
	}
	if err := app.validateScionDigestAIProvider(digestRow(embedding.ID)); !errors.Is(err, errMissingDigestAIProvider) {
		t.Fatalf("embedding provider error = %v, want errMissingDigestAIProvider", err)
	}
	if err := app.validateScionDigestAIProvider(digestRow(999999)); !errors.Is(err, errMissingDigestAIProvider) {
		t.Fatalf("missing provider error = %v, want errMissingDigestAIProvider", err)
	}

	noProvider := models.Integration{
		Provider: "scion",
		Config:   json.RawMessage(`{"base_url":"https://scion.example.com","repositories":["team/project"],"reply_mode":"digest","digest":{"silence_minutes":30,"flush_on_close":true,"summary_mode":"ai","ai_provider_id":0}}`),
	}
	if err := app.validateScionDigestAIProvider(noProvider); !errors.Is(err, errMissingDigestAIProvider) {
		t.Fatalf("unset AI provider error = %v, want errMissingDigestAIProvider", err)
	}

	manual := digestRow(embedding.ID)
	manual.Config = json.RawMessage(`{"base_url":"https://scion.example.com","repositories":["team/project"],"reply_mode":"manual","digest":{"silence_minutes":0,"max_wait_minutes":0,"max_comments":0,"flush_on_close":false,"summary_mode":"ai","ai_provider_id":` + strconv.Itoa(embedding.ID) + `}}`)
	if err := app.validateScionDigestAIProvider(manual); err != nil {
		t.Fatalf("manual mode must skip AI provider validation: %v", err)
	}
}

func TestIntegrationDetailScionEffectiveReplyModeAndDigest(t *testing.T) {
	lo := logf.New(logf.Opts{})
	app := &App{lo: &lo}
	app.consts.Store(&constants{AppBaseURL: "https://desk.example.com"})

	legacy := models.Integration{
		ID:           8,
		Provider:     "scion",
		MailCustomer: true,
		Config:       json.RawMessage(`{"base_url":"https://scion.example.com","repositories":["team/project"]}`),
	}
	detail := integrationDetailFrom(app, legacy)
	if detail.ReplyMode != "immediate" {
		t.Fatalf("legacy reply_mode = %q, want immediate", detail.ReplyMode)
	}
	if detail.Digest == nil || detail.Digest.SilenceMinutes != 30 || detail.Digest.MaxWaitMinutes != 240 ||
		detail.Digest.MaxComments != 10 || !detail.Digest.FlushOnClose || digestBool(detail.Digest.FlushOnReopen) ||
		digestBool(detail.Digest.FlushOnStateChange) ||
		detail.Digest.SummaryMode != "template" {
		t.Fatalf("legacy digest defaults = %+v", detail.Digest)
	}

	legacy.MailCustomer = false
	detail = integrationDetailFrom(app, legacy)
	if detail.ReplyMode != "manual" {
		t.Fatalf("legacy reply_mode = %q, want manual", detail.ReplyMode)
	}

	legacy.Config = json.RawMessage(`{
		"base_url":"https://scion.example.com",
		"repositories":["team/project"],
		"reply_mode":"digest",
		"digest":{"silence_minutes":0,"max_wait_minutes":60,"max_comments":4,"flush_on_close":false,"flush_on_state_change":true,"flush_labels":["reply"],"summary_mode":"ai","ai_provider_id":2,"template":"<p>{{.Subject}}</p>","summary_prompt":"自定义提示词"}
	}`)
	detail = integrationDetailFrom(app, legacy)
	if detail.ReplyMode != "digest" {
		t.Fatalf("reply_mode = %q, want digest", detail.ReplyMode)
	}
	if detail.Digest == nil || detail.Digest.SilenceMinutes != 0 || detail.Digest.MaxWaitMinutes != 60 ||
		detail.Digest.MaxComments != 4 || !detail.Digest.FlushOnClose || !digestBool(detail.Digest.FlushOnReopen) ||
		!digestBool(detail.Digest.FlushOnStateChange) ||
		detail.Digest.SummaryMode != "ai" || detail.Digest.AIProviderID != 2 || detail.Digest.Template != "<p>{{.Subject}}</p>" ||
		detail.Digest.SummaryPrompt != "自定义提示词" {
		t.Fatalf("digest = %+v", detail.Digest)
	}

	legacy.Config = json.RawMessage(`{
		"base_url":"https://scion.example.com",
		"repositories":["team/project"],
		"reply_mode":"digest",
		"digest":{"silence_minutes":0,"max_wait_minutes":0,"max_comments":0,"flush_on_close":false,"flush_on_reopen":true,"flush_on_state_change":false,"flush_labels":[],"summary_mode":"template","ai_provider_id":0}
	}`)
	detail = integrationDetailFrom(app, legacy)
	if detail.Digest == nil || detail.Digest.FlushOnClose || !digestBool(detail.Digest.FlushOnReopen) ||
		!digestBool(detail.Digest.FlushOnStateChange) {
		t.Fatalf("reopen-only digest = %+v", detail.Digest)
	}

	gitlab := models.Integration{Provider: "gitlab", Config: json.RawMessage(`{}`)}
	detail = integrationDetailFrom(app, gitlab)
	if detail.ReplyMode != "" || detail.Digest != nil {
		t.Fatalf("gitlab reply fields = %q / %+v, want empty", detail.ReplyMode, detail.Digest)
	}
}

func TestIntegrationToModelScionDigestLegacyStateChange(t *testing.T) {
	row, err := integrationRequest{
		BaseURL:      "https://scion.example.com",
		Repositories: []string{"team/project"},
		ReplyMode:    "digest",
		Digest: &integrationDigest{
			FlushOnClose:       false,
			FlushOnStateChange: boolPtr(true),
			SummaryMode:        "template",
		},
	}.toModel("scion", nil)
	if err != nil {
		t.Fatalf("toModel legacy digest: %v", err)
	}
	stored, ok := decodedIntegrationConfig(t, row.Config)["digest"].(map[string]any)
	if !ok {
		t.Fatalf("digest not stored: %s", row.Config)
	}
	if stored["flush_on_close"] != true || stored["flush_on_reopen"] != true || stored["flush_on_state_change"] != true {
		t.Fatalf("legacy state_change stored as %#v, want close and reopen mirrored", stored)
	}
}

func TestIntegrationToModelScionDigestReopenField(t *testing.T) {
	row, err := integrationRequest{
		BaseURL:      "https://scion.example.com",
		Repositories: []string{"team/project"},
		ReplyMode:    "digest",
		Digest: &integrationDigest{
			FlushOnClose:       false,
			FlushOnReopen:      boolPtr(true),
			FlushOnStateChange: boolPtr(false),
			SummaryMode:        "template",
		},
	}.toModel("scion", nil)
	if err != nil {
		t.Fatalf("toModel reopen digest: %v", err)
	}
	stored, ok := decodedIntegrationConfig(t, row.Config)["digest"].(map[string]any)
	if !ok {
		t.Fatalf("digest not stored: %s", row.Config)
	}
	if stored["flush_on_close"] != false || stored["flush_on_reopen"] != true || stored["flush_on_state_change"] != true {
		t.Fatalf("reopen digest stored as %#v, want reopen mirrored and close disabled", stored)
	}

	row, err = integrationRequest{
		BaseURL:      "https://scion.example.com",
		Repositories: []string{"team/project"},
		ReplyMode:    "digest",
		Digest: &integrationDigest{
			FlushOnClose:       true,
			FlushOnReopen:      boolPtr(false),
			FlushOnStateChange: boolPtr(true),
			SummaryMode:        "template",
		},
	}.toModel("scion", nil)
	if err != nil {
		t.Fatalf("toModel explicit reopen false: %v", err)
	}
	stored, ok = decodedIntegrationConfig(t, row.Config)["digest"].(map[string]any)
	if !ok {
		t.Fatalf("digest not stored: %s", row.Config)
	}
	if stored["flush_on_close"] != true || stored["flush_on_reopen"] != false || stored["flush_on_state_change"] != false {
		t.Fatalf("explicit reopen false stored as %#v, want the new field to win", stored)
	}
}
