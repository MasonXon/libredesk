package integration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/integration/models"
	"github.com/jmoiron/sqlx"
	"github.com/volatiletech/null/v9"
	"github.com/zerodha/logf"
)

func newScionSummaryFixture(t *testing.T, name, email string) (*Manager, *sqlx.DB, string, *scionDigestConversationStore) {
	t.Helper()
	m, db, conversationUUID := newStoreFixture(t, name)
	store := &scionDigestConversationStore{
		fakeWebhookConversationStore: fakeWebhookConversationStore{
			uuid:         conversationUUID,
			contactEmail: email,
		},
	}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	return m, db, conversationUUID, store
}

type scionSummarySyncStore struct {
	*scionDigestConversationStore
	outbound []cmodels.Message
}

func (s *scionSummarySyncStore) GetConversationMessages(_ string, _, _ int, _ *bool, _ []string) ([]cmodels.Message, int, error) {
	return s.outbound, len(s.outbound), nil
}

func prepareScionSummaryMessage(t *testing.T, db *sqlx.DB, store *scionDigestConversationStore, conversationUUID, messageUUID string) {
	t.Helper()
	store.nextMessageUUID = messageUUID
	insertDigestMessage(t, db, conversationUUID, messageUUID, cmodels.MessageStatusPending, map[string]any{})
}

func setDigestMessageStatus(t *testing.T, db *sqlx.DB, messageUUID, status string) {
	t.Helper()
	if _, err := db.Exec(`UPDATE conversation_messages SET status = $2 WHERE uuid = $1`, messageUUID, status); err != nil {
		t.Fatal(err)
	}
}

func reloadScionMapping(t *testing.T, m *Manager, mapping models.ScionIssue) models.ScionIssue {
	t.Helper()
	refreshed, err := m.findScionIssue(mapping.Repo, mapping.IssueNumber)
	if err != nil || refreshed == nil {
		t.Fatalf("reloading mapping: mapping=%+v err=%v", refreshed, err)
	}
	return *refreshed
}

func latestScionSummaryBatch(t *testing.T, db *sqlx.DB, mappingID int64) models.ScionDigestBatch {
	t.Helper()
	var batch models.ScionDigestBatch
	if err := db.Get(&batch, `SELECT id, created_at, updated_at, integration_id, mapping_id, conversation_uuid, rule_id, repo, issue_number, trigger_reason, status, idempotency_key, message_uuid, comment_count, first_comment_at, last_comment_at, attempts, next_attempt_at, claimed_at, last_error, summary, snapshot
		FROM integration_scion_digest_batches WHERE mapping_id = $1 ORDER BY id DESC LIMIT 1`, mappingID); err != nil {
		t.Fatal(err)
	}
	return batch
}

func scionMappingKeys(t *testing.T, db *sqlx.DB, mappingID int64) (closeKey, reopenKey, labelKey string) {
	t.Helper()
	if err := db.QueryRow(`SELECT close_summary_key, reopen_summary_key, label_summary_key FROM integration_scion_issues WHERE id = $1`, mappingID).Scan(&closeKey, &reopenKey, &labelKey); err != nil {
		t.Fatal(err)
	}
	return closeKey, reopenKey, labelKey
}

func scionDigestItemStatusCounts(t *testing.T, db *sqlx.DB, mappingID int64) map[string]int {
	t.Helper()
	var rows []struct {
		Status string `db:"status"`
		Count  int    `db:"count"`
	}
	if err := db.Select(&rows, `SELECT status, COUNT(*) AS count FROM integration_scion_digest_items WHERE mapping_id = $1 GROUP BY status`, mappingID); err != nil {
		t.Fatal(err)
	}
	counts := make(map[string]int, len(rows))
	for _, row := range rows {
		counts[row.Status] = row.Count
	}
	return counts
}

func TestScionSummaryCleaning(t *testing.T) {
	conv := cmodels.Conversation{
		UUID:            "11111111-1111-4111-8111-111111111111",
		Subject:         null.StringFrom("会话标题"),
		ReferenceNumber: "ABC123",
	}
	cfg := digestTestConfig()
	cfg.BrandName = "CSGHub"
	issue := scionIssue{
		Title: issueTitle("CSGHub", conv, "无法登录"),
		Body: conversationMarker("CSGHub", conv.UUID) + "\n\n问题正文\n\n---\n\n" +
			"CSGHub 工单：" + reference(conv) + "（无法登录）\n" +
			"工单链接：https://support.example.com/inboxes/all/conversation/" + conv.UUID + "\n" +
			"说明：请通过工单系统回复客户。",
	}
	if got := cleanScionIssueTitle(issue, cfg, conv); got != "无法登录" {
		t.Fatalf("cleanScionIssueTitle() = %q, want 无法登录", got)
	}
	issue.Title = issueTitle("CSGHub", conv, "")
	if got := cleanScionIssueTitle(issue, cfg, conv); got != "会话标题" {
		t.Fatalf("cleanScionIssueTitle() fallback = %q, want 会话标题", got)
	}
	if got := cleanScionIssueBody(issue.Body, "CSGHub"); got != "问题正文" {
		t.Fatalf("cleanScionIssueBody() = %q, want 问题正文", got)
	}
	body := autoMarkerFor("CSGHub") + "\n保留内容\n<!-- 纯注释 -->\n" + autoMarker
	if got := cleanScionIssueBody(body, "CSGHub"); got != "保留内容" {
		t.Fatalf("cleanScionIssueBody() markers = %q, want 保留内容", got)
	}
}

func TestScionSummaryRedactsTitleAndLimitsContent(t *testing.T) {
	t.Run("redacts title", func(t *testing.T) {
		m := &Manager{}
		cfg := Config{RedactionEnabled: true}
		conv := cmodels.Conversation{Subject: null.StringFrom("主题")}
		snapshot := m.buildScionSummary(context.Background(), cfg, conv, scionIssue{Title: "联系 alice@example.com", Body: "正文"}, nil, nil)
		if strings.Contains(snapshot.IssueTitle, "alice@example.com") || !strings.Contains(snapshot.IssueTitle, redactedEmail) {
			t.Fatalf("title was not redacted: %q", snapshot.IssueTitle)
		}
	})

	t.Run("limits comments and body", func(t *testing.T) {
		m := &Manager{}
		cfg := digestTestConfig()
		conv := cmodels.Conversation{Subject: null.StringFrom("主题")}
		issue := scionIssue{Title: "标题", Body: strings.Repeat("b", summaryIssueBodyRuneLimit+20)}
		comments := make([]scionComment, summaryCommentLimit+5)
		for i := range comments {
			comments[i] = scionComment{ID: int64(i + 1), Author: "alice", Body: "评论"}
		}
		snapshot := m.buildScionSummary(context.Background(), cfg, conv, issue, comments, nil)
		if len(snapshot.Comments) != summaryCommentLimit || snapshot.OmittedComments != 5 {
			t.Fatalf("comments=%d omitted=%d, want %d/%d", len(snapshot.Comments), snapshot.OmittedComments, summaryCommentLimit, 5)
		}
		if snapshot.Comments[0].ID != 6 {
			t.Fatalf("first kept comment = %d, want 6", snapshot.Comments[0].ID)
		}
		if !strings.HasSuffix(snapshot.IssueBody, summaryTruncatedSuffix) {
			t.Fatalf("issue body was not marked truncated")
		}
	})

	t.Run("truncates long comment", func(t *testing.T) {
		m := &Manager{}
		cfg := digestTestConfig()
		conv := cmodels.Conversation{Subject: null.StringFrom("主题")}
		comments := []scionComment{{ID: 1, Author: "alice", Body: strings.Repeat("x", summaryCommentRuneLimit+20)}}
		snapshot := m.buildScionSummary(context.Background(), cfg, conv, scionIssue{Title: "标题"}, comments, nil)
		if !strings.HasSuffix(snapshot.Comments[0].BodyText, summaryTruncatedSuffix) {
			t.Fatalf("comment was not marked truncated: %q", snapshot.Comments[0].BodyText)
		}
	})
}

func TestScionSummaryKeepsNonTicketCommentsBeforeLimiting(t *testing.T) {
	m := &Manager{}
	cfg := digestTestConfig()
	cfg.BrandName = "CSGHub"
	conv := cmodels.Conversation{Subject: null.StringFrom("主题")}
	issue := scionIssue{Title: "标题"}
	comments := make([]scionComment, 0, summaryCommentLimit+2)
	comments = append(comments, scionComment{ID: 1, Author: "alice", Body: "非工单评论"})
	for i := 0; i < summaryCommentLimit+1; i++ {
		comments = append(comments, scionComment{
			ID:     int64(i + 2),
			Author: "agent",
			Body:   autoMarkerFor("CSGHub") + "\n客服自动回复",
		})
	}
	snapshot := m.buildScionSummary(context.Background(), cfg, conv, issue, comments, nil)
	if !strings.Contains(snapshot.Transcript, "alice: 非工单评论") {
		t.Fatalf("transcript dropped the early non-ticket comment: %q", snapshot.Transcript)
	}
	if strings.Contains(snapshot.Transcript, "客服自动回复") {
		t.Fatalf("transcript included ticket-appended comments: %q", snapshot.Transcript)
	}
	if len(snapshot.Comments) != summaryCommentLimit {
		t.Fatalf("snapshot comments = %d, want %d", len(snapshot.Comments), summaryCommentLimit)
	}
}

func TestScionSummaryKeepsNonTicketCommentsWithinRuneBudget(t *testing.T) {
	m := &Manager{}
	cfg := digestTestConfig()
	cfg.BrandName = "CSGHub"
	conv := cmodels.Conversation{Subject: null.StringFrom("主题")}
	issue := scionIssue{Title: "标题"}
	comments := []scionComment{{ID: 1, Author: "alice", Body: "非工单评论"}}
	body := autoMarkerFor("CSGHub") + "\n" + strings.Repeat("回", summaryCommentRuneLimit)
	for i := 0; i < summaryTotalRuneLimit/summaryCommentRuneLimit+2; i++ {
		comments = append(comments, scionComment{ID: int64(i + 2), Author: "agent", Body: body})
	}
	snapshot := m.buildScionSummary(context.Background(), cfg, conv, issue, comments, nil)
	if !strings.Contains(snapshot.Transcript, "alice: 非工单评论") {
		t.Fatalf("transcript dropped the early non-ticket comment under the rune budget: %q", snapshot.Transcript)
	}
	if strings.Contains(snapshot.Transcript, "回回") {
		t.Fatalf("transcript included ticket-appended comments: %q", snapshot.Transcript)
	}
}

func TestNormalizeScionSummaryCommentsMarksTicketAppended(t *testing.T) {
	m := &Manager{}
	cfg := digestTestConfig()
	cfg.BrandName = "CSGHub"
	now := time.Now().UTC()
	comments := []scionComment{
		{ID: 1, Author: "agent", Body: autoMarkerFor("CSGHub") + "\n客服回复", CreatedAtMs: now.UnixMilli()},
		{ID: 2, Author: "customer", Body: autoMarkerFor("CSGHub") + "客户回复（张三）：客户回复", CreatedAtMs: now.UnixMilli()},
		{ID: 3, Author: "bot", Body: autoMarkerFor("CSGHub") + "SLA 提醒：即将超时", CreatedAtMs: now.UnixMilli()},
		{ID: 4, Author: "李四", Body: "普通评论", CreatedAtMs: now.UnixMilli()},
	}
	normalized := m.normalizeScionSummaryComments(context.Background(), cfg, comments, nil)
	if len(normalized) != 3 {
		t.Fatalf("normalized=%d, want 3", len(normalized))
	}
	for _, comment := range normalized {
		wantAppended := comment.ID == 1 || comment.ID == 2
		if comment.TicketAppended != wantAppended {
			t.Fatalf("comment %d TicketAppended = %v, want %v", comment.ID, comment.TicketAppended, wantAppended)
		}
	}
	if normalized[0].Author != summaryAgentAuthor || normalized[1].Author != "张三" || normalized[2].Author != "李四" {
		t.Fatalf("authors = %q, %q, %q", normalized[0].Author, normalized[1].Author, normalized[2].Author)
	}
}

