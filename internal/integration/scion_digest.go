package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"strings"
	"time"
	"unicode"

	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/integration/models"
	mmodels "github.com/abhinavxd/libredesk/internal/media/models"
	"github.com/volatiletech/null/v9"
)

const (
	maxDigestBatchItems        = 200
	digestClaimLease           = 5 * time.Minute
	digestMaxAttempts          = 5
	digestSummaryTimeout       = 20 * time.Second
	digestTranscriptItemLimit  = 2000
	digestTranscriptTotalLimit = 12000
)

const defaultScionDigestTemplate = `{{if .IsIssueSummary}}<div>
  <p>{{.CustomerName}}，您好：</p>
  <p>以下是您反馈的问题「{{.IssueTitle}}」（工单号 {{.Reference}}）的总结，共 {{.CommentCount}} 条评论。</p>
  {{if .IssueBody}}<p><strong>问题描述</strong></p><p>{{.IssueBody}}</p>{{end}}
  {{if .HasSummary}}<p><strong>摘要</strong></p><p>{{.Summary}}</p>{{end}}
  {{if .OmittedComments}}<p>（较早的 {{.OmittedComments}} 条评论已省略）</p>{{end}}
  {{range .Comments}}<p><strong>{{.Author}}</strong></p><p>{{.Body}}</p>{{end}}
  <p>如有其他问题，请直接回复本邮件。</p>
  <p>{{.Brand}}</p>
</div>{{else}}<div>
  <p>{{.CustomerName}}，您好：</p>
  <p>以下是您反馈的问题「{{.Subject}}」（工单号 {{.Reference}}）的进展汇总，共 {{.CommentCount}} 条评论。</p>
  {{if .HasSummary}}<p><strong>摘要</strong></p><p>{{.Summary}}</p>{{end}}
  {{range .Comments}}<p><strong>{{.Author}}</strong></p><p>{{.Body}}</p>{{end}}
  <p>如有其他问题，请直接回复本邮件。</p>
  <p>{{.Brand}}</p>
</div>{{end}}`

const (
	defaultScionAISummaryFallbackZH = "目前暂无进一步进展，我们会在后续工作中持续跟踪此问题，如有更新会及时同步。"
	defaultScionAISummaryFallbackEN = "There are no further updates at the moment. We will keep tracking this issue and let you know as soon as there is any news."
	digestEmptySubject              = "(无标题)"
)

const defaultScionAISummaryTemplate = `<div>
  <p>工单标题：{{.IssueTitle}}</p>
  <p>工单号：{{.Reference}}</p>
  {{if .HasSummary}}<p>{{.Summary}}</p>{{else}}<p>{{.FallbackSummary}}</p>{{end}}
</div>`

// DigestSummarizer optionally summarizes a digest transcript through a
// completion provider. When it is not implemented or fails, the digest renders
// its built-in fallback text instead of a model summary.
type DigestSummarizer interface {
	SummarizeForDigest(ctx context.Context, providerID int, systemPrompt, transcript string) (string, error)
}

type scionDigestTemplateData struct {
	Brand           string
	Reference       string
	Subject         string
	CustomerName    string
	IssueURL        string
	CommentCount    int
	Summary         template.HTML
	HasSummary      bool
	Comments        []scionDigestTemplateComment
	IssueTitle      string
	IssueBody       template.HTML
	FallbackSummary string
	IsIssueSummary  bool
	OmittedComments int
}

type scionDigestTemplateComment struct {
	Author string
	Time   string
	Body   template.HTML
}

// enqueueScionDigestItem records one comment for the digest reply. The
// (mapping_id, comment_id) unique key makes replays a no-op.
func (m *Manager) enqueueScionDigestItem(cfg Config, mapping models.ScionIssue, conversationUUID string, comment scionComment, author, bodyText, bodyHTML string, media []mmodels.Media) error {
	commentCreatedAt := time.Now().UTC()
	if comment.CreatedAtMs > 0 {
		commentCreatedAt = time.UnixMilli(comment.CreatedAtMs).UTC()
	}
	if media == nil {
		media = []mmodels.Media{}
	}
	mediaJSON, err := json.Marshal(media)
	if err != nil {
		return err
	}
	_, err = m.insertScionDigestItem(models.ScionDigestItem{
		IntegrationID:    cfg.ID,
		MappingID:        mapping.ID,
		ConversationUUID: conversationUUID,
		Repo:             mapping.Repo,
		IssueNumber:      mapping.IssueNumber,
		CommentID:        comment.ID,
		Author:           author,
		CommentCreatedAt: commentCreatedAt,
		BodyHTML:         bodyHTML,
		BodyText:         bodyText,
		Media:            mediaJSON,
	})
	return err
}

