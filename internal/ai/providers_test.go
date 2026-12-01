package ai

import (
	"testing"

	"github.com/abhinavxd/libredesk/internal/ai/models"
	"github.com/abhinavxd/libredesk/internal/crypto"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/jmoiron/sqlx"
	"github.com/zerodha/logf"
)

func newProviderTestManager(t *testing.T) (*Manager, *sqlx.DB) {
	t.Helper()
	db := testutil.NewDB(t, "ai_provider_crud")
	// schema.sql seeds a default completion and embedding provider; the tests
	// need to start from an empty table.
	if _, err := db.Exec(`DELETE FROM ai_providers`); err != nil {
		t.Fatalf("clearing seeded AI providers: %v", err)
	}
	lo := logf.New(logf.Opts{})
	m, err := New(Opts{
		Ctx:           t.Context(),
		DB:            db,
		Lo:            &lo,
		I18n:          testutil.NewI18n(t),
		EncryptionKey: testEncryptionKey,
	})
	if err != nil {
		t.Fatalf("creating the AI manager: %v", err)
	}
	t.Cleanup(m.Close)
	return m, db
}

func createProvider(t *testing.T, m *Manager, name, providerType, model string, isDefault bool) ProviderView {
	t.Helper()
	view, err := m.CreateProvider(name, providerType, models.ProviderConfig{Model: model}, isDefault)
	if err != nil {
		t.Fatalf("creating provider %q: %v", name, err)
	}
	return view
}

func defaultIDs(t *testing.T, views []ProviderView) []int {
	t.Helper()
	ids := []int{}
	for _, view := range views {
		if view.IsDefault {
			ids = append(ids, view.ID)
		}
	}
	return ids
}

// TestProviderDefaultsArePerType covers several providers of one type, the
// default switch, and the first provider of a type becoming its default.
func TestProviderDefaultsArePerType(t *testing.T) {
	m, _ := newProviderTestManager(t)

	first := createProvider(t, m, "completion one", models.ProviderTypeCompletion, "gpt-a", false)
	if !first.IsDefault {
		t.Fatalf("the first completion provider is not the default")
	}

	second := createProvider(t, m, "completion two", models.ProviderTypeCompletion, "gpt-b", true)
	third := createProvider(t, m, "completion three", models.ProviderTypeCompletion, "gpt-c", false)

	providers, err := m.ListProviders(models.ProviderTypeCompletion)
	if err != nil {
		t.Fatalf("listing completion providers: %v", err)
	}
	if len(providers) != 3 {
		t.Fatalf("completion providers = %d, want 3", len(providers))
	}
	if got := defaultIDs(t, providers); len(got) != 1 || got[0] != second.ID {
		t.Fatalf("completion defaults = %v, want just provider %d", got, second.ID)
	}
	if providers[0].ID != second.ID {
		t.Fatalf("the default is not listed first: %d", providers[0].ID)
	}

	// A different type keeps its own default.
	embedding := createProvider(t, m, "embedding one", models.ProviderTypeEmbedding, "text-embedding", false)
	if !embedding.IsDefault {
		t.Fatalf("the first embedding provider is not the default")
	}
	if _, err := m.GetProviderByID(second.ID); err != nil {
		t.Fatalf("reading the completion default: %v", err)
	}

	if _, err := m.SetDefaultProvider(third.ID); err != nil {
		t.Fatalf("switching the completion default: %v", err)
	}
	providers, err = m.ListProviders(models.ProviderTypeCompletion)
	if err != nil {
		t.Fatalf("listing completion providers after the switch: %v", err)
	}
	if got := defaultIDs(t, providers); len(got) != 1 || got[0] != third.ID {
		t.Fatalf("completion defaults after the switch = %v, want just provider %d", got, third.ID)
	}
}

