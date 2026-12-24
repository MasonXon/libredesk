package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"slices"
	"strconv"
	"strings"
	"time"

	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/integration/models"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/volatiletech/null/v9"
)

// githubContactEmail builds the contact email for a GitHub account without a
// public email. It is unique per login, so unrelated GitHub accounts never
// collapse into a single contact. GitHub's noreply domain accepts no mail.
func githubContactEmail(login string) string {
	login = strings.TrimSpace(login)
	if login == "" {
		return "github-unknown@users.noreply.github.com"
	}
	return login + "@users.noreply.github.com"
}

// reconcileGitHub imports issues when inbound is on and creates issues when
// outbound is on. Mapped issues always mirror replies and comments.
func (m *Manager) reconcileGitHub(ctx context.Context, cfg Config) {
	gh, err := newGitHubClient(cfg)
	if err != nil {
		m.lo.Error("error creating GitHub client", "error", err)
		return
	}

	m.discoverGitHubMappings(ctx, cfg, gh)
	issuesByRepo := make(map[string][]githubIssue, len(cfg.GitHubRepositories))
	issueIndex := make(map[string]map[int]githubIssue, len(cfg.GitHubRepositories))
	for _, repo := range cfg.GitHubRepositories {
		issues, err := gh.listIssues(ctx, repo)
		if err != nil {
			m.lo.Error("error listing GitHub issues", "repo", repo, "error", err)
			continue
		}
		index := make(map[int]githubIssue, len(issues))
		for _, issue := range issues {
			index[issue.Number] = issue
		}
		issuesByRepo[repo] = issues
		issueIndex[repo] = index
	}
	if cfg.GitHubInboundEnabled {
		for _, repo := range cfg.GitHubRepositories {
			issues, ok := issuesByRepo[repo]
			if !ok {
				continue
			}
			m.reconcileGitHubRepo(ctx, cfg, gh, repo, issues)
		}
	}
	if cfg.GitHubOutboundEnabled {
		m.reconcileGitHubOutbound(ctx, cfg, gh)
	}

	mappings, err := m.listGitHubIssues()
	if err != nil {
		m.lo.Error("error listing GitHub issue mappings", "error", err)
		return
	}
	for _, mapping := range mappings {
		if mapping.ConversationUUID == "" || !slices.Contains(cfg.GitHubRepositories, mapping.Repo) {
			continue
		}
		unlock := m.locks.lock(githubIssueLockKey(mapping.Repo, mapping.IssueNumber))
		if issue, ok := issueIndex[mapping.Repo][mapping.IssueNumber]; ok {
			if _, err := m.applyGitHubStatusMapping(cfg, mapping, issue.State, githubLabelNames(issue.Labels)); err != nil {
				m.lo.Error("error applying GitHub status mapping", "repo", mapping.Repo, "number", mapping.IssueNumber, "error", err)
			}
		}
		m.syncGitHubOutbound(ctx, cfg, gh, mapping)
		if cfg.GitHubSyncComments {
			m.syncGitHubComments(ctx, cfg, gh, mapping)
		}
		if cfg.GitHubOutboundEnabled {
			if conv, err := m.convo.GetConversation(0, mapping.ConversationUUID, ""); err == nil {
				m.syncSLAForGitHubConversation(ctx, cfg.ruleConfigForMapping(mapping.RuleID), gh, conv, mapping)
			}
		}
		unlock()
	}
}

// syncGitHubConversation pushes replies of a mapped conversation right after
// an event. Comments keep arriving through the periodic pass.
func (m *Manager) syncGitHubConversation(ctx context.Context, cfg Config, gh *githubClient, conv cmodels.Conversation) {
	mappings, err := m.listGitHubIssuesByConversation(conv.UUID)
	if err != nil {
		m.lo.Error("error reading GitHub mappings", "conversation_uuid", conv.UUID, "error", err)
		return
	}
	for _, mapping := range mappings {
		if !slices.Contains(cfg.GitHubRepositories, mapping.Repo) || !slices.Contains(outboundRepositories(cfg), mapping.Repo) {
			continue
		}
		unlock := m.locks.lock(githubIssueLockKey(mapping.Repo, mapping.IssueNumber))
		m.syncGitHubOutbound(ctx, cfg, gh, mapping)
		if cfg.GitHubOutboundEnabled {
			if conv, err := m.convo.GetConversation(0, mapping.ConversationUUID, ""); err == nil {
				m.syncSLAForGitHubConversation(ctx, cfg.ruleConfigForMapping(mapping.RuleID), gh, conv, mapping)
			}
		}
		unlock()
	}

	if cfg.GitHubOutboundEnabled {
		for _, rule := range cfg.outboundRulesEffective() {
			m.syncGitHubOutboundIssue(ctx, cfg.forRule(rule), gh, conv)
		}
	}
}

