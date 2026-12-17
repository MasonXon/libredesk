// Package webhook handles the management of webhooks and webhook deliveries.
package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/abhinavxd/libredesk/internal/crypto"
	"github.com/abhinavxd/libredesk/internal/dbutil"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/ssrf"
	"github.com/abhinavxd/libredesk/internal/stringutil"
	"github.com/abhinavxd/libredesk/internal/version"
	"github.com/abhinavxd/libredesk/internal/webhook/models"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/knadh/go-i18n"
	"github.com/lib/pq"
	"github.com/zerodha/logf"
)

const (
	defaultRetryBackoff = 5 * time.Second
	maxRetryBackoff     = 10 * time.Minute

	// deliveryLease keeps a claimed row from being picked up by another worker
	// (or replica) while its delivery is in flight.
	deliveryLease = 2 * time.Minute
	// recoveryInterval is how often pending deliveries are replayed, which is
	// what makes them survive a crash or a full in-memory queue.
	recoveryInterval  = 15 * time.Second
	cleanupInterval   = time.Hour
	deliveryRetention = 30 * 24 * time.Hour
	maxResponseBody   = 4 << 20
)

var (
	//go:embed queries.sql
	efs embed.FS
)

// Manager handles webhook-related operations.
type Manager struct {
	q             queries
	lo            *logf.Logger
	i18n          *i18n.I18n
	db            *sqlx.DB
	deliveryQueue chan DeliveryTask
	httpClient    *http.Client
	workers       int
	closed        bool
	closedMu      sync.RWMutex
	done          chan struct{}
	wg            sync.WaitGroup
	encryptionKey string
	maxRetries    int
	retryBackoff  time.Duration

	// In-process listeners notified for every triggered event.
	subscribers   []func(models.WebhookEvent, any)
	subscribersMu sync.RWMutex
}

// Opts contains options for initializing the Manager.
type Opts struct {
	DB            *sqlx.DB
	Lo            *logf.Logger
	I18n          *i18n.I18n
	Workers       int
	QueueSize     int
	Timeout       time.Duration
	EncryptionKey string
	DialControl   ssrf.Control
	MaxRetries    int
	RetryBackoff  time.Duration
}

// DeliveryTask represents a webhook delivery task
type DeliveryTask struct {
	Event   models.WebhookEvent
	Payload any
	// Zero means fan out to all subscribers of Event.
	WebhookID int

	// ID is the persisted webhook_deliveries row; zero for test deliveries.
	ID               int64
	attempt          int
	deliveryID       string
	body             []byte
	webhookUpdatedAt time.Time
}

// deliveryTarget is a row created for one webhook subscribed to an event.
type deliveryTarget struct {
	ID         int64  `db:"id"`
	DeliveryID string `db:"delivery_id"`
	WebhookID  int    `db:"webhook_id"`
}

// deliveryRow is a persisted webhook delivery read back by the recovery loop.
type deliveryRow struct {
	ID         int64  `db:"id"`
	DeliveryID string `db:"delivery_id"`
	WebhookID  int    `db:"webhook_id"`
	Event      string `db:"event"`
	Body       []byte `db:"body"`
	Attempt    int    `db:"attempt"`
}

// deliveryResult is the outcome of one HTTP attempt.
type deliveryResult int

const (
	deliverySucceeded deliveryResult = iota
	deliveryRetryable
	deliveryFatal
)

// queries contains prepared SQL queries.
type queries struct {
	GetWebhooksCompact *sqlx.Stmt `query:"get-webhooks-compact"`
	GetAllWebhooks     *sqlx.Stmt `query:"get-all-webhooks"`
	GetWebhook         *sqlx.Stmt `query:"get-webhook"`
	GetWebhookSecret   *sqlx.Stmt `query:"get-webhook-secret"`
	GetActiveWebhooks  *sqlx.Stmt `query:"get-active-webhooks"`
	InsertWebhook      *sqlx.Stmt `query:"insert-webhook"`
	UpdateWebhook      *sqlx.Stmt `query:"update-webhook"`
	DeleteWebhook      *sqlx.Stmt `query:"delete-webhook"`
	ToggleWebhook      *sqlx.Stmt `query:"toggle-webhook"`

	InsertWebhookDelivery      *sqlx.Stmt `query:"insert-webhook-delivery"`
	InsertEventDeliveries      *sqlx.Stmt `query:"insert-event-webhook-deliveries"`
	ClaimWebhookDelivery       *sqlx.Stmt `query:"claim-webhook-delivery"`
	ClaimDueWebhookDeliveries  *sqlx.Stmt `query:"claim-due-webhook-deliveries"`
	MarkWebhookDeliveryOK      *sqlx.Stmt `query:"mark-webhook-delivery-succeeded"`
	RescheduleWebhookDelivery  *sqlx.Stmt `query:"reschedule-webhook-delivery"`
	FailWebhookDelivery        *sqlx.Stmt `query:"fail-webhook-delivery"`
	DeleteOldWebhookDeliveries *sqlx.Stmt `query:"delete-old-webhook-deliveries"`
}

