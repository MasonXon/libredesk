package integration

import (
	"context"
	"slices"
	"strings"

	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
)

// reconcileGitHubOutbound creates issues for conversations matching the trigger
// and recovers creations interrupted before their mapping was stored.
func (m *Manager) reconcileGitHubOutbound(ctx context.Context, cfg Config, gh *githubClient) {
	if !cfg.GitHubOutboundEnabled {
		return
	}

	for _, rule := range cfg.outboundRulesEffective() {
		ruleCfg := cfg.forRule(rule)
		m.reconcileGitHubRuleOutbound(ctx, ruleCfg, gh)
	}
}

func (m *Manager) reconcileGitHubRuleOutbound(ctx context.Context, cfg Config, gh *githubClient) {
	m.recoverPendingGitHubOutbound(ctx, cfg, gh)
	if triggerEmpty(cfg.Trigger) {
		return
	}

	for page := 1; page <= 100; page++ {
		uuids, err := m.listConversationsForOutbound(cfg.Trigger, page, pageSize)
		if err != nil {
			m.lo.Error("error listing conversations for the GitHub outbound trigger", "error", err)
			return
		}
		for _, uuid := range uuids {
			conv, err := m.convo.GetConversation(0, uuid, "")
			if err != nil {
				continue
			}
			unlock := m.locks.lock(conversationLockKey(uuid))
			m.syncGitHubOutboundIssue(ctx, cfg, gh, conv)
			unlock()
		}
		if len(uuids) < pageSize {
			return
		}
	}
}

// recoverPendingGitHubOutbound retries conversations whose issue creation was
// interrupted after the pending marker was written.
func (m *Manager) recoverPendingGitHubOutbound(ctx context.Context, cfg Config, gh *githubClient) {
	for page := 1; page <= 100; page++ {
		rows, err := m.listConversationsWithAttr("github_issue_pending", page, pageSize)
		if err != nil {
			m.lo.Error("error listing conversations with a pending GitHub issue", "error", err)
			return
		}
		for _, row := range rows {
			conv, err := m.convo.GetConversation(0, row.UUID, "")
			if err != nil {
				continue
			}
			unlock := m.locks.lock(conversationLockKey(row.UUID))
			m.syncGitHubOutboundIssue(ctx, cfg, gh, conv)
			unlock()
		}
		if len(rows) < pageSize {
			return
		}
	}
}

// syncGitHubOutboundIssue creates a GitHub issue for a conversation matching the
// outbound trigger.
func (m *Manager) syncGitHubOutboundIssue(ctx context.Context, cfg Config, gh *githubClient, conv cmodels.Conversation) {
	if !cfg.GitHubOutboundEnabled {
		return
	}

	attrs := conversationCustomAttributes(conv)
	mappings, err := m.listGitHubIssuesByConversation(conv.UUID)
	if err != nil {
		m.lo.Error("error reading GitHub mappings", "conversation_uuid", conv.UUID, "error", err)
		return
	}
	repo := cfg.gitHubOutboundRepository()
	if repo == "" {
		return
	}
	if isGitLabSourced(attrs) || isScionSourced(attrs) {
		return
	}

	for _, mapping := range mappings {
		if mapping.Repo == repo && mapping.RuleID == cfg.RuleID {
			return
		}
		if mapping.Repo == repo {
			foundURL, foundNumber := firstRuleGitHubIssueAttr(attrs, cfg.RuleID)
			if foundURL != "" && foundNumber == mapping.IssueNumber {
				return
			}
		}
	}

	for {
		if !githubPendingAttr(attrs, repo, cfg.RuleID) {
			break
		}
		found, err := m.recoverGitHubOutboundIssue(ctx, cfg, gh, conv, repo)
		if err != nil {
			m.lo.Error("error recovering a pending GitHub issue", "conversation_uuid", conv.UUID, "repo", repo, "error", err)
			return
		}
		if found {
			return
		}

		// The recovery clears the pending marker in the database; conv is a
		// stale copy, so re-read it instead of recomputing from the same value.
		refreshed, err := m.convo.GetConversation(0, conv.UUID, "")
		if err != nil {
			m.lo.Error("error refreshing conversation after GitHub recovery", "conversation_uuid", conv.UUID, "error", err)
			return
		}
		conv = refreshed
		attrs = conversationCustomAttributes(conv)
		if githubPendingAttr(attrs, repo, cfg.RuleID) {
			// Another worker holds the marker; leave the create to the next sync pass.
			return
		}
	}

	if triggerEmpty(cfg.Trigger) && !githubPendingAttr(attrs, repo, cfg.RuleID) {
		return
	}
	if !githubPendingAttr(attrs, repo, cfg.RuleID) && !triggerMatches(cfg.Trigger, conv) {
		return
	}

	subject := strings.TrimSpace(conv.Subject.String)
	if subject == "" {
		subject = "(无标题)"
	}
	title := githubOutboundIssueTitle(cfg.BrandName, conv)

	messages, err := m.convo.GetAllConversationMessages(conv.UUID, boolPtr(false), []string{cmodels.MessageIncoming}, 100)
	if err != nil {
		m.lo.Error("error loading conversation messages for GitHub", "conversation_uuid", conv.UUID, "error", err)
		return
	}
	body, _ := m.redactText(ctx, cfg, firstIncomingText(messages))
	if body == "" {
		body = "（客户正文为空）"
	}

	setGitHubPendingAttr(attrs, githubOutboundAttrKey(repo, cfg.RuleID))
	if err := m.convo.UpdateConversationCustomAttributes(conv.UUID, attrs); err != nil {
		m.lo.Error("error marking GitHub issue creation pending", "conversation_uuid", conv.UUID, "error", err)
		return
	}

	issue, err := gh.createIssue(ctx, repo, title, gitlabIssueDescription(conv, cfg.RootURL, subject, body, cfg.BrandName, redactionOn(cfg)), cfg.GitHubLabels)
	if err != nil {
		m.lo.Error("error creating GitHub issue", "conversation_uuid", conv.UUID, "repo", repo, "error", err)
		return
	}
	if issue.Number == 0 {
		m.lo.Error("GitHub issue response has no number, keeping the pending marker", "conversation_uuid", conv.UUID)
		return
	}

	latestOutgoingID, err := m.maxOutgoingMessageID(conv.UUID)
	if err != nil {
		m.lo.Error("error reading outgoing message cursor for GitHub", "conversation_uuid", conv.UUID, "error", err)
		return
	}
	if err := m.insertGitHubIssue(repo, cfg.RuleID, issue.Number, conv.UUID, issue.HTMLURL, issue.State, 0, latestOutgoingID); err != nil {
		m.lo.Error("error storing GitHub issue mapping", "conversation_uuid", conv.UUID, "issue_number", issue.Number, "error", err)
		return
	}
	if err := m.writeGitHubOutboundAttrs(conv, attrs, repo, cfg.RuleID, issue); err != nil {
		m.lo.Error("error storing GitHub issue on conversation", "conversation_uuid", conv.UUID, "issue_number", issue.Number, "error", err)
		return
	}
	m.lo.Info("created GitHub issue for conversation", "conversation_uuid", conv.UUID, "issue_number", issue.Number)
}

