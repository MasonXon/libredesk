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

// TestRedactSkipsAIWhenRulesLeaveNothing covers a rule that removes the whole
// text: the model must not be asked to redact an empty string, because it
// answers with a request for the content, which would then become the body.
func TestRedactSkipsAIWhenRulesLeaveNothing(t *testing.T) {
	lo := logf.New(logf.Opts{})
	ai := &fakeAIProviderResolver{out: "请提供需要脱敏的具体评论内容"}
	m := &Manager{lo: &lo, ai: ai}

	cfg := Config{
		RedactionEnabled:   true,
		RedactionRules:     []RedactionRule{{Pattern: `(?s).*`, Replacement: "", Enabled: true}},
		AIRedactionEnabled: true,
		AIProviderID:       12,
	}
	out, _ := m.redactText(context.Background(), cfg, "everything here is sensitive")

	if ai.calls != 0 || ai.promptCalls != 0 {
		t.Fatalf("the AI was asked to redact an empty string: %d/%d", ai.calls, ai.promptCalls)
	}
	if out != "" {
		t.Fatalf("redacted text = %q, want empty", out)
	}
}

// TestRedactRejectsAIClarification covers a provider that answers with a
// request for the content instead of a redaction: the rule-based result is
// kept and the audit reports the failed AI pass.
func TestRedactRejectsAIClarification(t *testing.T) {
	cases := map[string]string{
		"ready to redact":    "您好！我已准备好对 GitLab 评论进行脱敏处理。请提供需要脱敏的具体评论内容。",
		"asking for details": "收到。请提供需要处理的具体问题内容或工单信息，以便进行脱敏处理。",
		"different wording":  "我已经准备好进行脱敏了，请把要处理的评论发送过来。",
	}
	for name, reply := range cases {
		t.Run(name, func(t *testing.T) {
			lo := logf.New(logf.Opts{})
			ai := &fakeAIProviderResolver{out: reply}
			m := &Manager{lo: &lo, ai: ai}

			cfg := Config{RedactionEnabled: true, AIRedactionEnabled: true, AIProviderID: 12}
			out, findings := m.redactText(context.Background(), cfg, "contact alice@example.com")

			if out == reply {
				t.Fatalf("the clarification reply replaced the text: %q", out)
			}
			if !strings.Contains(out, redactedEmail) {
				t.Fatalf("the rule-based result was lost: %q", out)
			}
			if !contains(findings, aiFailureFinding) {
				t.Fatalf("findings = %v, want the AI failure label", findings)
			}
		})
	}
}

// TestRedactKeepsAHarmlessCommentWhenTheAIAsksForContent covers the reported
// incident: a plain Chinese comment with nothing to redact reached the model,
// which answered with a request for content instead of a redaction.
func TestRedactKeepsAHarmlessCommentWhenTheAIAsksForContent(t *testing.T) {
	lo := logf.New(logf.Opts{})
	ai := &fakeAIProviderResolver{out: "您好！我已准备好对 GitLab 评论进行脱敏处理。\n请提供需要脱敏的具体评论内容，我会删除或替换其中的：\n- 客户标识\n- 其他客户名称\n- 其他环境名称\n- IP/域名\n- 账号、邮箱、手机号\n- 密码、token、密钥\n- 内网地址\n\n保留技术问题的可操作描述。"}
	m := &Manager{lo: &lo, ai: ai}

	const comment = "这是一条来自gitlab的测试评论"
	cfg := Config{RedactionEnabled: true, AIRedactionEnabled: true, AIProviderID: 4}
	out, findings := m.redactText(context.Background(), cfg, comment)

	if out != comment {
		t.Fatalf("redacted comment = %q, want the original %q", out, comment)
	}
	if !contains(findings, aiFailureFinding) {
		t.Fatalf("findings = %v, want the AI failure label", findings)
	}
}

// TestRedactRejectsEmptyAIOutput covers a provider that returns nothing for a
// non-empty input.
func TestRedactRejectsEmptyAIOutput(t *testing.T) {
	lo := logf.New(logf.Opts{})
	ai := &fakeAIProviderResolver{out: "   "}
	m := &Manager{lo: &lo, ai: ai}

	cfg := Config{RedactionEnabled: true, AIRedactionEnabled: true, AIProviderID: 12}
	out, findings := m.redactText(context.Background(), cfg, "contact alice@example.com")

	if !strings.Contains(out, redactedEmail) {
		t.Fatalf("the rule-based result was lost: %q", out)
	}
	if !contains(findings, aiFailureFinding) {
		t.Fatalf("findings = %v, want the AI failure label", findings)
	}
}

// TestAIAssistantRequestInTheInputIsKept covers a comment that itself asks for
// content: a reply echoing that wording is a valid redaction, not a refusal.
func TestAIAssistantRequestInTheInputIsKept(t *testing.T) {
	if aiAskedForContent("请提供日志文件", "客户说：请提供日志文件") {
		t.Fatal("a request quoted from the input was treated as an AI refusal")
	}
	if !aiAskedForContent("请提供需要脱敏的内容", "server 10.0.0.1") {
		t.Fatal("an AI request for content was not detected")
	}
}

// TestRedactCommentKeepsPlaceholder covers a comment redacted down to nothing:
// the ticket keeps a placeholder instead of losing the comment entirely.
func TestRedactCommentKeepsPlaceholder(t *testing.T) {
	lo := logf.New(logf.Opts{})
	m := &Manager{lo: &lo}

	cfg := Config{
		RedactionEnabled: true,
		RedactionRules:   []RedactionRule{{Pattern: `(?s).*`, Replacement: "", Enabled: true}},
	}
	out, findings := m.redactComment(context.Background(), cfg, "sensitive comment")
	if out != emptyRedactedComment {
		t.Fatalf("comment text = %q, want the placeholder", out)
	}
	if !contains(findings, fullyRedactedFinding) {
		t.Fatalf("findings = %v, want the fully-redacted label", findings)
	}

	if out, _ := m.redactComment(context.Background(), cfg, "  "); out != "" {
		t.Fatalf("empty comment text = %q, want empty", out)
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
