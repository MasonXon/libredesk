package main

import (
	"bytes"
	"encoding/json"
	"io"
	"strconv"
	"strings"
	"testing"

	"github.com/abhinavxd/libredesk/internal/integration"
	integrationModels "github.com/abhinavxd/libredesk/internal/integration/models"
	"github.com/abhinavxd/libredesk/internal/setting"
	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/jmoiron/sqlx"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
	"github.com/zerodha/logf"
)

const integrationHistoryTestKey = "integration-test-key-32-bytes!!!"

func newIntegrationHistoryApp(t *testing.T, name string) (*App, *sqlx.DB) {
	t.Helper()
	db := testutil.NewDB(t, name)
	lo := logf.New(logf.Opts{Writer: io.Discard})
	lcl := testutil.NewI18n(t)
	settings, err := setting.New(setting.Opts{DB: db, Lo: &lo})
	if err != nil {
		t.Fatalf("creating setting manager: %v", err)
	}
	mgr, err := integration.New(integration.Opts{
		DB:            db,
		Lo:            &lo,
		I18n:          lcl,
		Settings:      settings,
		EncryptionKey: integrationHistoryTestKey,
	})
	if err != nil {
		t.Fatalf("creating integration manager: %v", err)
	}
	return &App{integration: mgr, setting: settings, i18n: lcl, lo: &lo}, db
}

func insertIntegrationForTest(t *testing.T, db *sqlx.DB, provider, secret string, enabled bool) int {
	t.Helper()
	var id int
	err := db.Get(&id, `
		INSERT INTO integrations (provider, name, enabled, sync_interval, webhook_secret, config)
		VALUES ($1, $2, $3, '60s', $4, $5)
		RETURNING id`,
		provider, provider+" integration", enabled, secret,
		`{"base_url":"http://127.0.0.1:1","repositories":["acme/widgets"],"inbound_enabled":true}`)
	if err != nil {
		t.Fatalf("inserting %s integration: %v", provider, err)
	}
	return id
}

func runHistoryRequest(t *testing.T, app *App, id, query string) *fasthttp.RequestCtx {
	t.Helper()
	ctx := &fasthttp.RequestCtx{}
	ctx.Init(&fasthttp.Request{}, nil, nil)
	ctx.Request.Header.SetMethod("GET")
	ctx.Request.SetRequestURI(testAppBaseURL + "/api/v1/integrations/" + id + "/history" + query)
	ctx.SetUserValue("id", id)
	if err := handleGetIntegrationHistory(&fastglue.Request{RequestCtx: ctx, Context: app}); err != nil {
		t.Fatalf("handleGetIntegrationHistory: %v", err)
	}
	return ctx
}

func decodeHistoryResponse(t *testing.T, ctx *fasthttp.RequestCtx) envelopeHistory {
	t.Helper()
	var response envelopeHistory
	if err := json.Unmarshal(ctx.Response.Body(), &response); err != nil {
		t.Fatalf("decode history response: %v; body=%s", err, ctx.Response.Body())
	}
	return response
}

type envelopeHistory struct {
	Data struct {
		Results    []integrationModels.TriggerLog `json:"results"`
		Total      int                            `json:"total"`
		PerPage    int                            `json:"per_page"`
		TotalPages int                            `json:"total_pages"`
		Page       int                            `json:"page"`
	} `json:"data"`
}

func TestHandleGetIntegrationHistoryRejectsInvalidID(t *testing.T) {
	app, _ := newIntegrationHistoryApp(t, "integration_history_invalid_id")
	for _, id := range []string{"0", "-1", "not-a-number"} {
		ctx := runHistoryRequest(t, app, id, "")
		if got := ctx.Response.StatusCode(); got != fasthttp.StatusBadRequest {
			t.Fatalf("id %q: status = %d, want %d; body=%s", id, got, fasthttp.StatusBadRequest, ctx.Response.Body())
		}
	}
}

func TestHandleGetIntegrationHistoryNotFound(t *testing.T) {
	app, _ := newIntegrationHistoryApp(t, "integration_history_not_found")
	ctx := runHistoryRequest(t, app, "999999", "")
	if got := ctx.Response.StatusCode(); got != fasthttp.StatusNotFound {
		t.Fatalf("status = %d, want %d; body=%s", got, fasthttp.StatusNotFound, ctx.Response.Body())
	}
}

