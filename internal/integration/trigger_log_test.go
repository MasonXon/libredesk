package integration

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	smodels "github.com/abhinavxd/libredesk/internal/conversation/status/models"
	"github.com/abhinavxd/libredesk/internal/integration/models"
	"github.com/jmoiron/sqlx"
	"github.com/zerodha/logf"
)

func insertTriggerLogIntegration(t *testing.T, db *sqlx.DB) int {
	t.Helper()
	var id int
	if err := db.Get(&id, `INSERT INTO integrations (provider, name) VALUES ('scion', 'Scion') RETURNING id`); err != nil {
		t.Fatalf("creating integration: %v", err)
	}
	return id
}

func TestTriggerLogHistoryPersistsAndPaginates(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "trigger_log_history")
	integrationID := insertTriggerLogIntegration(t, db)

	longMessage := strings.Repeat("x", maxTriggerLogMessage+50)
	m.recordTriggerLog(models.TriggerLog{
		IntegrationID:    integrationID,
		Source:           triggerSourceWebhook,
		Event:            "issue.created",
		EventID:          "evt-1",
		Status:           triggerStatusSuccess,
		HTTPStatus:       http.StatusOK,
		Repo:             "acme/widgets",
		IssueNumber:      7,
		ConversationUUID: conversationUUID,
		RuleID:           "rule-1",
		Message:          longMessage,
		DurationMs:       42,
	})
	m.recordTriggerLog(models.TriggerLog{
		IntegrationID: integrationID,
		Source:        triggerSourceWebhook,
		Event:         "issue.updated",
		EventID:       "evt-2",
		Status:        triggerStatusFailed,
		HTTPStatus:    http.StatusBadGateway,
		Message:       "upstream failed",
		DurationMs:    17,
	})

	logs, total, err := m.ListTriggerLogs(integrationID, 1, 1)
	if err != nil {
		t.Fatalf("listing page 1: %v", err)
	}
	if total != 2 || len(logs) != 1 {
		t.Fatalf("page 1: total=%d logs=%d, want total 2 and one row", total, len(logs))
	}
	if logs[0].Status != triggerStatusFailed || logs[0].EventID != "evt-2" || logs[0].HTTPStatus != http.StatusBadGateway {
		t.Fatalf("newest log = %+v", logs[0])
	}
	if logs[0].ConversationUUID != "" || logs[0].Message != "upstream failed" || logs[0].DurationMs != 17 {
		t.Fatalf("newest log fields = %+v", logs[0])
	}

	logs, total, err = m.ListTriggerLogs(integrationID, 2, 1)
	if err != nil {
		t.Fatalf("listing page 2: %v", err)
	}
	if total != 2 || len(logs) != 1 {
		t.Fatalf("page 2: total=%d logs=%d, want total 2 and one row", total, len(logs))
	}
	oldest := logs[0]
	if oldest.Status != triggerStatusSuccess || oldest.ConversationUUID != conversationUUID || oldest.RuleID != "rule-1" {
		t.Fatalf("oldest log = %+v", oldest)
	}
	if oldest.Repo != "acme/widgets" || oldest.IssueNumber != 7 || oldest.EventID != "evt-1" || oldest.DurationMs != 42 {
		t.Fatalf("oldest log fields = %+v", oldest)
	}
	if oldest.HTTPStatusScope != "" || oldest.HTTPStatus != http.StatusOK {
		t.Fatalf("oldest log HTTP fields = %+v", oldest)
	}
	if want := strings.Repeat("x", maxTriggerLogMessage) + "…"; oldest.Message != want {
		t.Fatalf("truncated message length = %d, want %d", len(oldest.Message), len(want))
	}

	m.RecordScionWebhookRejected(
		Config{ID: integrationID},
		http.StatusForbidden,
		"invalid webhook signature",
	)
	logs, total, err = m.ListTriggerLogs(integrationID, 1, 1)
	if err != nil {
		t.Fatalf("listing rejected webhook: %v", err)
	}
	if total != 3 || len(logs) != 1 {
		t.Fatalf("rejected webhook: total=%d logs=%d", total, len(logs))
	}
	rejected := logs[0]
	if rejected.Status != triggerStatusFailed || rejected.HTTPStatus != http.StatusForbidden || rejected.Message != "invalid webhook signature" {
		t.Fatalf("rejected webhook log = %+v", rejected)
	}
	if rejected.HTTPStatusScope != triggerHTTPStatusResponse {
		t.Fatalf("rejected webhook scope = %q, want %q", rejected.HTTPStatusScope, triggerHTTPStatusResponse)
	}
	if rejected.Event != "" || rejected.EventID != "" || rejected.Repo != "" || rejected.IssueNumber != 0 {
		t.Fatalf("rejected webhook stored untrusted payload metadata: %+v", rejected)
	}

	m.recordOutboundTrigger(
		Config{ID: integrationID, RuleID: "rule-1"},
		conversationUUID,
		"acme/widgets",
		7,
		triggerStatusFailed,
		&httpError{Method: "POST", Path: "/api/v1/issues", StatusCode: http.StatusBadGateway, Body: "scion unavailable"},
		time.Now().Add(-time.Second),
	)
	logs, total, err = m.ListTriggerLogs(integrationID, 1, 1)
	if err != nil {
		t.Fatalf("listing outbound trigger: %v", err)
	}
	if total != 4 || len(logs) != 1 {
		t.Fatalf("outbound trigger: total=%d logs=%d", total, len(logs))
	}
	outbound := logs[0]
	if outbound.Source != triggerSourceOutbound || outbound.Event != "issue.create" || outbound.Status != triggerStatusFailed {
		t.Fatalf("outbound log = %+v", outbound)
	}
	if outbound.ConversationUUID != conversationUUID || outbound.RuleID != "rule-1" || outbound.Repo != "acme/widgets" || outbound.IssueNumber != 7 {
		t.Fatalf("outbound metadata = %+v", outbound)
	}
	if outbound.HTTPStatus != http.StatusBadGateway || outbound.HTTPStatusScope != triggerHTTPStatusUpstream {
		t.Fatalf("outbound HTTP fields = %+v", outbound)
	}
	if !strings.Contains(outbound.Message, "scion unavailable") || outbound.DurationMs < 0 {
		t.Fatalf("outbound failure details = %+v", outbound)
	}
}