// New creates and returns a new instance of the Manager.
func New(opts Opts) (*Manager, error) {
	var q queries

	if err := dbutil.ScanSQLFile("queries.sql", &q, opts.DB, efs); err != nil {
		return nil, err
	}

	retryBackoff := opts.RetryBackoff
	if retryBackoff <= 0 {
		retryBackoff = defaultRetryBackoff
	}

	transport := ssrf.NewTransport(opts.DialControl, 3*time.Second)
	transport.TLSHandshakeTimeout = 3 * time.Second
	transport.ResponseHeaderTimeout = 3 * time.Second

	return &Manager{
		q:             q,
		lo:            opts.Lo,
		i18n:          opts.I18n,
		db:            opts.DB,
		deliveryQueue: make(chan DeliveryTask, opts.QueueSize),
		httpClient: &http.Client{
			Timeout:   opts.Timeout,
			Transport: transport,
		},
		done:          make(chan struct{}),
		workers:       opts.Workers,
		encryptionKey: opts.EncryptionKey,
		maxRetries:    max(opts.MaxRetries, 0),
		retryBackoff:  retryBackoff,
	}, nil
}

// GetAllCompact retrieves all webhooks with only id and name.
func (m *Manager) GetAllCompact() ([]models.WebhookCompact, error) {
	var webhooks = make([]models.WebhookCompact, 0)
	if err := m.q.GetWebhooksCompact.Select(&webhooks); err != nil {
		m.lo.Error("error fetching webhooks", "error", err)
		return nil, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return webhooks, nil
}

// GetAll retrieves all webhooks.
func (m *Manager) GetAll() ([]models.Webhook, error) {
	var webhooks = make([]models.Webhook, 0)
	if err := m.q.GetAllWebhooks.Select(&webhooks); err != nil {
		m.lo.Error("error fetching webhooks", "error", err)
		return nil, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}

	// Decrypt secrets
	m.decryptWebhooks(webhooks)

	return webhooks, nil
}

// Get retrieves a webhook by ID.
func (m *Manager) Get(id int) (models.Webhook, error) {
	var webhook models.Webhook
	if err := m.q.GetWebhook.Get(&webhook, id); err != nil {
		if err == sql.ErrNoRows {
			return webhook, envelope.NewError(envelope.NotFoundError, m.i18n.T("globals.messages.notFound"), nil)
		}
		m.lo.Error("error fetching webhook", "error", err)
		return webhook, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}

	// Decrypt secret
	if err := m.decryptWebhook(&webhook); err != nil {
		return webhook, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}

	return webhook, nil
}

// Create creates a new webhook.
func (m *Manager) Create(webhook models.Webhook) (models.Webhook, error) {
	var result models.Webhook

	// Encrypt secret before storing
	encryptedSecret, err := m.encryptSecret(webhook.Secret)
	if err != nil {
		return models.Webhook{}, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}

	if err := m.q.InsertWebhook.Get(&result, webhook.Name, webhook.URL, pq.Array(webhook.Events), encryptedSecret, webhook.IsActive); err != nil {
		if dbutil.IsUniqueViolationError(err) {
			return models.Webhook{}, envelope.NewError(envelope.ConflictError, m.i18n.T("globals.messages.errorAlreadyExists"), nil)
		}
		m.lo.Error("error inserting webhook", "error", err)
		return models.Webhook{}, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}

	// Decrypt secret before returning (ignore errors as non-critical)
	_ = m.decryptWebhook(&result)

	return result, nil
}

// Update updates a webhook by ID.
func (m *Manager) Update(id int, webhook models.Webhook) (models.Webhook, error) {
	var result models.Webhook

	// Preserve the existing encrypted secret.
	encryptedSecret := webhook.Secret
	if strings.Contains(webhook.Secret, stringutil.PasswordDummy) {
		var existingSecret string
		if err := m.q.GetWebhookSecret.Get(&existingSecret, id); err != nil {
			m.lo.Error("error fetching existing webhook secret", "id", id, "error", err)
			return models.Webhook{}, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
		}
		encryptedSecret = existingSecret
	} else if !crypto.IsEncrypted(webhook.Secret) {
		// Encrypt new secret before storing
		var err error
		encryptedSecret, err = m.encryptSecret(webhook.Secret)
		if err != nil {
			return models.Webhook{}, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
		}
	}

	if err := m.q.UpdateWebhook.Get(&result, id, webhook.Name, webhook.URL, pq.Array(webhook.Events), encryptedSecret, webhook.IsActive); err != nil {
		m.lo.Error("error updating webhook", "error", err)
		return models.Webhook{}, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}

	// Decrypt secret before returning (ignore errors as non-critical)
	_ = m.decryptWebhook(&result)

	return result, nil
}

// Delete deletes a webhook by ID.
func (m *Manager) Delete(id int) error {
	if _, err := m.q.DeleteWebhook.Exec(id); err != nil {
		m.lo.Error("error deleting webhook", "error", err)
		return envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return nil
}

// Toggle toggles the active status of a webhook by ID.
func (m *Manager) Toggle(id int) (models.Webhook, error) {
	var result models.Webhook
	if err := m.q.ToggleWebhook.Get(&result, id); err != nil {
		m.lo.Error("error toggling webhook", "error", err)
		return models.Webhook{}, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return result, nil
}

// SendTestWebhook sends a test webhook to the specified webhook ID.
func (m *Manager) SendTestWebhook(id int) error {
	webhook, err := m.Get(id)
	if err != nil {
		return envelope.NewError(envelope.NotFoundError, m.i18n.T("globals.messages.notFound"), nil)
	}

	m.deliverSingleWebhook(webhook, DeliveryTask{
		Event: models.EventWebhookTest,
		Payload: map[string]any{
			"id":   webhook.ID,
			"name": webhook.Name,
		},
	})

	return nil
}

// TriggerEvent triggers webhooks for a specific event with the provided data.
func (m *Manager) TriggerEvent(event models.WebhookEvent, data any) {
	m.closedMu.RLock()
	closed := m.closed
	m.closedMu.RUnlock()
	if closed {
		return
	}

	m.notifySubscribers(event, data)

	body, err := marshalDeliveryBody(event, data)
	if err != nil {
		m.lo.Error("error marshaling webhook payload", "event", event, "error", err)
		return
	}

	var targets = make([]deliveryTarget, 0)
	if err := m.q.InsertEventDeliveries.Select(&targets, string(event), string(body)); err != nil {
		m.lo.Error("error persisting webhook deliveries for event", "event", event, "error", err)
		return
	}
	for _, target := range targets {
		m.enqueue(DeliveryTask{
			Event:      event,
			WebhookID:  target.WebhookID,
			ID:         target.ID,
			attempt:    1,
			deliveryID: target.DeliveryID,
			body:       body,
		})
	}
}

// TriggerWebhook enqueues a delivery of the given event to one specific webhook.
func (m *Manager) TriggerWebhook(webhookID int, event models.WebhookEvent, data any) {
	// A non-positive ID would be treated as a fan out to every subscriber of the event.
	if webhookID <= 0 {
		m.lo.Warn("dropping targeted webhook delivery, webhook ID is not positive", "webhook_id", webhookID, "event", event)
		return
	}

	m.closedMu.RLock()
	closed := m.closed
	m.closedMu.RUnlock()
	if closed {
		return
	}

	webhook, err := m.Get(webhookID)
	if err != nil {
		m.lo.Error("error fetching webhook for delivery", "webhook_id", webhookID, "event", event, "error", err)
		return
	}
	if !webhook.IsActive {
		m.lo.Debug("skipping delivery, webhook is inactive", "webhook_id", webhook.ID, "event", event)
		return
	}

	body, err := marshalDeliveryBody(event, data)
	if err != nil {
		m.lo.Error("error marshaling webhook payload", "webhook_id", webhook.ID, "event", event, "error", err)
		return
	}
	m.persistAndEnqueue(webhook, event, body)
}

// marshalDeliveryBody builds the body once so every attempt (and every
// replica replaying it) sends byte-identical content and signature.
func marshalDeliveryBody(event models.WebhookEvent, data any) ([]byte, error) {
	return json.Marshal(map[string]any{
		"event":     event,
		"timestamp": time.Now().UTC().Format(time.RFC3339),
		"payload":   data,
	})
}

// persistAndEnqueue stores the delivery before handing it to the workers, so a
// crash or a full queue only delays it instead of losing it.
func (m *Manager) persistAndEnqueue(webhook models.Webhook, event models.WebhookEvent, body []byte) {
	deliveryID := uuid.NewString()
	task := DeliveryTask{
		Event:            event,
		WebhookID:        webhook.ID,
		attempt:          1,
		deliveryID:       deliveryID,
		body:             body,
		webhookUpdatedAt: webhook.UpdatedAt,
	}
	if err := m.q.InsertWebhookDelivery.Get(&task.ID, deliveryID, webhook.ID, string(event), string(body)); err != nil {
		m.lo.Error("error persisting webhook delivery, it will only be attempted in memory",
			"webhook_id", webhook.ID, "event", event, "error", err)
	}
	m.enqueue(task)
}

func (m *Manager) enqueue(task DeliveryTask) {
	m.closedMu.RLock()
	defer m.closedMu.RUnlock()
	if m.closed {
		return
	}

	select {
	case m.deliveryQueue <- task:
	default:
		// The row is already in the database, the recovery loop will replay it.
		m.lo.Error("webhook delivery queue is full, deferring delivery to the recovery loop",
			"event", task.Event, "webhook_id", task.WebhookID, "queue_size", len(m.deliveryQueue))
	}
}

// Subscribe registers an in-process listener for every triggered event.
// Listeners run on the caller's goroutine and must not block.
func (m *Manager) Subscribe(fn func(models.WebhookEvent, any)) {
	m.subscribersMu.Lock()
	defer m.subscribersMu.Unlock()
	m.subscribers = append(m.subscribers, fn)
}

// notifySubscribers calls the in-process listeners registered with Subscribe.
func (m *Manager) notifySubscribers(event models.WebhookEvent, data any) {
	m.subscribersMu.RLock()
	defer m.subscribersMu.RUnlock()
	for _, fn := range m.subscribers {
		fn(event, data)
	}
}

// Run starts the webhook delivery workers, the pending-delivery recovery loop
// and the retention cleanup.
func (m *Manager) Run(ctx context.Context) {
	for i := 0; i < m.workers; i++ {
		m.wg.Add(1)
		go func() {
			defer m.wg.Done()
			m.worker(ctx)
		}()
	}

	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		m.recoveryLoop(ctx)
	}()
}

// Close signals the manager to stop processing and waits for all workers to finish.
// Persisted deliveries that were not sent yet are replayed on the next start.
func (m *Manager) Close() {
	m.closedMu.Lock()
	if m.closed {
		m.closedMu.Unlock()
		return
	}
	m.closed = true
	close(m.done)
	close(m.deliveryQueue)
	m.closedMu.Unlock()
	m.wg.Wait()
}

// worker processes webhook delivery tasks from the queue.
func (m *Manager) worker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-m.done:
			return
		case task, ok := <-m.deliveryQueue:
			if !ok {
				return
			}
			m.deliverWebhook(task)
		}
	}
}

