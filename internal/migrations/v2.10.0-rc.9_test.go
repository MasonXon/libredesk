package migrations

import (
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

// TestV2_10_0_RC9MigratesGitLabProjects runs the migration twice to prove it is
// idempotent while checking the old single project key became a project list.
func TestV2_10_0_RC9MigratesGitLabProjects(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_10_0_rc9_projects")

	_, err := db.Exec(`
		INSERT INTO integrations (provider, name, config) VALUES
			('gitlab', 'single project', '{"base_url":"https://gitlab.example.com","project":"team/project","labels":["bug"]}'),
			('gitlab', 'blank project', '{"base_url":"https://gitlab.example.com","project":"   "}'),
			('gitlab', 'already migrated', '{"base_url":"https://gitlab.example.com","projects":["a/b","c/d"]}'),
			('github', 'github', '{"repositories":["acme/widgets"]}')
	`)
	if err != nil {
		t.Fatalf("seeding integrations: %v", err)
	}

	for run := 1; run <= 2; run++ {
		if err := V2_10_0_RC9(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}

	cases := []struct {
		name   string
		want   string
		hasOld bool
	}{
		{name: "single project", want: `["team/project"]`},
		{name: "blank project", want: `[]`},
		{name: "already migrated", want: `["a/b", "c/d"]`},
	}
	for _, tc := range cases {
		var ok bool
		if err := db.Get(&ok, `
			SELECT config->'projects' = $1::jsonb AND NOT (config ? 'project')
			FROM integrations WHERE name = $2
		`, tc.want, tc.name); err != nil {
			t.Fatalf("reading %s: %v", tc.name, err)
		}
		if !ok {
			t.Fatalf("%s projects do not match %s or the old project key survived", tc.name, tc.want)
		}
	}

	var labels int
	if err := db.Get(&labels, `SELECT jsonb_array_length(config->'labels') FROM integrations WHERE name = 'single project'`); err != nil {
		t.Fatalf("reading labels: %v", err)
	}
	if labels != 1 {
		t.Fatalf("GitLab labels = %d, want the other config keys preserved", labels)
	}

	var githubRepos int
	if err := db.Get(&githubRepos, `SELECT jsonb_array_length(config->'repositories') FROM integrations WHERE provider = 'github'`); err != nil {
		t.Fatalf("reading GitHub repositories: %v", err)
	}
	if githubRepos != 1 {
		t.Fatalf("GitHub repositories = %d, want 1", githubRepos)
	}
}

// TestV2_10_0_RC9AddsIntegrationDefaults checks the new integration columns and
// that their explicit values survive a rerun.
func TestV2_10_0_RC9AddsIntegrationDefaults(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_10_0_rc9_defaults")

	_, err := db.Exec(`
		INSERT INTO integrations (provider, name, config, sla_warn_mode, ai_redaction_provider_id) VALUES
			('gitlab', 'defaults', '{}', DEFAULT, DEFAULT),
			('gitlab', 'custom', '{}', 'auto', 7)
	`)
	if err != nil {
		t.Fatalf("seeding integrations: %v", err)
	}

	for run := 1; run <= 2; run++ {
		if err := V2_10_0_RC9(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}

	var (
		mode       string
		providerID int
	)
	if err := db.QueryRow(`
		SELECT sla_warn_mode, ai_redaction_provider_id FROM integrations WHERE name = 'defaults'
	`).Scan(&mode, &providerID); err != nil {
		t.Fatalf("reading defaults: %v", err)
	}
	if mode != "fixed" || providerID != 0 {
		t.Fatalf("defaults = mode=%q provider=%d", mode, providerID)
	}

	if err := db.QueryRow(`
		SELECT sla_warn_mode, ai_redaction_provider_id FROM integrations WHERE name = 'custom'
	`).Scan(&mode, &providerID); err != nil {
		t.Fatalf("reading custom row: %v", err)
	}
	if mode != "auto" || providerID != 7 {
		t.Fatalf("custom = mode=%q provider=%d, want the explicit values preserved", mode, providerID)
	}
}

// TestV2_10_0_RC9AllowsManyProvidersPerType checks the type-wide unique index
// is gone and only the per-type default stays unique.
func TestV2_10_0_RC9AllowsManyProvidersPerType(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_10_0_rc9_providers")

	// Recreate the pre-upgrade state: no seeded rows, the old per-type unique
	// index and the old global default index, with one provider of each type
	// but only a single row allowed to be the default.
	if _, err := db.Exec(`
		DROP INDEX IF EXISTS index_unique_ai_providers_on_type_when_default;
		DELETE FROM ai_providers;
		CREATE UNIQUE INDEX index_unique_ai_providers_on_type ON ai_providers (type);
		CREATE UNIQUE INDEX index_unique_ai_providers_on_is_default_when_is_default_is_true
			ON ai_providers (is_default) WHERE is_default;
		INSERT INTO ai_providers (name, provider, type, config, is_default) VALUES
			('legacy completion', 'openai', 'completion', '{"model":"gpt"}', TRUE),
			('legacy embedding', 'openai', 'embedding', '{"model":"embed"}', FALSE);
	`); err != nil {
		t.Fatalf("seeding the pre-upgrade provider state: %v", err)
	}

	for run := 1; run <= 2; run++ {
		if err := V2_10_0_RC9(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}

	var oldIndex int
	if err := db.Get(&oldIndex, `SELECT count(*) FROM pg_indexes WHERE indexname = 'index_unique_ai_providers_on_type'`); err != nil {
		t.Fatalf("checking the old index: %v", err)
	}
	if oldIndex != 0 {
		t.Fatalf("the per-type unique index still exists")
	}

	var oldDefaultIndex int
	if err := db.Get(&oldDefaultIndex, `SELECT count(*) FROM pg_indexes WHERE indexname = 'index_unique_ai_providers_on_is_default_when_is_default_is_true'`); err != nil {
		t.Fatalf("checking the old default index: %v", err)
	}
	if oldDefaultIndex != 0 {
		t.Fatalf("the old global default index still exists")
	}

	var newIndex int
	if err := db.Get(&newIndex, `SELECT count(*) FROM pg_indexes WHERE indexname = 'index_unique_ai_providers_on_type_when_default'`); err != nil {
		t.Fatalf("checking the new index: %v", err)
	}
	if newIndex != 1 {
		t.Fatalf("the per-type default index was not created")
	}

	// Two completion providers are allowed, but only one can be the default.
	if _, err := db.Exec(`
		INSERT INTO ai_providers (name, provider, type, config, is_default) VALUES
			('second completion', 'openai', 'completion', '{"model":"gpt-2"}', FALSE)
	`); err != nil {
		t.Fatalf("adding a second provider of the same type: %v", err)
	}
	if _, err := db.Exec(`
		INSERT INTO ai_providers (name, provider, type, config, is_default) VALUES
			('another default', 'openai', 'completion', '{"model":"gpt-3"}', TRUE)
	`); err == nil {
		t.Fatalf("a second default of the same type was accepted")
	}

	var defaults int
	if err := db.Get(&defaults, `SELECT count(*) FROM ai_providers WHERE type = 'completion' AND is_default`); err != nil {
		t.Fatalf("counting completion defaults: %v", err)
	}
	if defaults != 1 {
		t.Fatalf("completion defaults = %d, want the legacy row kept as the default", defaults)
	}
}
