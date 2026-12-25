package integration

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/abhinavxd/libredesk/internal/conversation"
	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/inbox"
	"github.com/abhinavxd/libredesk/internal/integration/models"
	"github.com/abhinavxd/libredesk/internal/media"
	mmodels "github.com/abhinavxd/libredesk/internal/media/models"
	localfs "github.com/abhinavxd/libredesk/internal/media/stores/localfs"
	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/abhinavxd/libredesk/internal/user"
	"github.com/abhinavxd/libredesk/internal/webhook"
	"github.com/abhinavxd/libredesk/internal/ws"
	"github.com/jmoiron/sqlx"
	"github.com/volatiletech/null/v9"
	"github.com/zerodha/logf"
)

type scionDigestConversationStore struct {
	fakeWebhookConversationStore
	nextMessageUUID string
	replyErr        error
}

type failingGetConversationStore struct {
	*scionDigestConversationStore
	err        error
	failOnCall int
	calls      int
}

func (s *failingGetConversationStore) GetConversation(inboxID int, uuid, _ string) (cmodels.Conversation, error) {
	s.calls++
	if s.failOnCall == 0 || s.calls == s.failOnCall {
		return cmodels.Conversation{}, s.err
	}
	return s.scionDigestConversationStore.GetConversation(inboxID, uuid, "")
}

func (s *scionDigestConversationStore) QueueReply(media []mmodels.Media, inboxID, senderID, contactID int, conversationUUID, content string, to, cc, bcc []string, sendFrom string, meta map[string]interface{}) (cmodels.Message, error) {
	if s.replyErr != nil {
		return cmodels.Message{}, s.replyErr
	}
	s.fakeWebhookConversationStore.QueueReply(media, inboxID, senderID, contactID, conversationUUID, content, to, cc, bcc, sendFrom, meta)
	rawMeta, err := json.Marshal(meta)
	if err != nil {
		return cmodels.Message{}, err
	}
	return cmodels.Message{
		UUID:     s.nextMessageUUID,
		Type:     cmodels.MessageOutgoing,
		Status:   cmodels.MessageStatusPending,
		Content:  content,
		Meta:     rawMeta,
		SenderID: senderID,
	}, nil
}

type fakeDigestAI struct {
	summary       string
	err           error
	calls         int
	gotProviderID int
	gotPrompt     string
	gotTranscript string
}

func (f *fakeDigestAI) Redact(context.Context, int, string) (string, error) {
	return "", nil
}

func (f *fakeDigestAI) SummarizeForDigest(_ context.Context, providerID int, prompt, transcript string) (string, error) {
	f.calls++
	f.gotProviderID = providerID
	f.gotPrompt = prompt
	f.gotTranscript = transcript
	return f.summary, f.err
}

func digestTestConfig() Config {
	return Config{
		ID:             1,
		ScionReplyMode: replyModeDigest,
		ScionDigest: DigestConfig{
			SilenceMinutes: 0,
			MaxWaitMinutes: 0,
			MaxComments:    0,
			FlushOnClose:   false,
			FlushOnReopen:  false,
			FlushLabels:    []string{},
			SummaryMode:    summaryModeTemplate,
		},
	}
}

func newDigestMapping(t *testing.T, m *Manager, conversationUUID, repo string, number int, state string) models.ScionIssue {
	t.Helper()
	url := "https://scion.test/" + repo + "/issues/" + itoa(number)
	mapping, err := m.insertScionIssue(1, conversationUUID, "", repo, number, url, state, 0, 0, 0, "")
	if err != nil || mapping == nil {
		t.Fatalf("inserting mapping: mapping=%+v err=%v", mapping, err)
	}
	return *mapping
}

func itoa(value int) string {
	return strconv.Itoa(value)
}

func insertDigestItem(t *testing.T, m *Manager, mapping models.ScionIssue, commentID int64, author, body string, createdAt time.Time) *models.ScionDigestItem {
	t.Helper()
	item, err := m.insertScionDigestItem(models.ScionDigestItem{
		IntegrationID:    1,
		MappingID:        mapping.ID,
		ConversationUUID: mapping.ConversationUUID,
		Repo:             mapping.Repo,
		IssueNumber:      mapping.IssueNumber,
		CommentID:        commentID,
		Author:           author,
		CommentCreatedAt: createdAt,
		BodyHTML:         "<p>" + body + "</p>",
		BodyText:         body,
		Media:            json.RawMessage(`[]`),
	})
	if err != nil || item == nil {
		t.Fatalf("inserting digest item: item=%+v err=%v", item, err)
	}
	if !createdAt.IsZero() {
		m.db.MustExec(`UPDATE integration_scion_digest_items SET created_at = $2 WHERE id = $1`, item.ID, createdAt)
		item.CreatedAt = createdAt
	}
	return item
}

