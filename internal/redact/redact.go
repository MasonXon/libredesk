package redact

import (
	"fmt"
	"regexp"
)

const (
	RedactedIP      = "[IP已脱敏]"
	RedactedEmail   = "[邮箱已脱敏]"
	RedactedPhone   = "[电话已脱敏]"
	RedactedID      = "[证件号已脱敏]"
	RedactedHost    = "[内部域名已脱敏]"
	RedactedTerm    = "[信息已脱敏]"
	RedactedSecret  = "[已脱敏]"
	RedactedURLAuth = "[已脱敏]@"

	MaxRules     = 50
	MaxRuleField = 1024

	PresetDefault         = "default"
	PresetCredentialsOnly = "credentials_only"
)

// Rule is one ordered redaction rule. The replacement is a Go
// ReplaceAllString template and may be empty to delete the match.
type Rule struct {
	Pattern     string `json:"pattern"`
	Replacement string `json:"replacement"`
	Enabled     bool   `json:"enabled"`
}

var defaultRules = []Rule{
	{
		Pattern:     `(?i)\b(password|passwd|pwd|secret|token|api[_-]?key|access[_-]?key|private[_-]?key|authorization|bearer)(["']?\s*[:=]\s*["']?)(?:(?:bearer|basic|token|digest|negotiate|ntlm|oauth)\s+)?([^\s,;"'<>]+)`,
		Replacement: "${1}${2}" + RedactedSecret,
		Enabled:     true,
	},
	{
		Pattern:     `(?i)(https?://)([^/\s:@]+):([^/\s@]+)@`,
		Replacement: "${1}" + RedactedURLAuth,
		Enabled:     true,
	},
	{
		Pattern:     `\b(?:\d{1,3}\.){3}\d{1,3}\b`,
		Replacement: RedactedIP,
		Enabled:     true,
	},
	{
		Pattern:     `\b(?:[0-9a-fA-F]{1,4}:){2,7}[0-9a-fA-F]{1,4}\b`,
		Replacement: RedactedIP,
		Enabled:     true,
	},
	{
		Pattern:     `\b[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}\b`,
		Replacement: RedactedEmail,
		Enabled:     true,
	},
	{
		Pattern:     `\b1[3-9]\d{9}\b`,
		Replacement: RedactedPhone,
		Enabled:     true,
	},
	{
		Pattern:     `\b\d{17}[\dXx]\b`,
		Replacement: RedactedID,
		Enabled:     true,
	},
	{
		Pattern:     `(?i)\b[a-z0-9][a-z0-9\-]*(?:\.[a-z0-9\-]+)*(?:\.internal|\.local|\.corp|\.test|\.staging|\.dev)\b`,
		Replacement: RedactedHost,
		Enabled:     true,
	},
}

var defaultLabels = map[string]string{
	defaultRules[0].Pattern: "凭据",
	defaultRules[1].Pattern: "URL凭据",
	defaultRules[2].Pattern: "IP",
	defaultRules[3].Pattern: "IPv6",
	defaultRules[4].Pattern: "邮箱",
	defaultRules[5].Pattern: "电话",
	defaultRules[6].Pattern: "证件号",
	defaultRules[7].Pattern: "内部域名",
}

// DefaultRules returns a copy so callers cannot mutate the built-in table.
func DefaultRules() []Rule {
	return append([]Rule(nil), defaultRules...)
}

// CredentialsOnlyRules returns the credential and URL credential rules.
func CredentialsOnlyRules() []Rule {
	return append([]Rule(nil), defaultRules[:2]...)
}

// RulesForPreset returns the rules for a preset, falling back to the default
// preset for an unknown value.
func RulesForPreset(preset string) []Rule {
	if preset == PresetCredentialsOnly {
		return CredentialsOnlyRules()
	}
	return DefaultRules()
}

func RuleLabel(index int, rule Rule) string {
	if label, ok := defaultLabels[rule.Pattern]; ok {
		return label
	}
	return fmt.Sprintf("自定义规则 %d", index+1)
}

// ApplyRules runs enabled, valid rules in order and returns the sanitised text
// plus the labels of the rules that matched.
func ApplyRules(rules []Rule, text string) (string, []string) {
	out := text
	findings := []string{}
	for index, rule := range rules {
		if !rule.Enabled {
			continue
		}
		re, err := regexp.Compile(rule.Pattern)
		if err != nil {
			continue
		}
		replaced := re.ReplaceAllString(out, rule.Replacement)
		if replaced != out {
			findings = append(findings, RuleLabel(index, rule))
			out = replaced
		}
	}
	return out, findings
}

// ApplyTerms replaces case-insensitive literal term matches with the term
// placeholder and returns the sanitised text plus the matched label.
func ApplyTerms(terms []string, text string) (string, []string) {
	out := text
	findings := []string{}
	for _, term := range terms {
		if term == "" {
			continue
		}
		re := regexp.MustCompile(`(?i)` + regexp.QuoteMeta(term))
		if re.MatchString(out) {
			out = re.ReplaceAllString(out, RedactedTerm)
			findings = append(findings, "指定敏感词")
		}
	}
	return out, findings
}