func (m *Manager) recoverGitHubOutboundIssue(ctx context.Context, cfg Config, gh *githubClient, conv cmodels.Conversation, repo string) (bool, error) {
	pendingKey := githubOutboundAttrKey(repo, cfg.RuleID)
	if !slices.Contains(cfg.GitHubRepositories, repo) {
		return false, m.clearGitHubOutboundPending(conv, pendingKey)
	}

	issues, err := gh.listIssues(ctx, repo)
	if err != nil {
		return false, err
	}
	title := githubOutboundIssueTitle(cfg.BrandName, conv)
	for _, issue := range issues {
		if issue.PullRequest != nil {
			continue
		}
		if !hasConversationMarker(issue.Body, conv.UUID, cfg.BrandName) && issue.Title != title {
			continue
		}

		latestOutgoingID, err := m.maxOutgoingMessageID(conv.UUID)
		if err != nil {
			return false, err
		}
		if err := m.insertGitHubIssue(repo, cfg.RuleID, issue.Number, conv.UUID, issue.HTMLURL, issue.State, 0, latestOutgoingID); err != nil {
			return false, err
		}
		attrs := conversationCustomAttributes(conv)
		if err := m.writeGitHubOutboundAttrs(conv, attrs, repo, cfg.RuleID, issue); err != nil {
			return false, err
		}
		m.lo.Info("recovered GitHub issue created by an interrupted import",
			"conversation_uuid", conv.UUID,
			"issue_number", issue.Number)
		return true, nil
	}

	if err := m.clearGitHubOutboundPending(conv, pendingKey); err != nil {
		return false, err
	}
	return false, nil
}

func githubOutboundIssueTitle(brand string, conv cmodels.Conversation) string {
	subject := strings.TrimSpace(conv.Subject.String)
	if subject == "" {
		subject = "(无标题)"
	}
	return issueTitle(brand, conv, subject)
}

// clearGitHubOutboundPending removes one repo's marker left before a create call.
func (m *Manager) clearGitHubOutboundPending(conv cmodels.Conversation, pendingKey string) error {
	attrs := conversationCustomAttributes(conv)
	clearGitHubPendingAttr(attrs, pendingKey)
	return m.convo.UpdateConversationCustomAttributes(conv.UUID, attrs)
}

// writeGitHubOutboundAttrs stores the issue identity and clears the pending
// marker in one update.
func (m *Manager) writeGitHubOutboundAttrs(conv cmodels.Conversation, attrs map[string]any, repo, ruleID string, issue githubIssue) error {
	writeRuleGitHubIssueAttr(attrs, repo, ruleID, issue.HTMLURL, issue.Number, m.linkedIssueAttrKey())
	pendingKey := githubOutboundAttrKey(repo, ruleID)
	clearGitHubPendingAttr(attrs, pendingKey)
	return m.convo.UpdateConversationCustomAttributes(conv.UUID, attrs)
}
