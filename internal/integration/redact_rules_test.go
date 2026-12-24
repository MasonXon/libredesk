package integration

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/zerodha/logf"
)

func TestDefaultRedactionRules(t *testing.T) {
	rules := DefaultRedactionRules()
	if len(rules) != 8 {
		t.Fatalf("default rule count = %d, want 8", len(rules))
	}

	wantLabels := []string{"凭据", "URL凭据", "IP", "IPv6", "邮箱", "电话", "证件号", "内部域名"}
	for index, rule := range rules {
		if !rule.Enabled {
			t.Fatalf("default rule %d is disabled", index)
		}
		if _, err := regexp.Compile(rule.Pattern); err != nil {
			t.Fatalf("default rule %d does not compile: %v", index, err)
		}
		if label := redactionRuleLabel(index, rule); label != wantLabels[index] {
			t.Fatalf("default rule %d label = %q, want %q", index, label, wantLabels[index])
		}
	}
}

func TestDefaultRulesRedactJSONCredentialsAndBearerTokens(t *testing.T) {
	m := &Manager{}
	cfg := Config{RedactionEnabled: true}
	for _, tt := range []struct {
		name string
		in   string
		want string
	}{
		{"json token", `{"token":"abc123"}`, `{"token":"[已脱敏]"}`},
		{"json api key", `{"api_key": "abc123"}`, `{"api_key": "[已脱敏]"}`},
		{"bearer header", "Authorization: Bearer abc123", "Authorization: [已脱敏]"},
		{"basic header", "Authorization: Basic abc123", "Authorization: [已脱敏]"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			out, findings := m.redactText(context.Background(), cfg, tt.in)
			if out != tt.want {
				t.Fatalf("redacted text = %q, want %q", out, tt.want)
			}
			if !contains(findings, "凭据") {
				t.Fatalf("findings = %v, want 凭据", findings)
			}
		})
	}
}

func TestRedactionRulesOverrideDefaults(t *testing.T) {
	m := &Manager{}
	cfg := Config{
		RedactionEnabled: true,
		RedactionRules: []RedactionRule{{
			Pattern:     `\d+`,
			Replacement: "#",
			Enabled:     true,
		}},
	}

	out, findings := m.redactText(context.Background(), cfg, "contact alice@example.com at 123")
	if out != "contact alice@example.com at #" {
		t.Fatalf("redacted text = %q", out)
	}
	if !contains(findings, "自定义规则 1") {
		t.Fatalf("findings = %v, want the custom rule label", findings)
	}
}

func TestRedactionRulesSkipDisabledRules(t *testing.T) {
	m := &Manager{}
	cfg := Config{
		RedactionEnabled: true,
		RedactionRules: []RedactionRule{{
			Pattern:     `\d+`,
			Replacement: "#",
			Enabled:     false,
		}},
	}

	out, findings := m.redactText(context.Background(), cfg, "ticket 123")
	if out != "ticket 123" || len(findings) != 0 {
		t.Fatalf("disabled rule changed text: %q %v", out, findings)
	}
}

func TestRedactionRulesRunInOrder(t *testing.T) {
	m := &Manager{}
	cfg := Config{
		RedactionEnabled: true,
		RedactionRules: []RedactionRule{
			{Pattern: "foo", Replacement: "bar", Enabled: true},
			{Pattern: "bar", Replacement: "baz", Enabled: true},
		},
	}

	out, findings := m.redactText(context.Background(), cfg, "foo")
	if out != "baz" {
		t.Fatalf("redacted text = %q, want the second rule applied to the first result", out)
	}
	for _, want := range []string{"自定义规则 1", "自定义规则 2"} {
		if !contains(findings, want) {
			t.Fatalf("findings = %v, want %q", findings, want)
		}
	}
}

func TestEmptyRedactionRulesDoNotRunDefaults(t *testing.T) {
	m := &Manager{}
	cfg := Config{
		RedactionEnabled: true,
		RedactionRules:   []RedactionRule{},
	}

	const text = "contact alice@example.com from 10.0.0.1"
	out, findings := m.redactText(context.Background(), cfg, text)
	if out != text || len(findings) != 0 {
		t.Fatalf("explicit empty rules still redacted: %q %v", out, findings)
	}
}

func TestRedactionTermsRunAfterRules(t *testing.T) {
	m := &Manager{}
	cfg := Config{
		RedactionEnabled: true,
		RedactionRules: []RedactionRule{
			{Pattern: "Acme", Replacement: "Acme Corp", Enabled: true},
		},
		RedactionTerms: []string{"Acme Corp"},
	}

	out, findings := m.redactText(context.Background(), cfg, "Acme reported it")
	if strings.Contains(out, "Acme Corp") || !strings.Contains(out, redactedTerm) {
		t.Fatalf("redacted text = %q, want the term applied after the rule", out)
	}
	for _, want := range []string{"自定义规则 1", "指定敏感词"} {
		if !contains(findings, want) {
			t.Fatalf("findings = %v, want %q", findings, want)
		}
	}
}

