package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
)

func TestScionListIssuesUsesBearerAndPages(t *testing.T) {
	client, err := newScionClient(Config{ScionBaseURL: "http://scion.test", ScionToken: "scn_pat_x"}, "team/project")
	if err != nil {
		t.Fatalf("newScionClient: %v", err)
	}
	pages := []string{}
	client.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.EscapedPath(), "/api/v1/repos/team/project/-/issues"; got != want {
			t.Errorf("path = %q, want %q", got, want)
		}
		if got, want := r.Header.Get("Authorization"), "Bearer scn_pat_x"; got != want {
			t.Errorf("Authorization = %q, want %q", got, want)
		}
		query := r.URL.Query()
		if got := query.Get("state"); got != "open" {
			t.Errorf("state = %q, want open", got)
		}
		if got := query.Get("pageSize"); got != strconv.Itoa(scionPageSize) {
			t.Errorf("pageSize = %q, want %d", got, scionPageSize)
		}
		pages = append(pages, query.Get("pageToken"))
		w.Header().Set("Content-Type", "application/json")
		if query.Get("pageToken") == "" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"issues": []map[string]any{{
					"number":      1,
					"title":       "First",
					"body":        "Body",
					"author":      "alice",
					"state":       "open",
					"labels":      []string{"bug"},
					"createdAtMs": 1767225600000,
				}},
				"nextPageToken": "next",
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issues": []map[string]any{{
				"number": 2,
				"title":  "Second",
				"state":  "open",
			}},
		})
	}))

	issues, err := client.listIssues(context.Background())
	if err != nil {
		t.Fatalf("listIssues: %v", err)
	}
	if len(issues) != 2 {
		t.Fatalf("issues = %d, want 2", len(issues))
	}
	if len(pages) != 2 || pages[0] != "" || pages[1] != "next" {
		t.Fatalf("requested page tokens = %v, want [\"\" next]", pages)
	}
	if issues[0].Author != "alice" || issues[0].created().IsZero() || issues[0].Labels[0] != "bug" {
		t.Fatalf("issue payload was not decoded: %+v", issues[0])
	}
}

func TestScionDecodesProtoJSON(t *testing.T) {
	// Scion serialises 64-bit integers as strings and enums as names.
	payload := `{
		"issues": [{
			"number": "12",
			"title": "Proto",
			"body": "Body",
			"author": {"name": "alice"},
			"state": "ISSUE_STATE_CLOSED",
			"labels": [{"name": "bug"}, "ui"],
			"createdAtMs": "1767225600000",
			"updatedAtMs": "1767225600001",
			"closedAtMs": "1767225600002"
		}],
		"totalCount": "1"
	}`
	var list scionIssueList
	if err := json.Unmarshal([]byte(payload), &list); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(list.Issues) != 1 {
		t.Fatalf("issues = %d, want 1", len(list.Issues))
	}
	issue := list.Issues[0]
	if issue.Number != 12 || issue.State != "closed" || issue.Author != "alice" {
		t.Fatalf("issue = %+v", issue)
	}
	if len(issue.Labels) != 2 || issue.Labels[0] != "bug" || issue.Labels[1] != "ui" {
		t.Fatalf("labels = %v", issue.Labels)
	}
	if issue.CreatedAtMs != 1767225600000 || issue.UpdatedAtMs != 1767225600001 || issue.CreatedAtMs <= 0 {
		t.Fatalf("timestamps = %d/%d", issue.CreatedAtMs, issue.UpdatedAtMs)
	}

	var comment scionCommentList
	if err := json.Unmarshal([]byte(`{"comments":[{"id":"9","body":"hi","author":"bob","createdAtMs":"1"}]}`), &comment); err != nil {
		t.Fatalf("comment unmarshal: %v", err)
	}
	if comment.Comments[0].ID != 9 || comment.Comments[0].Author != "bob" {
		t.Fatalf("comment = %+v", comment.Comments[0])
	}
}

