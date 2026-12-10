package integration

import (
	"context"
	"fmt"
	"html"
	"strings"
	"time"

	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/integration/models"
)

const outboundRedactionTimeout = 20 * time.Second

// OutboundRedaction applies the config loaded for one customer reply.
type OutboundRedaction struct {
	manager          *Manager
	conversationUUID string
	ctx              context.Context
	cancel           context.CancelFunc
	configs          []Config
}

// PrepareOutboundRedaction loads the matching integrations once so the reply
// body and its quoted history share one configuration lookup.
func (m *Manager) PrepareOutboundRedaction(ctx context.Context, conversationUUID string) (cmodels.OutboundRedaction, error) {
	rows, err := m.getConversationRedactionIntegrations(ctx, conversationUUID)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}

	configs := make([]Config, 0, len(rows))
	for _, row := range rows {
		cfg, err := m.configFromModel(row)
		if err != nil {
			return nil, err
		}
		configs = append(configs, cfg)
	}

	ctx, cancel := context.WithTimeout(ctx, outboundRedactionTimeout)
	return &OutboundRedaction{
		manager:          m,
		conversationUUID: conversationUUID,
		ctx:              ctx,
		cancel:           cancel,
		configs:          configs,
	}, nil
}

// Close releases the reply-wide timeout.
func (r *OutboundRedaction) Close() {
	r.cancel()
}

// RedactReply applies every matching instance's rules in order and writes at
// most one audit note for the reply.
func (r *OutboundRedaction) RedactReply(content string) string {
	redacted := content
	findings := []string{}
	aiRan := false
	for _, cfg := range r.configs {
		// Only the first AI-enabled instance runs the model; later instances
		// still contribute their rule-based redaction.
		if aiRan && cfg.AIRedactionEnabled {
			cfg.AIProviderID = 0
		}
		if cfg.AIRedactionEnabled && cfg.AIProviderID > 0 {
			aiRan = true
		}
		var applied []string
		redacted, applied = r.manager.redactText(r.ctx, cfg, redacted)
		findings = append(findings, applied...)
	}
	// A reply redacted down to nothing must not leave the customer with an
	// empty email; say that the content was removed instead of sending blank.
	if strings.TrimSpace(redacted) == "" && strings.TrimSpace(content) != "" {
		redacted = emptyRedactedComment
		findings = append(findings, fullyRedactedFinding)
	}
	if len(findings) > 0 {
		r.manager.auditOutboundRedaction(r.conversationUUID, findings)
	}
	return redacted
}

// RedactHistory applies the same instances' rules to quoted earlier replies.
// It skips the model so one reply makes at most one AI call, and it writes no
// audit note of its own.
func (r *OutboundRedaction) RedactHistory(content string) string {
	redacted := content
	for _, cfg := range r.configs {
		aiOn := cfg.AIRedactionEnabled && cfg.AIProviderID > 0
		if !cfg.RedactionEnabled && !aiOn {
			continue
		}
		redacted, _ = applyRedactionRules(cfg, redacted, !cfg.AIRedactionEnabled)
	}
	return redacted
}

func (m *Manager) getConversationRedactionIntegrations(ctx context.Context, conversationUUID string) ([]models.Integration, error) {
	rows := []models.Integration{}
	if err := m.q.GetConversationRedactionIntegrations.SelectContext(ctx, &rows, conversationUUID); err != nil {
		return nil, err
	}
	return rows, nil
}

// auditOutboundRedaction records the redaction on the conversation without
// exposing the removed values.
func (m *Manager) auditOutboundRedaction(conversationUUID string, findings []string) {
	actor, err := m.systemUser()
	if err != nil {
		m.lo.Error("error fetching system user for outbound redaction audit", "error", err)
		return
	}
	conv, err := m.convo.GetConversation(0, conversationUUID, "")
	if err != nil {
		m.lo.Error("error fetching conversation for outbound redaction audit", "conversation_uuid", conversationUUID, "error", err)
		return
	}

	hits := make([]string, 0, len(findings))
	aiFailed := false
	for _, finding := range findings {
		if finding == aiFailureFinding {
			aiFailed = true
			continue
		}
		hits = append(hits, finding)
	}

	var note string
	switch {
	case len(hits) > 0:
		note = fmt.Sprintf("内部审计：发送给客户的回复已脱敏（命中：%s）。", html.EscapeString(strings.Join(uniqueStrings(hits), ", ")))
		if aiFailed {
			note += "AI 脱敏失败，已按规则脱敏。"
		}
		m.addTags(conv, actor, []string{redactionTag})
	case aiFailed:
		note = "内部审计：发送给客户的回复未脱敏（AI 脱敏失败，规则无命中）。"
	default:
		return
	}
	if _, err := m.convo.SendRedactionAuditNote(actor.ID, conversationUUID, note); err != nil {
		m.lo.Error("error writing outbound redaction audit note", "conversation_uuid", conversationUUID, "error", err)
	}
}
