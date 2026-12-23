package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"strings"
	"time"

	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/dbutil"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/volatiletech/null/v9"
)

const conversationMarkerPrefix = "<!-- libredesk-conversation:"

// hasAnyConversationMarker reports whether text was written by an outbound
// sync, regardless of which conversation it belongs to.
func hasAnyConversationMarker(text string) bool {
	return strings.Contains(text, conversationMarkerPrefix)
}

// hasConversationMarker reports whether text belongs to the given conversation.
func hasConversationMarker(text, conversationUUID string) bool {
	return strings.Contains(text, gitlabConversationMarker(conversationUUID))
}

// isGitLabSourced reports whether a conversation came from GitLab and therefore
// must not create another GitLab issue.
func isGitLabSourced(attrs map[string]any) bool {
	source, _ := attrs["source"].(string)
	if source == "gitlab" {
		return true
	}
	url, _ := attrs["gitlab_issue"].(string)
	return url != ""
}

// gitlabConversationSourced reports whether a conversation was imported from
// the GitLab instance being synced. A gitlab_issue URL that names another
// project (for example the project the admin has since replaced) does not
// count: treating it as sourced would keep the conversation from ever getting
// an issue in the project configured now.
func gitlabConversationSourced(cfg Config, project string, attrs map[string]any, issueURL string) bool {
	if source, _ := attrs["source"].(string); source == "gitlab" {
		return true
	}
	return issueURL != "" && gitlabIssueBelongsTo(cfg, project, issueURL)
}

// gitlabIssueWithinInboundWindow applies the first-run baseline.
func gitlabIssueWithinInboundWindow(cfg Config, createdAt time.Time) bool {
	if !cfg.GitLabBaselineOnFirstRun {
		return true
	}
	if cfg.GitLabInboundSince.IsZero() {
		return false
	}
	return !createdAt.Before(cfg.GitLabInboundSince)
}

// importGitLabIssues imports opened issues that are not tracked yet.
func (m *Manager) importGitLabIssues(ctx context.Context, cfg Config, gl *gitlabClient, project string) {
	if !cfg.GitLabInboundEnabled {
		return
	}
	if cfg.GitLabBaselineOnFirstRun && cfg.GitLabInboundSince.IsZero() {
		return
	}
	issues, err := gl.listIssues(ctx, project)
	if err != nil {
		m.lo.Error("error listing GitLab issues", "project", project, "error", err)
		return
	}
	if len(issues) >= gitlabMaxIssuePages*gitlabPageSize {
		m.lo.Warn("GitLab issue listing hit the page limit, older issues may not be synced", "project", project, "issues", len(issues))
	}
	for _, issue := range issues {
		// The webhook path locks the same issue, so a webhook and the poll
		// cannot both create a ticket for it.
		unlock := m.locks.lock(gitlabIssueLockKey(project, issue.IID))
		m.importGitLabIssue(ctx, cfg, gl, project, issue)
		unlock()
	}
}

// gitlabIssueNeedsImport filters issues before any mapping lookup. Outbound
// issues carry the marker and must never come back as tickets, only the
// issues matching the label filter are imported, and only an issue that is
// still open becomes a ticket. A redelivered webhook can arrive after the
// issue was closed, and importing it would leave a ticket nobody closes.
func gitlabIssueNeedsImport(cfg Config, issue gitlabIssue) bool {
	if issue.IID <= 0 || hasAnyConversationMarker(issue.Description) {
		return false
	}
	if issue.State != "opened" {
		return false
	}
	if !gitlabIssueWithinInboundWindow(cfg, issue.CreatedAt) {
		return false
	}
	return gitlabIssueMatchesLabels(cfg.GitLabInboundLabels, issue.Labels)
}

// gitlabIssueMatchesLabels reports whether an issue passes the label filter.
// The filter is an OR: an issue passes when it carries any of the listed
// labels. An empty filter passes every issue.
func gitlabIssueMatchesLabels(filter, labels []string) bool {
	if len(filter) == 0 {
		return true
	}
	for _, want := range filter {
		for _, label := range labels {
			if strings.EqualFold(strings.TrimSpace(label), strings.TrimSpace(want)) {
				return true
			}
		}
	}
	return false
}

