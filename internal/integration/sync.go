package integration

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/integration/models"
	"github.com/abhinavxd/libredesk/internal/sla"
	"github.com/abhinavxd/libredesk/internal/stringutil"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
)

// reconcile performs a full pass over both trackers. It runs periodically and
// catches anything the event-driven path missed.
func (m *Manager) reconcile(ctx context.Context, cfg Config) {
	// Probe first: an unreachable instance would otherwise make every pass do
	// nothing, without a single log line to show the integration is broken.
	if cfg.GitLabEnabled && m.gitLabReachable(ctx, cfg) {
		m.reconcileGitLab(ctx, cfg)
	}
	if cfg.GitHubEnabled {
		m.reconcileGitHub(ctx, cfg)
	}
	if cfg.ScionEnabled && m.scionReachable(ctx, cfg) {
		m.reconcileScion(ctx, cfg)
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

	if cfg.GitLabEnabled && cfg.GitLabOutboundEnabled {
		mappings, err := m.listGitLabIssuesByConversation(conv.UUID)
		if err != nil {
			m.lo.Error("error reading GitLab mappings", "conversation_uuid", conv.UUID, "error", err)
		} else {
			projects := []string{}
			for _, mapping := range mappings {
				if slices.Contains(cfg.GitLabProjects, mapping.Project) && !slices.Contains(projects, mapping.Project) {
					projects = append(projects, mapping.Project)
				}
			}
			for _, rule := range cfg.outboundRulesEffective() {
				ruleCfg := cfg.forRule(rule)
				project := ruleCfg.gitLabOutboundProject()
				if project == "" {
					continue
				}
				if !slices.Contains(projects, project) {
					projects = append(projects, project)
				}
				m.syncTicketToGitLab(ctx, ruleCfg, newGitLabClient(ruleCfg, project), conv, project)
			}
			for _, mapping := range mappings {
				if mapping.IssueIID == 0 || !slices.Contains(cfg.GitLabProjects, mapping.Project) {
					continue
				}
				mappingCfg := cfg.ruleConfigForMapping(mapping.RuleID)
				m.syncSLAForConversation(ctx, mappingCfg, newGitLabClient(mappingCfg, mapping.Project), conv, mapping)
			}
		}
	}
	if cfg.GitHubEnabled {
		if gh, err := newGitHubClient(cfg); err == nil {
			m.syncGitHubConversation(ctx, cfg, gh, conv)
		} else {
			m.lo.Error("error creating GitHub client", "error", err)
		}
	}
	if cfg.ScionEnabled {
		m.syncScionConversation(ctx, cfg, conv)
	}
}

// reconcileGitLab imports issues when inbound is on and creates issues plus SLA
// reminders when outbound is on. Mapped issues always mirror notes.
func (m *Manager) reconcileGitLab(ctx context.Context, cfg Config) {
	for _, project := range cfg.GitLabProjects {
		m.reconcileGitLabProject(ctx, cfg, newGitLabClient(cfg, project), project)
	}
}

// reconcileGitLabProject runs one reconcile pass for a single project.
func (m *Manager) reconcileGitLabProject(ctx context.Context, cfg Config, gl *gitlabClient, project string) {
	m.discoverGitLabMappings(ctx, cfg, gl)

	m.importGitLabIssues(ctx, cfg, gl, project)

	if cfg.GitLabOutboundEnabled {
		for _, rule := range cfg.outboundRulesEffective() {
			ruleCfg := cfg.forRule(rule)
			if project != ruleCfg.gitLabOutboundProject() || triggerEmpty(ruleCfg.Trigger) {
				continue
			}
			gl := newGitLabClient(ruleCfg, project)
			for page := 1; page <= 100; page++ {
				uuids, err := m.listConversationsForOutbound(ruleCfg.Trigger, page, pageSize)
				if err != nil {
					m.lo.Error("error listing conversations for the GitLab outbound trigger", "error", err)
					break
				}
				for _, uuid := range uuids {
					conv, err := m.convo.GetConversation(0, uuid, "")
					if err != nil {
						continue
					}
					m.syncTicketToGitLab(ctx, ruleCfg, gl, conv, project)
				}
				if len(uuids) < pageSize {
					break
				}
			}
		}
	}

	mappings, err := m.listGitLabIssues()
	if err != nil {
		m.lo.Error("error listing GitLab issue mappings", "error", err)
		return
	}
	for _, mapping := range mappings {
		if mapping.IssueIID == 0 || mapping.Project != project {
			continue
		}
		unlock := m.locks.lock(gitlabIssueLockKey(mapping.Project, mapping.IssueIID))
		m.syncGitLabNotes(ctx, cfg, gl, mapping)
		if cfg.GitLabOutboundEnabled {
			if conv, err := m.convo.GetConversation(0, mapping.ConversationUUID, ""); err == nil {
				m.syncSLAForConversation(ctx, cfg.ruleConfigForMapping(mapping.RuleID), gl, conv, mapping)
			}
		}
		unlock()
	}
}

// syncTicketToGitLab creates a GitLab issue for a conversation that matches the
// outbound trigger. It registers a mapping instead when the issue already exists.
func (m *Manager) syncTicketToGitLab(ctx context.Context, cfg Config, gl *gitlabClient, conv cmodels.Conversation, project string) {
	if !cfg.GitLabOutboundEnabled {
		return
	}
	attrs := conversationCustomAttributes(conv)
	issueURL, _ := attrs["gitlab_issue"].(string)
	if isGitHubSourced(attrs) || isScionSourced(attrs) || gitlabConversationSourced(cfg, project, attrs, issueURL) {
		return
	}

	existing, err := m.getGitLabIssue(cfg.ID, conv.UUID, cfg.RuleID)
	if err != nil {
		m.lo.Error("error reading GitLab mapping", "conversation_uuid", conv.UUID, "error", err)
		return
	}
	// A linked issue is the steady state and keeps its project: adopting it
	// again on every event would re-read its notes from the API and refresh a
	// cursor that is already correct. A pending claim, unlike a linked issue, may
	// name a project the admin has since replaced; it is recovered below under
	// the project now configured instead of being skipped forever.
	if gitlabIssueLinked(existing) {
		return
	}

	// No mapping at all, but an issue URL on the conversation: adopt what the
	// previous external adapter created. A pending claim is recovered below
	// instead, so its token keeps fencing the write.
	if gitlabNeedsAttrAdoption(existing, issueURL) {
		if !gitlabIssueBelongsTo(cfg, project, issueURL) {
			return
		}
		m.registerGitLabMappingFromAttr(ctx, cfg, gl, conv, issueURL)
		return
	}

	// Most events are for conversations outside the trigger; check it before
	// touching the mapping table.
	if !triggerMatches(cfg.Trigger, conv) {
		return
	}

	// A local claim is written before the GitLab call and carries a lease, so a
	// crash between creating the issue and storing its IID is recoverable: the
	// next pass takes the claim over and looks the issue up instead of creating
	// a duplicate.
	claim, owned, recovered, err := m.acquireGitLabClaim(cfg.ID, conv.UUID, cfg.RuleID, project)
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
	title := issueTitle(cfg.BrandName, conv, subject)

	// The previous attempt may have created the issue before it died.
	if recovered {
		issue, lookedUp := m.findRecoveredGitLabIssue(ctx, gl, conv, issueURL, title)
		if !lookedUp {
			// The lookup failed, so whether the issue exists is unknown. Keep the
			// claim: releasing it would make the next pass create the issue
			// without looking, duplicating the one this attempt may have made.
			return
		}
		if issue != nil {
			m.adoptGitLabIssue(ctx, cfg, gl, conv, *issue, claim.ClaimToken)
			return
		}
		m.lo.Warn("no GitLab issue found for an interrupted import, creating one", "conversation_uuid", conv.UUID)
	}

	messages, err := m.convo.GetAllConversationMessages(conv.UUID, boolPtr(false), []string{cmodels.MessageIncoming}, 100)
	if err != nil {
		m.lo.Error("error loading conversation messages for GitLab", "conversation_uuid", conv.UUID, "error", err)
		m.releaseGitLabClaim(cfg.ID, conv.UUID, cfg.RuleID, claim.ClaimToken)
		return
	}
	message := firstIncomingMessage(messages)
	body, findings := m.redactText(ctx, cfg, messageText(message))
	body = joinIssueImages(body, m.uploadGitLabIssueImages(ctx, gl, message))
	if body == "" {
		body = "（客户正文为空）"
	}

	issue, err := gl.createIssue(ctx, title, gitlabIssueDescription(conv, cfg.RootURL, subject, body, cfg.BrandName, redactionOn(cfg)), cfg.GitLabLabels)
	if err != nil {
		m.lo.Error("error creating GitLab issue", "conversation_uuid", conv.UUID, "error", err)
		if createRejected(err) {
			// GitLab refused the request, so no issue exists: release the claim
			// and let the next pass start over.
			m.releaseGitLabClaim(cfg.ID, conv.UUID, cfg.RuleID, claim.ClaimToken)
			return
		}
		// The issue may have been created before the connection or response
		// failed. Keep the claim so the next pass adopts it by URL, marker or
		// title instead of creating a duplicate.
		m.lo.Warn("keeping the GitLab issue claim after an inconclusive create failure", "conversation_uuid", conv.UUID)
		return
	}
	if issue.IID == 0 {
		// A 2xx without an IID is equally inconclusive.
		m.lo.Error("GitLab issue response has no IID, keeping the claim", "conversation_uuid", conv.UUID)
		return
	}

	m.addGitLabIssueToAttrs(conv, project, issue.WebURL)
	linked, err := m.insertGitLabIssue(cfg.ID, conv.UUID, cfg.RuleID, project, issue.IID, issue.WebURL, issue.State, 0, claim.ClaimToken)
	if err != nil {
		// The claim stays behind so the next pass can adopt the issue.
		m.lo.Error("error storing GitLab issue mapping", "conversation_uuid", conv.UUID, "error", err)
		return
	}
	if linked == nil {
		m.lo.Warn("GitLab issue mapping was linked by another attempt", "conversation_uuid", conv.UUID, "issue_iid", issue.IID)
		return
	}
	m.lo.Info("created GitLab issue for conversation", "conversation_uuid", conv.UUID, "issue_iid", issue.IID)

	if actor, err := m.systemUser(); err == nil {
		m.auditRedaction(actor, conv.UUID, findings, "工单正文")
	}
}

// findRecoveredGitLabIssue locates the issue a crashed import may have created.
// lookedUp is false when the tracker could not be queried, in which case the
// caller must keep the claim and retry: treating "unknown" as "absent" would
// create a duplicate issue.
func (m *Manager) findRecoveredGitLabIssue(
	ctx context.Context,
	gl *gitlabClient,
	conv cmodels.Conversation,
	issueURL, title string,
) (issue *gitlabIssue, lookedUp bool) {
	// The URL stored on the conversation before the crash names the issue
	// exactly, so it is tried first.
	if iid := issueIIDFromURL(issueURL); iid > 0 {
		found, err := gl.getIssue(ctx, iid)
		switch {
		case err == nil && found.IID > 0:
			return &found, true
		case err != nil && httpStatus(err) != http.StatusNotFound:
			m.lo.Error("error fetching the GitLab issue of an interrupted import",
				"conversation_uuid", conv.UUID, "issue_iid", iid, "error", err)
			return nil, false
		}
		// 404: the issue named on the conversation is gone, so keep looking by
		// marker and title instead of blocking recovery forever.
	}

	// The description marker is written at creation and cannot be edited away,
	// so it identifies the issue even when its title changed meanwhile.
	found, err := gl.findIssueByConversation(ctx, conv.UUID)
	if err != nil {
		m.lo.Error("error looking up GitLab issue by conversation marker after a crashed import",
			"conversation_uuid", conv.UUID, "error", err)
		return nil, false
	}
	if found != nil {
		return found, true
	}

	// Issues created before the marker existed only have their title to go by.
	found, err = gl.findIssueByTitle(ctx, title)
	if err != nil {
		m.lo.Error("error looking up GitLab issue by title after a crashed import",
			"conversation_uuid", conv.UUID, "error", err)
		return nil, false
	}
	return found, true
}

// adoptGitLabIssue attaches an issue created by an earlier, interrupted import
// and baselines its notes so the history is not replayed into the conversation.
func (m *Manager) adoptGitLabIssue(
	ctx context.Context,
	cfg Config,
	gl *gitlabClient,
	conv cmodels.Conversation,
	issue gitlabIssue,
	claimToken string,
) {
	notes, err := gl.listNotes(ctx, issue.IID)
	if err != nil {
		m.lo.Error("error reading notes of the recovered GitLab issue", "conversation_uuid", conv.UUID, "issue_iid", issue.IID, "error", err)
		return
	}
	var lastNoteID int64
	for _, note := range notes {
		lastNoteID = max(lastNoteID, note.ID)
	}

	m.addGitLabIssueToAttrs(conv, gl.project, issue.WebURL)
	linked, err := m.insertGitLabIssue(cfg.ID, conv.UUID, cfg.RuleID, gl.project, issue.IID, issue.WebURL, issue.State, lastNoteID, claimToken)
	if err != nil {
		m.lo.Error("error storing recovered GitLab issue mapping", "conversation_uuid", conv.UUID, "issue_iid", issue.IID, "error", err)
		return
	}
	if linked == nil {
		m.lo.Warn("recovered GitLab issue mapping was linked by another attempt", "conversation_uuid", conv.UUID, "issue_iid", issue.IID)
		return
	}
	m.lo.Info("adopted GitLab issue created by an interrupted import",
		"conversation_uuid", conv.UUID,
		"issue_iid", issue.IID,
		"last_note_id", lastNoteID)
}

// registerGitLabMappingFromAttr adopts an issue URL stored by the previous
// adapter. The note cursor starts at the latest note so history is not replayed.
func (m *Manager) registerGitLabMappingFromAttr(ctx context.Context, cfg Config, gl *gitlabClient, conv cmodels.Conversation, issueURL string) {
	if !gitlabIssueBelongsTo(cfg, gl.project, issueURL) {
		m.lo.Warn("ignoring GitLab issue URL belonging to another instance",
			"conversation_uuid", conv.UUID,
			"url", issueURL,
			"project", gl.project)
		return
	}
	iid := issueIIDFromURL(issueURL)
	if iid == 0 {
		m.lo.Warn("ignoring unparsable GitLab issue URL", "conversation_uuid", conv.UUID, "url", issueURL)
		return
	}

	// The issue may already belong to another conversation, e.g. when a
	// conversation was merged. Never re-point it.
	existing, err := m.findGitLabIssue(gl.project, iid)
	if err != nil {
		m.lo.Error("error checking GitLab issue mapping", "conversation_uuid", conv.UUID, "issue_iid", iid, "error", err)
		return
	}
	if existing != nil && existing.ConversationUUID != conv.UUID {
		m.lo.Warn("GitLab issue is already mapped to another conversation",
			"conversation_uuid", conv.UUID,
			"issue_iid", iid,
			"mapped_to", existing.ConversationUUID)
		return
	}
	if existing != nil {
		if err := m.mirrorLinkedIssueAttr(conv, issueURL); err != nil {
			m.lo.Error("error repairing linked GitLab issue mirror", "conversation_uuid", conv.UUID, "error", err)
		}
		return
	}

	lastNoteID, err := latestGitLabNoteID(ctx, gl, iid)
	if err != nil {
		m.lo.Error("error initialising GitLab note cursor", "issue_iid", iid, "error", err)
		return
	}

	linked, err := m.insertGitLabIssue(cfg.ID, conv.UUID, cfg.RuleID, gl.project, iid, issueURL, "opened", lastNoteID, "")
	if err != nil {
		m.lo.Error("error adopting GitLab issue mapping", "conversation_uuid", conv.UUID, "error", err)
		return
	}
	if linked == nil {
		m.lo.Debug("GitLab issue mapping changed while adopting it", "conversation_uuid", conv.UUID, "issue_iid", iid)
		return
	}
	if err := m.mirrorLinkedIssueAttr(conv, issueURL); err != nil {
		m.lo.Error("error mirroring adopted GitLab issue URL", "conversation_uuid", conv.UUID, "error", err)
	}
	m.lo.Info("adopted existing GitLab issue", "conversation_uuid", conv.UUID, "issue_iid", iid)
}

// discoverGitLabMappings registers conversations that carry a `gitlab_issue`
// custom attribute but no mapping row, e.g. after migrating from the adapter.
func (m *Manager) discoverGitLabMappings(ctx context.Context, cfg Config, gl *gitlabClient) {
	for _, rule := range cfg.outboundRulesEffective() {
		m.discoverGitLabRuleMappings(ctx, cfg.forRule(rule), gl)
	}
}

func (m *Manager) discoverGitLabRuleMappings(ctx context.Context, cfg Config, gl *gitlabClient) {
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
			existing, err := m.getGitLabIssue(cfg.ID, row.UUID, cfg.RuleID)
			if err != nil {
				continue
			}
			if existing != nil {
				if existing.ConversationUUID == row.UUID {
					issueURL := existing.IssueURL
					if issueURL == "" {
						issueURL, _ = attrs["gitlab_issue"].(string)
					}
					if err := m.mirrorLinkedIssueAttr(conv, issueURL); err != nil {
						m.lo.Error("error repairing linked GitLab issue mirror", "conversation_uuid", row.UUID, "error", err)
					}
				}
				continue
			}
			issueURL, _ := attrs["gitlab_issue"].(string)
			if issueURL == "" {
				continue
			}
			if !gitlabIssueBelongsTo(cfg, gl.project, issueURL) {
				continue
			}
			m.registerGitLabMappingFromAttr(ctx, cfg, gl, conv, issueURL)
		}
		if len(rows) < pageSize {
			return
		}
	}
}

