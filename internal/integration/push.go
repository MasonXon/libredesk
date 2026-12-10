package integration

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/abhinavxd/libredesk/internal/integration/models"
)

const pushTimeout = 20 * time.Second

// PushConversationLabels adds the conversation's tags as labels to every linked
// GitLab, GitHub and Scion issue. It is how AI classification reaches the issue
// tracker, so a classified conversation and its issue never disagree.
//
// Labels are merged, never replaced: labels added by hand on the issue survive.
func (m *Manager) PushConversationLabels(conversationUUID string) error {
	cfgs, err := m.snapshot()
	if err != nil {
		return err
	}

	conv, err := m.convo.GetConversation(0, conversationUUID, "")
	if err != nil {
		return err
	}
	labels := conversationTags(conv)
	if len(labels) == 0 {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), pushTimeout)
	defer cancel()

	for _, cfg := range cfgs {
		if !cfg.Enabled {
			continue
		}
		if cfg.GitLabEnabled {
			m.pushGitLabLabels(ctx, cfg, conversationUUID, labels)
		}
		if cfg.GitHubEnabled {
			m.pushGitHubLabels(ctx, cfg, conversationUUID, labels)
		}
		if cfg.ScionEnabled {
			m.pushScionLabels(ctx, cfg, conversationUUID, labels)
		}
	}
	return nil
}

// pushGitLabLabels adds the labels to the conversation's GitLab issue, if any.
func (m *Manager) pushGitLabLabels(ctx context.Context, cfg Config, conversationUUID string, labels []string) {
	mappings, err := m.listGitLabIssuesByConversation(conversationUUID)
	if err != nil {
		m.lo.Error("error reading GitLab mappings for label push", "conversation_uuid", conversationUUID, "error", err)
		return
	}
	for _, mapping := range mappings {
		if mapping.IssueIID == 0 || !slices.Contains(cfg.GitLabProjects, mapping.Project) {
			continue
		}
		if err := newGitLabClient(cfg, mapping.Project).addIssueLabels(ctx, mapping.IssueIID, labels); err != nil {
			m.lo.Error("error pushing labels to GitLab issue",
				"conversation_uuid", conversationUUID,
				"project", mapping.Project,
				"issue_iid", mapping.IssueIID,
				"error", err)
		}
	}
}

// pushGitHubLabels adds the labels to the conversation's GitHub issues, if any.
func (m *Manager) pushGitHubLabels(ctx context.Context, cfg Config, conversationUUID string, labels []string) {
	mappings, err := m.listGitHubIssuesByConversation(conversationUUID)
	if err != nil {
		m.lo.Error("error reading GitHub mappings for label push", "conversation_uuid", conversationUUID, "error", err)
		return
	}
	if len(mappings) == 0 {
		return
	}

	matched := make([]models.GitHubIssue, 0, len(mappings))
	for _, mapping := range mappings {
		if slices.Contains(cfg.GitHubRepositories, mapping.Repo) {
			matched = append(matched, mapping)
		}
	}
	if len(matched) == 0 {
		return
	}

	gh, err := newGitHubClient(cfg)
	if err != nil {
		m.lo.Error("error creating GitHub client for label push", "error", err)
		return
	}

	for _, mapping := range matched {
		issue, err := gh.getIssue(ctx, mapping.Repo, mapping.IssueNumber)
		if err != nil {
			m.lo.Error("error reading GitHub issue for label push",
				"conversation_uuid", conversationUUID,
				"repo", mapping.Repo,
				"issue_number", mapping.IssueNumber,
				"error", err)
			continue
		}

		current := make([]string, 0, len(issue.Labels))
		for _, label := range issue.Labels {
			current = append(current, label.Name)
		}
		if hasAllLabels(current, labels) {
			continue
		}
		merged := mergeLabels(current, labels)
		if err := gh.setIssueLabels(ctx, mapping.Repo, mapping.IssueNumber, merged); err != nil {
			m.lo.Error("error pushing labels to GitHub issue",
				"conversation_uuid", conversationUUID,
				"repo", mapping.Repo,
				"issue_number", mapping.IssueNumber,
				"error", err)
		}
	}
}

// pushScionLabels adds the labels to the conversation's Scion issues, if any.
func (m *Manager) pushScionLabels(ctx context.Context, cfg Config, conversationUUID string, labels []string) {
	mappings, err := m.listScionIssuesByConversation(conversationUUID)
	if err != nil {
		m.lo.Error("error reading Scion mappings for label push", "conversation_uuid", conversationUUID, "error", err)
		return
	}
	for _, mapping := range mappings {
		if mapping.IssueNumber == 0 || !slices.Contains(cfg.ScionRepositories, mapping.Repo) {
			continue
		}
		sc, err := newScionClient(cfg, mapping.Repo)
		if err != nil {
			m.lo.Error("error creating Scion client for label push", "repo", mapping.Repo, "error", err)
			continue
		}
		// Scion refuses the whole edit when one label is not defined in the
		// repository, so only labels that already exist are pushed.
		available, err := sc.listLabels(ctx)
		if err != nil {
			m.lo.Error("error reading Scion labels for label push", "repo", mapping.Repo, "error", err)
			continue
		}
		known := knownLabels(labels, available)
		if len(known) == 0 {
			continue
		}
		if err := sc.addIssueLabels(ctx, mapping.IssueNumber, known); err != nil {
			m.lo.Error("error pushing labels to Scion issue",
				"conversation_uuid", conversationUUID,
				"repo", mapping.Repo,
				"issue_number", mapping.IssueNumber,
				"error", err)
		}
	}
}

// knownLabels returns the wanted labels the repository has defined.
func knownLabels(wanted, available []string) []string {
	have := make(map[string]bool, len(available))
	for _, label := range available {
		have[strings.TrimSpace(label)] = true
	}
	out := make([]string, 0, len(wanted))
	for _, label := range wanted {
		label = strings.TrimSpace(label)
		if label != "" && have[label] {
			out = append(out, label)
		}
	}
	return out
}

// hasAllLabels reports whether every wanted label is already present.
func hasAllLabels(existing, wanted []string) bool {
	seen := make(map[string]bool, len(existing))
	for _, label := range existing {
		seen[strings.ToLower(strings.TrimSpace(label))] = true
	}
	for _, label := range wanted {
		if !seen[strings.ToLower(strings.TrimSpace(label))] {
			return false
		}
	}
	return true
}

// mergeLabels returns existing labels followed by the new ones, deduped
// case-insensitively and keeping the first spelling.
func mergeLabels(existing, added []string) []string {
	out := make([]string, 0, len(existing)+len(added))
	seen := make(map[string]bool, len(existing)+len(added))
	for _, label := range append(append([]string{}, existing...), added...) {
		label = strings.TrimSpace(label)
		key := strings.ToLower(label)
		if label == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, label)
	}
	return out
}
