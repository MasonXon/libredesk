package integration

import (
	"context"
	"fmt"
	"html"
	"slices"
	"strings"
	"time"

	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/integration/models"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
)

// reconcile performs a full pass over both trackers. It runs periodically and
// catches anything the event-driven path missed.
func (m *Manager) reconcile(ctx context.Context, cfg Config) {
	if cfg.GitLabEnabled {
		m.reconcileGitLab(ctx, cfg)
	}
	if cfg.GitHubEnabled {
		m.reconcileGitHub(ctx, cfg)
	}
}

// syncConversation handles a single conversation right after an event.
func (m *Manager) syncConversation(ctx context.Context, cfg Config, uuid string) {
	unlock := m.locks.lock(conversationLockKey(uuid))
	defer unlock()

	conv, err := m.convo.GetConversation(0, uuid, "")
	if err != nil {
		m.lo.Debug("integration skipping unavailable conversation", "conversation_uuid", uuid, "error", err)
		return
	}

	if cfg.GitLabEnabled {
		gl := newGitLabClient(cfg)
		m.syncTicketToGitLab(ctx, cfg, gl, conv)
		if mapping, err := m.getGitLabIssue(conv.UUID); err == nil && mapping != nil && mapping.IssueIID > 0 {
			m.syncSLAForConversation(ctx, cfg, gl, conv, *mapping)
		}
	}
	if cfg.GitHubEnabled {
		if gh, err := newGitHubClient(cfg); err == nil {
			m.syncGitHubConversation(ctx, cfg, gh, conv)
		} else {
			m.lo.Error("error creating GitHub client", "error", err)
		}
	}
}

// reconcileGitLab creates issues for tagged conversations, imports new notes,
// mirrors closed issues and posts SLA reminders.
func (m *Manager) reconcileGitLab(ctx context.Context, cfg Config) {
	gl := newGitLabClient(cfg)

	m.discoverGitLabMappings(ctx, cfg, gl)

	// Create issues for conversations carrying the trigger tag.
	if cfg.GitLabTriggerTag != "" {
		for page := 1; page <= 100; page++ {
			uuids, err := m.listConversationsByTag(cfg.GitLabTriggerTag, page, pageSize)
			if err != nil {
				m.lo.Error("error listing conversations by trigger tag", "error", err)
				break
			}
			for _, uuid := range uuids {
				conv, err := m.convo.GetConversation(0, uuid, "")
				if err != nil {
					continue
				}
				m.syncTicketToGitLab(ctx, cfg, gl, conv)
			}
			if len(uuids) < pageSize {
				break
			}
		}
	}

	mappings, err := m.listGitLabIssues()
	if err != nil {
		m.lo.Error("error listing GitLab issue mappings", "error", err)
		return
	}
	for _, mapping := range mappings {
		if mapping.IssueIID == 0 {
			continue
		}
		unlock := m.locks.lock(gitlabIssueLockKey(mapping.Project, mapping.IssueIID))
		m.syncGitLabNotes(ctx, cfg, gl, mapping)
		if conv, err := m.convo.GetConversation(0, mapping.ConversationUUID, ""); err == nil {
			m.syncSLAForConversation(ctx, cfg, gl, conv, mapping)
		}
		unlock()
	}
}

