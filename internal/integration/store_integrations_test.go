package integration

import (
	"encoding/json"
	"testing"

	smodels "github.com/abhinavxd/libredesk/internal/conversation/status/models"
	"github.com/abhinavxd/libredesk/internal/crypto"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/integration/models"
	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
	"github.com/zerodha/logf"
)

const integrationTestKey = "integration-test-key-32-bytes!!!"

func newIntegrationFixture(t *testing.T, name string) (*Manager, *sqlx.DB) {
	t.Helper()
	db := testutil.NewDB(t, name)
	lo := logf.New(logf.Opts{})
	m, err := New(Opts{
		DB:            db,
		Lo:            &lo,
		I18n:          testutil.NewI18n(t),
		EncryptionKey: integrationTestKey,
	})
	if err != nil {
		t.Fatalf("creating manager: %v", err)
	}
	return m, db
}

func gitlabRow(name, project, token string) models.Integration {
	config, _ := json.Marshal(gitlabConfig{
		BaseURL: "https://gitlab.example.com",
		Project: project,
		Labels:  []string{"bug"},
	})
	return models.Integration{
		Provider:           providerGitLab,
		Name:               name,
		Enabled:            token != "",
		SyncInterval:       "45s",
		RedactionTerms:     pq.StringArray{"secret"},
		RedactionEnabled:   true,
		AIRedactionEnabled: true,
		APIToken:           token,
		AIRedactionKey:     "ai-" + name,
		WebhookSecret:      "webhook-" + name,
		Config:             config,
	}
}

func githubRow(name string, repositories []string, token string) models.Integration {
	config, _ := json.Marshal(githubConfig{
		Repositories: repositories,
		Tags:         []string{"GitHub"},
	})
	return models.Integration{
		Provider:       providerGitHub,
		Name:           name,
		Enabled:        token != "",
		SyncInterval:   "60s",
		APIToken:       token,
		WebhookSecret:  "webhook-" + name,
		RedactionTerms: pq.StringArray{},
		Config:         config,
	}
}

func requireErrorType(t *testing.T, err error, want string) {
	t.Helper()
	e, ok := err.(envelope.Error)
	if !ok {
		t.Fatalf("error %v is not an envelope error", err)
	}
	if e.ErrorType != want {
		t.Fatalf("error type = %q, want %q", e.ErrorType, want)
	}
}

func integrationRowWithConfig(provider, name, token string, cfg any) models.Integration {
	raw, _ := json.Marshal(cfg)
	return models.Integration{
		Provider:       provider,
		Name:           name,
		Enabled:        token != "",
		SyncInterval:   "60s",
		APIToken:       token,
		RedactionTerms: pq.StringArray{},
		Config:         raw,
	}
}

func TestIntegrationValidationRejectsUnknownStatuses(t *testing.T) {
	m, _ := newIntegrationFixture(t, "integration_validation_statuses")
	m.statuses = fakeWebhookStatusStore{statuses: []smodels.Status{
		{ID: 1, Name: "Open"},
		{ID: 2, Name: "Closed"},
	}}

	cases := []struct {
		name   string
		config gitlabConfig
	}{
		{
			name: "unknown opened status",
			config: gitlabConfig{
				Projects:       []string{"team/status-open"},
				InboundEnabled: boolPtr(true),
				OpenedStatus:   "Missing",
			},
		},
		{
			name: "unknown status map status",
			config: gitlabConfig{
				Projects:       []string{"team/status-map"},
				InboundEnabled: boolPtr(true),
				StatusMap:      []statusRule{{State: "open", Status: "Missing"}},
			},
		},
		{
			name: "invalid status map state",
			config: gitlabConfig{
				Projects:       []string{"team/status-state"},
				InboundEnabled: boolPtr(true),
				StatusMap:      []statusRule{{State: "opened", Status: "Open"}},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			row := integrationRowWithConfig(providerGitLab, tc.name, "token", tc.config)
			row.InboxID = 1
			_, err := m.CreateIntegration(row)
			requireErrorType(t, err, envelope.InputError)
		})
	}
}