// recoveryLoop replays deliveries left pending by a crash, a full queue or a
// restart, and removes old settled rows.
func (m *Manager) recoveryLoop(ctx context.Context) {
	recovery := time.NewTicker(recoveryInterval)
	defer recovery.Stop()
	cleanup := time.NewTicker(cleanupInterval)
	defer cleanup.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-m.done:
			return
		case <-recovery.C:
			m.recoverPending()
		case <-cleanup.C:
			if _, err := m.q.DeleteOldWebhookDeliveries.Exec(); err != nil {
				m.lo.Error("error deleting old webhook deliveries", "error", err)
			}
		}
	}
}

func (m *Manager) recoverPending() {
	var rows = make([]deliveryRow, 0)
	if err := m.q.ClaimDueWebhookDeliveries.Select(&rows, 100); err != nil {
		m.lo.Error("error claiming pending webhook deliveries", "error", err)
		return
	}
	for _, row := range rows {
		m.enqueue(DeliveryTask{
			Event:      models.WebhookEvent(row.Event),
			WebhookID:  row.WebhookID,
			ID:         row.ID,
			attempt:    row.Attempt + 1,
			deliveryID: row.DeliveryID,
			body:       row.Body,
		})
	}
}

// deliverWebhook delivers one persisted task by making an HTTP request.
func (m *Manager) deliverWebhook(task DeliveryTask) {
	if task.ID > 0 && !m.claimDelivery(task) {
		// Another worker or replica owns this delivery.
		return
	}

	webhook, err := m.Get(task.WebhookID)
	if err != nil {
		m.lo.Error("error fetching webhook for delivery", "webhook_id", task.WebhookID, "event", task.Event, "error", err)
		m.failDelivery(task)
		return
	}
	if !webhook.IsActive {
		m.lo.Debug("skipping delivery, webhook is inactive", "webhook_id", webhook.ID, "event", task.Event)
		m.failDelivery(task)
		return
	}
	if task.staleFor(webhook) {
		m.lo.Info("dropping webhook retry, the webhook was edited after the first attempt",
			"webhook_id", webhook.ID,
			"event", task.Event,
			"delivery_id", task.deliveryID)
		m.failDelivery(task)
		return
	}

	// Retryable attempts are rescheduled by deliverSingleWebhook itself.
	switch m.deliverSingleWebhook(webhook, task) {
	case deliverySucceeded:
		m.succeedDelivery(task)
	case deliveryFatal:
		m.failDelivery(task)
	}
}

