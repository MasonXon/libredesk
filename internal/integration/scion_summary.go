package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"regexp"
	"slices"
	"strings"
	"time"

	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/integration/models"
	"github.com/volatiletech/null/v9"
)

const (
	summaryLegacyKey          = "legacy"
	labelSummarySep           = "\x1f"
	summaryAgentAuthor        = "客服"
	summaryCustomerRole       = "客户"
	summaryCommentLimit       = 200
	summaryCommentRuneLimit   = 4000
	summaryTotalRuneLimit     = 40000
	summaryIssueBodyRuneLimit = 8000
	summaryTruncatedSuffix    = "…（已截断）"
	// scionSummarySnapshotVersion marks the persisted snapshot format. Version 2
	// stores a Transcript built from the ticket title, ticket number, and
	// non-ticket comments. Older snapshots keep their persisted whole-issue
	// Transcript, so rendering does not need to branch on Version.
	scionSummarySnapshotVersion = 2
)

// scionSummarySnapshot is the immutable issue content captured when a digest
// trigger fires, so retries and adopted messages never re-read Scion.
type scionSummarySnapshot struct {
	// Version is the snapshot format marker; see scionSummarySnapshotVersion.
	Version         int
	IssueTitle      string
	IssueBody       string
	Transcript      string
	Comments        []scionSummaryComment
	OmittedComments int
}

type scionSummaryComment struct {
	ID             int64
	Author         string
	CreatedAt      time.Time
	BodyText       string
	BodyHTML       string
	TicketAppended bool
}

var htmlCommentOnlyRE = regexp.MustCompile(`^\s*(?:<!--.*?-->\s*)+$`)

func labelSummarySignature(configured, labels []string) string {
	if !digestLabelsMatch(configured, labels) {
		return ""
	}
	matched := make([]string, 0, len(configured))
	for _, want := range configured {
		want = strings.TrimSpace(want)
		if want == "" {
			continue
		}
		for _, label := range labels {
			if strings.TrimSpace(label) == want {
				matched = append(matched, want)
				break
			}
		}
	}
	slices.Sort(matched)
	return strings.Join(slices.Compact(matched), labelSummarySep)
}

func scionSummaryTriggerReason(digest DigestConfig, mapping models.ScionIssue, issue scionIssue, issueFetched bool, stats models.ScionDigestPendingStats, now time.Time) (string, string) {
	labelSig := ""
	if issueFetched {
		labelSig = labelSummarySignature(digest.FlushLabels, issue.Labels)
		if digest.FlushOnClose && issue.State == "closed" && mapping.CloseSummaryKey == "" {
			return "close", labelSig
		}
		if digest.FlushOnReopen && mapping.IssueState == "closed" && issue.State == "open" && mapping.ReopenSummaryKey == "" {
			return "state_change", labelSig
		}
		if labelSig != "" && labelSig != mapping.LabelSummaryKey && mapping.LabelSummaryKey != summaryLegacyKey {
			return "label", labelSig
		}
	}
	if digest.MaxComments > 0 && stats.Count > 0 && stats.Count >= int64(digest.MaxComments) {
		return "count", labelSig
	}
	if digest.MaxWaitMinutes > 0 && stats.Count > 0 && stats.FirstAt.Valid && now.Sub(stats.FirstAt.Time) >= time.Duration(digest.MaxWaitMinutes)*time.Minute {
		return "max_wait", labelSig
	}
	if digest.SilenceMinutes > 0 && stats.Count > 0 && stats.LastAt.Valid && now.Sub(stats.LastAt.Time) >= time.Duration(digest.SilenceMinutes)*time.Minute {
		return "silence", labelSig
	}
	return "", labelSig
}

