package classifier

import (
	"encoding/json"
	"fmt"
	"strings"

	amodels "github.com/abhinavxd/libredesk/internal/aiagent/models"
	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/lib/pq"
)

const (
	// maxPromptTags bounds the tag list sent as workspace context.
	maxPromptTags = 200
	// maxPromptTagListChars bounds the rendered tag list so a tag-heavy
	// workspace cannot crowd out the conversation in the prompt.
	maxPromptTagListChars = 2000
)

// Result is the parsed classification output: the routing the model picked
// from the workspace lists, plus its confidence and reason.
type Result struct {
	TeamID      int      `json:"team_id"`
	AssigneeID  int      `json:"assignee_id"`
	SLAPolicyID int      `json:"sla_policy_id"`
	PriorityID  int      `json:"priority_id"`
	Tags        []string `json:"tags"`
	Confidence  float64  `json:"confidence"`
	Reason      string   `json:"reason"`
}

type namedID struct {
	ID   int    `db:"id"`
	Name string `db:"name"`
}

// routingAgent is an enabled agent or support AI assistant the model may
// assign a conversation to, with its teams and current open conversation load.
type routingAgent struct {
	ID                 int           `db:"id"`
	Name               string        `db:"name"`
	UserType           string        `db:"user_type"`
	AvailabilityStatus string        `db:"availability_status"`
	TeamIDs            pq.Int64Array `db:"team_ids"`
	OpenCount          int           `db:"open_count"`
}

// promptContext is the workspace vocabulary a classification can choose from.
// The model may only return values listed here.
type promptContext struct {
	teams         []namedID
	slaPolicies   []namedID
	priorities    []namedID
	agents        []routingAgent
	availableTags []string
	humanOnly     bool
}

// loadPromptContext reads the teams, SLA policies, priorities and tags of the
// workspace. Lookup failures are logged and skipped: routing context improves
// the answer but must not fail a classification.
func (m *Manager) loadPromptContext() promptContext {
	var context promptContext
	if err := m.q.Teams.Select(&context.teams); err != nil {
		m.lo.Warn("error loading teams for classification prompt", "error", err)
	}
	if err := m.q.SLAPolicies.Select(&context.slaPolicies); err != nil {
		m.lo.Warn("error loading SLA policies for classification prompt", "error", err)
	}
	if err := m.q.Priorities.Select(&context.priorities); err != nil {
		m.lo.Warn("error loading priorities for classification prompt", "error", err)
	}

	tags := []string{}
	if err := m.q.TagNames.Select(&tags, maxPromptTags); err != nil {
		m.lo.Warn("error loading tag names for classification prompt", "error", err)
	}
	context.availableTags = tags

	agents := []routingAgent{}
	if err := m.q.Agents.Select(&agents); err != nil {
		m.lo.Warn("error loading agents for classification prompt", "error", err)
	}
	context.agents = agents
	return context
}

// validate drops ids and tags the model returned that are not in the workspace,
// so a hallucinated value never routes a conversation.
func (c promptContext) validate(result Result) Result {
	result.TeamID = validID(c.teams, result.TeamID)
	result.SLAPolicyID = validID(c.slaPolicies, result.SLAPolicyID)
	result.PriorityID = validID(c.priorities, result.PriorityID)
	result.AssigneeID = c.validAssignee(result.TeamID, result.AssigneeID)
	result.Tags = c.knownTags(result.Tags)
	return result
}

// validAssignee accepts an agent only when it is in the workspace list and, if
// a team was picked, belongs to that team. Support AI assistants are not team
// members, so any team or no team is allowed for them.
func (c promptContext) validAssignee(teamID, assigneeID int) int {
	for _, agent := range c.agents {
		if agent.ID != assigneeID {
			continue
		}
		if agent.UserType == umodels.UserTypeAIAssistant || teamID == 0 {
			return assigneeID
		}
		for _, id := range agent.TeamIDs {
			if int(id) == teamID {
				return assigneeID
			}
		}
		return 0
	}
	return 0
}

func validID(items []namedID, id int) int {
	for _, item := range items {
		if item.ID == id {
			return id
		}
	}
	return 0
}

func (c promptContext) knownTags(tags []string) []string {
	known := make(map[string]bool, len(c.availableTags))
	for _, tag := range c.availableTags {
		known[tag] = true
	}
	out := make([]string, 0, len(tags))
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if known[tag] {
			out = append(out, tag)
		}
	}
	return uniqueTags(out)
}

func nameOf(items []namedID, id int) string {
	for _, item := range items {
		if item.ID == id {
			return item.Name
		}
	}
	return ""
}

func agentName(agents []routingAgent, id int) string {
	for _, agent := range agents {
		if agent.ID == id {
			return agent.Name
		}
	}
	return ""
}

