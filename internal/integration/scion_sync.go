package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/dbutil"
	"github.com/abhinavxd/libredesk/internal/integration/models"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/volatiletech/null/v9"
)

// scionEmailUnsafeRE matches characters that are not safe in an email local
// part. Scion author names are free-form, so they never go into an address raw.
var scionEmailUnsafeRE = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

// scionContactEmail builds the contact email for a Scion author. The invalid
// TLD guarantees the address is never mailed by mistake.
func scionContactEmail(integrationID int, author string) string {
	local := strings.Trim(scionEmailUnsafeRE.ReplaceAllString(author, "-"), "-.")
	if local == "" {
		local = "unknown"
	}
	return fmt.Sprintf("%s@scion-%d.invalid", local, integrationID)
}

// reconcileScion runs one pass over the configured repositories.
func (m *Manager) reconcileScion(ctx context.Context, cfg Config) {
	for _, repo := range cfg.ScionRepositories {
		sc, err := newScionClient(cfg, repo)
		if err != nil {
			m.lo.Error("error creating Scion client", "repo", repo, "error", err)
			continue
		}
		m.reconcileScionRepo(ctx, cfg, sc, repo)
	}
}

// reconcileScionRepo imports issues when inbound is on and creates issues plus
// SLA reminders when outbound is on. Mapped issues always mirror comments.
func (m *Manager) reconcileScionRepo(ctx context.Context, cfg Config, sc *scionClient, repo string) {
	if cfg.ScionInboundEnabled {
		issues, err := sc.listIssues(ctx)
		if err != nil {
			m.lo.Error("error listing Scion issues", "repo", repo, "error", err)
		}
		if len(issues) >= scionMaxIssuePages*scionPageSize {
			m.lo.Warn("Scion issue listing hit the page limit, older issues may not be synced", "repo", repo, "issues", len(issues))
		}
		m.importScionIssues(ctx, cfg, sc, repo, issues)
	}

	if cfg.ScionOutboundEnabled {
		for _, rule := range cfg.outboundRulesEffective() {
			ruleCfg := cfg.forRule(rule)
			if repo != ruleCfg.scionOutboundRepository() || triggerEmpty(ruleCfg.Trigger) {
				continue
			}
			for page := 1; page <= 100; page++ {
				uuids, err := m.listConversationsForOutbound(ruleCfg.Trigger, page, pageSize)
				if err != nil {
					m.lo.Error("error listing conversations for the Scion outbound trigger", "error", err)
					break
				}
				for _, uuid := range uuids {
					conv, err := m.convo.GetConversation(0, uuid, "")
					if err != nil {
						continue
					}
					m.syncTicketToScion(ctx, ruleCfg, sc, conv, repo)
				}
				if len(uuids) < pageSize {
					break
				}
			}
		}
	}

	mappings, err := m.listScionIssues()
	if err != nil {
		m.lo.Error("error listing Scion issue mappings", "error", err)
		return
	}
	for _, mapping := range mappings {
		if mapping.IntegrationID != cfg.ID || mapping.IssueNumber == 0 || mapping.Repo != repo {
			continue
		}
		unlock := m.locks.lock(gitlabIssueLockKey(mapping.Repo, mapping.IssueNumber))
		m.syncScionIssue(ctx, cfg, sc, mapping)
		if cfg.ScionOutboundEnabled {
			if conv, err := m.convo.GetConversation(0, mapping.ConversationUUID, ""); err == nil {
				m.syncSLAForScionConversation(ctx, cfg.ruleConfigForMapping(mapping.RuleID), sc, conv, mapping)
			}
		}
		unlock()
	}
}

// syncScionConversation schedules outbound work for a single conversation right
// after an event. Comments keep arriving through the periodic pass.
func (m *Manager) syncScionConversation(ctx context.Context, cfg Config, conv cmodels.Conversation) {
	if cfg.ScionOutboundEnabled {
		for _, rule := range cfg.outboundRulesEffective() {
			ruleCfg := cfg.forRule(rule)
			repo := ruleCfg.scionOutboundRepository()
			if repo == "" {
				continue
			}
			sc, err := newScionClient(ruleCfg, repo)
			if err != nil {
				m.lo.Error("error creating Scion client", "repo", repo, "error", err)
				continue
			}
			m.syncTicketToScion(ctx, ruleCfg, sc, conv, repo)
		}
	}

	mappings, err := m.listScionIssuesByConversation(conv.UUID)
	if err != nil {
		m.lo.Error("error reading Scion mappings", "conversation_uuid", conv.UUID, "error", err)
		return
	}
	for _, mapping := range mappings {
		if mapping.IntegrationID != cfg.ID || mapping.IssueNumber == 0 || !slices.Contains(cfg.ScionRepositories, mapping.Repo) {
			continue
		}
		mappingCfg := cfg.ruleConfigForMapping(mapping.RuleID)
		sc, err := newScionClient(mappingCfg, mapping.Repo)
		if err != nil {
			m.lo.Error("error creating Scion client", "repo", mapping.Repo, "error", err)
			continue
		}
		unlock := m.locks.lock(gitlabIssueLockKey(mapping.Repo, mapping.IssueNumber))
		m.syncSLAForScionConversation(ctx, mappingCfg, sc, conv, mapping)
		m.syncScionOutbound(ctx, mappingCfg, sc, mapping)
		unlock()
	}
}

// scionIssueWithinInboundWindow applies the first-run baseline.
func scionIssueWithinInboundWindow(cfg Config, createdAt time.Time) bool {
	if !cfg.ScionBaselineOnFirstRun {
		return true
	}
	if cfg.ScionInboundSince.IsZero() {
		return false
	}
	return !createdAt.Before(cfg.ScionInboundSince)
}

// importScionIssues imports open issues that are not tracked yet.
func (m *Manager) importScionIssues(ctx context.Context, cfg Config, sc *scionClient, repo string, issues []scionIssue) {
	if !cfg.ScionInboundEnabled {
		return
	}
	if cfg.ScionBaselineOnFirstRun && cfg.ScionInboundSince.IsZero() {
		return
	}
	for _, issue := range issues {
		unlock := m.locks.lock(gitlabIssueLockKey(repo, issue.Number))
		m.importScionIssue(ctx, cfg, sc, repo, issue)
		unlock()
	}
}