func TestScionSummaryTemplateRendering(t *testing.T) {
	lo := logf.New(logf.Opts{Writer: io.Discard})
	m := &Manager{lo: &lo}
	conv := cmodels.Conversation{
		UUID:            "conversation-uuid",
		ReferenceNumber: "ABC123",
		Subject:         null.StringFrom("无法登录"),
		Contact: cmodels.ConversationContact{
			FirstName: "Alice",
			Email:     null.StringFrom("alice@example.com"),
		},
	}
	cfg := digestTestConfig()
	cfg.BrandName = "CSGHub"
	snapshot := scionSummarySnapshot{
		IssueTitle: "问题标题",
		IssueBody:  "问题正文",
		Comments: []scionSummaryComment{
			{Author: "客服", BodyText: "客服回复", BodyHTML: scionSummaryHTML("客服回复")},
			{Author: "张三", BodyText: "客户回复", BodyHTML: scionSummaryHTML("客户回复")},
		},
	}

	body := m.renderScionSummary(cfg, conv, "https://scion.test/team/project/issues/7", "", snapshot)
	for _, want := range []string{"Alice", "问题标题", "ABC123", "问题正文", "客服回复", "张三", "客户回复", "共 2 条评论", "CSGHub"} {
		if !strings.Contains(body, want) {
			t.Fatalf("whole-issue template missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "进展汇总") {
		t.Fatalf("whole-issue template rendered the legacy copy:\n%s", body)
	}

	body = m.renderScionSummary(cfg, conv, "https://scion.test/team/project/issues/7", "整单摘要\n第二行", snapshot)
	if !strings.Contains(body, "<strong>摘要</strong>") || !strings.Contains(body, "整单摘要<br/>第二行") {
		t.Fatalf("whole-issue template missing the AI summary:\n%s", body)
	}

	cfg.ScionDigest.Template = `{{.IssueTitle}}|{{.IssueBody}}|{{.Summary}}|{{range .Comments}}{{.Author}}:{{.Body}}{{end}}`
	body = m.renderScionSummary(cfg, conv, "https://scion.test/team/project/issues/7", "摘要", snapshot)
	if !strings.Contains(body, "问题标题|问题正文|摘要|客服:客服回复张三:客户回复") {
		t.Fatalf("custom whole-issue template rendered unexpectedly:\n%s", body)
	}

	cfg.ScionDigest.Template = "{{.IssueTitle"
	body = m.renderScionSummary(cfg, conv, "https://scion.test/team/project/issues/7", "", snapshot)
	if !strings.Contains(body, "问题标题") || !strings.Contains(body, "问题正文") || !strings.Contains(body, "客服回复") {
		t.Fatalf("invalid custom template did not fall back to the whole-issue default:\n%s", body)
	}

	cfg.ScionDigest.SummaryMode = summaryModeAI
	cfg.ScionDigest.Template = ""
	body = m.renderScionSummary(cfg, conv, "https://scion.test/team/project/issues/7", "AI 摘要", snapshot)
	for _, want := range []string{"工单标题：问题标题", "工单号：ABC123", "AI 摘要"} {
		if !strings.Contains(body, want) {
			t.Fatalf("AI summary template missing %q:\n%s", want, body)
		}
	}
	for _, unwanted := range []string{"Alice", "无法登录", "问题正文", "客服回复", "张三", "客户回复", "共 2 条评论", "CSGHub"} {
		if strings.Contains(body, unwanted) {
			t.Fatalf("AI summary template exposed %q:\n%s", unwanted, body)
		}
	}

	body = m.renderScionSummary(cfg, conv, "https://scion.test/team/project/issues/7", "", snapshot)
	for _, want := range []string{"工单标题：问题标题", "工单号：ABC123", defaultScionAISummaryFallbackZH} {
		if !strings.Contains(body, want) {
			t.Fatalf("AI summary fallback template missing %q:\n%s", want, body)
		}
	}
	for _, unwanted := range []string{"Alice", "无法登录", "问题正文", "客服回复", "张三", "客户回复", "共 2 条评论", "CSGHub"} {
		if strings.Contains(body, unwanted) {
			t.Fatalf("AI summary fallback template exposed %q:\n%s", unwanted, body)
		}
	}

	cfg.ScionDigest.Template = `{{.IssueTitle}}|{{.Reference}}|{{.Summary}}|{{.IssueBody}}|{{range .Comments}}{{.Author}}:{{.Body}}{{end}}`
	body = m.renderScionSummary(cfg, conv, "https://scion.test/team/project/issues/7", "AI 摘要", snapshot)
	if !strings.Contains(body, "问题标题|ABC123|AI 摘要|问题正文|客服:客服回复张三:客户回复") {
		t.Fatalf("custom AI template rendered unexpectedly:\n%s", body)
	}

	cfg.ScionDigest.Template = "{{.IssueTitle"
	body = m.renderScionSummary(cfg, conv, "https://scion.test/team/project/issues/7", "AI 摘要", snapshot)
	for _, want := range []string{"工单标题：问题标题", "工单号：ABC123", "AI 摘要"} {
		if !strings.Contains(body, want) {
			t.Fatalf("invalid custom AI template did not fall back to the AI default:\n%s", body)
		}
	}
	for _, unwanted := range []string{"Alice", "问题正文", "客服回复", "张三"} {
		if strings.Contains(body, unwanted) {
			t.Fatalf("invalid custom AI template fell back to the whole-issue template with %q:\n%s", unwanted, body)
		}
	}
}

func TestHandleScionDigestCloseSummaryWithoutPending(t *testing.T) {
	m, db, conversationUUID, store := newScionSummaryFixture(t, "scion_summary_close_no_pending", "customer@example.com")
	const (
		firstMessageUUID  = "a1000000-0000-4000-8000-000000000001"
		secondMessageUUID = "a1000000-0000-4000-8000-000000000002"
	)
	prepareScionSummaryMessage(t, db, store, conversationUUID, firstMessageUUID)

	mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
	cfg := digestTestConfig()
	cfg.BrandName = "CSGHub"
	cfg.ScionDigest.FlushOnClose = true
	cfg.ScionSyncComments = false

	conv := cmodels.Conversation{UUID: conversationUUID, Subject: null.StringFrom("无法登录")}
	now := time.Now().UTC()
	issue := scionIssue{
		Number:      7,
		State:       "closed",
		Title:       issueTitle("CSGHub", conv, "无法登录"),
		Body:        conversationMarker("CSGHub", conversationUUID) + "\n\n问题正文内容\n\n---\n\nCSGHub 工单：" + reference(conv) + "（无法登录）\n工单链接：https://support.example.com/inboxes/all/conversation/" + conversationUUID + "\n说明：请通过工单系统回复客户。",
		CreatedAtMs: now.Add(-2 * time.Hour).UnixMilli(),
		ClosedAtMs:  now.UnixMilli(),
	}
	comments := []scionComment{
		{ID: 1, Author: "agent", Body: autoMarkerFor("CSGHub") + "\n已为您处理", CreatedAtMs: now.Add(-90 * time.Minute).UnixMilli()},
		{ID: 2, Author: "customer", Body: autoMarkerFor("CSGHub") + "客户回复（张三）：问题已解决", CreatedAtMs: now.Add(-80 * time.Minute).UnixMilli()},
		{ID: 3, Author: "bot", Body: autoMarkerFor("CSGHub") + "SLA 提醒：即将超时", CreatedAtMs: now.Add(-70 * time.Minute).UnixMilli()},
		{ID: 4, Author: "bot", Body: "   ", CreatedAtMs: now.Add(-60 * time.Minute).UnixMilli()},
		{ID: 5, Author: "bot", Body: autoMarkerFor("CSGHub"), CreatedAtMs: now.Add(-50 * time.Minute).UnixMilli()},
		{ID: 6, Author: "李四", Body: "普通评论", CreatedAtMs: now.Add(-40 * time.Minute).UnixMilli()},
	}
	sc := scionSummaryTestClient(issue, comments)

	if err := m.handleScionDigest(context.Background(), cfg, sc, mapping, issue, true); err != nil {
		t.Fatalf("handleScionDigest: %v", err)
	}
	if len(store.replies) != 1 {
		t.Fatalf("replies = %d, want 1", len(store.replies))
	}
	reply := store.replies[0]
	if len(reply.to) != 1 || reply.to[0] != "customer@example.com" {
		t.Fatalf("reply to = %v", reply.to)
	}
	for _, want := range []string{"无法登录", "问题正文内容", "已为您处理", "张三", "问题已解决", "李四", "普通评论", "共 3 条评论"} {
		if !strings.Contains(reply.content, want) {
			t.Fatalf("close summary missing %q:\n%s", want, reply.content)
		}
	}
	for _, unwanted := range []string{autoMarkerFor("CSGHub"), "SLA 提醒", "工单链接", "说明：", "<!--"} {
		if strings.Contains(reply.content, unwanted) {
			t.Fatalf("close summary exposed %q:\n%s", unwanted, reply.content)
		}
	}
	if reply.meta["source_label"] != "Scion team/project#7 关闭总结" {
		t.Fatalf("source_label = %v", reply.meta["source_label"])
	}
	if reply.meta["scion_summary_trigger"] != "close" {
		t.Fatalf("scion_summary_trigger = %v", reply.meta["scion_summary_trigger"])
	}
	if ids, ok := reply.meta["scion_digest_comment_ids"].([]int64); !ok || len(ids) != 3 || ids[0] != 1 || ids[1] != 2 || ids[2] != 6 {
		t.Fatalf("scion_digest_comment_ids = %#v", reply.meta["scion_digest_comment_ids"])
	}

	batch := latestScionSummaryBatch(t, db, mapping.ID)
	if batch.TriggerReason != "close" || batch.Status != "queued" || batch.CommentCount != 3 {
		t.Fatalf("batch = %+v", batch)
	}
	var snapshot scionSummarySnapshot
	if err := json.Unmarshal(batch.Snapshot, &snapshot); err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if snapshot.Version != scionSummarySnapshotVersion || snapshot.IssueTitle != "无法登录" || snapshot.IssueBody != "问题正文内容" || len(snapshot.Comments) != 3 {
		t.Fatalf("snapshot = %+v", snapshot)
	}
	closeKey, _, _ := scionMappingKeys(t, db, mapping.ID)
	if closeKey != "handled" {
		t.Fatalf("close_summary_key = %q, want handled", closeKey)
	}

	setDigestMessageStatus(t, db, firstMessageUUID, cmodels.MessageStatusSent)
	reloaded := reloadScionMapping(t, m, mapping)
	if err := m.handleScionDigest(context.Background(), cfg, sc, reloaded, issue, true); err != nil {
		t.Fatalf("second handleScionDigest: %v", err)
	}
	if len(store.replies) != 1 {
		t.Fatalf("replies after reconcile = %d, want 1", len(store.replies))
	}

	// Reopen clears the close marker so a later close sends one more summary.
	if err := m.updateScionCursor(mapping.ID, 0, 0, 0, "closed"); err != nil {
		t.Fatal(err)
	}
	if err := m.updateScionCursor(mapping.ID, 0, 0, 0, "open"); err != nil {
		t.Fatal(err)
	}
	prepareScionSummaryMessage(t, db, store, conversationUUID, secondMessageUUID)
	reloaded = reloadScionMapping(t, m, mapping)
	if err := m.handleScionDigest(context.Background(), cfg, sc, reloaded, issue, true); err != nil {
		t.Fatalf("handleScionDigest after reopen: %v", err)
	}
	if len(store.replies) != 2 {
		t.Fatalf("replies after reopen and close = %d, want 2", len(store.replies))
	}
	closeKey, _, _ = scionMappingKeys(t, db, mapping.ID)
	if closeKey != "handled" {
		t.Fatalf("close_summary_key after second close = %q, want handled", closeKey)
	}
}

func TestHandleScionDigestReopenSummary(t *testing.T) {
	m, db, conversationUUID, store := newScionSummaryFixture(t, "scion_summary_reopen", "customer@example.com")
	const (
		firstMessageUUID  = "a2000000-0000-4000-8000-000000000001"
		secondMessageUUID = "a2000000-0000-4000-8000-000000000002"
	)
	prepareScionSummaryMessage(t, db, store, conversationUUID, firstMessageUUID)

	mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "closed")
	cfg := digestTestConfig()
	cfg.BrandName = "CSGHub"
	cfg.ScionDigest.FlushOnReopen = true
	cfg.ScionSyncComments = false

	now := time.Now().UTC()
	issue := scionIssue{
		Number:      7,
		State:       "open",
		Title:       "重新打开的问题",
		Body:        "问题正文",
		CreatedAtMs: now.Add(-2 * time.Hour).UnixMilli(),
	}
	comments := []scionComment{
		{ID: 1, Author: "alice", Body: "第一条评论", CreatedAtMs: now.Add(-90 * time.Minute).UnixMilli()},
		{ID: 2, Author: "bob", Body: "第二条评论", CreatedAtMs: now.Add(-30 * time.Minute).UnixMilli()},
	}
	sc := scionSummaryTestClient(issue, comments)

	m.convo = &failingGetConversationStore{
		scionDigestConversationStore: store,
		err:                          errors.New("temporary db error"),
		failOnCall:                   1,
	}
	if err := m.handleScionDigest(context.Background(), cfg, sc, mapping, issue, true); err == nil {
		t.Fatal("reopen summary succeeded despite the conversation lookup failure")
	}
	if len(store.replies) != 0 {
		t.Fatalf("replies after failure = %d, want 0", len(store.replies))
	}
	_, reopenKey, _ := scionMappingKeys(t, db, mapping.ID)
	if reopenKey != "" {
		t.Fatalf("reopen_summary_key after failure = %q, want empty", reopenKey)
	}

	m.convo = store
	if err := m.handleScionDigest(context.Background(), cfg, sc, mapping, issue, true); err != nil {
		t.Fatalf("retry handleScionDigest: %v", err)
	}
	if len(store.replies) != 1 {
		t.Fatalf("replies after retry = %d, want 1", len(store.replies))
	}
	reply := store.replies[0]
	for _, want := range []string{"重新打开的问题", "问题正文", "第一条评论", "第二条评论", "共 2 条评论"} {
		if !strings.Contains(reply.content, want) {
			t.Fatalf("reopen summary missing %q:\n%s", want, reply.content)
		}
	}
	if reply.meta["scion_summary_trigger"] != "state_change" || !strings.Contains(reply.meta["source_label"].(string), "汇总回复") {
		t.Fatalf("reopen meta = %+v", reply.meta)
	}
	_, reopenKey, _ = scionMappingKeys(t, db, mapping.ID)
	if reopenKey != "handled" {
		t.Fatalf("reopen_summary_key = %q, want handled", reopenKey)
	}

	// Advancing the cursor to open must not resend the same reopen summary.
	if err := m.updateScionCursor(mapping.ID, 0, 0, 0, "open"); err != nil {
		t.Fatal(err)
	}
	setDigestMessageStatus(t, db, firstMessageUUID, cmodels.MessageStatusSent)
	reloaded := reloadScionMapping(t, m, mapping)
	if err := m.handleScionDigest(context.Background(), cfg, sc, reloaded, issue, true); err != nil {
		t.Fatalf("second handleScionDigest: %v", err)
	}
	if len(store.replies) != 1 {
		t.Fatalf("replies after reconcile = %d, want 1", len(store.replies))
	}

	// Closing clears the reopen marker, so the next reopen sends another summary.
	if err := m.updateScionCursor(mapping.ID, 0, 0, 0, "closed"); err != nil {
		t.Fatal(err)
	}
	prepareScionSummaryMessage(t, db, store, conversationUUID, secondMessageUUID)
	reloaded = reloadScionMapping(t, m, mapping)
	if err := m.handleScionDigest(context.Background(), cfg, sc, reloaded, issue, true); err != nil {
		t.Fatalf("handleScionDigest after second reopen: %v", err)
	}
	if len(store.replies) != 2 {
		t.Fatalf("replies after second reopen = %d, want 2", len(store.replies))
	}
}

func TestHandleScionDigestLabelSummary(t *testing.T) {
	m, db, conversationUUID, store := newScionSummaryFixture(t, "scion_summary_label", "customer@example.com")
	const (
		firstMessageUUID  = "a3000000-0000-4000-8000-000000000001"
		secondMessageUUID = "a3000000-0000-4000-8000-000000000002"
	)
	prepareScionSummaryMessage(t, db, store, conversationUUID, firstMessageUUID)

	mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
	cfg := digestTestConfig()
	cfg.BrandName = "CSGHub"
	cfg.ScionDigest.FlushLabels = []string{"priority", "bug"}

	now := time.Now().UTC()
	issue := scionIssue{
		Number:      7,
		State:       "open",
		Title:       "标签问题",
		Body:        "标签正文",
		Labels:      []string{"bug", "priority"},
		CreatedAtMs: now.Add(-time.Hour).UnixMilli(),
	}
	comments := []scionComment{{ID: 1, Author: "alice", Body: "标签评论", CreatedAtMs: now.UnixMilli()}}
	sc := scionSummaryTestClient(issue, comments)

	if err := m.handleScionDigest(context.Background(), cfg, sc, mapping, issue, true); err != nil {
		t.Fatalf("handleScionDigest: %v", err)
	}
	if len(store.replies) != 1 {
		t.Fatalf("replies = %d, want 1", len(store.replies))
	}
	batch := latestScionSummaryBatch(t, db, mapping.ID)
	if batch.TriggerReason != "label" {
		t.Fatalf("trigger_reason = %q, want label", batch.TriggerReason)
	}
	_, _, labelKey := scionMappingKeys(t, db, mapping.ID)
	if labelKey != "bug\x1fpriority" {
		t.Fatalf("label_summary_key = %q, want sorted signature", labelKey)
	}

	// Same label set does not send again.
	setDigestMessageStatus(t, db, firstMessageUUID, cmodels.MessageStatusSent)
	reloaded := reloadScionMapping(t, m, mapping)
	if err := m.handleScionDigest(context.Background(), cfg, sc, reloaded, issue, true); err != nil {
		t.Fatalf("second handleScionDigest: %v", err)
	}
	if len(store.replies) != 1 {
		t.Fatalf("replies after same labels = %d, want 1", len(store.replies))
	}

	// Removing the matching labels clears the signature.
	issue.Labels = []string{}
	if err := m.handleScionDigest(context.Background(), cfg, sc, reloaded, issue, true); err != nil {
		t.Fatalf("handleScionDigest after label removal: %v", err)
	}
	if len(store.replies) != 1 {
		t.Fatalf("replies after label removal = %d, want 1", len(store.replies))
	}
	_, _, labelKey = scionMappingKeys(t, db, mapping.ID)
	if labelKey != "" {
		t.Fatalf("label_summary_key after removal = %q, want empty", labelKey)
	}

	// Re-adding the labels sends a new summary.
	issue.Labels = []string{"bug", "priority"}
	prepareScionSummaryMessage(t, db, store, conversationUUID, secondMessageUUID)
	reloaded = reloadScionMapping(t, m, mapping)
	if err := m.handleScionDigest(context.Background(), cfg, sc, reloaded, issue, true); err != nil {
		t.Fatalf("handleScionDigest after label re-add: %v", err)
	}
	if len(store.replies) != 2 {
		t.Fatalf("replies after label re-add = %d, want 2", len(store.replies))
	}
	_, _, labelKey = scionMappingKeys(t, db, mapping.ID)
	if labelKey != "bug\x1fpriority" {
		t.Fatalf("label_summary_key after re-add = %q, want sorted signature", labelKey)
	}
}

func TestHandleScionDigestLabelSummaryLegacyBaseline(t *testing.T) {
	m, db, conversationUUID, store := newScionSummaryFixture(t, "scion_summary_label_legacy", "customer@example.com")
	const messageUUID = "a3100000-0000-4000-8000-000000000001"

	mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
	if _, err := db.Exec(`UPDATE integration_scion_issues SET label_summary_key = 'legacy' WHERE id = $1`, mapping.ID); err != nil {
		t.Fatal(err)
	}
	mapping = reloadScionMapping(t, m, mapping)

	cfg := digestTestConfig()
	cfg.BrandName = "CSGHub"
	cfg.ScionDigest.FlushLabels = []string{"bug", "priority"}
	now := time.Now().UTC()
	issue := scionIssue{
		Number:      7,
		State:       "open",
		Title:       "Legacy label",
		Body:        "Body",
		Labels:      []string{"bug"},
		CreatedAtMs: now.Add(-time.Hour).UnixMilli(),
	}
	sc := scionSummaryTestClient(issue, nil)

	if err := m.handleScionDigest(context.Background(), cfg, sc, mapping, issue, true); err != nil {
		t.Fatalf("legacy baseline handleScionDigest: %v", err)
	}
	if len(store.replies) != 0 {
		t.Fatalf("legacy baseline sent %d replies, want 0", len(store.replies))
	}
	_, _, labelKey := scionMappingKeys(t, db, mapping.ID)
	if labelKey != "bug" {
		t.Fatalf("legacy baseline label_summary_key = %q, want bug", labelKey)
	}

	reloaded := reloadScionMapping(t, m, mapping)
	if err := m.handleScionDigest(context.Background(), cfg, sc, reloaded, issue, true); err != nil {
		t.Fatalf("second legacy baseline handleScionDigest: %v", err)
	}
	if len(store.replies) != 0 {
		t.Fatalf("second legacy baseline sent %d replies, want 0", len(store.replies))
	}

	issue.Labels = []string{"bug", "priority"}
	prepareScionSummaryMessage(t, db, store, conversationUUID, messageUUID)
	reloaded = reloadScionMapping(t, m, mapping)
	if err := m.handleScionDigest(context.Background(), cfg, sc, reloaded, issue, true); err != nil {
		t.Fatalf("label change handleScionDigest: %v", err)
	}
	if len(store.replies) != 1 {
		t.Fatalf("replies after label change = %d, want 1", len(store.replies))
	}
	_, _, labelKey = scionMappingKeys(t, db, mapping.ID)
	if labelKey != "bug\x1fpriority" {
		t.Fatalf("label_summary_key after change = %q, want bug\\x1fpriority", labelKey)
	}
}

func TestHandleScionDigestCloseAndLabelOnlyOneEmail(t *testing.T) {
	m, db, conversationUUID, store := newScionSummaryFixture(t, "scion_summary_close_label", "customer@example.com")
	const messageUUID = "a3200000-0000-4000-8000-000000000001"
	prepareScionSummaryMessage(t, db, store, conversationUUID, messageUUID)

	mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
	cfg := digestTestConfig()
	cfg.BrandName = "CSGHub"
	cfg.ScionDigest.FlushOnClose = true
	cfg.ScionDigest.FlushLabels = []string{"bug"}
	now := time.Now().UTC()
	issue := scionIssue{
		Number:      7,
		State:       "closed",
		Title:       "关闭标签",
		Body:        "正文",
		Labels:      []string{"bug"},
		CreatedAtMs: now.Add(-time.Hour).UnixMilli(),
		ClosedAtMs:  now.UnixMilli(),
	}
	sc := scionSummaryTestClient(issue, nil)

	if err := m.handleScionDigest(context.Background(), cfg, sc, mapping, issue, true); err != nil {
		t.Fatalf("handleScionDigest: %v", err)
	}
	if len(store.replies) != 1 {
		t.Fatalf("replies = %d, want 1", len(store.replies))
	}
	batch := latestScionSummaryBatch(t, db, mapping.ID)
	if batch.TriggerReason != "close" {
		t.Fatalf("trigger_reason = %q, want close", batch.TriggerReason)
	}
	closeKey, _, labelKey := scionMappingKeys(t, db, mapping.ID)
	if closeKey != "handled" || labelKey != "bug" {
		t.Fatalf("mapping keys = close %q, label %q; want handled/bug", closeKey, labelKey)
	}

	setDigestMessageStatus(t, db, messageUUID, cmodels.MessageStatusSent)
	reloaded := reloadScionMapping(t, m, mapping)
	if err := m.handleScionDigest(context.Background(), cfg, sc, reloaded, issue, true); err != nil {
		t.Fatalf("second handleScionDigest: %v", err)
	}
	if len(store.replies) != 1 {
		t.Fatalf("close and label produced %d replies, want 1", len(store.replies))
	}
}

func TestHandleScionDigestCountMaxWaitSilenceSummaries(t *testing.T) {
	now := time.Now().UTC()
	cases := []struct {
		name      string
		configure func(*DigestConfig)
		reason    string
		uuid      string
	}{
		{
			name:      "count",
			configure: func(digest *DigestConfig) { digest.MaxComments = 2 },
			reason:    "count",
			uuid:      "a4000000-0000-4000-8000-000000000001",
		},
		{
			name:      "max_wait",
			configure: func(digest *DigestConfig) { digest.MaxWaitMinutes = 60 },
			reason:    "max_wait",
			uuid:      "a4000000-0000-4000-8000-000000000002",
		},
		{
			name:      "silence",
			configure: func(digest *DigestConfig) { digest.SilenceMinutes = 60 },
			reason:    "silence",
			uuid:      "a4000000-0000-4000-8000-000000000003",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, db, conversationUUID, store := newScionSummaryFixture(t, "scion_summary_"+tc.name, "customer@example.com")
			prepareScionSummaryMessage(t, db, store, conversationUUID, tc.uuid)
			mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
			created := now.Add(-2 * time.Hour)
			insertDigestItem(t, m, mapping, 1, "alice", "pending one", created)
			insertDigestItem(t, m, mapping, 2, "bob", "pending two", created.Add(time.Minute))
			issue := scionIssue{
				Number:      7,
				State:       "open",
				Title:       "汇总标题",
				Body:        "汇总正文",
				CreatedAtMs: created.UnixMilli(),
			}
			comments := []scionComment{
				{ID: 1, Author: "alice", Body: "pending one", CreatedAtMs: created.UnixMilli()},
				{ID: 2, Author: "bob", Body: "pending two", CreatedAtMs: created.Add(time.Minute).UnixMilli()},
				{ID: 3, Author: "carol", Body: "not pending comment", CreatedAtMs: created.Add(2 * time.Minute).UnixMilli()},
			}
			sc := scionSummaryTestClient(issue, comments)
			cfg := digestTestConfig()
			cfg.BrandName = "CSGHub"
			tc.configure(&cfg.ScionDigest)

			if err := m.handleScionDigest(context.Background(), cfg, sc, mapping, issue, true); err != nil {
				t.Fatalf("handleScionDigest: %v", err)
			}
			if len(store.replies) != 1 {
				t.Fatalf("replies = %d, want 1", len(store.replies))
			}
			content := store.replies[0].content
			for _, want := range []string{"汇总标题", "汇总正文", "pending one", "pending two", "not pending comment", "共 3 条评论"} {
				if !strings.Contains(content, want) {
					t.Fatalf("%s summary missing %q:\n%s", tc.reason, want, content)
				}
			}
			batch := latestScionSummaryBatch(t, db, mapping.ID)
			if batch.TriggerReason != tc.reason || batch.CommentCount != 3 || batch.Status != "queued" {
				t.Fatalf("batch = %+v", batch)
			}
			counts := scionDigestItemStatusCounts(t, db, mapping.ID)
			if counts["batched"] != 2 || counts["pending"] != 0 {
				t.Fatalf("item statuses after summary = %v", counts)
			}

			setDigestMessageStatus(t, db, tc.uuid, cmodels.MessageStatusSent)
			reloaded := reloadScionMapping(t, m, mapping)
			if err := m.handleScionDigest(context.Background(), cfg, sc, reloaded, issue, true); err != nil {
				t.Fatalf("reconcile handleScionDigest: %v", err)
			}
			if len(store.replies) != 1 {
				t.Fatalf("replies after reconcile = %d, want 1", len(store.replies))
			}
			stats, err := m.getScionDigestPendingStats(mapping.ID)
			if err != nil || stats.Count != 0 {
				t.Fatalf("pending stats = %+v err=%v, want count 0", stats, err)
			}
			counts = scionDigestItemStatusCounts(t, db, mapping.ID)
			if counts["sent"] != 2 {
				t.Fatalf("item statuses after sent = %v", counts)
			}

			reloaded = reloadScionMapping(t, m, mapping)
			if err := m.handleScionDigest(context.Background(), cfg, sc, reloaded, issue, true); err != nil {
				t.Fatalf("empty pending handleScionDigest: %v", err)
			}
			if len(store.replies) != 1 {
				t.Fatalf("empty pending triggered a new reply: %d", len(store.replies))
			}
		})
	}
}