func TestTriggerLogSanitizesAndTruncatesPayloadFields(t *testing.T) {
	m, db, _ := newStoreFixture(t, "trigger_log_sanitize")
	integrationID := insertTriggerLogIntegration(t, db)

	m.recordTriggerLog(models.TriggerLog{
		IntegrationID:    integrationID,
		Source:           triggerSourceWebhook,
		Event:            "issue.created\x00\xff" + strings.Repeat("e", 300),
		EventID:          "evt\x00" + strings.Repeat("i", 300),
		Status:           triggerStatusFailed,
		Repo:             "acme/widgets\x00" + strings.Repeat("r", 300),
		IssueNumber:      int(int64(math.MaxInt32) + 1),
		ConversationUUID: "not-a-uuid",
		RuleID:           "rule\x00" + strings.Repeat("u", 300),
	})

	logs, total, err := m.ListTriggerLogs(integrationID, 1, 1)
	if err != nil {
		t.Fatalf("listing sanitized log: %v", err)
	}
	if total != 1 || len(logs) != 1 {
		t.Fatalf("sanitized log rows: total=%d rows=%d", total, len(logs))
	}
	log := logs[0]
	fields := []struct {
		name     string
		value    string
		maxBytes int
	}{
		{"event", log.Event, maxTriggerLogEvent},
		{"event_id", log.EventID, maxTriggerLogEventID},
		{"repo", log.Repo, maxTriggerLogRepo},
		{"rule_id", log.RuleID, maxTriggerLogRuleID},
	}
	for _, field := range fields {
		if !utf8.ValidString(field.value) {
			t.Fatalf("%s is not valid UTF-8: %q", field.name, field.value)
		}
		if strings.ContainsRune(field.value, '\x00') {
			t.Fatalf("%s still contains a NUL byte: %q", field.name, field.value)
		}
		if len(field.value) != field.maxBytes {
			t.Fatalf("%s length = %d, want %d", field.name, len(field.value), field.maxBytes)
		}
	}
	if log.IssueNumber != 0 {
		t.Fatalf("issue_number = %d, want 0 for an overflowing value", log.IssueNumber)
	}
	if log.ConversationUUID != "" {
		t.Fatalf("conversation_uuid = %q, want empty for an invalid UUID", log.ConversationUUID)
	}

	m.recordTriggerLog(models.TriggerLog{
		IntegrationID:    integrationID,
		Source:           triggerSourceWebhook,
		Status:           triggerStatusSuccess,
		ConversationUUID: "not-a-uuid",
	})
	_, total, err = m.ListTriggerLogs(integrationID, 1, 1)
	if err != nil {
		t.Fatalf("listing after invalid UUID: %v", err)
	}
	if total != 2 {
		t.Fatalf("total logs = %d, want 2; the invalid UUID row was dropped", total)
	}
}