// scionIssueNeedsImport filters issues before any mapping lookup. Outbound
// issues carry the marker and must never come back as tickets, only open issues
// matching the label filter are imported, and the first-run baseline skips
// older issues.
func scionIssueNeedsImport(cfg Config, issue scionIssue) bool {
	if issue.Number <= 0 || hasAnyConversationMarker(issue.Body, cfg.BrandName) {
		return false
	}
	// The listing asks for open issues only, so an omitted state (proto3 drops
	// default values) still means open.
	if issue.State != "" && issue.State != "open" {
		return false
	}
	if !scionIssueWithinInboundWindow(cfg, issue.created()) {
		return false
	}
	return gitlabIssueMatchesLabels(cfg.ScionInboundLabels, issue.Labels)
}

// importScionIssue creates one ticket for an issue, unless it is already
// mapped, was created by the outbound sync, or falls before the baseline.
// handled is false when the issue was intentionally skipped.
func (m *Manager) importScionIssue(ctx context.Context, cfg Config, sc *scionClient, repo string, issue scionIssue) (handled bool, err error) {
	if !scionIssueNeedsImport(cfg, issue) {
		return false, nil
	}

	existing, err := m.findScionIssue(repo, issue.Number)
	if err != nil {
		m.lo.Error("error reading Scion issue mapping", "repo", repo, "issue_number", issue.Number, "error", err)
		return false, fmt.Errorf("reading Scion issue mapping: %w", err)
	}
	if existing != nil {
		if existing.ConversationUUID != "" {
			if conv, err := m.convo.GetConversation(0, existing.ConversationUUID, ""); err != nil {
				m.lo.Error("error reading conversation for linked Scion issue", "conversation_uuid", existing.ConversationUUID, "error", err)
			} else if err := m.mirrorLinkedIssueAttr(conv, sc.issueURL(issue.Number)); err != nil {
				m.lo.Error("error repairing linked Scion issue mirror", "conversation_uuid", existing.ConversationUUID, "error", err)
			}
		}
		return true, nil
	}

	// An earlier import may have created the conversation (and stored the issue
	// URL on it) before it crashed. Adopt that conversation instead of creating
	// a duplicate ticket.
	conversationUUID, err := m.findScionConversationByIssueURL(sc.issueURL(issue.Number))
	if err != nil {
		m.lo.Error("error looking up the conversation of a Scion issue", "repo", repo, "issue_number", issue.Number, "error", err)
		return false, fmt.Errorf("looking up the conversation of the Scion issue: %w", err)
	}
	if conversationUUID != "" {
		return m.adoptScionConversation(ctx, cfg, sc, conversationUUID, repo, issue)
	}

	if cfg.InboxID <= 0 {
		m.lo.Error("integration inbox is not configured, cannot import Scion issues")
		return false, fmt.Errorf("integration inbox is not configured")
	}

	actor, err := m.systemUser()
	if err != nil {
		m.lo.Error("error fetching system user for Scion import", "error", err)
		return false, fmt.Errorf("fetching the system user: %w", err)
	}

	author := strings.TrimSpace(issue.Author)
	if author == "" {
		author = "unknown"
	}
	contact := umodels.User{
		Email:            null.StringFrom(scionContactEmail(cfg.ID, author)),
		FirstName:        author,
		ExternalUserID:   null.StringFrom(fmt.Sprintf("scion:%d:%s", cfg.ID, author)),
		CustomAttributes: json.RawMessage(`{}`),
	}
	if err := m.users.ResolveContact(&contact, umodels.ContactSync); err != nil {
		m.lo.Error("error resolving Scion contact", "repo", repo, "issue_number", issue.Number, "error", err)
		return false, fmt.Errorf("resolving the Scion contact: %w", err)
	}

	title := strings.TrimSpace(issue.Title)
	if title == "" {
		title = "(无标题)"
	}
	url := sc.issueURL(issue.Number)
	subject := fmt.Sprintf("[Scion %s#%d] %s", repo, issue.Number, title)
	linkedKey := m.linkedIssueAttrKey()
	attributes := map[string]any{
		"scion_issue":        url,
		"scion_repo":         repo,
		"scion_issue_number": issue.Number,
		"source":             "scion",
	}
	setLinkedIssueAttr(attributes, linkedKey, url)
	_, conversationUUID, err = m.convo.CreateConversation(
		contact.ID,
		cfg.InboxID,
		"",
		time.Now(),
		subject,
		false,
		nil,
		attributes,
		0,
		0,
	)
	if err != nil {
		m.lo.Error("error creating conversation for Scion issue", "repo", repo, "issue_number", issue.Number, "error", err)
		return false, fmt.Errorf("creating the conversation: %w", err)
	}

	findings, err := m.writeScionIssueBody(ctx, cfg, sc, actor, contact.ID, conversationUUID, repo, issue, url, true)
	if err != nil {
		m.lo.Error("error writing Scion issue body into conversation", "conversation_uuid", conversationUUID, "error", err)
		return false, fmt.Errorf("writing the issue body: %w", err)
	}

	linked, err := m.insertScionIssue(cfg.ID, conversationUUID, cfg.RuleID, repo, issue.Number, url, issue.State, 0, 0, 0, "")
	if err != nil {
		if dbutil.IsUniqueViolationError(err) {
			m.lo.Warn("Scion issue is already mapped to another conversation, removing the new conversation",
				"conversation_uuid", conversationUUID,
				"repo", repo,
				"issue_number", issue.Number)
			if deleteErr := m.convo.DeleteConversation(conversationUUID); deleteErr != nil {
				m.lo.Error("error deleting conversation after Scion mapping conflict", "conversation_uuid", conversationUUID, "error", deleteErr)
			}
			return false, fmt.Errorf("Scion issue is already mapped to another conversation")
		}
		m.lo.Error("error storing Scion issue mapping", "conversation_uuid", conversationUUID, "issue_number", issue.Number, "error", err)
		return false, fmt.Errorf("storing the issue mapping: %w", err)
	}
	if linked == nil {
		m.lo.Warn("Scion issue mapping was linked by another attempt", "conversation_uuid", conversationUUID, "issue_number", issue.Number)
		return true, nil
	}

	if conv, err := m.convo.GetConversation(0, conversationUUID, ""); err == nil {
		m.addTags(conv, actor, cfg.ScionTags)
	}
	var finalErr error
	target, _ := statusMappingTarget(cfg, issue.State, issue.Labels)
	if target != "" {
		if err := m.setConversationStatus(conversationUUID, target, actor); err != nil {
			m.lo.Error("error applying Scion mapped status", "conversation_uuid", conversationUUID, "error", err)
			finalErr = fmt.Errorf("applying the mapped status: %w", err)
		} else if err := m.updateScionMappedStatus(linked.ID, target); err != nil {
			m.lo.Error("error recording Scion mapped status", "conversation_uuid", conversationUUID, "error", err)
			finalErr = fmt.Errorf("recording the mapped status: %w", err)
		}
	}
	m.auditRedaction(actor, conversationUUID, findings, fmt.Sprintf("Scion %s#%d", repo, issue.Number))
	m.lo.Info("imported Scion issue", "repo", repo, "issue_number", issue.Number, "conversation_uuid", conversationUUID)
	return true, finalErr
}

