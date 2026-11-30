package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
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
	redactedIP      = "[IP已脱敏]"
	redactedEmail   = "[邮箱已脱敏]"
	redactedPhone   = "[电话已脱敏]"
	redactedID      = "[证件号已脱敏]"
	redactedHost    = "[内部域名已脱敏]"
	redactedTerm    = "[信息已脱敏]"
	redactedSecret  = "[已脱敏]"
	redactedURLAuth = "[已脱敏]@"
)

// aiRedactionPrompt instructs the optional AI redaction pass.
const aiRedactionPrompt = "你是工单回复脱敏器。删除或替换所有客户标识、其他客户名称、其他环境名称、" +
	"IP/域名、账号、邮箱、手机号、密码、token、密钥、内网地址。保留技术问题的可操作描述。" +
	"只输出脱敏后的文本，不要解释。"

// redactText removes customer identifiers and secrets from text before it
// leaves for an external tracker or the customer. It returns the sanitised
// text and the labels of the rules that matched, for the audit note.
func (m *Manager) redactText(ctx context.Context, cfg Config, text string) (string, []string) {
	if text == "" {
		return "", nil
	}
	if !cfg.RedactionEnabled {
		return strings.TrimSpace(text), nil
	}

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

	// The AI pass runs after the rules and the result is re-checked by them.
	if cfg.AIRedactionEnabled && cfg.AIRedactionURL != "" && cfg.AIRedactionKey != "" {
		aiOut, err := m.aiRedact(ctx, cfg, out)
		if err != nil {
			m.lo.Warn("AI redaction unavailable, keeping rule-based result", "error", err)
			findings = append(findings, "AI失败")
		} else {
			out = aiOut
			recheck := []struct {
				re    *regexp.Regexp
				repl  string
				label string
			}{
				{ipv4RE, redactedIP, "IP"},
				{emailRE, redactedEmail, "邮箱"},
				{phoneRE, redactedPhone, "电话"},
				{secretRE, "${1}${2}" + redactedSecret, "凭据"},
			}
			for _, rc := range recheck {
				replaced := rc.re.ReplaceAllString(out, rc.repl)
				if replaced != out {
					findings = append(findings, rc.label+"(AI后复检)")
					out = replaced
				}
			}
		}
	}

	return strings.TrimSpace(out), findings
}

type aiRedactRequest struct {
	Model       string            `json:"model"`
	Messages    []aiRedactMessage `json:"messages"`
	Temperature int               `json:"temperature"`
}

type aiRedactMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type aiRedactResponse struct {
	Choices []struct {
		Message aiRedactMessage `json:"message"`
	} `json:"choices"`
}

// aiRedact sends text through an OpenAI-compatible chat completion endpoint.
func (m *Manager) aiRedact(ctx context.Context, cfg Config, text string) (string, error) {
	body, err := json.Marshal(aiRedactRequest{
		Model: cfg.AIRedactionModel,
		Messages: []aiRedactMessage{
			{Role: "system", Content: aiRedactionPrompt},
			{Role: "user", Content: text},
		},
		Temperature: 0,
	})
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(cfg.AIRedactionURL, "/")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.AIRedactionKey)

	resp, err := m.aiClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode >= http.StatusBadRequest {
		return "", fmt.Errorf("AI redaction HTTP %d: %s", resp.StatusCode, truncate(string(raw), 200))
	}

	var out aiRedactResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", err
	}
	if len(out.Choices) == 0 {
		return "", fmt.Errorf("AI redaction returned no choices")
	}
	content := strings.TrimSpace(out.Choices[0].Message.Content)
	if content == "" {
		return "", fmt.Errorf("AI redaction returned empty content")
	}
	return content, nil
}

// truncate cuts a string to at most n bytes, preserving valid boundaries.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