func insertDigestMessage(t *testing.T, db *sqlx.DB, conversationUUID, uuid, status string, meta map[string]any) {
	t.Helper()
	rawMeta, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	var conversation struct {
		ID        int `db:"id"`
		ContactID int `db:"contact_id"`
	}
	if err := db.Get(&conversation, `SELECT id, contact_id FROM conversations WHERE uuid = $1`, conversationUUID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO conversation_messages
		(uuid, type, status, private, conversation_id, content_type, content, text_content, sender_id, sender_type, meta)
		VALUES ($1, 'outgoing', $2, FALSE, $3, 'html', '<p>digest</p>', 'digest', $4, 'agent', $5::jsonb)`,
		uuid, status, conversation.ID, conversation.ContactID, rawMeta); err != nil {
		t.Fatal(err)
	}
}

func insertDigestMedia(t *testing.T, db *sqlx.DB, uuid string, modelID any, uploadedBy int) int {
	t.Helper()
	var id int
	if err := db.Get(&id, `INSERT INTO media (uuid, store, filename, content_type, content_id, model_id, model_type, uploaded_by)
		VALUES ($1, 'fs', 'shot.png', 'image/png', '', $2, 'messages', $3) RETURNING id`, uuid, modelID, uploadedBy); err != nil {
		t.Fatal(err)
	}
	return id
}

func insertDigestUser(t *testing.T, db *sqlx.DB, email string) int {
	t.Helper()
	var id int
	if err := db.Get(&id, `INSERT INTO users (type, email, first_name, last_name)
		VALUES ('agent', $1, 'Other', '') RETURNING id`, email); err != nil {
		t.Fatal(err)
	}
	return id
}

func scionDigestTestClient() *scionClient {
	return scionSummaryTestClient(scionIssue{Number: 7, State: "open", Title: "Test issue", Body: "Test body"}, nil)
}

func scionSummaryTestClient(issue scionIssue, comments []scionComment) *scionClient {
	return scionSummaryClientWithHandler(scionSummaryTestHandler(issue, comments))
}

func scionSummaryClientWithHandler(handler http.Handler) *scionClient {
	return &scionClient{
		baseURL: "https://scion.test",
		repo:    "team/project",
		c: &jsonClient{
			baseURL: "https://scion.test/api/v1",
			client:  integrationTestHTTPClient(handler),
		},
	}
}

func scionSummaryTestHandler(issue scionIssue, comments []scionComment) http.Handler {
	commentPayload := make([]map[string]any, 0, len(comments))
	for _, comment := range comments {
		commentPayload = append(commentPayload, map[string]any{
			"id":          comment.ID,
			"body":        comment.Body,
			"author":      comment.Author,
			"createdAtMs": comment.CreatedAtMs,
		})
	}
	issuePayload := map[string]any{
		"number":      issue.Number,
		"title":       issue.Title,
		"body":        issue.Body,
		"state":       issue.State,
		"labels":      issue.Labels,
		"createdAtMs": issue.CreatedAtMs,
		"closedAtMs":  issue.ClosedAtMs,
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/comments") {
			_ = json.NewEncoder(w).Encode(map[string]any{"comments": commentPayload})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"issue": issuePayload})
	})
}

func TestScionSummaryTriggerReason(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	stats := models.ScionDigestPendingStats{
		Count:        3,
		FirstAt:      null.TimeFrom(now.Add(-40 * time.Minute)),
		LastAt:       null.TimeFrom(now.Add(-31 * time.Minute)),
		MinCommentID: null.Int64From(1),
		MaxCommentID: null.Int64From(3),
	}
	emptyStats := models.ScionDigestPendingStats{Count: 0}
	cases := []struct {
		name         string
		mappingState string
		closeKey     string
		reopenKey    string
		labelKey     string
		digest       DigestConfig
		issue        scionIssue
		issueFetched bool
		noPending    bool
		want         string
		wantLabelSig string
	}{
		{
			name:         "close",
			digest:       DigestConfig{FlushOnClose: true},
			issue:        scionIssue{State: "closed"},
			issueFetched: true,
			want:         "close",
		},
		{
			name:         "close handled",
			closeKey:     "handled",
			digest:       DigestConfig{FlushOnClose: true},
			issue:        scionIssue{State: "closed"},
			issueFetched: true,
			want:         "",
		},
		{
			name:         "close legacy",
			closeKey:     "legacy",
			digest:       DigestConfig{FlushOnClose: true},
			issue:        scionIssue{State: "closed"},
			issueFetched: true,
			want:         "",
		},
		{
			name:         "close beats label and pending",
			digest:       DigestConfig{FlushOnClose: true, FlushLabels: []string{"bug"}, MaxComments: 1},
			issue:        scionIssue{State: "closed", Labels: []string{"bug"}},
			issueFetched: true,
			want:         "close",
			wantLabelSig: "bug",
		},
		{
			name:         "reopen does not trigger on close",
			mappingState: "closed",
			digest:       DigestConfig{FlushOnReopen: true},
			issue:        scionIssue{State: "closed"},
			issueFetched: true,
			want:         "",
		},
		{
			name:         "reopen",
			mappingState: "closed",
			digest:       DigestConfig{FlushOnReopen: true},
			issue:        scionIssue{State: "open"},
			issueFetched: true,
			want:         "state_change",
		},
		{
			name:         "reopen handled",
			mappingState: "closed",
			reopenKey:    "handled",
			digest:       DigestConfig{FlushOnReopen: true},
			issue:        scionIssue{State: "open"},
			issueFetched: true,
			want:         "",
		},
		{
			name:         "reopen ignores open issue",
			mappingState: "open",
			digest:       DigestConfig{FlushOnReopen: true},
			issue:        scionIssue{State: "open"},
			issueFetched: true,
			want:         "",
		},
		{
			name:         "reopen beats label and pending",
			mappingState: "closed",
			digest:       DigestConfig{FlushOnReopen: true, FlushLabels: []string{"customer-reply"}, MaxComments: 1},
			issue:        scionIssue{State: "open", Labels: []string{"customer-reply"}},
			issueFetched: true,
			want:         "state_change",
			wantLabelSig: "customer-reply",
		},
		{
			name:         "label",
			digest:       DigestConfig{FlushLabels: []string{"customer-reply", "bug"}},
			issue:        scionIssue{State: "open", Labels: []string{"bug", "customer-reply"}},
			issueFetched: true,
			want:         "label",
			wantLabelSig: "bug\x1fcustomer-reply",
		},
		{
			name:         "label same signature",
			labelKey:     "bug\x1fcustomer-reply",
			digest:       DigestConfig{FlushLabels: []string{"customer-reply", "bug"}},
			issue:        scionIssue{State: "open", Labels: []string{"bug", "customer-reply"}},
			issueFetched: true,
			want:         "",
			wantLabelSig: "bug\x1fcustomer-reply",
		},
		{
			name:         "label signature change",
			labelKey:     "bug",
			digest:       DigestConfig{FlushLabels: []string{"customer-reply", "bug"}},
			issue:        scionIssue{State: "open", Labels: []string{"bug", "customer-reply"}},
			issueFetched: true,
			want:         "label",
			wantLabelSig: "bug\x1fcustomer-reply",
		},
		{
			name:         "label removed",
			labelKey:     "bug",
			digest:       DigestConfig{FlushLabels: []string{"bug"}},
			issue:        scionIssue{State: "open", Labels: []string{"other"}},
			issueFetched: true,
			want:         "",
			wantLabelSig: "",
		},
		{
			name:         "label legacy baseline",
			labelKey:     "legacy",
			digest:       DigestConfig{FlushLabels: []string{"customer-reply"}},
			issue:        scionIssue{State: "open", Labels: []string{"customer-reply"}},
			issueFetched: true,
			want:         "",
			wantLabelSig: "customer-reply",
		},
		{
			name:         "label beats pending",
			digest:       DigestConfig{FlushLabels: []string{"customer-reply"}, MaxComments: 1},
			issue:        scionIssue{State: "open", Labels: []string{"customer-reply"}},
			issueFetched: true,
			want:         "label",
			wantLabelSig: "customer-reply",
		},
		{
			name:         "label is case sensitive",
			digest:       DigestConfig{FlushLabels: []string{"Customer-Reply"}},
			issue:        scionIssue{State: "open", Labels: []string{"customer-reply"}},
			issueFetched: true,
			want:         "",
			wantLabelSig: "",
		},
		{
			name:         "count",
			digest:       DigestConfig{MaxComments: 3},
			issue:        scionIssue{State: "open"},
			issueFetched: true,
			want:         "count",
		},
		{
			name:         "count without pending",
			digest:       DigestConfig{MaxComments: 3},
			issue:        scionIssue{State: "open"},
			issueFetched: true,
			noPending:    true,
			want:         "",
		},
		{
			name:         "max wait",
			digest:       DigestConfig{MaxWaitMinutes: 40},
			issue:        scionIssue{State: "open"},
			issueFetched: true,
			want:         "max_wait",
		},
		{
			name:         "max wait without pending",
			digest:       DigestConfig{MaxWaitMinutes: 40},
			issue:        scionIssue{State: "open"},
			issueFetched: true,
			noPending:    true,
			want:         "",
		},
		{
			name:         "silence",
			digest:       DigestConfig{SilenceMinutes: 30},
			issue:        scionIssue{State: "open"},
			issueFetched: true,
			want:         "silence",
		},
		{
			name:         "silence without pending",
			digest:       DigestConfig{SilenceMinutes: 30},
			issue:        scionIssue{State: "open"},
			issueFetched: true,
			noPending:    true,
			want:         "",
		},
		{
			name:         "issue fetch failure keeps pending triggers",
			digest:       DigestConfig{FlushOnClose: true, FlushLabels: []string{"customer-reply"}, MaxComments: 3},
			issue:        scionIssue{State: "closed", Labels: []string{"customer-reply"}},
			issueFetched: false,
			want:         "count",
		},
		{
			name:         "zero disables all triggers",
			digest:       DigestConfig{SilenceMinutes: 0, MaxWaitMinutes: 0, MaxComments: 0},
			issue:        scionIssue{State: "open"},
			issueFetched: true,
			want:         "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			state := tc.mappingState
			if state == "" {
				state = "open"
			}
			pending := stats
			if tc.noPending {
				pending = emptyStats
			}
			mapping := models.ScionIssue{
				IssueState:       state,
				CloseSummaryKey:  tc.closeKey,
				ReopenSummaryKey: tc.reopenKey,
				LabelSummaryKey:  tc.labelKey,
			}
			got, sig := scionSummaryTriggerReason(tc.digest, mapping, tc.issue, tc.issueFetched, pending, now)
			if got != tc.want || sig != tc.wantLabelSig {
				t.Fatalf("scionSummaryTriggerReason() = %q, %q, want %q, %q", got, sig, tc.want, tc.wantLabelSig)
			}
		})
	}
}

func TestScionLabelSummarySignature(t *testing.T) {
	if got := labelSummarySignature([]string{"priority", "bug", "bug", " "}, []string{"bug", "priority"}); got != "bug\x1fpriority" {
		t.Fatalf("labelSummarySignature() = %q, want sorted deduplicated signature", got)
	}
	if got := labelSummarySignature([]string{"bug"}, []string{"other"}); got != "" {
		t.Fatalf("labelSummarySignature() without a match = %q, want empty", got)
	}
}

func TestScionDigestTemplateRenderingAndFallback(t *testing.T) {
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
	items := []models.ScionDigestItem{
		{Author: "alice", CommentCreatedAt: time.Date(2026, 12, 25, 9, 30, 0, 0, time.UTC), BodyHTML: "<p>第一条 &amp; 评论</p>"},
		{Author: "bob", CommentCreatedAt: time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC), BodyHTML: "<p>第二条</p>"},
	}
	cfg := digestTestConfig()
	cfg.BrandName = "CSGHub"

	body := m.renderScionDigest(cfg, conv, "https://scion.test/team/project/issues/7", "", items)
	for _, want := range []string{"Alice", "无法登录", "ABC123", "alice", "第一条 &amp; 评论", "CSGHub", "共 2 条评论"} {
		if !strings.Contains(body, want) {
			t.Fatalf("default template missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "https://scion.test/team/project/issues/7") {
		t.Fatalf("default template exposed the Scion URL:\n%s", body)
	}

	cfg.ScionDigest.Template = `{{.CustomerName}}|{{.Subject}}|{{.Reference}}|{{.IssueURL}}|{{.Summary}}|{{.Brand}}|{{range .Comments}}{{.Author}}:{{.Body}}{{end}}`
	body = m.renderScionDigest(cfg, conv, "https://scion.test/team/project/issues/7", "第一行 <b>x</b>\n第二行", items)
	if !strings.Contains(body, "Alice|无法登录|ABC123|https://scion.test/team/project/issues/7|第一行 &lt;b&gt;x&lt;/b&gt;<br/>第二行|CSGHub|alice:<p>第一条 &amp; 评论</p>bob:<p>第二条</p>") {
		t.Fatalf("custom template rendered unexpectedly:\n%s", body)
	}

	cfg.ScionDigest.Template = "{{.Subject"
	body = m.renderScionDigest(cfg, conv, "https://scion.test/team/project/issues/7", "", items)
	if !strings.Contains(body, "第一条 &amp; 评论") || !strings.Contains(body, "Alice") {
		t.Fatalf("invalid custom template did not fall back to the default:\n%s", body)
	}

	cfg.ScionDigest.SummaryMode = summaryModeAI
	body = m.renderScionDigest(cfg, conv, "https://scion.test/team/project/issues/7", "", items)
	for _, want := range []string{"工单标题：无法登录", "工单号：ABC123", defaultScionAISummaryFallbackZH} {
		if !strings.Contains(body, want) {
			t.Fatalf("legacy AI digest invalid template fallback missing %q:\n%s", want, body)
		}
	}
	for _, unwanted := range []string{"Alice", "第一条", "第二条", "CSGHub", "共 2 条评论"} {
		if strings.Contains(body, unwanted) {
			t.Fatalf("legacy AI digest invalid template fallback exposed %q:\n%s", unwanted, body)
		}
	}

	cfg.ScionDigest.Template = ""
	body = m.renderScionDigest(cfg, conv, "https://scion.test/team/project/issues/7", "", items)
	for _, want := range []string{"工单标题：无法登录", "工单号：ABC123", defaultScionAISummaryFallbackZH} {
		if !strings.Contains(body, want) {
			t.Fatalf("legacy AI digest default template missing %q:\n%s", want, body)
		}
	}
	for _, unwanted := range []string{"Alice", "第一条", "第二条", "CSGHub", "共 2 条评论"} {
		if strings.Contains(body, unwanted) {
			t.Fatalf("legacy AI digest default template exposed %q:\n%s", unwanted, body)
		}
	}

	englishConv := conv
	englishConv.Subject = null.StringFrom("Cannot sign in")
	body = m.renderScionDigest(cfg, englishConv, "https://scion.test/team/project/issues/7", "", items)
	for _, want := range []string{"工单标题：Cannot sign in", "工单号：ABC123", defaultScionAISummaryFallbackEN} {
		if !strings.Contains(body, want) {
			t.Fatalf("legacy AI digest English fallback missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, defaultScionAISummaryFallbackZH) {
		t.Fatalf("legacy AI digest English fallback rendered the Chinese fallback:\n%s", body)
	}
}

func TestScionDigestMediaDedupes(t *testing.T) {
	lo := logf.New(logf.Opts{Writer: io.Discard})
	m := &Manager{lo: &lo}
	media := []mmodels.Media{{UUID: "a"}, {UUID: "b"}}
	raw, _ := json.Marshal(media)
	items := []models.ScionDigestItem{
		{ID: 1, Media: raw},
		{ID: 2, Media: json.RawMessage(`[{"uuid":"b"},{"uuid":"c"}]`)},
		{ID: 3, Media: json.RawMessage(`not-json`)},
	}
	got := m.scionDigestMedia(items)
	if len(got) != 3 || got[0].UUID != "a" || got[1].UUID != "b" || got[2].UUID != "c" {
		t.Fatalf("media = %+v", got)
	}
}

func TestScionDigestSummarizeDegrades(t *testing.T) {
	lo := logf.New(logf.Opts{Writer: io.Discard})
	items := []models.ScionDigestItem{{Author: "alice", BodyText: "first"}, {Author: "bob", BodyText: "second"}}

	withoutAI := &Manager{lo: &lo}
	if got := withoutAI.summarizeScionDigest(context.Background(), 5, "custom prompt", "Title", "REF", items); got != "" {
		t.Fatalf("summary without an AI provider = %q, want empty", got)
	}

	ai := &fakeDigestAI{err: errors.New("timeout")}
	withAI := &Manager{lo: &lo, ai: ai}
	if got := withAI.summarizeScionDigest(context.Background(), 5, "custom prompt", "Title", "REF", items); got != "" {
		t.Fatalf("summary on error = %q, want empty", got)
	}
	if ai.gotProviderID != 5 || ai.gotPrompt != "custom prompt" ||
		!strings.Contains(ai.gotTranscript, "工单标题: Title") ||
		!strings.Contains(ai.gotTranscript, "工单号: REF") ||
		!strings.Contains(ai.gotTranscript, "alice: first") ||
		!strings.Contains(ai.gotTranscript, "bob: second") {
		t.Fatalf("provider=%d prompt=%q transcript=%q", ai.gotProviderID, ai.gotPrompt, ai.gotTranscript)
	}

	ai.err = nil
	ai.summary = "  progress  "
	if got := withAI.summarizeScionDigest(context.Background(), 5, "", "Title", "REF", items); got != "progress" {
		t.Fatalf("summary = %q, want progress", got)
	}
	if ai.gotPrompt != "" {
		t.Fatalf("empty prompt = %q, want empty", ai.gotPrompt)
	}

	ai.summary = ""
	if got := withAI.summarizeScionDigest(context.Background(), 5, "", "Title", "REF", items); got != "" {
		t.Fatalf("empty summary = %q, want empty", got)
	}
}

func TestScionAISummaryFallbackLanguage(t *testing.T) {
	cases := []struct {
		name  string
		texts []string
		want  string
	}{
		{name: "empty defaults to English", want: defaultScionAISummaryFallbackEN},
		{name: "English", texts: []string{"Cannot sign in", "We are checking"}, want: defaultScionAISummaryFallbackEN},
		{name: "Chinese", texts: []string{"无法登录"}, want: defaultScionAISummaryFallbackZH},
		{name: "later Chinese text", texts: []string{"Cannot sign in", "正在处理"}, want: defaultScionAISummaryFallbackZH},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := scionAISummaryFallback(tc.texts...); got != tc.want {
				t.Fatalf("scionAISummaryFallback(%q) = %q, want %q", tc.texts, got, tc.want)
			}
		})
	}

	snapshot := scionSummarySnapshot{
		IssueTitle: "Cannot sign in",
		IssueBody:  "The login page fails.",
		Comments:   []scionSummaryComment{{Author: "alice", BodyText: "Still broken"}},
	}
	if got := scionSummaryFallback(snapshot, cmodels.Conversation{}); got != defaultScionAISummaryFallbackEN {
		t.Fatalf("scionSummaryFallback English = %q", got)
	}
	snapshot.Comments = []scionSummaryComment{{Author: "客服", BodyText: "已修复", TicketAppended: true}}
	snapshot.IssueBody = "无法登录"
	if got := scionSummaryFallback(snapshot, cmodels.Conversation{}); got != defaultScionAISummaryFallbackZH {
		t.Fatalf("scionSummaryFallback Chinese = %q", got)
	}
}

func TestImportScionCommentReplyModes(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "scion_digest_import_modes")
	store := &scionDigestConversationStore{
		fakeWebhookConversationStore: fakeWebhookConversationStore{
			uuid:         conversationUUID,
			contactEmail: "customer@example.com",
		},
		nextMessageUUID: "11111111-1111-1111-1111-111111111111",
	}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
	comment := scionComment{ID: 11, Body: "hello from Scion", Author: "alice", CreatedAtMs: time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC).UnixMilli()}

	immediate := Config{ID: 1, MailCustomer: true}
	if err := m.importScionComment(context.Background(), immediate, scionDigestTestClient(), mapping, comment, mapping.IssueURL); err != nil {
		t.Fatalf("immediate import: %v", err)
	}
	if len(store.replies) != 1 {
		t.Fatalf("immediate replies = %d, want 1", len(store.replies))
	}
	if count := digestItemCount(t, db, mapping.ID); count != 0 {
		t.Fatalf("immediate mode queued %d digest items", count)
	}

	manual := Config{ID: 1, ScionReplyMode: replyModeManual}
	if err := m.importScionComment(context.Background(), manual, scionDigestTestClient(), mapping, comment, mapping.IssueURL); err != nil {
		t.Fatalf("manual import: %v", err)
	}
	if len(store.replies) != 1 {
		t.Fatalf("manual mode sent a reply: %d", len(store.replies))
	}
	if count := digestItemCount(t, db, mapping.ID); count != 0 {
		t.Fatalf("manual mode queued %d digest items", count)
	}

	digest := digestTestConfig()
	if err := m.importScionComment(context.Background(), digest, scionDigestTestClient(), mapping, comment, mapping.IssueURL); err != nil {
		t.Fatalf("digest import: %v", err)
	}
	if err := m.importScionComment(context.Background(), digest, scionDigestTestClient(), mapping, comment, mapping.IssueURL); err != nil {
		t.Fatalf("duplicate digest import: %v", err)
	}
	if len(store.replies) != 1 {
		t.Fatalf("digest mode sent a reply before a trigger: %d", len(store.replies))
	}
	if count := digestItemCount(t, db, mapping.ID); count != 1 {
		t.Fatalf("digest items = %d, want 1", count)
	}
	var item models.ScionDigestItem
	if err := db.Get(&item, `SELECT id, created_at, updated_at, integration_id, mapping_id, conversation_uuid, repo, issue_number, comment_id, author, comment_created_at, body_html, body_text, media, status, batch_id, skip_reason
		FROM integration_scion_digest_items WHERE mapping_id = $1 AND comment_id = 11`, mapping.ID); err != nil {
		t.Fatal(err)
	}
	if item.Status != "pending" || item.Author != "alice" || item.BodyText != "hello from Scion" || item.BodyHTML != "hello from Scion" {
		t.Fatalf("digest item = %+v", item)
	}
	if !item.CommentCreatedAt.Equal(time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)) {
		t.Fatalf("comment_created_at = %v", item.CommentCreatedAt)
	}
	if len(store.noteRecords) != 3 {
		t.Fatalf("private notes = %d, want one per import", len(store.noteRecords))
	}

	store.contactEmail = "alice@scion-1.invalid"
	invalidComment := comment
	invalidComment.ID = 12
	if err := m.importScionComment(context.Background(), digest, scionDigestTestClient(), mapping, invalidComment, mapping.IssueURL); err != nil {
		t.Fatalf("invalid email import: %v", err)
	}
	if count := digestItemCount(t, db, mapping.ID); count != 1 {
		t.Fatalf("invalid email queued a digest item: %d", count)
	}
}

func digestItemCount(t *testing.T, db *sqlx.DB, mappingID int64) int {
	t.Helper()
	var count int
	if err := db.Get(&count, `SELECT COUNT(*) FROM integration_scion_digest_items WHERE mapping_id = $1`, mappingID); err != nil {
		t.Fatal(err)
	}
	return count
}

func TestHandleScionDigestFlushesAndQueuesOneReply(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "scion_digest_flush")
	const messageUUID = "22222222-2222-2222-2222-222222222222"
	store := &scionDigestConversationStore{
		fakeWebhookConversationStore: fakeWebhookConversationStore{
			uuid:         conversationUUID,
			contactEmail: "customer@example.com",
		},
		nextMessageUUID: messageUUID,
	}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
	insertDigestItem(t, m, mapping, 1, "alice", "first comment", time.Now().UTC())
	insertDigestItem(t, m, mapping, 2, "bob", "second comment", time.Now().UTC())
	insertDigestMessage(t, db, conversationUUID, messageUUID, cmodels.MessageStatusPending, map[string]any{})
	sc := scionSummaryTestClient(scionIssue{Number: 7, State: "open", Title: "Digest issue", Body: "Digest body"}, []scionComment{
		{ID: 1, Author: "alice", Body: "first comment", CreatedAtMs: time.Now().UTC().UnixMilli()},
		{ID: 2, Author: "bob", Body: "second comment", CreatedAtMs: time.Now().UTC().UnixMilli()},
	})

	cfg := digestTestConfig()
	cfg.ScionDigest.MaxComments = 2
	if err := m.handleScionDigest(context.Background(), cfg, sc, mapping, scionIssue{State: "open"}, true); err != nil {
		t.Fatalf("handleScionDigest: %v", err)
	}
	if len(store.replies) != 1 {
		t.Fatalf("replies = %d, want 1", len(store.replies))
	}
	reply := store.replies[0]
	if len(reply.to) != 1 || reply.to[0] != "customer@example.com" {
		t.Fatalf("reply to = %v", reply.to)
	}
	if reply.meta["source_url"] != mapping.IssueURL || !strings.Contains(reply.meta["source_label"].(string), "汇总回复") {
		t.Fatalf("reply meta = %+v", reply.meta)
	}
	batchID, ok := reply.meta["scion_digest_batch_id"].(int64)
	if !ok || batchID == 0 {
		t.Fatalf("scion_digest_batch_id = %#v", reply.meta["scion_digest_batch_id"])
	}
	if !strings.Contains(reply.content, "first comment") || !strings.Contains(reply.content, "second comment") {
		t.Fatalf("digest content = %s", reply.content)
	}

	batch, err := m.getScionDigestActiveBatch(mapping.ID)
	if err != nil || batch == nil {
		t.Fatalf("active batch = %+v err=%v", batch, err)
	}
	if batch.Status != "queued" || batch.CommentCount != 2 || batch.TriggerReason != "count" ||
		!batch.MessageUUID.Valid || batch.MessageUUID.String != messageUUID {
		t.Fatalf("batch = %+v", batch)
	}
	var statuses []string
	if err := db.Select(&statuses, `SELECT status FROM integration_scion_digest_items WHERE batch_id = $1 ORDER BY id`, batch.ID); err != nil {
		t.Fatal(err)
	}
	if len(statuses) != 2 || statuses[0] != "batched" || statuses[1] != "batched" {
		t.Fatalf("item statuses = %v", statuses)
	}

	// A queued batch blocks another reply for newly arriving comments.
	insertDigestItem(t, m, mapping, 3, "carol", "third comment", time.Now().UTC())
	if err := m.handleScionDigest(context.Background(), cfg, sc, mapping, scionIssue{State: "open"}, true); err != nil {
		t.Fatalf("second handleScionDigest: %v", err)
	}
	if len(store.replies) != 1 {
		t.Fatalf("replies after second pass = %d, want 1", len(store.replies))
	}

	if _, err := db.Exec(`UPDATE conversation_messages SET status = 'sent' WHERE uuid = $1`, messageUUID); err != nil {
		t.Fatal(err)
	}
	if err := m.handleScionDigest(context.Background(), cfg, sc, mapping, scionIssue{State: "open"}, true); err != nil {
		t.Fatalf("reconcile handleScionDigest: %v", err)
	}
	if batch, err = m.getScionDigestActiveBatch(mapping.ID); err != nil || batch != nil {
		t.Fatalf("active batch after sent = %+v err=%v", batch, err)
	}
	var batchStatus string
	if err := db.Get(&batchStatus, `SELECT status FROM integration_scion_digest_batches WHERE id = $1`, batchID); err != nil {
		t.Fatal(err)
	}
	if batchStatus != "sent" {
		t.Fatalf("batch status = %q, want sent", batchStatus)
	}
	if err := db.Select(&statuses, `SELECT status FROM integration_scion_digest_items WHERE batch_id = $1 ORDER BY id`, batchID); err != nil {
		t.Fatal(err)
	}
	if len(statuses) != 2 || statuses[0] != "sent" || statuses[1] != "sent" {
		t.Fatalf("item statuses after sent = %v", statuses)
	}
}

func TestHandleScionDigestCloseTrigger(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "scion_digest_close")
	store := &scionDigestConversationStore{
		fakeWebhookConversationStore: fakeWebhookConversationStore{
			uuid:         conversationUUID,
			contactEmail: "customer@example.com",
		},
		nextMessageUUID: "33333333-3333-3333-3333-333333333333",
	}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
	insertDigestItem(t, m, mapping, 1, "alice", "closing comment", time.Now().UTC())

	cfg := digestTestConfig()
	cfg.ScionDigest.FlushOnClose = true
	if err := m.handleScionDigest(context.Background(), cfg, scionDigestTestClient(), mapping, scionIssue{State: "closed"}, true); err != nil {
		t.Fatalf("handleScionDigest: %v", err)
	}
	if len(store.replies) != 1 {
		t.Fatalf("replies = %d, want 1", len(store.replies))
	}
	var reason string
	if err := db.Get(&reason, `SELECT trigger_reason FROM integration_scion_digest_batches WHERE mapping_id = $1`, mapping.ID); err != nil {
		t.Fatal(err)
	}
	if reason != "close" {
		t.Fatalf("trigger_reason = %q, want close", reason)
	}
}

func TestHandleScionDigestCloseTriggerRetriesAfterFailure(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "scion_digest_close_retry")
	store := &scionDigestConversationStore{
		fakeWebhookConversationStore: fakeWebhookConversationStore{
			uuid:         conversationUUID,
			contactEmail: "customer@example.com",
		},
		nextMessageUUID: "35353535-3535-3535-3535-353535353535",
	}
	m.users = &fakeWebhookContactStore{contactID: 42}
	mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
	insertDigestItem(t, m, mapping, 1, "alice", "closing comment", time.Now().UTC())

	cfg := digestTestConfig()
	cfg.ScionDigest.FlushOnClose = true

	m.convo = &failingGetConversationStore{scionDigestConversationStore: store, err: errors.New("temporary db error")}
	if err := m.handleScionDigest(context.Background(), cfg, scionDigestTestClient(), mapping, scionIssue{State: "closed"}, true); err == nil {
		t.Fatal("first close flush succeeded despite the conversation lookup failure")
	}
	// Close is a level trigger, so it still flushes after the mapping state advances.
	if _, err := db.Exec(`UPDATE integration_scion_issues SET issue_state = 'closed' WHERE id = $1`, mapping.ID); err != nil {
		t.Fatal(err)
	}
	mapping.IssueState = "closed"

	m.convo = store
	if err := m.handleScionDigest(context.Background(), cfg, scionDigestTestClient(), mapping, scionIssue{State: "closed"}, true); err != nil {
		t.Fatalf("retry handleScionDigest: %v", err)
	}
	if len(store.replies) != 1 {
		t.Fatalf("replies = %d, want 1", len(store.replies))
	}
	var reason string
	if err := db.Get(&reason, `SELECT trigger_reason FROM integration_scion_digest_batches WHERE mapping_id = $1`, mapping.ID); err != nil {
		t.Fatal(err)
	}
	if reason != "close" {
		t.Fatalf("trigger_reason = %q, want close", reason)
	}
}

func TestSyncScionIssueRetriesReopenFlushAfterFailure(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "scion_digest_reopen_retry")
	store := &scionDigestConversationStore{
		fakeWebhookConversationStore: fakeWebhookConversationStore{
			uuid:         conversationUUID,
			contactEmail: "customer@example.com",
		},
		nextMessageUUID: "36363636-3636-3636-3636-363636363636",
	}
	m.users = &fakeWebhookContactStore{contactID: 42}
	mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "closed")
	insertDigestItem(t, m, mapping, 1, "alice", "reopened comment", time.Now().UTC())

	cfg := digestTestConfig()
	cfg.ScionDigest.FlushOnReopen = true
	cfg.ScionSyncComments = false
	cfg.ScionSyncReplies = false

	sc := scionReplyClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/repos/team/project/-/issues/7":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"issue":{"number":7,"state":"open","labels":[]}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/repos/team/project/-/issues/7/comments":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"comments":[]}`))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))

	m.convo = &failingGetConversationStore{
		scionDigestConversationStore: store,
		err:                          errors.New("temporary db error"),
		failOnCall:                   2,
	}
	handled, err := m.syncScionIssue(context.Background(), cfg, sc, mapping)
	if !handled || err == nil {
		t.Fatalf("first sync: handled=%v err=%v, want a digest error", handled, err)
	}
	var state string
	if err := db.Get(&state, `SELECT issue_state FROM integration_scion_issues WHERE id = $1`, mapping.ID); err != nil {
		t.Fatal(err)
	}
	if state != "closed" {
		t.Fatalf("issue_state after failed reopen digest = %q, want closed", state)
	}

	m.convo = store
	handled, err = m.syncScionIssue(context.Background(), cfg, sc, mapping)
	if !handled || err != nil {
		t.Fatalf("retry sync: handled=%v err=%v", handled, err)
	}
	if len(store.replies) != 1 {
		t.Fatalf("replies = %d, want 1", len(store.replies))
	}
	if err := db.Get(&state, `SELECT issue_state FROM integration_scion_issues WHERE id = $1`, mapping.ID); err != nil {
		t.Fatal(err)
	}
	if state != "open" {
		t.Fatalf("issue_state after retry = %q, want open", state)
	}
	var reason string
	if err := db.Get(&reason, `SELECT trigger_reason FROM integration_scion_digest_batches WHERE mapping_id = $1`, mapping.ID); err != nil {
		t.Fatal(err)
	}
	if reason != "state_change" {
		t.Fatalf("trigger_reason = %q, want state_change", reason)
	}
}