// findScionConversationByIssueURL finds a conversation left behind by an import
// that crashed before writing its mapping.
func (m *Manager) findScionConversationByIssueURL(issueURL string) (string, error) {
	if issueURL == "" {
		return "", nil
	}
	for page := 1; page <= 100; page++ {
		rows, err := m.listConversationsWithAttr("scion_issue", page, pageSize)
		if err != nil {
			return "", err
		}
		for _, row := range rows {
			attrs := map[string]any{}
			if len(row.CustomAttributes) == 0 || json.Unmarshal(row.CustomAttributes, &attrs) != nil {
				continue
			}
			if url, _ := attrs["scion_issue"].(string); url == issueURL {
				return row.UUID, nil
			}
		}
		if len(rows) < pageSize {
			break
		}
	}
	return "", nil
}

// adoptScionConversation links an issue to the conversation a crashed import
// already created, baselining its comments so the history is not replayed.
func (m *Manager) adoptScionConversation(ctx context.Context, cfg Config, sc *scionClient, conversationUUID, repo string, issue scionIssue) (bool, error) {
	actor, err := m.systemUser()
	if err != nil {
		m.lo.Error("error fetching system user for Scion import", "error", err)
		return false, fmt.Errorf("fetching the system user: %w", err)
	}
	conv, err := m.convo.GetConversation(0, conversationUUID, "")
	if err != nil {
		m.lo.Error("error reading conversation of adopted Scion issue", "conversation_uuid", conversationUUID, "issue_number", issue.Number, "error", err)
		return false, fmt.Errorf("reading the conversation: %w", err)
	}
	url := sc.issueURL(issue.Number)
	findings, err := m.writeScionIssueBody(ctx, cfg, sc, actor, conv.ContactID, conversationUUID, repo, issue, url, false)
	if err != nil {
		m.lo.Error("error writing Scion issue body into adopted conversation", "conversation_uuid", conversationUUID, "issue_number", issue.Number, "error", err)
		return false, fmt.Errorf("writing the issue body: %w", err)
	}

	var lastCommentID int64
	if comments, err := sc.listComments(ctx, issue.Number); err == nil {
		for _, comment := range comments {
			lastCommentID = max(lastCommentID, comment.ID)
		}
	}
	lastOutgoingID, lastIncomingID, err := m.maxPublicMessageIDs(conversationUUID)
	if err != nil {
		m.lo.Error("error reading message cursors for adopted Scion issue", "conversation_uuid", conversationUUID, "error", err)
		return false, fmt.Errorf("reading message cursors: %w", err)
	}

	linked, err := m.insertScionIssue(cfg.ID, conversationUUID, cfg.RuleID, repo, issue.Number, url, issue.State, lastCommentID, lastOutgoingID, lastIncomingID, "")
	if err != nil {
		m.lo.Error("error storing adopted Scion issue mapping", "conversation_uuid", conversationUUID, "issue_number", issue.Number, "error", err)
		return false, fmt.Errorf("storing the issue mapping: %w", err)
	}
	if linked == nil {
		m.lo.Warn("adopted Scion issue mapping was linked by another attempt", "conversation_uuid", conversationUUID, "issue_number", issue.Number)
		return true, nil
	}
	if err := m.mirrorLinkedIssueAttr(conv, url); err != nil {
		m.lo.Error("error mirroring adopted Scion issue URL", "conversation_uuid", conversationUUID, "error", err)
	}
	m.addTags(conv, actor, cfg.ScionTags)
	m.auditRedaction(actor, conversationUUID, findings, fmt.Sprintf("Scion %s#%d", repo, issue.Number))
	m.lo.Info("adopted Scion issue for existing conversation", "conversation_uuid", conversationUUID, "issue_number", issue.Number)
	return true, nil
}

// writeScionIssueBody stores the issue description as the opening contact
// message, unless the conversation already has a public incoming message from
// an earlier import attempt that crashed before linking its mapping.
func (m *Manager) writeScionIssueBody(ctx context.Context, cfg Config, sc *scionClient, actor umodels.User, contactID int, conversationUUID, repo string, issue scionIssue, url string, isNew bool) ([]string, error) {
	body, findings := m.redactText(ctx, cfg, strings.TrimSpace(issue.Body))
	if body == "" {
		body = "（issue 正文为空）"
	}

	messages, _, err := m.convo.GetConversationMessages(conversationUUID, 1, 1, boolPtr(false), []string{cmodels.MessageIncoming})
	if err != nil {
		return findings, err
	}
	if len(messages) > 0 {
		return findings, nil
	}

	staged, media := m.stageScionImages(ctx, sc, body, actor.ID)
	content := fmt.Sprintf(
		"%s<br/><br/>---<br/>来源：Scion %s#%d<br/>链接：%s",
		strings.ReplaceAll(markdownImagesToHTML(html.EscapeString(staged)), "\n", "<br/>"),
		html.EscapeString(repo),
		issue.Number,
		html.EscapeString(url),
	)
	if _, err := m.convo.CreateContactMessage(media, contactID, conversationUUID, content, cmodels.ContentTypeHTML, isNew, "", actor.ID); err != nil {
		return findings, err
	}
	return findings, nil
}