func (m *Manager) handleScionSummary(ctx context.Context, cfg Config, sc *scionClient, mapping models.ScionIssue, issue scionIssue, stats models.ScionDigestPendingStats, reason, labelSig string) error {
	conv, err := m.convo.GetConversation(0, mapping.ConversationUUID, "")
	if err != nil {
		return err
	}
	if !scionContactMailable(conv) {
		m.lo.Warn("skipping Scion summary for a contact without a mailable email",
			"conversation_uuid", mapping.ConversationUUID,
			"repo", mapping.Repo,
			"issue_number", mapping.IssueNumber,
			"trigger", reason)
		if scionSummaryIssueTrigger(reason) {
			handled, err := m.acknowledgeScionSummaryIssueRules(cfg, mapping, issue, reason, labelSig)
			if err != nil {
				return err
			}
			if !handled {
				return nil
			}
		}
		return m.skipScionDigestPending(mapping.ID, "email_invalid")
	}
	comments, err := sc.listComments(ctx, mapping.IssueNumber)
	if err != nil {
		return err
	}
	pendingItems, err := m.listScionDigestPendingItems(mapping.ID)
	if err != nil {
		return err
	}
	snapshot := m.buildScionSummary(ctx, cfg, conv, issue, comments, pendingItems)
	batch, err := m.createScionSummaryBatch(cfg, mapping, issue, stats, reason, labelSig, snapshot)
	if err != nil || batch == nil {
		return err
	}
	return m.sendScionDigestBatch(ctx, cfg, mapping, sc.issueURL(mapping.IssueNumber), batch)
}

func scionSummaryIssueTrigger(reason string) bool {
	return reason == "close" || reason == "state_change" || reason == "label"
}

func (m *Manager) reconcileScionLabelSummaryKey(cfg Config, mapping models.ScionIssue, issue scionIssue, issueFetched bool) error {
	if !issueFetched {
		return nil
	}
	sig := labelSummarySignature(cfg.ScionDigest.FlushLabels, issue.Labels)
	if sig == "" {
		if mapping.LabelSummaryKey == "" {
			return nil
		}
		return m.clearScionLabelSummaryKey(mapping.ID)
	}
	if mapping.LabelSummaryKey == summaryLegacyKey {
		return m.setScionLabelSummaryKey(mapping.ID, sig)
	}
	return nil
}

func (m *Manager) buildScionSummary(ctx context.Context, cfg Config, conv cmodels.Conversation, issue scionIssue, comments []scionComment, pendingItems []models.ScionDigestItem) scionSummarySnapshot {
	title, _ := m.redactText(ctx, cfg, cleanScionIssueTitle(issue, cfg, conv))
	if title == "" {
		title, _ = m.redactText(ctx, cfg, digestSubject(conv))
	}
	body := cleanScionIssueBody(issue.Body, cfg.BrandName)
	body, _ = m.redactText(ctx, cfg, body)
	body = truncateSummaryText(body, summaryIssueBodyRuneLimit)
	pendingByCommentID := make(map[int64]models.ScionDigestItem, len(pendingItems))
	for _, item := range pendingItems {
		pendingByCommentID[item.CommentID] = item
	}
	allComments := m.normalizeScionSummaryComments(ctx, cfg, comments, pendingByCommentID)
	normalized, omitted := limitScionSummaryComments(allComments)
	nonTicket := make([]scionSummaryComment, 0, len(allComments))
	for _, comment := range allComments {
		if !comment.TicketAppended {
			nonTicket = append(nonTicket, comment)
		}
	}
	nonTicket, _ = limitScionSummaryComments(nonTicket)
	return scionSummarySnapshot{
		Version:         scionSummarySnapshotVersion,
		IssueTitle:      title,
		IssueBody:       body,
		Transcript:      scionSummaryTranscript(title, reference(conv), nonTicket),
		Comments:        normalized,
		OmittedComments: omitted,
	}
}

func cleanScionIssueTitle(issue scionIssue, cfg Config, conv cmodels.Conversation) string {
	title := strings.TrimSpace(issue.Title)
	prefix := strings.TrimSpace(issueTitle(cfg.BrandName, conv, ""))
	if strings.HasPrefix(title, prefix) {
		title = strings.TrimSpace(strings.TrimPrefix(title, prefix))
	}
	if title == "" {
		return digestSubject(conv)
	}
	return title
}

