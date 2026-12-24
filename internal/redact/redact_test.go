package redact

import (
	"reflect"
	"regexp"
	"testing"
)

func TestDefaultRulesAndLabels(t *testing.T) {
	rules := DefaultRules()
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
		if label := RuleLabel(index, rule); label != wantLabels[index] {
			t.Fatalf("default rule %d label = %q, want %q", index, label, wantLabels[index])
		}
	}
}

func TestDefaultRulesRedact(t *testing.T) {
	tests := []struct {
		name  string
		in    string
		want  string
		label string
	}{
		{"json token", `{"token":"abc123"}`, `{"token":"[已脱敏]"}`, "凭据"},
		{"json api key", `{"api_key": "abc123"}`, `{"api_key": "[已脱敏]"}`, "凭据"},
		{"bearer token", "Authorization: Bearer abc123", "Authorization: [已脱敏]", "凭据"},
		{"basic auth", "Authorization: Basic dXNlcjpwYXNz", "Authorization: [已脱敏]", "凭据"},
		{"token auth", "Authorization: Token abc123", "Authorization: [已脱敏]", "凭据"},
		{"digest auth", "Authorization: Digest abc123", "Authorization: [已脱敏]", "凭据"},
		{"url credentials", "https://admin:hunter2@example.com/path", "https://[已脱敏]@example.com/path", "URL凭据"},
		{"ipv4", "server 192.168.10.24", "server [IP已脱敏]", "IP"},
		{"ipv6", "host 2001:0db8:0000:0000:0000:0000:0000:0001", "host [IP已脱敏]", "IPv6"},
		{"email", "contact alice@example.com", "contact [邮箱已脱敏]", "邮箱"},
		{"phone", "call 13800138000", "call [电话已脱敏]", "电话"},
		{"id card", "id 110101199003077777", "id [证件号已脱敏]", "证件号"},
		{"internal host", "check db01.corp.internal", "check [内部域名已脱敏]", "内部域名"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, findings := ApplyRules(DefaultRules(), tt.in)
			if out != tt.want {
				t.Fatalf("redacted = %q, want %q", out, tt.want)
			}
			if !reflect.DeepEqual(findings, []string{tt.label}) {
				t.Fatalf("findings = %v, want [%q]", findings, tt.label)
			}
		})
	}
}

func TestCredentialsOnlyRules(t *testing.T) {
	rules := CredentialsOnlyRules()
	if len(rules) != 2 {
		t.Fatalf("credentials_only rule count = %d, want 2", len(rules))
	}
	in := "Authorization: Bearer abc123 alice@example.com 10.0.0.1 db01.corp.internal https://admin:hunter2@example.com"
	want := "Authorization: [已脱敏] alice@example.com 10.0.0.1 db01.corp.internal https://[已脱敏]@example.com"
	out, findings := ApplyRules(rules, in)
	if out != want {
		t.Fatalf("redacted = %q, want %q", out, want)
	}
	if !reflect.DeepEqual(findings, []string{"凭据", "URL凭据"}) {
		t.Fatalf("findings = %v, want credentials labels", findings)
	}
}

func TestRulesForPreset(t *testing.T) {
	for _, tc := range []struct {
		preset string
		want   int
	}{
		{PresetDefault, 8},
		{PresetCredentialsOnly, 2},
		{"", 8},
		{"unknown", 8},
	} {
		if got := len(RulesForPreset(tc.preset)); got != tc.want {
			t.Fatalf("RulesForPreset(%q) length = %d, want %d", tc.preset, got, tc.want)
		}
	}
}

func TestApplyRulesOrderAndSkips(t *testing.T) {
	rules := []Rule{
		{Pattern: "(", Replacement: "x", Enabled: true},
		{Pattern: "foo", Replacement: "bar", Enabled: false},
		{Pattern: "foo", Replacement: "bar", Enabled: true},
		{Pattern: "bar", Replacement: "baz", Enabled: true},
	}
	out, findings := ApplyRules(rules, "foo foo")
	if out != "baz baz" {
		t.Fatalf("redacted = %q, want %q", out, "baz baz")
	}
	if !reflect.DeepEqual(findings, []string{"自定义规则 3", "自定义规则 4"}) {
		t.Fatalf("findings = %v", findings)
	}
}

func TestApplyTerms(t *testing.T) {
	out, findings := ApplyTerms([]string{"Acme Corp", "", "preprod"}, "acme corp and ACME CORP on PREPROD")
	want := "[信息已脱敏] and [信息已脱敏] on [信息已脱敏]"
	if out != want {
		t.Fatalf("redacted = %q, want %q", out, want)
	}
	if !reflect.DeepEqual(findings, []string{"指定敏感词", "指定敏感词"}) {
		t.Fatalf("findings = %v", findings)
	}

	literal, _ := ApplyTerms([]string{"a.b"}, "a.b axb")
	if literal != "[信息已脱敏] axb" {
		t.Fatalf("term matched as regex: %q", literal)
	}
}

func TestReturnedRulesAreCopies(t *testing.T) {
	rules := DefaultRules()
	rules[0].Pattern = "changed"
	if DefaultRules()[0].Pattern == "changed" {
		t.Fatal("DefaultRules returned the shared table")
	}

	credentials := CredentialsOnlyRules()
	credentials[0].Replacement = "changed"
	if CredentialsOnlyRules()[0].Replacement == "changed" {
		t.Fatal("CredentialsOnlyRules returned the shared table")
	}

	preset := RulesForPreset(PresetDefault)
	preset[0].Replacement = "changed"
	if DefaultRules()[0].Replacement == "changed" {
		t.Fatal("RulesForPreset returned the shared table")
	}
}