// syncScionIssue imports new comments into the conversation and mirrors the
// issue state. handled is false when the mapped conversation no longer exists.
func (m *Manager) syncScionIssue(ctx context.Context, cfg Config, sc *scionClient, mapping models.ScionIssue) (handled bool, err error) {
	conv, err := m.convo.GetConversation(0, mapping.ConversationUUID, "")
	if err != nil {
		m.lo.Debug("integration skipping unavailable conversation", "conversation_uuid", mapping.ConversationUUID, "error", err)
		return false, nil
	}

	var firstErr error
	recordErr := func(err error) {
		if firstErr == nil {
			firstErr = err
		}
	}

	lastCommentID := mapping.LastCommentID
	if cfg.ScionSyncComments {
		comments, err := sc.listComments(ctx, mapping.IssueNumber)
		if err != nil {
			if httpStatus(err) == http.StatusNotFound {
				return true, m.removeStaleScionMapping(ctx, sc, mapping)
			}
			m.lo.Error("error listing Scion comments", "repo", mapping.Repo, "issue_number", mapping.IssueNumber, "error", err)
			return true, fmt.Errorf("listing Scion comments: %w", err)
		}
		for _, comment := range comments {
			if comment.ID <= lastCommentID {
				continue
			}
			text := strings.TrimSpace(comment.Body)
			if text == "" || hasAutoMarker(text, cfg.BrandName) {
				lastCommentID = comment.ID
				continue
			}
			if err := m.importScionComment(ctx, cfg, sc, mapping, comment, sc.issueURL(mapping.IssueNumber)); err != nil {
				m.lo.Error("error writing Scion comment into conversation", "conversation_uuid", conv.UUID, "comment_id", comment.ID, "error", err)
				recordErr(fmt.Errorf("writing comment %d: %w", comment.ID, err))
				break
			}
			lastCommentID = comment.ID
		}
	}

	issueState := mapping.IssueState
	cursorState := issueState
	issueLabels := []string{}
	issueFetched := false
	var issue scionIssue
	fetched, err := sc.getIssue(ctx, mapping.IssueNumber)
	if err != nil {
		if httpStatus(err) == http.StatusNotFound {
			return true, m.removeStaleScionMapping(ctx, sc, mapping)
		}
		m.lo.Error("error fetching Scion issue state", "repo", mapping.Repo, "issue_number", mapping.IssueNumber, "error", err)
		recordErr(fmt.Errorf("fetching the Scion issue: %w", err))
	} else {
		issue = fetched
		issueFetched = true
		issueState = issue.State
		cursorState = issueState
		issueLabels = issue.Labels
	}

	if err := m.handleScionDigest(ctx, cfg, sc, mapping, issue, issueFetched); err != nil {
		m.lo.Error("error handling Scion digest", "conversation_uuid", conv.UUID, "issue_number", mapping.IssueNumber, "error", err)
		recordErr(fmt.Errorf("handling the Scion digest: %w", err))
	}

	if issueFetched && issue.State == "closed" && mapping.IssueState != "closed" {
		_, closesByRule := statusMappingTarget(cfg, issue.State, issue.Labels)
		ruleApplied := closesByRule && mapping.MappedStatus != ""
		closeErr := m.notifyScionIssueClosed(ctx, cfg, sc, mapping, issue, !ruleApplied)
		if closeErr != nil {
			m.lo.Error("error writing Scion close note", "conversation_uuid", conv.UUID, "error", closeErr)
			recordErr(fmt.Errorf("writing the close note: %w", closeErr))
		} else if !ruleApplied && !closesByRule && cfg.CloseOnClose {
			if err := m.updateScionMappedStatus(mapping.ID, cfg.ClosedStatus); err != nil {
				m.lo.Error("error recording the Scion closed status", "issue_number", mapping.IssueNumber, "error", err)
				recordErr(fmt.Errorf("recording the closed status: %w", err))
			}
		}
	}

	if issueFetched {
		if _, err := m.applyScionStatusMapping(cfg, mapping, issueState, issueLabels); err != nil {
			m.lo.Error("error applying Scion status mapping", "issue_number", mapping.IssueNumber, "error", err)
			recordErr(fmt.Errorf("applying the status mapping: %w", err))
		}
	}
	m.syncScionOutbound(ctx, cfg.ruleConfigForMapping(mapping.RuleID), sc, mapping)
	// Reopen is edge-triggered; keep the old state when this sync failed so the
	// next sync retries the comment import and the reopen flush.
	if firstErr != nil && issueFetched && mapping.IssueState == "closed" && issue.State == "open" {
		cursorState = mapping.IssueState
	}
	if err := m.updateScionCursor(mapping.ID, lastCommentID, mapping.LastOutgoingMessageID, mapping.LastIncomingMessageID, cursorState); err != nil {
		m.lo.Error("error updating Scion issue cursor", "issue_number", mapping.IssueNumber, "error", err)
		recordErr(fmt.Errorf("updating the issue cursor: %w", err))
	}
	return true, firstErr
}