func TestHandleScionDigestMergesPendingIntoSummary(t *testing.T) {
	m, db, conversationUUID, store := newScionSummaryFixture(t, "scion_summary_merge_pending", "customer@example.com")
	const (
		messageUUID  = "a5000000-0000-4000-8000-000000000001"
		pendingCount = 205
	)
	prepareScionSummaryMessage(t, db, store, conversationUUID, messageUUID)
	mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
	for i := 1; i <= pendingCount; i++ {
		insertDigestItem(t, m, mapping, int64(i), fmt.Sprintf("user%d", i), fmt.Sprintf("pending comment %d", i), time.Time{})
	}
	now := time.Now().UTC()
	issue := scionIssue{
		Number:      7,
		State:       "closed",
		Title:       "关闭合并",
		Body:        "合并正文",
		CreatedAtMs: now.Add(-time.Hour).UnixMilli(),
		ClosedAtMs:  now.UnixMilli(),
	}
	comments := []scionComment{
		{ID: 1, Author: "user1", Body: "pending comment 1", CreatedAtMs: now.Add(-time.Hour).UnixMilli()},
		{ID: 2, Author: "user2", Body: "pending comment 2", CreatedAtMs: now.Add(-59 * time.Minute).UnixMilli()},
	}
	sc := scionSummaryTestClient(issue, comments)
	cfg := digestTestConfig()
	cfg.BrandName = "CSGHub"
	cfg.ScionDigest.FlushOnClose = true

	if err := m.handleScionDigest(context.Background(), cfg, sc, mapping, issue, true); err != nil {
		t.Fatalf("handleScionDigest: %v", err)
	}
	if len(store.replies) != 1 {
		t.Fatalf("replies = %d, want 1", len(store.replies))
	}
	batch := latestScionSummaryBatch(t, db, mapping.ID)
	if batch.TriggerReason != "close" || batch.CommentCount != 2 {
		t.Fatalf("batch = %+v", batch)
	}
	counts := scionDigestItemStatusCounts(t, db, mapping.ID)
	if counts["pending"] != 0 || counts["batched"] != pendingCount {
		t.Fatalf("item statuses after summary = %v", counts)
	}
	var attached int
	if err := db.Get(&attached, `SELECT COUNT(*) FROM integration_scion_digest_items WHERE mapping_id = $1 AND batch_id = $2`, mapping.ID, batch.ID); err != nil {
		t.Fatal(err)
	}
	if attached != pendingCount {
		t.Fatalf("attached items = %d, want %d", attached, pendingCount)
	}

	setDigestMessageStatus(t, db, messageUUID, cmodels.MessageStatusSent)
	reloaded := reloadScionMapping(t, m, mapping)
	if err := m.handleScionDigest(context.Background(), cfg, sc, reloaded, issue, true); err != nil {
		t.Fatalf("reconcile handleScionDigest: %v", err)
	}
	if len(store.replies) != 1 {
		t.Fatalf("replies after reconcile = %d, want 1", len(store.replies))
	}
	counts = scionDigestItemStatusCounts(t, db, mapping.ID)
	if counts["sent"] != pendingCount || counts["pending"] != 0 {
		t.Fatalf("item statuses after sent = %v", counts)
	}
}