// claimDelivery takes the lease on a persisted row and reports whether this
// attempt is the one that should be delivered.
func (m *Manager) claimDelivery(task DeliveryTask) bool {
	var attempt int
	if err := m.q.ClaimWebhookDelivery.Get(&attempt, task.ID); err != nil {
		if err != sql.ErrNoRows {
			m.lo.Error("error claiming webhook delivery", "id", task.ID, "error", err)
		}
		return false
	}
	return true
}

func (m *Manager) succeedDelivery(task DeliveryTask) {
	if task.ID == 0 {
		return
	}
	if _, err := m.q.MarkWebhookDeliveryOK.Exec(task.ID, task.attempt); err != nil {
		m.lo.Error("error marking webhook delivery as delivered", "id", task.ID, "error", err)
	}
}

func (m *Manager) failDelivery(task DeliveryTask) {
	if task.ID == 0 {
		return
	}
	if _, err := m.q.FailWebhookDelivery.Exec(task.ID, task.attempt); err != nil {
		m.lo.Error("error marking webhook delivery as failed", "id", task.ID, "error", err)
	}
}

// deliverSingleWebhook delivers a webhook to a single endpoint.
func (m *Manager) deliverSingleWebhook(webhook models.Webhook, task DeliveryTask) deliveryResult {
	if task.body == nil {
		body, err := marshalDeliveryBody(task.Event, task.Payload)
		if err != nil {
			m.lo.Error("error marshaling webhook payload", "webhook_id", webhook.ID, "event", task.Event, "error", err)
			return deliveryFatal
		}
		task.body = body
		task.deliveryID = uuid.NewString()
		task.attempt = 1
	}
	payloadBytes := task.body

	// Create HTTP request
	req, err := http.NewRequest("POST", webhook.URL, bytes.NewReader(payloadBytes))
	if err != nil {
		m.lo.Error("error creating webhook request", "webhook_id", webhook.ID, "url", webhook.URL, "event", task.Event, "error", err)
		return deliveryFatal
	}

	// Set headers
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Libredesk-Webhook/"+version.Version)
	req.Header.Set("X-Libredesk-Event", string(task.Event))
	req.Header.Set("X-Libredesk-Delivery-Id", task.deliveryID)
	req.Header.Set("X-Libredesk-Delivery-Attempt", strconv.Itoa(task.attempt))

	// Add signature if secret is provided
	if webhook.Secret != "" {
		signature := m.generateSignature(payloadBytes, webhook.Secret)
		req.Header.Set("X-Libredesk-Signature", signature)
	}

	m.lo.Debug("delivering webhook",
		"webhook_id", webhook.ID,
		"url", webhook.URL,
		"event", task.Event,
		"payload_bytes", len(payloadBytes),
		"header_count", len(req.Header),
	)

	// Make the request
	resp, err := m.httpClient.Do(req)
	if err != nil {
		m.lo.Error("webhook delivery failed - HTTP request error",
			"webhook_id", webhook.ID,
			"url", webhook.URL,
			"event", task.Event,
			"delivery_id", task.deliveryID,
			"attempt", task.attempt,
			"error", err)
		m.retryLater(webhook, task)
		return deliveryRetryable
	}
	defer resp.Body.Close()

	// Read response body
	responseBody, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
	if err != nil {
		m.lo.Error("error reading webhook response", "webhook_id", webhook.ID, "error", err)
		responseBody = []byte(fmt.Sprintf("Error reading response: %v", err))
	}

	// Check if delivery was successful (2xx status codes)
	success := resp.StatusCode >= 200 && resp.StatusCode < 300

	if success {
		m.lo.Info("webhook delivered successfully",
			"webhook_id", webhook.ID,
			"event", task.Event,
			"url", webhook.URL,
			"status_code", resp.StatusCode)
		return deliverySucceeded
	}

	m.lo.Error("webhook delivery failed",
		"webhook_id", webhook.ID,
		"event", task.Event,
		"url", webhook.URL,
		"delivery_id", task.deliveryID,
		"attempt", task.attempt,
		"status_code", resp.StatusCode,
		"response_bytes", len(responseBody))
	if retryableStatus(resp.StatusCode) {
		m.retryLater(webhook, task)
		return deliveryRetryable
	}
	return deliveryFatal
}

