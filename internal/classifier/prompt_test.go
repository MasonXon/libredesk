package classifier

import (
	"strings"
	"testing"

	"github.com/zerodha/logf"

	amodels "github.com/abhinavxd/libredesk/internal/aiagent/models"
	"github.com/abhinavxd/libredesk/internal/testutil"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/lib/pq"
)

func TestParseResult(t *testing.T) {
	tests := []struct {
		name         string
		input        string
		wantTeam     int
		wantAssignee int
		wantTags     []string
		wantConf     float64
		wantReason   string
		wantErr      bool
	}{
		{
			name:         "plain json",
			input:        `{"team_id": 3, "assignee_id": 9, "sla_policy_id": 0, "priority_id": 2, "tags": ["invoice"], "confidence": 0.82, "reason": "billing request"}`,
			wantTeam:     3,
			wantAssignee: 9,
			wantTags:     []string{"invoice"},
			wantConf:     0.82,
			wantReason:   "billing request",
		},
		{
			name:     "code fenced",
			input:    "```json\n{\"team_id\": 0, \"tags\": [], \"confidence\": 0.7}\n```",
			wantConf: 0.7,
		},
		{
			name:       "surrounded by prose",
			input:      `I think: {"team_id": 1, "confidence": 0.4, "reason": "maybe"} done`,
			wantTeam:   1,
			wantConf:   0.4,
			wantReason: "maybe",
		},
		{
			name:     "confidence is clamped",
			input:    `{"team_id": 0, "confidence": 1.7}`,
			wantConf: 1,
		},
		{
			name:       "braces inside a string",
			input:      `{"team_id": 2, "confidence": 0.9, "reason": "error {code} in logs"}`,
			wantTeam:   2,
			wantConf:   0.9,
			wantReason: "error {code} in logs",
		},
		{
			name:    "no json",
			input:   "sorry, I cannot help with that",
			wantErr: true,
		},
		{
			name:    "invalid json",
			input:   `{"team_id": `,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseResult(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %+v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.TeamID != tt.wantTeam || got.AssigneeID != tt.wantAssignee || got.Confidence != tt.wantConf || got.Reason != tt.wantReason {
				t.Fatalf("got %+v, want team=%d assignee=%d confidence=%v reason=%q", got, tt.wantTeam, tt.wantAssignee, tt.wantConf, tt.wantReason)
			}
			if strings.Join(got.Tags, ",") != strings.Join(tt.wantTags, ",") {
				t.Fatalf("tags = %v, want %v", got.Tags, tt.wantTags)
			}
		})
	}
}