func outboundRepositories(cfg Config) []string {
	if len(cfg.OutboundRules) == 0 {
		return cfg.GitHubRepositories
	}
	repos := make([]string, 0, len(cfg.OutboundRules))
	for _, rule := range cfg.OutboundRules {
		repos = append(repos, rule.Target)
	}
	return repos
}

// syncSLAForGitHubConversation mirrors SLA warnings and breaches into the
// GitHub issue, with the same semantics as the GitLab note.
func (m *Manager) syncSLAForGitHubConversation(ctx context.Context, cfg Config, gh *githubClient, conv cmodels.Conversation, mapping models.GitHubIssue) {
	for _, notice := range m.pendingSLANotices(cfg, conv) {
		m.publishSLANotice(ctx, cfg, conv, notice, func(body string) error {
			return gh.createComment(ctx, mapping.Repo, mapping.IssueNumber, autoMarkerFor(cfg.BrandName)+"\n"+body)
		}, fmt.Sprintf("GitHub %s#%d", mapping.Repo, mapping.IssueNumber))
	}
}

// reconcileGitHubRepo imports issues that have no mapping yet. On the first
// run the existing issues are baselined when that option is enabled.
func (m *Manager) reconcileGitHubRepo(ctx context.Context, cfg Config, gh *githubClient, repo string, issues []githubIssue) {
	if !cfg.GitHubInboundEnabled {
		return
	}
	if !slices.Contains(cfg.GitHubRepositories, repo) {
		return
	}
	if len(issues) >= gitHubMaxIssuePages*gitHubIssuesPage {
		m.lo.Warn("GitHub issue listing hit the page limit, older issues may not be synced", "repo", repo, "issues", len(issues))
	}

	repoState, err := m.getGitHubRepo(repo)
	if err != nil {
		m.lo.Error("error reading GitHub repo state", "repo", repo, "error", err)
		return
	}

	if repoState == nil && cfg.GitHubBaselineOnFirstRun {
		baselined := 0
		for _, issue := range issues {
			if issue.PullRequest != nil {
				continue
			}
			if err := m.insertGitHubIssue(repo, "", issue.Number, "", issue.HTMLURL, issue.State, 0, 0); err != nil {
				m.lo.Error("error baselining GitHub issue", "repo", repo, "number", issue.Number, "error", err)
				continue
			}
			baselined++
		}
		if err := m.markGitHubRepoBaselined(repo); err != nil {
			m.lo.Error("error marking GitHub repo baselined", "repo", repo, "error", err)
		}
		m.lo.Info("baselined GitHub repository, only new issues are imported", "repo", repo, "issues", baselined)
		return
	}
	if repoState == nil {
		if err := m.markGitHubRepoBaselined(repo); err != nil {
			m.lo.Error("error marking GitHub repo baselined", "repo", repo, "error", err)
		}
	}

	for _, issue := range issues {
		if issue.PullRequest != nil {
			continue
		}
		existing, err := m.getGitHubIssue(repo, issue.Number)
		if err != nil {
			m.lo.Error("error reading GitHub issue mapping", "repo", repo, "number", issue.Number, "error", err)
			continue
		}
		// An existing row without a conversation is either a baseline entry
		// (never imported) or a claim left by a crashed import. Only the latter
		// is retried, once its lease expired.
		recoverable := existing != nil && claimRecoverable(existing.ConversationUUID, existing.ClaimToken, existing.ClaimedAt, time.Now(), importClaimLease)
		if existing == nil || recoverable {
			m.createGitHubTicket(ctx, cfg, gh, repo, issue)
			continue
		}
		if existing.IssueState != issue.State || existing.IssueURL != issue.HTMLURL {
			if existing.ConversationUUID != "" && issue.State == "closed" && existing.IssueState != "closed" {
				closedByRule, err := m.applyGitHubStatusMapping(cfg, *existing, issue.State, githubLabelNames(issue.Labels))
				if err != nil {
					m.lo.Error("error applying GitHub status mapping on close", "repo", repo, "number", issue.Number, "error", err)
					continue
				}
				applied := closedByRule && existing.MappedStatus != ""
				if cfg.CloseOnClose && !applied {
					actor, err := m.systemUser()
					if err != nil {
						m.lo.Error("error fetching system user for GitHub close", "repo", repo, "number", issue.Number, "error", err)
						continue
					}
					if err := m.closeConversation(cfg, existing.ConversationUUID, actor); err != nil {
						m.lo.Error("error closing the conversation of a closed GitHub issue", "repo", repo, "number", issue.Number, "error", err)
						continue
					}
					if !closedByRule {
						if err := m.updateGitHubMappedStatus(repo, existing.RuleID, issue.Number, cfg.ClosedStatus); err != nil {
							m.lo.Error("error recording the GitHub closed status", "repo", repo, "number", issue.Number, "error", err)
							continue
						}
					}
				}
			}
			if err := m.updateGitHubIssueState(repo, existing.RuleID, issue.Number, issue.State, issue.HTMLURL); err != nil {
				m.lo.Error("error updating GitHub issue state", "repo", repo, "number", issue.Number, "error", err)
			}
		}
	}
}