// gitlabIssueBelongsTo reports whether an issue URL was created by this
// instance, i.e. it lives on the instance's base URL under the given project.
func gitlabIssueBelongsTo(cfg Config, project, rawURL string) bool {
	issueURL, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	baseURL, err := url.Parse(cfg.GitLabBaseURL)
	if err != nil {
		return false
	}
	if !strings.EqualFold(issueURL.Scheme, baseURL.Scheme) ||
		!strings.EqualFold(issueURL.Host, baseURL.Host) {
		return false
	}

	project = strings.Trim(project, "/")
	if project == "" {
		return false
	}
	prefix := strings.TrimRight(baseURL.Path, "/") + "/" + project + "/"
	if !strings.HasPrefix(issueURL.Path, prefix) {
		return false
	}
	rest := strings.TrimPrefix(issueURL.Path, prefix)
	if !strings.HasPrefix(rest, "-/issues/") && !strings.HasPrefix(rest, "issues/") {
		return false
	}
	return true
}

// syncGitLabNotes imports new GitLab notes into the conversation and mirrors
// the issue state.
func (m *Manager) syncGitLabNotes(ctx context.Context, cfg Config, gl *gitlabClient, mapping models.GitLabIssue) {
	conv, err := m.convo.GetConversation(0, mapping.ConversationUUID, "")
	if err != nil {
		m.lo.Debug("integration skipping unavailable conversation", "conversation_uuid", mapping.ConversationUUID, "error", err)
		return
	}
	// The cursor only advances past a note that was imported or explicitly
	// ignored. A failed import stops the pass so the note is retried on the
	// next cycle instead of being skipped forever.
	lastNoteID := mapping.LastNoteID
	notes, err := gitlabNotesForImport(ctx, cfg, gl, mapping.IssueIID)
	if err != nil {
		if httpStatus(err) == http.StatusNotFound {
			m.removeStaleGitLabMapping(ctx, gl, mapping)
			return
		}
		m.lo.Error("error listing GitLab notes", "issue_iid", mapping.IssueIID, "error", err)
		return
	}
	for _, note := range notes {
		if note.ID <= lastNoteID {
			continue
		}

		text := strings.TrimSpace(note.Body)
		if note.System || text == "" || hasAutoMarker(text, cfg.BrandName) {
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
	cursorState := issueState
	issueLabels := []string{}
	issueFetched := false
	issue, err := gl.getIssue(ctx, mapping.IssueIID)
	if err != nil {
		m.lo.Error("error fetching GitLab issue state", "issue_iid", mapping.IssueIID, "error", err)
		if httpStatus(err) == http.StatusNotFound {
			m.removeStaleGitLabMapping(ctx, gl, mapping)
			return
		}
	} else {
		issueFetched = true
		issueState = issue.State
		cursorState = issueState
		issueLabels = issue.Labels
		if issue.State == "closed" && mapping.IssueState != "closed" {
			_, closesByRule := statusMappingTarget(cfg, issue.State, issue.Labels)
			ruleApplied := closesByRule && mapping.MappedStatus != ""
			closeErr := m.notifyIssueClosed(cfg, mapping, issue.WebURL, !ruleApplied)
			if closeErr != nil {
				m.lo.Error("error writing GitLab close note", "conversation_uuid", conv.UUID, "error", closeErr)
			} else if !ruleApplied && !closesByRule && cfg.CloseOnClose {
				if err := m.updateGitLabMappedStatus(mapping.ID, cfg.ClosedStatus); err != nil {
					m.lo.Error("error recording the GitLab closed status", "issue_iid", mapping.IssueIID, "error", err)
				}
			}
		}
	}

	if issueFetched {
		if _, err := m.applyGitLabStatusMapping(cfg, mapping, issueState, issueLabels); err != nil {
			m.lo.Error("error applying GitLab status mapping", "issue_iid", mapping.IssueIID, "error", err)
		}
	}
	if err := m.updateGitLabCursor(mapping.ID, lastNoteID, cursorState); err != nil {
		m.lo.Error("error updating GitLab issue cursor", "issue_iid", mapping.IssueIID, "error", err)
	}
}

// gitLabProjectReachable distinguishes a deleted issue from a project the token
// can no longer read. Without this probe a 404 on the issue endpoint could be
// mistaken for a deleted issue and unlink a valid mapping.
func (m *Manager) gitLabProjectReachable(ctx context.Context, gl *gitlabClient) error {
	return gl.ping(ctx)
}

// removeStaleGitLabMapping unlinks a deleted issue and clears the stale URL from
// the conversation, so the next pass can create a fresh issue for the ticket.
func (m *Manager) removeStaleGitLabMapping(ctx context.Context, gl *gitlabClient, mapping models.GitLabIssue) {
	if err := m.gitLabProjectReachable(ctx, gl); err != nil {
		m.lo.Debug("keeping GitLab mapping while project access is uncertain",
			"project", gl.project, "issue_iid", mapping.IssueIID, "error", err)
		return
	}
	if err := m.deleteGitLabIssue(mapping.ID); err != nil {
		m.lo.Error("error removing stale GitLab issue mapping", "issue_iid", mapping.IssueIID, "error", err)
		return
	}
	conv, err := m.convo.GetConversation(0, mapping.ConversationUUID, "")
	if err != nil {
		return
	}
	attrs := conversationCustomAttributes(conv)
	removedURL := mapping.IssueURL
	if removedURL == "" {
		removedURL, _ = attrs["gitlab_issue"].(string)
	}
	changed := removeIssueURLFromAttrs(attrs, removedURL)
	if refreshLinkedIssueAttr(attrs, m.linkedIssueAttrKey(), removedURL) {
		changed = true
	}
	if !changed {
		return
	}
	if err := m.convo.UpdateConversationCustomAttributes(conv.UUID, attrs); err != nil {
		m.lo.Error("error clearing stale GitLab issue URL", "conversation_uuid", conv.UUID, "error", err)
	}
}

// gitlabNotesForImport leaves notes untouched when comment sync is off; the
// pass then only refreshes the issue state and keeps the existing cursor.
func gitlabNotesForImport(ctx context.Context, cfg Config, gl *gitlabClient, iid int) ([]gitlabNote, error) {
	if !cfg.GitLabSyncComments {
		return nil, nil
	}
	return gl.listNotes(ctx, iid)
}

// closeConversation moves a conversation to the configured closed status.
func (m *Manager) closeConversation(cfg Config, uuid string, actor umodels.User) error {
	return m.setConversationStatus(uuid, cfg.ClosedStatus, actor)
}

// setConversationStatus moves a conversation to the status with the given name.
// An empty name leaves the status alone; an unknown name is reported so the
// caller can retry instead of losing the transition to a typo.
func (m *Manager) setConversationStatus(uuid, name string, actor umodels.User) error {
	if name == "" {
		return nil
	}
	statusID := m.closedStatusID(name)
	if statusID == 0 {
		m.lo.Warn("configured conversation status not found", "status", name)
		return fmt.Errorf("conversation status %q not found", name)
	}
	if err := m.convo.UpdateConversationStatus(uuid, statusID, "", "", actor); err != nil {
		m.lo.Error("error updating the conversation status from the tracker", "conversation_uuid", uuid, "status", name, "error", err)
		return err
	}
	return nil
}

// syncSLAForConversation mirrors SLA warnings and breaches into the GitLab issue.
func (m *Manager) syncSLAForConversation(ctx context.Context, cfg Config, gl *gitlabClient, conv cmodels.Conversation, mapping models.GitLabIssue) {
	if !cfg.GitLabOutboundEnabled {
		return
	}
	for _, notice := range m.pendingSLANotices(cfg, conv) {
		m.publishSLANotice(ctx, cfg, conv, notice, func(body string) error {
			return gl.createNote(ctx, mapping.IssueIID, autoMarkerFor(cfg.BrandName)+"\n"+body)
		}, fmt.Sprintf("GitLab issue #%d", mapping.IssueIID))
	}
}

// slaNotice is one SLA warning or breach due on a conversation.
type slaNotice struct {
	metric     string
	kind       string
	due        time.Time
	noticeType string
}

// pendingSLANotices returns the SLA warnings and breaches due for a
// conversation, without recording them.
func (m *Manager) pendingSLANotices(cfg Config, conv cmodels.Conversation) []slaNotice {
	if conv.ResolvedAt.Valid || conv.ClosedAt.Valid {
		return nil
	}

	// Applied SLA deadlines stay on the row after the ticket meets them, so a
	// metric counts as pending only while its outcome is still open.
	firstResponseMet := conv.FirstReplyAt.Valid &&
		(!conv.FirstResponseDueAt.Valid || !conv.FirstReplyAt.Time.After(conv.FirstResponseDueAt.Time))

	deadlines := []struct {
		metric    string
		slaMetric string
		due       time.Time
		valid     bool
		settled   bool
	}{
		{"首次响应", sla.MetricFirstResponse, conv.FirstResponseDueAt.Time, conv.FirstResponseDueAt.Valid, firstResponseMet},
		{"下一次响应", sla.MetricNextResponse, conv.NextSLADeadlineAt.Time, conv.NextSLADeadlineAt.Valid, conv.NextResponseMetAt.Valid},
		{"解决", sla.MetricResolution, conv.ResolutionDueAt.Time, conv.ResolutionDueAt.Valid, false},
	}

	now := time.Now()
	notices := []slaNotice{}
	for _, deadline := range deadlines {
		if !deadline.valid || deadline.settled {
			continue
		}

		warnBefore := m.warnBefore(cfg, conv, deadline.slaMetric)
		secondsLeft := deadline.due.Sub(now).Seconds()
		noticeType := ""
		var kind string
		switch {
		case secondsLeft > 0 && secondsLeft <= warnBefore.Seconds():
			noticeType = "warning"
			kind = fmt.Sprintf("提前 %d 分钟到期", int(secondsLeft/60))
		case secondsLeft <= 0:
			noticeType = "breach"
			kind = "已超时"
		}
		if noticeType == "" {
			continue
		}
		notices = append(notices, slaNotice{
			metric:     deadline.metric,
			kind:       kind,
			due:        deadline.due,
			noticeType: noticeType,
		})
	}
	return notices
}

// publishSLANotice records the notice and posts it to the tracker. A failed
// post removes the record again, so the next pass can retry it.
func (m *Manager) publishSLANotice(ctx context.Context, cfg Config, conv cmodels.Conversation, notice slaNotice, post func(string) error, source string) {
	inserted, err := m.insertSLANotice(conv.UUID, notice.metric, notice.due, notice.noticeType, source)
	if err != nil {
		m.lo.Error("error recording SLA notice", "conversation_uuid", conv.UUID, "error", err)
		return
	}
	if !inserted {
		return
	}

	body, _ := m.redactText(ctx, cfg, fmt.Sprintf(
		"SLA 提醒：工单 %s 的【%s】%s。请及时处理，提醒已同步到工单系统。",
		reference(conv), notice.metric, notice.kind))
	if err := post(body); err != nil {
		m.lo.Error("error posting SLA notice", "source", source, "conversation_uuid", conv.UUID, "error", err)
		if err := m.deleteSLANotice(conv.UUID, notice.metric, notice.due, notice.noticeType, source); err != nil {
			m.lo.Error("error rolling back SLA notice", "conversation_uuid", conv.UUID, "error", err)
		}
		return
	}
	m.lo.Info("posted SLA notice", "source", source, "conversation_uuid", conv.UUID, "metric", notice.metric, "kind", notice.kind)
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

	hits := make([]string, 0, len(findings))
	for _, finding := range findings {
		if finding != aiFailureFinding {
			hits = append(hits, finding)
		}
	}

	var note string
	if redactionApplied(findings) {
		m.addTags(conv, actor, []string{redactionTag})
		note = fmt.Sprintf("内部审计：来自 %s 的内容已脱敏（命中：%s），原敏感内容未写入工单回复。",
			html.EscapeString(source), html.EscapeString(strings.Join(uniqueStrings(hits), ", ")))
	} else {
		note = fmt.Sprintf("内部审计：来自 %s 的内容未脱敏（%s），请检查其中的敏感信息。",
			html.EscapeString(source), html.EscapeString(strings.Join(uniqueStrings(findings), ", ")))
	}
	if _, err := m.convo.SendPrivateNote(nil, actor.ID, conversationUUID, note, nil); err != nil {
		m.lo.Error("error writing redaction audit note", "conversation_uuid", conversationUUID, "error", err)
	}
}

// redactionApplied reports whether the findings contain a real rule hit,
// rather than only the label recorded when the AI provider failed.
func redactionApplied(findings []string) bool {
	for _, finding := range findings {
		if finding != aiFailureFinding {
			return true
		}
	}
	return false
}

// warnBefore returns how long before an SLA deadline of the given metric the
// warning is posted. In auto mode the lead time comes from the matching
// warnings of the ticket's own SLA policy; the instance's fixed value is used
// when there is no policy or no matching warning notification to read.
func (m *Manager) warnBefore(cfg Config, conv cmodels.Conversation, metric string) time.Duration {
	if cfg.SLAWarnMode != slaWarnModeAuto {
		return cfg.SLAWarnBefore
	}
	if !conv.SLAPolicyID.Valid {
		return cfg.SLAWarnBefore
	}
	policy, err := m.sla.Get(conv.SLAPolicyID.Int)
	if err != nil {
		m.lo.Warn("error reading SLA policy for the warning lead time", "conversation_uuid", conv.UUID, "error", err)
		return cfg.SLAWarnBefore
	}

	warnBefore := time.Duration(0)
	found := false
	for _, notification := range policy.Notifications {
		if notification.Type != "warning" {
			continue
		}
		if notification.Metric != "" && notification.Metric != metric && notification.Metric != sla.MetricAll {
			continue
		}
		delay, err := time.ParseDuration(notification.TimeDelay)
		if err != nil {
			continue
		}
		if notification.TimeDelayType != "before" && delay < 0 {
			delay = -delay
		}
		if !found || delay < warnBefore {
			warnBefore = delay
			found = true
		}
	}
	if !found {
		return cfg.SLAWarnBefore
	}
	return warnBefore
}

// firstIncomingText returns the customer's first public message.
func firstIncomingText(messages []cmodels.Message) string {
	for _, message := range messages {
		if message.Private || message.Type != cmodels.MessageIncoming {
			continue
		}
		if text := messageText(&message); text != "" {
			return text
		}
	}
	return ""
}

// firstIncomingMessage returns the customer's first public message, including
// an empty one whose only content is an image.
func firstIncomingMessage(messages []cmodels.Message) *cmodels.Message {
	for i := range messages {
		if !messages[i].Private && messages[i].Type == cmodels.MessageIncoming {
			return &messages[i]
		}
	}
	return nil
}

// messageText returns the plain text of a message. An HTML message with no
// text (e.g. only an image) yields "", never the raw markup.
func messageText(message *cmodels.Message) string {
	if message == nil {
		return ""
	}
	if text := strings.TrimSpace(message.TextContent); text != "" {
		return text
	}
	if message.ContentType == cmodels.ContentTypeText {
		return strings.TrimSpace(message.Content)
	}
	return strings.TrimSpace(stringutil.HTML2Text(message.Content))
}

// joinIssueImages appends uploaded image Markdown to the issue body. An
// image-only message must not render as the empty-body placeholder.
func joinIssueImages(body string, images []string) string {
	body = strings.TrimSpace(body)
	if len(images) == 0 {
		return body
	}
	if body == "" {
		return strings.Join(images, "\n\n")
	}
	return body + "\n\n" + strings.Join(images, "\n\n")
}

// isIssueImage reports whether an attachment is an image.
func isIssueImage(contentType string) bool {
	contentType = strings.ToLower(strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]))
	return strings.HasPrefix(contentType, "image/")
}

