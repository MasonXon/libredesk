package classifier

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"strings"
	"time"

	amodels "github.com/abhinavxd/libredesk/internal/aiagent/models"
	"github.com/abhinavxd/libredesk/internal/automation/models"
	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
)

// maxNoteReasonRunes bounds the model's reason in a private note: it is free
// text and must not dominate the conversation or the note payload.
const maxNoteReasonRunes = 500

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
	attrs := conversationCustomAttributes(conv)
	if !j.force {
		// Already classified: the category has been applied, leave it alone.
		if _, ok := attrs[attrClassifiedAt]; ok {
			return nil
		}
		// An earlier rule already routed this conversation: leave it alone.
		// This deliberately also covers the fallback team assigned by a
		// low-confidence classification: like any team assignment it blocks
		// further automatic reclassification.
		if conv.AssignedTeamID.Valid && conv.AssignedTeamID.Int > 0 {
			return nil
		}
	}

	content, latestMessageID := m.conversationContent(conv)
	if content == "" {
		return fmt.Errorf("%w: conversation has no content to classify", errRetry)
	}
	if !j.force {
		// A low-confidence attempt is not a classification: retry once the
		// customer sends new content, but do not call the model again for the
		// same conversation state.
		if attempted, ok := attrInt64(attrs, attrAttemptedMessageID); ok && attempted >= latestMessageID {
			return nil
		}
	}

	result, err := m.classifyWithModel(ctx, assistant, categories, conv, content)
	if err != nil {
		return fmt.Errorf("%w: %v", errRetry, err)
	}

	return m.apply(assistant, conv, categories, result, latestMessageID)
}

// conversationContent returns the text of the conversation, preferring what the
// customer wrote. Outgoing messages are used when there is no inbound text yet,
// which is the normal case for agent-initiated conversations. It also returns
// the newest message ID, which identifies the content that was classified.
func (m *Manager) conversationContent(conv cmodels.Conversation) (string, int64) {
	messages, err := m.convo.GetAllConversationMessages(conv.UUID, boolPtr(false), nil, classifyMessageLimit)
	if err != nil {
		m.lo.Error("error reading conversation messages for classification", "conversation_uuid", conv.UUID, "error", err)
		return "", 0
	}

	incoming := make([]string, 0, len(messages))
	outgoing := make([]string, 0, len(messages))
	var incomingID, outgoingID int64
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
			incomingID = max(incomingID, int64(message.ID))
			continue
		}
		outgoing = append(outgoing, text)
		outgoingID = max(outgoingID, int64(message.ID))
	}

	// The returned ID identifies the newest message that actually shaped the
	// content, so agent replies alone do not make an attempt look stale.
	content := strings.Join(outgoing, "\n\n")
	latestMessageID := outgoingID
	if len(incoming) > 0 {
		content = strings.Join(incoming, "\n\n")
		latestMessageID = incomingID
	}
	return truncateContent(content, maxClassificationContent), latestMessageID
}

// truncateContent caps the text sent to the model so a long thread cannot
// blow up the prompt.
func truncateContent(content string, limit int) string {
	runes := []rune(content)
	if len(runes) <= limit {
		return content
	}
	return string(runes[:limit])
}

// attrInt64 reads an integer custom attribute stored as a JSON number.
func attrInt64(attrs map[string]any, key string) (int64, bool) {
	switch value := attrs[key].(type) {
	case float64:
		return int64(value), true
	case int64:
		return value, true
	case int:
		return int64(value), true
	case json.Number:
		n, err := value.Int64()
		if err != nil {
			return 0, false
		}
		return n, true
	}
	return 0, false
}

// classifyWithModel asks the model to pick a category for the conversation.
func (m *Manager) classifyWithModel(ctx context.Context, assistant amodels.Assistant, categories []amodels.Category, conv cmodels.Conversation, content string) (Result, error) {
	promptContext := m.loadPromptContext(categories)
	raw, err := m.ai.CompletionRaw(ctx, buildSystemPrompt(assistant, categories, promptContext), buildUserPrompt(conv, content))
	if err != nil {
		return Result{}, err
	}
	return parseResult(raw)
}

