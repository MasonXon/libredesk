package main

import (
	"encoding/json"
	"testing"
	"time"
)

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

func TestIntegrationToModelKeepsExplicitFalseDirections(t *testing.T) {
	row, err := integrationRequest{
		BaseURL:         "https://gitlab.example.com",
		Projects:        []string{"team/project"},
		InboundEnabled:  boolPointer(false),
		OutboundEnabled: boolPointer(false),
	}.toModel("gitlab", nil)
	if err != nil {
		t.Fatalf("toModel: %v", err)
	}

	config := decodedIntegrationConfig(t, row.Config)
	if config["inbound_enabled"] != false || config["outbound_enabled"] != false {
		t.Fatalf("explicit false directions were not stored: %+v", config)
	}
	if _, ok := config["inbound_since"]; ok {
		t.Fatalf("inbound_since was written while inbound is off: %+v", config)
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