func TestScionCreateIssueAndComment(t *testing.T) {
	client, err := newScionClient(Config{ScionBaseURL: "http://scion.test", ScionToken: "token", BrandName: "CSGHub"}, "team/project")
	if err != nil {
		t.Fatalf("newScionClient: %v", err)
	}
	var createBody, commentBody map[string]any
	client.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/repos/team/project":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"repo": map[string]any{"name": "team/project"},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/repos/team/project/-/issues":
			_ = json.NewDecoder(r.Body).Decode(&createBody)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"issue": map[string]any{"number": 7, "title": createBody["title"], "state": "open"},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/repos/team/project/-/issues/7/comments":
			_ = json.NewDecoder(r.Body).Decode(&commentBody)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"comment": map[string]any{"id": 3, "body": commentBody["body"]}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))

	issue, err := client.createIssue(context.Background(), "Title", "Body", []string{"bug"})
	if err != nil {
		t.Fatalf("createIssue: %v", err)
	}
	if issue.Number != 7 || createBody["body"] != "Body" {
		t.Fatalf("created issue = %+v, body = %+v", issue, createBody)
	}
	labels, ok := createBody["labels"].([]any)
	if !ok || len(labels) != 1 || labels[0] != "bug" {
		t.Fatalf("labels = %#v, want [bug]", createBody["labels"])
	}
	if want := "http://scion.test/team/project/issues/7"; client.issueURL(7) != want {
		t.Errorf("issueURL = %q, want %q", client.issueURL(7), want)
	}

	if err := client.createComment(context.Background(), 7, "hello"); err != nil {
		t.Fatalf("createComment: %v", err)
	}
	if commentBody["body"] != "hello" {
		t.Fatalf("comment body = %#v", commentBody["body"])
	}
}

func TestScionCreateIssueRejectsMissingRepository(t *testing.T) {
	client, err := newScionClient(Config{ScionBaseURL: "http://scion.test", ScionToken: "token"}, "team/missing")
	if err != nil {
		t.Fatalf("newScionClient: %v", err)
	}
	posted := false
	client.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posted = true
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":"NOT_FOUND","message":"repository not found"}}`))
	}))

	_, err = client.createIssue(context.Background(), "Title", "Body", nil)
	if err == nil {
		t.Fatal("createIssue accepted a missing repository")
	}
	if !createRejected(err) {
		t.Fatalf("createRejected(%v) = false, want true", err)
	}
	if posted {
		t.Fatal("createIssue posted an issue after the repository check failed")
	}
}