func TestIntegrationValidationRejectsIncompleteDirections(t *testing.T) {
	m, _ := newIntegrationFixture(t, "integration_validation_directions")

	noInbox := integrationRowWithConfig(providerGitLab, "no inbox", "token", gitlabConfig{
		Projects:       []string{"team/no-inbox"},
		InboundEnabled: boolPtr(true),
	})
	if _, err := m.CreateIntegration(noInbox); err == nil {
		t.Fatal("inbound instance without an inbox was accepted")
	} else {
		requireErrorType(t, err, envelope.InputError)
	}

	emptyTrigger := integrationRowWithConfig(providerGitLab, "empty trigger", "token", gitlabConfig{
		Projects:        []string{"team/empty-trigger"},
		OutboundEnabled: boolPtr(true),
		OutboundProject: "team/empty-trigger",
	})
	if _, err := m.CreateIntegration(emptyTrigger); err == nil {
		t.Fatal("outbound instance without a trigger was accepted")
	} else {
		requireErrorType(t, err, envelope.InputError)
	}

	outsideScope := integrationRowWithConfig(providerGitLab, "outside scope", "token", gitlabConfig{
		Projects:        []string{"team/scope"},
		InboundEnabled:  boolPtr(true),
		OutboundEnabled: boolPtr(true),
		OutboundProject: "team/other",
		Trigger:         &triggerConfig{Tags: []string{"support"}},
	})
	outsideScope.InboxID = 1
	if _, err := m.CreateIntegration(outsideScope); err == nil {
		t.Fatal("legacy dual-direction outbound target outside the scope was accepted")
	} else {
		requireErrorType(t, err, envelope.InputError)
	}
}

func TestOutboundNormalizesScopeFromTarget(t *testing.T) {
	m, _ := newIntegrationFixture(t, "integration_outbound_scope")

	t.Run("gitlab empty scope", func(t *testing.T) {
		row := integrationRowWithConfig(providerGitLab, "gitlab empty scope", "token", gitlabConfig{
			InboundEnabled:  boolPtr(false),
			OutboundEnabled: boolPtr(true),
			OutboundProject: "team/target",
			Trigger:         &triggerConfig{Tags: []string{"support"}},
		})
		created, err := m.CreateIntegration(row)
		if err != nil {
			t.Fatalf("create: %v", err)
		}
		var cfg gitlabConfig
		if err := json.Unmarshal(created.Config, &cfg); err != nil {
			t.Fatalf("decode config: %v", err)
		}
		if len(cfg.Projects) != 1 || cfg.Projects[0] != "team/target" {
			t.Fatalf("projects = %v, want [team/target]", cfg.Projects)
		}
	})

	t.Run("gitlab multiple scope", func(t *testing.T) {
		row := integrationRowWithConfig(providerGitLab, "gitlab multiple scope", "token", gitlabConfig{
			Projects:        []string{"team/one", "team/two"},
			InboundEnabled:  boolPtr(false),
			OutboundEnabled: boolPtr(true),
			OutboundProject: "team/two",
			Trigger:         &triggerConfig{Tags: []string{"support"}},
		})
		created, err := m.CreateIntegration(row)
		if err != nil {
			t.Fatalf("create: %v", err)
		}
		var cfg gitlabConfig
		if err := json.Unmarshal(created.Config, &cfg); err != nil {
			t.Fatalf("decode config: %v", err)
		}
		if len(cfg.Projects) != 1 || cfg.Projects[0] != "team/two" {
			t.Fatalf("projects = %v, want [team/two]", cfg.Projects)
		}
	})

	t.Run("github empty scope", func(t *testing.T) {
		row := integrationRowWithConfig(providerGitHub, "github empty scope", "token", githubConfig{
			InboundEnabled:     boolPtr(false),
			OutboundEnabled:    boolPtr(true),
			OutboundRepository: "acme/widgets",
			Trigger:            &triggerConfig{Tags: []string{"support"}},
		})
		created, err := m.CreateIntegration(row)
		if err != nil {
			t.Fatalf("create: %v", err)
		}
		var cfg githubConfig
		if err := json.Unmarshal(created.Config, &cfg); err != nil {
			t.Fatalf("decode config: %v", err)
		}
		if len(cfg.Repositories) != 1 || cfg.Repositories[0] != "acme/widgets" {
			t.Fatalf("repositories = %v, want [acme/widgets]", cfg.Repositories)
		}
	})
}