func TestSyncScionIssueRetriesReopenFlushAfterCommentImportFailure(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "scion_digest_reopen_import_retry")
	const messageUUID = "37373737-3737-3737-3737-373737373737"
	store := &scionDigestConversationStore{
		fakeWebhookConversationStore: fakeWebhookConversationStore{
			uuid:         conversationUUID,
			contactEmail: "customer@example.com",
		},
		nextMessageUUID: messageUUID,
	}
	m.users = &fakeWebhookContactStore{contactID: 42}
	mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "closed")

	cfg := digestTestConfig()
	cfg.ScionDigest.FlushOnReopen = true
	cfg.ScionSyncComments = true
	cfg.ScionSyncReplies = false

	sc := scionReplyClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/repos/team/project/-/issues/7":
			_, _ = w.Write([]byte(`{"issue":{"number":7,"state":"open","labels":[]}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/repos/team/project/-/issues/7/comments":
			_, _ = w.Write([]byte(`{"comments":[{"id":1,"body":"reopened comment","author":"alice"}]}`))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))

	m.convo = &failingGetConversationStore{
		scionDigestConversationStore: store,
		err:                          errors.New("temporary db error"),
		failOnCall:                   2,
	}
	handled, err := m.syncScionIssue(context.Background(), cfg, sc, mapping)
	if !handled || err == nil {
		t.Fatalf("first sync: handled=%v err=%v, want a comment import error", handled, err)
	}
	var state string
	if err := db.Get(&state, `SELECT issue_state FROM integration_scion_issues WHERE id = $1`, mapping.ID); err != nil {
		t.Fatal(err)
	}
	if state != "closed" {
		t.Fatalf("issue_state after failed reopen import = %q, want closed", state)
	}
	insertDigestMessage(t, db, conversationUUID, messageUUID, cmodels.MessageStatusSent, map[string]any{})
	refreshed, err := m.findScionIssue("team/project", 7)
	if err != nil || refreshed == nil {
		t.Fatalf("reloading mapping: mapping=%+v err=%v", refreshed, err)
	}
	mapping = *refreshed

	m.convo = store
	handled, err = m.syncScionIssue(context.Background(), cfg, sc, mapping)
	if !handled || err != nil {
		t.Fatalf("retry sync: handled=%v err=%v", handled, err)
	}
	if len(store.replies) != 1 {
		t.Fatalf("replies = %d, want 1", len(store.replies))
	}
	if err := db.Get(&state, `SELECT issue_state FROM integration_scion_issues WHERE id = $1`, mapping.ID); err != nil {
		t.Fatal(err)
	}
	if state != "open" {
		t.Fatalf("issue_state after retry = %q, want open", state)
	}
	var reason string
	if err := db.Get(&reason, `SELECT trigger_reason FROM integration_scion_digest_batches WHERE mapping_id = $1`, mapping.ID); err != nil {
		t.Fatal(err)
	}
	if reason != "state_change" {
		t.Fatalf("trigger_reason = %q, want state_change", reason)
	}
}

func TestHandleScionDigestLinksMediaToReply(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "scion_digest_media_binding")
	lo := logf.New(logf.Opts{Writer: io.Discard})
	lang := testutil.NewI18n(t)
	rootURL := func() string { return "https://support.example.com" }
	store, err := localfs.New(localfs.Opts{
		UploadPath: t.TempDir(),
		UploadURI:  media.PublicURI,
		RootURL:    rootURL,
	})
	if err != nil {
		t.Fatal(err)
	}
	mediaManager, err := media.New(media.Opts{Store: store, Lo: &lo, DB: db, I18n: lang, RootURL: rootURL})
	if err != nil {
		t.Fatal(err)
	}
	inboxManager, err := inbox.New(&lo, db, lang, "secret")
	if err != nil {
		t.Fatal(err)
	}
	userManager, err := user.New(lang, user.Opts{DB: db, Lo: &lo})
	if err != nil {
		t.Fatal(err)
	}
	webhookManager, err := webhook.New(webhook.Opts{DB: db, Lo: &lo, I18n: lang, QueueSize: 1, Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	convo, err := conversation.New(
		ws.NewHub(&lo, nil), lang,
		nil, nil, nil,
		inboxManager, userManager, nil, mediaManager,
		nil, nil, nil, nil,
		webhookManager, nil,
		conversation.Opts{DB: db, Lo: &lo},
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE inboxes SET "from" = 'support@example.com'`); err != nil {
		t.Fatal(err)
	}
	m.convo = convo
	m.media = mediaManager
	m.users = &fakeWebhookContactStore{contactID: 42}
	mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")

	sc, err := newScionClient(Config{ScionBaseURL: "http://scion.test", ScionToken: "token"}, "team/project")
	if err != nil {
		t.Fatal(err)
	}
	comment := scionComment{
		ID:          31,
		Body:        "![shot](https://scion.test/hub/v1/attachments/shot.png)",
		Author:      "alice",
		CreatedAtMs: time.Now().UTC().UnixMilli(),
	}
	sc.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/comments"):
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"comments": []map[string]any{{
				"id":          comment.ID,
				"body":        comment.Body,
				"author":      comment.Author,
				"createdAtMs": comment.CreatedAtMs,
			}}})
		case strings.Contains(r.URL.Path, "/attachments/"):
			_, _ = w.Write(scionTestPNG)
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"issue":{"number":7,"state":"open","labels":[]}}`))
		}
	}))
	cfg := digestTestConfig()
	cfg.ScionDigest.MaxComments = 1
	if err := m.importScionComment(context.Background(), cfg, sc, mapping, comment, mapping.IssueURL); err != nil {
		t.Fatalf("importScionComment: %v", err)
	}

	var noteID, mediaID int
	var mediaUUID string
	if err := db.QueryRow(`SELECT m.id, md.id, md.uuid
		FROM conversation_messages m
		JOIN conversations c ON c.id = m.conversation_id
		JOIN media md ON md.model_id = m.id AND md.model_type = 'messages'
		WHERE c.uuid = $1 AND m.private = TRUE`, conversationUUID).Scan(&noteID, &mediaID, &mediaUUID); err != nil {
		t.Fatalf("loading note media: %v", err)
	}

	if err := m.handleScionDigest(context.Background(), cfg, sc, mapping, scionIssue{State: "open"}, true); err != nil {
		t.Fatalf("handleScionDigest: %v", err)
	}

	var digestMessageID int
	var digestContent string
	if err := db.QueryRow(`SELECT m.id, m.content
		FROM conversation_messages m
		JOIN conversations c ON c.id = m.conversation_id
		WHERE c.uuid = $1 AND m.private = FALSE AND m.status = 'pending'`, conversationUUID).Scan(&digestMessageID, &digestContent); err != nil {
		t.Fatalf("loading digest message: %v", err)
	}
	wantContentID := "ldsk-" + strings.ToLower(mediaUUID)
	if !strings.Contains(digestContent, "cid:"+wantContentID) {
		t.Fatalf("digest body missing staged inline image %s:\n%s", wantContentID, digestContent)
	}
	if strings.Contains(digestContent, "https://scion.test/hub/v1/attachments/shot.png") {
		t.Fatalf("digest body still references the authenticated Scion attachment URL:\n%s", digestContent)
	}
	var modelID int
	var contentType, contentID string
	if err := db.QueryRow(`SELECT model_id, content_type, content_id FROM media WHERE id = $1`, mediaID).Scan(&modelID, &contentType, &contentID); err != nil {
		t.Fatal(err)
	}
	if modelID != digestMessageID {
		t.Fatalf("media model_id = %d, want digest message %d", modelID, digestMessageID)
	}
	if contentType != "image/png" || contentID != wantContentID {
		t.Fatalf("media = %s/%s, want image/png/%s", contentType, contentID, wantContentID)
	}

	// The private note resolves the same inline image by content id in its conversation.
	var noteContent string
	if err := db.Get(&noteContent, `SELECT content FROM conversation_messages WHERE id = $1`, noteID); err != nil {
		t.Fatal(err)
	}
	refs, err := convo.GetInlineMediaRefs(&cmodels.Message{ConversationUUID: conversationUUID, Content: noteContent})
	if err != nil {
		t.Fatalf("GetInlineMediaRefs: %v", err)
	}
	if len(refs) != 1 || refs[0].UUID != mediaUUID {
		t.Fatalf("inline refs = %+v, want media %s", refs, mediaUUID)
	}
}

func TestHandleScionDigestRetriesMediaLinkAndAdoptsMessage(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "scion_digest_link_retry")
	const messageUUID = "71717171-7171-4171-8171-717171717171"
	store := &scionDigestConversationStore{
		fakeWebhookConversationStore: fakeWebhookConversationStore{
			uuid:         conversationUUID,
			contactEmail: "customer@example.com",
		},
		nextMessageUUID: messageUUID,
	}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	m.ai = &fakeDigestAI{summary: "progress update"}
	mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
	item := insertDigestItem(t, m, mapping, 1, "alice", "comment with image", time.Now().UTC())
	if _, err := db.Exec(`UPDATE integration_scion_digest_items SET media = '[{"uuid":"not-a-uuid"}]'::jsonb WHERE id = $1`, item.ID); err != nil {
		t.Fatal(err)
	}

	cfg := digestTestConfig()
	cfg.ScionDigest.MaxComments = 1
	cfg.ScionDigest.SummaryMode = summaryModeAI
	cfg.ScionDigest.AIProviderID = 9
	sc := scionSummaryTestClient(scionIssue{Number: 7, State: "open", Title: "Test issue", Body: "Test body"}, []scionComment{
		{ID: 1, Author: "alice", Body: "comment with image", CreatedAtMs: time.Now().UTC().UnixMilli()},
	})

	if err := m.handleScionDigest(context.Background(), cfg, sc, mapping, scionIssue{State: "open"}, true); err != nil {
		t.Fatalf("first handleScionDigest: %v", err)
	}
	if len(store.replies) != 1 {
		t.Fatalf("replies after first attempt = %d, want 1", len(store.replies))
	}
	batch, err := m.getScionDigestActiveBatch(mapping.ID)
	if err != nil || batch == nil {
		t.Fatalf("active batch = %+v err=%v", batch, err)
	}
	if batch.Status != "pending" || batch.Attempts != 1 || batch.MessageUUID.Valid || batch.Summary != "progress update" {
		t.Fatalf("batch after media link failure = %+v", batch)
	}

	const mediaUUID = "81818181-8181-4181-8181-818181818181"
	mediaID := insertDigestMedia(t, db, mediaUUID, 500, 1)
	if _, err := db.Exec(`UPDATE integration_scion_digest_items SET media = $2::jsonb WHERE id = $1`, item.ID, `[{"uuid":"`+mediaUUID+`"}]`); err != nil {
		t.Fatal(err)
	}
	insertDigestMessage(t, db, conversationUUID, messageUUID, cmodels.MessageStatusPending, map[string]any{"scion_digest_batch_id": batch.ID})
	var messageID int
	if err := db.Get(&messageID, `SELECT id FROM conversation_messages WHERE uuid = $1`, messageUUID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE integration_scion_digest_batches SET next_attempt_at = NOW() - interval '1 minute' WHERE id = $1`, batch.ID); err != nil {
		t.Fatal(err)
	}

	if err := m.handleScionDigest(context.Background(), cfg, sc, mapping, scionIssue{State: "open"}, true); err != nil {
		t.Fatalf("retry handleScionDigest: %v", err)
	}
	if len(store.replies) != 1 {
		t.Fatalf("retry queued a duplicate reply: %d", len(store.replies))
	}
	adopted, err := m.getScionDigestActiveBatch(mapping.ID)
	if err != nil || adopted == nil {
		t.Fatalf("active batch after retry = %+v err=%v", adopted, err)
	}
	if adopted.Status != "queued" || !adopted.MessageUUID.Valid || adopted.MessageUUID.String != messageUUID || adopted.Summary != "progress update" {
		t.Fatalf("batch after retry = %+v", adopted)
	}
	var modelID int
	var contentID string
	if err := db.QueryRow(`SELECT model_id, content_id FROM media WHERE id = $1`, mediaID).Scan(&modelID, &contentID); err != nil {
		t.Fatal(err)
	}
	wantContentID := "ldsk-" + mediaUUID
	if modelID != messageID || contentID != wantContentID {
		t.Fatalf("media = model %d content %q, want %d/%q", modelID, contentID, messageID, wantContentID)
	}
}