// apply routes the conversation according to the classification result. The
// ai_classified_at marker is written only after every routing change succeeded,
// so a partial failure is retried instead of being recorded as classified.
//
// A matched category always overrides the SLA policy and priority, and appends
// its tags: the rule author opted into that by wiring the classifier in. The
// non-force guard above only skips already classified or already routed
// conversations.
func (m *Manager) apply(assistant amodels.Assistant, conv cmodels.Conversation, categories []amodels.Category, result Result, latestMessageID int64) error {
	actor, err := m.users.GetSystemUser()
	if err != nil {
		return err
	}

	category := matchCategory(categories, result.Category)
	if category == nil || result.Confidence < minConfidence(assistant) {
		return m.applyLowConfidence(assistant, conv, result, latestMessageID)
	}

	// Team first: it also applies the team SLA policy.
	if category.TeamID > 0 {
		if err := m.convo.UpdateConversationTeamAssignee(conv.UUID, category.TeamID, actor); err != nil {
			return fmt.Errorf("%w: assigning classification team: %v", errRetry, err)
		}
	}

	// SLA override: the category policy wins over the team policy.
	if category.SLAPolicyID > 0 {
		updated, err := m.convo.GetConversation(0, conv.UUID, "")
		if err != nil {
			return fmt.Errorf("%w: reading conversation for classification SLA: %v", errRetry, err)
		}
		if err := m.convo.ApplySLA(updated, category.SLAPolicyID, actor); err != nil {
			return fmt.Errorf("%w: applying classification SLA policy: %v", errRetry, err)
		}
	}

	if category.PriorityID > 0 {
		if err := m.convo.UpdateConversationPriority(conv.UUID, category.PriorityID, "", actor); err != nil {
			return fmt.Errorf("%w: applying classification priority: %v", errRetry, err)
		}
	}

	tags := uniqueTags(append(append([]string{}, category.Tags...), assistant.ClassificationTag))
	if len(tags) > 0 {
		if err := m.ensureTags(tags); err != nil {
			return fmt.Errorf("%w: creating classification tags: %v", errRetry, err)
		}
		if err := m.convo.SetConversationTags(conv.UUID, models.ActionAddTags, tags, actor); err != nil {
			return fmt.Errorf("%w: tagging classified conversation: %v", errRetry, err)
		}
		if m.issues != nil {
			// Mirror the classification on the linked GitLab/GitHub issue. The
			// issue tracker is external, so a failure here must not undo a
			// successful classification.
			if err := m.issues.PushConversationLabels(conv.UUID); err != nil {
				m.lo.Error("error pushing classification labels to the issue tracker", "conversation_uuid", conv.UUID, "error", err)
			}
		}
	}

	if err := m.mergeCustomAttributes(conv, map[string]any{
		attrCategory:           category.Key,
		attrConfidence:         result.Confidence,
		attrReason:             result.Reason,
		attrClassifiedAt:       time.Now().UTC().Format(time.RFC3339),
		attrAssistantID:        assistant.ID,
		attrAttemptedAt:        time.Now().UTC().Format(time.RFC3339),
		attrAttemptedMessageID: latestMessageID,
	}); err != nil {
		return fmt.Errorf("%w: storing classification attributes: %v", errRetry, err)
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
// conversation to the fallback team. It deliberately does not write
// ai_classified_at: the conversation is not classified, and new customer
// content may still produce a confident match later. attrAttemptedMessageID
// bounds the retry to once per conversation state.
func (m *Manager) applyLowConfidence(assistant amodels.Assistant, conv cmodels.Conversation, result Result, latestMessageID int64) error {
	actor, err := m.users.GetSystemUser()
	if err != nil {
		return err
	}

	fallback := assistant.LowConfidenceAction == amodels.LowConfidenceFallback && assistant.FallbackTeamID.Valid && assistant.FallbackTeamID.Int > 0
	if fallback {
		if err := m.convo.UpdateConversationTeamAssignee(conv.UUID, assistant.FallbackTeamID.Int, actor); err != nil {
			return fmt.Errorf("%w: assigning fallback team: %v", errRetry, err)
		}
	}

	if err := m.mergeCustomAttributes(conv, map[string]any{
		attrConfidence:         result.Confidence,
		attrReason:             result.Reason,
		attrAssistantID:        assistant.ID,
		attrAttemptedAt:        time.Now().UTC().Format(time.RFC3339),
		attrAttemptedMessageID: latestMessageID,
	}); err != nil {
		return fmt.Errorf("%w: storing classification attributes: %v", errRetry, err)
	}

	fallbackText := "未做路由处理"
	if fallback {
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
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return ""
	}
	// The reason is model output derived from customer content, so trim it and
	// escape it before it becomes note HTML; not every consumer of the note
	// sanitises it.
	if runes := []rune(reason); len(runes) > maxNoteReasonRunes {
		reason = string(runes[:maxNoteReasonRunes]) + "…"
	}
	return "\n理由：" + html.EscapeString(reason)
}