// Messages imported from a tracker carry source metadata and must never be
// posted back as new comments.
func (m *Manager) syncScionOutbound(ctx context.Context, cfg Config, sc *scionClient, mapping models.ScionIssue) {
	if !cfg.ScionSyncReplies || mapping.IssueNumber == 0 {
		return
	}
	latest, err := m.getScionIssue(mapping.IntegrationID, mapping.ConversationUUID, mapping.RuleID)
	if err != nil {
		m.lo.Error("error refreshing Scion mapping for reply sync", "issue_number", mapping.IssueNumber, "error", err)
		return
	}
	if latest == nil || latest.IntegrationID != cfg.ID || latest.IssueNumber == 0 || latest.Repo != sc.repo {
		return
	}
	mapping = *latest

	outgoing, err := m.outgoingMessagesSince(mapping.ConversationUUID, mapping.LastOutgoingMessageID)
	if err != nil {
		m.lo.Error("error loading agent replies for Scion", "conversation_uuid", mapping.ConversationUUID, "error", err)
		return
	}
	incoming, err := m.incomingMessagesSince(mapping.ConversationUUID, mapping.LastIncomingMessageID)
	if err != nil {
		m.lo.Error("error loading customer messages for Scion", "conversation_uuid", mapping.ConversationUUID, "error", err)
		return
	}
	if len(outgoing) == 0 && len(incoming) == 0 {
		return
	}

	conv, err := m.convo.GetConversation(0, mapping.ConversationUUID, "")
	if err != nil {
		m.lo.Error("error reading conversation for Scion reply sync", "conversation_uuid", mapping.ConversationUUID, "error", err)
		return
	}
	customerLabel := scionCustomerLabel(conv)

	outCursor := mapping.LastOutgoingMessageID
	inCursor := mapping.LastIncomingMessageID
	oi, ii := 0, 0
loop:
	for oi < len(outgoing) || ii < len(incoming) {
		useOutgoing := ii >= len(incoming) || (oi < len(outgoing) && outgoing[oi].ID < incoming[ii].ID)
		if useOutgoing {
			message := outgoing[oi]
			oi++
			if int64(message.ID) <= outCursor {
				continue
			}
			if message.Status == cmodels.MessageStatusPending {
				continue
			}
			if message.Status != cmodels.MessageStatusSent {
				outCursor = int64(message.ID)
				continue
			}
			if message.SenderType != cmodels.SenderTypeAgent || message.HasCSAT() || hasTrackerSourceMeta(message.Meta) {
				outCursor = int64(message.ID)
				continue
			}
			text := strings.TrimSpace(messageText(&message))
			if text == "" || hasAutoMarker(text, cfg.BrandName) {
				outCursor = int64(message.ID)
				continue
			}
			safe, findings := m.redactComment(ctx, cfg, text)
			if safe == "" {
				outCursor = int64(message.ID)
				continue
			}
			if err := sc.createComment(ctx, mapping.IssueNumber, autoMarkerFor(cfg.BrandName)+"\n"+safe); err != nil {
				m.lo.Error("error pushing reply to Scion", "repo", mapping.Repo, "issue_number", mapping.IssueNumber, "error", err)
				break loop
			}
			m.auditScionRedaction(mapping, findings, "工单回复")
			outCursor = int64(message.ID)
			continue
		}

		message := incoming[ii]
		ii++
		if int64(message.ID) <= inCursor {
			continue
		}
		if message.Status != cmodels.MessageStatusReceived {
			inCursor = int64(message.ID)
			continue
		}
		if message.SenderType != cmodels.SenderTypeContact || hasTrackerSourceMeta(message.Meta) {
			inCursor = int64(message.ID)
			continue
		}
		text := strings.TrimSpace(messageText(&message))
		if text == "" || hasAutoMarker(text, cfg.BrandName) {
			inCursor = int64(message.ID)
			continue
		}
		safe, findings := m.redactComment(ctx, cfg, text)
		if safe == "" {
			inCursor = int64(message.ID)
			continue
		}
		body := fmt.Sprintf("%s\n客户回复（%s）：\n\n%s", autoMarkerFor(cfg.BrandName), customerLabel, safe)
		if err := sc.createComment(ctx, mapping.IssueNumber, body); err != nil {
			m.lo.Error("error pushing customer message to Scion", "repo", mapping.Repo, "issue_number", mapping.IssueNumber, "error", err)
			break loop
		}
		m.auditScionRedaction(mapping, findings, "客户消息")
		inCursor = int64(message.ID)
	}

	if outCursor != mapping.LastOutgoingMessageID || inCursor != mapping.LastIncomingMessageID {
		if err := m.updateScionCursor(mapping.ID, mapping.LastCommentID, outCursor, inCursor, mapping.IssueState); err != nil {
			m.lo.Error("error updating Scion reply cursor", "repo", mapping.Repo, "issue_number", mapping.IssueNumber, "error", err)
		}
	}
}

// scionCustomerLabel names the contact in a synced customer message. Scion
// comments are authored by the integration token, so the body carries the
// customer identity.
func scionCustomerLabel(conv cmodels.Conversation) string {
	name := strings.TrimSpace(conv.Contact.FirstName + " " + conv.Contact.LastName)
	email := ""
	if conv.Contact.Email.Valid {
		email = strings.TrimSpace(conv.Contact.Email.String)
	}
	switch {
	case name != "" && email != "":
		return fmt.Sprintf("%s <%s>", name, email)
	case name != "":
		return name
	case email != "":
		return email
	default:
		return "客户"
	}
}

func (m *Manager) auditScionRedaction(mapping models.ScionIssue, findings []string, source string) {
	if len(findings) == 0 {
		return
	}
	actor, err := m.systemUser()
	if err != nil {
		m.lo.Error("error fetching system user for Scion reply audit", "error", err)
		return
	}
	m.auditRedaction(actor, mapping.ConversationUUID, findings, fmt.Sprintf("%s -> Scion %s#%d", source, mapping.Repo, mapping.IssueNumber))
}

func hasTrackerSourceMeta(meta json.RawMessage) bool {
	fields := map[string]any{}
	if err := json.Unmarshal(meta, &fields); err != nil {
		return false
	}
	_, hasURL := fields["source_url"]
	_, hasLabel := fields["source_label"]
	return hasURL || hasLabel
}

// scionContactMailable reports whether the conversation's contact has a real
// email address. Scion imports default to @scion-<id>.invalid addresses that
// must never be mailed.
func scionContactMailable(conv cmodels.Conversation) bool {
	if !conv.Contact.Email.Valid {
		return false
	}
	email := strings.TrimSpace(conv.Contact.Email.String)
	return email != "" && !strings.HasSuffix(strings.ToLower(email), ".invalid")
}

// scionCommentReplyEligible is the single hook for the internal-author and
// [internal] visibility rules. The Scion payload carries no visibility field
// yet, so every non-empty comment is treated as customer-visible.
func scionCommentReplyEligible(cfg Config, author, body string) bool {
	return true
}