func TestScionCreateIssuePreflightServerError(t *testing.T) {
	client, err := newScionClient(Config{ScionBaseURL: "http://scion.test", ScionToken: "token", BrandName: "CSGHub"}, "team/project")
	if err != nil {
		t.Fatalf("newScionClient: %v", err)
	}
	posted := false
	client.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posted = true
		}
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"error":{"code":"UNAVAILABLE","message":"try again"}}`))
	}))

	_, err = client.createIssue(context.Background(), "Title", "Body", nil)
	if err == nil {
		t.Fatal("createIssue succeeded while the repository check failed")
	}
	if posted {
		t.Fatal("createIssue posted an issue after the repository check failed")
	}
	if createRejected(err) {
		t.Fatalf("createRejected(%v) = true, want false for a 5xx preflight failure", err)
	}
}

func TestScionValidateCachesSuccess(t *testing.T) {
	client, err := newScionClient(Config{ScionBaseURL: "http://scion.test", ScionToken: "token", BrandName: "CSGHub"}, "team/project")
	if err != nil {
		t.Fatalf("newScionClient: %v", err)
	}
	gets, posts := 0, 0
	client.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/repos/team/project":
			gets++
			_ = json.NewEncoder(w).Encode(map[string]any{"repo": map[string]any{"name": "team/project"}})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/repos/team/project/-/issues":
			posts++
			_ = json.NewEncoder(w).Encode(map[string]any{"issue": map[string]any{"number": 7}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))

	for i := 0; i < 2; i++ {
		if _, err := client.createIssue(context.Background(), "Title", "Body", nil); err != nil {
			t.Fatalf("createIssue %d: %v", i, err)
		}
	}
	if gets != 1 || posts != 2 {
		t.Fatalf("requests = %d GET, %d POST, want 1 GET and 2 POST", gets, posts)
	}
}

func TestScionValidateRetriesAfterFailure(t *testing.T) {
	client, err := newScionClient(Config{ScionBaseURL: "http://scion.test", ScionToken: "token", BrandName: "CSGHub"}, "team/project")
	if err != nil {
		t.Fatalf("newScionClient: %v", err)
	}
	gets, posts := 0, 0
	client.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/repos/team/project":
			gets++
			if gets == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"repo": map[string]any{"name": "team/project"}})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/repos/team/project/-/issues":
			posts++
			_ = json.NewEncoder(w).Encode(map[string]any{"issue": map[string]any{"number": 7}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))

	if _, err := client.createIssue(context.Background(), "Title", "Body", nil); err == nil {
		t.Fatal("createIssue succeeded while the repository check failed")
	}
	if _, err := client.createIssue(context.Background(), "Title", "Body", nil); err != nil {
		t.Fatalf("createIssue after recovery: %v", err)
	}
	if gets != 2 || posts != 1 {
		t.Fatalf("requests = %d GET, %d POST, want 2 GET and 1 POST", gets, posts)
	}
}

func TestScionValidatePersonalRepositoryPath(t *testing.T) {
	client, err := newScionClient(Config{ScionBaseURL: "http://scion.test", ScionToken: "token"}, "user/alice/app")
	if err != nil {
		t.Fatalf("newScionClient: %v", err)
	}
	var path string
	client.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.EscapedPath()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"repo":{"name":"user/alice/app"}}`))
	}))

	if err := client.validate(context.Background()); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if want := "/api/v1/repos/user/alice/app"; path != want {
		t.Fatalf("path = %q, want %q", path, want)
	}
}

// TestScionOrganizationScope covers issues owned directly by an organization:
// the REST path is /orgs/{org}/-, not /repos/{repo}/-.
func TestScionOrganizationScope(t *testing.T) {
	client, err := newScionClient(Config{ScionBaseURL: "http://scion.test", ScionToken: "token"}, "orgs/OpenCSG/csghub")
	if err != nil {
		t.Fatalf("newScionClient: %v", err)
	}
	var paths []string
	client.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/orgs/OpenCSG/csghub/-/issues":
			_ = json.NewEncoder(w).Encode(map[string]any{"issues": []any{}})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/orgs/OpenCSG/csghub/-/issues":
			_ = json.NewEncoder(w).Encode(map[string]any{"issue": map[string]any{"number": 7}})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/orgs/OpenCSG/csghub/-/issues/7/comments":
			_ = json.NewEncoder(w).Encode(map[string]any{"comment": map[string]any{"id": 3}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))

	if _, err := client.createIssue(context.Background(), "Title", "Body", nil); err != nil {
		t.Fatalf("createIssue: %v", err)
	}
	if err := client.createComment(context.Background(), 7, "hello"); err != nil {
		t.Fatalf("createComment: %v", err)
	}
	want := []string{
		"/api/v1/orgs/OpenCSG/csghub/-/issues",
		"/api/v1/orgs/OpenCSG/csghub/-/issues",
		"/api/v1/orgs/OpenCSG/csghub/-/issues/7/comments",
	}
	if len(paths) != len(want) {
		t.Fatalf("paths = %v, want %v", paths, want)
	}
	for i := range want {
		if paths[i] != want[i] {
			t.Fatalf("paths = %v, want %v", paths, want)
		}
	}
}