// syncTicketToGitLab creates a GitLab issue for a tagged conversation. It
// registers a mapping instead when the issue already exists.
func (m *Manager) syncTicketToGitLab(ctx context.Context, cfg Config, gl *gitlabClient, conv cmodels.Conversation) {
	attrs := conversationCustomAttributes(conv)
	if isGitHubSourced(attrs) {
		return
	}

	// A mapping stored by the previous external adapter is adopted as is.
	if issueURL, _ := attrs["gitlab_issue"].(string); issueURL != "" {
		m.registerGitLabMappingFromAttr(ctx, cfg, gl, conv, issueURL)
		return
	}

	// Most events are for conversations that never carried the trigger tag;
	// check it before touching the mapping table.
	if cfg.GitLabTriggerTag == "" || !slices.Contains(conversationTags(conv), cfg.GitLabTriggerTag) {
		return
	}

	// A local claim is written before the GitLab call and carries a lease, so a
	// crash between creating the issue and storing its IID is recoverable: the
	// next pass takes the claim over and looks the issue up instead of creating
	// a duplicate.
	claim, owned, recovered, err := m.acquireGitLabClaim(conv.UUID, cfg.GitLabProject)
	if err != nil {
		m.lo.Error("error claiming GitLab issue creation", "conversation_uuid", conv.UUID, "error", err)
		return
	}
	if !owned {
		return
	}

	subject := strings.TrimSpace(conv.Subject.String)
	if subject == "" {
		subject = "(无标题)"
	}
	title := fmt.Sprintf("[LibreDesk #%s] %s", reference(conv), subject)

	// The previous attempt may have created the issue before it died.
	if recovered {
		issue, err := gl.findIssueByTitle(ctx, title)
		if err != nil {
			m.lo.Error("error looking up GitLab issue after a crashed import", "conversation_uuid", conv.UUID, "error", err)
			m.releaseGitLabClaim(conv.UUID, claim.ClaimToken)
			return
		}
		if issue != nil {
			m.adoptGitLabIssue(ctx, cfg, gl, conv, *issue)
			return
		}
	}

	messages, err := m.convo.GetAllConversationMessages(conv.UUID, boolPtr(false), []string{cmodels.MessageIncoming}, 100)
	if err != nil {
		m.lo.Error("error loading conversation messages for GitLab", "conversation_uuid", conv.UUID, "error", err)
		m.releaseGitLabClaim(conv.UUID, claim.ClaimToken)
		return
	}
	body, findings := m.redactText(ctx, cfg, firstIncomingText(messages))
	if body == "" {
		body = "（客户正文为空）"
	}

	description := body + "\n\n---\n\n" + strings.Join([]string{
		fmt.Sprintf("LibreDesk 工单：%s（%s）", reference(conv), html.EscapeString(subject)),
		fmt.Sprintf("工单链接：%s/inboxes/all/conversation/%s", cfg.RootURL, conv.UUID),
		"说明：客户联系方式与敏感信息已脱敏，请通过工单系统回复客户。",
	}, "\n")

	issue, err := gl.createIssue(ctx, title, description, cfg.GitLabLabels)
	if err != nil {
		m.lo.Error("error creating GitLab issue", "conversation_uuid", conv.UUID, "error", err)
		m.releaseGitLabClaim(conv.UUID, claim.ClaimToken)
		return
	}
	if issue.IID == 0 {
		m.lo.Error("GitLab issue response has no IID", "conversation_uuid", conv.UUID)
		m.releaseGitLabClaim(conv.UUID, claim.ClaimToken)
		return
	}

	m.addGitLabIssueToAttrs(conv, issue.WebURL)
	if _, err := m.insertGitLabIssue(conv.UUID, cfg.GitLabProject, issue.IID, issue.WebURL, issue.State, 0); err != nil {
		// The claim stays behind so the next pass can adopt the issue by title.
		m.lo.Error("error storing GitLab issue mapping", "conversation_uuid", conv.UUID, "error", err)
		return
	}
	m.lo.Info("created GitLab issue for conversation", "conversation_uuid", conv.UUID, "issue_iid", issue.IID)

	if actor, err := m.systemUser(); err == nil {
		m.auditRedaction(actor, conv.UUID, findings, "工单正文")
	}
}

// adoptGitLabIssue attaches an issue created by an earlier, interrupted import
// and baselines its notes so the history is not replayed into the conversation.
func (m *Manager) adoptGitLabIssue(ctx context.Context, cfg Config, gl *gitlabClient, conv cmodels.Conversation, issue gitlabIssue) {
	notes, err := gl.listNotes(ctx, issue.IID)
	if err != nil {
		m.lo.Error("error reading notes of the recovered GitLab issue", "conversation_uuid", conv.UUID, "issue_iid", issue.IID, "error", err)
		return
	}
	var lastNoteID int64
	for _, note := range notes {
		lastNoteID = max(lastNoteID, note.ID)
	}

	m.addGitLabIssueToAttrs(conv, issue.WebURL)
	if _, err := m.insertGitLabIssue(conv.UUID, cfg.GitLabProject, issue.IID, issue.WebURL, issue.State, lastNoteID); err != nil {
		m.lo.Error("error storing recovered GitLab issue mapping", "conversation_uuid", conv.UUID, "issue_iid", issue.IID, "error", err)
		return
	}
	m.lo.Info("adopted GitLab issue created by an interrupted import",
		"conversation_uuid", conv.UUID,
		"issue_iid", issue.IID)
}