// importGitLabIssue creates one ticket for an issue, unless it is already
// mapped, was created by the outbound sync, or falls before the baseline.
func (m *Manager) importGitLabIssue(ctx context.Context, cfg Config, gl *gitlabClient, project string, issue gitlabIssue) {
	if !gitlabIssueNeedsImport(cfg, issue) {
		return
	}

	existing, err := m.findGitLabIssue(project, issue.IID)
	if err != nil {
		m.lo.Error("error reading GitLab issue mapping", "project", project, "issue_iid", issue.IID, "error", err)
		return
	}
	if existing != nil {
		if existing.ConversationUUID != "" {
			if conv, err := m.convo.GetConversation(0, existing.ConversationUUID, ""); err != nil {
				m.lo.Error("error reading conversation for linked GitLab issue", "conversation_uuid", existing.ConversationUUID, "error", err)
			} else if err := m.mirrorLinkedIssueAttr(conv, issue.WebURL); err != nil {
				m.lo.Error("error repairing linked GitLab issue mirror", "conversation_uuid", existing.ConversationUUID, "error", err)
			}
		}
		return
	}

	if conversationUUID, err := m.findGitLabConversationByIssueURL(issue.WebURL); err != nil {
		m.lo.Error("error looking up the conversation of a GitLab issue", "project", project, "issue_iid", issue.IID, "error", err)
		return
	} else if conversationUUID != "" {
		actor, err := m.systemUser()
		if err != nil {
			m.lo.Error("error fetching system user for GitLab import", "error", err)
			return
		}
		conv, err := m.convo.GetConversation(0, conversationUUID, "")
		if err != nil {
			m.lo.Error("error reading conversation of adopted GitLab issue", "conversation_uuid", conversationUUID, "issue_iid", issue.IID, "error", err)
			return
		}
		findings, err := m.writeGitLabIssueBody(ctx, cfg, actor, conv.ContactID, conversationUUID, project, issue, false)
		if err != nil {
			m.lo.Error("error writing GitLab issue body into adopted conversation", "conversation_uuid", conversationUUID, "issue_iid", issue.IID, "error", err)
			return
		}
		lastNoteID, err := latestGitLabNoteID(ctx, gl, issue.IID)
		if err != nil {
			m.lo.Error("error initialising GitLab note cursor", "project", project, "issue_iid", issue.IID, "error", err)
			return
		}
		linked, err := m.insertGitLabIssue(cfg.ID, conversationUUID, cfg.RuleID, project, issue.IID, issue.WebURL, issue.State, lastNoteID, "")
		if err != nil {
			m.lo.Error("error storing GitLab issue mapping", "conversation_uuid", conversationUUID, "issue_iid", issue.IID, "error", err)
			return
		}
		if linked == nil {
			m.lo.Warn("GitLab issue mapping was linked by another attempt", "conversation_uuid", conversationUUID, "issue_iid", issue.IID)
			return
		}
		if err := m.mirrorLinkedIssueAttr(conv, issue.WebURL); err != nil {
			m.lo.Error("error mirroring adopted GitLab issue URL", "conversation_uuid", conversationUUID, "error", err)
		}
		m.addTags(conv, actor, cfg.GitLabTags)
		m.auditRedaction(actor, conversationUUID, findings, fmt.Sprintf("GitLab %s#%d", project, issue.IID))
		m.lo.Info("adopted GitLab issue for existing conversation", "conversation_uuid", conversationUUID, "issue_iid", issue.IID)
		return
	}

	if cfg.InboxID <= 0 {
		m.lo.Error("integration inbox is not configured, cannot import GitLab issues")
		return
	}

	actor, err := m.systemUser()
	if err != nil {
		m.lo.Error("error fetching system user for GitLab import", "error", err)
		return
	}

	username := strings.TrimSpace(issue.Author.Username)
	if username == "" {
		username = "unknown"
	}
	firstName := strings.TrimSpace(issue.Author.Name)
	if firstName == "" {
		firstName = username
	}
	contact := umodels.User{
		Email:            null.StringFrom(fmt.Sprintf("%s@gitlab-%d.invalid", username, cfg.ID)),
		FirstName:        firstName,
		ExternalUserID:   null.StringFrom(fmt.Sprintf("gitlab:%d:%s", cfg.ID, username)),
		CustomAttributes: json.RawMessage(`{}`),
	}
	if err := m.users.ResolveContact(&contact, umodels.ContactSync); err != nil {
		m.lo.Error("error resolving GitLab contact", "project", project, "issue_iid", issue.IID, "error", err)
		return
	}

	title := strings.TrimSpace(issue.Title)
	if title == "" {
		title = "(无标题)"
	}
	subject := fmt.Sprintf("[GitLab %s#%d] %s", project, issue.IID, title)
	linkedKey := m.linkedIssueAttrKey()
	attributes := map[string]any{
		"gitlab_issue":     issue.WebURL,
		"gitlab_project":   project,
		"gitlab_issue_iid": issue.IID,
		"source":           "gitlab",
	}
	setLinkedIssueAttr(attributes, linkedKey, issue.WebURL)
	_, conversationUUID, err := m.convo.CreateConversation(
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
		m.lo.Error("error creating conversation for GitLab issue", "project", project, "issue_iid", issue.IID, "error", err)
		return
	}

	findings, err := m.writeGitLabIssueBody(ctx, cfg, actor, contact.ID, conversationUUID, project, issue, true)
	if err != nil {
		m.lo.Error("error writing GitLab issue body into conversation", "conversation_uuid", conversationUUID, "error", err)
		return
	}

	linked, err := m.insertGitLabIssue(cfg.ID, conversationUUID, cfg.RuleID, project, issue.IID, issue.WebURL, issue.State, 0, "")
	if err != nil {
		if dbutil.IsUniqueViolationError(err) {
			m.lo.Warn("GitLab issue is already mapped to another conversation, removing the new conversation",
				"conversation_uuid", conversationUUID,
				"project", project,
				"issue_iid", issue.IID)
			if deleteErr := m.convo.DeleteConversation(conversationUUID); deleteErr != nil {
				m.lo.Error("error deleting conversation after GitLab mapping conflict", "conversation_uuid", conversationUUID, "error", deleteErr)
			}
			return
		}
		m.lo.Error("error storing GitLab issue mapping", "conversation_uuid", conversationUUID, "issue_iid", issue.IID, "error", err)
		return
	}
	if linked == nil {
		m.lo.Warn("GitLab issue mapping was linked by another attempt", "conversation_uuid", conversationUUID, "issue_iid", issue.IID)
		return
	}

	if conv, err := m.convo.GetConversation(0, conversationUUID, ""); err == nil {
		m.addTags(conv, actor, cfg.GitLabTags)
	}
	target, _ := statusMappingTarget(cfg, issue.State, issue.Labels)
	if target != "" {
		if err := m.setConversationStatus(conversationUUID, target, actor); err != nil {
			m.lo.Error("error applying GitLab mapped status", "conversation_uuid", conversationUUID, "error", err)
		} else if err := m.updateGitLabMappedStatus(linked.ID, target); err != nil {
			m.lo.Error("error recording GitLab mapped status", "conversation_uuid", conversationUUID, "error", err)
		}
	}
	m.auditRedaction(actor, conversationUUID, findings, fmt.Sprintf("GitLab %s#%d", project, issue.IID))
	m.lo.Info("imported GitLab issue", "project", project, "issue_iid", issue.IID, "conversation_uuid", conversationUUID)
}

