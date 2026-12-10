package integration

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/integration/models"
	slamodels "github.com/abhinavxd/libredesk/internal/sla/models"
	"github.com/volatiletech/null/v9"
	"github.com/zerodha/logf"
)

type fakeSLAPolicyStore struct {
	policies map[int]slamodels.SLAPolicy
	err      error
}

func (s fakeSLAPolicyStore) Get(id int) (slamodels.SLAPolicy, error) {
	if s.err != nil {
		return slamodels.SLAPolicy{}, s.err
	}
	policy, ok := s.policies[id]
	if !ok {
		return slamodels.SLAPolicy{}, errors.New("policy not found")
	}
	return policy, nil
}

func conversationWithPolicy(id int, hasPolicy bool) cmodels.Conversation {
	if !hasPolicy {
		return cmodels.Conversation{UUID: "conv"}
	}
	return cmodels.Conversation{UUID: "conv", SLAPolicyID: null.IntFrom(id)}
}

// TestWarnBeforeUsesTheTicketSLAPolicy covers the auto mode: the lead time comes
// from the warning notifications matching the deadline metric of the
// conversation's own policy, and any gap falls back to the instance's fixed
// value.
func TestWarnBeforeUsesTheTicketSLAPolicy(t *testing.T) {
	warning := func(delay, delayType string) slamodels.SlaNotification {
		return slamodels.SlaNotification{Type: "warning", TimeDelay: delay, TimeDelayType: delayType}
	}
	warningFor := func(metric, delay, delayType string) slamodels.SlaNotification {
		return slamodels.SlaNotification{
			Type:          "warning",
			TimeDelay:     delay,
			TimeDelayType: delayType,
			Metric:        metric,
		}
	}

	store := fakeSLAPolicyStore{policies: map[int]slamodels.SLAPolicy{
		3: {
			ID: 3,
			Notifications: slamodels.SlaNotifications{
				warning("30m", "before"),
				warning("10m", "before"),
				{Type: "breach", TimeDelay: "5m", TimeDelayType: "before"},
			},
		},
		4: {ID: 4, Notifications: slamodels.SlaNotifications{{Type: "breach", TimeDelay: "5m"}}},
		5: {ID: 5, Notifications: slamodels.SlaNotifications{warning("-15m", "after")}},
		6: {ID: 6, Notifications: slamodels.SlaNotifications{warning("not-a-duration", "before")}},
		7: {ID: 7, Notifications: slamodels.SlaNotifications{
			warningFor("first_response", "30m", "before"),
			warningFor("resolution", "10m", "before"),
			warningFor("next_response", "2h", "before"),
			warningFor("all", "45m", "before"),
		}},
		8: {ID: 8, Notifications: slamodels.SlaNotifications{
			warningFor("first_response", "20m", "before"),
		}},
	}}

	lo := logf.New(logf.Opts{})
	m := &Manager{lo: &lo, sla: store}
	fixed := 45 * time.Minute

	cases := []struct {
		name   string
		cfg    Config
		conv   cmodels.Conversation
		metric string
		want   time.Duration
	}{
		{
			name:   "fixed ignores the policy",
			cfg:    Config{SLAWarnMode: slaWarnModeFixed, SLAWarnBefore: fixed},
			conv:   conversationWithPolicy(3, true),
			metric: "first_response",
			want:   fixed,
		},
		{
			name:   "auto takes the smallest untyped warning delay",
			cfg:    Config{SLAWarnMode: slaWarnModeAuto, SLAWarnBefore: fixed},
			conv:   conversationWithPolicy(3, true),
			metric: "first_response",
			want:   10 * time.Minute,
		},
		{
			name:   "auto matches first response warnings",
			cfg:    Config{SLAWarnMode: slaWarnModeAuto, SLAWarnBefore: fixed},
			conv:   conversationWithPolicy(7, true),
			metric: "first_response",
			want:   30 * time.Minute,
		},
		{
			name:   "auto matches resolution warnings",
			cfg:    Config{SLAWarnMode: slaWarnModeAuto, SLAWarnBefore: fixed},
			conv:   conversationWithPolicy(7, true),
			metric: "resolution",
			want:   10 * time.Minute,
		},
		{
			name:   "auto uses the all warning when it is earlier",
			cfg:    Config{SLAWarnMode: slaWarnModeAuto, SLAWarnBefore: fixed},
			conv:   conversationWithPolicy(7, true),
			metric: "next_response",
			want:   45 * time.Minute,
		},
		{
			name:   "auto falls back when no warning matches the metric",
			cfg:    Config{SLAWarnMode: slaWarnModeAuto, SLAWarnBefore: fixed},
			conv:   conversationWithPolicy(8, true),
			metric: "resolution",
			want:   fixed,
		},
		{
			name:   "auto falls back without a policy on the conversation",
			cfg:    Config{SLAWarnMode: slaWarnModeAuto, SLAWarnBefore: fixed},
			conv:   conversationWithPolicy(0, false),
			metric: "first_response",
			want:   fixed,
		},
		{
			name:   "auto falls back when the policy has no warning",
			cfg:    Config{SLAWarnMode: slaWarnModeAuto, SLAWarnBefore: fixed},
			conv:   conversationWithPolicy(4, true),
			metric: "first_response",
			want:   fixed,
		},
		{
			name:   "auto falls back when the policy cannot be read",
			cfg:    Config{SLAWarnMode: slaWarnModeAuto, SLAWarnBefore: fixed},
			conv:   conversationWithPolicy(99, true),
			metric: "first_response",
			want:   fixed,
		},
		{
			name:   "auto uses the absolute after delay",
			cfg:    Config{SLAWarnMode: slaWarnModeAuto, SLAWarnBefore: fixed},
			conv:   conversationWithPolicy(5, true),
			metric: "resolution",
			want:   15 * time.Minute,
		},
		{
			name:   "auto falls back when the delay does not parse",
			cfg:    Config{SLAWarnMode: slaWarnModeAuto, SLAWarnBefore: fixed},
			conv:   conversationWithPolicy(6, true),
			metric: "resolution",
			want:   fixed,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := m.warnBefore(tc.cfg, tc.conv, tc.metric); got != tc.want {
				t.Fatalf("warnBefore() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestWarnBeforeFallsBackWhenTheStoreFails covers a database error while
// reading the policy.
func TestWarnBeforeFallsBackWhenTheStoreFails(t *testing.T) {
	lo := logf.New(logf.Opts{})
	m := &Manager{lo: &lo, sla: fakeSLAPolicyStore{err: errors.New("db down")}}
	fixed := 20 * time.Minute

	got := m.warnBefore(
		Config{SLAWarnMode: slaWarnModeAuto, SLAWarnBefore: fixed},
		conversationWithPolicy(3, true),
		"first_response",
	)
	if got != fixed {
		t.Fatalf("warnBefore() = %v, want the fixed fallback %v", got, fixed)
	}
}

// TestSyncSLAForGitHubConversationPostsAComment covers the GitHub SLA path:
// the same notice dedup and lead time as GitLab, posted as an issue comment.
// TestPendingSLANoticesSkipSettledMetrics covers deadlines that stay on the
// applied SLA after the ticket already met them. Posting a breach note for a
// met first response is what produced false SLA reminders on synced trackers.
func TestPendingSLANoticesSkipSettledMetrics(t *testing.T) {
	lo := logf.New(logf.Opts{})
	m := &Manager{lo: &lo}
	cfg := Config{SLAWarnMode: slaWarnModeFixed, SLAWarnBefore: 30 * time.Minute}
	now := time.Now()

	cases := []struct {
		name     string
		conv     cmodels.Conversation
		metric   string
		wantKind string
	}{
		{
			name: "first response met",
			conv: cmodels.Conversation{
				FirstReplyAt:       null.TimeFrom(now.Add(-30 * time.Minute)),
				FirstResponseDueAt: null.TimeFrom(now.Add(-10 * time.Minute)),
			},
		},
		{
			name: "first response awaiting reply",
			conv: cmodels.Conversation{
				FirstResponseDueAt: null.TimeFrom(now.Add(-10 * time.Minute)),
			},
			metric:   "首次响应",
			wantKind: "已超时",
		},
		{
			name: "first reply after the deadline still breached",
			conv: cmodels.Conversation{
				FirstReplyAt:       null.TimeFrom(now.Add(-5 * time.Minute)),
				FirstResponseDueAt: null.TimeFrom(now.Add(-10 * time.Minute)),
			},
			metric:   "首次响应",
			wantKind: "已超时",
		},
		{
			name: "next response met",
			conv: cmodels.Conversation{
				NextSLADeadlineAt: null.TimeFrom(now.Add(-10 * time.Minute)),
				NextResponseMetAt: null.TimeFrom(now.Add(-20 * time.Minute)),
			},
		},
		{
			name: "resolution still open",
			conv: cmodels.Conversation{
				ResolutionDueAt: null.TimeFrom(now.Add(-10 * time.Minute)),
			},
			metric:   "解决",
			wantKind: "已超时",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			notices := m.pendingSLANotices(cfg, tc.conv)
			if tc.metric == "" {
				if len(notices) != 0 {
					t.Fatalf("notices = %+v, want none", notices)
				}
				return
			}
			if len(notices) != 1 || notices[0].metric != tc.metric || notices[0].kind != tc.wantKind {
				t.Fatalf("notices = %+v, want %s %q", notices, tc.metric, tc.wantKind)
			}
		})
	}
}

func TestSyncSLAForGitHubConversationPostsAComment(t *testing.T) {
	m, _, conversationUUID := newStoreFixture(t, "github_sla")

	comments := []string{}
	gh := &githubClient{c: &jsonClient{
		client: integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost || r.URL.Path != "/repos/acme/widgets/issues/5/comments" {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			var payload struct {
				Body string `json:"body"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Errorf("decoding comment: %v", err)
			}
			comments = append(comments, payload.Body)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":1}`))
		})),
		baseURL: gitHubAPIBaseURL,
	}}

	cfg := Config{
		GitHubOutboundEnabled: true,
		SLAWarnMode:           slaWarnModeFixed,
		SLAWarnBefore:         30 * time.Minute,
	}
	conv := cmodels.Conversation{
		UUID:               conversationUUID,
		FirstResponseDueAt: null.TimeFrom(time.Now().Add(10 * time.Minute)),
	}
	mapping := models.GitHubIssue{Repo: "acme/widgets", IssueNumber: 5}

	m.syncSLAForGitHubConversation(context.Background(), cfg, gh, conv, mapping)
	m.syncSLAForGitHubConversation(context.Background(), cfg, gh, conv, mapping)

	if len(comments) != 1 {
		t.Fatalf("comments = %d, want one deduplicated warning", len(comments))
	}
	if !strings.Contains(comments[0], "SLA 提醒") || !strings.Contains(comments[0], "首次响应") {
		t.Fatalf("comment body = %q", comments[0])
	}
}

func TestRuleConfigForMappingUsesRuleSLAForGitHubNotice(t *testing.T) {
	m, _, conversationUUID := newStoreFixture(t, "github_rule_sla")

	comments := []string{}
	gh := &githubClient{c: &jsonClient{
		client: integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var payload struct {
				Body string `json:"body"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Errorf("decoding comment: %v", err)
			}
			comments = append(comments, payload.Body)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":1}`))
		})),
		baseURL: gitHubAPIBaseURL,
	}}

	cfg := Config{
		GitHubOutboundEnabled: true,
		Provider:              providerGitHub,
		SLAWarnMode:           slaWarnModeFixed,
		SLAWarnBefore:         30 * time.Minute,
		OutboundRules: []outboundRule{
			{
				ID:            "rule-a",
				SLAWarnMode:   slaWarnModeFixed,
				SLAWarnBefore: "20m",
			},
			{
				ID:            "rule-b",
				SLAWarnMode:   slaWarnModeFixed,
				SLAWarnBefore: "5m",
			},
		},
	}
	conv := cmodels.Conversation{
		UUID:               conversationUUID,
		FirstResponseDueAt: null.TimeFrom(time.Now().Add(10 * time.Minute)),
	}
	mapping := models.GitHubIssue{Repo: "acme/widgets", IssueNumber: 5, RuleID: "rule-b"}

	m.syncSLAForGitHubConversation(context.Background(), cfg.ruleConfigForMapping(mapping.RuleID), gh, conv, mapping)
	if len(comments) != 0 {
		t.Fatalf("comments = %d, the 5m rule must not warn 10m before the deadline", len(comments))
	}

	// The 20m rule does cover a deadline 10m away, which proves the mapping
	// selected the rule's lead time and not the global 30m.
	m.syncSLAForGitHubConversation(context.Background(), cfg.ruleConfigForMapping("rule-a"), gh, conv, mapping)
	if len(comments) != 1 {
		t.Fatalf("comments = %d, want one warning from the 20m rule", len(comments))
	}
}
