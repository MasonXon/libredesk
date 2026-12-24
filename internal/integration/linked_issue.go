package integration

import (
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"time"

	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
)

const (
	linkedIssueDefaultKey  = "linked_issue"
	linkedIssueDefaultName = "关联议题"
	linkedIssueCacheTTL    = 5 * time.Second
)

// The linked issue attribute is a single-value display mirror. The most
// recently linked issue wins; unlinking refreshes it from the legacy scalar
// first and then the provider maps in lexicographic key order.

// linkedIssueAttrKey resolves the user-defined field used to mirror the
// conversation's current primary issue URL.
func (m *Manager) linkedIssueAttrKey() string {
	if m.q.GetLinkedIssueAttrKey == nil {
		return ""
	}
	m.linkedIssueMu.Lock()
	defer m.linkedIssueMu.Unlock()
	if m.linkedIssueLoaded && time.Since(m.linkedIssueAt) < linkedIssueCacheTTL {
		return m.linkedIssueKey
	}

	var key string
	if err := m.q.GetLinkedIssueAttrKey.Get(&key, linkedIssueDefaultKey, linkedIssueDefaultName); err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			m.lo.Warn("error resolving linked issue conversation attribute", "error", err)
			return ""
		}
		key = ""
	}
	if isInternalConversationAttr(key) {
		key = ""
	}
	m.linkedIssueKey = key
	m.linkedIssueAt = time.Now()
	m.linkedIssueLoaded = true
	return key
}

func isInternalConversationAttr(key string) bool {
	switch key {
	case "source",
		"gitlab_issue", "gitlab_issues", "gitlab_project", "gitlab_issue_iid",
		"github_issue", "github_issues", "github_issue_number", "github_issue_numbers",
		"github_issue_pending", "github_repo", "github_rule_issues",
		"scion_issue", "scion_repo", "scion_issue_number":
		return true
	default:
		return false
	}
}

func setLinkedIssueAttr(attrs map[string]any, key, url string) {
	if key == "" || url == "" {
		return
	}
	attrs[key] = url
}

func primaryIssueURLFromAttrs(attrs map[string]any) string {
	for _, key := range []string{"gitlab_issue", "github_issue", "scion_issue"} {
		if url, _ := attrs[key].(string); url != "" {
			return url
		}
	}

	for _, key := range []string{"gitlab_issues", "github_issues", "github_rule_issues"} {
		issues, ok := issueAttrMap(attrs[key])
		if !ok {
			continue
		}
		mapKeys := make([]string, 0, len(issues))
		for mapKey := range issues {
			mapKeys = append(mapKeys, mapKey)
		}
		sort.Strings(mapKeys)
		for _, mapKey := range mapKeys {
			if issues[mapKey] != "" {
				return issues[mapKey]
			}
		}
	}
	return ""
}

func removeIssueURLFromAttrs(attrs map[string]any, url string) bool {
	if url == "" {
		return false
	}
	changed := false
	for _, key := range []string{"gitlab_issue", "github_issue", "scion_issue"} {
		if current, _ := attrs[key].(string); current == url {
			delete(attrs, key)
			switch key {
			case "gitlab_issue":
				delete(attrs, "gitlab_project")
				delete(attrs, "gitlab_issue_iid")
			case "github_issue":
				delete(attrs, "github_repo")
				delete(attrs, "github_issue_number")
			case "scion_issue":
				delete(attrs, "scion_repo")
				delete(attrs, "scion_issue_number")
			}
			changed = true
		}
	}
	for _, key := range []string{"gitlab_issues", "github_issues", "github_rule_issues"} {
		issues, ok := issueAttrMap(attrs[key])
		if !ok {
			continue
		}
		removed := false
		for mapKey, issueURL := range issues {
			if issueURL == url {
				delete(issues, mapKey)
				removed = true
			}
		}
		if removed {
			attrs[key] = issues
			changed = true
		}
	}
	return changed
}

// mirrorLinkedIssueAttr repairs the display mirror on a conversation that
// already has a mapping. A no-op when the current value is already correct.
func (m *Manager) mirrorLinkedIssueAttr(conv cmodels.Conversation, url string) error {
	key := m.linkedIssueAttrKey()
	if key == "" || url == "" {
		return nil
	}
	attrs := conversationCustomAttributes(conv)
	if current, _ := attrs[key].(string); current == url {
		return nil
	}
	return m.mergeCustomAttributes(conv, map[string]any{key: url})
}

// refreshLinkedIssueAttr falls back to another linked issue when the mirrored
// value is removed, or clears it when no issue remains.
func refreshLinkedIssueAttr(attrs map[string]any, key, removedURL string) bool {
	if key == "" {
		return false
	}
	current, _ := attrs[key].(string)
	if current != "" && current != removedURL {
		return false
	}
	next := primaryIssueURLFromAttrs(attrs)
	if next == "" {
		if _, exists := attrs[key]; !exists {
			return false
		}
		delete(attrs, key)
		return true
	}
	if current == next {
		return false
	}
	attrs[key] = next
	return true
}

func issueAttrMap(value any) (map[string]string, bool) {
	issues := map[string]string{}
	switch raw := value.(type) {
	case map[string]string:
		for key, url := range raw {
			issues[key] = url
		}
	case map[string]any:
		for key, rawURL := range raw {
			if url, ok := rawURL.(string); ok {
				issues[key] = url
			}
		}
	case string:
		if err := json.Unmarshal([]byte(raw), &issues); err != nil {
			return nil, false
		}
	default:
		return nil, false
	}
	return issues, true
}
