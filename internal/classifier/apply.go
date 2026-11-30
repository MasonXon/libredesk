package classifier

import (
	"context"
	"fmt"
	"strings"
	"time"

	amodels "github.com/abhinavxd/libredesk/internal/aiagent/models"
	"github.com/abhinavxd/libredesk/internal/automation/models"
	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
)

// classify runs the model over a conversation and applies the routing of the
// matched category.
func (m *Manager) classify(ctx context.Context, j job) error {
	assistant, err := m.assistants.GetAssistant(j.assistantID)
	if err != nil {
		return err
	}
	if assistant.Type != amodels.AssistantTypeClassification {
		return fmt.Errorf("assistant %d is not a classification assistant", j.assistantID)
	}
	if !assistant.Enabled {
		return nil
	}
	categories := amodels.ParseCategories(assistant.ClassificationCategories)
	if len(categories) == 0 {
		return fmt.Errorf("classification assistant %d has no categories", j.assistantID)
	}

	conv, err := m.convo.GetConversation(0, j.conversationUUID, "")
	if err != nil {
		return err
	}
	if !j.force {
		if _, ok := conversationCustomAttributes(conv)[attrClassifiedAt]; ok {
			return nil
		}
		// An earlier rule already routed this conversation: leave it alone.
		if conv.AssignedTeamID.Valid && conv.AssignedTeamID.Int > 0 {
			return nil
		}
	}

	content := m.conversationContent(conv)
	if content == "" {
		return fmt.Errorf("%w: conversation has no content to classify", errRetry)
	}

	result, err := m.classifyWithModel(ctx, assistant, categories, conv, content)
	if err != nil {
		return fmt.Errorf("%w: %v", errRetry, err)
	}

	return m.apply(assistant, conv, categories, result)
}

// conversationContent returns the text of the conversation, preferring what the
// customer wrote. Outgoing messages are used when there is no inbound text yet,
// which is the normal case for agent-initiated conversations.
func (m *Manager) conversationContent(conv cmodels.Conversation) string {
	messages, err := m.convo.GetAllConversationMessages(conv.UUID, boolPtr(false), nil, 10)
	if err != nil {
		m.lo.Error("error reading conversation messages for classification", "conversation_uuid", conv.UUID, "error", err)
		return ""
	}

	incoming := make([]string, 0, len(messages))
	outgoing := make([]string, 0, len(messages))
	for _, message := range messages {
		text := strings.TrimSpace(message.TextContent)
		if text == "" {
			text = strings.TrimSpace(message.Content)
		}
		if text == "" {
			continue
		}
		if message.Type == cmodels.MessageIncoming {
			incoming = append(incoming, text)
			continue
		}
		outgoing = append(outgoing, text)
	}

	if len(incoming) > 0 {
		return strings.Join(incoming, "\n\n")
	}
	return strings.Join(outgoing, "\n\n")
}

// classifyWithModel asks the model to pick a category for the conversation.
func (m *Manager) classifyWithModel(ctx context.Context, assistant amodels.Assistant, categories []amodels.Category, conv cmodels.Conversation, content string) (Result, error) {
	raw, err := m.ai.CompletionRaw(ctx, buildSystemPrompt(assistant, categories), buildUserPrompt(conv, content))
	if err != nil {
		return Result{}, err
	}
	return parseResult(raw)
}