// createGitHubTicket imports a GitHub issue as a contact-initiated conversation.
//
// The mapping row is claimed atomically right before the conversation is
// created, so a re-delivered webhook or a concurrent reconcile can never create
// a second conversation for the same issue. The claim carries a lease: if the
// process dies before linking the conversation, the next pass takes the claim
// over instead of leaving the issue stuck. Everything this attempt creates is
// removed again if the import fails.
func (m *Manager) createGitHubTicket(ctx context.Context, cfg Config, gh *githubClient, repo string, issue githubIssue) {
	if !cfg.GitHubInboundEnabled {
		return
	}
	if hasAnyConversationMarker(issue.Body, cfg.BrandName) {
		return
	}
	// Only open issues are imported: a closed issue is not a new request.
	if issue.State != "open" {
		return
	}
	if !githubIssueMatchesLabels(cfg.GitHubInboundLabels, issue.Labels) {
		return
	}
	if cfg.InboxID <= 0 {
		m.lo.Error("integration inbox is not configured, cannot import GitHub issues")
		return
	}

	actor, err := m.systemUser()
	if err != nil {
		m.lo.Error("error fetching system user for integration", "error", err)
		return
	}

	body, findings := m.redactText(ctx, cfg, strings.TrimSpace(issue.Body))
	if body == "" {
		body = "（issue 正文为空）"
	}
	title := strings.TrimSpace(issue.Title)
	if title == "" {
		title = "(无标题)"
	}

	author := issue.User.Login
	if author == "" {
		author = "github-user"
	}
	email := strings.TrimSpace(issue.User.Email)
	if email == "" {
		email = githubContactEmail(author)
	}

	contact := umodels.User{
		Email:            null.StringFrom(email),
		FirstName:        author,
		CustomAttributes: json.RawMessage(`{}`),
	}
	if err := m.users.ResolveContact(&contact, umodels.ContactSync); err != nil {
		m.lo.Error("error resolving GitHub contact", "repo", repo, "number", issue.Number, "error", err)
		return
	}

	// Claim last: everything before this point is idempotent, so the claim
	// window (where a crash would leave a pending row) is as small as possible.
	claimed, err := m.claimGitHubIssue(repo, cfg.RuleID, issue.Number, issue.HTMLURL, issue.State)
	if err != nil {
		m.lo.Error("error claiming GitHub issue", "repo", repo, "number", issue.Number, "error", err)
		return
	}
	if claimed == nil {
		m.lo.Debug("GitHub issue is already tracked or being imported, skipping", "repo", repo, "number", issue.Number)
		return
	}
	claimToken := claimed.ClaimToken

	// A previous attempt, recovered or not, may have created the conversation
	// before it died: the conversation carries a github_issue attribute from
	// the moment it is created. Reuse it instead of creating a duplicate.
	uuid, err := m.findGitHubConversation(issue.HTMLURL)
	if err != nil {
		m.lo.Error("error looking up the conversation of a crashed GitHub import", "repo", repo, "number", issue.Number, "error", err)
		m.releaseGitHubClaim(repo, cfg.RuleID, issue.Number, claimToken)
		return
	}

	isNew := uuid == ""
	if isNew {
		attributes := map[string]any{
			"source": "github",
		}
		writeGitHubIssueAttr(attributes, repo, issue.HTMLURL, issue.Number, m.linkedIssueAttrKey())
		subject := fmt.Sprintf("[GitHub %s#%d] %s", repo, issue.Number, title)

		_, uuid, err = m.convo.CreateConversation(
			contact.ID,
			cfg.InboxID,
			"",
			time.Now(),
			subject,
			true,
			nil,
			attributes,
			0,
			0,
		)
		if err != nil {
			m.lo.Error("error creating conversation for GitHub issue", "repo", repo, "number", issue.Number, "error", err)
			m.releaseGitHubClaim(repo, cfg.RuleID, issue.Number, claimToken)
			return
		}
	}

	imp := githubImport{
		cfg:        cfg,
		actor:      actor,
		contactID:  contact.ID,
		repo:       repo,
		ruleID:     cfg.RuleID,
		issue:      issue,
		body:       body,
		findings:   findings,
		uuid:       uuid,
		claimToken: claimToken,
		isNew:      isNew,
	}
	if err := m.completeGitHubImport(imp); err != nil {
		m.lo.Error("error completing GitHub import",
			"repo", repo, "number", issue.Number, "conversation_uuid", uuid, "error", err)
		if isNew {
			m.rollbackGitHubImport(repo, cfg.RuleID, issue.Number, uuid, claimToken)
			return
		}
		// The conversation predates this attempt, so it is left in place for the
		// next pass to finish through the github_issue attribute.
		m.releaseGitHubClaim(repo, cfg.RuleID, issue.Number, claimToken)
	}
}

