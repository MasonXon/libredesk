package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/valyala/fasthttp"
	"github.com/zerodha/logf"
)

func signScionWebhook(body []byte, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func TestScionWebhookSignatureMismatchWarnsOnceUntilAccepted(t *testing.T) {
	app, db := newIntegrationHistoryApp(t, "integration_scion_webhook_warning_throttle")
	var logs bytes.Buffer
	lo := logf.New(logf.Opts{Writer: &logs})
	app.lo = &lo

	id := insertIntegrationForTest(t, db, "scion", "secret", true)
	otherID := insertIntegrationForTest(t, db, "scion", "other-secret", true)
	body := []byte(`{"id":"evt-1","type":"issue.created"}`)

	for attempt := 0; attempt < 4; attempt++ {
		ctx := postScionWebhook(t, app, id, body, "sha256=invalid")
		if got := ctx.Response.StatusCode(); got != fasthttp.StatusForbidden {
			t.Fatalf("attempt %d: status = %d, want %d; body=%s", attempt, got, fasthttp.StatusForbidden, ctx.Response.Body())
		}
	}
	if got := strings.Count(logs.String(), "Scion webhook rejected: signature mismatch"); got != 1 {
		t.Fatalf("warnings after retries = %d, want 1\n%s", got, logs.String())
	}

	ctx := postScionWebhook(t, app, otherID, body, "sha256=invalid")
	if got := ctx.Response.StatusCode(); got != fasthttp.StatusForbidden {
		t.Fatalf("other integration status = %d, want %d; body=%s", got, fasthttp.StatusForbidden, ctx.Response.Body())
	}
	if got := strings.Count(logs.String(), "Scion webhook rejected: signature mismatch"); got != 2 {
		t.Fatalf("warnings after other integration = %d, want 2\n%s", got, logs.String())
	}

	validBody := []byte(`{"schema":"unsupported"}`)
	ctx = postScionWebhook(t, app, id, validBody, signScionWebhook(validBody, "secret"))
	if strings.Contains(string(ctx.Response.Body()), "invalid webhook signature") {
		t.Fatalf("valid signature was rejected: body=%s", ctx.Response.Body())
	}

	ctx = postScionWebhook(t, app, id, body, "sha256=invalid")
	if got := ctx.Response.StatusCode(); got != fasthttp.StatusForbidden {
		t.Fatalf("status after accepted delivery = %d, want %d; body=%s", got, fasthttp.StatusForbidden, ctx.Response.Body())
	}
	if got := strings.Count(logs.String(), "Scion webhook rejected: signature mismatch"); got != 3 {
		t.Fatalf("warnings after accepted delivery = %d, want 3\n%s", got, logs.String())
	}
}