func TestRedactionRulesRunAgainAfterAI(t *testing.T) {
	lo := logf.New(logf.Opts{})
	ai := &fakeAIProviderResolver{out: "call 999 now"}
	m := &Manager{lo: &lo, ai: ai}
	cfg := Config{
		AIRedactionEnabled: true,
		AIProviderID:       12,
		RedactionRules: []RedactionRule{{
			Pattern:     `\d+`,
			Replacement: "#",
			Enabled:     true,
		}},
	}

	out, findings := m.redactText(context.Background(), cfg, "123")
	if out != "call # now" {
		t.Fatalf("redacted text = %q", out)
	}
	if !contains(findings, "自定义规则 1(AI后复检)") {
		t.Fatalf("findings = %v, want the custom rule recheck label", findings)
	}
}

func TestCustomRuleLabelDoesNotExposePattern(t *testing.T) {
	m := &Manager{}
	cfg := Config{
		RedactionEnabled: true,
		RedactionRules: []RedactionRule{{
			Pattern:     `secret-\d+`,
			Replacement: "[x]",
			Enabled:     true,
		}},
	}

	_, findings := m.redactText(context.Background(), cfg, "secret-42")
	if !contains(findings, "自定义规则 1") {
		t.Fatalf("findings = %v, want 自定义规则 1", findings)
	}
	for _, finding := range findings {
		if strings.Contains(finding, "secret-") {
			t.Fatalf("finding exposes the pattern: %q", finding)
		}
	}
}

func TestNormalizeRedactionRules(t *testing.T) {
	t.Run("rejects an invalid pattern", func(t *testing.T) {
		_, err := normalizeRedactionRules([]RedactionRule{{Pattern: "("}})
		requireRuleError(t, err, "admin.integrations.redaction.rules.invalidPattern", 1)
	})

	t.Run("rejects an empty pattern", func(t *testing.T) {
		_, err := normalizeRedactionRules([]RedactionRule{{Pattern: "   "}})
		requireRuleError(t, err, "admin.integrations.redaction.rules.patternRequired", 1)
	})

	t.Run("rejects an overlong pattern", func(t *testing.T) {
		_, err := normalizeRedactionRules([]RedactionRule{{Pattern: strings.Repeat("a", 1025)}})
		requireRuleError(t, err, "admin.integrations.redaction.rules.patternTooLong", 1)
	})

	t.Run("rejects an overlong replacement", func(t *testing.T) {
		_, err := normalizeRedactionRules([]RedactionRule{{
			Pattern:     "a",
			Replacement: strings.Repeat("x", 1025),
		}})
		requireRuleError(t, err, "admin.integrations.redaction.rules.replacementTooLong", 1)
	})

	t.Run("rejects duplicates after trimming the pattern", func(t *testing.T) {
		_, err := normalizeRedactionRules([]RedactionRule{
			{Pattern: " foo ", Replacement: "x"},
			{Pattern: "foo", Replacement: "x"},
		})
		requireRuleError(t, err, "admin.integrations.redaction.rules.duplicate", 2)
	})

	t.Run("allows the same pattern with another replacement", func(t *testing.T) {
		rules, err := normalizeRedactionRules([]RedactionRule{
			{Pattern: "foo", Replacement: "x", Enabled: true},
			{Pattern: "foo", Replacement: "y", Enabled: true},
		})
		if err != nil {
			t.Fatalf("normalizeRedactionRules: %v", err)
		}
		if len(rules) != 2 {
			t.Fatalf("rules = %+v", rules)
		}
	})

	t.Run("allows an empty replacement", func(t *testing.T) {
		rules, err := normalizeRedactionRules([]RedactionRule{{
			Pattern:     "foo",
			Replacement: "",
			Enabled:     true,
		}})
		if err != nil {
			t.Fatalf("normalizeRedactionRules: %v", err)
		}
		if rules[0].Replacement != "" {
			t.Fatalf("replacement = %q, want empty", rules[0].Replacement)
		}
	})

	t.Run("rejects more than fifty rules", func(t *testing.T) {
		rules := make([]RedactionRule, 51)
		for index := range rules {
			rules[index] = RedactionRule{Pattern: "a"}
		}
		_, err := normalizeRedactionRules(rules)
		requireRuleError(t, err, "admin.integrations.redaction.rules.tooMany", 0)
	})
}

func TestRedactionRulesJSONRoundTrip(t *testing.T) {
	emptyRaw, err := json.Marshal(gitlabConfig{RedactionRules: []RedactionRule{}})
	if err != nil {
		t.Fatalf("marshal empty rules: %v", err)
	}
	var empty gitlabConfig
	if err := json.Unmarshal(emptyRaw, &empty); err != nil {
		t.Fatalf("unmarshal empty rules: %v", err)
	}
	if empty.RedactionRules == nil || len(empty.RedactionRules) != 0 {
		t.Fatalf("explicit empty rules became %#v", empty.RedactionRules)
	}

	missingRaw, err := json.Marshal(gitlabConfig{})
	if err != nil {
		t.Fatalf("marshal missing rules: %v", err)
	}
	var missing gitlabConfig
	if err := json.Unmarshal(missingRaw, &missing); err != nil {
		t.Fatalf("unmarshal missing rules: %v", err)
	}
	if missing.RedactionRules != nil {
		t.Fatalf("missing rules became %#v", missing.RedactionRules)
	}
}

func requireRuleError(t *testing.T, err error, key string, number int) {
	t.Helper()
	ruleErr, ok := err.(redactionRuleError)
	if !ok {
		t.Fatalf("error = %v, want redactionRuleError", err)
	}
	if ruleErr.key != key || ruleErr.number != number {
		t.Fatalf("error = %+v, want key %q number %d", ruleErr, key, number)
	}
}