// githubImport is one attempt at turning a GitHub issue into a conversation.
type githubImport struct {
	cfg        Config
	actor      umodels.User
	contactID  int
	repo       string
	ruleID     string
	issue      githubIssue
	body       string
	findings   []string
	uuid       string
	claimToken string
	isNew      bool
}

// rollbackGitHubImport removes what a failed attempt created. It first renews
// the claim, so an attempt that already lost it to another worker never deletes
// that worker's conversation.
func (m *Manager) rollbackGitHubImport(repo, ruleID string, number int, uuid, claimToken string) {
	owned, err := m.refreshGitHubClaim(repo, ruleID, number, claimToken)
	if err != nil {
		m.lo.Error("error refreshing GitHub issue claim for rollback", "repo", repo, "number", number, "error", err)
		return
	}
	if !owned {
		m.lo.Warn("GitHub issue claim was taken over, leaving its conversation alone", "repo", repo, "number", number)
		return
	}

	if uuid != "" {
		if err := m.convo.DeleteConversation(uuid); err != nil {
			// Keep the claim: the next pass adopts this conversation through its
			// github_issue attribute instead of creating a second one.
			m.lo.Error("error deleting conversation after import failure", "conversation_uuid", uuid, "error", err)
			return
		}
	}
	m.releaseGitHubClaim(repo, ruleID, number, claimToken)
}

