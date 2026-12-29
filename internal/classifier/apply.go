package classifier

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"strings"
	"time"

	aimodels "github.com/abhinavxd/libredesk/internal/ai/models"
	amodels "github.com/abhinavxd/libredesk/internal/aiagent/models"
	"github.com/abhinavxd/libredesk/internal/attachment"
	"github.com/abhinavxd/libredesk/internal/automation/models"
	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	statusmodels "github.com/abhinavxd/libredesk/internal/conversation/status/models"
	"github.com/abhinavxd/libredesk/internal/image"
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

	conv, err := m.convo.GetConversation(0, j.conversationUUID, "")
	if err != nil {
		return err
	}
	if j.afterHandoff && skipForHuman(conv) {
		return nil
	}
	attrs := conversationCustomAttributes(conv)
	force := j.force || j.afterHandoff
	if !force {
		// Already classified: the category has been applied, leave it alone.
		if _, ok := attrs[attrClassifiedAt]; ok {
			return nil
		}
		// An earlier rule or a manual assignment already routed this
		// conversation: leave it alone, unless this assistant is configured to
		// overwrite the existing routing. Checking the assignee as well as the
		// team covers an assistant assigned without a team. This deliberately
		// also covers the fallback team assigned by a low-confidence
		// classification.
		if !assistant.OverwriteExisting &&
			((conv.AssignedTeamID.Valid && conv.AssignedTeamID.Int > 0) || conv.AssignedUserID.Valid) {
			return nil
		}
	}

	content, images, latestMessageID := m.conversationContent(conv)
	if content == "" && len(images) == 0 {
		return fmt.Errorf("%w: conversation has no content to classify", errRetry)
	}
	if !force {
		// A low-confidence attempt is not a classification: retry once the
		// customer sends new content, but do not call the model again for the
		// same conversation state.
		if attempted, ok := attrInt64(attrs, attrAttemptedMessageID); ok && attempted >= latestMessageID {
			return nil
		}
	}

	workspace := m.loadPromptContext()
	if j.afterHandoff {
		workspace.humanOnly = true
		agents := make([]routingAgent, 0, len(workspace.agents))
		for _, agent := range workspace.agents {
			if agent.UserType != umodels.UserTypeAIAssistant {
				agents = append(agents, agent)
			}
		}
		workspace.agents = agents
	}
	result, err := m.classifyWithModel(ctx, assistant, workspace, conv, content, images)
	if err != nil {
		return fmt.Errorf("%w: %v", errRetry, err)
	}
	if j.afterHandoff {
		latest, err := m.convo.GetConversation(0, j.conversationUUID, "")
		if err != nil {
			return fmt.Errorf("%w: reloading conversation after classification: %v", errRetry, err)
		}
		if skipForHuman(latest) {
			return nil
		}
		conv = latest
	}

	return m.apply(assistant, conv, workspace, result, latestMessageID)
}

// skipForHuman reports whether a human has taken over or the conversation is
// no longer open, so an after-handoff classification must leave it alone.
func skipForHuman(conv cmodels.Conversation) bool {
	return conv.AssignedUserID.Valid ||
		conv.StatusCategory.String == statusmodels.CategoryWaiting ||
		conv.StatusCategory.String == statusmodels.CategoryResolved
}

