package classifier

import (
	"encoding/json"
	"testing"
	"time"
)

func TestEnqueueDedupesWithoutDropping(t *testing.T) {
	m := &Manager{
		pending: map[string]bool{},
		notify:  make(chan struct{}, 1),
	}

	// A burst of triggers for the same conversation queues one job and never
	// blocks or drops, however full the queue gets.
	for range 500 {
		if err := m.Enqueue("uuid-a", 1, false); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if got := len(m.queue); got != 1 {
		t.Fatalf("expected 1 queued job, got %d", got)
	}

	// A forced reclassification of an already queued conversation still dedupes.
	if err := m.Enqueue("uuid-a", 1, true); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := len(m.queue); got != 1 {
		t.Fatalf("expected 1 queued job after force, got %d", got)
	}

	if err := m.Enqueue("uuid-b", 2, false); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := len(m.queue); got != 2 {
		t.Fatalf("expected 2 queued jobs, got %d", got)
	}

	j, ok := m.pop()
	if !ok || j.conversationUUID != "uuid-a" || j.assistantID != 1 {
		t.Fatalf("unexpected first job: %+v ok=%v", j, ok)
	}
	m.finish(j)
	if m.pending["uuid-a"] {
		t.Fatal("finish did not clear the pending marker")
	}
}

func TestEnqueueRejectsInvalidInput(t *testing.T) {
	m := &Manager{pending: map[string]bool{}, notify: make(chan struct{}, 1)}
	if err := m.Enqueue("", 1, false); err == nil {
		t.Fatal("expected an error for an empty conversation uuid")
	}
	if err := m.Enqueue("uuid-a", 0, false); err == nil {
		t.Fatal("expected an error for an invalid assistant id")
	}
	if len(m.queue) != 0 {
		t.Fatalf("expected no queued jobs, got %d", len(m.queue))
	}
}

func TestRetryDelay(t *testing.T) {
	if got := retryDelay(1); got != 3*time.Second {
		t.Fatalf("unexpected first retry delay: %v", got)
	}
	if got := retryDelay(2); got != 10*time.Second {
		t.Fatalf("unexpected second retry delay: %v", got)
	}
}

func TestAttrInt(t *testing.T) {
	cases := []struct {
		name string
		in   any
		want int
	}{
		{name: "json number", in: float64(7), want: 7},
		{name: "int", in: 3, want: 3},
		{name: "json.Number", in: json.Number("42"), want: 42},
		{name: "invalid json.Number", in: json.Number("x"), want: 0},
		{name: "string", in: "7", want: 0},
		{name: "nil", in: nil, want: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := attrInt(tc.in); got != tc.want {
				t.Fatalf("attrInt(%v) = %d, want %d", tc.in, got, tc.want)
			}
		})
	}
}
