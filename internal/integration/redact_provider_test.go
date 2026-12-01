package integration

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/zerodha/logf"
)

type fakeAIProviderResolver struct {
	calls      int
	providerID int
	out        string
	err        error
}

func (r *fakeAIProviderResolver) Redact(_ context.Context, providerID int, _ string) (string, error) {
	r.calls++
	r.providerID = providerID
	return r.out, r.err
}

// TestRedactUsesTheConfiguredAIProvider covers routing the AI pass through a
// configured provider instead of the removed url/key/model settings.
func TestRedactUsesTheConfiguredAIProvider(t *testing.T) {
	lo := logf.New(logf.Opts{})
	ai := &fakeAIProviderResolver{out: "AI cleaned text"}
	m := &Manager{lo: &lo, ai: ai}

	cfg := Config{RedactionEnabled: true, AIRedactionEnabled: true, AIProviderID: 12}
	out, _ := m.redactText(context.Background(), cfg, "a harmless line")

	if ai.calls != 1 || ai.providerID != 12 {
		t.Fatalf("AI provider calls = %d with id %d, want one call to 12", ai.calls, ai.providerID)
	}
	if out != "AI cleaned text" {
		t.Fatalf("redacted text = %q", out)
	}
}

// TestRedactKeepsRulesWhenTheAIProviderFails covers a deleted or disabled
// provider: the rule-based result is kept and the audit note reports it.
func TestRedactKeepsRulesWhenTheAIProviderFails(t *testing.T) {
	lo := logf.New(logf.Opts{})
	ai := &fakeAIProviderResolver{err: errors.New("provider not found")}
	m := &Manager{lo: &lo, ai: ai}

	cfg := Config{RedactionEnabled: true, AIRedactionEnabled: true, AIProviderID: 12}
	out, findings := m.redactText(context.Background(), cfg, "contact alice@example.com")

	if ai.calls != 1 {
		t.Fatalf("AI provider calls = %d, want 1", ai.calls)
	}
	if strings.Contains(out, "alice@example.com") {
		t.Fatalf("the rule-based result was lost: %q", out)
	}
	if !contains(findings, "AI失败") {
		t.Fatalf("findings = %v, want the AI failure label", findings)
	}
}

// TestRedactSkipsTheAIPassWithoutAProvider covers the disabled path: no
// provider means the rules alone run.
func TestRedactSkipsTheAIPassWithoutAProvider(t *testing.T) {
	lo := logf.New(logf.Opts{})
	ai := &fakeAIProviderResolver{out: "should not be used"}
	m := &Manager{lo: &lo, ai: ai}

	cfg := Config{RedactionEnabled: true, AIRedactionEnabled: true, AIProviderID: 0}
	out, findings := m.redactText(context.Background(), cfg, "contact alice@example.com")

	if ai.calls != 0 {
		t.Fatalf("AI provider was called without a configured provider")
	}
	if strings.Contains(out, "alice@example.com") {
		t.Fatalf("the rule-based result was lost: %q", out)
	}
	if contains(findings, "AI失败") {
		t.Fatalf("findings = %v, want no AI failure", findings)
	}
}

// TestRedactRechecksTheAIPassWithEveryRule covers the full rule chain running
// again over AI output, including IPv6, internal hosts and configured terms.
func TestRedactRechecksTheAIPassWithEveryRule(t *testing.T) {
	lo := logf.New(logf.Opts{})
	ai := &fakeAIProviderResolver{out: "reach db01.corp.internal or 2001:db8:0:0:0:0:0:1 about Acme Corp"}
	m := &Manager{lo: &lo, ai: ai}

	cfg := Config{
		RedactionEnabled:   true,
		RedactionTerms:     []string{"Acme Corp"},
		AIRedactionEnabled: true,
		AIProviderID:       12,
	}
	out, findings := m.redactText(context.Background(), cfg, "a harmless line")

	for _, unwanted := range []string{"db01.corp.internal", "2001:db8:0:0:0:0:0:1", "Acme Corp"} {
		if strings.Contains(out, unwanted) {
			t.Fatalf("AI output was not rechecked: %q still contains %q", out, unwanted)
		}
	}
	for _, want := range []string{"IPv6(AI后复检)", "内部域名(AI后复检)", "指定敏感词(AI后复检)"} {
		if !contains(findings, want) {
			t.Fatalf("findings = %v, want %q", findings, want)
		}
	}
}