// renderList renders one workspace list as "id: name" lines.
func renderList(title string, items []namedID) string {
	var sb strings.Builder
	sb.WriteString(title)
	sb.WriteString(":\n")
	if len(items) == 0 {
		sb.WriteString("- none configured\n")
		return sb.String()
	}
	for _, item := range items {
		fmt.Fprintf(&sb, "- %d: %s\n", item.ID, item.Name)
	}
	return sb.String()
}

// renderAgents renders the assignable human agents with their teams and load,
// then the support AI assistants in their own group. Team names are used
// instead of ids so the model can match them to the team list.
func (c promptContext) renderAgents() string {
	var sb strings.Builder
	sb.WriteString("Agents:\n")
	humanCount := 0
	assistants := make([]routingAgent, 0)
	for _, agent := range c.agents {
		if agent.UserType == umodels.UserTypeAIAssistant {
			if !c.humanOnly {
				assistants = append(assistants, agent)
			}
			continue
		}
		humanCount++
		fmt.Fprintf(
			&sb,
			"- %d: %s (teams: %s; %s; %d open conversations)\n",
			agent.ID,
			agent.Name,
			c.teamNames(agent.TeamIDs),
			agent.AvailabilityStatus,
			agent.OpenCount,
		)
	}
	if humanCount == 0 {
		sb.WriteString("- none configured\n")
	}
	if len(assistants) == 0 {
		return sb.String()
	}
	sb.WriteString("Support AI assistants:\n")
	for _, assistant := range assistants {
		fmt.Fprintf(
			&sb,
			"- %d: %s (AI support assistant; replies automatically; not limited to a team; %d open conversations)\n",
			assistant.ID,
			assistant.Name,
			assistant.OpenCount,
		)
	}
	return sb.String()
}

func (c promptContext) teamNames(ids pq.Int64Array) string {
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		for _, team := range c.teams {
			if int64(team.ID) == id {
				names = append(names, team.Name)
				break
			}
		}
	}
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

func (c promptContext) availableTagsLine() string {
	if len(c.availableTags) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("Tags: ")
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

// buildSystemPrompt renders the assistant's extra instructions, the workspace
// lists the model may choose from, and the expected answer format.
func buildSystemPrompt(assistant amodels.Assistant, context promptContext) string {
	var sb strings.Builder

	instructions := strings.TrimSpace(assistant.Instructions)
	if instructions != "" {
		sb.WriteString(instructions)
		sb.WriteString("\n\n")
	}

	sb.WriteString("You classify a support conversation and route it to a team, an agent, an SLA policy, a priority and a set of tags. Choose only values from the lists below. Omit anything that does not clearly fit: use 0 for an id and an empty list for tags.\n\n")
	sb.WriteString(renderList("Teams", context.teams))
	sb.WriteString("\n")
	sb.WriteString(renderList("SLA policies", context.slaPolicies))
	sb.WriteString("\n")
	sb.WriteString(renderList("Priorities", context.priorities))
	sb.WriteString("\n")
	sb.WriteString(context.renderAgents())
	sb.WriteString("\n")
	if tags := context.availableTagsLine(); tags != "" {
		sb.WriteString(tags)
		sb.WriteString("\n")
	}
	sb.WriteString("Only use ids from the lists above and tag names from the tag list. Never invent a team, agent, policy, priority or tag.\n\n")
	if context.humanOnly {
		sb.WriteString("Assign the conversation only to a suitable human agent listed in Agents; the agent must belong to the chosen team. Do not assign the conversation to an AI assistant after a handoff. Use only ids listed above and never pick an agent that is not listed. Priority reflects how hard the conversation is: for a harder conversation prefer an available agent, and balance the load by preferring agents with fewer open conversations. Use 0 when no agent fits.\n\n")
	} else {
		sb.WriteString("Assign the conversation only to a suitable candidate listed in Agents or Support AI assistants; an agent in Agents must belong to the chosen team. Support AI assistants are not team members: pair one with any team, including team_id 0, and the conversation is handed to that assistant to reply automatically. Use only ids listed above and never pick an assistant that is not listed; classification assistants are never candidates. Priority reflects how hard the conversation is: for a harder conversation prefer an available agent, and balance the load by preferring agents with fewer open conversations. Use 0 when no agent fits.\n\n")
	}
	sb.WriteString("Answer with a single JSON object and nothing else, in this format:\n")
	sb.WriteString(`{"team_id": <id or 0>, "assignee_id": <id or 0>, "sla_policy_id": <id or 0>, "priority_id": <id or 0>, "tags": ["<tag>"], "confidence": <number between 0 and 1>, "reason": "<one short sentence>"}` + "\n")
	sb.WriteString("Use a confidence below 0.5 when a choice is a guess.\n")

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
