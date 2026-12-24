package migrations

import (
	"encoding/json"
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestV2_11_0_RC29ToolRedaction(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_11_0_rc29")
	if _, err := db.Exec(`ALTER TABLE ai_tools DROP COLUMN IF EXISTS redaction`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO ai_tools (name, url) VALUES ('existing', 'https://api.example.com/orders')`); err != nil {
		t.Fatal(err)
	}

	for run := 1; run <= 2; run++ {
		if err := V2_11_0_RC29(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}

	type redactionConfig struct {
		Enabled bool     `json:"enabled"`
		Preset  string   `json:"preset"`
		Terms   []string `json:"terms"`
	}
	var raw string
	if err := db.Get(&raw, `SELECT redaction::text FROM ai_tools WHERE name = 'existing'`); err != nil {
		t.Fatal(err)
	}
	var got redactionConfig
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("unmarshal redaction: %v", err)
	}
	if !got.Enabled || got.Preset != "default" || got.Terms == nil || len(got.Terms) != 0 {
		t.Fatalf("existing row redaction = %+v, want default enabled", got)
	}

	if _, err := db.Exec(`UPDATE ai_tools SET redaction = '{"enabled":false,"preset":"credentials_only","terms":["secret"]}'::jsonb WHERE name = 'existing'`); err != nil {
		t.Fatal(err)
	}
	if err := V2_11_0_RC29(db, nil, nil); err != nil {
		t.Fatalf("repeated migration: %v", err)
	}
	if err := db.Get(&raw, `SELECT redaction::text FROM ai_tools WHERE name = 'existing'`); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("unmarshal redaction: %v", err)
	}
	if got.Enabled || got.Preset != "credentials_only" || len(got.Terms) != 1 || got.Terms[0] != "secret" {
		t.Fatalf("explicit redaction overwritten: %+v", got)
	}
}