// TestScionPingUsesIssuesForOrganizations covers the connectivity probe: the
// bare organization path is not a REST resource, its issues are.
func TestScionPingUsesIssuesForOrganizations(t *testing.T) {
	client, err := newScionClient(Config{ScionBaseURL: "http://scion.test", ScionToken: "token"}, "orgs/OpenCSG/csghub")
	if err != nil {
		t.Fatalf("newScionClient: %v", err)
	}
	var path, size string
	client.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, size = r.URL.Path, r.URL.Query().Get("pageSize")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"issues":[]}`))
	}))

	if err := client.ping(context.Background()); err != nil {
		t.Fatalf("ping: %v", err)
	}
	if path != "/api/v1/orgs/OpenCSG/csghub/-/issues" || size != "1" {
		t.Fatalf("ping request = %s?pageSize=%s", path, size)
	}
}

func TestNormalizeScionScope(t *testing.T) {
	cases := map[string]string{
		"org:OpenCSG/csghub":   "orgs/OpenCSG/csghub",
		"org:OpenCSG/csghub/":  "orgs/OpenCSG/csghub",
		"orgs/OpenCSG/csghub":  "orgs/OpenCSG/csghub",
		"orgs/OpenCSG/csghub/": "orgs/OpenCSG/csghub",
		"acme/widgets":         "acme/widgets",
		"":                     "",
	}
	for scope, want := range cases {
		if got := normalizeScionScope(scope); got != want {
			t.Errorf("normalizeScionScope(%q) = %q, want %q", scope, got, want)
		}
	}
}

func TestScionIssueURLFollowsWebRoutes(t *testing.T) {
	cases := []struct {
		repo string
		want string
	}{
		{"team/project", "http://scion.test/team/project/issues/3"},
		{"user/alice/app", "http://scion.test/alice/app/issues/3"},
		{"acme/dept/app", "http://scion.test/acme/dept/app/issues/3"},
		{"admin/app", "http://scion.test/src/admin/app/issues/3"},
		{"orgs/OpenCSG/csghub", "http://scion.test/orgs/OpenCSG/csghub/issues/3"},
		{"org:OpenCSG/csghub", "http://scion.test/orgs/OpenCSG/csghub/issues/3"},
		{"user/orgs/team/app", "http://scion.test/src/orgs/team/app/issues/3"},
		{"team/my app", "http://scion.test/team/my%20app/issues/3"},
	}
	for _, tc := range cases {
		client, err := newScionClient(Config{ScionBaseURL: "http://scion.test/api/v1/", ScionToken: "token"}, tc.repo)
		if err != nil {
			t.Fatalf("newScionClient(%q): %v", tc.repo, err)
		}
		if got := client.issueURL(3); got != tc.want {
			t.Errorf("issueURL(%q) = %q, want %q", tc.repo, got, tc.want)
		}
	}
}

func TestScionAddIssueLabelsMerges(t *testing.T) {
	client, err := newScionClient(Config{ScionBaseURL: "http://scion.test", ScionToken: "token", BrandName: "CSGHub"}, "team/project")
	if err != nil {
		t.Fatalf("newScionClient: %v", err)
	}
	var method, path string
	var body map[string]any
	client.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"issue":{"number":7}}`))
	}))

	if err := client.addIssueLabels(context.Background(), 7, []string{"bug", "ui"}); err != nil {
		t.Fatalf("addIssueLabels: %v", err)
	}
	if method != http.MethodPatch || path != "/api/v1/repos/team/project/-/issues/7" {
		t.Fatalf("request = %s %s", method, path)
	}
	labels, ok := body["addLabels"].([]any)
	if !ok || len(labels) != 2 || labels[0] != "bug" || labels[1] != "ui" {
		t.Fatalf("addLabels = %#v", body["addLabels"])
	}
	if _, replaced := body["labels"]; replaced {
		t.Fatalf("labels replacement must not be sent: %#v", body)
	}
}

func TestScionListCommentsSortsByID(t *testing.T) {
	client, err := newScionClient(Config{ScionBaseURL: "http://scion.test", ScionToken: "token", BrandName: "CSGHub"}, "team/project")
	if err != nil {
		t.Fatalf("newScionClient: %v", err)
	}
	client.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"comments": []map[string]any{
				{"id": 9, "body": "later"},
				{"id": 4, "body": "earlier"},
			},
		})
	}))

	comments, err := client.listComments(context.Background(), 1)
	if err != nil {
		t.Fatalf("listComments: %v", err)
	}
	if len(comments) != 2 || comments[0].ID != 4 || comments[1].ID != 9 {
		t.Fatalf("comments = %+v, want ascending ids", comments)
	}
}