// registerGitLabMappingFromAttr adopts an issue URL stored by the previous
// adapter. The note cursor starts at the latest note so history is not replayed.
func (m *Manager) registerGitLabMappingFromAttr(ctx context.Context, cfg Config, gl *gitlabClient, conv cmodels.Conversation, issueURL string) {
	iid := issueIIDFromURL(issueURL)
	if iid == 0 {
		m.lo.Warn("ignoring unparsable GitLab issue URL", "conversation_uuid", conv.UUID, "url", issueURL)
		return
	}

	notes, err := gl.listNotes(ctx, iid)
	if err != nil {
		m.lo.Error("error initialising GitLab note cursor", "issue_iid", iid, "error", err)
		return
	}
	var lastNoteID int64
	for _, note := range notes {
		lastNoteID = max(lastNoteID, note.ID)
	}

	if _, err := m.insertGitLabIssue(conv.UUID, cfg.GitLabProject, iid, issueURL, "opened", lastNoteID); err != nil {
		m.lo.Error("error adopting GitLab issue mapping", "conversation_uuid", conv.UUID, "error", err)
		return
	}
	m.lo.Info("adopted existing GitLab issue", "conversation_uuid", conv.UUID, "issue_iid", iid)
}

// discoverGitLabMappings registers conversations that carry a `gitlab_issue`
// custom attribute but no mapping row, e.g. after migrating from the adapter.
func (m *Manager) discoverGitLabMappings(ctx context.Context, cfg Config, gl *gitlabClient) {
	for page := 1; page <= 100; page++ {
		rows, err := m.listConversationsWithAttr("gitlab_issue", page, pageSize)
		if err != nil {
			m.lo.Error("error listing conversations with GitLab attribute", "error", err)
			return
		}
		for _, row := range rows {
			if row.CustomAttributes == nil {
				continue
			}
			conv, err := m.convo.GetConversation(0, row.UUID, "")
			if err != nil {
				continue
			}
			attrs := conversationCustomAttributes(conv)
			if isGitHubSourced(attrs) {
				continue
			}
			if existing, err := m.getGitLabIssue(row.UUID); err != nil || existing != nil {
				continue
			}
			issueURL, _ := attrs["gitlab_issue"].(string)
			if issueURL == "" {
				continue
			}
			m.registerGitLabMappingFromAttr(ctx, cfg, gl, conv, issueURL)
		}
		if len(rows) < pageSize {
			return
		}
	}
}

// syncGitLabNotes imports new GitLab notes into the conversation and mirrors
// the issue state.
func (m *Manager) syncGitLabNotes(ctx context.Context, cfg Config, gl *gitlabClient, mapping models.GitLabIssue) {
	conv, err := m.convo.GetConversation(0, mapping.ConversationUUID, "")
	if err != nil {
		m.lo.Debug("integration skipping unavailable conversation", "conversation_uuid", mapping.ConversationUUID, "error", err)
		return
	}
	notes, err := gl.listNotes(ctx, mapping.IssueIID)
	if err != nil {
		m.lo.Error("error listing GitLab notes", "issue_iid", mapping.IssueIID, "error", err)
		return
	}

	// The cursor only advances past a note that was imported or explicitly
	// ignored. A failed import stops the pass so the note is retried on the
	// next cycle instead of being skipped forever.
	lastNoteID := mapping.LastNoteID
	for _, note := range notes {
		if note.ID <= lastNoteID {
			continue
		}

		text := strings.TrimSpace(note.Body)
		if note.System || text == "" || strings.Contains(text, autoMarker) {
			lastNoteID = note.ID
			continue
		}

		if err := m.importGitLabNote(ctx, cfg, mapping, note.Author.Name, text, note.WebURL); err != nil {
			m.lo.Error("error writing GitLab note into conversation", "conversation_uuid", conv.UUID, "note_id", note.ID, "error", err)
			break
		}
		lastNoteID = note.ID
	}

	issueState := mapping.IssueState
	issue, err := gl.getIssue(ctx, mapping.IssueIID)
	if err != nil {
		m.lo.Error("error fetching GitLab issue state", "issue_iid", mapping.IssueIID, "error", err)
	} else {
		issueState = issue.State
		if issue.State == "closed" && mapping.IssueState != "closed" {
			if err := m.notifyIssueClosed(cfg, mapping, issue.WebURL); err != nil {
				m.lo.Error("error writing GitLab close note", "conversation_uuid", conv.UUID, "error", err)
			}
		}
	}

	if err := m.updateGitLabCursor(mapping.ID, lastNoteID, issueState); err != nil {
		m.lo.Error("error updating GitLab issue cursor", "issue_iid", mapping.IssueIID, "error", err)
	}
}