// apply routes the conversation according to the classification result.
func (m *Manager) apply(assistant amodels.Assistant, conv cmodels.Conversation, categories []amodels.Category, result Result) error {
	actor, err := m.users.GetSystemUser()
	if err != nil {
		return err
	}

	category := matchCategory(categories, result.Category)
	if category == nil || result.Confidence < minConfidence(assistant) {
		return m.applyLowConfidence(assistant, conv, result)
	}

	// Team first: it also applies the team SLA policy.
	if category.TeamID > 0 {
		if err := m.convo.UpdateConversationTeamAssignee(conv.UUID, category.TeamID, actor); err != nil {
			m.lo.Error("error assigning classification team", "conversation_uuid", conv.UUID, "team_id", category.TeamID, "error", err)
		}
	}

	// SLA override: the category policy wins over the team policy.
	if category.SLAPolicyID > 0 {
		updated, err := m.convo.GetConversation(0, conv.UUID, "")
		if err != nil {
			m.lo.Error("error reading conversation before applying SLA", "conversation_uuid", conv.UUID, "error", err)
		} else if err := m.convo.ApplySLA(updated, category.SLAPolicyID, actor); err != nil {
			m.lo.Error("error applying classification SLA policy", "conversation_uuid", conv.UUID, "sla_policy_id", category.SLAPolicyID, "error", err)
		}
	}

	if category.PriorityID > 0 {
		if err := m.convo.UpdateConversationPriority(conv.UUID, category.PriorityID, "", actor); err != nil {
			m.lo.Error("error applying classification priority", "conversation_uuid", conv.UUID, "priority_id", category.PriorityID, "error", err)
		}
	}

	tags := uniqueTags(append(append([]string{}, category.Tags...), assistant.ClassificationTag))
	if len(tags) > 0 {
		if err := m.ensureTags(tags); err != nil {
			m.lo.Error("error creating classification tags", "conversation_uuid", conv.UUID, "error", err)
		} else if err := m.convo.SetConversationTags(conv.UUID, models.ActionAddTags, tags, actor); err != nil {
			m.lo.Error("error tagging classified conversation", "conversation_uuid", conv.UUID, "error", err)
		} else if m.issues != nil {
			// Mirror the classification on the linked GitLab/GitHub issue.
			if err := m.issues.PushConversationLabels(conv.UUID); err != nil {
				m.lo.Error("error pushing classification labels to the issue tracker", "conversation_uuid", conv.UUID, "error", err)
			}
		}
	}

	if err := m.mergeCustomAttributes(conv, map[string]any{
		attrCategory:     category.Key,
		attrConfidence:   result.Confidence,
		attrReason:       result.Reason,
		attrClassifiedAt: time.Now().UTC().Format(time.RFC3339),
		attrAssistantID:  assistant.ID,
	}); err != nil {
		m.lo.Error("error storing classification attributes", "conversation_uuid", conv.UUID, "error", err)
	}

	m.addPrivateNote(actor, conv, fmt.Sprintf(
		"AI 分类结果：%s（置信度 %.2f）%s",
		category.Key,
		result.Confidence,
		reasonSuffix(result.Reason),
	))

	m.lo.Info("classified conversation", "conversation_uuid", conv.UUID, "category", category.Key, "confidence", result.Confidence)
	return nil
}

// applyLowConfidence records the attempt and, when configured, routes the
// conversation to the fallback team.
func (m *Manager) applyLowConfidence(assistant amodels.Assistant, conv cmodels.Conversation, result Result) error {
	actor, err := m.users.GetSystemUser()
	if err != nil {
		return err
	}

	fallback := assistant.LowConfidenceAction == amodels.LowConfidenceFallback
	if fallback && assistant.FallbackTeamID.Valid && assistant.FallbackTeamID.Int > 0 {
		if err := m.convo.UpdateConversationTeamAssignee(conv.UUID, assistant.FallbackTeamID.Int, actor); err != nil {
			m.lo.Error("error assigning fallback team", "conversation_uuid", conv.UUID, "team_id", assistant.FallbackTeamID.Int, "error", err)
		}
	}

	if err := m.mergeCustomAttributes(conv, map[string]any{
		attrConfidence:   result.Confidence,
		attrReason:       result.Reason,
		attrClassifiedAt: time.Now().UTC().Format(time.RFC3339),
		attrAssistantID:  assistant.ID,
	}); err != nil {
		m.lo.Error("error storing classification attributes", "conversation_uuid", conv.UUID, "error", err)
	}

	fallbackText := "未做路由处理"
	if fallback && assistant.FallbackTeamID.Valid && assistant.FallbackTeamID.Int > 0 {
		fallbackText = "已转交兜底团队"
	}
	m.addPrivateNote(actor, conv, fmt.Sprintf(
		"AI 分类未匹配到分类（置信度 %.2f），%s",
		result.Confidence,
		fallbackText,
	))

	m.lo.Info("skipped classification, confidence too low", "conversation_uuid", conv.UUID, "confidence", result.Confidence)
	return nil
}

// minConfidence returns the assistant's confidence threshold.
func minConfidence(assistant amodels.Assistant) float64 {
	if assistant.MinConfidence <= 0 {
		return amodels.DefaultMinConfidence
	}
	return assistant.MinConfidence
}

// addPrivateNote records the classification outcome on the conversation.
func (m *Manager) addPrivateNote(actor umodels.User, conv cmodels.Conversation, content string) {
	if _, err := m.convo.SendPrivateNote(nil, actor.ID, conv.UUID, content, nil); err != nil {
		m.lo.Error("error adding classification note", "conversation_uuid", conv.UUID, "error", err)
	}
}

// matchCategory finds the category matching the model answer.
func matchCategory(categories []amodels.Category, key string) *amodels.Category {
	if key == "" || strings.EqualFold(key, unknownCategory) {
		return nil
	}
	for i := range categories {
		if strings.EqualFold(categories[i].Key, key) {
			return &categories[i]
		}
	}
	return nil
}

// uniqueTags trims, drops empties and dedupes tags, keeping order.
func uniqueTags(tags []string) []string {
	out := make([]string, 0, len(tags))
	seen := make(map[string]bool, len(tags))
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		key := strings.ToLower(tag)
		if tag == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, tag)
	}
	return out
}

// reasonSuffix renders the reason of the classification for the note.
func reasonSuffix(reason string) string {
	if reason == "" {
		return ""
	}
	return "\n理由：" + reason
}