func TestHandleScionDigestSummaryAIFallback(t *testing.T) {
	now := time.Now().UTC()
	t.Run("unimplemented summarizer", func(t *testing.T) {
		m, db, conversationUUID, store := newScionSummaryFixture(t, "scion_summary_ai_none", "customer@example.com")
		const messageUUID = "a6000000-0000-4000-8000-000000000001"
		prepareScionSummaryMessage(t, db, store, conversationUUID, messageUUID)
		mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
		issue := scionIssue{
			Number:      7,
			State:       "closed",
			Title:       "AI 降级标题",
			Body:        "AI 降级正文",
			CreatedAtMs: now.Add(-time.Hour).UnixMilli(),
			ClosedAtMs:  now.UnixMilli(),
		}
		comments := []scionComment{{ID: 1, Author: "alice", Body: "AI 降级评论", CreatedAtMs: now.UnixMilli()}}
		sc := scionSummaryTestClient(issue, comments)
		cfg := digestTestConfig()
		cfg.ScionDigest.FlushOnClose = true
		cfg.ScionDigest.SummaryMode = summaryModeAI
		cfg.ScionDigest.AIProviderID = 9

		if err := m.handleScionDigest(context.Background(), cfg, sc, mapping, issue, true); err != nil {
			t.Fatalf("handleScionDigest: %v", err)
		}
		if len(store.replies) != 1 {
			t.Fatalf("replies = %d, want 1", len(store.replies))
		}
		content := store.replies[0].content
		for _, want := range []string{"工单标题：AI 降级标题", "工单号：", defaultScionAISummaryFallbackZH} {
			if !strings.Contains(content, want) {
				t.Fatalf("fallback template missing %q:\n%s", want, content)
			}
		}
		for _, unwanted := range []string{"AI 降级正文", "AI 降级评论", "alice", "customer@example.com"} {
			if strings.Contains(content, unwanted) {
				t.Fatalf("fallback template exposed %q:\n%s", unwanted, content)
			}
		}
		batch := latestScionSummaryBatch(t, db, mapping.ID)
		if batch.Summary != "" {
			t.Fatalf("batch summary = %q, want empty", batch.Summary)
		}
	})

	t.Run("transcript covers ticket title, reference and non-ticket comments", func(t *testing.T) {
		m, db, conversationUUID, store := newScionSummaryFixture(t, "scion_summary_ai_transcript", "customer@example.com")
		const messageUUID = "a6000000-0000-4000-8000-000000000002"
		prepareScionSummaryMessage(t, db, store, conversationUUID, messageUUID)
		ai := &fakeDigestAI{summary: "非工单摘要"}
		m.ai = ai
		mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
		issue := scionIssue{
			Number:      7,
			State:       "closed",
			Title:       "整单标题",
			Body:        "整单正文",
			CreatedAtMs: now.Add(-time.Hour).UnixMilli(),
			ClosedAtMs:  now.UnixMilli(),
		}
		comments := []scionComment{
			{ID: 1, Author: "agent", Body: autoMarkerFor("CSGHub") + "\n客服自动回复", CreatedAtMs: now.Add(-50 * time.Minute).UnixMilli()},
			{ID: 2, Author: "customer", Body: autoMarkerFor("CSGHub") + "客户回复（张三）：客户自动回复", CreatedAtMs: now.Add(-40 * time.Minute).UnixMilli()},
			{ID: 3, Author: "bot", Body: autoMarkerFor("CSGHub") + "SLA 提醒：即将超时", CreatedAtMs: now.Add(-30 * time.Minute).UnixMilli()},
			{ID: 4, Author: "李四", Body: "第一条评论", CreatedAtMs: now.Add(-20 * time.Minute).UnixMilli()},
			{ID: 5, Author: "bob", Body: "第二条评论", CreatedAtMs: now.Add(-10 * time.Minute).UnixMilli()},
		}
		sc := scionSummaryTestClient(issue, comments)
		cfg := digestTestConfig()
		cfg.BrandName = "CSGHub"
		cfg.ScionDigest.FlushOnClose = true
		cfg.ScionDigest.SummaryMode = summaryModeAI
		cfg.ScionDigest.AIProviderID = 9

		if err := m.handleScionDigest(context.Background(), cfg, sc, mapping, issue, true); err != nil {
			t.Fatalf("handleScionDigest: %v", err)
		}
		ref := reference(cmodels.Conversation{UUID: conversationUUID})
		for _, want := range []string{"工单标题: 整单标题", "工单号: " + ref, "李四: 第一条评论", "bob: 第二条评论"} {
			if !strings.Contains(ai.gotTranscript, want) {
				t.Fatalf("AI transcript missing %q: %s", want, ai.gotTranscript)
			}
		}
		for _, unwanted := range []string{"整单正文", "客服自动回复", "客户自动回复", "张三", "SLA 提醒", "工单链接", "说明："} {
			if strings.Contains(ai.gotTranscript, unwanted) {
				t.Fatalf("AI transcript exposed %q: %s", unwanted, ai.gotTranscript)
			}
		}
		if ai.gotProviderID != 9 {
			t.Fatalf("AI provider = %d, want 9", ai.gotProviderID)
		}
		content := store.replies[0].content
		for _, want := range []string{"工单标题：整单标题", "工单号：" + ref, "非工单摘要"} {
			if !strings.Contains(content, want) {
				t.Fatalf("AI summary email missing %q:\n%s", want, content)
			}
		}
		for _, unwanted := range []string{"整单正文", "客服自动回复", "客户自动回复", "张三", "第一条评论", "第二条评论", "CSGHub", "条评论", defaultScionAISummaryFallbackZH, defaultScionAISummaryFallbackEN} {
			if strings.Contains(content, unwanted) {
				t.Fatalf("AI summary email exposed %q:\n%s", unwanted, content)
			}
		}
		batch := latestScionSummaryBatch(t, db, mapping.ID)
		if batch.Summary != "非工单摘要" {
			t.Fatalf("batch summary = %q, want 非工单摘要", batch.Summary)
		}
	})
}

