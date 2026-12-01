package integration

import (
	"context"
	"encoding/json"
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