func TestIntegrationValidationRejectsInvalidGitHubBaseURL(t *testing.T) {
	m, _ := newIntegrationFixture(t, "integration_validation_github_base")
	row := integrationRowWithConfig(providerGitHub, "bad base", "token", githubConfig{
		BaseURL:        "ghe.example.com/api/v3",
		Repositories:   []string{"acme/widgets"},
		InboundEnabled: boolPtr(true),
	})
	row.InboxID = 1

	_, err := m.CreateIntegration(row)
	if err == nil {
		t.Fatal("invalid GitHub base URL was accepted")
	}
	requireErrorType(t, err, envelope.InputError)
}

func TestIntegrationCRUDAndEncryption(t *testing.T) {
	m, db := newIntegrationFixture(t, "integration_crud")

	created, err := m.CreateIntegration(gitlabRow("GitLab A", "team/project", "glpat-secret"))
	if err != nil {
		t.Fatalf("create GitLab: %v", err)
	}
	if created.ID == 0 {
		t.Fatal("created integration has no ID")
	}
	if created.APIToken != "glpat-secret" || created.WebhookSecret != "webhook-GitLab A" {
		t.Fatalf("secrets were not returned decrypted: %+v", created)
	}

	var storedToken, storedSecret string
	if err := db.QueryRow(`SELECT api_token, webhook_secret FROM integrations WHERE id = $1`, created.ID).
		Scan(&storedToken, &storedSecret); err != nil {
		t.Fatalf("reading stored secrets: %v", err)
	}
	if !crypto.IsEncrypted(storedToken) || !crypto.IsEncrypted(storedSecret) {
		t.Fatalf("secrets are stored in plaintext: token=%q secret=%q", storedToken, storedSecret)
	}

	if _, err := m.CreateIntegration(githubRow("GitHub A", []string{"acme/widgets"}, "ghp-secret")); err != nil {
		t.Fatalf("create GitHub: %v", err)
	}

	gitlabRows, err := m.ListIntegrations(providerGitLab)
	if err != nil || len(gitlabRows) != 1 {
		t.Fatalf("GitLab filter: rows=%d err=%v", len(gitlabRows), err)
	}
	githubRows, err := m.ListIntegrations(providerGitHub)
	if err != nil || len(githubRows) != 1 {
		t.Fatalf("GitHub filter: rows=%d err=%v", len(githubRows), err)
	}
	allRows, err := m.ListIntegrations("")
	if err != nil || len(allRows) != 2 {
		t.Fatalf("unfiltered list: rows=%d err=%v", len(allRows), err)
	}
	if !gitlabRows[0].RedactionEnabled {
		t.Fatal("GitLab summary did not report redaction enabled")
	}
	if !gitlabRows[0].AIRedactionEnabled {
		t.Fatal("GitLab summary did not report AI redaction enabled")
	}
	if githubRows[0].RedactionEnabled {
		t.Fatal("GitHub summary reported redaction enabled")
	}
	if githubRows[0].AIRedactionEnabled {
		t.Fatal("GitHub summary reported AI redaction enabled")
	}

	update := gitlabRow("GitLab renamed", "team/project", "glpat-secret")
	update.APIToken = ""
	update.AIRedactionKey = ""
	update.WebhookSecret = ""
	update.RedactionTerms = pq.StringArray{"secret", "token"}
	updated, err := m.UpdateIntegration(created.ID, update)
	if err != nil {
		t.Fatalf("update integration: %v", err)
	}
	if updated.Name != "GitLab renamed" || updated.APIToken != "glpat-secret" || updated.AIRedactionKey != "ai-GitLab A" {
		t.Fatalf("blank token or AI key did not preserve the stored value: %+v", updated)
	}
	if updated.WebhookSecret != "webhook-GitLab A" {
		t.Fatalf("blank webhook secret did not preserve the stored value: %+v", updated)
	}

	toggled, err := m.ToggleIntegration(created.ID)
	if err != nil {
		t.Fatalf("toggle integration: %v", err)
	}
	if toggled.Enabled {
		t.Fatal("toggle did not disable the instance")
	}

	if err := m.DeleteIntegration(created.ID); err != nil {
		t.Fatalf("delete integration: %v", err)
	}
	if _, err := m.GetIntegration(created.ID); err == nil {
		t.Fatal("deleted integration is still readable")
	}
}

