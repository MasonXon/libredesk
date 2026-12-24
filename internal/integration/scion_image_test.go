package integration

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"

	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/integration/models"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/zerodha/logf"
)

var scionTestPNG = []byte("\x89PNG\r\n\x1a\nimage")

func TestScionIssueUsesConfiguredBrand(t *testing.T) {
	conv := cmodels.Conversation{UUID: "8f7e7f0e-1111-2222-3333-444455556666", ReferenceNumber: "ABC123"}
	cases := []struct {
		name     string
		brand    string
		wantHead string
	}{
		{name: "configured brand", brand: "CSGHub", wantHead: "CSGHub"},
		{name: "empty brand falls back", wantHead: "LibreDesk"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got, want := issueTitle(tc.brand, conv, "退款申请"), "["+tc.wantHead+" #ABC123] 退款申请"; got != want {
				t.Fatalf("issueTitle(%q) = %q, want %q", tc.brand, got, want)
			}
			description := scionIssueDescription(conv, "https://desk.example.com", "退款申请", "客户正文", tc.brand, false)
			if !strings.Contains(description, tc.wantHead+" 工单：ABC123") {
				t.Fatalf("description does not use brand %q:\n%s", tc.wantHead, description)
			}
			if tc.brand != "" && strings.Contains(strings.ToLower(description), "libredesk") {
				t.Fatalf("description still mentions libredesk:\n%s", description)
			}
		})
	}
}

func TestIssueTitleFitsScionByteLimit(t *testing.T) {
	conv := cmodels.Conversation{UUID: "8f7e7f0e-1111-2222-3333-444455556666", ReferenceNumber: "ABC123"}
	prefix := "[CSGHub #ABC123] "
	exact := prefix + strings.Repeat("a", maxIssueTitleBytes-len(prefix))
	if got := issueTitle("CSGHub", conv, strings.Repeat("a", maxIssueTitleBytes-len(prefix))); got != exact {
		t.Fatalf("exact-limit title changed: %q", got)
	}

	long := issueTitle("CSGHub", conv, strings.Repeat("a", 400))
	if len(long) != maxIssueTitleBytes || !utf8.ValidString(long) || !strings.HasPrefix(long, prefix) || !strings.HasSuffix(long, "…") {
		t.Fatalf("long ASCII title = %q (len %d)", long, len(long))
	}

	chinese := issueTitle("CSGHub", conv, strings.Repeat("退款申请", 100))
	if len(chinese) > maxIssueTitleBytes || len(chinese) < maxIssueTitleBytes-utf8.UTFMax || !utf8.ValidString(chinese) || !strings.HasPrefix(chinese, prefix) || !strings.HasSuffix(chinese, "…") {
		t.Fatalf("long Chinese title = %q (len %d)", chinese, len(chinese))
	}

	aligned := issueTitle("CSGHub", conv, "a"+strings.Repeat("退", 100))
	if len(aligned) != maxIssueTitleBytes || !utf8.ValidString(aligned) || !strings.HasSuffix(aligned, "…") {
		t.Fatalf("aligned multibyte title = %q (len %d)", aligned, len(aligned))
	}

	longBrand := issueTitle(strings.Repeat("B", 300), conv, "退款申请")
	brandEnd := strings.Index(longBrand, " #ABC123] ")
	if brandEnd < 0 || len(longBrand) > maxIssueTitleBytes || !utf8.ValidString(longBrand) || !strings.HasSuffix(longBrand, "退款申请") {
		t.Fatalf("long brand title = %q (len %d)", longBrand, len(longBrand))
	}
	if brand := longBrand[1:brandEnd]; len(brand) != maxIssueBrandBytes || !strings.HasSuffix(brand, "…") {
		t.Fatalf("truncated brand = %q (len %d)", brand, len(brand))
	}

	invalid := issueTitle("CSGHub", conv, string([]byte{0xff, 'a'}))
	if !utf8.ValidString(invalid) {
		t.Fatalf("invalid UTF-8 subject was not sanitized: %q", invalid)
	}
}

func TestStageScionImagesStagesAndDeduplicates(t *testing.T) {
	const uploadUUID = "12345678-1234-1234-1234-123456789abc"
	client, err := newScionClient(Config{ScionBaseURL: "http://scion.test", ScionToken: "token"}, "team/project")
	if err != nil {
		t.Fatalf("newScionClient: %v", err)
	}
	downloads := 0
	client.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		downloads++
		if r.Header.Get("Authorization") != "Bearer token" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		w.Write(scionTestPNG)
	}))

	store := &recordingMediaStore{}
	lo := logf.New(logf.Opts{Writer: io.Discard})
	manager := &Manager{media: store, lo: &lo}
	text := "![first](https://scion.example/hub/v1/attachments/shot.png) ![again](https://scion.example/hub/v1/attachments/shot.png)"

	rewritten, media := manager.stageScionImages(context.Background(), client, text, 77)
	want := "![first](/uploads/" + uploadUUID + ") ![again](/uploads/" + uploadUUID + ")"
	if rewritten != want {
		t.Fatalf("rewritten = %q, want %q", rewritten, want)
	}
	if downloads != 1 || len(store.uploads) != 1 || len(media) != 1 {
		t.Fatalf("downloads = %d, uploads = %+v, media = %+v", downloads, store.uploads, media)
	}
	if store.uploads[0].fileName != "attachment.png" || store.uploads[0].contentType != "image/png" ||
		store.uploads[0].uploadedBy != 77 {
		t.Fatalf("upload = %+v", store.uploads[0])
	}
}