func TestHandleScionDigestAdoptLinksOnlyValidOwnedMedia(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "scion_digest_adopt_media")
	const messageUUID = "82828282-8282-4282-8282-828282828282"
	store := &scionDigestConversationStore{
		fakeWebhookConversationStore: fakeWebhookConversationStore{
			uuid:         conversationUUID,
			contactEmail: "customer@example.com",
		},
	}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")

	otherUserID := insertDigestUser(t, db, "other@example.com")
	const (
		noteMediaUUID    = "83838383-8383-4383-8383-838383838383"
		skippedMediaUUID = "84848484-8484-4484-8484-848484848484"
		foreignMediaUUID = "85858585-8585-4585-8585-858585858585"
		stagedMediaUUID  = "86868686-8686-4686-8686-868686868686"
	)
	noteMediaID := insertDigestMedia(t, db, noteMediaUUID, 500, 1)
	skippedMediaID := insertDigestMedia(t, db, skippedMediaUUID, 500, 1)
	foreignMediaID := insertDigestMedia(t, db, foreignMediaUUID, 777, otherUserID)
	stagedMediaID := insertDigestMedia(t, db, stagedMediaUUID, nil, 1)

	insertItemWithMedia := func(commentID int64, mediaUUID string) *models.ScionDigestItem {
		item := insertDigestItem(t, m, mapping, commentID, "alice", "comment", time.Now().UTC())
		if _, err := db.Exec(`UPDATE integration_scion_digest_items SET media = $2::jsonb WHERE id = $1`, item.ID, `[{"uuid":"`+mediaUUID+`"}]`); err != nil {
			t.Fatal(err)
		}
		return item
	}
	insertItemWithMedia(1, noteMediaUUID)
	skipped := insertItemWithMedia(2, skippedMediaUUID)
	insertItemWithMedia(3, foreignMediaUUID)
	insertItemWithMedia(4, stagedMediaUUID)

	stats, err := m.getScionDigestPendingStats(mapping.ID)
	if err != nil {
		t.Fatal(err)
	}
	batch, err := m.createScionDigestBatch(digestTestConfig(), mapping, stats, "count")
	if err != nil || batch == nil {
		t.Fatalf("create batch: %+v err=%v", batch, err)
	}
	if _, err := db.Exec(`UPDATE integration_scion_digest_items SET status = 'skipped', skip_reason = 'internal_comment' WHERE id = $1`, skipped.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE integration_scion_digest_batches SET claimed_at = NOW() - interval '10 minutes' WHERE id = $1`, batch.ID); err != nil {
		t.Fatal(err)
	}
	insertDigestMessage(t, db, conversationUUID, messageUUID, cmodels.MessageStatusPending, map[string]any{"scion_digest_batch_id": batch.ID})
	var messageID int
	if err := db.Get(&messageID, `SELECT id FROM conversation_messages WHERE uuid = $1`, messageUUID); err != nil {
		t.Fatal(err)
	}

	if err := m.handleScionDigest(context.Background(), digestTestConfig(), scionDigestTestClient(), mapping, scionIssue{State: "open"}, true); err != nil {
		t.Fatalf("handleScionDigest: %v", err)
	}
	if len(store.replies) != 0 {
		t.Fatalf("adopt queued a reply: %d", len(store.replies))
	}
	for _, tc := range []struct {
		name    string
		mediaID int
		wantID  int
	}{
		{name: "note media moved to reply", mediaID: noteMediaID, wantID: messageID},
		{name: "staged media moved to reply", mediaID: stagedMediaID, wantID: messageID},
		{name: "skipped item media stays", mediaID: skippedMediaID, wantID: 500},
		{name: "foreign media stays", mediaID: foreignMediaID, wantID: 777},
	} {
		var modelID int
		if err := db.Get(&modelID, `SELECT model_id FROM media WHERE id = $1`, tc.mediaID); err != nil {
			t.Fatal(err)
		}
		if modelID != tc.wantID {
			t.Fatalf("%s: model_id = %d, want %d", tc.name, modelID, tc.wantID)
		}
	}
}

func TestFinishScionDigestBatchRollsBackBatchOnItemFailure(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "scion_digest_finish_tx")
	m.convo = &scionDigestConversationStore{
		fakeWebhookConversationStore: fakeWebhookConversationStore{
			uuid:         conversationUUID,
			contactEmail: "customer@example.com",
		},
	}
	m.users = &fakeWebhookContactStore{contactID: 42}
	mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
	insertDigestItem(t, m, mapping, 1, "alice", "comment", time.Now().UTC())
	stats, err := m.getScionDigestPendingStats(mapping.ID)
	if err != nil {
		t.Fatal(err)
	}
	batch, err := m.createScionDigestBatch(digestTestConfig(), mapping, stats, "count")
	if err != nil || batch == nil {
		t.Fatalf("create batch: %+v err=%v", batch, err)
	}

	if _, err := m.finishScionDigestBatch(batch.ID, "sent", null.String{}, "", null.Time{}, null.Time{}, "", "not-a-status", ""); err == nil {
		t.Fatal("expected the invalid item status to fail the transaction")
	}
	var batchStatus, itemStatus string
	if err := db.Get(&batchStatus, `SELECT status FROM integration_scion_digest_batches WHERE id = $1`, batch.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&itemStatus, `SELECT status FROM integration_scion_digest_items WHERE batch_id = $1`, batch.ID); err != nil {
		t.Fatal(err)
	}
	if batchStatus != "pending" || itemStatus != "batched" {
		t.Fatalf("after rollback batch=%q item=%q, want pending/batched", batchStatus, itemStatus)
	}
}

func TestReconcileQueuedScionDigestBatchIgnoresNonQueuedBatch(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "scion_digest_reconcile_guard")
	m.convo = &scionDigestConversationStore{
		fakeWebhookConversationStore: fakeWebhookConversationStore{
			uuid:         conversationUUID,
			contactEmail: "customer@example.com",
		},
	}
	m.users = &fakeWebhookContactStore{contactID: 42}
	mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
	insertDigestItem(t, m, mapping, 1, "alice", "comment", time.Now().UTC())
	stats, err := m.getScionDigestPendingStats(mapping.ID)
	if err != nil {
		t.Fatal(err)
	}
	batch, err := m.createScionDigestBatch(digestTestConfig(), mapping, stats, "count")
	if err != nil || batch == nil {
		t.Fatalf("create batch: %+v err=%v", batch, err)
	}
	if err := m.reconcileQueuedScionDigestBatch(batch); err != nil {
		t.Fatalf("pending batch reconcile: %v", err)
	}
	var batchStatus string
	if err := db.Get(&batchStatus, `SELECT status FROM integration_scion_digest_batches WHERE id = $1`, batch.ID); err != nil {
		t.Fatal(err)
	}
	if batchStatus != "pending" {
		t.Fatalf("batch status = %q, want pending", batchStatus)
	}

	if _, err := db.Exec(`UPDATE integration_scion_digest_batches SET status = 'queued', message_uuid = NULL WHERE id = $1`, batch.ID); err != nil {
		t.Fatal(err)
	}
	queued, err := m.getScionDigestActiveBatch(mapping.ID)
	if err != nil || queued == nil {
		t.Fatalf("active batch = %+v err=%v", queued, err)
	}
	if err := m.reconcileQueuedScionDigestBatch(queued); err != nil {
		t.Fatalf("queued batch without message: %v", err)
	}
	var itemStatus, skipReason string
	if err := db.QueryRow(`SELECT status, skip_reason FROM integration_scion_digest_items WHERE batch_id = $1`, batch.ID).Scan(&itemStatus, &skipReason); err != nil {
		t.Fatal(err)
	}
	if err := db.Get(&batchStatus, `SELECT status FROM integration_scion_digest_batches WHERE id = $1`, batch.ID); err != nil {
		t.Fatal(err)
	}
	if batchStatus != "failed" || itemStatus != "failed" || skipReason != "send_failed" {
		t.Fatalf("batch=%q item=%q/%q, want failed/failed/send_failed", batchStatus, itemStatus, skipReason)
	}
}

func TestHandleScionDigestAdoptsExistingMessage(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "scion_digest_adopt")
	store := &scionDigestConversationStore{
		fakeWebhookConversationStore: fakeWebhookConversationStore{
			uuid:         conversationUUID,
			contactEmail: "customer@example.com",
		},
		nextMessageUUID: "44444444-4444-4444-4444-444444444444",
	}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
	insertDigestItem(t, m, mapping, 1, "alice", "adopted comment", time.Now().UTC())

	cfg := digestTestConfig()
	cfg.ScionDigest.MaxComments = 1
	stats, err := m.getScionDigestPendingStats(mapping.ID)
	if err != nil {
		t.Fatal(err)
	}
	batch, err := m.createScionDigestBatch(cfg, mapping, stats, "count")
	if err != nil || batch == nil {
		t.Fatalf("create batch: %+v err=%v", batch, err)
	}
	const messageUUID = "55555555-5555-5555-5555-555555555555"
	insertDigestMessage(t, db, conversationUUID, messageUUID, cmodels.MessageStatusSent, map[string]any{"scion_digest_batch_id": batch.ID})
	if _, err := db.Exec(`UPDATE integration_scion_digest_batches SET claimed_at = NOW() - interval '10 minutes' WHERE id = $1`, batch.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE integration_scion_digest_batches SET summary = 'adopted summary' WHERE id = $1`, batch.ID); err != nil {
		t.Fatal(err)
	}

	if err := m.handleScionDigest(context.Background(), cfg, scionDigestTestClient(), mapping, scionIssue{State: "open"}, true); err != nil {
		t.Fatalf("handleScionDigest: %v", err)
	}
	if len(store.replies) != 0 {
		t.Fatalf("crash recovery queued a duplicate reply: %d", len(store.replies))
	}
	var adopted models.ScionDigestBatch
	if err := db.Get(&adopted, `SELECT id, created_at, updated_at, integration_id, mapping_id, conversation_uuid, rule_id, repo, issue_number, trigger_reason, status, idempotency_key, message_uuid, comment_count, first_comment_at, last_comment_at, attempts, next_attempt_at, claimed_at, last_error, summary
		FROM integration_scion_digest_batches WHERE id = $1`, batch.ID); err != nil {
		t.Fatal(err)
	}
	if adopted.Status != "sent" || !adopted.MessageUUID.Valid || adopted.MessageUUID.String != messageUUID || adopted.Summary != "adopted summary" {
		t.Fatalf("adopted batch = %+v", adopted)
	}
}

