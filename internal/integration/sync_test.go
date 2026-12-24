package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/abhinavxd/libredesk/internal/attachment"
	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/integration/models"
	mmodels "github.com/abhinavxd/libredesk/internal/media/models"
)

func TestGitLabIssueLinked(t *testing.T) {
	cases := []struct {
		name  string
		issue *models.GitLabIssue
		want  bool
	}{
		{name: "no mapping", issue: nil, want: false},
		{name: "pending claim is not linked", issue: &models.GitLabIssue{IssueIID: 0}, want: false},
		{name: "linked issue", issue: &models.GitLabIssue{IssueIID: 12}, want: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := gitlabIssueLinked(tc.issue); got != tc.want {
				t.Fatalf("gitlabIssueLinked() = %v, want %v", got, tc.want)
			}
		})
	}
}

// A conversation that already carries a mapping must not be adopted again on
// every event: adoption re-reads the notes and could revive a stale URL.
func TestGitLabNeedsAttrAdoptionOnlyWithoutMapping(t *testing.T) {
	const url = "https://gitlab.example.com/team/project/-/issues/7"

	cases := []struct {
		name     string
		issue    *models.GitLabIssue
		issueURL string
		want     bool
	}{
		{name: "linked issue is never re-adopted", issue: &models.GitLabIssue{IssueIID: 7}, issueURL: url, want: false},
		{name: "pending claim is recovered by token", issue: &models.GitLabIssue{IssueIID: 0, ClaimToken: "t"}, issueURL: url, want: false},
		{name: "no mapping and an issue URL adopts", issue: nil, issueURL: url, want: true},
		{name: "no mapping and no URL does nothing", issue: nil, want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := gitlabNeedsAttrAdoption(tc.issue, tc.issueURL); got != tc.want {
				t.Fatalf("gitlabNeedsAttrAdoption() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestGitLabConversationSourced(t *testing.T) {
	cfg := Config{
		GitLabBaseURL:  "https://gitlab.example.com",
		GitLabProjects: []string{"team/project"},
	}
	const project = "team/project"

	cases := []struct {
		name     string
		attrs    map[string]any
		issueURL string
		want     bool
	}{
		{name: "imported conversation", attrs: map[string]any{"source": "gitlab"}, want: true},
		{
			name:     "issue in the configured project",
			issueURL: "https://gitlab.example.com/team/project/-/issues/7",
			want:     true,
		},
		{
			name:     "issue in a project the admin replaced",
			issueURL: "https://gitlab.example.com/old/project/-/issues/4428",
			want:     false,
		},
		{name: "no source and no issue", want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := gitlabConversationSourced(cfg, project, tc.attrs, tc.issueURL); got != tc.want {
				t.Fatalf("gitlabConversationSourced() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestGitLabTargetProject(t *testing.T) {
	cfg := Config{
		GitLabProjects:        []string{"team/project"},
		GitLabOutboundProject: "team/project",
	}

	cases := []struct {
		name    string
		mapping *models.GitLabIssue
		want    string
	}{
		{name: "no mapping uses the outbound project", want: "team/project"},
		{
			name:    "pending claim follows the outbound project even from another project",
			mapping: &models.GitLabIssue{IssueIID: 0, Project: "old/project", ClaimToken: "t"},
			want:    "team/project",
		},
		{
			name:    "linked issue stays in its configured project",
			mapping: &models.GitLabIssue{IssueIID: 7, Project: "team/project"},
			want:    "team/project",
		},
		{
			name:    "linked issue in a removed project is skipped",
			mapping: &models.GitLabIssue{IssueIID: 7, Project: "old/project"},
			want:    "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := gitLabTargetProject(cfg, tc.mapping); got != tc.want {
				t.Fatalf("gitLabTargetProject() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestGitLabIssueDescriptionCarriesMarker(t *testing.T) {
	conv := cmodels.Conversation{UUID: "8f7e7f0e-1111-2222-3333-444455556666", ReferenceNumber: "ABC123"}
	description := gitlabIssueDescription(conv, "https://desk.example.com", "退款申请", "客户正文", "CSGHub", false)

	if !hasGitLabConversationMarker(description, conv.UUID, "CSGHub") {
		t.Fatalf("description does not carry the conversation marker:\n%s", description)
	}
	if !strings.Contains(description, "客户正文") {
		t.Fatalf("description does not carry the body:\n%s", description)
	}
	if !strings.Contains(description, "/inboxes/all/conversation/"+conv.UUID) {
		t.Fatalf("description does not link the conversation:\n%s", description)
	}
}

// The redaction notice used to be unconditional, so issues claimed customer
// data was redacted on instances that never enabled redaction.
func TestGitLabIssueDescriptionRedactionNoticeFollowsConfig(t *testing.T) {
	conv := cmodels.Conversation{UUID: "8f7e7f0e-1111-2222-3333-444455556666", ReferenceNumber: "ABC123"}

	off := gitlabIssueDescription(conv, "https://desk.example.com", "退款申请", "客户正文", "CSGHub", false)
	if strings.Contains(off, "已脱敏") {
		t.Fatalf("description claims redaction with redaction off:\n%s", off)
	}
	if !strings.Contains(off, "请通过工单系统回复客户") {
		t.Fatalf("description lost the reply instruction:\n%s", off)
	}

	on := gitlabIssueDescription(conv, "https://desk.example.com", "退款申请", "客户正文", "CSGHub", true)
	if !strings.Contains(on, "客户联系方式与敏感信息已脱敏") {
		t.Fatalf("description does not mention redaction with redaction on:\n%s", on)
	}
}

func TestHasGitLabConversationMarker(t *testing.T) {
	const uuid = "8f7e7f0e-1111-2222-3333-444455556666"

	cases := []struct {
		name        string
		description string
		want        bool
	}{
		{name: "marker at the start", description: gitlabConversationMarker("CSGHub", uuid) + "\n\nbody", want: true},
		{name: "marker inside a larger description", description: "intro\n" + gitlabConversationMarker("CSGHub", uuid) + "\nbody", want: true},
		{name: "another conversation", description: gitlabConversationMarker("CSGHub", "other") + "\nbody", want: false},
		{name: "no marker", description: "body", want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := hasGitLabConversationMarker(tc.description, uuid, "CSGHub"); got != tc.want {
				t.Fatalf("hasGitLabConversationMarker() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestFirstIncomingMessageKeepsImageOnlyMessage(t *testing.T) {
	messages := []cmodels.Message{
		{Type: cmodels.MessageOutgoing, Content: "agent reply"},
		{Type: cmodels.MessageIncoming, Private: true, Content: "internal note"},
		{Type: cmodels.MessageIncoming, Content: "<p><img src=\"cid:shot\"></p>"},
		{Type: cmodels.MessageIncoming, Content: "later message"},
	}

	message := firstIncomingMessage(messages)
	if message == nil {
		t.Fatal("firstIncomingMessage returned nil")
	}
	if message.Content != "<p><img src=\"cid:shot\"></p>" {
		t.Fatalf("selected message = %q, want the image-only incoming message", message.Content)
	}
}

func TestMessageTextDropsImageOnlyMarkup(t *testing.T) {
	message := &cmodels.Message{
		ContentType: cmodels.ContentTypeHTML,
		Content:     `<p><img src="cid:ldsk-abc"></p>`,
	}
	if got := messageText(message); got != "" {
		t.Fatalf("messageText() = %q, want empty text", got)
	}

	message.TextContent = "see screenshot"
	if got := messageText(message); got != "see screenshot" {
		t.Fatalf("messageText() = %q, want stored text", got)
	}
}

func TestJoinIssueImages(t *testing.T) {
	cases := []struct {
		name   string
		body   string
		images []string
		want   string
	}{
		{name: "no images trims the body", body: "  hello \n", want: "hello"},
		{name: "images without text replace the placeholder", images: []string{"![a](u1)"}, want: "![a](u1)"},
		{
			name:   "images follow the text",
			body:   "hello",
			images: []string{"![a](u1)", "![b](u2)"},
			want:   "hello\n\n![a](u1)\n\n![b](u2)",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := joinIssueImages(tc.body, tc.images); got != tc.want {
				t.Fatalf("joinIssueImages() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestIsIssueImage(t *testing.T) {
	cases := []struct {
		contentType string
		want        bool
	}{
		{contentType: "image/png", want: true},
		{contentType: "IMAGE/JPEG; name=shot.jpg", want: true},
		{contentType: "image/svg+xml", want: true},
		{contentType: "application/pdf", want: false},
		{contentType: "", want: false},
	}

	for _, tc := range cases {
		if got := isIssueImage(tc.contentType); got != tc.want {
			t.Errorf("isIssueImage(%q) = %v, want %v", tc.contentType, got, tc.want)
		}
	}
}

type fakeMediaStore map[string][]byte

func (f fakeMediaStore) GetBlob(name string) ([]byte, error) {
	return f[name], nil
}

func (f fakeMediaStore) UploadInlineImage(fileName, contentType string, _ []byte, _ int) (mmodels.Media, error) {
	return mmodels.Media{Filename: fileName, ContentType: contentType}, nil
}

func TestUploadGitLabIssueImages(t *testing.T) {
	uploads := 0
	client := newGitLabClient(Config{GitLabBaseURL: "http://gitlab.test", GitLabToken: "token"}, "team/project")
	client.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uploads++
		if _, _, err := r.FormFile("file"); err != nil {
			t.Fatalf("reading multipart file: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"markdown": "![shot.png](/uploads/abc/shot.png)",
		})
	}))

	manager := &Manager{media: fakeMediaStore{
		"image-uuid": []byte("png-bytes"),
	}}
	message := &cmodels.Message{
		ConversationUUID: "conversation-uuid",
		Attachments: attachment.Attachments{
			{UUID: "image-uuid", Name: "shot.png", ContentType: "image/png"},
			{UUID: "file-uuid", Name: "log.txt", ContentType: "text/plain"},
		},
	}

	images := manager.uploadGitLabIssueImages(context.Background(), client, message)
	if uploads != 1 {
		t.Fatalf("uploads = %d, want 1", uploads)
	}
	if len(images) != 1 || images[0] != "![shot.png](/uploads/abc/shot.png)" {
		t.Fatalf("images = %v", images)
	}
}
