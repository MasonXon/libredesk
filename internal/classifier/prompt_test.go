package classifier

import (
	"strings"
	"testing"

	amodels "github.com/abhinavxd/libredesk/internal/aiagent/models"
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
	})

	for _, want := range []string{"You are a triage bot.", "- SRE: server errors", "- Billing"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q:\n%s", want, prompt)
		}
	}
}