// completeGitHubImport writes the issue body, links the mapping and tags the
// conversation. The mapping is linked last, so a crash before that point leaves
// a claim that the next pass recovers through the conversation's github_issue
// attribute instead of creating a duplicate conversation.
func (m *Manager) completeGitHubImport(imp githubImport) error {
	// Only a public incoming message means the issue body was already imported.
	// Automation replies, welcome messages and private notes must not suppress
	// it.
	messages, _, err := m.convo.GetConversationMessages(imp.uuid, 1, 1, boolPtr(false), []string{cmodels.MessageIncoming})
	if err != nil {
		return err
	}

	if len(messages) == 0 {
		// The body is stored as HTML so the images it embeds are rendered. Only
		// images are converted; the rest of the Markdown stays escaped text, so
		// links written by strangers never become clickable HTML.
		body := strings.ReplaceAll(markdownImagesToHTML(html.EscapeString(imp.body)), "\n", "<br/>")
		content := fmt.Sprintf("%s<br/><br/>---<br/>来源：GitHub %s#%d<br/>链接：%s",
			body, html.EscapeString(imp.repo), imp.issue.Number, html.EscapeString(imp.issue.HTMLURL))
		if _, err := m.convo.CreateContactMessage(nil, imp.contactID, imp.uuid, content, cmodels.ContentTypeHTML, imp.isNew, "", imp.actor.ID); err != nil {
			return err
		}
	}

	linked, err := m.updateGitHubIssueConversation(imp.repo, imp.ruleID, imp.issue.Number, imp.uuid, imp.claimToken)
	if err != nil {
		return err
	}
	if !linked {
		return fmt.Errorf("GitHub issue %s#%d is no longer claimed by this attempt", imp.repo, imp.issue.Number)
	}

	if conv, err := m.convo.GetConversation(0, imp.uuid, ""); err == nil {
		m.addTags(conv, imp.actor, imp.cfg.GitHubTags)
	}
	if imp.isNew {
		target, _ := statusMappingTarget(imp.cfg, imp.issue.State, githubLabelNames(imp.issue.Labels))
		if target != "" {
			if err := m.setConversationStatus(imp.uuid, target, imp.actor); err != nil {
				m.lo.Error("error applying GitHub mapped status", "repo", imp.repo, "number", imp.issue.Number, "error", err)
			} else if err := m.updateGitHubMappedStatus(imp.repo, imp.ruleID, imp.issue.Number, target); err != nil {
				m.lo.Error("error recording GitHub mapped status", "repo", imp.repo, "number", imp.issue.Number, "error", err)
			}
		}
	}
	m.auditRedaction(imp.actor, imp.uuid, imp.findings, fmt.Sprintf("GitHub %s#%d", imp.repo, imp.issue.Number))
	m.lo.Info("imported GitHub issue", "repo", imp.repo, "number", imp.issue.Number, "conversation_uuid", imp.uuid)
	return nil
}

// githubIssueMatchesLabels reports whether an issue passes the label filter.
// The filter is an OR: an issue passes when it carries any of the listed
// labels. An empty filter passes every issue.
func githubIssueMatchesLabels(filter []string, labels []githubLabel) bool {
	if len(filter) == 0 {
		return true
	}
	for _, want := range filter {
		for _, label := range labels {
			if strings.EqualFold(strings.TrimSpace(label.Name), strings.TrimSpace(want)) {
				return true
			}
		}
	}
	return false
}

