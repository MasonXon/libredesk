package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/abhinavxd/libredesk/internal/ai/models"
)

func TestSummarizeForDigestRejectsNonCompletionProvider(t *testing.T) {
	m, _ := newProviderTestManager(t)
	embedding := createProvider(t, m, "digest embedding", models.ProviderTypeEmbedding, "embed", false)

	if _, err := m.SummarizeForDigest(context.Background(), embedding.ID, "alice: hello"); err == nil {
		t.Fatal("SummarizeForDigest accepted an embedding provider")
	}
	if _, err := m.SummarizeForDigest(context.Background(), 999999, "alice: hello"); err == nil {
		t.Fatal("SummarizeForDigest accepted a missing provider")
	}
}

func TestSummarizeForDigestUsesCompletionProvider(t *testing.T) {
	m, _ := newProviderTestManager(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"content": "  进展顺利  "}}},
		})
	}))
	defer srv.Close()

	completion, err := m.CreateProvider("digest completion", models.ProviderTypeCompletion, models.ProviderConfig{
		BaseURL: srv.URL,
		Model:   "gpt",
		APIKey:  "test",
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	summary, err := m.SummarizeForDigest(context.Background(), completion.ID, "alice: hello")
	if err != nil {
		t.Fatalf("SummarizeForDigest: %v", err)
	}
	if summary != "进展顺利" {
		t.Fatalf("summary = %q, want 进展顺利", summary)
	}
}
