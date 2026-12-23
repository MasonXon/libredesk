package integration

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/abhinavxd/libredesk/internal/integration/models"
	mmodels "github.com/abhinavxd/libredesk/internal/media/models"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/zerodha/logf"
)

type inlineImageUpload struct {
	fileName    string
	contentType string
	data        []byte
	uploadedBy  int
}

type recordingMediaStore struct {
	uploads []inlineImageUpload
}

func (f *recordingMediaStore) GetBlob(string) ([]byte, error) {
	return nil, errors.New("not implemented")
}

func (f *recordingMediaStore) UploadInlineImage(fileName, contentType string, data []byte, uploadedBy int) (mmodels.Media, error) {
	f.uploads = append(f.uploads, inlineImageUpload{
		fileName:    fileName,
		contentType: contentType,
		data:        append([]byte(nil), data...),
		uploadedBy:  uploadedBy,
	})
	return mmodels.Media{
		UUID:        "12345678-1234-1234-1234-123456789abc",
		Filename:    fileName,
		ContentType: contentType,
	}, nil
}

func TestStageGitLabImagesDownloadsStagesAndDeduplicates(t *testing.T) {
	goodPath := "/uploads/secret/shot.png"
	missingPath := "/uploads/secret/missing.png"
	downloads := map[string]int{}
	client := newGitLabClient(Config{GitLabBaseURL: "http://gitlab.test", GitLabToken: "token"}, "team/project")
	client.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("PRIVATE-TOKEN") != "token" {
			t.Errorf("PRIVATE-TOKEN = %q", r.Header.Get("PRIVATE-TOKEN"))
		}
		downloads[r.URL.Path]++
		if strings.HasSuffix(r.URL.Path, "/shot.png") {
			w.Header().Set("Content-Type", "image/png")
			w.Write([]byte("\x89PNG\r\n\x1a\ndata"))
			return
		}
		http.NotFound(w, r)
	}))

	store := &recordingMediaStore{}
	lo := logf.New(logf.Opts{Writer: io.Discard})
	manager := &Manager{media: store, lo: &lo}
	text := "before !![first](" + goodPath + ") ![missing](" + missingPath + ") ![again](" + goodPath + ") after"
	rewritten, media := manager.stageGitLabImages(context.Background(), client, "team/project", text, 77)

	want := "before !![first](/uploads/12345678-1234-1234-1234-123456789abc) " +
		"![missing](" + missingPath + ") " +
		"![again](/uploads/12345678-1234-1234-1234-123456789abc) after"
	if rewritten != want {
		t.Fatalf("rewritten = %q, want %q", rewritten, want)
	}
	if len(media) != 1 || len(store.uploads) != 1 {
		t.Fatalf("media = %v, uploads = %v", media, store.uploads)
	}
	upload := store.uploads[0]
	if upload.fileName != "shot.png" || upload.contentType != "image/png" || upload.uploadedBy != 77 {
		t.Fatalf("upload = %+v", upload)
	}
	if downloads["/api/v4/projects/team/project/uploads/secret/shot.png"] != 1 {
		t.Fatalf("downloads = %v, want the duplicate URL fetched once", downloads)
	}
}

func TestGitLabDownloadUploadFallsBackToWebPath(t *testing.T) {
	apiRequests := 0
	webRequests := 0
	client := newGitLabClient(Config{GitLabBaseURL: "http://gitlab.test", GitLabToken: "token"}, "team/project")
	client.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.EscapedPath() {
		case "/api/v4/projects/team%2Fproject/uploads/secret/shot.png":
			apiRequests++
			http.NotFound(w, r)
		case "/team/project/uploads/secret/shot.png":
			webRequests++
			if r.Header.Get("PRIVATE-TOKEN") != "token" {
				t.Errorf("PRIVATE-TOKEN = %q", r.Header.Get("PRIVATE-TOKEN"))
			}
			w.Header().Set("Content-Type", "image/png")
			w.Write([]byte("\x89PNG\r\n\x1a\nweb"))
		default:
			t.Errorf("unexpected request path %q", r.URL.EscapedPath())
		}
	}))

	download, err := client.downloadUpload(context.Background(), "team/project", "/uploads/secret/shot.png")
	if err != nil {
		t.Fatalf("downloadUpload: %v", err)
	}
	if apiRequests != 1 || webRequests != 1 || download.contentType != "image/png" || download.fileName != "shot.png" {
		t.Fatalf("api=%d web=%d download=%+v", apiRequests, webRequests, download)
	}
}