func TestUniqueTags(t *testing.T) {
	got := uniqueTags([]string{" SRE ", "sre", "", "转研发"})
	want := []string{"SRE", "转研发"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestBuildSystemPromptListsWorkspaceTargets(t *testing.T) {
	assistant := amodels.Assistant{Instructions: "Prefer billing for invoices."}
	prompt := buildSystemPrompt(assistant, promptContext{
		teams:       []namedID{{ID: 3, Name: "Billing"}, {ID: 4, Name: "Support"}},
		slaPolicies: []namedID{{ID: 7, Name: "Premium"}},
		priorities:  []namedID{{ID: 2, Name: "High"}},
		agents: []routingAgent{
			{ID: 9, Name: "Asha", UserType: umodels.UserTypeAgent, AvailabilityStatus: "online", TeamIDs: pq.Int64Array{3}, OpenCount: 2},
			{ID: 12, Name: "Helper", UserType: umodels.UserTypeAIAssistant, OpenCount: 3},
		},
		availableTags: []string{"invoice", "refund"},
	})

	for _, want := range []string{
		"Prefer billing for invoices.",
		"Teams:\n- 3: Billing\n- 4: Support\n",
		"SLA policies:\n- 7: Premium\n",
		"Priorities:\n- 2: High\n",
		"Agents:\n- 9: Asha (teams: Billing; online; 2 open conversations)\n",
		"Support AI assistants:\n- 12: Helper (AI support assistant; replies automatically; not limited to a team; 3 open conversations)\n",
		"listed in Agents or Support AI assistants",
		"pair one with any team, including team_id 0",
		"never pick an assistant that is not listed",
		"Tags: invoice, refund.",
		`"team_id": <id or 0>`,
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q:\n%s", want, prompt)
		}
	}
}

func TestBuildSystemPromptWithoutWorkspaceLists(t *testing.T) {
	prompt := buildSystemPrompt(amodels.Assistant{}, promptContext{})
	if !strings.Contains(prompt, "- none configured") {
		t.Fatalf("empty workspace lists are not reported:\n%s", prompt)
	}
	if strings.Contains(prompt, "Tags:") {
		t.Fatalf("empty context should not add a tag list:\n%s", prompt)
	}
}

func TestPromptContextValidateDropsUnknownValues(t *testing.T) {
	context := promptContext{
		teams:         []namedID{{ID: 3, Name: "Billing"}},
		slaPolicies:   []namedID{{ID: 7, Name: "Premium"}},
		priorities:    []namedID{{ID: 2, Name: "High"}},
		agents:        []routingAgent{{ID: 9, Name: "Asha", TeamIDs: pq.Int64Array{3}}, {ID: 10, Name: "Ravi", TeamIDs: pq.Int64Array{4}}},
		availableTags: []string{"invoice", "refund"},
	}

	got := context.validate(Result{
		TeamID:      99,
		AssigneeID:  99,
		SLAPolicyID: 7,
		PriorityID:  42,
		Tags:        []string{"invoice", "refund", "invoice", "made-up", " "},
	})

	if got.TeamID != 0 || got.PriorityID != 0 || got.AssigneeID != 0 {
		t.Fatalf("unknown ids survived validation: %+v", got)
	}
	if got.SLAPolicyID != 7 {
		t.Fatalf("known SLA policy was dropped: %+v", got)
	}
	if strings.Join(got.Tags, ",") != "invoice,refund" {
		t.Fatalf("tags = %v, want the known deduped tags", got.Tags)
	}
}

func TestPromptContextValidateDropsAssigneeOutsideTeam(t *testing.T) {
	context := promptContext{
		teams:  []namedID{{ID: 3, Name: "Billing"}, {ID: 4, Name: "Support"}},
		agents: []routingAgent{{ID: 9, Name: "Asha", TeamIDs: pq.Int64Array{3}}},
	}

	got := context.validate(Result{TeamID: 4, AssigneeID: 9})
	if got.TeamID != 4 || got.AssigneeID != 0 {
		t.Fatalf("an agent outside the chosen team survived: %+v", got)
	}
}

func TestPromptContextValidateAllowsSupportAssistantOutsideTeam(t *testing.T) {
	context := promptContext{
		teams: []namedID{{ID: 3, Name: "Billing"}, {ID: 4, Name: "Support"}},
		agents: []routingAgent{
			{ID: 9, Name: "Asha", UserType: umodels.UserTypeAgent, TeamIDs: pq.Int64Array{3}},
			{ID: 12, Name: "Helper", UserType: umodels.UserTypeAIAssistant},
		},
	}

	for _, teamID := range []int{0, 4} {
		if got := context.validate(Result{TeamID: teamID, AssigneeID: 12}); got.AssigneeID != 12 {
			t.Fatalf("support assistant with team %d was dropped: %+v", teamID, got)
		}
	}
	if got := context.validate(Result{TeamID: 4, AssigneeID: 9}); got.AssigneeID != 0 {
		t.Fatalf("human agent outside the chosen team survived: %+v", got)
	}
	const classificationAssistantID = 13
	for _, unknownID := range []int{99, classificationAssistantID} {
		if got := context.validate(Result{AssigneeID: unknownID}); got.AssigneeID != 0 {
			t.Fatalf("unlisted assignee %d survived: %+v", unknownID, got)
		}
	}
}

func TestPromptContextTagListIsBounded(t *testing.T) {
	tags := make([]string, 0, maxPromptTags)
	for index := 0; index < maxPromptTags; index++ {
		tags = append(tags, strings.Repeat("t", 40))
	}
	line := promptContext{availableTags: tags}.availableTagsLine()
	if len(line) > maxPromptTagListChars+64 {
		t.Fatalf("tag list not bounded: %d bytes", len(line))
	}
	if !strings.HasSuffix(line, "….\n") {
		t.Fatalf("truncated tag list has no marker: %q", line[len(line)-32:])
	}
}

func TestLoadPromptContextResolvesWorkspaceNames(t *testing.T) {
	db := testutil.NewDB(t, "classifier_prompt")
	lo := logf.New(logf.Opts{})
	m, err := New(Opts{DB: db, Lo: &lo})
	if err != nil {
		t.Fatalf("creating classifier manager: %v", err)
	}

	var teamID, slaID, priorityID int
	if err := db.Get(&teamID, `INSERT INTO teams (name, conversation_assignment_type) VALUES ('Classifier Billing', 'Manual') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&slaID, `INSERT INTO sla_policies (name, first_response_time, resolution_time) VALUES ('Classifier Premium', '1h', '8h') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&priorityID, `INSERT INTO conversation_priorities (name) VALUES ('Classifier High') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO tags (name) VALUES ('classifier-invoice'), ('classifier-bug')`); err != nil {
		t.Fatal(err)
	}

	context := m.loadPromptContext()

	if name := nameOf(context.teams, teamID); name != "Classifier Billing" {
		t.Fatalf("team name = %q, want Classifier Billing", name)
	}
	if name := nameOf(context.slaPolicies, slaID); name != "Classifier Premium" {
		t.Fatalf("SLA name = %q, want Classifier Premium", name)
	}
	if name := nameOf(context.priorities, priorityID); name != "Classifier High" {
		t.Fatalf("priority name = %q, want Classifier High", name)
	}
	hasTag := func(want string) bool {
		for _, tag := range context.availableTags {
			if tag == want {
				return true
			}
		}
		return false
	}
	if !hasTag("classifier-invoice") || !hasTag("classifier-bug") {
		t.Fatalf("available tags are missing the classifier tags: %v", context.availableTags)
	}
}

func TestLoadPromptContextIncludesOnlyEnabledSupportAssistants(t *testing.T) {
	db := testutil.NewDB(t, "classifier_routing_agents")
	lo := logf.New(logf.Opts{})
	m, err := New(Opts{DB: db, Lo: &lo})
	if err != nil {
		t.Fatalf("creating classifier manager: %v", err)
	}

	var humanID int
	if err := db.Get(&humanID, `INSERT INTO users (type, first_name, last_name, enabled) VALUES ('agent', 'Human', '', true) RETURNING id`); err != nil {
		t.Fatal(err)
	}
	var supportID, disabledSupportID, disabledUserID, deletedSupportID, classificationID int
	for id, name := range map[*int]string{
		&supportID:         "Support",
		&disabledSupportID: "Disabled Support",
		&disabledUserID:    "Disabled User",
		&deletedSupportID:  "Deleted Support",
		&classificationID:  "Classifier",
	} {
		if err := db.Get(id, `INSERT INTO users (type, first_name, last_name, enabled) VALUES ('ai_assistant', $1, '', true) RETURNING id`, name); err != nil {
			t.Fatal(err)
		}
	}
	db.MustExec(`UPDATE users SET enabled = false WHERE id = $1`, disabledUserID)
	db.MustExec(`UPDATE users SET deleted_at = NOW() WHERE id = $1`, deletedSupportID)
	db.MustExec(`INSERT INTO ai_assistants (user_id, type, enabled) VALUES
		($1, 'support', true),
		($2, 'support', false),
		($3, 'classification', true),
		($4, 'support', true),
		($5, 'support', true)`, supportID, disabledSupportID, classificationID, disabledUserID, deletedSupportID)

	var contactID, inboxID int
	if err := db.Get(&contactID, `INSERT INTO users (type, first_name, last_name) VALUES ('contact', 'Customer', '') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&inboxID, `INSERT INTO inboxes (name, channel) VALUES ('Inbox', 'email') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	db.MustExec(`INSERT INTO conversations (contact_id, inbox_id, status_id, assigned_user_id) VALUES
		($1, $2, (SELECT id FROM conversation_statuses WHERE name = 'Open'), $3),
		($1, $2, (SELECT id FROM conversation_statuses WHERE name = 'Snoozed'), $3),
		($1, $2, (SELECT id FROM conversation_statuses WHERE name = 'Resolved'), $3)`, contactID, inboxID, supportID)

	context := m.loadPromptContext()
	if len(context.agents) != 2 {
		t.Fatalf("routing candidates = %+v, want the human agent and the enabled support assistant", context.agents)
	}
	byID := make(map[int]routingAgent, len(context.agents))
	for _, agent := range context.agents {
		byID[agent.ID] = agent
	}
	if human, ok := byID[humanID]; !ok || human.UserType != umodels.UserTypeAgent {
		t.Fatalf("human agent missing or wrong type: %+v", byID)
	}
	assistant, ok := byID[supportID]
	if !ok || assistant.UserType != umodels.UserTypeAIAssistant {
		t.Fatalf("enabled support assistant missing or wrong type: %+v", byID)
	}
	if len(assistant.TeamIDs) != 0 {
		t.Fatalf("support assistant teams = %v, want none", assistant.TeamIDs)
	}
	if assistant.OpenCount != 2 {
		t.Fatalf("support assistant open conversations = %d, want 2", assistant.OpenCount)
	}
	if _, ok := byID[disabledSupportID]; ok {
		t.Fatal("disabled support assistant is a routing candidate")
	}
	if _, ok := byID[disabledUserID]; ok {
		t.Fatal("support assistant with a disabled user is a routing candidate")
	}
	if _, ok := byID[deletedSupportID]; ok {
		t.Fatal("deleted support assistant is a routing candidate")
	}
	if _, ok := byID[classificationID]; ok {
		t.Fatal("classification assistant is a routing candidate")
	}
}