func TestHandleGetIntegrationHistoryRejectsOtherProviders(t *testing.T) {
	app, db := newIntegrationHistoryApp(t, "integration_history_other_providers")
	for _, provider := range []string{"gitlab", "github"} {
		id := insertIntegrationForTest(t, db, provider, "secret", true)
		ctx := runHistoryRequest(t, app, strconv.Itoa(id), "")
		if got := ctx.Response.StatusCode(); got != fasthttp.StatusNotFound {
			t.Fatalf("%s: status = %d, want %d; body=%s", provider, got, fasthttp.StatusNotFound, ctx.Response.Body())
		}
	}
}

func TestHandleGetIntegrationHistoryReturnsScionLogs(t *testing.T) {
	app, db := newIntegrationHistoryApp(t, "integration_history_scion_logs")
	id := insertIntegrationForTest(t, db, "scion", "secret", true)

	if _, err := db.Exec(`
		INSERT INTO integration_trigger_logs
			(integration_id, source, event, event_id, status, http_status, http_status_scope, repo, issue_number, message, duration_ms, created_at)
		VALUES
			($1, 'webhook', 'issue.created', 'evt-1', 'success', 0, '', 'acme/widgets', 1, '', 10, '2026-01-01 00:00:01Z'),
			($1, 'webhook', 'issue.updated', 'evt-2', 'failed', 502, 'upstream', 'acme/widgets', 2, 'scion down', 20, '2026-01-01 00:00:02Z'),
			($1, 'webhook', 'issue.created', 'evt-3', 'failed', 403, 'response', '', 0, 'invalid signature', 30, '2026-01-01 00:00:03Z')
	`, id); err != nil {
		t.Fatalf("seeding trigger logs: %v", err)
	}

	ctx := runHistoryRequest(t, app, strconv.Itoa(id), "?page=2&page_size=2")
	if got := ctx.Response.StatusCode(); got != fasthttp.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", got, fasthttp.StatusOK, ctx.Response.Body())
	}
	response := decodeHistoryResponse(t, ctx)
	if response.Data.Page != 2 || response.Data.PerPage != 2 || response.Data.Total != 3 || response.Data.TotalPages != 2 {
		t.Fatalf("pagination = %+v, want page 2/2 of 3 in 2 pages", response.Data)
	}
	if len(response.Data.Results) != 1 || response.Data.Results[0].EventID != "evt-1" {
		t.Fatalf("page 2 results = %+v, want the oldest row", response.Data.Results)
	}

	ctx = runHistoryRequest(t, app, strconv.Itoa(id), "?page=1&page_size=2")
	response = decodeHistoryResponse(t, ctx)
	if len(response.Data.Results) != 2 {
		t.Fatalf("page 1 results = %d, want 2", len(response.Data.Results))
	}
	newest, older := response.Data.Results[0], response.Data.Results[1]
	if newest.EventID != "evt-3" || newest.HTTPStatusScope != "response" || newest.HTTPStatus != 403 {
		t.Fatalf("newest log = %+v", newest)
	}
	if older.EventID != "evt-2" || older.HTTPStatusScope != "upstream" || older.HTTPStatus != 502 {
		t.Fatalf("older log = %+v", older)
	}

	ctx = runHistoryRequest(t, app, strconv.Itoa(id), "?page_size=100000")
	response = decodeHistoryResponse(t, ctx)
	if response.Data.PerPage != maxPageSize {
		t.Fatalf("per_page = %d, want %d", response.Data.PerPage, maxPageSize)
	}

	ctx = runHistoryRequest(t, app, strconv.Itoa(id), "")
	response = decodeHistoryResponse(t, ctx)
	if response.Data.Page != 1 || response.Data.PerPage != 30 {
		t.Fatalf("default pagination = %+v, want page 1 with 30 per page", response.Data)
	}
}

func TestHandleGetIntegrationHistoryWorksWhenSecretsUndecryptable(t *testing.T) {
	app, db := newIntegrationHistoryApp(t, "integration_history_damaged_secret")
	id := insertIntegrationForTest(t, db, "scion", "enc:!!!", true)

	ctx := runHistoryRequest(t, app, strconv.Itoa(id), "")
	if got := ctx.Response.StatusCode(); got != fasthttp.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", got, fasthttp.StatusOK, ctx.Response.Body())
	}
}