func TestHandleScionDigestCancelsPendingOnModeChange(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "scion_digest_mode_change")
	m.convo = &scionDigestConversationStore{
		fakeWebhookConversationStore: fakeWebhookConversationStore{
			uuid:         conversationUUID,
			contactEmail: "customer@example.com",
		},
	}
	m.users = &fakeWebhookContactStore{contactID: 42}
	mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
	insertDigestItem(t, m, mapping, 1, "alice", "batched comment", time.Now().UTC())
	insertDigestItem(t, m, mapping, 2, "bob", "pending comment", time.Now().UTC())
	stats, err := m.getScionDigestPendingStats(mapping.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Attach one item to a pending batch, leaving the second pending.
	batch, err := m.createScionDigestBatch(digestTestConfig(), mapping, stats, "count")
	if err != nil || batch == nil {
		t.Fatalf("create batch: %+v err=%v", batch, err)
	}
	if _, err := db.Exec(`UPDATE integration_scion_digest_batches SET comment_count = 1 WHERE id = $1`, batch.ID); err != nil {
		t.Fatal(err)
	}
	// Re-detach the second item so one stays pending and one stays batched.
	if _, err := db.Exec(`UPDATE integration_scion_digest_items SET status = 'pending', batch_id = NULL WHERE mapping_id = $1 AND comment_id = 2`, mapping.ID); err != nil {
		t.Fatal(err)
	}

	manual := Config{ID: 1, ScionReplyMode: replyModeManual}
	if err := m.handleScionDigest(context.Background(), manual, scionDigestTestClient(), mapping, scionIssue{State: "open"}, true); err != nil {
		t.Fatalf("handleScionDigest: %v", err)
	}
	var batchStatus string
	if err := db.Get(&batchStatus, `SELECT status FROM integration_scion_digest_batches WHERE id = $1`, batch.ID); err != nil {
		t.Fatal(err)
	}
	if batchStatus != "canceled" {
		t.Fatalf("batch status = %q, want canceled", batchStatus)
	}
	type itemRow struct {
		CommentID  int64  `db:"comment_id"`
		Status     string `db:"status"`
		SkipReason string `db:"skip_reason"`
	}
	var items []itemRow
	if err := db.Select(&items, `SELECT comment_id, status, skip_reason FROM integration_scion_digest_items WHERE mapping_id = $1 ORDER BY comment_id`, mapping.ID); err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Status != "skipped" || items[0].SkipReason != "mode_changed" ||
		items[1].Status != "skipped" || items[1].SkipReason != "mode_changed" {
		t.Fatalf("items after mode change = %+v", items)
	}
}