func TestScionWebhookRecordsIgnoredAndRejectedOutcomes(t *testing.T) {
	m, db, _ := newStoreFixture(t, "scion_webhook_history_ignored")
	integrationID := insertTriggerLogIntegration(t, db)
	baseCfg := Config{
		ID:                  integrationID,
		ScionEnabled:        true,
		ScionBaseURL:        "http://127.0.0.1:1",
		ScionToken:          "token",
		ScionRepositories:   []string{"acme/widgets"},
		ScionInboundEnabled: true,
	}

	latest := func(t *testing.T) models.TriggerLog {
		t.Helper()
		logs, total, err := m.ListTriggerLogs(integrationID, 1, 1)
		if err != nil {
			t.Fatalf("listing trigger logs: %v", err)
		}
		if total == 0 || len(logs) != 1 {
			t.Fatalf("trigger logs: total=%d rows=%d", total, len(logs))
		}
		return logs[0]
	}

	if err := m.HandleScionWebhook(context.Background(), baseCfg, []byte(`not-json`)); err == nil {
		t.Fatal("invalid JSON was accepted")
	}
	log := latest(t)
	if log.Status != triggerStatusFailed || log.Source != triggerSourceWebhook || !strings.Contains(log.Message, "decoding Scion webhook payload") {
		t.Fatalf("decode failure log = %+v", log)
	}
	if log.HTTPStatus != 0 || log.HTTPStatusScope != "" {
		t.Fatalf("decode failure HTTP fields = %+v", log)
	}

	ignoredCases := []struct {
		name    string
		cfg     Config
		body    string
		message string
	}{
		{
			name:    "unsupported schema",
			cfg:     baseCfg,
			body:    `{"schema":"scion.event/v1","type":"issue.created","subject_kind":"issue","repo":"acme/widgets","number":1}`,
			message: "unsupported event schema",
		},
		{
			name:    "unsupported subject",
			cfg:     baseCfg,
			body:    `{"schema":"scion.hub.event/v1","type":"issue.created","subject_kind":"review","repo":"acme/widgets","number":1}`,
			message: "unsupported subject kind",
		},
		{
			name:    "unconfigured repository",
			cfg:     baseCfg,
			body:    `{"schema":"scion.hub.event/v1","type":"issue.created","subject_kind":"issue","repo":"acme/other","number":1}`,
			message: "repository is not configured for this integration",
		},
		{
			name:    "missing issue number",
			cfg:     baseCfg,
			body:    `{"schema":"scion.hub.event/v1","type":"issue.created","subject_kind":"issue","repo":"acme/widgets","number":0}`,
			message: "event has no issue number",
		},
		{
			name: "inbound disabled",
			cfg: func() Config {
				cfg := baseCfg
				cfg.ScionInboundEnabled = false
				return cfg
			}(),
			body:    `{"schema":"scion.hub.event/v1","type":"issue.created","subject_kind":"issue","repo":"acme/widgets","number":1}`,
			message: "inbound sync is disabled",
		},
		{
			name:    "unsupported event",
			cfg:     baseCfg,
			body:    `{"schema":"scion.hub.event/v1","type":"ping","subject_kind":"issue","repo":"acme/widgets","number":1}`,
			message: "unsupported event type",
		},
	}
	for _, tc := range ignoredCases {
		t.Run(tc.name, func(t *testing.T) {
			if err := m.HandleScionWebhook(context.Background(), tc.cfg, []byte(tc.body)); err != nil {
				t.Fatalf("webhook returned an error: %v", err)
			}
			log := latest(t)
			if log.Status != triggerStatusIgnored || log.Message != tc.message {
				t.Fatalf("log = %+v, want ignored with message %q", log, tc.message)
			}
			if log.Source != triggerSourceWebhook || log.Event == "" {
				t.Fatalf("log metadata = %+v", log)
			}
			if log.HTTPStatus != 0 || log.HTTPStatusScope != "" {
				t.Fatalf("ignored event HTTP fields = %+v", log)
			}
		})
	}

	disabledCfg := baseCfg
	disabledCfg.ScionEnabled = false
	if err := m.HandleScionWebhook(context.Background(), disabledCfg, []byte(`{}`)); err != ErrWebhookNotConfigured {
		t.Fatalf("error = %v, want ErrWebhookNotConfigured", err)
	}
	log = latest(t)
	if log.Status != triggerStatusFailed || log.HTTPStatus != http.StatusForbidden || log.Message != ErrWebhookNotConfigured.Error() {
		t.Fatalf("disabled integration log = %+v", log)
	}
	if log.HTTPStatusScope != triggerHTTPStatusResponse {
		t.Fatalf("disabled integration scope = %q, want %q", log.HTTPStatusScope, triggerHTTPStatusResponse)
	}
}

