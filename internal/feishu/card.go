package feishu

import (
	"strings"

	nmodels "github.com/abhinavxd/libredesk/internal/notification/models"
)

const (
	cardBodyRunes = 400
	cardDivider   = "\n\n---\n\n"
)

type Card struct {
	Config   CardConfig `json:"config"`
	Header   CardHeader `json:"header"`
	Elements []any      `json:"elements"`
}

type CardConfig struct {
	WideScreenMode bool `json:"wide_screen_mode"`
}

type CardHeader struct {
	Title    CardText `json:"title"`
	Template string   `json:"template"`
}

type CardText struct {
	Tag     string `json:"tag"`
	Content string `json:"content"`
}

// BuildCard renders the interactive card sent to an agent's Feishu bot chat.
func BuildCard(title, body, linkURL, buttonText string, notificationType nmodels.NotificationType) Card {
	elements := make([]any, 0, 4)
	for i, part := range strings.Split(body, cardDivider) {
		if part == "" {
			continue
		}
		if i > 0 && len(elements) > 0 {
			elements = append(elements, map[string]any{"tag": "hr"})
		}
		elements = append(elements, map[string]any{
			"tag": "div",
			"text": map[string]any{
				"tag":     "lark_md",
				"content": truncateRunes(part, cardBodyRunes),
			},
		})
	}
	if linkURL != "" {
		elements = append(elements, map[string]any{
			"tag": "action",
			"actions": []any{map[string]any{
				"tag":  "button",
				"text": map[string]any{"tag": "plain_text", "content": buttonText},
				"type": "primary",
				"url":  linkURL,
			}},
		})
	}
	return Card{
		Config: CardConfig{WideScreenMode: true},
		Header: CardHeader{
			Title:    CardText{Tag: "plain_text", Content: title},
			Template: cardTemplate(notificationType),
		},
		Elements: elements,
	}
}

func cardTemplate(notificationType nmodels.NotificationType) string {
	switch notificationType {
	case nmodels.NotificationTypeAssignment:
		return "blue"
	case nmodels.NotificationTypeMention:
		return "orange"
	case nmodels.NotificationTypeSLAFirstResponseBreach,
		nmodels.NotificationTypeSLANextResponseBreach,
		nmodels.NotificationTypeSLAResolutionBreach:
		return "red"
	case nmodels.NotificationTypeSLAFirstResponseWarn,
		nmodels.NotificationTypeSLANextResponseWarn,
		nmodels.NotificationTypeSLAResolutionWarn:
		return "yellow"
	case nmodels.NotificationTypeNewReply,
		nmodels.NotificationTypeNewReplyParticipating,
		nmodels.NotificationTypeConversationReopened:
		return "green"
	case nmodels.NotificationTypeAutomation:
		return "purple"
	default:
		return "blue"
	}
}

func truncateRunes(text string, limit int) string {
	count := 0
	for index := range text {
		if count == limit {
			return text[:index] + "…"
		}
		count++
	}
	return text
}
