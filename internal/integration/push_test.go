package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

func TestKnownLabels(t *testing.T) {
	got := knownLabels(
		[]string{" bug ", "ai", "", "Scion", "ui"},
		[]string{"bug", "ui", "priority::high"},
	)
	if len(got) != 2 || got[0] != "bug" || got[1] != "ui" {
		t.Fatalf("knownLabels = %#v, want [bug ui]", got)
	}
}

func TestScionListLabels(t *testing.T) {
	client, err := newScionClient(Config{ScionBaseURL: "http://scion.test", ScionToken: "token"}, "team/project")
	if err != nil {
		t.Fatalf("newScionClient: %v", err)
	}
	var path string
	client.c.client = integrationTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"labels":     []map[string]any{{"name": "bug"}, {"name": ""}, {"name": "ui"}},
			"totalCount": "3",
		})
	}))

	labels, err := client.listLabels(context.Background())
	if err != nil {
		t.Fatalf("listLabels: %v", err)
	}
	if path != "/api/v1/repos/team/project/-/labels" {
		t.Fatalf("path = %q", path)
	}
	if len(labels) != 2 || labels[0] != "bug" || labels[1] != "ui" {
		t.Fatalf("labels = %#v", labels)
	}
}
