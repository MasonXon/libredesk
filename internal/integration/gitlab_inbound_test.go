package integration

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestConversationMarkerDetection(t *testing.T) {
	const uuid = "8f7e7f0e-1111-2222-3333-444455556666"
	body := "intro\n" + gitlabConversationMarker("CSGHub", uuid) + "\nbody"

	if !hasAnyConversationMarker(body, "CSGHub") {
		t.Fatal("marker was not detected")
	}
	if !hasConversationMarker(body, uuid, "CSGHub") {
		t.Fatal("marker did not match its conversation")
	}
	if hasConversationMarker(body, "another-conversation", "CSGHub") {
		t.Fatal("marker matched another conversation")
	}
	if hasAnyConversationMarker("plain issue body", "CSGHub") {
		t.Fatal("plain issue body was treated as outbound")
	}
}

func TestGitLabIssueWithinInboundWindow(t *testing.T) {
	since := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		name     string
		cfg      Config
		created  time.Time
		expected bool
	}{
		{
			name:     "baseline waits for the first enable",
			cfg:      Config{GitLabBaselineOnFirstRun: true},
			created:  since,
			expected: false,
		},
		{
			name:     "disabled baseline imports every issue",
			cfg:      Config{GitLabBaselineOnFirstRun: false, GitLabInboundSince: since},
			created:  since.Add(-24 * time.Hour),
			expected: true,
		},
		{
			name:     "issue before the boundary is skipped",
			cfg:      Config{GitLabBaselineOnFirstRun: true, GitLabInboundSince: since},
			created:  since.Add(-time.Second),
			expected: false,
		},
		{
			name:     "issue at the boundary is imported",
			cfg:      Config{GitLabBaselineOnFirstRun: true, GitLabInboundSince: since},
			created:  since,
			expected: true,
		},
		{
			name:     "issue after the boundary is imported",
			cfg:      Config{GitLabBaselineOnFirstRun: true, GitLabInboundSince: since},
			created:  since.Add(time.Minute),
			expected: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := gitlabIssueWithinInboundWindow(tc.cfg, tc.created); got != tc.expected {
				t.Fatalf("gitlabIssueWithinInboundWindow() = %v, want %v", got, tc.expected)
			}
		})
	}
}

func TestIsGitLabSourced(t *testing.T) {
	cases := []struct {
		name  string
		attrs map[string]any
		want  bool
	}{
		{name: "source", attrs: map[string]any{"source": "gitlab"}, want: true},
		{name: "issue URL", attrs: map[string]any{"gitlab_issue": "https://gitlab.com/team/project/-/issues/1"}, want: true},
		{name: "GitHub source", attrs: map[string]any{"source": "github"}, want: false},
		{name: "plain conversation", attrs: map[string]any{}, want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isGitLabSourced(tc.attrs); got != tc.want {
				t.Fatalf("isGitLabSourced() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestGitLabIssueNeedsImport(t *testing.T) {
	since := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		name  string
		issue gitlabIssue
		want  bool
	}{
		{
			name:  "normal issue",
			issue: gitlabIssue{IID: 1, Title: "Help", State: "opened", CreatedAt: since},
			want:  true,
		},
		{
			name:  "outbound issue",
			issue: gitlabIssue{IID: 2, Description: gitlabConversationMarker("CSGHub", "uuid"), State: "opened", CreatedAt: since},
			want:  false,
		},
		{
			name:  "issue before the first-run baseline",
			issue: gitlabIssue{IID: 3, State: "opened", CreatedAt: since.Add(-time.Minute)},
			want:  false,
		},
		{
			name:  "issue without an iid",
			issue: gitlabIssue{State: "opened", CreatedAt: since},
			want:  false,
		},
		{
			name:  "closed issue",
			issue: gitlabIssue{IID: 4, State: "closed", CreatedAt: since},
			want:  false,
		},
	}

	cfg := Config{GitLabBaselineOnFirstRun: true, GitLabInboundSince: since, BrandName: "CSGHub"}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := gitlabIssueNeedsImport(cfg, tc.issue); got != tc.want {
				t.Fatalf("gitlabIssueNeedsImport() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestGitLabNotesForImportHonoursCommentsSwitch(t *testing.T) {
	cases := []struct {
		name         string
		comments     bool
		wantNotes    int
		wantRequests int
	}{
		{name: "comments off keeps notes untouched", comments: false, wantNotes: 0, wantRequests: 0},
		{name: "comments on fetches notes", comments: true, wantNotes: 1, wantRequests: 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			requests := 0
			client := newGitLabClient(Config{GitLabBaseURL: "http://gitlab.test", GitLabToken: "token"}, "team/project")
			client.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests++
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`[{"id":42,"body":"hello","author":{"name":"Alice"}}]`))
			}))

			notes, err := gitlabNotesForImport(context.Background(), Config{GitLabSyncComments: tc.comments}, client, 1)
			if err != nil {
				t.Fatalf("gitlabNotesForImport: %v", err)
			}
			if len(notes) != tc.wantNotes || requests != tc.wantRequests {
				t.Fatalf("notes = %d, requests = %d, want notes = %d, requests = %d", len(notes), requests, tc.wantNotes, tc.wantRequests)
			}
		})
	}
}

func TestImportGitLabIssuesSkipsListingBeforeInboundStarts(t *testing.T) {
	cases := []struct {
		name string
		cfg  Config
	}{
		{
			name: "inbound is off",
			cfg:  Config{GitLabInboundEnabled: false, GitLabBaselineOnFirstRun: true},
		},
		{
			name: "baseline waits for the first enable",
			cfg:  Config{GitLabInboundEnabled: true, GitLabBaselineOnFirstRun: true},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			requests := 0
			client := newGitLabClient(Config{GitLabBaseURL: "http://gitlab.test", GitLabToken: "token"}, "team/project")
			client.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests++
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`[]`))
			}))

			(&Manager{}).importGitLabIssues(context.Background(), tc.cfg, client, "team/project")
			if requests != 0 {
				t.Fatalf("issue list requests = %d, want 0", requests)
			}
		})
	}
}

func TestGitLabIssueNeedsImportFiltersLabels(t *testing.T) {
	since := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		name   string
		filter []string
		labels []string
		want   bool
	}{
		{name: "no filter imports everything", filter: nil, labels: nil, want: true},
		{name: "matching label is imported", filter: []string{"bug"}, labels: []string{"docs", "Bug"}, want: true},
		{name: "one of several labels is enough", filter: []string{"bug", "urgent"}, labels: []string{"urgent"}, want: true},
		{name: "other labels are skipped", filter: []string{"bug"}, labels: []string{"docs"}, want: false},
		{name: "issue without labels is skipped", filter: []string{"bug"}, labels: nil, want: false},
	}

	cfg := Config{GitLabBaselineOnFirstRun: true, GitLabInboundSince: since, BrandName: "CSGHub"}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg.GitLabInboundLabels = tc.filter
			issue := gitlabIssue{IID: 1, Title: "Help", State: "opened", CreatedAt: since, Labels: tc.labels}
			if got := gitlabIssueNeedsImport(cfg, issue); got != tc.want {
				t.Fatalf("gitlabIssueNeedsImport() = %v, want %v", got, tc.want)
			}
		})
	}
}
