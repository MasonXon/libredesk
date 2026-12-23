package integration

import (
	"math"
	"time"

	"github.com/google/uuid"

	"github.com/abhinavxd/libredesk/internal/dbutil"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/integration/models"
	"github.com/abhinavxd/libredesk/internal/stringutil"
)

const (
	triggerSourceWebhook  = "webhook"
	triggerSourceOutbound = "outbound"

	triggerStatusSuccess = "success"
	triggerStatusFailed  = "failed"
	triggerStatusIgnored = "ignored"

	maxTriggerLogEvent   = 100
	maxTriggerLogEventID = 200
	maxTriggerLogRepo    = 255
	maxTriggerLogRuleID  = 255
	maxTriggerLogMessage = 2000

	triggerHTTPStatusUpstream = "upstream"
	triggerHTTPStatusResponse = "response"
)

func sanitizeTriggerLogField(s string, maxBytes int) string {
	return stringutil.TruncateUTF8(stringutil.SanitizeUTF8(s), maxBytes)
}

func clampIssueNumber(n int64) int {
	if n < 0 || n > math.MaxInt32 {
		return 0
	}
	return int(n)
}

// ListTriggerLogs returns the execution history of one integration, newest first.
func (m *Manager) ListTriggerLogs(integrationID, page, pageSize int) ([]models.TriggerLog, int, error) {
	logs := []models.TriggerLog{}
	if err := m.q.ListTriggerLogs.Select(&logs, integrationID, pageSize, dbutil.PageOffset(page, pageSize)); err != nil {
		m.lo.Error("error listing integration trigger logs", "integration_id", integrationID, "error", err)
		return nil, 0, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	var total int
	if err := m.q.CountTriggerLogs.Get(&total, integrationID); err != nil {
		m.lo.Error("error counting integration trigger logs", "integration_id", integrationID, "error", err)
		return nil, 0, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return logs, total, nil
}

// recordTriggerLog stores one execution outcome. History is best-effort: a
// logging failure must never change the result of the webhook or sync.
func (m *Manager) recordTriggerLog(log models.TriggerLog) {
	if m.db == nil || m.q.InsertTriggerLog == nil || log.IntegrationID <= 0 {
		return
	}
	if log.Source == "" {
		log.Source = triggerSourceWebhook
	}
	if log.Status == "" {
		log.Status = triggerStatusSuccess
	}
	log.Event = sanitizeTriggerLogField(log.Event, maxTriggerLogEvent)
	log.EventID = sanitizeTriggerLogField(log.EventID, maxTriggerLogEventID)
	log.Repo = sanitizeTriggerLogField(log.Repo, maxTriggerLogRepo)
	log.RuleID = sanitizeTriggerLogField(log.RuleID, maxTriggerLogRuleID)
	if _, err := uuid.Parse(log.ConversationUUID); err != nil {
		log.ConversationUUID = ""
	}
	log.IssueNumber = clampIssueNumber(int64(log.IssueNumber))
	if log.HTTPStatusScope != triggerHTTPStatusUpstream && log.HTTPStatusScope != triggerHTTPStatusResponse {
		log.HTTPStatusScope = ""
	}
	if log.HTTPStatus == 0 {
		log.HTTPStatusScope = ""
	}
	log.Message = stringutil.SanitizeUTF8(log.Message)
	if len(log.Message) > maxTriggerLogMessage {
		log.Message = stringutil.TruncateUTF8(log.Message, maxTriggerLogMessage) + "…"
	}
	if err := m.q.InsertTriggerLog.Get(
		&log,
		log.IntegrationID,
		log.Source,
		log.Event,
		log.EventID,
		log.Status,
		log.HTTPStatus,
		log.HTTPStatusScope,
		log.Repo,
		log.IssueNumber,
		log.ConversationUUID,
		log.RuleID,
		log.Message,
		log.DurationMs,
	); err != nil {
		m.lo.Error("error storing integration trigger log",
			"integration_id", log.IntegrationID,
			"source", log.Source,
			"event", log.Event,
			"error", err)
	}
}

// RecordScionWebhookRejected records a delivery rejected before the Scion
// handler runs, such as a signature mismatch, so the history page explains why
// the delivery was rejected.
func (m *Manager) RecordScionWebhookRejected(cfg Config, responseStatus int, message string) {
	log := models.TriggerLog{
		IntegrationID:   cfg.ID,
		Source:          triggerSourceWebhook,
		Status:          triggerStatusFailed,
		HTTPStatus:      responseStatus,
		HTTPStatusScope: triggerHTTPStatusResponse,
		Message:         message,
	}
	m.recordTriggerLog(log)
}

// recordOutboundTrigger records the outcome of one conversation-to-issue attempt.
func (m *Manager) recordOutboundTrigger(cfg Config, convUUID, repo string, issueNumber int, status string, err error, started time.Time) {
	log := models.TriggerLog{
		IntegrationID:    cfg.ID,
		Source:           triggerSourceOutbound,
		Event:            "issue.create",
		Status:           status,
		Repo:             repo,
		IssueNumber:      issueNumber,
		ConversationUUID: convUUID,
		RuleID:           cfg.RuleID,
		DurationMs:       int(time.Since(started).Milliseconds()),
	}
	if err != nil {
		log.Message = err.Error()
		log.HTTPStatus = httpStatus(err)
		if log.HTTPStatus > 0 {
			log.HTTPStatusScope = triggerHTTPStatusUpstream
		}
	}
	m.recordTriggerLog(log)
}