func TestScionWebhookRecordsSuccessfulAndFailedImports(t *testing.T) {
	m, db, conversationUUID := newStoreFixture(t, "scion_webhook_history_import")
	integrationID := insertTriggerLogIntegration(t, db)
	store := &fakeWebhookConversationStore{uuid: conversationUUID}
	m.convo = store
	m.users = &fakeWebhookContactStore{contactID: 42}
	m.statuses = fakeWebhookStatusStore{statuses: []smodels.Status{{ID: 3, Name: "Open"}}}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/repos/acme/widgets/-/issues/7":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"issue": map[string]any{
					"number":      7,
					"title":       "Broken login",
					"body":        "it broke",
					"author":      "alice",
					"state":       "open",
					"labels":      []string{"bug"},
					"createdAtMs": 1767225600000,
				},
			})
		case "/api/v1/repos/acme/widgets/-/issues/8":
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte("scion is down"))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	cfg := Config{
		ID:                      integrationID,
		ScionEnabled:            true,
		ScionBaseURL:            server.URL,
		ScionToken:              "token",
		ScionRepositories:       []string{"acme/widgets"},
		ScionInboundEnabled:     true,
		ScionInboundLabels:      []string{"bug"},
		ScionBaselineOnFirstRun: false,
		InboxID:                 1,
		OpenedStatus:            "Open",
		RedactionEnabled:        false,
	}

	payload := []byte(`{"schema":"scion.hub.event/v1","id":"evt-ok","type":"issue.created","subject_kind":"issue","repo":"acme/widgets","number":"7"}`)
	if err := m.HandleScionWebhook(context.Background(), cfg, payload); err != nil {
		t.Fatalf("HandleScionWebhook: %v", err)
	}
	if len(store.created) != 1 || !strings.Contains(store.created[0].subject, "[Scion acme/widgets#7] Broken login") {
		t.Fatalf("created conversations = %+v", store.created)
	}
	mapping, err := m.findScionIssue("acme/widgets", 7)
	if err != nil || mapping == nil || mapping.ConversationUUID != conversationUUID {
		t.Fatalf("mapping = %+v, err = %v", mapping, err)
	}

	logs, total, err := m.ListTriggerLogs(integrationID, 1, 1)
	if err != nil {
		t.Fatalf("listing success log: %v", err)
	}
	if total != 1 || len(logs) != 1 {
		t.Fatalf("success log rows: total=%d rows=%d", total, len(logs))
	}
	successLog := logs[0]
	if successLog.Status != triggerStatusSuccess || successLog.Event != "issue.created" || successLog.EventID != "evt-ok" {
		t.Fatalf("success log = %+v", successLog)
	}
	if successLog.Repo != "acme/widgets" || successLog.IssueNumber != 7 || successLog.Message != "" {
		t.Fatalf("success log fields = %+v", successLog)
	}
	if successLog.HTTPStatus != 0 || successLog.HTTPStatusScope != "" {
		t.Fatalf("success log HTTP fields = %+v", successLog)
	}

	failurePayload := []byte(`{"schema":"scion.hub.event/v1","id":"evt-fail","type":"issue.created","subject_kind":"issue","repo":"acme/widgets","number":"8"}`)
	if err := m.HandleScionWebhook(context.Background(), cfg, failurePayload); err == nil {
		t.Fatal("failed Scion request did not return an error")
	}
	logs, total, err = m.ListTriggerLogs(integrationID, 1, 1)
	if err != nil {
		t.Fatalf("listing failed log: %v", err)
	}
	if total != 2 || len(logs) != 1 {
		t.Fatalf("failed log rows: total=%d rows=%d", total, len(logs))
	}
	failureLog := logs[0]
	if failureLog.Status != triggerStatusFailed || failureLog.HTTPStatus != http.StatusBadGateway {
		t.Fatalf("failed log = %+v", failureLog)
	}
	if failureLog.HTTPStatusScope != triggerHTTPStatusUpstream {
		t.Fatalf("failed log scope = %q, want %q", failureLog.HTTPStatusScope, triggerHTTPStatusUpstream)
	}
	if failureLog.EventID != "evt-fail" || failureLog.IssueNumber != 8 || !strings.Contains(failureLog.Message, "HTTP 502") {
		t.Fatalf("failed log details = %+v", failureLog)
	}
	if len(store.created) != 1 {
		t.Fatalf("failed import created a conversation: %+v", store.created)
	}
}

func TestRecordTriggerLogIsBestEffortWithoutDB(t *testing.T) {
	lo := logf.New(logf.Opts{})
	m := &Manager{lo: &lo}
	m.recordTriggerLog(models.TriggerLog{
		IntegrationID: 1,
		Source:        triggerSourceWebhook,
		Status:        triggerStatusSuccess,
	})
	m.recordTriggerLog(models.TriggerLog{})
}