// writeGitLabIssueBody stores the issue description as the opening contact
// message, unless the conversation already has a public incoming message from
// an earlier import attempt that crashed before linking its mapping.
func (m *Manager) writeGitLabIssueBody(ctx context.Context, cfg Config, actor umodels.User, contactID int, conversationUUID, project string, issue gitlabIssue, isNew bool) ([]string, error) {
	body, findings := m.redactText(ctx, cfg, strings.TrimSpace(issue.Description))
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

	gl := newGitLabClient(cfg, project)
	staged, media := m.stageGitLabImages(ctx, gl, project, body, actor.ID)
	content := fmt.Sprintf(
		"%s<br/><br/>---<br/>来源：GitLab %s#%d<br/>链接：%s",
		strings.ReplaceAll(markdownImagesToHTML(html.EscapeString(staged)), "\n", "<br/>"),
		html.EscapeString(project),
		issue.IID,
		html.EscapeString(issue.WebURL),
	)
	if _, err := m.convo.CreateContactMessage(media, contactID, conversationUUID, content, cmodels.ContentTypeHTML, isNew, "", actor.ID); err != nil {
		return findings, err
	}
	return findings, nil
}

// findGitLabConversationByIssueURL finds a conversation created by an earlier
// import that crashed before writing its mapping.
func (m *Manager) findGitLabConversationByIssueURL(issueURL string) (string, error) {
	if issueURL == "" {
		return "", nil
	}
	for page := 1; page <= 100; page++ {
		rows, err := m.listConversationsWithAttr("gitlab_issue", page, pageSize)
		if err != nil {
			return "", err
		}
		for _, row := range rows {
			attrs := map[string]any{}
			if len(row.CustomAttributes) == 0 || json.Unmarshal(row.CustomAttributes, &attrs) != nil {
				continue
			}
			if url, _ := attrs["gitlab_issue"].(string); url == issueURL {
				return row.UUID, nil
			}
		}
		if len(rows) < pageSize {
			break
		}
	}
	return "", nil
}

func latestGitLabNoteID(ctx context.Context, gl *gitlabClient, iid int) (int64, error) {
	notes, err := gl.listNotes(ctx, iid)
	if err != nil {
		return 0, err
	}
	var lastNoteID int64
	for _, note := range notes {
		lastNoteID = max(lastNoteID, note.ID)
	}
	return lastNoteID, nil
}