func TestHandleScionDigestCloseSummaryAIMode(t *testing.T) {
	m, db, conversationUUID, store := newScionSummaryFixture(t, "scion_summary_close_ai", "customer@example.com")
	const messageUUID = "a1100000-0000-4000-8000-000000000001"
	prepareScionSummaryMessage(t, db, store, conversationUUID, messageUUID)

	ai := &fakeDigestAI{summary: "目前问题已定位，预计今天处理完成。"}
	m.ai = ai

	mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
	cfg := digestTestConfig()
	cfg.BrandName = "CSGHub"
	cfg.ScionDigest.FlushOnClose = true
	cfg.ScionDigest.SummaryMode = summaryModeAI
	cfg.ScionDigest.AIProviderID = 9
	cfg.ScionDigest.SummaryPrompt = "自定义提示词"
	cfg.ScionSyncComments = false

	conv := cmodels.Conversation{UUID: conversationUUID, Subject: null.StringFrom("无法登录")}
	now := time.Now().UTC()
	issue := scionIssue{
		Number:      7,
		State:       "closed",
		Title:       issueTitle("CSGHub", conv, "无法登录"),
		Body:        conversationMarker("CSGHub", conversationUUID) + "\n\n问题正文内容\n\n---\n\nCSGHub 工单：" + reference(conv) + "（无法登录）\n工单链接：https://support.example.com/inboxes/all/conversation/" + conversationUUID + "\n说明：请通过工单系统回复客户。",
		CreatedAtMs: now.Add(-2 * time.Hour).UnixMilli(),
		ClosedAtMs:  now.UnixMilli(),
	}
	comments := []scionComment{
		{ID: 1, Author: "agent", Body: autoMarkerFor("CSGHub") + "\n已为您处理", CreatedAtMs: now.Add(-90 * time.Minute).UnixMilli()},
		{ID: 2, Author: "customer", Body: autoMarkerFor("CSGHub") + "客户回复（张三）：问题已解决", CreatedAtMs: now.Add(-80 * time.Minute).UnixMilli()},
		{ID: 3, Author: "bot", Body: autoMarkerFor("CSGHub") + "SLA 提醒：即将超时", CreatedAtMs: now.Add(-70 * time.Minute).UnixMilli()},
		{ID: 4, Author: "李四", Body: "普通评论", CreatedAtMs: now.Add(-40 * time.Minute).UnixMilli()},
	}
	sc := scionSummaryTestClient(issue, comments)

	if err := m.handleScionDigest(context.Background(), cfg, sc, mapping, issue, true); err != nil {
		t.Fatalf("handleScionDigest: %v", err)
	}
	if ai.calls != 1 || ai.gotProviderID != 9 || ai.gotPrompt != "自定义提示词" {
		t.Fatalf("AI call = calls %d provider %d prompt %q", ai.calls, ai.gotProviderID, ai.gotPrompt)
	}
	ref := reference(cmodels.Conversation{UUID: conversationUUID})
	for _, want := range []string{"工单标题: 无法登录", "工单号: " + ref, "李四: 普通评论"} {
		if !strings.Contains(ai.gotTranscript, want) {
			t.Fatalf("AI transcript missing %q:\n%s", want, ai.gotTranscript)
		}
	}
	for _, unwanted := range []string{"问题正文内容", "已为您处理", "张三", "问题已解决", "SLA 提醒", "工单链接", "说明："} {
		if strings.Contains(ai.gotTranscript, unwanted) {
			t.Fatalf("AI transcript exposed %q:\n%s", unwanted, ai.gotTranscript)
		}
	}
	if len(store.replies) != 1 {
		t.Fatalf("replies = %d, want 1", len(store.replies))
	}
	content := store.replies[0].content
	for _, want := range []string{"工单标题：无法登录", "工单号：" + ref, "目前问题已定位，预计今天处理完成。"} {
		if !strings.Contains(content, want) {
			t.Fatalf("AI summary email missing %q:\n%s", want, content)
		}
	}
	for _, unwanted := range []string{"问题正文内容", "已为您处理", "张三", "问题已解决", "李四", "普通评论", "条评论", "CSGHub", defaultScionAISummaryFallbackZH, defaultScionAISummaryFallbackEN} {
		if strings.Contains(content, unwanted) {
			t.Fatalf("AI summary email exposed %q:\n%s", unwanted, content)
		}
	}
	batch := latestScionSummaryBatch(t, db, mapping.ID)
	var snapshot scionSummarySnapshot
	if err := json.Unmarshal(batch.Snapshot, &snapshot); err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if snapshot.Version != scionSummarySnapshotVersion || snapshot.Transcript != ai.gotTranscript {
		t.Fatalf("snapshot version=%d transcript=%q", snapshot.Version, snapshot.Transcript)
	}
	for _, comment := range snapshot.Comments {
		wantAppended := comment.ID == 1 || comment.ID == 2
		if comment.TicketAppended != wantAppended {
			t.Fatalf("comment %d TicketAppended = %v, want %v", comment.ID, comment.TicketAppended, wantAppended)
		}
	}
}

func TestHandleScionDigestSummaryAIWithoutTicketComments(t *testing.T) {
	m, db, conversationUUID, store := newScionSummaryFixture(t, "scion_summary_ai_no_comments", "customer@example.com")
	const messageUUID = "a6100000-0000-4000-8000-000000000001"
	prepareScionSummaryMessage(t, db, store, conversationUUID, messageUUID)
	ai := &fakeDigestAI{summary: "不应调用"}
	m.ai = ai
	mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
	now := time.Now().UTC()
	issue := scionIssue{
		Number:      7,
		State:       "closed",
		Title:       "只有自动评论",
		Body:        "正文不应出现",
		CreatedAtMs: now.Add(-time.Hour).UnixMilli(),
		ClosedAtMs:  now.UnixMilli(),
	}
	comments := []scionComment{
		{ID: 1, Author: "agent", Body: autoMarkerFor("CSGHub") + "\n客服自动回复", CreatedAtMs: now.Add(-30 * time.Minute).UnixMilli()},
		{ID: 2, Author: "customer", Body: autoMarkerFor("CSGHub") + "客户回复（张三）：客户自动回复", CreatedAtMs: now.Add(-20 * time.Minute).UnixMilli()},
		{ID: 3, Author: "bot", Body: autoMarkerFor("CSGHub") + "SLA 提醒：即将超时", CreatedAtMs: now.Add(-10 * time.Minute).UnixMilli()},
	}
	sc := scionSummaryTestClient(issue, comments)
	cfg := digestTestConfig()
	cfg.BrandName = "CSGHub"
	cfg.ScionDigest.FlushOnClose = true
	cfg.ScionDigest.SummaryMode = summaryModeAI
	cfg.ScionDigest.AIProviderID = 9

	if err := m.handleScionDigest(context.Background(), cfg, sc, mapping, issue, true); err != nil {
		t.Fatalf("handleScionDigest: %v", err)
	}
	if ai.calls != 0 {
		t.Fatalf("AI calls = %d, want 0", ai.calls)
	}
	if len(store.replies) != 1 {
		t.Fatalf("replies = %d, want 1", len(store.replies))
	}
	content := store.replies[0].content
	for _, want := range []string{"工单标题：只有自动评论", "工单号：", defaultScionAISummaryFallbackZH} {
		if !strings.Contains(content, want) {
			t.Fatalf("fallback email missing %q:\n%s", want, content)
		}
	}
	for _, unwanted := range []string{"正文不应出现", "客服自动回复", "客户自动回复", "张三", "不应调用", "CSGHub"} {
		if strings.Contains(content, unwanted) {
			t.Fatalf("fallback email exposed %q:\n%s", unwanted, content)
		}
	}
	batch := latestScionSummaryBatch(t, db, mapping.ID)
	var snapshot scionSummarySnapshot
	if err := json.Unmarshal(batch.Snapshot, &snapshot); err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if snapshot.Transcript != "" {
		t.Fatalf("transcript = %q, want empty", snapshot.Transcript)
	}
	if batch.Summary != "" {
		t.Fatalf("batch summary = %q, want empty", batch.Summary)
	}
}