// handleScionDigest reconciles the active digest batch and flushes pending
// comments when a configured trigger fires. It runs inside the per-issue lock
// shared by webhooks and polling.
func (m *Manager) handleScionDigest(ctx context.Context, cfg Config, sc *scionClient, mapping models.ScionIssue, issue scionIssue, issueFetched bool) error {
	if cfg.scionReplyMode() != replyModeDigest {
		if err := m.cancelScionDigestPending(mapping.ID); err != nil {
			return err
		}
		active, err := m.getScionDigestActiveBatch(mapping.ID)
		if err != nil || active == nil {
			return err
		}
		return m.reconcileQueuedScionDigestBatch(active)
	}
	issueURL := sc.issueURL(mapping.IssueNumber)
	active, err := m.reconcileActiveScionDigestBatch(ctx, cfg, mapping, issueURL)
	if err != nil {
		return err
	}
	if active {
		return nil
	}

	stats, err := m.getScionDigestPendingStats(mapping.ID)
	if err != nil {
		return err
	}

	now := time.Now().UTC()
	reason, labelSig := scionSummaryTriggerReason(cfg.ScionDigest, mapping, issue, issueFetched, stats, now)
	if !issueFetched && reason != "" {
		fetched, err := sc.getIssue(ctx, mapping.IssueNumber)
		if err != nil {
			return fmt.Errorf("fetching the Scion issue for the summary: %w", err)
		}
		issue = fetched
		issueFetched = true
		reason, labelSig = scionSummaryTriggerReason(cfg.ScionDigest, mapping, issue, issueFetched, stats, now)
	}
	if reason == "" {
		return m.reconcileScionLabelSummaryKey(cfg, mapping, issue, issueFetched)
	}
	return m.handleScionSummary(ctx, cfg, sc, mapping, issue, stats, reason, labelSig)
}

// reconcileActiveScionDigestBatch finishes a queued batch or retries a pending
// one, and reports whether an active batch still blocks a new one.
func (m *Manager) reconcileActiveScionDigestBatch(ctx context.Context, cfg Config, mapping models.ScionIssue, issueURL string) (bool, error) {
	batch, err := m.getScionDigestActiveBatch(mapping.ID)
	if err != nil || batch == nil {
		return false, err
	}
	switch batch.Status {
	case "queued":
		if err := m.reconcileQueuedScionDigestBatch(batch); err != nil {
			return true, err
		}
	case "pending":
		now := time.Now().UTC()
		if batch.ClaimedAt.Valid && now.Sub(batch.ClaimedAt.Time) < digestClaimLease {
			return true, nil
		}
		if batch.NextAttemptAt.Valid && now.Before(batch.NextAttemptAt.Time) {
			return true, nil
		}
		if err := m.sendScionDigestBatch(ctx, cfg, mapping, issueURL, batch); err != nil {
			return true, err
		}
	}
	updated, err := m.getScionDigestActiveBatch(mapping.ID)
	if err != nil {
		return true, err
	}
	return updated != nil, nil
}

func (m *Manager) reconcileQueuedScionDigestBatch(batch *models.ScionDigestBatch) error {
	if batch.Status != "queued" {
		return nil
	}
	if !batch.MessageUUID.Valid || batch.MessageUUID.String == "" {
		_, err := m.finishScionDigestBatch(batch.ID, "failed", batch.MessageUUID, "message_missing", null.Time{}, null.Time{}, batch.Summary, "failed", "send_failed")
		return err
	}
	status, err := m.getMessageStatusByUUID(batch.MessageUUID.String)
	if err != nil {
		return err
	}
	switch status {
	case cmodels.MessageStatusSent:
		_, err := m.finishScionDigestBatch(batch.ID, "sent", batch.MessageUUID, "", null.Time{}, null.Time{}, batch.Summary, "sent", "")
		return err
	case cmodels.MessageStatusFailed:
		_, err := m.finishScionDigestBatch(batch.ID, "failed", batch.MessageUUID, "message_send_failed", null.Time{}, null.Time{}, batch.Summary, "failed", "send_failed")
		return err
	case "":
		_, err := m.finishScionDigestBatch(batch.ID, "failed", batch.MessageUUID, "message_missing", null.Time{}, null.Time{}, batch.Summary, "failed", "send_failed")
		return err
	default:
		return nil
	}
}