func TestIntegrationCreatesWebhookSecretWhenBlank(t *testing.T) {
	m, _ := newIntegrationFixture(t, "integration_webhook_secret")
	row := githubRow("GitHub blank secret", []string{"acme/widgets"}, "")
	row.WebhookSecret = ""

	created, err := m.CreateIntegration(row)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.WebhookSecret == "" {
		t.Fatal("blank webhook secret was stored as empty")
	}
	if len(created.WebhookSecret) != 32 {
		t.Fatalf("webhook secret length = %d, want 32", len(created.WebhookSecret))
	}
}

func TestUpdateIntegrationBaselinesScionRepliesWhenEnabled(t *testing.T) {
	m, db := newIntegrationFixture(t, "integration_scion_reply_baseline")
	cfg := scionConfig{
		BaseURL:      "https://scion.test",
		Repositories: []string{"team/project"},
	}
	created, err := m.CreateIntegration(integrationRowWithConfig(providerScion, "Scion", "token", cfg))
	if err != nil {
		t.Fatalf("create Scion integration: %v", err)
	}

	var contactID int
	if err := db.Get(&contactID, `INSERT INTO users (type, email, first_name, last_name)
		VALUES ('contact', 'contact@example.com', 'Contact', '') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	var inboxID int
	if err := db.Get(&inboxID, `INSERT INTO inboxes (name, channel) VALUES ('Scion', 'email') RETURNING id`); err != nil {
		t.Fatal(err)
	}
	var conversationUUID string
	if err := db.Get(&conversationUUID, `INSERT INTO conversations (contact_id, inbox_id, status_id)
		VALUES ($1, $2, (SELECT id FROM conversation_statuses LIMIT 1)) RETURNING uuid`, contactID, inboxID); err != nil {
		t.Fatal(err)
	}

	mapping, err := m.insertScionIssue(created.ID, conversationUUID, "", "team/project", 7,
		"https://scion.test/team/project/issues/7", "open", 0, 0, 0, "")
	if err != nil || mapping == nil {
		t.Fatalf("inserting mapping: mapping=%+v err=%v", mapping, err)
	}
	insertMessage := func(messageType, status string, private bool, text string) int64 {
		t.Helper()
		var id int64
		if err := db.Get(&id, `INSERT INTO conversation_messages
			(type, status, private, conversation_id, content_type, content, text_content, sender_id, sender_type)
			SELECT $2, $3, $4, c.id, 'text', $5, $5, c.contact_id, 'agent'
			FROM conversations c WHERE c.uuid = $1
			RETURNING id`, conversationUUID, messageType, status, private, text); err != nil {
			t.Fatal(err)
		}
		return id
	}

	insertMessage("outgoing", "sent", false, "existing reply")
	insertMessage("incoming", "received", false, "customer reply")
	insertMessage("outgoing", "sent", true, "private note")
	latestPublicReplyID := insertMessage("outgoing", "sent", false, "latest existing reply")

	cfg.SyncReplies = boolPtr(true)
	if _, err := m.UpdateIntegration(created.ID, integrationRowWithConfig(providerScion, "Scion", "token", cfg)); err != nil {
		t.Fatalf("enabling Scion reply sync: %v", err)
	}
	mapping, err = m.getScionIssue(created.ID, conversationUUID, "")
	if err != nil || mapping == nil {
		t.Fatalf("reading mapping after enabling replies: mapping=%+v err=%v", mapping, err)
	}
	if mapping.LastOutgoingMessageID != latestPublicReplyID {
		t.Fatalf("baseline after enabling replies = %d, want %d", mapping.LastOutgoingMessageID, latestPublicReplyID)
	}

	insertMessage("outgoing", "sent", false, "reply after enabling")
	if _, err := m.UpdateIntegration(created.ID, integrationRowWithConfig(providerScion, "Scion", "token", cfg)); err != nil {
		t.Fatalf("updating an already enabled Scion reply sync: %v", err)
	}
	mapping, err = m.getScionIssue(created.ID, conversationUUID, "")
	if err != nil || mapping == nil {
		t.Fatalf("reading mapping after repeat update: mapping=%+v err=%v", mapping, err)
	}
	if mapping.LastOutgoingMessageID != latestPublicReplyID {
		t.Fatalf("repeat update moved baseline to %d, want %d", mapping.LastOutgoingMessageID, latestPublicReplyID)
	}
}

func TestGetIntegrationProviderReadsWithoutDecryptingSecrets(t *testing.T) {
	m, db := newIntegrationFixture(t, "get_integration_provider")
	created, err := m.CreateIntegration(gitlabRow("GitLab provider", "team/project", "glpat-secret"))
	if err != nil {
		t.Fatalf("create integration: %v", err)
	}

	provider, err := m.GetIntegrationProvider(created.ID)
	if err != nil {
		t.Fatalf("get provider: %v", err)
	}
	if provider != providerGitLab {
		t.Fatalf("provider = %q, want %q", provider, providerGitLab)
	}

	if _, err := m.GetIntegrationProvider(999999); err == nil {
		t.Fatal("missing integration returned a provider")
	} else {
		requireErrorType(t, err, envelope.NotFoundError)
	}

	damaged := "enc:!!!"
	if _, err := db.Exec(`UPDATE integrations SET webhook_secret = $1 WHERE id = $2`, damaged, created.ID); err != nil {
		t.Fatalf("damaging webhook secret: %v", err)
	}
	if !crypto.IsEncrypted(damaged) {
		t.Fatalf("%q is not recognized as encrypted", damaged)
	}
	if _, err := m.GetIntegration(created.ID); err == nil {
		t.Fatal("GetIntegration unexpectedly decrypted the damaged secret")
	}
	provider, err = m.GetIntegrationProvider(created.ID)
	if err != nil || provider != providerGitLab {
		t.Fatalf("provider with damaged secret = %q, err = %v", provider, err)
	}
}

func TestIntegrationGitLabProjectConflict(t *testing.T) {
	m, _ := newIntegrationFixture(t, "integration_gitlab_conflict")

	if _, err := m.CreateIntegration(gitlabRow("GitLab A", "team/project", "token-a")); err != nil {
		t.Fatalf("create first: %v", err)
	}
	_, err := m.CreateIntegration(gitlabRow("GitLab B", "team/project", "token-b"))
	requireErrorType(t, err, envelope.ConflictError)
}

func TestIntegrationGitHubRepositoryOverlap(t *testing.T) {
	m, _ := newIntegrationFixture(t, "integration_github_overlap")

	if _, err := m.CreateIntegration(githubRow("GitHub A", []string{"acme/a", "acme/b"}, "token-a")); err != nil {
		t.Fatalf("create first: %v", err)
	}
	_, err := m.CreateIntegration(githubRow("GitHub B", []string{"acme/c", "acme/b"}, "token-b"))
	requireErrorType(t, err, envelope.ConflictError)
}