// importScionComment writes a Scion comment into the conversation. The reply
// mode decides whether it is mailed immediately, kept as a private note, or
// queued for a digest reply.
func (m *Manager) importScionComment(ctx context.Context, cfg Config, sc *scionClient, mapping models.ScionIssue, comment scionComment, issueURL string) error {
	conv, err := m.convo.GetConversation(0, mapping.ConversationUUID, "")
	if err != nil {
		return err
	}
	actor, err := m.systemUser()
	if err != nil {
		return err
	}

	safe, findings := m.redactComment(ctx, cfg, strings.TrimSpace(comment.Body))
	if safe == "" {
		return nil
	}
	author := strings.TrimSpace(comment.Author)
	if author == "" {
		author = "unknown"
	}

	staged, media := m.stageScionImages(ctx, sc, safe, actor.ID)
	body := strings.ReplaceAll(markdownImagesToHTML(html.EscapeString(staged)), "\n", "<br/>")
	meta := redactionMeta(cfg)
	if meta == nil {
		meta = map[string]any{}
	}
	meta["source_label"] = fmt.Sprintf("Scion %s#%d %s评论", mapping.Repo, mapping.IssueNumber, author)
	meta["source_url"] = issueURL
	meta["scion_comment_id"] = comment.ID

	mode := cfg.scionReplyMode()
	eligible := scionCommentReplyEligible(cfg, author, safe)
	mailable := scionContactMailable(conv)
	switch {
	case mode == replyModeDigest:
		// The note still links staged media through its inline refs; the
		// digest flush rebinds those rows to the summary reply.
		if _, err = m.convo.SendPrivateNoteWithMeta(nil, actor.ID, conv.UUID, body, nil, meta); err != nil {
			return err
		}
		if eligible && mailable {
			if err = m.enqueueScionDigestItem(cfg, mapping, conv.UUID, comment, author, safe, body, media); err != nil {
				return err
			}
		}
	case mode == replyModeImmediate && eligible && mailable:
		to := []string{strings.TrimSpace(conv.Contact.Email.String)}
		if _, err = m.convo.QueueReply(media, conv.InboxID, actor.ID, conv.ContactID, conv.UUID, body, to, nil, nil, "", meta); err != nil {
			return err
		}
	default:
		if _, err = m.convo.SendPrivateNoteWithMeta(media, actor.ID, conv.UUID, body, nil, meta); err != nil {
			return err
		}
	}

	m.auditRedaction(actor, conv.UUID, findings, fmt.Sprintf("Scion %s#%d 评论", mapping.Repo, mapping.IssueNumber))
	return nil
}

// notifyScionIssueClosed records the closed issue and optionally closes the
// conversation.
func (m *Manager) notifyScionIssueClosed(ctx context.Context, cfg Config, sc *scionClient, mapping models.ScionIssue, issue scionIssue, closeConversation bool) error {
	actor, err := m.systemUser()
	if err != nil {
		return err
	}
	note := fmt.Sprintf("Scion issue #%d 已关闭：%s", mapping.IssueNumber, html.EscapeString(sc.issueURL(issue.Number)))
	if _, err := m.convo.SendPrivateNote(nil, actor.ID, mapping.ConversationUUID, note, nil); err != nil {
		return err
	}
	if cfg.CloseOnClose && closeConversation {
		return m.closeConversation(cfg, mapping.ConversationUUID, actor)
	}
	return nil
}

// scionRepoReadable distinguishes a deleted issue from a repository the token
// can no longer read. Without this probe a 404 on the issue endpoint could be
// mistaken for a deleted issue and unlink a valid mapping.
func (m *Manager) scionRepoReadable(ctx context.Context, sc *scionClient) error {
	return sc.ping(ctx)
}

// removeStaleScionMapping unlinks a deleted issue so the next pass can create a
// fresh issue for the ticket.
func (m *Manager) removeStaleScionMapping(ctx context.Context, sc *scionClient, mapping models.ScionIssue) error {
	if err := m.scionRepoReadable(ctx, sc); err != nil {
		m.lo.Debug("keeping Scion mapping while repository access is uncertain",
			"repo", sc.repo, "issue_number", mapping.IssueNumber, "error", err)
		return nil
	}
	if err := m.deleteScionIssue(mapping.ID); err != nil {
		m.lo.Error("error removing stale Scion issue mapping", "issue_number", mapping.IssueNumber, "error", err)
		return fmt.Errorf("removing the stale mapping: %w", err)
	}
	if err := m.clearScionAttrs(mapping); err != nil {
		m.lo.Error("error clearing stale Scion issue attributes", "conversation_uuid", mapping.ConversationUUID, "error", err)
		return fmt.Errorf("clearing the stale issue attributes: %w", err)
	}
	return nil
}

// clearScionAttrs removes the issue URL stored on the conversation so the next
// pass can create a fresh issue.
func (m *Manager) clearScionAttrs(mapping models.ScionIssue) error {
	conv, err := m.convo.GetConversation(0, mapping.ConversationUUID, "")
	if err != nil {
		return err
	}
	attrs := conversationCustomAttributes(conv)
	removedURL := mapping.IssueURL
	if removedURL == "" {
		removedURL, _ = attrs["scion_issue"].(string)
	}
	changed := removeIssueURLFromAttrs(attrs, removedURL)
	if refreshLinkedIssueAttr(attrs, m.linkedIssueAttrKey(), removedURL) {
		changed = true
	}
	if !changed {
		return nil
	}
	return m.convo.UpdateConversationCustomAttributes(conv.UUID, attrs)
}

// applyScionStatusMapping moves the conversation to the mapped status and
// records the cursor.
func (m *Manager) applyScionStatusMapping(cfg Config, mapping models.ScionIssue, issueState string, labels []string) (closedByRule bool, err error) {
	target, closedByRule := statusMappingTarget(cfg, issueState, labels)
	if target == "" {
		return false, nil
	}
	if target == mapping.MappedStatus {
		return closedByRule, nil
	}
	if mapping.MappedStatus == "" {
		return closedByRule, m.updateScionMappedStatus(mapping.ID, target)
	}
	actor, err := m.systemUser()
	if err != nil {
		return closedByRule, err
	}
	if err := m.setConversationStatus(mapping.ConversationUUID, target, actor); err != nil {
		return closedByRule, err
	}
	return closedByRule, m.updateScionMappedStatus(mapping.ID, target)
}