func cleanScionIssueBody(body, brand string) string {
	text := strings.ReplaceAll(body, "\r\n", "\n")
	lines := strings.Split(text, "\n")
	if len(lines) > 0 && hasAnyConversationMarker(lines[0], brand) {
		lines = lines[1:]
	}
	text = strings.Join(lines, "\n")
	if idx := strings.LastIndex(text, "\n\n---\n\n"); idx >= 0 {
		meta := text[idx+len("\n\n---\n\n"):]
		if strings.Contains(meta, "工单链接：") || strings.Contains(meta, "说明：") || strings.Contains(meta, issueBrand(brand)+" 工单：") {
			text = text[:idx]
		}
	}
	text = strings.ReplaceAll(text, autoMarkerFor(brand), "")
	text = strings.ReplaceAll(text, autoMarker, "")
	bodyLines := strings.Split(text, "\n")
	kept := make([]string, 0, len(bodyLines))
	for _, line := range bodyLines {
		if htmlCommentOnlyRE.MatchString(line) {
			continue
		}
		kept = append(kept, strings.TrimRight(line, " \t"))
	}
	return strings.TrimSpace(strings.Join(kept, "\n"))
}

func (m *Manager) normalizeScionSummaryComments(ctx context.Context, cfg Config, comments []scionComment, pendingByCommentID map[int64]models.ScionDigestItem) []scionSummaryComment {
	out := make([]scionSummaryComment, 0, len(comments))
	now := time.Now().UTC()
	for _, comment := range comments {
		raw := strings.TrimSpace(comment.Body)
		if raw == "" {
			continue
		}
		hasMarker := hasAutoMarker(raw, cfg.BrandName)
		text := strings.TrimSpace(stripScionAutoMarker(raw, cfg.BrandName))
		if text == "" {
			continue
		}
		author := strings.TrimSpace(comment.Author)
		if hasMarker {
			switch {
			case strings.HasPrefix(text, "客户回复（"):
				if idx := strings.Index(text, "）："); idx >= 0 {
					author = strings.TrimSpace(text[len("客户回复（"):idx])
					if author == "" {
						author = summaryCustomerRole
					}
					text = strings.TrimSpace(text[idx+len("）："):])
				} else {
					author = summaryAgentAuthor
				}
			case strings.HasPrefix(text, "SLA 提醒："):
				continue
			default:
				author = summaryAgentAuthor
			}
		} else if author == "" {
			author = "unknown"
		}
		safe, _ := m.redactText(ctx, cfg, text)
		if safe == "" {
			continue
		}
		if !scionCommentReplyEligible(cfg, author, safe) {
			continue
		}
		truncated := len([]rune(safe)) > summaryCommentRuneLimit
		safe = truncateSummaryText(safe, summaryCommentRuneLimit)
		bodyHTML := scionSummaryHTML(safe)
		if !truncated {
			if item, ok := pendingByCommentID[comment.ID]; ok && scionDigestItemHasStagedMedia(item) {
				bodyHTML = item.BodyHTML
			}
		}
		createdAt := now
		if comment.CreatedAtMs > 0 {
			createdAt = time.UnixMilli(comment.CreatedAtMs).UTC()
		}
		out = append(out, scionSummaryComment{
			ID:             comment.ID,
			Author:         author,
			CreatedAt:      createdAt,
			BodyText:       safe,
			BodyHTML:       bodyHTML,
			TicketAppended: hasMarker,
		})
	}
	return out
}

func scionDigestItemHasStagedMedia(item models.ScionDigestItem) bool {
	var media []json.RawMessage
	return json.Unmarshal(item.Media, &media) == nil && len(media) > 0
}

