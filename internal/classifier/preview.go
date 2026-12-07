package classifier

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	amodels "github.com/abhinavxd/libredesk/internal/aiagent/models"
	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
)

// PreviewResult is the routing a sample message would get without touching a
// conversation.
type PreviewResult struct {
	TeamID        int      `json:"team_id"`
	TeamName      string   `json:"team_name,omitempty"`
	AssigneeID    int      `json:"assignee_id"`
	AssigneeName  string   `json:"assignee_name,omitempty"`
	SLAPolicyID   int      `json:"sla_policy_id"`
	SLAPolicyName string   `json:"sla_policy_name,omitempty"`
	PriorityID    int      `json:"priority_id"`
	PriorityName  string   `json:"priority_name,omitempty"`
	Tags          []string `json:"tags"`
	Confidence    float64  `json:"confidence"`
	Reason        string   `json:"reason"`
	Matched       bool     `json:"matched"`
}

// Preview classifies a sample message with the given assistant and reports what
// would be applied. It has no side effects.
func (m *Manager) Preview(ctx context.Context, assistantID int, message string) (PreviewResult, error) {
	message = strings.TrimSpace(message)
	if message == "" {
		return PreviewResult{}, fmt.Errorf("empty message")
	}

	assistant, err := m.assistants.GetAssistant(assistantID)
	if err != nil {
		return PreviewResult{}, err
	}
	if assistant.Type != amodels.AssistantTypeClassification {
		return PreviewResult{}, fmt.Errorf("assistant %d is not a classification assistant", assistantID)
	}
	workspace := m.loadPromptContext()
	result, err := m.classifyWithModel(ctx, assistant, workspace, cmodels.Conversation{}, message, nil)
	if err != nil {
		return PreviewResult{}, err
	}

	return PreviewResult{
		TeamID:        result.TeamID,
		TeamName:      nameOf(workspace.teams, result.TeamID),
		AssigneeID:    result.AssigneeID,
		AssigneeName:  agentName(workspace.agents, result.AssigneeID),
		SLAPolicyID:   result.SLAPolicyID,
		SLAPolicyName: nameOf(workspace.slaPolicies, result.SLAPolicyID),
		PriorityID:    result.PriorityID,
		PriorityName:  nameOf(workspace.priorities, result.PriorityID),
		Tags:          result.Tags,
		Confidence:    result.Confidence,
		Reason:        result.Reason,
		Matched:       result.Confidence >= minConfidence(assistant),
	}, nil
}

// ResolveAssistant returns the assistant to use for a manual reclassification.
// It falls back to the assistant that classified the conversation last, then to
// the only enabled classification assistant.
func (m *Manager) ResolveAssistant(conversationUUID string, requested int) (int, error) {
	if requested > 0 {
		return requested, nil
	}

	if conv, err := m.convo.GetConversation(0, conversationUUID, ""); err == nil {
		if id := attrInt(conversationCustomAttributes(conv)[attrAssistantID]); id > 0 {
			return id, nil
		}
	}

	assistants, err := m.assistants.GetAssistants()
	if err != nil {
		return 0, err
	}
	enabled := make([]amodels.Assistant, 0, len(assistants))
	for _, assistant := range assistants {
		if assistant.Enabled && assistant.Type == amodels.AssistantTypeClassification {
			enabled = append(enabled, assistant)
		}
	}
	if len(enabled) == 1 {
		return enabled[0].ID, nil
	}
	return 0, ErrNoAssistant
}

// attrInt reads an integer stored in a decoded JSON attribute.
func attrInt(value any) int {
	switch v := value.(type) {
	case float64:
		return int(v)
	case int:
		return v
	case json.Number:
		n, err := v.Int64()
		if err != nil {
			return 0
		}
		return int(n)
	}
	return 0
}