func TestStageScionImagesKeepsFailedMarkdown(t *testing.T) {
	client, err := newScionClient(Config{ScionBaseURL: "http://scion.test", ScionToken: "token"}, "team/project")
	if err != nil {
		t.Fatalf("newScionClient: %v", err)
	}
	client.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))

	store := &recordingMediaStore{}
	lo := logf.New(logf.Opts{Writer: io.Discard})
	manager := &Manager{media: store, lo: &lo}
	text := "![missing](/hub/v1/attachments/missing.png)"

	rewritten, media := manager.stageScionImages(context.Background(), client, text, 1)
	if rewritten != text || len(media) != 0 || len(store.uploads) != 0 {
		t.Fatalf("rewritten = %q, media = %+v, uploads = %+v", rewritten, media, store.uploads)
	}
}

func TestStageScionImagesWithoutMediaStore(t *testing.T) {
	manager := &Manager{}
	text := "![shot](/hub/v1/attachments/shot.png)"
	rewritten, media := manager.stageScionImages(context.Background(), nil, text, 1)
	if rewritten != text || len(media) != 0 {
		t.Fatalf("rewritten = %q, media = %+v", rewritten, media)
	}
}

func TestImportScionCommentStagesAttachmentMedia(t *testing.T) {
	client, err := newScionClient(Config{ScionBaseURL: "http://scion.test", ScionToken: "token"}, "team/project")
	if err != nil {
		t.Fatalf("newScionClient: %v", err)
	}
	client.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(scionTestPNG)
	}))

	store := &fakeWebhookConversationStore{uuid: "conversation-uuid", contactEmail: "alice@example.com"}
	mediaStore := &recordingMediaStore{}
	lo := logf.New(logf.Opts{Writer: io.Discard})
	manager := &Manager{
		convo: store,
		users: &fakeWebhookContactStore{},
		media: mediaStore,
		lo:    &lo,
	}
	mapping := models.ScionIssue{ConversationUUID: "conversation-uuid", Repo: "team/project", IssueNumber: 7}
	comment := scionComment{Body: "![shot](/hub/v1/attachments/shot.png)"}

	if err := manager.importScionComment(
		context.Background(),
		Config{MailCustomer: true},
		client,
		mapping,
		comment,
		"https://scion.test/team/project/issues/7",
	); err != nil {
		t.Fatalf("importScionComment: %v", err)
	}

	if len(store.replies) != 1 || len(store.replies[0].media) != 1 {
		t.Fatalf("replies = %+v", store.replies)
	}
	if !containsStagedImage(store.replies[0].content) {
		t.Fatalf("content = %q, want a staged inline image", store.replies[0].content)
	}
	if len(mediaStore.uploads) != 1 || mediaStore.uploads[0].uploadedBy != 1 {
		t.Fatalf("uploads = %+v", mediaStore.uploads)
	}
}

func TestWriteScionIssueBodyStagesAttachmentMedia(t *testing.T) {
	client, err := newScionClient(Config{ScionBaseURL: "http://scion.test", ScionToken: "token"}, "team/project")
	if err != nil {
		t.Fatalf("newScionClient: %v", err)
	}
	client.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(scionTestPNG)
	}))

	store := &fakeWebhookConversationStore{}
	mediaStore := &recordingMediaStore{}
	lo := logf.New(logf.Opts{Writer: io.Discard})
	manager := &Manager{convo: store, media: mediaStore, lo: &lo}
	issue := scionIssue{
		Number: 7,
		Body:   "![shot](/hub/v1/attachments/shot.png)",
	}

	if _, err := manager.writeScionIssueBody(
		context.Background(),
		Config{},
		client,
		umodels.User{ID: 9},
		42,
		"conversation-uuid",
		"team/project",
		issue,
		"https://scion.test/team/project/issues/7",
		true,
	); err != nil {
		t.Fatalf("writeScionIssueBody: %v", err)
	}

	if len(store.messages) != 1 || len(store.messageMedia) != 1 || len(store.messageMedia[0]) != 1 {
		t.Fatalf("messages = %v media = %v", store.messages, store.messageMedia)
	}
	if !containsStagedImage(store.messages[0]) {
		t.Fatalf("content = %q, want a staged inline image", store.messages[0])
	}
	if len(mediaStore.uploads) != 1 || mediaStore.uploads[0].uploadedBy != 9 {
		t.Fatalf("uploads = %+v, want uploadedBy 9", mediaStore.uploads)
	}
}

func containsStagedImage(content string) bool {
	return strings.Contains(content, `<img src="/uploads/12345678-1234-1234-1234-123456789abc"`)
}
