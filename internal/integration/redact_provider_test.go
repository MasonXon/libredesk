package integration

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/zerodha/logf"
)

type fakeAIProviderResolver struct {
	calls        int
	promptCalls  int
	providerID   int
	systemPrompt string
	text         string
	out          string
	err          error
}

func (r *fakeAIProviderResolver) Redact(_ context.Context, providerID int, text string) (string, error) {
	r.calls++
	r.providerID = providerID
	r.text = text
	return r.out, r.err
}

func (r *fakeAIProviderResolver) RedactWithPrompt(_ context.Context, providerID int, systemPrompt, text string) (string, error) {
	r.promptCalls++
	r.providerID = providerID
	r.systemPrompt = systemPrompt
	r.text = text
	return r.out, r.err
}

// TestRedactUsesTheConfiguredPrompt covers an instance with its own AI prompt:
// the provider receives it instead of the built-in one.
func TestRedactUsesTheConfiguredPrompt(t *testing.T) {
	lo := logf.New(logf.Opts{})
	ai := &fakeAIProviderResolver{out: "AI cleaned text"}
	m := &Manager{lo: &lo, ai: ai}

	cfg := Config{
		RedactionEnabled:   true,
		AIRedactionEnabled: true,
		AIProviderID:       12,
		RedactionPrompt:    "custom prompt",
	}
	out, _ := m.redactText(context.Background(), cfg, "a harmless line")

	if ai.promptCalls != 1 || ai.systemPrompt != "custom prompt" {
		t.Fatalf("prompt redaction calls = %d with prompt %q", ai.promptCalls, ai.systemPrompt)
	}
	if ai.calls != 0 {
		t.Fatalf("the built-in prompt was used although a custom one is configured")
	}
	if out != "AI cleaned text" {
		t.Fatalf("redacted text = %q", out)
	}
}

// TestRedactUsesTheBuiltInPromptWhenNoneIsConfigured covers the fallback to the
// built-in prompt.
func TestRedactUsesTheBuiltInPromptWhenNoneIsConfigured(t *testing.T) {
	lo := logf.New(logf.Opts{})
	ai := &fakeAIProviderResolver{out: "AI cleaned text"}
	m := &Manager{lo: &lo, ai: ai}

	cfg := Config{RedactionEnabled: true, AIRedactionEnabled: true, AIProviderID: 12}
	m.redactText(context.Background(), cfg, "a harmless line")

	if ai.calls != 1 || ai.promptCalls != 0 {
		t.Fatalf("built-in calls = %d, prompt calls = %d, want 1/0", ai.calls, ai.promptCalls)
	}
}

// TestRedactTermsModeDoesNotCallAI covers the exclusivity in the other
// direction: terms mode applies the custom terms and never calls the provider.
func TestRedactTermsModeDoesNotCallAI(t *testing.T) {
	lo := logf.New(logf.Opts{})
	ai := &fakeAIProviderResolver{out: "should not be used"}
	m := &Manager{lo: &lo, ai: ai}

	cfg := Config{RedactionEnabled: true, RedactionTerms: []string{"Acme Corp"}}
	out, findings := m.redactText(context.Background(), cfg, "Acme Corp reported it")

	if ai.calls != 0 || ai.promptCalls != 0 {
		t.Fatalf("AI was called in terms mode: %d/%d", ai.calls, ai.promptCalls)
	}
	if strings.Contains(out, "Acme Corp") {
		t.Fatalf("the custom term was not applied: %q", out)
	}
	if !contains(findings, "指定敏感词") {
		t.Fatalf("findings = %v, want the custom-term finding", findings)
	}
}

// TestRedactRunsTheRulesForTheAIPass covers the built-in rules always running
// while the AI pass is enabled, even if the rule switch itself is off.
func TestRedactRunsTheRulesForTheAIPass(t *testing.T) {
	lo := logf.New(logf.Opts{})
	ai := &fakeAIProviderResolver{out: "AI cleaned text"}
	m := &Manager{lo: &lo, ai: ai}

	cfg := Config{AIRedactionEnabled: true, AIProviderID: 12}
	_, findings := m.redactText(context.Background(), cfg, "contact alice@example.com")

	if !contains(findings, "邮箱") {
		t.Fatalf("findings = %v, want the email rule to run for the AI pass", findings)
	}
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

// TestRedactAIFallbackSkipsCustomTerms covers AI-only redaction whose provider
// fails: the built-in rules still sanitise the text, but the terms of terms
// mode are not applied in AI mode.
func TestRedactAIFallbackSkipsCustomTerms(t *testing.T) {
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
	if strings.Contains(out, "alice@example.com") {
		t.Fatalf("the built-in rule fallback did not run: %q", out)
	}
	if !strings.Contains(out, "Acme Corp") {
		t.Fatalf("the custom term was applied in AI mode: %q", out)
	}
	for _, want := range []string{"邮箱", aiFailureFinding} {
		if !contains(findings, want) {
			t.Fatalf("findings = %v, want %q", findings, want)
		}
	}
	if contains(findings, "指定敏感词") {
		t.Fatalf("findings = %v, want no custom-term finding in AI mode", findings)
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

// TestRedactRechecksTheAIPassWithBuiltInRules covers the built-in rules running
// again over AI output, while the custom terms stay unused.
func TestRedactRechecksTheAIPassWithBuiltInRules(t *testing.T) {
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

	for _, unwanted := range []string{"db01.corp.internal", "2001:db8:0:0:0:0:0:1"} {
		if strings.Contains(out, unwanted) {
			t.Fatalf("AI output was not rechecked: %q still contains %q", out, unwanted)
		}
	}
	if !strings.Contains(out, "Acme Corp") {
		t.Fatalf("the custom term was applied in AI mode: %q", out)
	}
	for _, want := range []string{"IPv6(AI后复检)", "内部域名(AI后复检)"} {
		if !contains(findings, want) {
			t.Fatalf("findings = %v, want %q", findings, want)
		}
	}
	if contains(findings, "指定敏感词(AI后复检)") {
		t.Fatalf("findings = %v, want no custom-term recheck in AI mode", findings)
	}
}

// TestRedactDoesNotApplyTermsAfterAI covers AI-only redaction whose output
// contains a configured term: the custom term belongs to terms mode and stays as is.
func TestRedactDoesNotApplyTermsAfterAI(t *testing.T) {
	lo := logf.New(logf.Opts{})
	ai := &fakeAIProviderResolver{out: "write to Acme Corp"}
	m := &Manager{lo: &lo, ai: ai}

	cfg := Config{
		RedactionTerms:     []string{"Acme Corp"},
		AIRedactionEnabled: true,
		AIProviderID:       12,
	}
	out, findings := m.redactText(context.Background(), cfg, "a harmless line")

	if !strings.Contains(out, "Acme Corp") {
		t.Fatalf("the custom term was applied in AI mode: %q", out)
	}
	if contains(findings, "指定敏感词(AI后复检)") {
		t.Fatalf("findings = %v, want no custom-term recheck in AI mode", findings)
	}
}