func TestHandleScionDigestSummaryPassesEmptyPrompt(t *testing.T) {
	m, db, conversationUUID, store := newScionSummaryFixture(t, "scion_summary_ai_empty_prompt", "customer@example.com")
	const messageUUID = "a6200000-0000-4000-8000-000000000001"
	prepareScionSummaryMessage(t, db, store, conversationUUID, messageUUID)
	ai := &fakeDigestAI{summary: "摘要"}
	m.ai = ai
	mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
	now := time.Now().UTC()
	issue := scionIssue{Number: 7, State: "closed", Title: "空提示词", CreatedAtMs: now.Add(-time.Hour).UnixMilli(), ClosedAtMs: now.UnixMilli()}
	comments := []scionComment{{ID: 1, Author: "alice", Body: "普通评论", CreatedAtMs: now.UnixMilli()}}
	sc := scionSummaryTestClient(issue, comments)
	cfg := digestTestConfig()
	cfg.ScionDigest.FlushOnClose = true
	cfg.ScionDigest.SummaryMode = summaryModeAI
	cfg.ScionDigest.AIProviderID = 9

	if err := m.handleScionDigest(context.Background(), cfg, sc, mapping, issue, true); err != nil {
		t.Fatalf("handleScionDigest: %v", err)
	}
	if ai.calls != 1 || ai.gotPrompt != "" {
		t.Fatalf("AI calls=%d prompt=%q, want 1 call with empty prompt", ai.calls, ai.gotPrompt)
	}
}

func TestHandleScionDigestLegacySnapshotTranscript(t *testing.T) {
	m, db, conversationUUID, store := newScionSummaryFixture(t, "scion_summary_legacy_snapshot", "customer@example.com")
	const messageUUID = "a6300000-0000-4000-8000-000000000001"
	prepareScionSummaryMessage(t, db, store, conversationUUID, messageUUID)
	ai := &fakeDigestAI{summary: "旧快照摘要"}
	m.ai = ai
	mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
	cfg := digestTestConfig()
	cfg.BrandName = "CSGHub"
	cfg.ScionDigest.FlushOnClose = true
	cfg.ScionDigest.SummaryMode = summaryModeAI
	cfg.ScionDigest.AIProviderID = 9
	now := time.Now().UTC()
	issue := scionIssue{Number: 7, State: "closed", Title: "旧快照标题", Body: "旧快照正文", CreatedAtMs: now.Add(-time.Hour).UnixMilli(), ClosedAtMs: now.UnixMilli()}
	stats, err := m.getScionDigestPendingStats(mapping.ID)
	if err != nil {
		t.Fatal(err)
	}
	legacyTranscript := "标题: 旧快照标题\n正文: 旧快照正文\nalice: 旧评论"
	legacy, err := m.createScionSummaryBatch(cfg, mapping, issue, stats, "close", "", scionSummarySnapshot{
		IssueTitle: "旧快照标题",
		IssueBody:  "旧快照正文",
		Transcript: legacyTranscript,
		Comments:   []scionSummaryComment{{ID: 1, Author: "alice", BodyText: "旧评论"}},
	})
	if err != nil || legacy == nil {
		t.Fatalf("create legacy snapshot batch: %+v err=%v", legacy, err)
	}
	reloaded := reloadScionMapping(t, m, mapping)
	sc := scionSummaryTestClient(issue, nil)
	if err := m.handleScionDigest(context.Background(), cfg, sc, reloaded, issue, true); err != nil {
		t.Fatalf("handleScionDigest: %v", err)
	}
	if ai.calls != 1 || ai.gotTranscript != legacyTranscript {
		t.Fatalf("AI calls=%d transcript=%q, want legacy transcript", ai.calls, ai.gotTranscript)
	}
	if len(store.replies) != 1 {
		t.Fatalf("replies = %d, want 1", len(store.replies))
	}
	content := store.replies[0].content
	for _, want := range []string{"工单标题：旧快照标题", "工单号：", "旧快照摘要"} {
		if !strings.Contains(content, want) {
			t.Fatalf("legacy snapshot email missing %q:\n%s", want, content)
		}
	}
	for _, unwanted := range []string{"旧快照正文", "旧评论", "标题:", "正文:"} {
		if strings.Contains(content, unwanted) {
			t.Fatalf("legacy snapshot email exposed %q:\n%s", unwanted, content)
		}
	}
	batch := latestScionSummaryBatch(t, db, mapping.ID)
	if batch.ID != legacy.ID || batch.Status != "queued" {
		t.Fatalf("batch = %+v", batch)
	}
}

func TestHandleScionDigestSummarySkipsUnmailableContact(t *testing.T) {
	now := time.Now().UTC()
	t.Run("close", func(t *testing.T) {
		m, db, conversationUUID, store := newScionSummaryFixture(t, "scion_summary_unmailable_close", "alice@scion-1.invalid")
		mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
		insertDigestItem(t, m, mapping, 1, "alice", "pending comment", now)
		cfg := digestTestConfig()
		cfg.ScionDigest.FlushOnClose = true
		issue := scionIssue{Number: 7, State: "closed", Title: "关闭", Body: "正文"}
		sc := scionSummaryTestClient(issue, []scionComment{{ID: 1, Author: "alice", Body: "pending comment"}})

		if err := m.handleScionDigest(context.Background(), cfg, sc, mapping, issue, true); err != nil {
			t.Fatalf("handleScionDigest: %v", err)
		}
		if len(store.replies) != 0 {
			t.Fatalf("replies = %d, want 0", len(store.replies))
		}
		closeKey, _, _ := scionMappingKeys(t, db, mapping.ID)
		if closeKey != "handled" {
			t.Fatalf("close_summary_key = %q, want handled", closeKey)
		}
		counts := scionDigestItemStatusCounts(t, db, mapping.ID)
		if counts["skipped"] != 1 || counts["pending"] != 0 {
			t.Fatalf("item statuses = %v", counts)
		}
		var skipReason string
		if err := db.Get(&skipReason, `SELECT skip_reason FROM integration_scion_digest_items WHERE mapping_id = $1`, mapping.ID); err != nil {
			t.Fatal(err)
		}
		if skipReason != "email_invalid" {
			t.Fatalf("skip_reason = %q, want email_invalid", skipReason)
		}
		if batch, err := m.getScionDigestActiveBatch(mapping.ID); err != nil || batch != nil {
			t.Fatalf("active batch = %+v err=%v", batch, err)
		}

		reloaded := reloadScionMapping(t, m, mapping)
		if err := m.handleScionDigest(context.Background(), cfg, sc, reloaded, issue, true); err != nil {
			t.Fatalf("second handleScionDigest: %v", err)
		}
		if len(store.replies) != 0 {
			t.Fatalf("second call sent %d replies, want 0", len(store.replies))
		}
	})

	t.Run("label", func(t *testing.T) {
		m, db, conversationUUID, store := newScionSummaryFixture(t, "scion_summary_unmailable_label", "alice@scion-1.invalid")
		mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
		insertDigestItem(t, m, mapping, 1, "alice", "pending comment", now)
		cfg := digestTestConfig()
		cfg.ScionDigest.FlushLabels = []string{"bug"}
		issue := scionIssue{Number: 7, State: "open", Title: "标签", Body: "正文", Labels: []string{"bug"}}
		sc := scionSummaryTestClient(issue, []scionComment{{ID: 1, Author: "alice", Body: "pending comment"}})

		if err := m.handleScionDigest(context.Background(), cfg, sc, mapping, issue, true); err != nil {
			t.Fatalf("handleScionDigest: %v", err)
		}
		if len(store.replies) != 0 {
			t.Fatalf("replies = %d, want 0", len(store.replies))
		}
		_, _, labelKey := scionMappingKeys(t, db, mapping.ID)
		if labelKey != "bug" {
			t.Fatalf("label_summary_key = %q, want bug", labelKey)
		}
		counts := scionDigestItemStatusCounts(t, db, mapping.ID)
		if counts["skipped"] != 1 || counts["pending"] != 0 {
			t.Fatalf("item statuses = %v", counts)
		}
	})

	t.Run("reopen", func(t *testing.T) {
		m, db, conversationUUID, store := newScionSummaryFixture(t, "scion_summary_unmailable_reopen", "alice@scion-1.invalid")
		mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "closed")
		insertDigestItem(t, m, mapping, 1, "alice", "pending comment", now)
		cfg := digestTestConfig()
		cfg.ScionDigest.FlushOnReopen = true
		issue := scionIssue{Number: 7, State: "open", Title: "重新打开", Body: "正文"}
		sc := scionSummaryTestClient(issue, []scionComment{{ID: 1, Author: "alice", Body: "pending comment"}})

		if err := m.handleScionDigest(context.Background(), cfg, sc, mapping, issue, true); err != nil {
			t.Fatalf("handleScionDigest: %v", err)
		}
		if len(store.replies) != 0 {
			t.Fatalf("replies = %d, want 0", len(store.replies))
		}
		_, reopenKey, _ := scionMappingKeys(t, db, mapping.ID)
		if reopenKey != "handled" {
			t.Fatalf("reopen_summary_key = %q, want handled", reopenKey)
		}
		counts := scionDigestItemStatusCounts(t, db, mapping.ID)
		if counts["skipped"] != 1 || counts["pending"] != 0 {
			t.Fatalf("item statuses = %v", counts)
		}
		if batch, err := m.getScionDigestActiveBatch(mapping.ID); err != nil || batch != nil {
			t.Fatalf("active batch = %+v err=%v", batch, err)
		}
	})

	t.Run("count", func(t *testing.T) {
		m, db, conversationUUID, store := newScionSummaryFixture(t, "scion_summary_unmailable_count", "alice@scion-1.invalid")
		mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
		insertDigestItem(t, m, mapping, 1, "alice", "pending comment", now)
		cfg := digestTestConfig()
		cfg.ScionDigest.MaxComments = 1
		issue := scionIssue{Number: 7, State: "open", Title: "计数", Body: "正文"}
		sc := scionSummaryTestClient(issue, []scionComment{{ID: 1, Author: "alice", Body: "pending comment"}})

		if err := m.handleScionDigest(context.Background(), cfg, sc, mapping, issue, true); err != nil {
			t.Fatalf("handleScionDigest: %v", err)
		}
		if len(store.replies) != 0 {
			t.Fatalf("replies = %d, want 0", len(store.replies))
		}
		closeKey, _, labelKey := scionMappingKeys(t, db, mapping.ID)
		if closeKey != "" || labelKey != "" {
			t.Fatalf("pending-level skip wrote issue markers: close=%q label=%q", closeKey, labelKey)
		}
		counts := scionDigestItemStatusCounts(t, db, mapping.ID)
		if counts["skipped"] != 1 || counts["pending"] != 0 {
			t.Fatalf("item statuses = %v", counts)
		}
		if batch, err := m.getScionDigestActiveBatch(mapping.ID); err != nil || batch != nil {
			t.Fatalf("active batch = %+v err=%v", batch, err)
		}
	})
}

