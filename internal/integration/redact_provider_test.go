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

// TestRedactRunsAIWithoutTheRuleSwitch covers an instance that only enables AI
// redaction: the AI pass must still run and its output must be adopted.
func TestRedactRunsAIWithoutTheRuleSwitch(t *testing.T) {
	lo := logf.New(logf.Opts{})
	ai := &fakeAIProviderResolver{out: "AI cleaned text"}
	m := &Manager{lo: &lo, ai: ai}

	cfg := Config{AIRedactionEnabled: true, AIProviderID: 12}
	out, _ := m.redactText(context.Background(), cfg, "contact alice@example.com")

	if ai.calls != 1 || ai.providerID != 12 {
		t.Fatalf("AI provider calls = %d with id %d, want one call to 12", ai.calls, ai.providerID)
	}
	if out != "AI cleaned text" {
		t.Fatalf("redacted text = %q", out)
	}
}

// TestRedactReturnsTextWhenAIHasNoProvider covers AI enabled without a
// configured provider: nothing runs and the original text is returned.
func TestRedactReturnsTextWhenAIHasNoProvider(t *testing.T) {
	lo := logf.New(logf.Opts{})
	ai := &fakeAIProviderResolver{out: "should not be used"}
	m := &Manager{lo: &lo, ai: ai}

	const text = "contact alice@example.com"
	cfg := Config{AIRedactionEnabled: true}
	out, _ := m.redactText(context.Background(), cfg, text)

	if ai.calls != 0 {
		t.Fatalf("AI provider was called without a configured provider")
	}
	if out != text {
		t.Fatalf("redacted text = %q, want the original %q", out, text)
	}
}

// TestRedactRechecksAIOutputWithoutTheRuleSwitch covers AI-only redaction
// whose output still contains an identifier.
func TestRedactRechecksAIOutputWithoutTheRuleSwitch(t *testing.T) {
	lo := logf.New(logf.Opts{})
	ai := &fakeAIProviderResolver{out: "write to alice@example.com"}
	m := &Manager{lo: &lo, ai: ai}

	cfg := Config{AIRedactionEnabled: true, AIProviderID: 12}
	out, findings := m.redactText(context.Background(), cfg, "a harmless line")

	if strings.Contains(out, "alice@example.com") {
		t.Fatalf("AI output was not rechecked: %q", out)
	}
	if !contains(findings, "邮箱(AI后复检)") {
		t.Fatalf("findings = %v, want the recheck label", findings)
	}
}

// TestRedactLeavesTextAloneWhenEverythingIsOff covers both switches disabled.
func TestRedactLeavesTextAloneWhenEverythingIsOff(t *testing.T) {
	lo := logf.New(logf.Opts{})
	ai := &fakeAIProviderResolver{out: "should not be used"}
	m := &Manager{lo: &lo, ai: ai}

	const text = "contact alice@example.com"
	out, _ := m.redactText(context.Background(), Config{}, text)

	if ai.calls != 0 {
		t.Fatalf("AI provider was called with everything disabled")
	}
	if out != text {
		t.Fatalf("redacted text = %q, want the original %q", out, text)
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
	if !contains(findings, aiFailureFinding) {
		t.Fatalf("findings = %v, want the AI failure label", findings)
	}
}

// TestRedactFallsBackToRulesWhenAIOnlyProviderFails covers AI-only redaction
// whose provider fails: the rules must still sanitise the original text so the
// audit note matches what was actually sent.
func TestRedactFallsBackToRulesWhenAIOnlyProviderFails(t *testing.T) {
	lo := logf.New(logf.Opts{})
	ai := &fakeAIProviderResolver{err: errors.New("provider not found")}
	m := &Manager{lo: &lo, ai: ai}

	cfg := Config{
		RedactionTerms:     []string{"Acme Corp"},
		AIRedactionEnabled: true,
		AIProviderID:       12,
	}
	out, findings := m.redactText(context.Background(), cfg, "contact alice@example.com about Acme Corp")

	if ai.calls != 1 {
		t.Fatalf("AI provider calls = %d, want 1", ai.calls)
	}
	for _, unwanted := range []string{"alice@example.com", "Acme Corp"} {
		if strings.Contains(out, unwanted) {
			t.Fatalf("the rule fallback did not run: %q still contains %q", out, unwanted)
		}
	}
	for _, want := range []string{"邮箱", "指定敏感词", aiFailureFinding} {
		if !contains(findings, want) {
			t.Fatalf("findings = %v, want %q", findings, want)
		}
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
	if contains(findings, aiFailureFinding) {
		t.Fatalf("findings = %v, want no AI failure", findings)
	}
}

func TestRedactionApplied(t *testing.T) {
	cases := []struct {
		name     string
		findings []string
		want     bool
	}{
		{"only AI failure", []string{aiFailureFinding}, false},
		{"rule hit plus AI failure", []string{"邮箱", aiFailureFinding}, true},
		{"no findings", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := redactionApplied(tc.findings); got != tc.want {
				t.Fatalf("redactionApplied(%v) = %v, want %v", tc.findings, got, tc.want)
			}
		})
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

// TestRedactRechecksTermsAfterAIWithoutTheRuleSwitch covers AI-only redaction
// whose output reintroduces a configured term.
func TestRedactRechecksTermsAfterAIWithoutTheRuleSwitch(t *testing.T) {
	lo := logf.New(logf.Opts{})
	ai := &fakeAIProviderResolver{out: "write to Acme Corp"}
	m := &Manager{lo: &lo, ai: ai}

	cfg := Config{
		RedactionTerms:     []string{"Acme Corp"},
		AIRedactionEnabled: true,
		AIProviderID:       12,
	}
	out, findings := m.redactText(context.Background(), cfg, "a harmless line")

	if strings.Contains(out, "Acme Corp") {
		t.Fatalf("AI output was not rechecked: %q", out)
	}
	if !contains(findings, "指定敏感词(AI后复检)") {
		t.Fatalf("findings = %v, want the term recheck label", findings)
	}
}