func limitScionSummaryComments(comments []scionSummaryComment) ([]scionSummaryComment, int) {
	omitted := 0
	if len(comments) > summaryCommentLimit {
		omitted = len(comments) - summaryCommentLimit
		comments = comments[len(comments)-summaryCommentLimit:]
	}
	kept := make([]scionSummaryComment, 0, len(comments))
	total := 0
	for i := len(comments) - 1; i >= 0; i-- {
		comment := comments[i]
		remaining := summaryTotalRuneLimit - total
		if remaining <= 0 {
			omitted++
			continue
		}
		if len([]rune(comment.BodyText)) > remaining {
			comment.BodyText = truncateSummaryText(comment.BodyText, remaining)
			comment.BodyHTML = scionSummaryHTML(comment.BodyText)
		}
		total += len([]rune(comment.BodyText))
		kept = append(kept, comment)
	}
	slices.Reverse(kept)
	return kept, omitted
}

func truncateSummaryText(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	suffix := []rune(summaryTruncatedSuffix)
	if limit <= len(suffix) {
		return string(runes[:limit])
	}
	return string(runes[:limit-len(suffix)]) + summaryTruncatedSuffix
}

func stripScionAutoMarker(body, brand string) string {
	text := strings.ReplaceAll(body, autoMarkerFor(brand), "")
	text = strings.ReplaceAll(text, autoMarker, "")
	lines := strings.Split(text, "\n")
	if len(lines) > 0 && hasAutoMarker(lines[0], brand) {
		lines = lines[1:]
	}
	return strings.Join(lines, "\n")
}

func scionSummaryHTML(text string) string {
	return strings.ReplaceAll(markdownImagesToHTML(html.EscapeString(text)), "\n", "<br/>")
}

func scionSummaryTranscript(title, reference string, comments []scionSummaryComment) string {
	kept := make([]scionSummaryComment, 0, len(comments))
	for _, comment := range comments {
		if !comment.TicketAppended {
			kept = append(kept, comment)
		}
	}
	if len(kept) == 0 {
		return ""
	}
	lines := make([]string, 0, len(kept)+2)
	if title != "" {
		lines = append(lines, "工单标题: "+truncateDigestRunes(title, digestTranscriptItemLimit))
	}
	if reference != "" {
		lines = append(lines, "工单号: "+truncateDigestRunes(reference, digestTranscriptItemLimit))
	}
	for _, comment := range kept {
		lines = append(lines, comment.Author+": "+truncateDigestRunes(comment.BodyText, digestTranscriptItemLimit))
	}
	return truncateDigestTranscript(lines)
}

func scionSummaryTimes(issue scionIssue, comments []scionSummaryComment, now time.Time) (time.Time, time.Time) {
	first := issue.created().UTC()
	if first.IsZero() {
		first = now
	}
	var last time.Time
	if len(comments) > 0 {
		last = comments[len(comments)-1].CreatedAt
	}
	if last.IsZero() && issue.ClosedAtMs > 0 {
		last = time.UnixMilli(issue.ClosedAtMs).UTC()
	}
	if last.IsZero() {
		last = now
	}
	return first, last
}

func scionDigestSnapshotEmpty(raw json.RawMessage) bool {
	trimmed := strings.TrimSpace(string(raw))
	return trimmed == "" || trimmed == "{}" || trimmed == "null"
}