func TestHandleScionDigestFinishesQueuedBatchAfterModeChange(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "scion_digest_mode_change_queued")
	const messageUUID = "44444444-4444-4444-4444-444444444444"
	store := &scionDigestConversationStore{
		fakeWebhookConversationStore: fakeWebhookConversationStore{
			uuid:         conversationUUID,
			contactEmail: "customer@example.com",
		},
		nextMessageUUID: messageUUID,
	}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
	insertDigestItem(t, m, mapping, 1, "alice", "queued comment", time.Now().UTC())
	insertDigestMessage(t, db, conversationUUID, messageUUID, cmodels.MessageStatusPending, map[string]any{})

	digest := digestTestConfig()
	digest.ScionDigest.MaxComments = 1
	if err := m.handleScionDigest(context.Background(), digest, scionDigestTestClient(), mapping, scionIssue{State: "open"}, true); err != nil {
		t.Fatalf("digest handleScionDigest: %v", err)
	}
	batch, err := m.getScionDigestActiveBatch(mapping.ID)
	if err != nil || batch == nil || batch.Status != "queued" {
		t.Fatalf("active batch = %+v err=%v", batch, err)
	}
	if _, err := db.Exec(`UPDATE conversation_messages SET status = 'sent' WHERE uuid = $1`, messageUUID); err != nil {
		t.Fatal(err)
	}

	manual := Config{ID: 1, ScionReplyMode: replyModeManual}
	if err := m.handleScionDigest(context.Background(), manual, scionDigestTestClient(), mapping, scionIssue{State: "open"}, true); err != nil {
		t.Fatalf("manual handleScionDigest: %v", err)
	}
	var batchStatus string
	if err := db.Get(&batchStatus, `SELECT status FROM integration_scion_digest_batches WHERE id = $1`, batch.ID); err != nil {
		t.Fatal(err)
	}
	if batchStatus != "sent" {
		t.Fatalf("batch status = %q, want sent", batchStatus)
	}
	var itemStatus string
	if err := db.Get(&itemStatus, `SELECT status FROM integration_scion_digest_items WHERE mapping_id = $1`, mapping.ID); err != nil {
		t.Fatal(err)
	}
	if itemStatus != "sent" {
		t.Fatalf("item status = %q, want sent", itemStatus)
	}
	if len(store.replies) != 1 {
		t.Fatalf("replies = %d, want 1", len(store.replies))
	}
}

