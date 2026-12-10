package integration

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"

	"github.com/zerodha/logf"
)

func TestVerifyScionSignature(t *testing.T) {
	body := []byte(`{"schema":"scion.hub.event/v1","type":"issue.created"}`)
	secret := "test" + "-signing-key"
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	signature := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	if !VerifyScionSignature(body, signature, secret) {
		t.Fatal("valid signature was rejected")
	}
	if !VerifyScionSignature(body, signature, "first-key, "+secret) {
		t.Fatal("signature was not checked against every listed secret")
	}
	if VerifyScionSignature(body, signature, "other-key") {
		t.Fatal("signature with another key was accepted")
	}
	if VerifyScionSignature(body, "sha256=deadbeef", secret) {
		t.Fatal("malformed signature was accepted")
	}
	if VerifyScionSignature(body, "", secret) || VerifyScionSignature(body, signature, "") {
		t.Fatal("empty signature or secret was accepted")
	}
}

func TestScionWebhookPayloadDecodes(t *testing.T) {
	var payload scionWebhookPayload
	if err := json.Unmarshal([]byte(`{
		"schema": "scion.hub.event/v1",
		"id": "evt-1",
		"type": "issue.commented",
		"repo": "acme/widgets",
		"actor": "alice",
		"subject_kind": "issue",
		"number": "7",
		"labels": [{"name": "bug"}],
		"url": "https://scion.example.com/acme/widgets/issues/7"
	}`), &payload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if payload.Number != 7 || payload.Type != "issue.commented" || payload.Repo != "acme/widgets" {
		t.Fatalf("payload = %+v", payload)
	}
	if len(payload.Labels) != 1 || payload.Labels[0] != "bug" {
		t.Fatalf("labels = %v", payload.Labels)
	}
}

func TestScionWebhookIgnoresUnrelatedEvents(t *testing.T) {
	lo := logf.New(logf.Opts{})
	m := &Manager{lo: &lo}
	cfg := Config{
		ScionEnabled:        true,
		ScionBaseURL:        "http://127.0.0.1:1",
		ScionToken:          "token",
		ScionRepositories:   []string{"acme/widgets"},
		ScionInboundEnabled: true,
	}

	for _, body := range []string{
		// Another subject kind.
		`{"schema":"scion.hub.event/v1","type":"issue.created","subject_kind":"review","repo":"acme/widgets","number":1}`,
		// Another repository.
		`{"schema":"scion.hub.event/v1","type":"issue.created","subject_kind":"issue","repo":"acme/other","number":1}`,
		// Another event family.
		`{"schema":"scion.hub.event/v1","type":"release.published","subject_kind":"release","repo":"acme/widgets","number":1}`,
		// Another payload schema.
		`{"schema":"scion.event/v1","type":"issue.created","repo":"acme/widgets","number":1}`,
		// A test delivery.
		`{"schema":"scion.hub.event/v1","type":"ping","repo":"acme/widgets","number":0}`,
	} {
		if err := m.HandleScionWebhook(context.Background(), cfg, []byte(body)); err != nil {
			t.Fatalf("unrelated webhook returned an error: %v (body %s)", err, body)
		}
	}
}

// TestScionWebhookMatchesOrganizationScope covers an organization issue event:
// the payload says org:{org}, the integration stores orgs/{org}.
func TestScionWebhookMatchesOrganizationScope(t *testing.T) {
	cfg := Config{ScionRepositories: []string{"orgs/acme/widgets"}}
	for _, repo := range []string{"org:acme/widgets", "orgs/acme/widgets", "orgs/acme/widgets/"} {
		if got := scionWebhookRepo(cfg, repo); got != "orgs/acme/widgets" {
			t.Errorf("scionWebhookRepo(%q) = %q, want orgs/acme/widgets", repo, got)
		}
	}
	for _, repo := range []string{"", "org:acme/other", "acme/widgets/"} {
		if got := scionWebhookRepo(cfg, repo); got != "" {
			t.Errorf("scionWebhookRepo(%q) = %q, want no match", repo, got)
		}
	}
}

func TestScionWebhookRequiresEnabledIntegration(t *testing.T) {
	lo := logf.New(logf.Opts{})
	m := &Manager{lo: &lo}
	if err := m.HandleScionWebhook(context.Background(), Config{}, []byte(`{}`)); err != ErrWebhookNotConfigured {
		t.Fatalf("error = %v, want ErrWebhookNotConfigured", err)
	}
}