// syncGitHubOutbound pushes new public agent replies as issue comments.
func (m *Manager) syncGitHubOutbound(ctx context.Context, cfg Config, gh *githubClient, mapping models.GitHubIssue) {
	messages, err := m.outgoingMessagesSince(mapping.ConversationUUID, mapping.LastOutgoingMessageID)
	if err != nil {
		m.lo.Error("error loading conversation replies for GitHub", "conversation_uuid", mapping.ConversationUUID, "error", err)
		return
	}

	actor, err := m.systemUser()
	if err != nil {
		m.lo.Error("error fetching system user for integration", "error", err)
		return
	}

	cursor := mapping.LastOutgoingMessageID
	for _, message := range messages {
		if int64(message.ID) <= cursor {
			continue
		}

		text := strings.TrimSpace(message.TextContent)
		if text == "" {
			text = strings.TrimSpace(message.Content)
		}
		if text == "" || hasAutoMarker(text, cfg.BrandName) {
			cursor = int64(message.ID)
			continue
		}

		safe, findings := m.redactComment(ctx, cfg, text)
		if safe == "" {
			cursor = int64(message.ID)
			continue
		}

		if err := gh.createComment(ctx, mapping.Repo, mapping.IssueNumber, autoMarkerFor(cfg.BrandName)+"\n"+safe); err != nil {
			m.lo.Error("error pushing reply to GitHub", "repo", mapping.Repo, "number", mapping.IssueNumber, "error", err)
			break
		}
		m.auditRedaction(actor, mapping.ConversationUUID, findings, fmt.Sprintf("工单回复 -> GitHub %s#%d", mapping.Repo, mapping.IssueNumber))
		cursor = int64(message.ID)
	}

	if err := m.updateGitHubCursors(mapping.Repo, mapping.RuleID, mapping.IssueNumber, mapping.LastCommentID, cursor, mapping.IssueState); err != nil {
		m.lo.Error("error updating GitHub cursors", "repo", mapping.Repo, "number", mapping.IssueNumber, "error", err)
	}
}

// outgoingMessagesSince returns the public outgoing messages newer than cursor
// in chronological order.
func (m *Manager) outgoingMessagesSince(conversationUUID string, cursor int64) ([]cmodels.Message, error) {
	return m.messagesSince(conversationUUID, cursor, cmodels.MessageOutgoing)
}

// incomingMessagesSince returns the public incoming messages newer than cursor
// in chronological order.
func (m *Manager) incomingMessagesSince(conversationUUID string, cursor int64) ([]cmodels.Message, error) {
	return m.messagesSince(conversationUUID, cursor, cmodels.MessageIncoming)
}

// messagesSince pages backwards until it reaches the cursor, so a backlog
// larger than one page is not silently skipped.
func (m *Manager) messagesSince(conversationUUID string, cursor int64, msgType string) ([]cmodels.Message, error) {
	const maxPages = 20

	messages := []cmodels.Message{}
	seen := map[int]bool{}
	truncated := true
	for page := 1; page <= maxPages; page++ {
		batch, _, err := m.convo.GetConversationMessages(conversationUUID, page, pageSize, boolPtr(false), []string{msgType})
		if err != nil {
			return nil, err
		}

		reached := false
		for _, message := range batch {
			if int64(message.ID) <= cursor {
				reached = true
				break
			}
			if seen[message.ID] {
				continue
			}
			seen[message.ID] = true
			messages = append(messages, message)
		}
		if reached || len(batch) < pageSize {
			truncated = false
			break
		}
	}
	if truncated {
		m.lo.Warn("outbound sync hit the page limit, older messages may be skipped",
			"conversation_uuid", conversationUUID,
			"messages", len(messages))
	}

	slices.Reverse(messages)
	return messages, nil
}

// syncGitHubComments imports new issue comments as private notes.
func (m *Manager) syncGitHubComments(ctx context.Context, cfg Config, gh *githubClient, mapping models.GitHubIssue) {
	if !cfg.GitHubSyncComments {
		return
	}
	comments, err := gh.listComments(ctx, mapping.Repo, mapping.IssueNumber)
	if err != nil {
		m.lo.Error("error listing GitHub comments", "repo", mapping.Repo, "number", mapping.IssueNumber, "error", err)
		return
	}

	cursor := mapping.LastCommentID
	for _, comment := range comments {
		if comment.ID <= cursor {
			continue
		}

		text := strings.TrimSpace(comment.Body)
		if text == "" || hasAutoMarker(text, cfg.BrandName) {
			cursor = comment.ID
			continue
		}

		if err := m.importGitHubComment(ctx, cfg, mapping, comment.User.Login, text, comment.HTMLURL); err != nil {
			m.lo.Error("error writing GitHub comment into conversation", "conversation_uuid", mapping.ConversationUUID, "error", err)
			break
		}
		cursor = comment.ID
	}

	if err := m.updateGitHubCursors(mapping.Repo, mapping.RuleID, mapping.IssueNumber, cursor, mapping.LastOutgoingMessageID, mapping.IssueState); err != nil {
		m.lo.Error("error updating GitHub comment cursor", "repo", mapping.Repo, "number", mapping.IssueNumber, "error", err)
	}
}