func TestHandleScionDigestSummaryRetries(t *testing.T) {
	now := time.Now().UTC()
	t.Run("list comments failure", func(t *testing.T) {
		m, db, conversationUUID, store := newScionSummaryFixture(t, "scion_summary_retry_comments", "customer@example.com")
		const messageUUID = "a8000000-0000-4000-8000-000000000001"
		prepareScionSummaryMessage(t, db, store, conversationUUID, messageUUID)
		mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
		cfg := digestTestConfig()
		cfg.ScionDigest.FlushOnClose = true
		issue := scionIssue{
			Number:      7,
			State:       "closed",
			Title:       "重试标题",
			Body:        "重试正文",
			CreatedAtMs: now.Add(-time.Hour).UnixMilli(),
			ClosedAtMs:  now.UnixMilli(),
		}
		comments := []scionComment{{ID: 1, Author: "alice", Body: "重试评论", CreatedAtMs: now.UnixMilli()}}
		base := scionSummaryTestHandler(issue, comments)
		commentCalls := 0
		sc := scionSummaryClientWithHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/comments") {
				commentCalls++
				if commentCalls == 1 {
					w.WriteHeader(http.StatusInternalServerError)
					_, _ = w.Write([]byte(`{"error":"boom"}`))
					return
				}
			}
			base.ServeHTTP(w, r)
		}))

		if err := m.handleScionDigest(context.Background(), cfg, sc, mapping, issue, true); err == nil {
			t.Fatal("summary succeeded despite the comments failure")
		}
		if len(store.replies) != 0 {
			t.Fatalf("replies after failure = %d, want 0", len(store.replies))
		}
		if batch, err := m.getScionDigestActiveBatch(mapping.ID); err != nil || batch != nil {
			t.Fatalf("active batch after failure = %+v err=%v", batch, err)
		}
		closeKey, _, _ := scionMappingKeys(t, db, mapping.ID)
		if closeKey != "" {
			t.Fatalf("close_summary_key after failure = %q, want empty", closeKey)
		}

		if err := m.handleScionDigest(context.Background(), cfg, sc, mapping, issue, true); err != nil {
			t.Fatalf("retry handleScionDigest: %v", err)
		}
		if len(store.replies) != 1 {
			t.Fatalf("replies after retry = %d, want 1", len(store.replies))
		}
		closeKey, _, _ = scionMappingKeys(t, db, mapping.ID)
		if closeKey != "handled" {
			t.Fatalf("close_summary_key after retry = %q, want handled", closeKey)
		}
	})

	t.Run("queue reply failure", func(t *testing.T) {
		m, db, conversationUUID, store := newScionSummaryFixture(t, "scion_summary_retry_queue", "customer@example.com")
		const messageUUID = "a8000000-0000-4000-8000-000000000002"
		prepareScionSummaryMessage(t, db, store, conversationUUID, messageUUID)
		store.replyErr = errors.New("inbox disabled")
		mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
		cfg := digestTestConfig()
		cfg.ScionDigest.FlushOnClose = true
		issue := scionIssue{
			Number:      7,
			State:       "closed",
			Title:       "队列重试",
			Body:        "正文",
			CreatedAtMs: now.Add(-time.Hour).UnixMilli(),
			ClosedAtMs:  now.UnixMilli(),
		}
		sc := scionSummaryTestClient(issue, nil)

		if err := m.handleScionDigest(context.Background(), cfg, sc, mapping, issue, true); err != nil {
			t.Fatalf("first handleScionDigest: %v", err)
		}
		if len(store.replies) != 0 {
			t.Fatalf("replies after first failure = %d, want 0", len(store.replies))
		}
		batch := latestScionSummaryBatch(t, db, mapping.ID)
		if batch.Status != "pending" || batch.Attempts != 1 {
			t.Fatalf("batch after failure = %+v", batch)
		}

		store.replyErr = nil
		if _, err := db.Exec(`UPDATE integration_scion_digest_batches SET next_attempt_at = NOW() - interval '1 minute' WHERE id = $1`, batch.ID); err != nil {
			t.Fatal(err)
		}
		reloaded := reloadScionMapping(t, m, mapping)
		if err := m.handleScionDigest(context.Background(), cfg, sc, reloaded, issue, true); err != nil {
			t.Fatalf("retry handleScionDigest: %v", err)
		}
		if len(store.replies) != 1 {
			t.Fatalf("replies after retry = %d, want 1", len(store.replies))
		}

		setDigestMessageStatus(t, db, messageUUID, cmodels.MessageStatusSent)
		reloaded = reloadScionMapping(t, m, mapping)
		if err := m.handleScionDigest(context.Background(), cfg, sc, reloaded, issue, true); err != nil {
			t.Fatalf("reconcile handleScionDigest: %v", err)
		}
		if len(store.replies) != 1 {
			t.Fatalf("retry sent %d replies, want 1", len(store.replies))
		}
	})
}

func TestHandleScionDigestSummaryReusesPersistedAIOnRetry(t *testing.T) {
	m, db, conversationUUID, store := newScionSummaryFixture(t, "scion_summary_ai_retry", "customer@example.com")
	const messageUUID = "a8100000-0000-4000-8000-000000000001"
	prepareScionSummaryMessage(t, db, store, conversationUUID, messageUUID)
	ai := &fakeDigestAI{summary: "已持久化摘要"}
	m.ai = ai
	mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
	cfg := digestTestConfig()
	cfg.ScionDigest.FlushOnClose = true
	cfg.ScionDigest.SummaryMode = summaryModeAI
	cfg.ScionDigest.AIProviderID = 9
	now := time.Now().UTC()
	issue := scionIssue{
		Number:      7,
		State:       "closed",
		Title:       "AI 重试",
		Body:        "AI 重试正文",
		CreatedAtMs: now.Add(-time.Hour).UnixMilli(),
		ClosedAtMs:  now.UnixMilli(),
	}
	comments := []scionComment{{ID: 1, Author: "alice", Body: "AI 重试评论", CreatedAtMs: now.UnixMilli()}}
	sc := scionSummaryTestClient(issue, comments)

	store.replyErr = errors.New("inbox disabled")
	if err := m.handleScionDigest(context.Background(), cfg, sc, mapping, issue, true); err != nil {
		t.Fatalf("first handleScionDigest: %v", err)
	}
	if ai.calls != 1 {
		t.Fatalf("first attempt AI calls = %d, want 1", ai.calls)
	}
	batch := latestScionSummaryBatch(t, db, mapping.ID)
	if batch.Status != "pending" || batch.Summary != "已持久化摘要" {
		t.Fatalf("batch after first failure = %+v", batch)
	}

	ai.summary = ""
	ai.err = errors.New("ai unavailable")
	store.replyErr = nil
	if _, err := db.Exec(`UPDATE integration_scion_digest_batches SET next_attempt_at = NOW() - interval '1 minute' WHERE id = $1`, batch.ID); err != nil {
		t.Fatal(err)
	}
	reloaded := reloadScionMapping(t, m, mapping)
	if err := m.handleScionDigest(context.Background(), cfg, sc, reloaded, issue, true); err != nil {
		t.Fatalf("retry handleScionDigest: %v", err)
	}
	if ai.calls != 1 {
		t.Fatalf("retry called AI again: calls=%d", ai.calls)
	}
	if len(store.replies) != 1 {
		t.Fatalf("replies after retry = %d, want 1", len(store.replies))
	}
	if !strings.Contains(store.replies[0].content, "已持久化摘要") {
		t.Fatalf("retry lost the persisted summary:\n%s", store.replies[0].content)
	}
	batch = latestScionSummaryBatch(t, db, mapping.ID)
	if batch.Summary != "已持久化摘要" || batch.Status != "queued" {
		t.Fatalf("batch after retry = %+v", batch)
	}
}

func TestHandleScionDigestLegacyInFlightBatch(t *testing.T) {
	m, db, conversationUUID, store := newScionSummaryFixture(t, "scion_summary_legacy_batch", "customer@example.com")
	const messageUUID = "a9000000-0000-4000-8000-000000000001"
	prepareScionSummaryMessage(t, db, store, conversationUUID, messageUUID)
	mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
	insertDigestItem(t, m, mapping, 1, "alice", "legacy pending comment", time.Now().UTC())
	stats, err := m.getScionDigestPendingStats(mapping.ID)
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := m.createScionDigestBatch(digestTestConfig(), mapping, stats, "count")
	if err != nil || legacy == nil {
		t.Fatalf("create legacy batch: %+v err=%v", legacy, err)
	}

	cfg := digestTestConfig()
	cfg.ScionDigest.MaxComments = 1
	issue := scionIssue{Number: 7, State: "open", Title: "Legacy issue title", Body: "Legacy issue body", CreatedAtMs: time.Now().UTC().UnixMilli()}
	sc := scionSummaryTestClient(issue, nil)

	if err := m.handleScionDigest(context.Background(), cfg, sc, mapping, issue, true); err != nil {
		t.Fatalf("handleScionDigest: %v", err)
	}
	if len(store.replies) != 1 {
		t.Fatalf("replies = %d, want 1", len(store.replies))
	}
	content := store.replies[0].content
	if !strings.Contains(content, "legacy pending comment") {
		t.Fatalf("legacy batch reply missing the pending comment:\n%s", content)
	}
	if strings.Contains(content, "Legacy issue title") || strings.Contains(content, "Legacy issue body") {
		t.Fatalf("legacy batch reply rendered the whole-issue snapshot:\n%s", content)
	}
	batch := latestScionSummaryBatch(t, db, mapping.ID)
	if batch.ID != legacy.ID || batch.TriggerReason != "count" || !scionDigestSnapshotEmpty(batch.Snapshot) {
		t.Fatalf("legacy batch = %+v", batch)
	}

	setDigestMessageStatus(t, db, messageUUID, cmodels.MessageStatusSent)
	reloaded := reloadScionMapping(t, m, mapping)
	if err := m.handleScionDigest(context.Background(), cfg, sc, reloaded, issue, true); err != nil {
		t.Fatalf("reconcile handleScionDigest: %v", err)
	}
	if len(store.replies) != 1 {
		t.Fatalf("replies after reconcile = %d, want 1", len(store.replies))
	}
	batch = latestScionSummaryBatch(t, db, mapping.ID)
	if batch.Status != "sent" {
		t.Fatalf("legacy batch status = %q, want sent", batch.Status)
	}
}

type digestSubjectConversationStore struct {
	*scionDigestConversationStore
	subject   string
	reference string
}

func (s *digestSubjectConversationStore) GetConversation(inboxID int, uuid, _ string) (cmodels.Conversation, error) {
	conv, err := s.scionDigestConversationStore.GetConversation(inboxID, uuid, "")
	conv.Subject = null.StringFrom(s.subject)
	conv.ReferenceNumber = s.reference
	return conv, err
}

