package integration

import (
	"testing"
	"time"

	"github.com/volatiletech/null/v9"
)

func TestClaimRecoverable(t *testing.T) {
	now := time.Now()
	lease := 15 * time.Minute

	cases := []struct {
		name             string
		conversationUUID string
		claimToken       string
		claimedAt        null.Time
		want             bool
	}{
		{
			name:       "live claim cannot be taken over",
			claimToken: "token",
			claimedAt:  null.TimeFrom(now.Add(-time.Minute)),
			want:       false,
		},
		{
			name:       "claim at the lease boundary is recoverable",
			claimToken: "token",
			claimedAt:  null.TimeFrom(now.Add(-lease)),
			want:       true,
		},
		{
			name:       "claim without a timestamp is recoverable",
			claimToken: "token",
			want:       true,
		},
		{
			name: "baseline row is never taken over",
			want: false,
		},
		{
			name:             "imported row is never taken over",
			conversationUUID: "3c7c1a0e-0000-0000-0000-000000000000",
			claimToken:       "token",
			claimedAt:        null.TimeFrom(now.Add(-time.Hour)),
			want:             false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := claimRecoverable(tc.conversationUUID, tc.claimToken, tc.claimedAt, now, lease); got != tc.want {
				t.Fatalf("claimRecoverable() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestNewClaimToken(t *testing.T) {
	first, err := newClaimToken()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	second, err := newClaimToken()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(first) != 32 {
		t.Fatalf("expected a 32 character hex token, got %q", first)
	}
	if first == second {
		t.Fatal("claim tokens must be unique")
	}
}
