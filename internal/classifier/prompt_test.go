package classifier

import (
	"strings"
	"testing"

	"github.com/zerodha/logf"

	amodels "github.com/abhinavxd/libredesk/internal/aiagent/models"
	"github.com/abhinavxd/libredesk/internal/testutil"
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
		teams:         []namedID{{ID: 3, Name: "Billing"}, {ID: 4, Name: "Support"}},
		slaPolicies:   []namedID{{ID: 7, Name: "Premium"}},
		priorities:    []namedID{{ID: 2, Name: "High"}},
		agents:        []routingAgent{{ID: 9, Name: "Asha", AvailabilityStatus: "online", TeamIDs: pq.Int64Array{3}, OpenCount: 2}},
		availableTags: []string{"invoice", "refund"},
	})

	for _, want := range []string{
		"Prefer billing for invoices.",
		"Teams:\n- 3: Billing\n- 4: Support\n",
		"SLA policies:\n- 7: Premium\n",
		"Priorities:\n- 2: High\n",
		"Agents:\n- 9: Asha (teams: Billing; online; 2 open conversations)\n",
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
