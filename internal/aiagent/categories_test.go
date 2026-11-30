package aiagent

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/abhinavxd/libredesk/internal/aiagent/models"
)

func TestNormalizeCategories(t *testing.T) {
	raw := json.RawMessage(`[
		{"key": " SRE ", "description": " server errors ", "team_id": 2, "sla_policy_id": 3, "priority_id": 4, "tags": ["SRE", " sre ", ""]},
		{"key": "", "description": "dropped, key is blank"},
		{"key": "Billing"}
	]`)

	out, err := normalizeCategories(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	categories := models.ParseCategories(out)
	if len(categories) != 2 {
		t.Fatalf("got %d categories, want 2", len(categories))
	}

	first := categories[0]
	if first.Key != "SRE" || first.Description != "server errors" || first.TeamID != 2 {
		t.Fatalf("unexpected first category: %+v", first)
	}
	if len(first.Tags) != 1 || first.Tags[0] != "SRE" {
		t.Fatalf("tags were not trimmed and deduped: %v", first.Tags)
	}
}

func TestNormalizeCategoriesRejectsDuplicateKeys(t *testing.T) {
	raw := json.RawMessage(`[{"key": "SRE"}, {"key": "sre"}]`)

	if _, err := normalizeCategories(raw); !errors.Is(err, errDuplicateCategoryKey) {
		t.Fatalf("expected errDuplicateCategoryKey, got %v", err)
	}
}

func TestNormalizeCategoriesEmpty(t *testing.T) {
	out, err := normalizeCategories(nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(out) != "[]" {
		t.Fatalf("got %q, want []", string(out))
	}
}