func TestHandleScionDigestRetriesQueueFailure(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "scion_digest_retry")
	store := &scionDigestConversationStore{
		fakeWebhookConversationStore: fakeWebhookConversationStore{
			uuid:         conversationUUID,
			contactEmail: "customer@example.com",
		},
		replyErr: errors.New("inbox disabled"),
	}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
	insertDigestItem(t, m, mapping, 1, "alice", "retry comment", time.Now().UTC())
	cfg := digestTestConfig()
	cfg.ScionDigest.MaxComments = 1

	if err := m.handleScionDigest(context.Background(), cfg, scionDigestTestClient(), mapping, scionIssue{State: "open"}, true); err != nil {
		t.Fatalf("first handleScionDigest: %v", err)
	}
	batch, err := m.getScionDigestActiveBatch(mapping.ID)
	if err != nil || batch == nil {
		t.Fatalf("active batch = %+v err=%v", batch, err)
	}
	if batch.Status != "pending" || batch.Attempts != 1 || batch.ClaimedAt.Valid ||
		!batch.NextAttemptAt.Valid || !strings.Contains(batch.LastError, "inbox disabled") {
		t.Fatalf("batch after first failure = %+v", batch)
	}

	if _, err := db.Exec(`UPDATE integration_scion_digest_batches SET next_attempt_at = NOW() - interval '1 minute' WHERE id = $1`, batch.ID); err != nil {
		t.Fatal(err)
	}
	if err := m.handleScionDigest(context.Background(), cfg, scionDigestTestClient(), mapping, scionIssue{State: "open"}, true); err != nil {
		t.Fatalf("second handleScionDigest: %v", err)
	}
	batch, _ = m.getScionDigestActiveBatch(mapping.ID)
	if batch.Attempts != 2 {
		t.Fatalf("attempts = %d, want 2", batch.Attempts)
	}

	if _, err := db.Exec(`UPDATE integration_scion_digest_batches SET attempts = 4, next_attempt_at = NOW() - interval '1 minute' WHERE id = $1`, batch.ID); err != nil {
		t.Fatal(err)
	}
	if err := m.handleScionDigest(context.Background(), cfg, scionDigestTestClient(), mapping, scionIssue{State: "open"}, true); err != nil {
		t.Fatalf("final handleScionDigest: %v", err)
	}
	var final struct {
		Status   string `db:"status"`
		Attempts int    `db:"attempts"`
	}
	if err := db.Get(&final, `SELECT status, attempts FROM integration_scion_digest_batches WHERE id = $1`, batch.ID); err != nil {
		t.Fatal(err)
	}
	if final.Status != "failed" || final.Attempts != digestMaxAttempts {
		t.Fatalf("final batch = %+v", final)
	}
	var itemStatus, skipReason string
	if err := db.QueryRow(`SELECT status, skip_reason FROM integration_scion_digest_items WHERE mapping_id = $1`, mapping.ID).Scan(&itemStatus, &skipReason); err != nil {
		t.Fatal(err)
	}
	if itemStatus != "failed" || skipReason != "send_failed" {
		t.Fatalf("item after max attempts = %s/%s", itemStatus, skipReason)
	}
}

