package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/abhinavxd/libredesk/internal/ai/models"
)

func TestSummarizeForDigestRejectsNonCompletionProvider(t *testing.T) {
	m, _ := newProviderTestManager(t)
	embedding := createProvider(t, m, "digest embedding", models.ProviderTypeEmbedding, "embed", false)

	if _, err := m.SummarizeForDigest(context.Background(), embedding.ID, "", "alice: hello"); err == nil {
		t.Fatal("SummarizeForDigest accepted an embedding provider")
	}
	if _, err := m.SummarizeForDigest(context.Background(), 999999, "", "alice: hello"); err == nil {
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
	summary, err := m.SummarizeForDigest(context.Background(), completion.ID, "", "alice: hello")
	if err != nil {
		t.Fatalf("SummarizeForDigest: %v", err)
	}
	if summary != "进展顺利" {
		t.Fatalf("summary = %q, want 进展顺利", summary)
	}
}

func TestSummarizeForDigestPromptSelection(t *testing.T) {
	m, _ := newProviderTestManager(t)
	var requests [][]models.ChatMessage
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []models.ChatMessage `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decoding request: %v", err)
		}
		requests = append(requests, body.Messages)
		json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"content": "ok"}}},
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

	cases := []struct {
		systemPrompt string
		wantSystem   string
		transcript   string
	}{
		{systemPrompt: "", wantSystem: DefaultDigestSummaryPrompt, transcript: "工单标题: 标题\n工单号: ABC123\n李四: 评论"},
		{systemPrompt: "   ", wantSystem: DefaultDigestSummaryPrompt, transcript: "另一段评论"},
		{systemPrompt: "自定义提示词", wantSystem: "自定义提示词", transcript: "第三段评论"},
	}
	for _, tc := range cases {
		if _, err := m.SummarizeForDigest(context.Background(), completion.ID, tc.systemPrompt, tc.transcript); err != nil {
			t.Fatalf("SummarizeForDigest: %v", err)
		}
	}
	if len(requests) != len(cases) {
		t.Fatalf("requests = %d, want %d", len(requests), len(cases))
	}
	for i, tc := range cases {
		messages := requests[i]
		if len(messages) != 2 || messages[0].Role != models.RoleSystem || messages[1].Role != models.RoleUser {
			t.Fatalf("case %d messages = %#v", i, messages)
		}
		if !strings.HasPrefix(messages[0].Content, tc.wantSystem+"\n\n") {
			t.Fatalf("case %d system prompt = %q, want prefix %q", i, messages[0].Content, tc.wantSystem)
		}
		if messages[1].Content != tc.transcript {
			t.Fatalf("case %d user prompt = %q, want %q", i, messages[1].Content, tc.transcript)
		}
	}
}