// syncSLAForScionConversation mirrors SLA warnings and breaches into the issue.
func (m *Manager) syncSLAForScionConversation(ctx context.Context, cfg Config, sc *scionClient, conv cmodels.Conversation, mapping models.ScionIssue) {
	if !cfg.ScionOutboundEnabled {
		return
	}
	for _, notice := range m.pendingSLANotices(cfg, conv) {
		m.publishSLANotice(ctx, cfg, conv, notice, func(body string) error {
			return sc.createComment(ctx, mapping.IssueNumber, autoMarkerFor(cfg.BrandName)+"\n"+body)
		}, fmt.Sprintf("Scion %s#%d", mapping.Repo, mapping.IssueNumber))
	}
}

// scionIssueLinked reports whether a conversation already has a real issue
// mapping. A pending claim is not linked: it is recovered.
func scionIssueLinked(issue *models.ScionIssue) bool {
	return issue != nil && issue.IssueNumber > 0
}

// syncTicketToScion creates a Scion issue for a conversation that matches the
// outbound trigger.
func (m *Manager) syncTicketToScion(ctx context.Context, cfg Config, sc *scionClient, conv cmodels.Conversation, repo string) {
	if !cfg.ScionOutboundEnabled {
		return
	}
	attrs := conversationCustomAttributes(conv)
	// A conversation imported from any tracker must not become an issue in
	// another one.
	if isGitLabSourced(attrs) || isGitHubSourced(attrs) || isScionSourced(attrs) {
		return
	}

	existing, err := m.getScionIssue(cfg.ID, conv.UUID, cfg.RuleID)
	if err != nil {
		m.lo.Error("error reading Scion mapping", "conversation_uuid", conv.UUID, "error", err)
		m.recordOutboundTrigger(cfg, conv.UUID, repo, 0, triggerStatusFailed, err, time.Now())
		return
	}
	if scionIssueLinked(existing) {
		return
	}

	if !triggerMatches(cfg.Trigger, conv) {
		return
	}

	started := time.Now()
	if err := sc.validate(ctx); err != nil {
		m.lo.Error("error validating Scion repository", "conversation_uuid", conv.UUID, "error", err)
		m.recordOutboundTrigger(cfg, conv.UUID, repo, 0, triggerStatusFailed, err, started)
		return
	}
	claim, owned, recovered, err := m.acquireScionClaim(cfg.ID, conv.UUID, cfg.RuleID, repo)
	if err != nil {
		m.lo.Error("error claiming Scion issue creation", "conversation_uuid", conv.UUID, "error", err)
		m.recordOutboundTrigger(cfg, conv.UUID, repo, 0, triggerStatusFailed, err, started)
		return
	}
	if !owned {
		return
	}

	issueNumber, err := m.createScionIssueForTicket(ctx, cfg, sc, conv, repo, claim, recovered)
	if err != nil {
		m.recordOutboundTrigger(cfg, conv.UUID, repo, issueNumber, triggerStatusFailed, err, started)
		return
	}
	m.recordOutboundTrigger(cfg, conv.UUID, repo, issueNumber, triggerStatusSuccess, nil, started)
}

// createScionIssueForTicket performs the outbound create or crash recovery
// after the claim is owned.
func (m *Manager) createScionIssueForTicket(ctx context.Context, cfg Config, sc *scionClient, conv cmodels.Conversation, repo string, claim *models.ScionIssue, recovered bool) (int, error) {
	subject := strings.TrimSpace(conv.Subject.String)
	if subject == "" {
		subject = "(无标题)"
	}
	title := issueTitle(cfg.BrandName, conv, subject)

	if recovered {
		issue, lookedUp, err := m.findRecoveredScionIssue(ctx, sc, conv, title)
		if err != nil {
			return 0, err
		}
		if !lookedUp {
			return 0, fmt.Errorf("looking up the interrupted Scion issue did not complete")
		}
		if issue != nil {
			if err := m.adoptScionIssue(ctx, cfg, sc, conv, *issue, claim.ClaimToken); err != nil {
				return issue.Number, err
			}
			return issue.Number, nil
		}
		m.lo.Warn("no Scion issue found for an interrupted import, creating one", "conversation_uuid", conv.UUID)
	}

	messages, err := m.convo.GetAllConversationMessages(conv.UUID, boolPtr(false), []string{cmodels.MessageIncoming}, 100)
	if err != nil {
		m.lo.Error("error loading conversation messages for Scion", "conversation_uuid", conv.UUID, "error", err)
		m.releaseScionClaim(cfg.ID, conv.UUID, cfg.RuleID, claim.ClaimToken)
		return 0, fmt.Errorf("loading the conversation messages: %w", err)
	}
	message := firstIncomingMessage(messages)
	body, findings := m.redactText(ctx, cfg, messageText(message))
	if body == "" {
		body = "（客户正文为空）"
	}

	issue, err := sc.createIssue(ctx, title, scionIssueDescription(conv, cfg.RootURL, subject, body, cfg.BrandName, redactionOn(cfg)), cfg.ScionLabels)
	if err != nil {
		m.lo.Error("error creating Scion issue", "conversation_uuid", conv.UUID, "error", err)
		if createRejected(err) {
			m.releaseScionClaim(cfg.ID, conv.UUID, cfg.RuleID, claim.ClaimToken)
			return 0, fmt.Errorf("creating the Scion issue: %w", err)
		}
		m.lo.Warn("keeping the Scion issue claim after an inconclusive create failure", "conversation_uuid", conv.UUID)
		return 0, fmt.Errorf("creating the Scion issue: %w", err)
	}
	if issue.Number == 0 {
		m.lo.Error("Scion issue response has no number, keeping the claim", "conversation_uuid", conv.UUID)
		return 0, fmt.Errorf("Scion issue response has no number")
	}
	lastOutgoingID, lastIncomingID, err := m.maxPublicMessageIDs(conv.UUID)
	if err != nil {
		m.lo.Error("error reading message cursors for new Scion issue", "conversation_uuid", conv.UUID, "error", err)
		return issue.Number, fmt.Errorf("reading message cursors: %w", err)
	}

	linked, err := m.insertScionIssue(cfg.ID, conv.UUID, cfg.RuleID, repo, issue.Number, sc.issueURL(issue.Number), issue.State, 0, lastOutgoingID, lastIncomingID, claim.ClaimToken)
	if err != nil {
		m.lo.Error("error storing Scion issue mapping", "conversation_uuid", conv.UUID, "error", err)
		return issue.Number, fmt.Errorf("storing the issue mapping: %w", err)
	}
	if linked == nil {
		m.lo.Warn("Scion issue mapping was linked by another attempt", "conversation_uuid", conv.UUID, "issue_number", issue.Number)
		return issue.Number, fmt.Errorf("Scion issue mapping was linked by another attempt")
	}
	m.setScionAttrs(conv, repo, issue.Number, sc.issueURL(issue.Number))
	m.lo.Info("created Scion issue for conversation", "conversation_uuid", conv.UUID, "issue_number", issue.Number)

	if actor, err := m.systemUser(); err == nil {
		m.auditRedaction(actor, conv.UUID, findings, "工单正文")
	}
	return issue.Number, nil
}

