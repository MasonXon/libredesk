package integration

import (
	"encoding/json"
	"testing"

	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/volatiletech/null/v9"
)

func conversationWith(tags []string, status, priority string) cmodels.Conversation {
	raw, _ := json.Marshal(tags)
	conv := cmodels.Conversation{
		Tags:     null.JSONFrom(raw),
		Status:   null.StringFrom(status),
		Priority: null.StringFrom(priority),
	}
	return conv
}

func TestTriggerMatchesDimensions(t *testing.T) {
	conv := conversationWith([]string{"Support", "vip"}, "Open", "High")

	cases := []struct {
		name    string
		trigger triggerConfig
		want    bool
	}{
		{name: "all dimensions match", trigger: triggerConfig{Tags: []string{"support"}, Statuses: []string{"open"}, Priorities: []string{"high"}}, want: true},
		{name: "same dimension is OR", trigger: triggerConfig{Tags: []string{"other", "vip"}}, want: true},
		{name: "one tag does not match", trigger: triggerConfig{Tags: []string{"other"}}, want: false},
		{name: "one status does not match", trigger: triggerConfig{Statuses: []string{"Closed"}}, want: false},
		{name: "one priority does not match", trigger: triggerConfig{Priorities: []string{"Low"}}, want: false},
		{name: "empty trigger never matches", trigger: triggerConfig{}, want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := triggerMatches(tc.trigger, conv); got != tc.want {
				t.Fatalf("triggerMatches() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestTriggerFromConfigFallsBackToLegacyTag(t *testing.T) {
	legacy := triggerFromConfig(nil, "support")
	if len(legacy.Tags) != 1 || legacy.Tags[0] != "support" {
		t.Fatalf("legacy trigger = %+v, want the old tag", legacy)
	}
	if len(legacy.Statuses) != 0 || len(legacy.Priorities) != 0 {
		t.Fatalf("legacy trigger invented dimensions: %+v", legacy)
	}

	modern := triggerFromConfig(&triggerConfig{Statuses: []string{"Open"}}, "support")
	if len(modern.Tags) != 0 || len(modern.Statuses) != 1 {
		t.Fatalf("modern trigger = %+v, want only the new config", modern)
	}
}

func TestListConversationsForOutboundEmptyTriggerReturnsNoConversations(t *testing.T) {
	m := &Manager{}
	got, err := m.listConversationsForOutbound(triggerConfig{}, 1, 100)
	if err != nil {
		t.Fatalf("listConversationsForOutbound: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("matches = %v, want none for an empty trigger", got)
	}
}
