package integration

import (
	"fmt"
	"regexp"
	"strings"
)

const (
	redactedIP      = "[IP已脱敏]"
	redactedEmail   = "[邮箱已脱敏]"
	redactedPhone   = "[电话已脱敏]"
	redactedID      = "[证件号已脱敏]"
	redactedHost    = "[内部域名已脱敏]"
	redactedTerm    = "[信息已脱敏]"
	redactedSecret  = "[已脱敏]"
	redactedURLAuth = "[已脱敏]@"

	maxRedactionRules     = 50
	maxRedactionRuleField = 1024
)

var defaultRedactionRules = []RedactionRule{
	{
		Pattern:     `(?i)\b(password|passwd|pwd|secret|token|api[_-]?key|access[_-]?key|private[_-]?key|authorization|bearer)(\s*[:=]\s*)([^\s,;"'<>]+)`,
		Replacement: "${1}${2}" + redactedSecret,
		Enabled:     true,
	},
	{
		Pattern:     `(?i)(https?://)([^/\s:@]+):([^/\s@]+)@`,
		Replacement: "${1}" + redactedURLAuth,
		Enabled:     true,
	},
	{
		Pattern:     `\b(?:\d{1,3}\.){3}\d{1,3}\b`,
		Replacement: redactedIP,
		Enabled:     true,
	},
	{
		Pattern:     `\b(?:[0-9a-fA-F]{1,4}:){2,7}[0-9a-fA-F]{1,4}\b`,
		Replacement: redactedIP,
		Enabled:     true,
	},
	{
		Pattern:     `\b[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}\b`,
		Replacement: redactedEmail,
		Enabled:     true,
	},
	{
		Pattern:     `\b1[3-9]\d{9}\b`,
		Replacement: redactedPhone,
		Enabled:     true,
	},
	{
		Pattern:     `\b\d{17}[\dXx]\b`,
		Replacement: redactedID,
		Enabled:     true,
	},
	{
		Pattern:     `(?i)\b[a-z0-9][a-z0-9\-]*(?:\.[a-z0-9\-]+)*(?:\.internal|\.local|\.corp|\.test|\.staging|\.dev)\b`,
		Replacement: redactedHost,
		Enabled:     true,
	},
}

var defaultRedactionLabels = map[string]string{
	defaultRedactionRules[0].Pattern: "凭据",
	defaultRedactionRules[1].Pattern: "URL凭据",
	defaultRedactionRules[2].Pattern: "IP",
	defaultRedactionRules[3].Pattern: "IPv6",
	defaultRedactionRules[4].Pattern: "邮箱",
	defaultRedactionRules[5].Pattern: "电话",
	defaultRedactionRules[6].Pattern: "证件号",
	defaultRedactionRules[7].Pattern: "内部域名",
}

// DefaultRedactionRules returns a copy so callers cannot mutate the built-in
// table through a saved instance.
func DefaultRedactionRules() []RedactionRule {
	return append([]RedactionRule(nil), defaultRedactionRules...)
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
	if label, ok := defaultRedactionLabels[rule.Pattern]; ok {
		return label
	}
	return fmt.Sprintf("自定义规则 %d", index+1)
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
