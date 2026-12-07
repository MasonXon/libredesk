package integration

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func integrationTestHTTPClient(handler http.Handler) *http.Client {
	return &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, r)
		return recorder.Result(), nil
	})}
}

func TestGitLabListIssuesUsesOpenedPagination(t *testing.T) {
	pages := []string{}
	client := newGitLabClient(Config{GitLabBaseURL: "http://gitlab.test", GitLabToken: "token"}, "team/project")
	client.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		for key, want := range map[string]string{
			"state":    "opened",
			"scope":    "all",
			"order_by": "created_at",
			"sort":     "desc",
			"per_page": strconv.Itoa(gitlabPageSize),
		} {
			if got := query.Get(key); got != want {
				t.Errorf("%s = %q, want %q", key, got, want)
			}
		}

		page := query.Get("page")
		pages = append(pages, page)
		w.Header().Set("Content-Type", "application/json")
		if page == "1" {
			issues := make([]map[string]any, gitlabPageSize)
			for i := range issues {
				issues[i] = map[string]any{"iid": i + 1}
			}
			_ = json.NewEncoder(w).Encode(issues)
			return
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{{
			"iid":        101,
			"title":      "Second page",
			"created_at": "2026-12-01T10:00:00Z",
			"author":     map[string]any{"username": "alice", "name": "GitLab User"},
		}})
	}))

	issues, err := client.listIssues(context.Background(), "team/project")
	if err != nil {
		t.Fatalf("listIssues: %v", err)
	}
	if len(issues) != gitlabPageSize+1 {
		t.Fatalf("issues = %d, want %d", len(issues), gitlabPageSize+1)
	}
	if len(pages) != 2 || pages[0] != "1" || pages[1] != "2" {
		t.Fatalf("requested pages = %v, want [1 2]", pages)
	}
	if issues[gitlabPageSize].Author.Username != "alice" || issues[gitlabPageSize].CreatedAt.IsZero() {
		t.Fatalf("issue payload was not decoded: %+v", issues[gitlabPageSize])
	}
}

func TestGitLabUploadFile(t *testing.T) {
	client := newGitLabClient(Config{GitLabBaseURL: "http://gitlab.test", GitLabToken: "secret"}, "team/project")
	client.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if got, want := r.URL.EscapedPath(), "/api/v4/projects/team%2Fproject/uploads"; got != want {
			t.Errorf("path = %q, want %q", got, want)
		}
		if got := r.Header.Get("PRIVATE-TOKEN"); got != "secret" {
			t.Errorf("PRIVATE-TOKEN = %q, want secret", got)
		}

		file, header, err := r.FormFile("file")
		if err != nil {
			t.Fatalf("reading multipart file: %v", err)
		}
		defer file.Close()
		if header.Filename != "shot.png" {
			t.Errorf("filename = %q, want shot.png", header.Filename)
		}
		if got := header.Header.Get("Content-Type"); got != "image/png" {
			t.Errorf("content type = %q, want image/png", got)
		}
		content, err := io.ReadAll(file)
		if err != nil {
			t.Fatalf("reading file content: %v", err)
		}
		if string(content) != "png-bytes" {
			t.Errorf("content = %q, want png-bytes", content)
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"markdown": "![shot.png](/uploads/abc/shot.png)",
			"url":      "/uploads/abc/shot.png",
		})
	}))

	upload, err := client.uploadFile(context.Background(), "shot.png", "image/png", []byte("png-bytes"))
	if err != nil {
		t.Fatalf("uploadFile: %v", err)
	}
	if upload.Markdown != "![shot.png](/uploads/abc/shot.png)" {
		t.Fatalf("markdown = %q", upload.Markdown)
	}
	if upload.URL != "/uploads/abc/shot.png" {
		t.Fatalf("url = %q", upload.URL)
	}
}
