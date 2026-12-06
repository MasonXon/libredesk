package integration

import (
	"context"
	"regexp"
	"strings"
)

var (
	ipv4RE    = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	ipv6RE    = regexp.MustCompile(`\b(?:[0-9a-fA-F]{1,4}:){2,7}[0-9a-fA-F]{1,4}\b`)
	emailRE   = regexp.MustCompile(`\b[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}\b`)
	secretRE  = regexp.MustCompile(`(?i)\b(password|passwd|pwd|secret|token|api[_-]?key|access[_-]?key|private[_-]?key|authorization|bearer)(\s*[:=]\s*)([^\s,;"'<>]+)`)
	urlAuthRE = regexp.MustCompile(`(?i)(https?://)([^/\s:@]+):([^/\s@]+)@`)
	phoneRE   = regexp.MustCompile(`\b1[3-9]\d{9}\b`)
	idRE      = regexp.MustCompile(`\b\d{17}[\dXx]\b`)
	hostRE    = regexp.MustCompile(`(?i)\b[a-z0-9][a-z0-9\-]*(?:\.[a-z0-9\-]+)*(?:\.internal|\.local|\.corp|\.test|\.staging|\.dev)\b`)
)

const (
	redactedIP       = "[IP已脱敏]"
	redactedEmail    = "[邮箱已脱敏]"
	redactedPhone    = "[电话已脱敏]"
	redactedID       = "[证件号已脱敏]"
	redactedHost     = "[内部域名已脱敏]"
	redactedTerm     = "[信息已脱敏]"
	redactedSecret   = "[已脱敏]"
	redactedURLAuth  = "[已脱敏]@"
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

	sub(secretRE, "${1}${2}"+redactedSecret, "凭据")
	sub(urlAuthRE, "${1}"+redactedURLAuth, "URL凭据")
	sub(ipv4RE, redactedIP, "IP")
	sub(ipv6RE, redactedIP, "IPv6")
	sub(emailRE, redactedEmail, "邮箱")
	sub(phoneRE, redactedPhone, "电话")
	sub(idRE, redactedID, "证件号")
	sub(hostRE, redactedHost, "内部域名")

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
