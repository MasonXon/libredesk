package integration

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/zerodha/logf"
)

func TestGitLabPingReadsProject(t *testing.T) {
	var gotPath, gotToken string
	client := newGitLabClient(Config{GitLabBaseURL: "http://gitlab.test", GitLabToken: "token"}, "team/project")
	client.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.EscapedPath()
		gotToken = r.Header.Get("PRIVATE-TOKEN")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":1}`))
	}))

	if err := client.ping(context.Background()); err != nil {
		t.Fatalf("ping returned an error: %v", err)
	}
	if want := "/api/v4/projects/team%2Fproject"; gotPath != want {
		t.Errorf("path = %q, want %q", gotPath, want)
	}
	if gotToken != "token" {
		t.Errorf("PRIVATE-TOKEN = %q, want %q", gotToken, "token")
	}
}

func TestGitLabPingPropagatesHTTPError(t *testing.T) {
	client := newGitLabClient(Config{GitLabBaseURL: "http://gitlab.test", GitLabToken: "token"}, "team/project")
	client.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))

	if err := client.ping(context.Background()); err == nil {
		t.Fatal("ping returned nil for a 404 response")
	}
}

func TestShouldLogConnectivity(t *testing.T) {
	now := time.Now()
	cases := []struct {
		name  string
		state connState
		want  bool
	}{
		{"first failure", connState{}, true},
		{"repeated inside the interval", connState{down: true, lastLog: now.Add(-time.Minute)}, false},
		{"repeated after the interval", connState{down: true, lastLog: now.Add(-connectivityLogInterval)}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := shouldLogConnectivity(tc.state, now); got != tc.want {
				t.Errorf("shouldLogConnectivity = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestGitLabReachableBeforeSyncPass(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v4/projects/team/project" {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))

	lo := logf.New(logf.Opts{Writer: io.Discard})
	m := &Manager{lo: &lo}
	cfg := Config{
		ID:            1,
		GitLabEnabled: true,
		GitLabBaseURL: srv.URL,
		GitLabToken:   "token",
		GitLabProjects: []string{
			"team/project",
		},
	}

	if !m.gitLabReachable(context.Background(), cfg) {
		t.Fatal("reachable instance reported as unreachable")
	}

	srv.Close()
	if m.gitLabReachable(context.Background(), cfg) {
		t.Fatal("closed instance reported as reachable")
	}
}
