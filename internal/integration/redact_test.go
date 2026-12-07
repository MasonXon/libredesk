package integration

import (
	"context"
	"strings"
	"testing"
)

func TestRedactText(t *testing.T) {
	m := &Manager{}
	cfg := Config{
		RedactionEnabled: true,
		RedactionTerms:   []string{"Acme Corp", "preprod"},
	}

	tests := []struct {
		name        string
		in          string
		mustContain []string
		mustNot     []string
		finding     string
	}{
		{
			name:        "ipv4",
			in:          "server 192.168.10.24 is down",
			mustContain: []string{redactedIP},
			mustNot:     []string{"192.168.10.24"},
			finding:     "IP",
		},
		{
			name:        "email",
			in:          "contact alice@example.com please",
			mustContain: []string{redactedEmail},
			mustNot:     []string{"alice@example.com"},
			finding:     "邮箱",
		},
		{
			name:        "phone",
			in:          "call 13800138000 now",
			mustContain: []string{redactedPhone},
			mustNot:     []string{"13800138000"},
			finding:     "电话",
		},
		{
			name:        "secret",
			in:          "token: sktest1234567890",
			mustContain: []string{"token: " + redactedSecret},
			mustNot:     []string{"sktest1234567890"},
			finding:     "凭据",
		},
		{
			name:        "url credentials",
			in:          "https://admin:hunter2@example.com/path",
			mustContain: []string{"https://" + redactedURLAuth},
			mustNot:     []string{"hunter2"},
			finding:     "URL凭据",
		},
		{
			name:        "internal host",
			in:          "check db01.corp.internal",
			mustContain: []string{redactedHost},
			mustNot:     []string{"db01.corp.internal"},
			finding:     "内部域名",
		},
		{
			name:        "configured term",
			in:          "Acme Corp reported this on preprod",
			mustContain: []string{redactedTerm},
			mustNot:     []string{"Acme Corp", "preprod"},
			finding:     "指定敏感词",
		},
		{
			name:        "id card",
			in:          "id 110101199003077777",
			mustContain: []string{redactedID},
			mustNot:     []string{"110101199003077777"},
			finding:     "证件号",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, findings := m.redactText(context.Background(), cfg, tt.in)
			for _, want := range tt.mustContain {
				if !strings.Contains(out, want) {
					t.Fatalf("expected %q in %q", want, out)
				}
			}
			for _, unwanted := range tt.mustNot {
				if strings.Contains(out, unwanted) {
					t.Fatalf("did not expect %q in %q", unwanted, out)
				}
			}
			if tt.finding != "" && !contains(findings, tt.finding) {
				t.Fatalf("expected finding %q, got %v", tt.finding, findings)
			}
		})
	}
}

func TestRedactTextDisabled(t *testing.T) {
	m := &Manager{}
	cfg := Config{RedactionEnabled: false}

	in := "contact alice@example.com from 10.0.0.1"
	out, findings := m.redactText(context.Background(), cfg, in)
	if out != in {
		t.Fatalf("expected text unchanged, got %q", out)
	}
	if len(findings) != 0 {
		t.Fatalf("expected no findings, got %v", findings)
	}
}

func TestRedactTextEmpty(t *testing.T) {
	m := &Manager{}
	out, findings := m.redactText(context.Background(), Config{RedactionEnabled: true}, "")
	if out != "" || len(findings) != 0 {
		t.Fatalf("expected empty result, got %q %v", out, findings)
	}
}

func TestIssueIIDFromURL(t *testing.T) {
	tests := map[string]int{
		"https://gitlab.example.com/group/project/-/issues/42": 42,
		"https://gitlab.example.com/group/project/issues/7":    7,
		"https://gitlab.example.com/group/project":             0,
		"": 0,
	}
	for url, want := range tests {
		if got := issueIIDFromURL(url); got != want {
			t.Fatalf("issueIIDFromURL(%q) = %d, want %d", url, got, want)
		}
	}
}

func TestAttrInt(t *testing.T) {
	attrs := map[string]any{
		"float":  float64(12),
		"int":    7,
		"string": "9",
		"bad":    "x",
	}
	if got := attrInt(attrs, "float"); got != 12 {
		t.Fatalf("float = %d", got)
	}
	if got := attrInt(attrs, "int"); got != 7 {
		t.Fatalf("int = %d", got)
	}
	if got := attrInt(attrs, "string"); got != 9 {
		t.Fatalf("string = %d", got)
	}
	if got := attrInt(attrs, "bad"); got != 0 {
		t.Fatalf("bad = %d", got)
	}
	if got := attrInt(attrs, "missing"); got != 0 {
		t.Fatalf("missing = %d", got)
	}
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func TestRedactionGates(t *testing.T) {
	off := Config{}
	if redactionOn(off) {
		t.Fatal("redactionOn() = true with every mode disabled")
	}
	if got := redactionLabel(off); got != "" {
		t.Fatalf("redactionLabel() = %q, want empty", got)
	}
	if got := redactionMeta(off); got != nil {
		t.Fatalf("redactionMeta() = %v, want nil", got)
	}

	aiWithoutProvider := Config{AIRedactionEnabled: true}
	if redactionOn(aiWithoutProvider) {
		t.Fatal("AI redaction without a provider must not count as on")
	}

	for name, cfg := range map[string]Config{
		"rules":            {RedactionEnabled: true},
		"ai with provider": {AIRedactionEnabled: true, AIProviderID: 3},
	} {
		if !redactionOn(cfg) {
			t.Fatalf("%s: redactionOn() = false, want true", name)
		}
		if got := redactionLabel(cfg); got != "（自动脱敏）" {
			t.Fatalf("%s: redactionLabel() = %q", name, got)
		}
		if got, _ := redactionMeta(cfg)["redaction_done"].(bool); !got {
			t.Fatalf("%s: redactionMeta() does not set redaction_done", name)
		}
	}
}