func postScionWebhook(t *testing.T, app *App, id int, body []byte, signature string) *fasthttp.RequestCtx {
	t.Helper()
	ctx := &fasthttp.RequestCtx{}
	ctx.Init(&fasthttp.Request{}, nil, nil)
	ctx.Request.Header.SetMethod("POST")
	ctx.Request.SetRequestURI(testAppBaseURL + "/webhooks/integrations/scion/" + strconv.Itoa(id))
	ctx.Request.SetBody(body)
	if signature != "" {
		ctx.Request.Header.Set("X-Scion-Signature-256", signature)
	}
	ctx.SetUserValue("provider", "scion")
	ctx.SetUserValue("id", strconv.Itoa(id))
	if err := handleIntegrationWebhook(&fastglue.Request{RequestCtx: ctx, Context: app}); err != nil {
		t.Fatalf("handleIntegrationWebhook: %v", err)
	}
	return ctx
}

func TestHandleIntegrationWebhookRejectionsRecordBoundedLogs(t *testing.T) {
	app, db := newIntegrationHistoryApp(t, "integration_webhook_rejections")
	id := insertIntegrationForTest(t, db, "scion", "secret", true)

	largePayload := []byte(`{"id":"` + strings.Repeat("i", 1<<20) + `","type":"issue.created","repo":"acme/widgets","number":"99999999999"}`)
	ctx := postScionWebhook(t, app, id, largePayload, "invalid-signature")
	if got := ctx.Response.StatusCode(); got != fasthttp.StatusForbidden {
		t.Fatalf("bad signature status = %d, want %d; body=%s", got, fasthttp.StatusForbidden, ctx.Response.Body())
	}

	oversizedBody := bytes.Repeat([]byte("x"), maxIntegrationWebhookBody+1)
	ctx = postScionWebhook(t, app, id, oversizedBody, "")
	if got := ctx.Response.StatusCode(); got != fasthttp.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body status = %d, want %d; body=%s", got, fasthttp.StatusRequestEntityTooLarge, ctx.Response.Body())
	}

	if _, err := db.Exec(`UPDATE integrations SET webhook_secret = '' WHERE id = $1`, id); err != nil {
		t.Fatalf("clearing webhook secret: %v", err)
	}
	ctx = postScionWebhook(t, app, id, []byte(`{}`), "")
	if got := ctx.Response.StatusCode(); got != fasthttp.StatusForbidden {
		t.Fatalf("missing secret status = %d, want %d; body=%s", got, fasthttp.StatusForbidden, ctx.Response.Body())
	}

	rows, err := db.Query(`
		SELECT event, event_id, repo, issue_number, http_status, http_status_scope, message
		FROM integration_trigger_logs
		WHERE integration_id = $1
		ORDER BY id`, id)
	if err != nil {
		t.Fatalf("querying trigger logs: %v", err)
	}
	defer rows.Close()

	wantStatuses := []int{fasthttp.StatusForbidden, fasthttp.StatusRequestEntityTooLarge, fasthttp.StatusForbidden}
	index := 0
	for rows.Next() {
		var (
			event, eventID, repo, scope, message string
			issueNumber, status                  int
		)
		if err := rows.Scan(&event, &eventID, &repo, &issueNumber, &status, &scope, &message); err != nil {
			t.Fatalf("scanning trigger log: %v", err)
		}
		if index >= len(wantStatuses) {
			t.Fatalf("unexpected extra rejection row: %+v", message)
		}
		if status != wantStatuses[index] || scope != "response" {
			t.Fatalf("row %d HTTP fields: status=%d scope=%q, want %d/response", index, status, scope, wantStatuses[index])
		}
		if event != "" || eventID != "" || repo != "" || issueNumber != 0 {
			t.Fatalf("row %d stored untrusted payload metadata: event=%q event_id=%q repo=%q issue=%d", index, event, eventID, repo, issueNumber)
		}
		if len(message) == 0 || len(message) > 256 {
			t.Fatalf("row %d message length = %d, want a bounded non-empty message", index, len(message))
		}
		index++
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterating trigger logs: %v", err)
	}
	if index != len(wantStatuses) {
		t.Fatalf("rejection rows = %d, want %d", index, len(wantStatuses))
	}
}
