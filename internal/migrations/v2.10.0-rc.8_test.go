package migrations

import (
	"strings"
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestV2_10_0_RC8BackfillsIntegrationInstances(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_10_0_rc8")

	_, err := db.Exec(`
		INSERT INTO settings (key, value) VALUES
			('integration.sync_interval', '"45s"'),
			('integration.inbox_id', '7'),
			('integration.mail_customer', 'true'),
			('integration.close_on_close', 'true'),
			('integration.closed_status', '"Closed"'),
			('integration.sla_warn_before', '"15m"'),
			('integration.redaction.enabled', 'true'),
			('integration.redaction.terms', '["secret"]'),
			('integration.ai_redaction.enabled', 'true'),
			('integration.ai_redaction.url', '"https://ai.example.com"'),
			('integration.ai_redaction.key', '"enc:ai-key"'),
			('integration.ai_redaction.model', '"model"'),
			('integration.gitlab.enabled', 'true'),
			('integration.gitlab.base_url', '"https://gitlab.example.com"'),
			('integration.gitlab.token', '"enc:gitlab-token"'),
			('integration.gitlab.project', '"team/project"'),
			('integration.gitlab.labels', '["bug","ops"]'),
			('integration.gitlab.trigger_tag', '"转研发"'),
			('integration.gitlab.webhook_secret', '"enc:gitlab-secret"'),
			('integration.github.enabled', 'true'),
			('integration.github.token', '"enc:github-token"'),
			('integration.github.repositories', '["acme/widgets"]'),
			('integration.github.tls_insecure', 'false'),
			('integration.github.ca_cert', '"cert"'),
			('integration.github.baseline_on_first_run', 'true'),
			('integration.github.sync_comments', 'true'),
			('integration.github.tags', '["GitHub"]'),
			('integration.github.webhook_secret', '"enc:github-secret"')
	`)
	if err != nil {
		t.Fatalf("seeding old settings: %v", err)
	}

	for run := 1; run <= 2; run++ {
		if err := V2_10_0_RC8(db, nil, nil); err != nil {
			t.Fatalf("migration run %d: %v", run, err)
		}
	}

	var total int
	if err := db.Get(&total, `SELECT count(*) FROM integrations`); err != nil {
		t.Fatalf("counting integrations: %v", err)
	}
	if total != 2 {
		t.Fatalf("integration count = %d, want 2", total)
	}

	var (
		gitlabEnabled  bool
		gitlabInterval string
		gitlabInbox    int
		gitlabToken    string
		gitlabSecret   string
		gitlabProject  string
		gitlabLabels   int
	)
	if err := db.QueryRow(`
		SELECT enabled, sync_interval, inbox_id, api_token, webhook_secret,
		       config->>'project', jsonb_array_length(config->'labels')
		FROM integrations WHERE provider = 'gitlab'
	`).Scan(&gitlabEnabled, &gitlabInterval, &gitlabInbox, &gitlabToken, &gitlabSecret, &gitlabProject, &gitlabLabels); err != nil {
		t.Fatalf("reading GitLab instance: %v", err)
	}
	if !gitlabEnabled || gitlabInterval != "45s" || gitlabInbox != 7 {
		t.Fatalf("GitLab shared fields = enabled=%v interval=%q inbox=%d", gitlabEnabled, gitlabInterval, gitlabInbox)
	}
	if gitlabToken != "enc:gitlab-token" || gitlabSecret != "enc:gitlab-secret" {
		t.Fatalf("GitLab ciphertext was not copied as-is: token=%q secret=%q", gitlabToken, gitlabSecret)
	}
	if gitlabProject != "team/project" || gitlabLabels != 2 {
		t.Fatalf("GitLab config = project=%q labels=%d", gitlabProject, gitlabLabels)
	}

	var (
		githubToken  string
		githubSecret string
		githubRepos  int
	)
	if err := db.QueryRow(`
		SELECT api_token, webhook_secret, jsonb_array_length(config->'repositories')
		FROM integrations WHERE provider = 'github'
	`).Scan(&githubToken, &githubSecret, &githubRepos); err != nil {
		t.Fatalf("reading GitHub instance: %v", err)
	}
	if githubToken != "enc:github-token" || githubSecret != "enc:github-secret" {
		t.Fatalf("GitHub ciphertext was not copied as-is: token=%q secret=%q", githubToken, githubSecret)
	}
	if githubRepos != 1 {
		t.Fatalf("GitHub repositories = %d, want 1", githubRepos)
	}

	var oldSettings int
	if err := db.Get(&oldSettings, `SELECT count(*) FROM settings WHERE key LIKE 'integration.%'`); err != nil {
		t.Fatalf("counting old settings: %v", err)
	}
	if oldSettings != 0 {
		t.Fatalf("%d old integration settings remain", oldSettings)
	}
}

func TestV2_10_0_RC8DisablesBackfillWithoutToken(t *testing.T) {
	db := testutil.NewDB(t, "migration_v2_10_0_rc8_empty_token")

	_, err := db.Exec(`
		INSERT INTO settings (key, value) VALUES
			('integration.gitlab.enabled', 'true'),
			('integration.gitlab.token', '""'),
			('integration.gitlab.project', '"team/project"'),
			('integration.github.enabled', 'true'),
			('integration.github.token', '""'),
			('integration.github.repositories', '["acme/widgets"]')
	`)
	if err != nil {
		t.Fatalf("seeding old settings: %v", err)
	}

	if err := V2_10_0_RC8(db, nil, nil); err != nil {
		t.Fatalf("migration: %v", err)
	}

	rows, err := db.Query(`SELECT provider, enabled FROM integrations ORDER BY provider`)
	if err != nil {
		t.Fatalf("reading integrations: %v", err)
	}
	defer rows.Close()

	seen := 0
	for rows.Next() {
		var (
			provider string
			enabled  bool
		)
		if err := rows.Scan(&provider, &enabled); err != nil {
			t.Fatalf("scanning integration row: %v", err)
		}
		seen++
		if enabled {
			t.Fatalf("%s instance is enabled without an API token", provider)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterating integration rows: %v", err)
	}
	if seen != 2 {
		t.Fatalf("integration count = %d, want 2", seen)
	}
}

// TestV2_10_0_RC8DisablesBackfillWithoutProviderConfig checks that a backfilled
// instance is only enabled when the provider specific config the runtime
// normalisation requires is present too: a project for GitLab and at least one
// repository for GitHub. The instance itself is still backfilled so the user
// can finish configuring it.
func TestV2_10_0_RC8DisablesBackfillWithoutProviderConfig(t *testing.T) {
	cases := []struct {
		name     string
		provider string
		settings []string
	}{
		{
			name:     "gitlab token without project",
			provider: "gitlab",
			settings: []string{
				`('integration.gitlab.enabled', 'true')`,
				`('integration.gitlab.token', '"enc:gitlab-token"')`,
				`('integration.gitlab.project', '""')`,
			},
		},
		{
			name:     "gitlab token with blank project",
			provider: "gitlab",
			settings: []string{
				`('integration.gitlab.enabled', 'true')`,
				`('integration.gitlab.token', '"enc:gitlab-token"')`,
				`('integration.gitlab.project', '"   "')`,
			},
		},
		{
			name:     "github token without repositories",
			provider: "github",
			settings: []string{
				`('integration.github.enabled', 'true')`,
				`('integration.github.token', '"enc:github-token"')`,
				`('integration.github.repositories', '[]')`,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := testutil.NewDB(t, "migration_v2_10_0_rc8_"+strings.ReplaceAll(tc.name, " ", "_"))

			query := `INSERT INTO settings (key, value) VALUES ` + strings.Join(tc.settings, ",")
			if _, err := db.Exec(query); err != nil {
				t.Fatalf("seeding old settings: %v", err)
			}

			if err := V2_10_0_RC8(db, nil, nil); err != nil {
				t.Fatalf("migration: %v", err)
			}

			var (
				enabled bool
				token   string
			)
			err := db.QueryRow(`
				SELECT enabled, api_token FROM integrations WHERE provider = $1
			`, tc.provider).Scan(&enabled, &token)
			if err != nil {
				t.Fatalf("reading %s instance: %v", tc.provider, err)
			}
			if enabled {
				t.Fatalf("%s instance is enabled without the required provider config", tc.provider)
			}
			if token == "" {
				t.Fatalf("%s instance was not backfilled", tc.provider)
			}

			var total int
			if err := db.Get(&total, `SELECT count(*) FROM integrations`); err != nil {
				t.Fatalf("counting integrations: %v", err)
			}
			if total != 1 {
				t.Fatalf("integration count = %d, want 1", total)
			}
		})
	}
}
