package integration

import (
	"context"
	"regexp"
	"strings"
)

const (
	aiFailureFinding = "AI失败"
)

// promptRedactor is implemented by the AI manager, which can run a custom
// redaction prompt. It is optional, so an instance without a custom prompt
// keeps using the built-in one.
type promptRedactor interface {
	RedactWithPrompt(ctx context.Context, providerID int, systemPrompt, text string) (string, error)
}

// redactText removes customer identifiers and secrets from text before it
// leaves for an external tracker or the customer. It returns the sanitised
// text and the labels of the rules that matched, for the audit note.
func (m *Manager) redactText(ctx context.Context, cfg Config, text string) (string, []string) {
	if text == "" {
		return "", nil
	}
	aiOn := cfg.AIRedactionEnabled && cfg.AIProviderID > 0
	// The built-in rules always run once redaction is on in any form, so the
	// AI pass can never be the only shield.
	rulesOn := cfg.RedactionEnabled || aiOn
	if !rulesOn {
		return strings.TrimSpace(text), nil
	}

	// The two modes are exclusive: AI mode runs the built-in rules plus the
	// model, terms mode runs the built-in rules plus the configured terms.
	withTerms := !cfg.AIRedactionEnabled
	out, findings := text, []string{}
	if rulesOn {
		out, findings = applyRedactionRules(cfg, text, withTerms)
	}

	// Re-checking AI output guards against identifiers the model leaves in.
	if aiOn {
		aiOut, err := m.redactWithAI(ctx, cfg, out)
		if err != nil {
			m.lo.Warn("AI redaction unavailable, falling back to rule-based redaction", "error", err)
			out, findings = applyRedactionRules(cfg, text, withTerms)
			findings = append(findings, aiFailureFinding)
		} else {
			rechecked, recheckFindings := applyRedactionRules(cfg, aiOut, false)
			out = rechecked
			for _, finding := range recheckFindings {
				findings = append(findings, finding+"(AI后复检)")
			}
		}
	}

	return strings.TrimSpace(out), findings
}

// redactWithAI runs the AI redaction pass, with the instance's own prompt when
// it has one.
func (m *Manager) redactWithAI(ctx context.Context, cfg Config, text string) (string, error) {
	redactor, ok := m.ai.(promptRedactor)
	if cfg.RedactionPrompt == "" || !ok {
		return m.ai.Redact(ctx, cfg.AIProviderID, text)
	}
	return redactor.RedactWithPrompt(ctx, cfg.AIProviderID, cfg.RedactionPrompt, text)
}

// applyRedactionRules runs every built-in rule over text and, when withTerms is
// set, the configured terms. It returns the sanitised result and the labels
// that matched.
func applyRedactionRules(cfg Config, text string, withTerms bool) (string, []string) {
	findings := []string{}
	out := text

	sub := func(re *regexp.Regexp, replacement, label string) {
		replaced := re.ReplaceAllString(out, replacement)
		if replaced != out {
			findings = append(findings, label)
			out = replaced
		}
	}

	for index, rule := range effectiveRedactionRules(cfg) {
		if !rule.Enabled {
			continue
		}
		re, err := regexp.Compile(rule.Pattern)
		if err != nil {
			continue
		}
		sub(re, rule.Replacement, redactionRuleLabel(index, rule))
	}

	if !withTerms {
		return out, findings
	}

	for _, term := range cfg.RedactionTerms {
		if term == "" {
			continue
		}
		re := regexp.MustCompile(`(?i)` + regexp.QuoteMeta(term))
		if re.MatchString(out) {
			out = re.ReplaceAllString(out, redactedTerm)
			findings = append(findings, "指定敏感词")
		}
	}

	return out, findings
}
