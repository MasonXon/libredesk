package automation

import (
	"encoding/json"
	"testing"

	"github.com/abhinavxd/libredesk/internal/automation/models"
)

// A rule saved from the UI can carry action ids as JSON numbers. The engine
// skips a rule that fails to unmarshal, so both forms must load.
func TestRuleActionValueAcceptsNumbersAndStrings(t *testing.T) {
	raw := `[
		{"groups":[{"rules":[{"field":"status","value":"","operator":"set"}],"logical_op":"OR"}],"actions":[{"type":"ai_classify","value":[4]}],"group_operator":"OR"},
		{"groups":[{"rules":[{"field":"status","value":"","operator":"set"}],"logical_op":"OR"}],"actions":[{"type":"ai_classify","value":["5"]}],"group_operator":"OR"}
	]`

	var rules []models.Rule
	if err := json.Unmarshal([]byte(raw), &rules); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if len(rules) != 2 {
		t.Fatalf("got %d rules, want 2", len(rules))
	}
	if got := rules[0].Actions[0].Value[0]; got != "4" {
		t.Fatalf("numeric value = %q, want 4", got)
	}
	if got := rules[1].Actions[0].Value[0]; got != "5" {
		t.Fatalf("string value = %q, want 5", got)
	}
}