func TestScionFindIssueByConversationVerifiesMarker(t *testing.T) {
	client, err := newScionClient(Config{ScionBaseURL: "http://scion.test", ScionToken: "token", BrandName: "CSGHub"}, "team/project")
	if err != nil {
		t.Fatalf("newScionClient: %v", err)
	}
	client.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("query"); got != "conv-uuid" {
			t.Errorf("query = %q, want conv-uuid", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issues": []map[string]any{
				{"number": 1, "body": "unrelated match"},
				{"number": 2, "body": scionConversationMarker("CSGHub", "conv-uuid")},
			},
		})
	}))

	issue, err := client.findIssueByConversation(context.Background(), "conv-uuid")
	if err != nil {
		t.Fatalf("findIssueByConversation: %v", err)
	}
	if issue == nil || issue.Number != 2 {
		t.Fatalf("issue = %+v, want #2", issue)
	}
}

func TestScionAttachmentPath(t *testing.T) {
	cases := []struct {
		name   string
		rawURL string
		want   string
		wantOK bool
	}{
		{
			name:   "relative attachment keeps query and drops fragment",
			rawURL: "/hub/v1/attachments/image_1.png?download=1#preview",
			want:   "/hub/v1/attachments/image_1.png?download=1",
			wantOK: true,
		},
		{
			name:   "absolute URL ignores its host",
			rawURL: "https://other.example/hub/v1/attachments/image-1.webp",
			want:   "/hub/v1/attachments/image-1.webp",
			wantOK: true,
		},
		{
			name:   "repository scoped attachment",
			rawURL: "/hub/v1/attachments/OpenCSG/csghub/csghub-portal/b0a711bd3a9441cd0418809827b11cd7/paste-20261223-095412.png",
			want:   "/hub/v1/attachments/OpenCSG/csghub/csghub-portal/b0a711bd3a9441cd0418809827b11cd7/paste-20261223-095412.png",
			wantOK: true,
		},
		{
			name:   "escaped file name keeps encoding",
			rawURL: "/hub/v1/attachments/team/repo/hash/Screen%20Shot.png",
			want:   "/hub/v1/attachments/team/repo/hash/Screen%20Shot.png",
			wantOK: true,
		},
		{
			name:   "plus in file name",
			rawURL: "/hub/v1/attachments/team/repo/hash/a+b.png",
			want:   "/hub/v1/attachments/team/repo/hash/a+b.png",
			wantOK: true,
		},
		{name: "empty id", rawURL: "/hub/v1/attachments/"},
		{name: "empty segment", rawURL: "/hub/v1/attachments/team//file.png"},
		{name: "parent segment", rawURL: "/hub/v1/attachments/.."},
		{name: "nested parent segment", rawURL: "/hub/v1/attachments/team/../file.png"},
		{name: "encoded parent segment", rawURL: "/hub/v1/attachments/team/%2e%2e/file.png"},
		{name: "double encoded parent segment", rawURL: "/hub/v1/attachments/team/%252e%252e/file.png"},
		{name: "escaped slash", rawURL: "/hub/v1/attachments/a%2Fb"},
		{name: "escaped backslash", rawURL: "/hub/v1/attachments/a%5Cb"},
		{name: "control character", rawURL: "/hub/v1/attachments/a%00b"},
		{name: "encoded prefix", rawURL: "/hub/v1/att%61chments/a"},
		{name: "different prefix", rawURL: "/api/v1/attachments/a"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := scionAttachmentPath(tc.rawURL)
			if got != tc.want || ok != tc.wantOK {
				t.Fatalf("scionAttachmentPath(%q) = %q, %v; want %q, %v", tc.rawURL, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

func TestScionDownloadAttachmentUsesConfiguredBaseAndBearer(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\nattachment")
	client, err := newScionClient(Config{ScionBaseURL: "http://scion.test", ScionToken: "token", BrandName: "CSGHub"}, "team/project")
	if err != nil {
		t.Fatalf("newScionClient: %v", err)
	}
	requests := 0
	client.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if got, want := r.Host, "scion.test"; got != want {
			t.Errorf("Host = %q, want configured base host %q", got, want)
		}
		if got, want := r.URL.EscapedPath(), "/hub/v1/attachments/OpenCSG/csghub/csghub-portal/b0a711bd3a9441cd0418809827b11cd7/paste-20261223-095412.png"; got != want {
			t.Errorf("path = %q, want %q", got, want)
		}
		if got, want := r.URL.RawQuery, "download=1"; got != want {
			t.Errorf("query = %q, want %q", got, want)
		}
		if got, want := r.Header.Get("Authorization"), "Bearer token"; got != want {
			t.Errorf("Authorization = %q, want %q", got, want)
		}
		if got, want := r.Header.Get("Accept"), "image/*"; got != want {
			t.Errorf("Accept = %q, want %q", got, want)
		}
		w.Header().Set("Content-Disposition", `inline; filename="shot.png"`)
		w.Write(png)
	}))

	path, ok := scionAttachmentPath("https://scion.opencsg.com/hub/v1/attachments/OpenCSG/csghub/csghub-portal/b0a711bd3a9441cd0418809827b11cd7/paste-20261223-095412.png?download=1#preview")
	if !ok {
		t.Fatal("absolute Scion attachment URL was rejected")
	}
	attachment, err := client.downloadAttachment(context.Background(), path)
	if err != nil {
		t.Fatalf("downloadAttachment: %v", err)
	}
	if requests != 1 || attachment.fileName != "shot.png" || attachment.contentType != "image/png" ||
		string(attachment.data) != string(png) {
		t.Fatalf("requests = %d, attachment = %+v", requests, attachment)
	}
}

func TestScionDownloadAttachmentDefaultsFileName(t *testing.T) {
	client, err := newScionClient(Config{ScionBaseURL: "http://scion.test", ScionToken: "token", BrandName: "CSGHub"}, "team/project")
	if err != nil {
		t.Fatalf("newScionClient: %v", err)
	}
	client.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("\x89PNG\r\n\x1a\nattachment"))
	}))

	attachment, err := client.downloadAttachment(context.Background(), "/hub/v1/attachments/image")
	if err != nil {
		t.Fatalf("downloadAttachment: %v", err)
	}
	if attachment.fileName != "attachment.png" {
		t.Fatalf("fileName = %q, want attachment.png", attachment.fileName)
	}
}

