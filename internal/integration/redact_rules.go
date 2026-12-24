package integration

import (
	"regexp"
	"strings"

	"github.com/abhinavxd/libredesk/internal/redact"
)

const (
	redactedIP      = redact.RedactedIP
	redactedEmail   = redact.RedactedEmail
	redactedPhone   = redact.RedactedPhone
	redactedID      = redact.RedactedID
	redactedHost    = redact.RedactedHost
	redactedTerm    = redact.RedactedTerm
	redactedSecret  = redact.RedactedSecret
	redactedURLAuth = redact.RedactedURLAuth

	maxRedactionRules     = redact.MaxRules
	maxRedactionRuleField = redact.MaxRuleField
)

// DefaultRedactionRules returns a copy so callers cannot mutate the built-in
// table through a saved instance.
func DefaultRedactionRules() []RedactionRule {
	return redact.DefaultRules()
}

// effectiveRedactionRules distinguishes a missing key (default rules) from an
// explicit empty list (no regular-expression rules).
func effectiveRedactionRules(cfg Config) []RedactionRule {
	if cfg.RedactionRules == nil {
		return DefaultRedactionRules()
	}
	return cfg.RedactionRules
}

func redactionRuleLabel(index int, rule RedactionRule) string {
	return redact.RuleLabel(index, rule)
}

type redactionRuleError struct {
	key    string
	number int
	max    int
}

func (e redactionRuleError) Error() string {
	return e.key
}

// normalizeRedactionRules validates the ordered rule list. A nil list stays
// nil so the runtime can fall back to the defaults.
func normalizeRedactionRules(rules []RedactionRule) ([]RedactionRule, error) {
	if rules == nil {
		return nil, nil
	}
	if len(rules) > maxRedactionRules {
		return nil, redactionRuleError{
			key: "admin.integrations.redaction.rules.tooMany",
			max: maxRedactionRules,
		}
	}

	normalized := make([]RedactionRule, len(rules))
	seen := make(map[string]struct{}, len(rules))
	for index, rule := range rules {
		number := index + 1
		pattern := strings.TrimSpace(rule.Pattern)
		switch {
		case pattern == "":
			return nil, redactionRuleError{
				key:    "admin.integrations.redaction.rules.patternRequired",
				number: number,
			}
		case len(pattern) > maxRedactionRuleField:
			return nil, redactionRuleError{
				key:    "admin.integrations.redaction.rules.patternTooLong",
				number: number,
				max:    maxRedactionRuleField,
			}
		}
		if _, err := regexp.Compile(pattern); err != nil {
			return nil, redactionRuleError{
				key:    "admin.integrations.redaction.rules.invalidPattern",
				number: number,
			}
		}
		if len(rule.Replacement) > maxRedactionRuleField {
			return nil, redactionRuleError{
				key:    "admin.integrations.redaction.rules.replacementTooLong",
				number: number,
				max:    maxRedactionRuleField,
			}
		}
		key := pattern + "\x00" + rule.Replacement
		if _, ok := seen[key]; ok {
			return nil, redactionRuleError{
				key:    "admin.integrations.redaction.rules.duplicate",
				number: number,
			}
		}
		seen[key] = struct{}{}
		normalized[index] = RedactionRule{
			Pattern:     pattern,
			Replacement: rule.Replacement,
			Enabled:     rule.Enabled,
		}
	}
	return normalized, nil
}
