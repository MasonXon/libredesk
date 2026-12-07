package classifier

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	amodels "github.com/abhinavxd/libredesk/internal/aiagent/models"
	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
)

// unknownCategory is the key the model answers with when no category fits.
const unknownCategory = "none"

const (
	// maxPromptTags bounds the tag list sent as workspace context.
	maxPromptTags = 200
	// maxPromptTagListChars bounds the rendered tag list so a tag-heavy
	// workspace cannot crowd out the conversation in the prompt.
	maxPromptTagListChars = 2000
)

// Result is the parsed classification output.
type Result struct {
	Category   string  `json:"category"`
	Confidence float64 `json:"confidence"`
	Reason     string  `json:"reason"`
}

type namedID struct {
	ID   int    `db:"id"`
	Name string `db:"name"`
}

// promptContext carries the instance names behind a category's routing IDs.
// The model only answers with a category key; the names help it understand what
// each category is for, and the tag list shows the workspace vocabulary.
type promptContext struct {
	teamNames     map[int]string
	slaNames      map[int]string
	priorityNames map[int]string
	availableTags []string
}

// loadPromptContext resolves the names referenced by the categories. Lookup
// failures are logged and skipped: routing context improves the answer but must
// not fail a classification.
func (m *Manager) loadPromptContext(categories []amodels.Category) promptContext {
	teamIDs := []int{}
	slaIDs := []int{}
	priorityIDs := []int{}
	for _, category := range categories {
		if category.TeamID > 0 {
			teamIDs = append(teamIDs, category.TeamID)
		}
		if category.SLAPolicyID > 0 {
			slaIDs = append(slaIDs, category.SLAPolicyID)
		}
		if category.PriorityID > 0 {
			priorityIDs = append(priorityIDs, category.PriorityID)
		}
	}

	context := promptContext{
		teamNames:     m.resolveNames(m.q.TeamNames, teamIDs, "teams"),
		slaNames:      m.resolveNames(m.q.SLAPolicyNames, slaIDs, "SLA policies"),
		priorityNames: m.resolveNames(m.q.PriorityNames, priorityIDs, "priorities"),
	}

	tags := []string{}
	if err := m.q.TagNames.Select(&tags, maxPromptTags); err != nil {
		m.lo.Warn("error loading tag names for classification prompt", "error", err)
	}
	context.availableTags = tags
	return context
}

func (m *Manager) resolveNames(stmt *sqlx.Stmt, ids []int, label string) map[int]string {
	names := map[int]string{}
	if len(ids) == 0 {
		return names
	}
	rows := []namedID{}
	if err := stmt.Select(&rows, pq.Array(ids)); err != nil {
		m.lo.Warn("error loading names for classification prompt", "kind", label, "error", err)
		return names
	}
	for _, row := range rows {
		names[row.ID] = row.Name
	}
	return names
}

// describeCategory renders one category with its configured routing targets.
func (c promptContext) describeCategory(category amodels.Category) string {
	var sb strings.Builder
	sb.WriteString("- ")
	sb.WriteString(category.Key)
	if description := strings.TrimSpace(category.Description); description != "" {
		sb.WriteString(": ")
		sb.WriteString(description)
	}

	targets := []string{}
	if name := c.teamNames[category.TeamID]; name != "" {
		targets = append(targets, "team: "+name)
	}
	if name := c.slaNames[category.SLAPolicyID]; name != "" {
		targets = append(targets, "SLA: "+name)
	}
	if name := c.priorityNames[category.PriorityID]; name != "" {
		targets = append(targets, "priority: "+name)
	}
	if len(category.Tags) > 0 {
		targets = append(targets, "tags: "+strings.Join(category.Tags, ", "))
	}
	if len(targets) > 0 {
		sb.WriteString(" (")
		sb.WriteString(strings.Join(targets, "; "))
		sb.WriteString(")")
	}
	return sb.String()
}

func (c promptContext) availableTagsLine() string {
	if len(c.availableTags) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("Available tags in this workspace: ")
	written := 0
	for index, tag := range c.availableTags {
		part := tag
		if index > 0 {
			part = ", " + tag
		}
		if written+len(part) > maxPromptTagListChars {
			sb.WriteString(", …")
			break
		}
		sb.WriteString(part)
		written += len(part)
	}
	sb.WriteString(".\n")
	return sb.String()
}

// buildSystemPrompt renders the classification instructions, the category list
// with their routing targets, and the workspace tag vocabulary.
func buildSystemPrompt(assistant amodels.Assistant, categories []amodels.Category, context promptContext) string {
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
		sb.WriteString(context.describeCategory(category))
		sb.WriteString("\n")
	}

	sb.WriteString("\n")
	if tags := context.availableTagsLine(); tags != "" {
		sb.WriteString(tags)
		sb.WriteString("\n")
	}
	sb.WriteString("The routing targets in brackets are context for your choice only; do not include them in the answer.\n\n")
	sb.WriteString("Answer with a single JSON object and nothing else, in this format:\n")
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