func (m *Manager) retryDelay(attempt int) time.Duration {
	delay := m.retryBackoff
	for i := 1; i < attempt && delay < maxRetryBackoff; i++ {
		delay *= 2
	}
	return min(delay, maxRetryBackoff)
}

func (m *Manager) retryLater(webhook models.Webhook, task DeliveryTask) {
	if task.Event == models.EventWebhookTest {
		return
	}
	if task.attempt > m.maxRetries {
		if m.maxRetries > 0 {
			m.lo.Error("webhook delivery failed after all attempts, giving up",
				"webhook_id", webhook.ID,
				"event", task.Event,
				"delivery_id", task.deliveryID,
				"attempts", task.attempt)
		}
		m.failDelivery(task)
		return
	}

	next := DeliveryTask{
		Event:            task.Event,
		WebhookID:        webhook.ID,
		ID:               task.ID,
		attempt:          task.attempt + 1,
		deliveryID:       task.deliveryID,
		body:             task.body,
		webhookUpdatedAt: webhook.UpdatedAt,
	}
	delay := m.retryDelay(task.attempt)
	if task.ID > 0 {
		if _, err := m.q.RescheduleWebhookDelivery.Exec(task.ID, task.attempt, delay.Seconds()); err != nil {
			m.lo.Error("error scheduling webhook delivery retry", "id", task.ID, "error", err)
		}
	}
	m.lo.Warn("scheduling webhook delivery retry",
		"webhook_id", webhook.ID,
		"event", task.Event,
		"delivery_id", task.deliveryID,
		"next_attempt", next.attempt,
		"delay", delay)
	time.AfterFunc(delay, func() { m.enqueueRetry(next) })
}

func (m *Manager) enqueueRetry(task DeliveryTask) {
	m.closedMu.RLock()
	defer m.closedMu.RUnlock()
	if m.closed {
		return
	}

	select {
	case m.deliveryQueue <- task:
	default:
		m.lo.Error("webhook delivery queue is full, dropping webhook retry",
			"event", task.Event,
			"webhook_id", task.WebhookID,
			"delivery_id", task.deliveryID,
			"attempt", task.attempt)
	}
}

// generateSignature generates HMAC-SHA256 signature for webhook payload.
func (m *Manager) generateSignature(payload []byte, secret string) string {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write(payload)
	return "sha256=" + hex.EncodeToString(h.Sum(nil))
}

func (t DeliveryTask) staleFor(webhook models.Webhook) bool {
	return !t.webhookUpdatedAt.IsZero() && !t.webhookUpdatedAt.Equal(webhook.UpdatedAt)
}

func retryableStatus(code int) bool {
	return code == http.StatusRequestTimeout || code == http.StatusTooEarly || code == http.StatusTooManyRequests ||
		code >= http.StatusInternalServerError
}