// discoverGitHubMappings adopts mappings stored as conversation custom
// attributes by the previous adapter, without replaying history.
func (m *Manager) discoverGitHubMappings(ctx context.Context, cfg Config, gh *githubClient) {
	for page := 1; page <= 100; page++ {
		rows, err := m.listConversationsWithAttr("github_issue", page, pageSize)
		if err != nil {
			m.lo.Error("error listing conversations with GitHub attribute", "error", err)
			return
		}
		for _, row := range rows {
			conv, err := m.convo.GetConversation(0, row.UUID, "")
			if err != nil {
				continue
			}
			attrs := conversationCustomAttributes(conv)
			repo, number := firstGitHubIssueAttr(attrs)
			if repo == "" || number == 0 {
				continue
			}
			if !slices.Contains(cfg.GitHubRepositories, repo) {
				continue
			}
			issueURL := githubIssueAttrs(attrs)[repo]
			if issueURL == "" {
				issueURL, _ = attrs["github_issue"].(string)
			}
			existing, err := m.getGitHubIssue(repo, number)
			if err != nil {
				continue
			}
			// Already linked to a conversation; only repair a failed mirror write.
			if existing != nil && existing.ConversationUUID != "" {
				if existing.ConversationUUID != conv.UUID {
					continue
				}
				targetURL := existing.IssueURL
				if targetURL == "" {
					targetURL = issueURL
				}
				if err := m.mirrorLinkedIssueAttr(conv, targetURL); err != nil {
					m.lo.Error("error repairing linked GitHub issue mirror", "conversation_uuid", existing.ConversationUUID, "error", err)
				}
				continue
			}

			lastOutgoing, err := m.maxOutgoingMessageID(row.UUID)
			if err != nil {
				m.lo.Error("error reading outgoing message cursor", "conversation_uuid", row.UUID, "error", err)
				continue
			}
			var lastComment int64
			if comments, err := gh.listComments(ctx, repo, number); err == nil {
				for _, comment := range comments {
					lastComment = max(lastComment, comment.ID)
				}
			}

			if existing == nil {
				if err := m.insertGitHubIssue(repo, "", number, row.UUID, issueURL, "open", lastComment, lastOutgoing); err != nil {
					m.lo.Error("error adopting GitHub issue mapping", "repo", repo, "number", number, "error", err)
					continue
				}
			} else {
				// A baselined row exists for this issue; attach the conversation
				// without replaying history. An empty token only matches a row
				// without a claim, so a live claim is never stolen.
				linked, err := m.updateGitHubIssueConversation(repo, "", number, row.UUID, "")
				if err != nil {
					m.lo.Error("error attaching conversation to baselined GitHub issue", "repo", repo, "number", number, "error", err)
					continue
				}
				if !linked {
					m.lo.Debug("GitHub issue is claimed by an import, skipping adoption", "repo", repo, "number", number)
					continue
				}
				if err := m.updateGitHubCursors(repo, existing.RuleID, number, lastComment, lastOutgoing, existing.IssueState); err != nil {
					m.lo.Error("error initialising GitHub cursors", "repo", repo, "number", number, "error", err)
					continue
				}
			}
			if err := m.mirrorLinkedIssueAttr(conv, issueURL); err != nil {
				m.lo.Error("error mirroring adopted GitHub issue URL", "conversation_uuid", row.UUID, "error", err)
				continue
			}
			m.lo.Info("adopted existing GitHub issue", "repo", repo, "number", number, "conversation_uuid", row.UUID)
		}
		if len(rows) < pageSize {
			return
		}
	}
}

// attrInt converts a custom attribute value to an int.
func attrInt(attrs map[string]any, key string) int {
	switch value := attrs[key].(type) {
	case float64:
		return int(value)
	case int:
		return value
	case json.Number:
		n, err := value.Int64()
		if err != nil {
			return 0
		}
		return int(n)
	case string:
		n, err := strconv.Atoi(value)
		if err != nil {
			return 0
		}
		return n
	}
	return 0
}
