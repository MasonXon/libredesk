package integration

import (
	"strings"

	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
)

// triggerFromConfig reads the new trigger object and falls back to the legacy
// single tag so instances stored before the upgrade keep triggering.
func triggerFromConfig(trigger *triggerConfig, legacyTag string) triggerConfig {
	if trigger != nil && !triggerEmpty(*trigger) {
		return *trigger
	}
	tag := strings.TrimSpace(legacyTag)
	if tag == "" {
		return triggerConfig{}
	}
	return triggerConfig{Tags: []string{tag}}
}

func triggerEmpty(trigger triggerConfig) bool {
	return len(trigger.Tags) == 0 && len(trigger.Statuses) == 0 && len(trigger.Priorities) == 0
}

// triggerMatches applies the outbound trigger to a conversation. Dimensions
// are ANDed; a value inside one dimension is enough.
func triggerMatches(trigger triggerConfig, conv cmodels.Conversation) bool {
	if triggerEmpty(trigger) {
		return false
	}
	if len(trigger.Tags) > 0 && !intersectsFold(trigger.Tags, conversationTags(conv)) {
		return false
	}
	if len(trigger.Statuses) > 0 && !containsFold(trigger.Statuses, conv.Status.String) {
		return false
	}
	if len(trigger.Priorities) > 0 && !containsFold(trigger.Priorities, conv.Priority.String) {
		return false
	}
	return true
}

func intersectsFold(values, candidates []string) bool {
	for _, value := range values {
		if containsFold(candidates, value) {
			return true
		}
	}
	return false
}

func containsFold(values []string, want string) bool {
	want = strings.TrimSpace(want)
	if want == "" {
		return false
	}
	for _, value := range values {
		if strings.EqualFold(strings.TrimSpace(value), want) {
			return true
		}
	}
	return false
}

func lowerStrings(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.ToLower(strings.TrimSpace(value))
		if value != "" {
			out = append(out, value)
		}
	}
	return out
}
