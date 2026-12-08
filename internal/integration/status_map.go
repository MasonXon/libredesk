package integration

import (
	"strings"

	"github.com/abhinavxd/libredesk/internal/integration/models"
)

// normalizeIssueState folds GitLab's "opened" into the state name the mapping
// rules use.
func normalizeIssueState(state string) string {
	state = strings.ToLower(strings.TrimSpace(state))
	if state == "opened" {
		return "open"
	}
	return state
}

// statusMappingTarget returns the status the issue maps to and whether a closed
// rule matched. A closed rule takes precedence over close_on_close.
func statusMappingTarget(cfg Config, issueState string, labels []string) (target string, closedByRule bool) {
	state := normalizeIssueState(issueState)
	for _, rule := range cfg.StatusMap {
		ruleState := normalizeIssueState(rule.State)
		if ruleState != "" && ruleState != state {
			continue
		}
		if rule.Label != "" && !containsLabelFold(labels, rule.Label) {
			continue
		}
		target = strings.TrimSpace(rule.Status)
		if target == "" {
			continue
		}
		return target, state == "closed"
	}
	if state == "open" {
		return strings.TrimSpace(cfg.OpenedStatus), false
	}
	return "", false
}

func containsLabelFold(labels []string, want string) bool {
	for _, label := range labels {
		if strings.EqualFold(strings.TrimSpace(label), strings.TrimSpace(want)) {
			return true
		}
	}
	return false
}

// applyGitLabStatusMapping moves the conversation to the mapped status and
// records the cursor. An empty cursor on an upgraded mapping only records the
// target so an agent's manual status is not overwritten. It reports whether a
// closed rule matched so callers can give it precedence over close_on_close.
func (m *Manager) applyGitLabStatusMapping(cfg Config, mapping models.GitLabIssue, issueState string, labels []string) (closedByRule bool, err error) {
	target, closedByRule := statusMappingTarget(cfg, issueState, labels)
	if target == "" {
		return false, nil
	}
	if target == mapping.MappedStatus {
		return closedByRule, nil
	}
	if mapping.MappedStatus == "" {
		return closedByRule, m.updateGitLabMappedStatus(mapping.ID, target)
	}
	actor, err := m.systemUser()
	if err != nil {
		return closedByRule, err
	}
	if err := m.setConversationStatus(mapping.ConversationUUID, target, actor); err != nil {
		return closedByRule, err
	}
	return closedByRule, m.updateGitLabMappedStatus(mapping.ID, target)
}

// applyGitHubStatusMapping is the GitHub counterpart of the GitLab mapping.
func (m *Manager) applyGitHubStatusMapping(cfg Config, mapping models.GitHubIssue, issueState string, labels []string) (closedByRule bool, err error) {
	target, closedByRule := statusMappingTarget(cfg, issueState, labels)
	if target == "" {
		return false, nil
	}
	if target == mapping.MappedStatus {
		return closedByRule, nil
	}
	if mapping.MappedStatus == "" {
		return closedByRule, m.updateGitHubMappedStatus(mapping.Repo, mapping.RuleID, mapping.IssueNumber, target)
	}
	actor, err := m.systemUser()
	if err != nil {
		return closedByRule, err
	}
	if err := m.setConversationStatus(mapping.ConversationUUID, target, actor); err != nil {
		return closedByRule, err
	}
	return closedByRule, m.updateGitHubMappedStatus(mapping.Repo, mapping.RuleID, mapping.IssueNumber, target)
}

func githubLabelNames(labels []githubLabel) []string {
	names := make([]string, 0, len(labels))
	for _, label := range labels {
		names = append(names, label.Name)
	}
	return names
}