// sendScionDigestBatch claims a pending batch and queues one customer reply for
// its comments. Failures schedule a retry; a message that already exists is
// adopted on the next attempt instead of being queued twice.
func (m *Manager) sendScionDigestBatch(ctx context.Context, cfg Config, mapping models.ScionIssue, issueURL string, batch *models.ScionDigestBatch) error {
	claimed, err := m.claimScionDigestBatch(batch.ID)
	if err != nil || claimed == nil {
		return err
	}

	existing, err := m.getScionDigestBatchMessage(mapping.ConversationUUID, claimed.ID)
	if err != nil {
		return err
	}
	if existing != nil {
		items, err := m.getScionDigestBatchItems(claimed.ID)
		if err != nil {
			return err
		}
		actor, err := m.systemUser()
		if err != nil {
			return m.retryScionDigestBatch(claimed, err)
		}
		valid := make([]models.ScionDigestItem, 0, len(items))
		for _, item := range items {
			if item.Status == "skipped" || !scionCommentReplyEligible(cfg, item.Author, item.BodyText) {
				continue
			}
			valid = append(valid, item)
		}
		if err := m.linkScionDigestMedia(existing.ID, actor.ID, m.scionDigestMedia(valid)); err != nil {
			return m.retryScionDigestBatch(claimed, err)
		}
		queued, err := m.updateScionDigestBatchStatus(claimed.ID, "queued", null.StringFrom(existing.UUID), "", null.Time{}, null.Time{}, claimed.Summary)
		if err != nil {
			return err
		}
		return m.reconcileQueuedScionDigestBatch(queued)
	}

	if !scionDigestSnapshotEmpty(claimed.Snapshot) {
		return m.sendScionSummaryBatch(ctx, cfg, mapping, issueURL, claimed)
	}

	items, err := m.getScionDigestBatchItems(claimed.ID)
	if err != nil {
		return err
	}
	valid := make([]models.ScionDigestItem, 0, len(items))
	for _, item := range items {
		if !scionCommentReplyEligible(cfg, item.Author, item.BodyText) {
			if err := m.updateScionDigestItemStatus(item.ID, "skipped", "internal_comment"); err != nil {
				return err
			}
			continue
		}
		valid = append(valid, item)
	}
	if len(valid) == 0 {
		return m.cancelScionDigestBatch(claimed, "", "")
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

	summary := ""
	if cfg.ScionDigest.SummaryMode == summaryModeAI && cfg.ScionDigest.AIProviderID > 0 {
		summary = m.summarizeScionDigest(ctx, cfg.ScionDigest.AIProviderID, cfg.ScionDigest.SummaryPrompt, digestSubject(conv), reference(conv), valid)
	}
	if summary != "" && summary != claimed.Summary {
		persisted, err := m.updateScionDigestBatchStatus(claimed.ID, "pending", claimed.MessageUUID, claimed.LastError, claimed.NextAttemptAt, claimed.ClaimedAt, summary)
		if err != nil {
			return m.retryScionDigestBatch(claimed, err)
		}
		claimed = persisted
	}
	body := m.renderScionDigest(cfg, conv, issueURL, summary, valid)
	commentIDs := make([]int64, 0, len(valid))
	for _, item := range valid {
		commentIDs = append(commentIDs, item.CommentID)
	}
	meta := redactionMeta(cfg)
	if meta == nil {
		meta = map[string]any{}
	}
	meta["source_label"] = fmt.Sprintf("Scion %s#%d 汇总回复", mapping.Repo, mapping.IssueNumber)
	meta["source_url"] = issueURL
	meta["scion_digest_batch_id"] = claimed.ID
	meta["scion_digest_comment_ids"] = commentIDs

	media := m.scionDigestMedia(valid)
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

func (m *Manager) retryScionDigestBatch(batch *models.ScionDigestBatch, cause error) error {
	m.lo.Error("error queueing Scion digest reply", "batch_id", batch.ID, "attempts", batch.Attempts, "error", cause)
	if batch.Attempts >= digestMaxAttempts {
		_, err := m.finishScionDigestBatch(batch.ID, "failed", batch.MessageUUID, cause.Error(), null.Time{}, null.Time{}, batch.Summary, "failed", "send_failed")
		return err
	}
	next := time.Now().UTC().Add(digestRetryBackoff(batch.Attempts))
	_, err := m.updateScionDigestBatchStatus(batch.ID, "pending", batch.MessageUUID, cause.Error(), null.TimeFrom(next), null.Time{}, batch.Summary)
	return err
}

func digestRetryBackoff(attempts int) time.Duration {
	switch attempts {
	case 1:
		return time.Minute
	case 2:
		return 5 * time.Minute
	case 3:
		return 15 * time.Minute
	default:
		return time.Hour
	}
}

func (m *Manager) cancelScionDigestBatch(batch *models.ScionDigestBatch, itemStatus, reason string) error {
	if itemStatus != "" {
		_, err := m.finishScionDigestBatch(batch.ID, "canceled", batch.MessageUUID, "", null.Time{}, null.Time{}, batch.Summary, itemStatus, reason)
		return err
	}
	_, err := m.updateScionDigestBatchStatus(batch.ID, "canceled", batch.MessageUUID, "", null.Time{}, null.Time{}, batch.Summary)
	return err
}

func digestLabelsMatch(configured, labels []string) bool {
	for _, want := range configured {
		want = strings.TrimSpace(want)
		if want == "" {
			continue
		}
		for _, label := range labels {
			if strings.TrimSpace(label) == want {
				return true
			}
		}
	}
	return false
}

func (m *Manager) summarizeScionDigest(ctx context.Context, providerID int, prompt, title, reference string, items []models.ScionDigestItem) string {
	return m.summarizeScionDigestTranscript(ctx, providerID, prompt, scionDigestTranscript(title, reference, items))
}

func (m *Manager) summarizeScionDigestTranscript(ctx context.Context, providerID int, prompt, transcript string) string {
	summarizer, ok := m.ai.(DigestSummarizer)
	if !ok {
		m.lo.Warn("AI digest summary requested but no summarizer is configured, falling back to the template")
		return ""
	}
	if transcript == "" {
		return ""
	}
	summaryCtx, cancel := context.WithTimeout(ctx, digestSummaryTimeout)
	defer cancel()
	summary, err := summarizer.SummarizeForDigest(summaryCtx, providerID, prompt, transcript)
	if err != nil {
		m.lo.Warn("AI digest summary failed, falling back to the template", "error", err)
		return ""
	}
	summary = strings.TrimSpace(summary)
	if summary == "" {
		m.lo.Warn("AI digest summary was empty, falling back to the template")
	}
	return summary
}

func scionDigestTranscript(title, reference string, items []models.ScionDigestItem) string {
	comments := make([]scionSummaryComment, 0, len(items))
	for _, item := range items {
		comments = append(comments, scionSummaryComment{
			Author:   strings.TrimSpace(item.Author),
			BodyText: strings.TrimSpace(item.BodyText),
		})
	}
	return scionSummaryTranscript(title, reference, comments)
}

func truncateDigestTranscript(lines []string) string {
	parts := make([]string, 0, len(lines))
	total := 0
	for _, line := range lines {
		if total >= digestTranscriptTotalLimit {
			break
		}
		lineRunes := len([]rune(line))
		if total+lineRunes > digestTranscriptTotalLimit {
			line = truncateDigestRunes(line, digestTranscriptTotalLimit-total)
		}
		parts = append(parts, line)
		total += len([]rune(line)) + 2
	}
	return strings.Join(parts, "\n\n")
}

func truncateDigestRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}

func (m *Manager) renderScionDigest(cfg Config, conv cmodels.Conversation, issueURL, summary string, items []models.ScionDigestItem) string {
	title := digestSubject(conv)
	data := scionDigestTemplateData{
		Brand:           issueBrand(cfg.BrandName),
		Reference:       reference(conv),
		Subject:         title,
		CustomerName:    digestCustomerName(conv),
		IssueURL:        issueURL,
		CommentCount:    len(items),
		IssueTitle:      title,
		FallbackSummary: scionDigestFallback(items, conv),
		IsIssueSummary:  cfg.ScionDigest.SummaryMode == summaryModeAI,
		Comments:        make([]scionDigestTemplateComment, 0, len(items)),
	}
	if summary != "" {
		data.HasSummary = true
		escaped := html.EscapeString(strings.ReplaceAll(summary, "\r\n", "\n"))
		data.Summary = template.HTML(strings.ReplaceAll(escaped, "\n", "<br/>"))
	}
	for _, item := range items {
		data.Comments = append(data.Comments, scionDigestTemplateComment{
			Author: item.Author,
			Time:   item.CommentCreatedAt.Local().Format("2006-01-02 15:04"),
			Body:   template.HTML(item.BodyHTML),
		})
	}
	return m.renderScionDigestTemplate(cfg, data)
}

func (m *Manager) renderScionDigestTemplate(cfg Config, data scionDigestTemplateData) string {
	fallback := defaultScionDigestTemplate
	if data.IsIssueSummary && cfg.ScionDigest.SummaryMode == summaryModeAI {
		fallback = defaultScionAISummaryTemplate
	}
	source := cfg.ScionDigest.Template
	if strings.TrimSpace(source) == "" {
		source = fallback
	}
	rendered, err := executeScionDigestTemplate(source, data)
	if err != nil {
		m.lo.Warn("custom Scion digest template failed, falling back to the default", "error", err)
		rendered, err = executeScionDigestTemplate(fallback, data)
		if err != nil {
			m.lo.Error("error rendering the default Scion digest template", "error", err)
			return ""
		}
	}
	return rendered
}

func executeScionDigestTemplate(source string, data scionDigestTemplateData) (string, error) {
	tmpl, err := template.New("scion-digest").Parse(source)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func (m *Manager) scionDigestMedia(items []models.ScionDigestItem) []mmodels.Media {
	seen := map[string]bool{}
	media := []mmodels.Media{}
	for _, item := range items {
		if len(item.Media) == 0 {
			continue
		}
		var itemMedia []mmodels.Media
		if err := json.Unmarshal(item.Media, &itemMedia); err != nil {
			m.lo.Warn("skipping unreadable Scion digest media", "item_id", item.ID, "error", err)
			continue
		}
		for _, md := range itemMedia {
			if md.UUID == "" || seen[md.UUID] {
				continue
			}
			seen[md.UUID] = true
			media = append(media, md)
		}
	}
	return media
}

func digestSubject(conv cmodels.Conversation) string {
	subject := strings.TrimSpace(conv.Subject.String)
	if subject == "" {
		return digestEmptySubject
	}
	return subject
}

func scionAISummaryFallback(texts ...string) string {
	for _, text := range texts {
		text = strings.TrimSuffix(strings.TrimSpace(text), summaryTruncatedSuffix)
		if strings.ContainsFunc(text, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
			return defaultScionAISummaryFallbackZH
		}
	}
	return defaultScionAISummaryFallbackEN
}

func scionDigestFallback(items []models.ScionDigestItem, conv cmodels.Conversation) string {
	texts := make([]string, 0, len(items)+1)
	for _, item := range items {
		texts = append(texts, item.BodyText)
	}
	texts = append(texts, conv.Subject.String)
	return scionAISummaryFallback(texts...)
}

func scionSummaryFallback(snapshot scionSummarySnapshot, conv cmodels.Conversation) string {
	texts := make([]string, 0, len(snapshot.Comments)+4)
	for _, comment := range snapshot.Comments {
		if !comment.TicketAppended {
			texts = append(texts, comment.BodyText)
		}
	}
	texts = append(texts, snapshot.IssueBody)
	if snapshot.IssueTitle != digestEmptySubject {
		texts = append(texts, snapshot.IssueTitle)
	}
	texts = append(texts, conv.Subject.String)
	return scionAISummaryFallback(texts...)
}

func digestCustomerName(conv cmodels.Conversation) string {
	if name := strings.TrimSpace(conv.Contact.FullName()); name != "" {
		return name
	}
	if conv.Contact.Email.Valid {
		if email := strings.TrimSpace(conv.Contact.Email.String); email != "" {
			return email
		}
	}
	return "客户"
}
