package aiagent

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/abhinavxd/libredesk/internal/aiagent/models"
)

// errDuplicateCategoryKey is returned when two categories share the same key.
var errDuplicateCategoryKey = errors.New("duplicate category key")

// normalizeCategories parses and validates a raw category list and returns it
// as canonical JSON. Blank keys are dropped, keys are trimmed and must be
// unique, and tags are trimmed and deduped.
func normalizeCategories(raw json.RawMessage) (json.RawMessage, error) {
	categories := []models.Category{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &categories); err != nil {
			return nil, err
		}
	}

	out := make([]models.Category, 0, len(categories))
	seen := make(map[string]bool, len(categories))
	for _, category := range categories {
		category.Key = strings.TrimSpace(category.Key)
		if category.Key == "" {
			continue
		}
		key := strings.ToLower(category.Key)
		if seen[key] {
			return nil, fmt.Errorf("%w: %s", errDuplicateCategoryKey, category.Key)
		}
		seen[key] = true
		category.Description = strings.TrimSpace(category.Description)
		category.Tags = normalizeCategoryTags(category.Tags)
		out = append(out, category)
	}

	b, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	return b, nil
}

// normalizeCategoryTags trims, drops empties and dedupes tags, keeping order.
func normalizeCategoryTags(tags []string) []string {
	out := make([]string, 0, len(tags))
	seen := make(map[string]bool, len(tags))
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		key := strings.ToLower(tag)
		if tag == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, tag)
	}
	return out
}
