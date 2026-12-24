package oidc

import (
	"testing"

	"github.com/abhinavxd/libredesk/internal/oidc/models"
	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/zerodha/logf"
)

type testSettings struct{}

func (testSettings) GetAppRootURL() (string, error) {
	return "https://app.example.com", nil
}

func TestOIDCRequireApprovalRoundTrip(t *testing.T) {
	db := testutil.NewDB(t, "oidc_require_approval")
	lo := logf.New(logf.Opts{})
	manager, err := New(Opts{
		DB:            db,
		Lo:            &lo,
		I18n:          testutil.NewI18n(t),
		EncryptionKey: "0123456789abcdef0123456789abcdef",
	}, testSettings{})
	if err != nil {
		t.Fatal(err)
	}

	created, err := manager.Create(models.OIDC{
		Name:         "Default",
		Provider:     "Custom",
		ProviderURL:  "https://id.example.com",
		ClientID:     "client",
		ClientSecret: "secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.RequireApproval {
		t.Fatal("created provider must default to require_approval=false")
	}

	updated, err := manager.Update(created.ID, models.OIDC{
		Name:            "Approval",
		Provider:        "Custom",
		ProviderURL:     "https://id.example.com",
		ClientID:        "client",
		ClientSecret:    "secret",
		Enabled:         true,
		VerifyEmail:     true,
		RequireApproval: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !updated.RequireApproval {
		t.Fatal("updated provider lost require_approval=true")
	}

	loaded, err := manager.Get(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.RequireApproval {
		t.Fatal("get did not return require_approval=true")
	}
}
