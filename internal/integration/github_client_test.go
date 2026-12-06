package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"
)

func TestGitHubCreateIssueSendsTitleBodyAndLabels(t *testing.T) {
	client := &githubClient{c: &jsonClient{
		client: integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost || r.URL.Path != "/repos/acme/widgets/issues" {
				t.Errorf("request = %s %s", r.Method, r.URL.Path)
			}
			var payload struct {
				Title  string   `json:"title"`
				Body   string   `json:"body"`
				Labels []string `json:"labels"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Errorf("decoding request: %v", err)
			}
			if payload.Title != "Ticket title" || payload.Body != "Marker body" {
				t.Errorf("payload = %+v", payload)
			}
			if !slices.Equal(payload.Labels, []string{"bug", "support"}) {
				t.Errorf("labels = %v", payload.Labels)
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"number":   42,
				"html_url": "https://github.com/acme/widgets/issues/42",
				"state":    "open",
			})
		})),
		baseURL: "http://github.test",
	}}

	issue, err := client.createIssue(
		context.Background(),
		"acme/widgets",
		"Ticket title",
		"Marker body",
		[]string{"bug", "support"},
	)
	if err != nil {
		t.Fatalf("createIssue: %v", err)
	}
	if issue.Number != 42 || issue.HTMLURL != "https://github.com/acme/widgets/issues/42" {
		t.Fatalf("issue = %+v", issue)
	}
}

func TestNewGitHubClientUsesConfiguredBaseURL(t *testing.T) {
	client, err := newGitHubClient(Config{GitHubToken: "token", GitHubBaseURL: "https://ghe.example.com/api/v3"})
	if err != nil {
		t.Fatalf("newGitHubClient: %v", err)
	}
	if client.c.baseURL != "https://ghe.example.com/api/v3" {
		t.Fatalf("baseURL = %q, want the configured GitHub Enterprise API root", client.c.baseURL)
	}

	client, err = newGitHubClient(Config{GitHubToken: "token"})
	if err != nil {
		t.Fatalf("newGitHubClient default: %v", err)
	}
	if client.c.baseURL != gitHubAPIBaseURL {
		t.Fatalf("baseURL = %q, want %q", client.c.baseURL, gitHubAPIBaseURL)
	}
}