func TestHandleScionDigestSkipsInvalidEmail(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "scion_digest_invalid_email")
	store := &scionDigestConversationStore{
		fakeWebhookConversationStore: fakeWebhookConversationStore{
			uuid:         conversationUUID,
			contactEmail: "alice@scion-1.invalid",
		},
	}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
	insertDigestItem(t, m, mapping, 1, "alice", "invalid email comment", time.Now().UTC())
	cfg := digestTestConfig()
	cfg.ScionDigest.MaxComments = 1

	if err := m.handleScionDigest(context.Background(), cfg, scionDigestTestClient(), mapping, scionIssue{State: "open"}, true); err != nil {
		t.Fatalf("handleScionDigest: %v", err)
	}
	if len(store.replies) != 0 {
		t.Fatalf("replies = %d, want 0", len(store.replies))
	}
	var itemStatus, skipReason string
	if err := db.QueryRow(`SELECT status, skip_reason FROM integration_scion_digest_items WHERE mapping_id = $1`, mapping.ID).Scan(&itemStatus, &skipReason); err != nil {
		t.Fatal(err)
	}
	if itemStatus != "skipped" || skipReason != "email_invalid" {
		t.Fatalf("item = %s/%s, want skipped/email_invalid", itemStatus, skipReason)
	}
	if batch, err := m.getScionDigestActiveBatch(mapping.ID); err != nil || batch != nil {
		t.Fatalf("active batch = %+v err=%v", batch, err)
	}
}

func TestHandleScionDigestAIFailureFallsBackToAITemplate(t *testing.T) {
	cases := []struct {
		name        string
		ai          *fakeDigestAI
		wantSummary bool
		wantBody    string
	}{
		{name: "failure", ai: &fakeDigestAI{err: errors.New("timeout")}, wantSummary: false},
		{name: "empty", ai: &fakeDigestAI{summary: "  "}, wantSummary: false},
		{name: "success", ai: &fakeDigestAI{summary: "progress <b>ok</b>"}, wantSummary: true, wantBody: "progress &lt;b&gt;ok&lt;/b&gt;"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, db, conversationUUID := newStoreFixture(t, "scion_digest_ai_"+tc.name)
			store := &scionDigestConversationStore{
				fakeWebhookConversationStore: fakeWebhookConversationStore{
					uuid:         conversationUUID,
					contactEmail: "customer@example.com",
				},
				nextMessageUUID: "66666666-6666-6666-6666-666666666666",
			}
			m.convo = store
			m.users = &fakeWebhookContactStore{contactID: 42}
			m.ai = tc.ai
			mapping := newDigestMapping(t, m, conversationUUID, "team/project", 7, "open")
			insertDigestItem(t, m, mapping, 1, "alice", "AI fallback comment", time.Now().UTC())
			sc := scionSummaryTestClient(scionIssue{Number: 7, State: "open", Title: "AI fallback issue", Body: "AI fallback body"}, []scionComment{
				{ID: 1, Author: "alice", Body: "AI fallback comment", CreatedAtMs: time.Now().UTC().UnixMilli()},
			})
			cfg := digestTestConfig()
			cfg.ScionDigest.MaxComments = 1
			cfg.ScionDigest.SummaryMode = summaryModeAI
			cfg.ScionDigest.AIProviderID = 9
			cfg.ScionDigest.SummaryPrompt = "自定义提示词"
			issue := scionIssue{Number: 7, State: "open", Title: "AI fallback issue", Body: "AI fallback body"}

			if err := m.handleScionDigest(context.Background(), cfg, sc, mapping, issue, true); err != nil {
				t.Fatalf("handleScionDigest: %v", err)
			}
			if len(store.replies) != 1 {
				t.Fatalf("replies = %d, want 1", len(store.replies))
			}
			if tc.ai.gotProviderID != 9 || tc.ai.gotPrompt != "自定义提示词" ||
				!strings.Contains(tc.ai.gotTranscript, "工单标题: AI fallback issue") ||
				!strings.Contains(tc.ai.gotTranscript, "alice: AI fallback comment") {
				t.Fatalf("AI input = provider %d prompt %q transcript %q", tc.ai.gotProviderID, tc.ai.gotPrompt, tc.ai.gotTranscript)
			}
			if strings.Contains(tc.ai.gotTranscript, "AI fallback body") {
				t.Fatalf("AI transcript exposed the issue body: %q", tc.ai.gotTranscript)
			}
			content := store.replies[0].content
			for _, want := range []string{"工单标题：AI fallback issue", "工单号："} {
				if !strings.Contains(content, want) {
					t.Fatalf("AI summary email missing %q:\n%s", want, content)
				}
			}
			if strings.Contains(content, "AI fallback body") || strings.Contains(content, "AI fallback comment") {
				t.Fatalf("AI summary email exposed the issue body or comments:\n%s", content)
			}
			if tc.wantSummary {
				if !strings.Contains(content, tc.wantBody) {
					t.Fatalf("AI summary missing from reply:\n%s", content)
				}
				if strings.Contains(content, defaultScionAISummaryFallbackEN) || strings.Contains(content, defaultScionAISummaryFallbackZH) {
					t.Fatalf("successful AI summary rendered the fallback:\n%s", content)
				}
			} else {
				if !strings.Contains(content, defaultScionAISummaryFallbackEN) {
					t.Fatalf("failed AI summary did not render the English fallback:\n%s", content)
				}
				if strings.Contains(content, defaultScionAISummaryFallbackZH) {
					t.Fatalf("failed AI summary rendered the Chinese fallback for an English ticket:\n%s", content)
				}
			}
			var summary string
			if err := db.Get(&summary, `SELECT summary FROM integration_scion_digest_batches WHERE mapping_id = $1`, mapping.ID); err != nil {
				t.Fatal(err)
			}
			if tc.wantSummary && summary != tc.ai.summary {
				t.Fatalf("stored summary = %q, want %q", summary, tc.ai.summary)
			}
			if !tc.wantSummary && summary != "" {
				t.Fatalf("stored summary = %q, want empty", summary)
			}
		})
	}
}