func TestHandleScionDigestLegacyEmptySnapshotAIMode(t *testing.T) {
	cases := []struct {
		name        string
		ai          *fakeDigestAI
		wantSummary bool
	}{
		{name: "summary", ai: &fakeDigestAI{summary: "legacy AI summary"}, wantSummary: true},
		{name: "fallback", ai: &fakeDigestAI{summary: "  "}, wantSummary: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, db, conversationUUID, store := newScionSummaryFixture(t, "scion_summary_legacy_ai_"+tc.name, "customer@example.com")
			const messageUUID = "ab000000-0000-4000-8000-000000000001"
			prepareScionSummaryMessage(t, db, store, conversationUUID, messageUUID)
			m.convo = &digestSubjectConversationStore{
				scionDigestConversationStore: store,
				subject:                      "Legacy AI title",
				reference:                    "REF123",
			}
			m.ai = tc.ai
			mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
			insertDigestItem(t, m, mapping, 1, "alice", "legacy comment", time.Now().UTC())
			stats, err := m.getScionDigestPendingStats(mapping.ID)
			if err != nil {
				t.Fatal(err)
			}
			legacy, err := m.createScionDigestBatch(digestTestConfig(), mapping, stats, "count")
			if err != nil || legacy == nil {
				t.Fatalf("create legacy batch: %+v err=%v", legacy, err)
			}

			cfg := digestTestConfig()
			cfg.ScionDigest.MaxComments = 1
			cfg.ScionDigest.SummaryMode = summaryModeAI
			cfg.ScionDigest.AIProviderID = 9
			cfg.ScionDigest.SummaryPrompt = "自定义提示词"
			issue := scionIssue{Number: 7, State: "open", Title: "Legacy AI title", Body: "Legacy AI body", CreatedAtMs: time.Now().UTC().UnixMilli()}
			sc := scionSummaryTestClient(issue, nil)

			if err := m.handleScionDigest(context.Background(), cfg, sc, mapping, issue, true); err != nil {
				t.Fatalf("handleScionDigest: %v", err)
			}
			if tc.ai.calls != 1 || tc.ai.gotProviderID != 9 || tc.ai.gotPrompt != "自定义提示词" {
				t.Fatalf("AI call = calls %d provider %d prompt %q", tc.ai.calls, tc.ai.gotProviderID, tc.ai.gotPrompt)
			}
			for _, want := range []string{"工单标题: Legacy AI title", "工单号: REF123", "alice: legacy comment"} {
				if !strings.Contains(tc.ai.gotTranscript, want) {
					t.Fatalf("AI transcript missing %q:\n%s", want, tc.ai.gotTranscript)
				}
			}
			if strings.Contains(tc.ai.gotTranscript, "Legacy AI body") {
				t.Fatalf("AI transcript exposed the issue body: %q", tc.ai.gotTranscript)
			}
			if len(store.replies) != 1 {
				t.Fatalf("replies = %d, want 1", len(store.replies))
			}
			content := store.replies[0].content
			for _, want := range []string{"工单标题：Legacy AI title", "工单号：REF123"} {
				if !strings.Contains(content, want) {
					t.Fatalf("legacy AI email missing %q:\n%s", want, content)
				}
			}
			for _, unwanted := range []string{"Legacy AI body", "legacy comment", "alice", "customer@example.com", "CSGHub", "共 1 条评论"} {
				if strings.Contains(content, unwanted) {
					t.Fatalf("legacy AI email exposed %q:\n%s", unwanted, content)
				}
			}
			if tc.wantSummary {
				if !strings.Contains(content, "legacy AI summary") {
					t.Fatalf("legacy AI email missing summary:\n%s", content)
				}
				if strings.Contains(content, defaultScionAISummaryFallbackEN) || strings.Contains(content, defaultScionAISummaryFallbackZH) {
					t.Fatalf("legacy AI email rendered fallback alongside summary:\n%s", content)
				}
			} else {
				if !strings.Contains(content, defaultScionAISummaryFallbackEN) {
					t.Fatalf("legacy AI email missing English fallback:\n%s", content)
				}
				if strings.Contains(content, defaultScionAISummaryFallbackZH) {
					t.Fatalf("legacy AI email rendered Chinese fallback for an English ticket:\n%s", content)
				}
			}
			batch := latestScionSummaryBatch(t, db, mapping.ID)
			if batch.ID != legacy.ID || batch.Status != "queued" {
				t.Fatalf("legacy batch = %+v", batch)
			}
			if tc.wantSummary && batch.Summary != tc.ai.summary {
				t.Fatalf("batch summary = %q, want %q", batch.Summary, tc.ai.summary)
			}
			if !tc.wantSummary && batch.Summary != "" {
				t.Fatalf("batch summary = %q, want empty", batch.Summary)
			}
		})
	}
}

func TestSyncScionIssueSummaryWebhookAndPolling(t *testing.T) {
	now := time.Now().UTC()
	cases := []struct {
		name         string
		initialState string
		issue        scionIssue
		event        string
		configure    func(*Config)
		messageUUID  string
	}{
		{
			name:         "close",
			initialState: "open",
			issue: scionIssue{
				Number: 7, State: "closed", Title: "Webhook close", Body: "Close body",
				CreatedAtMs: now.Add(-time.Hour).UnixMilli(), ClosedAtMs: now.UnixMilli(),
			},
			event:       "issue.closed",
			configure:   func(cfg *Config) { cfg.ScionDigest.FlushOnClose = true },
			messageUUID: "aa000000-0000-4000-8000-000000000001",
		},
		{
			name:         "reopen",
			initialState: "closed",
			issue: scionIssue{
				Number: 7, State: "open", Title: "Webhook reopen", Body: "Reopen body",
				CreatedAtMs: now.Add(-2 * time.Hour).UnixMilli(),
			},
			event:       "issue.reopened",
			configure:   func(cfg *Config) { cfg.ScionDigest.FlushOnReopen = true },
			messageUUID: "aa000000-0000-4000-8000-000000000002",
		},
		{
			name:         "label",
			initialState: "open",
			issue: scionIssue{
				Number: 7, State: "open", Title: "Webhook label", Body: "Label body",
				Labels: []string{"bug"}, CreatedAtMs: now.Add(-time.Hour).UnixMilli(),
			},
			event:       "issue.updated",
			configure:   func(cfg *Config) { cfg.ScionDigest.FlushLabels = []string{"bug"} },
			messageUUID: "aa000000-0000-4000-8000-000000000003",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, db, conversationUUID, store := newScionSummaryFixture(t, "scion_summary_webhook_"+tc.name, "customer@example.com")
			if _, err := db.Exec(`INSERT INTO integrations (id, provider, name, enabled) VALUES (1, 'scion', 'Scion', TRUE)`); err != nil {
				t.Fatal(err)
			}
			prepareScionSummaryMessage(t, db, store, conversationUUID, tc.messageUUID)
			mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, tc.initialState)
			comments := []scionComment{{ID: 1, Author: "alice", Body: tc.issue.Title + " comment", CreatedAtMs: now.UnixMilli()}}
			server := httptest.NewServer(scionSummaryTestHandler(tc.issue, comments))
			defer server.Close()
			cfg := Config{
				ID:                  1,
				Provider:            providerScion,
				ScionEnabled:        true,
				ScionBaseURL:        server.URL,
				ScionToken:          "token",
				ScionRepositories:   []string{"team/project"},
				ScionInboundEnabled: true,
				ScionReplyMode:      replyModeDigest,
				ScionSyncComments:   false,
				ScionSyncReplies:    false,
				ScionDigest:         DigestConfig{SummaryMode: summaryModeTemplate},
			}
			tc.configure(&cfg)
			payload, err := json.Marshal(map[string]any{
				"schema":       "scion.hub.event/v1",
				"type":         tc.event,
				"subject_kind": "issue",
				"repo":         "team/project",
				"number":       7,
			})
			if err != nil {
				t.Fatal(err)
			}

			if err := m.HandleScionWebhook(context.Background(), cfg, payload); err != nil {
				t.Fatalf("webhook: %v", err)
			}
			if len(store.replies) != 1 {
				t.Fatalf("webhook replies = %d, want 1", len(store.replies))
			}

			setDigestMessageStatus(t, db, tc.messageUUID, cmodels.MessageStatusSent)
			sc, err := newScionClient(cfg, "team/project")
			if err != nil {
				t.Fatal(err)
			}
			reloaded := reloadScionMapping(t, m, mapping)
			if _, err := m.syncScionIssue(context.Background(), cfg, sc, reloaded); err != nil {
				t.Fatalf("polling sync: %v", err)
			}
			if len(store.replies) != 1 {
				t.Fatalf("polling queued a duplicate reply: %d", len(store.replies))
			}

			if err := m.HandleScionWebhook(context.Background(), cfg, payload); err != nil {
				t.Fatalf("duplicate webhook: %v", err)
			}
			if len(store.replies) != 1 {
				t.Fatalf("duplicate webhook queued a duplicate reply: %d", len(store.replies))
			}
			batch := latestScionSummaryBatch(t, db, mapping.ID)
			if batch.Status != "sent" {
				t.Fatalf("batch status = %q, want sent", batch.Status)
			}
		})
	}
}

func TestSyncScionIssueCloseSummaryWithOutboundRepliesDoesNotRepeat(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "scion_summary_sync_outbound_close")
	const messageUUID = "ab000000-0000-4000-8000-000000000001"
	baseStore := &scionDigestConversationStore{
		fakeWebhookConversationStore: fakeWebhookConversationStore{
			uuid:         conversationUUID,
			contactEmail: "customer@example.com",
		},
		nextMessageUUID: messageUUID,
	}
	store := &scionSummarySyncStore{
		scionDigestConversationStore: baseStore,
		outbound: []cmodels.Message{{
			ID:          1,
			Type:        cmodels.MessageOutgoing,
			Status:      cmodels.MessageStatusSent,
			SenderType:  cmodels.SenderTypeAgent,
			TextContent: "pending agent reply",
		}},
	}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	prepareScionSummaryMessage(t, db, baseStore, conversationUUID, messageUUID)
	mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")

	now := time.Now().UTC()
	issue := scionIssue{
		Number:      7,
		State:       "closed",
		Title:       "关闭同步",
		Body:        "关闭正文",
		CreatedAtMs: now.Add(-time.Hour).UnixMilli(),
		ClosedAtMs:  now.UnixMilli(),
	}
	comments := []scionComment{{ID: 1, Author: "alice", Body: "关闭评论", CreatedAtMs: now.UnixMilli()}}
	base := scionSummaryTestHandler(issue, comments)
	commentPosts := 0
	sc := scionSummaryClientWithHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/comments") {
			commentPosts++
		}
		base.ServeHTTP(w, r)
	}))
	cfg := digestTestConfig()
	cfg.Provider = providerScion
	cfg.ScionDigest.FlushOnClose = true
	cfg.ScionSyncReplies = true
	cfg.ScionSyncComments = false

	if _, err := m.syncScionIssue(context.Background(), cfg, sc, mapping); err != nil {
		t.Fatalf("first sync: %v", err)
	}
	if len(baseStore.replies) != 1 || commentPosts != 1 {
		t.Fatalf("first sync replies=%d posts=%d, want 1/1", len(baseStore.replies), commentPosts)
	}
	closeKey, _, _ := scionMappingKeys(t, db, mapping.ID)
	if closeKey != "handled" {
		t.Fatalf("close_summary_key after first sync = %q, want handled", closeKey)
	}

	setDigestMessageStatus(t, db, messageUUID, cmodels.MessageStatusSent)
	reloaded := reloadScionMapping(t, m, mapping)
	if _, err := m.syncScionIssue(context.Background(), cfg, sc, reloaded); err != nil {
		t.Fatalf("second sync: %v", err)
	}
	if len(baseStore.replies) != 1 {
		t.Fatalf("second sync queued a duplicate close summary: replies=%d", len(baseStore.replies))
	}
	if commentPosts != 1 {
		t.Fatalf("second sync pushed a duplicate outbound reply: posts=%d", commentPosts)
	}
	closeKey, _, _ = scionMappingKeys(t, db, mapping.ID)
	if closeKey != "handled" {
		t.Fatalf("close_summary_key after second sync = %q, want handled", closeKey)
	}
}