// TestDeleteDefaultProviderFallsBack covers deleting the provider in use.
func TestDeleteDefaultProviderFallsBack(t *testing.T) {
	m, _ := newProviderTestManager(t)

	first := createProvider(t, m, "completion one", models.ProviderTypeCompletion, "gpt-a", false)
	second := createProvider(t, m, "completion two", models.ProviderTypeCompletion, "gpt-b", true)

	if err := m.DeleteProvider(second.ID); err != nil {
		t.Fatalf("deleting the default provider: %v", err)
	}
	providers, err := m.ListProviders(models.ProviderTypeCompletion)
	if err != nil {
		t.Fatalf("listing after delete: %v", err)
	}
	if got := defaultIDs(t, providers); len(got) != 1 || got[0] != first.ID {
		t.Fatalf("defaults after deleting the default = %v, want just provider %d", got, first.ID)
	}

	if err := m.DeleteProvider(first.ID); err != nil {
		t.Fatalf("deleting the last provider: %v", err)
	}
	providers, err = m.ListProviders(models.ProviderTypeCompletion)
	if err != nil {
		t.Fatalf("listing after deleting the last provider: %v", err)
	}
	if len(providers) != 0 {
		t.Fatalf("providers after deleting the last one = %d, want 0", len(providers))
	}
}

// TestUpdateProviderKeepsStoredKey checks a masked api_key from the edit form
// does not overwrite the encrypted key.
func TestUpdateProviderKeepsStoredKey(t *testing.T) {
	m, db := newProviderTestManager(t)

	created, err := m.CreateProvider("completion", models.ProviderTypeCompletion, models.ProviderConfig{
		Model:  "gpt",
		APIKey: "sk-live-secret",
	}, false)
	if err != nil {
		t.Fatalf("creating a provider with a key: %v", err)
	}
	if !created.HasAPIKey {
		t.Fatalf("the saved key was not reported")
	}

	var stored string
	if err := db.Get(&stored, `SELECT config->>'api_key' FROM ai_providers WHERE id = $1`, created.ID); err != nil {
		t.Fatalf("reading the stored key: %v", err)
	}
	plain, err := crypto.Decrypt(stored, testEncryptionKey)
	if err != nil {
		t.Fatalf("decrypting the stored key: %v", err)
	}
	if plain != "sk-live-secret" {
		t.Fatalf("stored key = %q", plain)
	}

	if _, err := m.UpdateProvider(created.ID, "completion renamed", models.ProviderConfig{
		Model:  "gpt-2",
		APIKey: created.Config.APIKey,
	}, false); err != nil {
		t.Fatalf("updating with the masked key: %v", err)
	}

	if err := db.Get(&stored, `SELECT config->>'api_key' FROM ai_providers WHERE id = $1`, created.ID); err != nil {
		t.Fatalf("reading the stored key after update: %v", err)
	}
	if stored == "" {
		t.Fatalf("updating with the masked key wiped the stored key")
	}
	plain, err = crypto.Decrypt(stored, testEncryptionKey)
	if err != nil {
		t.Fatalf("decrypting the stored key after update: %v", err)
	}
	if plain != "sk-live-secret" {
		t.Fatalf("stored key after update = %q", plain)
	}
}

// TestCreateProviderRejectsDuplicateName covers the unique provider name.
func TestCreateProviderRejectsDuplicateName(t *testing.T) {
	m, _ := newProviderTestManager(t)

	createProvider(t, m, "completion", models.ProviderTypeCompletion, "gpt", false)
	_, err := m.CreateProvider("completion", models.ProviderTypeCompletion, models.ProviderConfig{Model: "gpt-2"}, false)
	if err == nil {
		t.Fatalf("a duplicate provider name was accepted")
	}
	response, ok := err.(envelope.Error)
	if !ok || response.ErrorType != envelope.ConflictError {
		t.Fatalf("duplicate name error = %v, want a conflict", err)
	}
}

// TestProviderTypeIsValidated covers rejecting an unknown provider type.
func TestProviderTypeIsValidated(t *testing.T) {
	m, _ := newProviderTestManager(t)

	if _, err := m.CreateProvider("invalid", "vision", models.ProviderConfig{Model: "x"}, false); err == nil {
		t.Fatalf("an unknown provider type was accepted")
	}
	if _, err := m.ListProviders("vision"); err == nil {
		t.Fatalf("listing an unknown provider type succeeded")
	}
}
