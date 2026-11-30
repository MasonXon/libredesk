package classifier

import (
	"encoding/json"
	"fmt"
	"strings"

	amodels "github.com/abhinavxd/libredesk/internal/aiagent/models"
	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
)

// unknownCategory is the key the model answers with when no category fits.
const unknownCategory = "none"

// Result is the parsed classification output.
type Result struct {
	Category   string  `json:"category"`
	Confidence float64 `json:"confidence"`
	Reason     string  `json:"reason"`
}

// buildSystemPrompt renders the classification instructions and the category list.
func buildSystemPrompt(assistant amodels.Assistant, categories []amodels.Category) string {
	var sb strings.Builder

	instructions := strings.TrimSpace(assistant.Instructions)
	if instructions != "" {
		sb.WriteString(instructions)
		sb.WriteString("\n\n")
	}

	sb.WriteString("You classify support conversations. Pick exactly one category key from the list below that best matches the customer's request. If none of them fits, answer with the key \"")
	sb.WriteString(unknownCategory)
	sb.WriteString("\".\n\nCategories:\n")
	for _, category := range categories {
		sb.WriteString("- ")
		sb.WriteString(category.Key)
		if description := strings.TrimSpace(category.Description); description != "" {
			sb.WriteString(": ")
			sb.WriteString(description)
		}
		sb.WriteString("\n")
	}

	sb.WriteString("\nAnswer with a single JSON object and nothing else, in this format:\n")
	sb.WriteString(`{"category": "<key>", "confidence": <number between 0 and 1>, "reason": "<one short sentence>"}` + "\n")
	sb.WriteString("Use a confidence below 0.5 when the category is a guess, and never invent a category key.\n")

	return sb.String()
}

// buildUserPrompt renders the conversation content sent to the model.
func buildUserPrompt(conv cmodels.Conversation, content string) string {
	var sb strings.Builder

	if subject := strings.TrimSpace(conv.Subject.String); subject != "" {
		sb.WriteString("Subject: ")
		sb.WriteString(subject)
		sb.WriteString("\n")
	}
	if ref := strings.TrimSpace(conv.ReferenceNumber); ref != "" {
		sb.WriteString("Reference: ")
		sb.WriteString(ref)
		sb.WriteString("\n")
	}
	sb.WriteString("\nConversation:\n")
	sb.WriteString(content)

	return sb.String()
}

// parseResult extracts the first complete JSON object from the model output,
// tolerating prose or a markdown code fence around it.
func parseResult(raw string) (Result, error) {
	object, ok := firstJSONObject(stripCodeFence(strings.TrimSpace(raw)))
	if !ok {
		return Result{}, fmt.Errorf("no JSON object in classification output")
	}

	var result Result
	if err := json.Unmarshal([]byte(object), &result); err != nil {
		return Result{}, fmt.Errorf("decoding classification output: %w", err)
	}

	result.Category = strings.TrimSpace(result.Category)
	result.Reason = strings.TrimSpace(result.Reason)
	if result.Confidence < 0 {
		result.Confidence = 0
	}
	if result.Confidence > 1 {
		result.Confidence = 1
	}
	return result, nil
}

// firstJSONObject returns the first balanced {...} block, ignoring braces that
// appear inside JSON strings.
func firstJSONObject(text string) (string, bool) {
	depth := 0
	start := -1
	inString := false
	escaped := false

	for i, r := range text {
		if inString {
			switch {
			case escaped:
				escaped = false
			case r == '\\':
				escaped = true
			case r == '"':
				inString = false
			}
			continue
		}

		switch r {
		case '"':
			inString = true
		case '{':
			if depth == 0 {
				start = i
			}
			depth++
		case '}':
			if depth == 0 {
				continue
			}
			depth--
			if depth == 0 && start >= 0 {
				return text[start : i+1], true
			}
		}
	}
	return "", false
}

// stripCodeFence removes a markdown code fence around the answer, if present.
func stripCodeFence(text string) string {
	start := strings.Index(text, "```")
	if start < 0 {
		return text
	}
	rest := text[start+3:]
	if idx := strings.IndexByte(rest, '\n'); idx >= 0 {
		rest = rest[idx+1:]
	}
	if end := strings.Index(rest, "```"); end >= 0 {
		rest = rest[:end]
	}
	return strings.TrimSpace(rest)
}