func TestScionDownloadAttachmentReportsHTTPStatus(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusNotFound} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			client, err := newScionClient(Config{ScionBaseURL: "http://scion.test", ScionToken: "token", BrandName: "CSGHub"}, "team/project")
			if err != nil {
				t.Fatalf("newScionClient: %v", err)
			}
			client.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "attachment unavailable", status)
			}))

			_, err = client.downloadAttachment(context.Background(), "/hub/v1/attachments/image")
			if got := httpStatus(err); got != status {
				t.Fatalf("httpStatus(%v) = %d, want %d", err, got, status)
			}
		})
	}
}

func TestScionDownloadAttachmentEnforcesLimitAndImageTypes(t *testing.T) {
	client, err := newScionClient(Config{ScionBaseURL: "http://scion.test", ScionToken: "token", BrandName: "CSGHub"}, "team/project")
	if err != nil {
		t.Fatalf("newScionClient: %v", err)
	}

	data := make([]byte, scionMaxAttachmentBytes+1)
	copy(data, []byte("\x89PNG\r\n\x1a\n"))
	client.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(data)
	}))
	if _, err := client.downloadAttachment(context.Background(), "/hub/v1/attachments/too-large"); err == nil {
		t.Fatal("attachment over 10 MiB was accepted")
	}

	for name, body := range map[string]string{
		"svg":  `<svg xmlns="http://www.w3.org/2000/svg"></svg>`,
		"text": "not an image",
	} {
		t.Run(name, func(t *testing.T) {
			client.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "image/png")
				w.Write([]byte(body))
			}))
			if _, err := client.downloadAttachment(context.Background(), "/hub/v1/attachments/file"); err == nil {
				t.Fatalf("%s attachment was accepted", name)
			}
		})
	}
}