// closeConversation moves a conversation to the configured closed status.
func (m *Manager) closeConversation(cfg Config, uuid string, actor umodels.User) {
	statusID := m.closedStatusID(cfg.ClosedStatus)
	if statusID == 0 {
		m.lo.Warn("configured closed status not found", "status", cfg.ClosedStatus)
		return
	}
	if err := m.convo.UpdateConversationStatus(uuid, statusID, "", "", actor); err != nil {
		m.lo.Error("error closing conversation from GitLab", "conversation_uuid", uuid, "error", err)
	}
}

// syncSLAForConversation mirrors SLA warnings and breaches into the GitLab issue.
func (m *Manager) syncSLAForConversation(ctx context.Context, cfg Config, gl *gitlabClient, conv cmodels.Conversation, mapping models.GitLabIssue) {
	if conv.ResolvedAt.Valid || conv.ClosedAt.Valid {
		return
	}

	deadlines := []struct {
		metric string
		due    time.Time
		valid  bool
	}{
		{"首次响应", conv.FirstResponseDueAt.Time, conv.FirstResponseDueAt.Valid},
		{"下一次响应", conv.NextSLADeadlineAt.Time, conv.NextSLADeadlineAt.Valid},
		{"解决", conv.ResolutionDueAt.Time, conv.ResolutionDueAt.Valid},
	}

	now := time.Now()
	for _, deadline := range deadlines {
		if !deadline.valid {
			continue
		}

		secondsLeft := deadline.due.Sub(now).Seconds()
		noticeType := ""
		var kind string
		switch {
		case secondsLeft > 0 && secondsLeft <= cfg.SLAWarnBefore.Seconds():
			noticeType = "warning"
			kind = fmt.Sprintf("提前 %d 分钟到期", int(secondsLeft/60))
		case secondsLeft <= 0:
			noticeType = "breach"
			kind = "已超时"
		}
		if noticeType == "" {
			continue
		}

		inserted, err := m.insertSLANotice(conv.UUID, deadline.metric, deadline.due, noticeType)
		if err != nil {
			m.lo.Error("error recording SLA notice", "conversation_uuid", conv.UUID, "error", err)
			continue
		}
		if !inserted {
			continue
		}

		body, _ := m.redactText(ctx, cfg, fmt.Sprintf(
			"SLA 提醒：工单 %s 的【%s】%s。请及时处理，提醒已同步到工单系统接单人。",
			reference(conv), deadline.metric, kind))
		if err := gl.createNote(ctx, mapping.IssueIID, autoMarker+"\n"+body); err != nil {
			m.lo.Error("error posting SLA notice to GitLab", "issue_iid", mapping.IssueIID, "error", err)
			if err := m.deleteSLANotice(conv.UUID, deadline.metric, deadline.due, noticeType); err != nil {
				m.lo.Error("error rolling back SLA notice", "conversation_uuid", conv.UUID, "error", err)
			}
			continue
		}
		m.lo.Info("posted SLA notice to GitLab", "conversation_uuid", conv.UUID, "metric", deadline.metric, "kind", noticeType)
	}
}

// auditRedaction tags the conversation and leaves a private note describing
// which rules matched. The original sensitive content is never stored.
func (m *Manager) auditRedaction(actor umodels.User, conversationUUID string, findings []string, source string) {
	if len(findings) == 0 {
		return
	}

	conv, err := m.convo.GetConversation(0, conversationUUID, "")
	if err != nil {
		return
	}
	m.addTags(conv, actor, []string{redactionTag})

	note := fmt.Sprintf("内部审计：来自 %s 的内容已脱敏（命中：%s），原敏感内容未写入工单回复。",
		html.EscapeString(source), html.EscapeString(strings.Join(uniqueStrings(findings), ", ")))
	if _, err := m.convo.SendPrivateNote(nil, actor.ID, conversationUUID, note, nil); err != nil {
		m.lo.Error("error writing redaction audit note", "conversation_uuid", conversationUUID, "error", err)
	}
}

// firstIncomingText returns the customer's first public message.
func firstIncomingText(messages []cmodels.Message) string {
	for _, message := range messages {
		if message.Private || message.Type != cmodels.MessageIncoming {
			continue
		}
		text := strings.TrimSpace(message.TextContent)
		if text == "" {
			text = strings.TrimSpace(message.Content)
		}
		if text != "" {
			return text
		}
	}
	return ""
}

func uniqueStrings(in []string) []string {
	out := []string{}
	for _, value := range in {
		if !slices.Contains(out, value) {
			out = append(out, value)
		}
	}
	return out
}

func boolPtr(v bool) *bool {
	return &v
}