func TestGitLabDownloadUploadRejectsUnsafeInputAndType(t *testing.T) {
	client := newGitLabClient(Config{GitLabBaseURL: "http://gitlab.test", GitLabToken: "token"}, "team/project")
	for _, rawPath := range []string{
		"/uploads/secret/../secret",
		"/uploads/secret/nested/file.png",
		"/uploads/secret/file.png?download=1",
		"https://gitlab.test/uploads/secret/file.png",
	} {
		if _, err := client.downloadUpload(context.Background(), "team/project", rawPath); err == nil {
			t.Errorf("downloadUpload(%q) succeeded", rawPath)
		}
	}

	client.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Write([]byte("<svg></svg>"))
	}))
	if _, err := client.downloadUpload(context.Background(), "team/project", "/uploads/secret/file.svg"); err == nil {
		t.Fatal("SVG upload was accepted")
	}
}

func TestImportGitLabNoteStagesUploadWithSenderOwnership(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write([]byte("\x89PNG\r\n\x1a\nnote"))
	}))
	defer server.Close()

	store := &fakeWebhookConversationStore{uuid: "conversation-uuid", contactEmail: "alice@example.com"}
	mediaStore := &recordingMediaStore{}
	lo := logf.New(logf.Opts{Writer: io.Discard})
	manager := &Manager{
		convo: store,
		users: &fakeWebhookContactStore{},
		media: mediaStore,
		lo:    &lo,
	}
	cfg := Config{
		GitLabBaseURL: server.URL,
		GitLabToken:   "token",
		MailCustomer:  true,
	}
	mapping := models.GitLabIssue{Project: "team/project", IssueIID: 7, ConversationUUID: "conversation-uuid"}

	if err := manager.importGitLabNote(
		context.Background(),
		cfg,
		mapping,
		"bob",
		"![shot](/uploads/secret/shot.png)",
		"https://gitlab.test/note",
	); err != nil {
		t.Fatalf("importGitLabNote: %v", err)
	}

	if len(store.replies) != 1 || len(store.replies[0].media) != 1 {
		t.Fatalf("replies = %+v", store.replies)
	}
	if !strings.Contains(store.replies[0].content, "/uploads/12345678-1234-1234-1234-123456789abc") {
		t.Fatalf("content = %q, want staged inline image", store.replies[0].content)
	}
	if len(mediaStore.uploads) != 1 {
		t.Fatalf("uploads = %+v", mediaStore.uploads)
	}
	if mediaStore.uploads[0].uploadedBy != 1 {
		t.Fatalf("uploadedBy = %d, want actor ID 1", mediaStore.uploads[0].uploadedBy)
	}
}

func TestWriteGitLabIssueBodyStagesUploadWithActorOwnership(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write([]byte("\x89PNG\r\n\x1a\nissue"))
	}))
	defer server.Close()

	store := &fakeWebhookConversationStore{uuid: "conversation-uuid"}
	mediaStore := &recordingMediaStore{}
	lo := logf.New(logf.Opts{Writer: io.Discard})
	manager := &Manager{convo: store, media: mediaStore, lo: &lo}
	cfg := Config{GitLabBaseURL: server.URL, GitLabToken: "token"}
	issue := gitlabIssue{
		IID:         7,
		Description: "![shot](/uploads/secret/shot.png)",
		WebURL:      "https://gitlab.test/team/project/-/issues/7",
	}

	if _, err := manager.writeGitLabIssueBody(
		context.Background(),
		cfg,
		umodels.User{ID: 9},
		42,
		"conversation-uuid",
		"team/project",
		issue,
		true,
	); err != nil {
		t.Fatalf("writeGitLabIssueBody: %v", err)
	}

	if len(store.messages) != 1 || len(store.messageMedia) != 1 || len(store.messageMedia[0]) != 1 {
		t.Fatalf("messages = %v media = %v", store.messages, store.messageMedia)
	}
	if !strings.Contains(store.messages[0], "/uploads/12345678-1234-1234-1234-123456789abc") {
		t.Fatalf("content = %q, want staged inline image", store.messages[0])
	}
	if len(mediaStore.uploads) != 1 || mediaStore.uploads[0].uploadedBy != 9 {
		t.Fatalf("uploads = %+v, want uploadedBy 9", mediaStore.uploads)
	}
}