// uploadGitLabIssueImages copies the first message's images into the project
// and returns Markdown references. Uploads are best-effort: a failure must not
// block the issue itself.
func (m *Manager) uploadGitLabIssueImages(ctx context.Context, gl *gitlabClient, message *cmodels.Message) []string {
	if message == nil || m.media == nil {
		return nil
	}

	images := make([]string, 0, len(message.Attachments))
	for _, attachment := range message.Attachments {
		if !isIssueImage(attachment.ContentType) {
			continue
		}
		content, err := m.media.GetBlob(attachment.UUID)
		if err != nil {
			m.lo.Warn("error reading attachment for GitLab issue",
				"conversation_uuid", message.ConversationUUID,
				"attachment_uuid", attachment.UUID,
				"error", err)
			continue
		}
		upload, err := gl.uploadFile(ctx, attachment.Name, attachment.ContentType, content)
		if err != nil {
			m.lo.Warn("error uploading attachment to GitLab issue",
				"conversation_uuid", message.ConversationUUID,
				"attachment_uuid", attachment.UUID,
				"error", err)
			continue
		}
		if upload.Markdown != "" {
			images = append(images, upload.Markdown)
		}
	}
	return images
}

// gitlabIssueDescription builds the issue body. The conversation marker comes
// first: unlike the title it cannot be edited, so an interrupted import can
// always find the issue it already created. The redaction notice is only added
// when redaction is configured; claiming it otherwise misstates what happens
// to the customer's data.
func gitlabIssueDescription(conv cmodels.Conversation, rootURL, subject, body, brand string, redacted bool) string {
	note := "说明：请通过工单系统回复客户。"
	if redacted {
		note = "说明：客户联系方式与敏感信息已脱敏，请通过工单系统回复客户。"
	}
	meta := strings.Join([]string{
		fmt.Sprintf("%s 工单：%s（%s）", issueBrand(brand), reference(conv), html.EscapeString(subject)),
		fmt.Sprintf("工单链接：%s/inboxes/all/conversation/%s", rootURL, conv.UUID),
		note,
	}, "\n")
	return gitlabConversationMarker(brand, conv.UUID) + "\n\n" + body + "\n\n---\n\n" + meta
}

// gitlabIssueLinked reports whether a conversation already has a real issue
// mapping. A pending claim (issue_iid = 0) is not linked: it is recovered.
func gitlabIssueLinked(issue *models.GitLabIssue) bool {
	return issue != nil && issue.IssueIID > 0
}

// gitLabTargetProject picks the project a conversation should sync into. A
// linked issue stays in its own project and is skipped when that project is no
// longer configured; a conversation without one, or with only a pending claim,
// follows the outbound project so a stale claim cannot block it forever.
func gitLabTargetProject(cfg Config, mapping *models.GitLabIssue) string {
	switch {
	case mapping == nil || !gitlabIssueLinked(mapping):
		return cfg.gitLabOutboundProject()
	case slices.Contains(cfg.GitLabProjects, mapping.Project):
		return mapping.Project
	}
	return ""
}

// gitlabNeedsAttrAdoption reports whether the issue URL stored on a conversation
// should be adopted as its mapping. Only a conversation without any mapping row
// adopts: a linked issue is left alone, and a pending claim is recovered through
// its token instead.
func gitlabNeedsAttrAdoption(issue *models.GitLabIssue, issueURL string) bool {
	return issueURL != "" && issue == nil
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