func (m *Manager) sendScionSummaryBatch(ctx context.Context, cfg Config, mapping models.ScionIssue, issueURL string, claimed *models.ScionDigestBatch) error {
	var snapshot scionSummarySnapshot
	if err := json.Unmarshal(claimed.Snapshot, &snapshot); err != nil {
		return m.retryScionDigestBatch(claimed, err)
	}
	items, err := m.getScionDigestBatchItems(claimed.ID)
	if err != nil {
		return err
	}
	conv, err := m.convo.GetConversation(0, mapping.ConversationUUID, "")
	if err != nil {
		return m.retryScionDigestBatch(claimed, err)
	}
	if !scionContactMailable(conv) {
		return m.cancelScionDigestBatch(claimed, "skipped", "email_invalid")
	}
	actor, err := m.systemUser()
	if err != nil {
		return m.retryScionDigestBatch(claimed, err)
	}

	summary := claimed.Summary
	if summary == "" && cfg.ScionDigest.SummaryMode == summaryModeAI && cfg.ScionDigest.AIProviderID > 0 {
		summary = m.summarizeScionDigestTranscript(ctx, cfg.ScionDigest.AIProviderID, cfg.ScionDigest.SummaryPrompt, snapshot.Transcript)
		if summary != "" {
			persisted, err := m.updateScionDigestBatchStatus(claimed.ID, "pending", claimed.MessageUUID, claimed.LastError, claimed.NextAttemptAt, claimed.ClaimedAt, summary)
			if err != nil {
				return m.retryScionDigestBatch(claimed, err)
			}
			claimed = persisted
		}
	}
	body := m.renderScionSummary(cfg, conv, issueURL, summary, snapshot)

	commentIDs := make([]int64, 0, len(snapshot.Comments))
	for _, comment := range snapshot.Comments {
		commentIDs = append(commentIDs, comment.ID)
	}
	meta := redactionMeta(cfg)
	if meta == nil {
		meta = map[string]any{}
	}
	meta["source_label"] = fmt.Sprintf("Scion %s#%d 汇总回复", mapping.Repo, mapping.IssueNumber)
	if claimed.TriggerReason == "close" {
		meta["source_label"] = fmt.Sprintf("Scion %s#%d 关闭总结", mapping.Repo, mapping.IssueNumber)
	}
	meta["source_url"] = issueURL
	meta["scion_digest_batch_id"] = claimed.ID
	meta["scion_digest_comment_ids"] = commentIDs
	meta["scion_summary_trigger"] = claimed.TriggerReason

	media := m.scionDigestMedia(items)
	message, err := m.convo.QueueReply(
		media,
		conv.InboxID,
		actor.ID,
		conv.ContactID,
		conv.UUID,
		body,
		[]string{strings.TrimSpace(conv.Contact.Email.String)},
		nil,
		nil,
		"",
		meta,
	)
	if err != nil {
		return m.retryScionDigestBatch(claimed, err)
	}
	if err := m.linkScionDigestMedia(message.ID, actor.ID, media); err != nil {
		return m.retryScionDigestBatch(claimed, err)
	}
	_, err = m.updateScionDigestBatchStatus(claimed.ID, "queued", null.StringFrom(message.UUID), "", null.Time{}, null.Time{}, claimed.Summary)
	return err
}

func (m *Manager) renderScionSummary(cfg Config, conv cmodels.Conversation, issueURL, summary string, snapshot scionSummarySnapshot) string {
	data := scionDigestTemplateData{
		Brand:           issueBrand(cfg.BrandName),
		Reference:       reference(conv),
		Subject:         digestSubject(conv),
		CustomerName:    digestCustomerName(conv),
		IssueURL:        issueURL,
		CommentCount:    len(snapshot.Comments),
		IssueTitle:      snapshot.IssueTitle,
		IssueBody:       template.HTML(scionSummaryHTML(snapshot.IssueBody)),
		IsIssueSummary:  true,
		OmittedComments: snapshot.OmittedComments,
		Comments:        make([]scionDigestTemplateComment, 0, len(snapshot.Comments)),
		FallbackSummary: scionSummaryFallback(snapshot, conv),
	}
	if summary != "" {
		data.HasSummary = true
		escaped := html.EscapeString(strings.ReplaceAll(summary, "\r\n", "\n"))
		data.Summary = template.HTML(strings.ReplaceAll(escaped, "\n", "<br/>"))
	}
	for _, comment := range snapshot.Comments {
		data.Comments = append(data.Comments, scionDigestTemplateComment{
			Author: comment.Author,
			Time:   comment.CreatedAt.Local().Format("2006-01-02 15:04"),
			Body:   template.HTML(comment.BodyHTML),
		})
	}
	return m.renderScionDigestTemplate(cfg, data)
}
