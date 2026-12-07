package classifier

import (
	"strings"
	"testing"

	"github.com/zerodha/logf"

	amodels "github.com/abhinavxd/libredesk/internal/aiagent/models"
	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestParseResult(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantCat    string
		wantConf   float64
		wantReason string
		wantErr    bool
	}{
		{
			name:       "plain json",
			input:      `{"category": "SRE", "confidence": 0.82, "reason": "server error"}`,
			wantCat:    "SRE",
			wantConf:   0.82,
			wantReason: "server error",
		},
		{
			name:       "code fenced",
			input:      "```json\n{\"category\": \"Billing\", \"confidence\": 0.7, \"reason\": \"invoice\"}\n```",
			wantCat:    "Billing",
			wantConf:   0.7,
			wantReason: "invoice",
		},
		{
			name:       "surrounded by prose",
			input:      `I think this is: {"category": "SRE", "confidence": 0.4, "reason": "maybe"} hope it helps`,
			wantCat:    "SRE",
			wantConf:   0.4,
			wantReason: "maybe",
		},
		{
			name:     "confidence is clamped",
			input:    `{"category": "SRE", "confidence": 1.7}`,
			wantCat:  "SRE",
			wantConf: 1,
		},
		{
			name:       "braces inside a string",
			input:      `{"category": "SRE", "confidence": 0.9, "reason": "error {code} in logs"}`,
			wantCat:    "SRE",
			wantConf:   0.9,
			wantReason: "error {code} in logs",
		},
		{
			name:       "fenced with prose around it",
			input:      "Here you go:\n```json\n{\"category\": \"Billing\", \"confidence\": 0.6}\n```\nLet me know.",
			wantCat:    "Billing",
			wantConf:   0.6,
			wantReason: "",
		},
		{
			name:    "no json",
			input:   "sorry, I cannot help with that",
			wantErr: true,
		},
		{
			name:    "invalid json",
			input:   `{"category": `,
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
			if got.Category != tt.wantCat || got.Confidence != tt.wantConf || got.Reason != tt.wantReason {
				t.Fatalf("got %+v, want category=%q confidence=%v reason=%q", got, tt.wantCat, tt.wantConf, tt.wantReason)
			}
		})
	}
}

func TestMatchCategory(t *testing.T) {
	categories := []amodels.Category{
		{Key: "SRE"},
		{Key: "Billing"},
	}

	if got := matchCategory(categories, "sre"); got == nil || got.Key != "SRE" {
		t.Fatalf("expected case-insensitive match for SRE, got %+v", got)
	}
	if got := matchCategory(categories, "none"); got != nil {
		t.Fatalf("expected no match for the unknown key, got %+v", got)
	}
	if got := matchCategory(categories, "Unknown"); got != nil {
		t.Fatalf("expected no match for an unknown key, got %+v", got)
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

func TestBuildSystemPromptListsCategories(t *testing.T) {
	assistant := amodels.Assistant{Instructions: "You are a triage bot."}
	prompt := buildSystemPrompt(assistant, []amodels.Category{
		{Key: "SRE", Description: "server errors"},
		{Key: "Billing"},
	}, promptContext{})

	for _, want := range []string{"You are a triage bot.", "- SRE: server errors", "- Billing"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q:\n%s", want, prompt)
		}
	}
	if strings.Contains(prompt, "Available tags") {
		t.Fatalf("empty context should not add a tag list:\n%s", prompt)
	}
}

func TestBuildSystemPromptIncludesRoutingTargets(t *testing.T) {
	context := promptContext{
		teamNames:     map[int]string{3: "Billing"},
		slaNames:      map[int]string{7: "Premium"},
		priorityNames: map[int]string{2: "High"},
		availableTags: []string{"invoice", "refund"},
	}
	prompt := buildSystemPrompt(amodels.Assistant{}, []amodels.Category{
		{Key: "billing", Description: "invoices", TeamID: 3, SLAPolicyID: 7, PriorityID: 2, Tags: []string{"invoice", "refund"}},
		{Key: "technical", TeamID: 99},
	}, context)

	for _, want := range []string{
		"- billing: invoices (team: Billing; SLA: Premium; priority: High; tags: invoice, refund)",
		"- technical\n",
		"Available tags in this workspace: invoice, refund.",
		"do not include them in the answer",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q:\n%s", want, prompt)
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

	context := m.loadPromptContext([]amodels.Category{{
		Key:         "billing",
		TeamID:      teamID,
		SLAPolicyID: slaID,
		PriorityID:  priorityID,
	}})

	if context.teamNames[teamID] != "Classifier Billing" {
		t.Fatalf("team name = %q, want Classifier Billing", context.teamNames[teamID])
	}
	if context.slaNames[slaID] != "Classifier Premium" {
		t.Fatalf("SLA name = %q, want Classifier Premium", context.slaNames[slaID])
	}
	if context.priorityNames[priorityID] != "Classifier High" {
		t.Fatalf("priority name = %q, want Classifier High", context.priorityNames[priorityID])
	}
	if strings.Join(context.availableTags, ",") != "classifier-bug,classifier-invoice" {
		t.Fatalf("available tags = %v, want sorted classifier tags", context.availableTags)
	}
}
