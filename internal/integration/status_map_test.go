package integration

import "testing"

func TestStatusMappingTargetFirstMatchAndStateNormalization(t *testing.T) {
	cfg := Config{
		StatusMap: []statusRule{
			{State: "open", Label: "in progress", Status: "Open"},
			{State: "closed", Status: "Resolved"},
			{State: "open", Status: "Snoozed"},
		},
		OpenedStatus: "Pending",
	}

	cases := []struct {
		name       string
		state      string
		labels     []string
		wantStatus string
		wantClosed bool
	}{
		{
			name:       "first match wins and label is case insensitive",
			state:      "opened",
			labels:     []string{"In Progress"},
			wantStatus: "Open",
		},
		{
			name:       "open rule without label matches later",
			state:      "open",
			labels:     []string{"other"},
			wantStatus: "Snoozed",
		},
		{
			name:       "closed rule wins over the fallback",
			state:      "closed",
			labels:     nil,
			wantStatus: "Resolved",
			wantClosed: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, closed := statusMappingTarget(cfg, tc.state, tc.labels)
			if status != tc.wantStatus || closed != tc.wantClosed {
				t.Fatalf("statusMappingTarget() = %q, %v; want %q, %v", status, closed, tc.wantStatus, tc.wantClosed)
			}
		})
	}
}

func TestStatusMappingTargetOpenFallback(t *testing.T) {
	cfg := Config{OpenedStatus: "Pending"}
	status, closed := statusMappingTarget(cfg, "opened", []string{"anything"})
	if status != "Pending" || closed {
		t.Fatalf("open fallback = %q, %v; want Pending, false", status, closed)
	}

	status, closed = statusMappingTarget(cfg, "closed", nil)
	if status != "" || closed {
		t.Fatalf("closed without a rule = %q, %v; want no status", status, closed)
	}
}

func TestStatusMappingTargetEmptyRuleStateMatchesAnyState(t *testing.T) {
	cfg := Config{
		StatusMap: []statusRule{
			{Label: "blocked", Status: "Snoozed"},
			{State: "closed", Status: "Closed"},
		},
	}

	status, closed := statusMappingTarget(cfg, "closed", []string{"Blocked"})
	if status != "Snoozed" || !closed {
		t.Fatalf("label-only rule = %q, %v; want Snoozed, true", status, closed)
	}
}