// setScionAttrs records the created issue on the conversation. A failure is
// logged by the caller's next pass; the mapping is already the source of truth.
func (m *Manager) setScionAttrs(conv cmodels.Conversation, repo string, number int, url string) {
	attrs := conversationCustomAttributes(conv)
	attrs["scion_issue"] = url
	attrs["scion_repo"] = repo
	attrs["scion_issue_number"] = number
	setLinkedIssueAttr(attrs, m.linkedIssueAttrKey(), url)
	if err := m.convo.UpdateConversationCustomAttributes(conv.UUID, attrs); err != nil {
		m.lo.Error("error storing Scion issue attributes", "conversation_uuid", conv.UUID, "error", err)
	}
}

// findRecoveredScionIssue locates the issue a crashed import may have created.
// lookedUp is false when the tracker could not be queried, in which case the
// caller must keep the claim and retry.
func (m *Manager) findRecoveredScionIssue(ctx context.Context, sc *scionClient, conv cmodels.Conversation, title string) (issue *scionIssue, lookedUp bool, err error) {
	found, err := sc.findIssueByConversation(ctx, conv.UUID)
	if err != nil {
		m.lo.Error("error looking up Scion issue by conversation marker after a crashed import",
			"conversation_uuid", conv.UUID, "error", err)
		return nil, false, fmt.Errorf("looking up the Scion issue by marker: %w", err)
	}
	if found != nil {
		return found, true, nil
	}

	found, err = sc.findIssueByTitle(ctx, title)
	if err != nil {
		m.lo.Error("error looking up Scion issue by title after a crashed import",
			"conversation_uuid", conv.UUID, "error", err)
		return nil, false, fmt.Errorf("looking up the Scion issue by title: %w", err)
	}
	return found, true, nil
}

// adoptScionIssue attaches an issue created by an earlier, interrupted import
// and baselines its comments so the history is not replayed.
func (m *Manager) adoptScionIssue(ctx context.Context, cfg Config, sc *scionClient, conv cmodels.Conversation, issue scionIssue, claimToken string) error {
	comments, err := sc.listComments(ctx, issue.Number)
	if err != nil {
		m.lo.Error("error reading comments of the recovered Scion issue", "conversation_uuid", conv.UUID, "issue_number", issue.Number, "error", err)
		return fmt.Errorf("reading the recovered issue comments: %w", err)
	}
	var lastCommentID int64
	for _, comment := range comments {
		lastCommentID = max(lastCommentID, comment.ID)
	}
	lastOutgoingID, lastIncomingID, err := m.maxPublicMessageIDs(conv.UUID)
	if err != nil {
		m.lo.Error("error reading message cursors for recovered Scion issue", "conversation_uuid", conv.UUID, "error", err)
		return fmt.Errorf("reading message cursors: %w", err)
	}

	linked, err := m.insertScionIssue(cfg.ID, conv.UUID, cfg.RuleID, sc.repo, issue.Number, sc.issueURL(issue.Number), issue.State, lastCommentID, lastOutgoingID, lastIncomingID, claimToken)
	if err != nil {
		m.lo.Error("error storing recovered Scion issue mapping", "conversation_uuid", conv.UUID, "issue_number", issue.Number, "error", err)
		return fmt.Errorf("storing the recovered issue mapping: %w", err)
	}
	if linked == nil {
		m.lo.Warn("recovered Scion issue mapping was linked by another attempt", "conversation_uuid", conv.UUID, "issue_number", issue.Number)
		return fmt.Errorf("recovered Scion issue mapping was linked by another attempt")
	}
	m.setScionAttrs(conv, sc.repo, issue.Number, sc.issueURL(issue.Number))
	m.lo.Info("adopted Scion issue created by an interrupted import",
		"conversation_uuid", conv.UUID,
		"issue_number", issue.Number,
		"last_comment_id", lastCommentID)
	return nil
}

// scionIssueDescription builds the issue body. The conversation marker comes
// first so an interrupted import can always find the issue it already created.
func scionIssueDescription(conv cmodels.Conversation, rootURL, subject, body, brand string, redacted bool) string {
	note := "说明：请通过工单系统回复客户。"
	if redacted {
		note = "说明：客户联系方式与敏感信息已脱敏，请通过工单系统回复客户。"
	}
	meta := strings.Join([]string{
		fmt.Sprintf("%s 工单：%s（%s）", issueBrand(brand), reference(conv), html.EscapeString(subject)),
		fmt.Sprintf("工单链接：%s/inboxes/all/conversation/%s", rootURL, conv.UUID),
		note,
	}, "\n")
	return scionConversationMarker(brand, conv.UUID) + "\n\n" + body + "\n\n---\n\n" + meta
}

// isScionSourced reports whether a conversation was imported from Scion and
// therefore must not create another tracker issue.
func isScionSourced(attrs map[string]any) bool {
	if source, _ := attrs["source"].(string); source == "scion" {
		return true
	}
	url, _ := attrs["scion_issue"].(string)
	return url != ""
}
