package ai

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/abhinavxd/libredesk/internal/ai/models"
)

func TestReconcileAllowsEmptyAPIKey(t *testing.T) {
	m, db := newProviderTestManager(t)

	var (
		mu     sync.Mutex
		auths  []string
		inputs int
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Input []string `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decoding embedding request: %v", err)
		}
		mu.Lock()
		auths = append(auths, r.Header.Get("Authorization"))
		inputs += len(body.Input)
		mu.Unlock()

		data := make([]map[string]any, len(body.Input))
		for i := range data {
			data[i] = map[string]any{"index": i, "embedding": []float32{0.1, 0.2}}
		}
		json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	defer srv.Close()

	if _, err := m.CreateProvider("local embedding", models.ProviderTypeEmbedding, models.ProviderConfig{
		BaseURL: srv.URL,
		Model:   "local-embed",
	}, true); err != nil {
		t.Fatalf("creating embedding provider: %v", err)
	}

	var snippetID int
	if err := db.Get(&snippetID, `INSERT INTO ai_knowledge_base (title, content)
		VALUES ('Refunds', 'We refund within 30 days.') RETURNING id`); err != nil {
		t.Fatalf("inserting snippet: %v", err)
	}

	m.reconcile(context.Background())

	mu.Lock()
	defer mu.Unlock()
	if inputs == 0 {
		t.Fatal("reconcile did not embed the snippet")
	}
	for _, auth := range auths {
		if auth != "" {
			t.Fatalf("Authorization = %q, want an empty header", auth)
		}
	}

	var fingerprint string
	if err := db.Get(&fingerprint, `SELECT embedded_fingerprint FROM ai_knowledge_base WHERE id = $1`, snippetID); err != nil {
		t.Fatalf("reading fingerprint: %v", err)
	}
	if fingerprint == "" {
		t.Fatal("fingerprint was not written after embedding")
	}
}

func TestReconcileSkipsUnconfiguredProvider(t *testing.T) {
	m, db := newProviderTestManager(t)

	called := false
	m.providerHTTPClient = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		called = true
		return nil, errors.New("unexpected provider request")
	})}

	if _, err := m.CreateProvider("empty", models.ProviderTypeEmbedding, models.ProviderConfig{}, true); err != nil {
		t.Fatalf("creating embedding provider: %v", err)
	}
	var snippetID int
	if err := db.Get(&snippetID, `INSERT INTO ai_knowledge_base (title, content)
		VALUES ('Refunds', 'We refund within 30 days.') RETURNING id`); err != nil {
		t.Fatalf("inserting snippet: %v", err)
	}

	m.reconcile(context.Background())

	if called {
		t.Fatal("an unconfigured provider made a request")
	}
	var fingerprint string
	if err := db.Get(&fingerprint, `SELECT embedded_fingerprint FROM ai_knowledge_base WHERE id = $1`, snippetID); err != nil {
		t.Fatalf("reading fingerprint: %v", err)
	}
	if fingerprint != "" {
		t.Fatalf("fingerprint = %q, want it to stay empty", fingerprint)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}