// conversationContent returns the text and inline images of the conversation,
// preferring what the customer wrote. Outgoing messages are used when there is
// no inbound content yet, which is the normal case for agent-initiated
// conversations. It also returns the newest message ID, which identifies the
// content that was classified.
func (m *Manager) conversationContent(conv cmodels.Conversation) (string, []aimodels.ChatImage, int64) {
	messages, err := m.convo.GetAllConversationMessages(conv.UUID, boolPtr(false), nil, classifyMessageLimit)
	if err != nil {
		m.lo.Error("error reading conversation messages for classification", "conversation_uuid", conv.UUID, "error", err)
		return "", nil, 0
	}

	incoming := make([]string, 0, len(messages))
	outgoing := make([]string, 0, len(messages))
	var images []aimodels.ChatImage
	var incomingID, outgoingID int64
	for _, message := range messages {
		text := strings.TrimSpace(message.TextContent)
		if text == "" {
			text = strings.TrimSpace(message.Content)
		}
		if text == "" && message.Type == cmodels.MessageIncoming {
			text = m.imagePlaceholder(message.Attachments)
		}
		if text == "" {
			continue
		}
		if message.Type == cmodels.MessageIncoming {
			incoming = append(incoming, text)
			incomingID = max(incomingID, int64(message.ID))
			images = append(images, m.messageImages(message.Attachments)...)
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
	return truncateContent(content, maxClassificationContent), images, latestMessageID
}

func (m *Manager) messageImages(attachments attachment.Attachments) []aimodels.ChatImage {
	if m.media == nil || !m.ai.VisionEnabled() {
		return nil
	}
	images := make([]aimodels.ChatImage, 0, len(attachments))
	for _, att := range attachments {
		if len(images) >= maxClassificationImages {
			break
		}
		if !strings.HasPrefix(att.ContentType, "image/") {
			continue
		}
		blob, err := m.media.GetBlob(att.UUID)
		if err != nil {
			m.lo.Warn("error reading classification image", "uuid", att.UUID, "error", err)
			continue
		}
		data, mediaType, err := image.EncodeForLLM(blob)
		if err != nil {
			m.lo.Warn("error encoding classification image", "uuid", att.UUID, "error", err)
			continue
		}
		images = append(images, aimodels.ChatImage{MediaType: mediaType, Data: data})
	}
	return images
}

func (m *Manager) imagePlaceholder(attachments attachment.Attachments) string {
	for _, att := range attachments {
		if strings.HasPrefix(att.ContentType, "image/") {
			return "[Customer sent an image]"
		}
	}
	return ""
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

// classifyWithModel asks the model to classify the conversation and validates
// the answer against the workspace lists.
func (m *Manager) classifyWithModel(ctx context.Context, assistant amodels.Assistant, workspace promptContext, conv cmodels.Conversation, content string, images []aimodels.ChatImage) (Result, error) {
	raw, err := m.ai.CompletionRawWithImages(ctx, buildSystemPrompt(assistant, workspace), buildUserPrompt(conv, content), images)
	if err != nil {
		return Result{}, err
	}
	result, err := parseResult(raw)
	if err != nil {
		return Result{}, err
	}
	return workspace.validate(result), nil
}

// apply routes the conversation according to the classification result. The
// ai_classified_at marker is written only after every routing change succeeded,
// so a partial failure is retried instead of being recorded as classified.
//
// The model's team, SLA policy, priority and tags all come from the workspace
// lists; validate() has already dropped anything unknown. The non-force guard
// above only skips already classified or already routed conversations.
func (m *Manager) apply(assistant amodels.Assistant, conv cmodels.Conversation, workspace promptContext, result Result, latestMessageID int64) error {
	actor, err := m.users.GetSystemUser()
	if err != nil {
		return err
	}

	if result.Confidence < minConfidence(assistant) {
		return m.applyLowConfidence(assistant, conv, result, latestMessageID)
	}

	// Team first: it also applies the team SLA policy and clears the previous
	// agent when the team changes.
	teamChanged := result.TeamID > 0 && (!conv.AssignedTeamID.Valid || int(conv.AssignedTeamID.Int) != result.TeamID)
	if result.TeamID > 0 {
		if err := m.convo.UpdateConversationTeamAssignee(conv.UUID, result.TeamID, actor); err != nil {
			return fmt.Errorf("%w: assigning classification team: %v", errRetry, err)
		}
	}

	// Assign the agent after the team, since a team change clears the previous
	// one. A conversation already assigned to a human is only taken over when
	// the assistant overwrites existing settings, or when the team change just
	// cleared the previous assignee.
	assigneeAllowed := assistant.OverwriteExisting || !conv.AssignedUserID.Valid || teamChanged
	if result.AssigneeID > 0 && assigneeAllowed {
		// The agent can turn out unavailable between the prompt and the write
		// (for example away and reassigning under a workspace setting). That
		// must not discard the rest of the routing.
		if err := m.convo.UpdateConversationUserAssignee(conv.UUID, result.AssigneeID, actor); err != nil {
			m.lo.Warn("error assigning classification agent", "conversation_uuid", conv.UUID, "assignee_id", result.AssigneeID, "error", err)
			result.AssigneeID = 0
		}
	} else {
		// Do not report an agent the classification did not assign.
		result.AssigneeID = 0
	}

	// SLA override: the model's policy wins over the team policy.
	if result.SLAPolicyID > 0 {
		updated, err := m.convo.GetConversation(0, conv.UUID, "")
		if err != nil {
			return fmt.Errorf("%w: reading conversation for classification SLA: %v", errRetry, err)
		}
		if err := m.convo.ApplySLA(updated, result.SLAPolicyID, actor); err != nil {
			return fmt.Errorf("%w: applying classification SLA policy: %v", errRetry, err)
		}
	}

	if result.PriorityID > 0 {
		if err := m.convo.UpdateConversationPriority(conv.UUID, result.PriorityID, "", actor); err != nil {
			return fmt.Errorf("%w: applying classification priority: %v", errRetry, err)
		}
	}

	tags := uniqueTags(append(append([]string{}, result.Tags...), assistant.ClassificationTag))
	tagAction := models.ActionAddTags
	if assistant.OverwriteExisting {
		// Overwriting replaces the whole tag list, including clearing it when
		// the classification produced no tags.
		tagAction = models.ActionSetTags
	}
	if len(tags) > 0 || tagAction == models.ActionSetTags {
		if err := m.ensureTags(tags); err != nil {
			return fmt.Errorf("%w: creating classification tags: %v", errRetry, err)
		}
		if err := m.convo.SetConversationTags(conv.UUID, tagAction, tags, actor); err != nil {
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
		routingSummary(workspace, result, tags),
		result.Confidence,
		reasonSuffix(result.Reason),
	))

	m.lo.Info("classified conversation", "conversation_uuid", conv.UUID, "team_id", result.TeamID, "assignee_id", result.AssigneeID, "priority_id", result.PriorityID, "confidence", result.Confidence)
	return nil
}

// routingSummary renders the applied routing for the private note.
func routingSummary(workspace promptContext, result Result, tags []string) string {
	parts := make([]string, 0, 5)
	if name := nameOf(workspace.teams, result.TeamID); name != "" {
		parts = append(parts, "团队 "+name)
	}
	if label := assigneeLabel(workspace.agents, result.AssigneeID); label != "" {
		parts = append(parts, label)
	}
	if name := nameOf(workspace.slaPolicies, result.SLAPolicyID); name != "" {
		parts = append(parts, "SLA "+name)
	}
	if name := nameOf(workspace.priorities, result.PriorityID); name != "" {
		parts = append(parts, "优先级 "+name)
	}
	if len(tags) > 0 {
		parts = append(parts, "标签 "+strings.Join(tags, "、"))
	}
	if len(parts) == 0 {
		return "未做路由处理"
	}
	return strings.Join(parts, "；")
}

// assigneeLabel names the assignee with its role for the private note.
func assigneeLabel(agents []routingAgent, id int) string {
	for _, agent := range agents {
		if agent.ID != id {
			continue
		}
		if agent.UserType == umodels.UserTypeAIAssistant {
			return "客服助手 " + agent.Name
		}
		return "客服 " + agent.Name
	}
	return ""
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
