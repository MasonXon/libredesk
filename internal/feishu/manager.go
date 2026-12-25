package feishu

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/abhinavxd/libredesk/internal/crypto"
	"github.com/abhinavxd/libredesk/internal/dbutil"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/feishu/models"
	notificationchannels "github.com/abhinavxd/libredesk/internal/notification/channels"
	nmodels "github.com/abhinavxd/libredesk/internal/notification/models"
	"github.com/abhinavxd/libredesk/internal/ssrf"
	"github.com/abhinavxd/libredesk/internal/stringutil"
	"github.com/jmoiron/sqlx"
	"github.com/knadh/go-i18n"
	"github.com/zerodha/logf"
)

const (
	defaultBaseURL      = "https://open.feishu.cn"
	larkBaseURL         = "https://open.larksuite.com"
	redirectPath        = "/api/v1/feishu/oauth/callback"
	defaultWorkers      = 2
	defaultMaxAttempts  = 3
	defaultRetryBackoff = 30 * time.Second
	maxRetryBackoff     = 10 * time.Minute
	queuePollInterval   = 5 * time.Second
	queueBatch          = 50
	queueLease          = 5 * time.Minute
	cleanupInterval     = time.Hour
	enabledAppCacheTTL  = 15 * time.Second
	maxLastErrorRunes   = 1000
	appNameMaxLength    = 255
	appIDMaxLength      = 255
	appSecretMaxLength  = 500
)

var (
	//go:embed queries.sql
	efs embed.FS
)

type settingsStore interface {
	GetAppRootURL() (string, error)
}

type queries struct {
	GetDefaultApp *sqlx.Stmt `query:"get-default-feishu-app"`
	GetApp        *sqlx.Stmt `query:"get-feishu-app"`
	InsertApp     *sqlx.Stmt `query:"insert-feishu-app"`
	UpdateApp     *sqlx.Stmt `query:"update-feishu-app"`

	GetBinding         *sqlx.Stmt `query:"get-feishu-binding"`
	GetBindingByUser   *sqlx.Stmt `query:"get-feishu-binding-by-user"`
	UpsertBinding      *sqlx.Stmt `query:"upsert-feishu-binding"`
	DeleteBinding      *sqlx.Stmt `query:"delete-feishu-binding"`
	DeleteBindingQueue *sqlx.Stmt `query:"delete-feishu-notification-queue-for-binding"`

	Enqueue       *sqlx.Stmt `query:"enqueue-feishu-notification"`
	ClaimDue      *sqlx.Stmt `query:"claim-due-feishu-notifications"`
	DeleteClaimed *sqlx.Stmt `query:"delete-claimed-feishu-notification"`
	RetryClaimed  *sqlx.Stmt `query:"retry-claimed-feishu-notification"`
	FailClaimed   *sqlx.Stmt `query:"fail-claimed-feishu-notification"`
	DeleteOld     *sqlx.Stmt `query:"delete-old-feishu-notifications"`
}

type Opts struct {
	DB            *sqlx.DB
	Lo            *logf.Logger
	I18n          *i18n.I18n
	EncryptionKey string
	Settings      settingsStore
	DialControl   ssrf.Control
	Workers       int
	Timeout       time.Duration
	MaxAttempts   int
	RetryBackoff  time.Duration
}

type enabledAppCache struct {
	mu        sync.Mutex
	valid     bool
	app       models.App
	enabled   bool
	expiresAt time.Time
}

type Manager struct {
	q             queries
	db            *sqlx.DB
	lo            *logf.Logger
	i18n          *i18n.I18n
	encryptionKey string
	settings      settingsStore
	client        *Client
	workers       int
	maxAttempts   int
	retryBackoff  time.Duration
	wake          chan struct{}
	enabledCache  enabledAppCache
}

func New(opts Opts) (*Manager, error) {
	var q queries
	if err := dbutil.ScanSQLFile("queries.sql", &q, opts.DB, efs); err != nil {
		return nil, err
	}
	workers := opts.Workers
	if workers <= 0 {
		workers = defaultWorkers
	}
	maxAttempts := opts.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = defaultMaxAttempts
	}
	retryBackoff := opts.RetryBackoff
	if retryBackoff <= 0 {
		retryBackoff = defaultRetryBackoff
	}
	return &Manager{
		q:             q,
		db:            opts.DB,
		lo:            opts.Lo,
		i18n:          opts.I18n,
		encryptionKey: opts.EncryptionKey,
		settings:      opts.Settings,
		client:        NewClient(opts.Lo, opts.DialControl, opts.Timeout),
		workers:       workers,
		maxAttempts:   maxAttempts,
		retryBackoff:  retryBackoff,
		wake:          make(chan struct{}, 1),
	}, nil
}

func (m *Manager) RedirectURI() (string, error) {
	rootURL, err := m.settings.GetAppRootURL()
	if err != nil {
		return "", err
	}
	return strings.TrimRight(rootURL, "/") + redirectPath, nil
}

func (m *Manager) ExchangeCode(ctx context.Context, app models.App, code, redirectURI string) (string, error) {
	return m.client.ExchangeCode(ctx, app, code, redirectURI)
}

func (m *Manager) GetUserInfo(ctx context.Context, app models.App, userAccessToken string) (UserInfo, error) {
	return m.client.GetUserInfo(ctx, app, userAccessToken)
}

// GetAdminApp returns the default app with its secret masked for the admin API.
func (m *Manager) GetAdminApp() (models.App, error) {
	app, found, err := m.getDefaultApp()
	if err != nil {
		return models.App{}, err
	}
	if !found {
		app = models.App{Name: "Feishu", BaseURL: defaultBaseURL, IsDefault: true}
	}
	redirectURI, err := m.RedirectURI()
	if err != nil {
		return models.App{}, err
	}
	app.RedirectURI = redirectURI
	app.MaskSecret()
	return app, nil
}

func (m *Manager) GetApp(id int) (models.App, bool, error) {
	var app models.App
	if err := m.q.GetApp.Get(&app, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return app, false, nil
		}
		m.lo.Error("error fetching feishu app", "app_id", id, "error", err)
		return app, false, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	app.HasSecret = app.AppSecret != ""
	m.decryptApp(&app)
	return app, true, nil
}

func (m *Manager) getDefaultApp() (models.App, bool, error) {
	var app models.App
	if err := m.q.GetDefaultApp.Get(&app); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return app, false, nil
		}
		m.lo.Error("error fetching default feishu app", "error", err)
		return app, false, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	app.HasSecret = app.AppSecret != ""
	m.decryptApp(&app)
	return app, true, nil
}

func (m *Manager) decryptApp(app *models.App) {
	if app.AppSecret == "" {
		return
	}
	decrypted, err := crypto.Decrypt(app.AppSecret, m.encryptionKey)
	if err != nil {
		m.lo.Error("error decrypting feishu app secret", "feishu_app_id", app.ID, "error", err)
		app.AppSecret = ""
		app.HasSecret = false
		return
	}
	app.AppSecret = decrypted
}

func (m *Manager) Enabled() (bool, error) {
	_, enabled, err := m.EnabledApp()
	return enabled, err
}

func (m *Manager) EnabledApp() (models.App, bool, error) {
	m.enabledCache.mu.Lock()
	if m.enabledCache.valid && time.Now().Before(m.enabledCache.expiresAt) {
		app, enabled := m.enabledCache.app, m.enabledCache.enabled
		m.enabledCache.mu.Unlock()
		return app, enabled, nil
	}
	m.enabledCache.mu.Unlock()

	app, found, err := m.getDefaultApp()
	if err != nil {
		return models.App{}, false, err
	}
	enabled := found && app.Enabled && app.AppID != "" && app.AppSecret != ""

	m.enabledCache.mu.Lock()
	m.enabledCache.valid = true
	m.enabledCache.app = app
	m.enabledCache.enabled = enabled
	m.enabledCache.expiresAt = time.Now().Add(enabledAppCacheTTL)
	m.enabledCache.mu.Unlock()
	return app, enabled, nil
}

func (m *Manager) invalidateEnabledAppCache() {
	m.enabledCache.mu.Lock()
	m.enabledCache.valid = false
	m.enabledCache.mu.Unlock()
}

func (m *Manager) SaveApp(input models.App) (models.App, error) {
	if err := m.validateApp(&input); err != nil {
		return models.App{}, err
	}
	existing, found, err := m.getDefaultApp()
	if err != nil {
		return models.App{}, err
	}
	secret := input.AppSecret
	if strings.Contains(secret, stringutil.PasswordDummy) || secret == "" {
		if found {
			secret = existing.AppSecret
		} else {
			secret = ""
		}
	}
	if secret == "" {
		return models.App{}, envelope.NewError(envelope.InputError, m.i18n.Ts("globals.messages.empty", "name", "`app_secret`"), nil)
	}
	if len(secret) > appSecretMaxLength {
		return models.App{}, envelope.NewError(envelope.InputError, m.i18n.Ts("globals.messages.maxLength", "max", fmt.Sprint(appSecretMaxLength)), nil)
	}
	encrypted, err := crypto.Encrypt(secret, m.encryptionKey)
	if err != nil {
		m.lo.Error("error encrypting feishu app secret", "error", err)
		return models.App{}, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}

	var saved models.App
	if found {
		if err := m.q.UpdateApp.Get(&saved, existing.ID, input.Name, input.AppID, encrypted, input.BaseURL, input.Enabled); err != nil {
			if dbutil.IsUniqueViolationError(err) {
				return models.App{}, envelope.NewError(envelope.ConflictError, m.i18n.T("notification.feishu.appAlreadyExists"), nil)
			}
			m.lo.Error("error updating feishu app", "feishu_app_id", existing.ID, "error", err)
			return models.App{}, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
		}
	} else {
		if err := m.q.InsertApp.Get(&saved, input.Name, input.AppID, encrypted, input.BaseURL, input.Enabled); err != nil {
			if dbutil.IsUniqueViolationError(err) {
				return models.App{}, envelope.NewError(envelope.ConflictError, m.i18n.T("notification.feishu.appAlreadyExists"), nil)
			}
			m.lo.Error("error inserting feishu app", "error", err)
			return models.App{}, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
		}
	}

	m.client.InvalidateToken(saved)
	m.invalidateEnabledAppCache()
	saved.HasSecret = true
	saved.MaskSecret()
	redirectURI, err := m.RedirectURI()
	if err != nil {
		return models.App{}, err
	}
	saved.RedirectURI = redirectURI
	return saved, nil
}

func (m *Manager) TestConnection(ctx context.Context, input models.App) error {
	app, found, err := m.getDefaultApp()
	if err != nil {
		return err
	}
	if !found {
		app = models.App{BaseURL: defaultBaseURL}
	}
	if appID := strings.TrimSpace(input.AppID); appID != "" {
		app.AppID = appID
	}
	if baseURL := strings.TrimRight(strings.TrimSpace(input.BaseURL), "/"); baseURL != "" {
		if baseURL != defaultBaseURL && baseURL != larkBaseURL {
			return envelope.NewError(envelope.InputError, m.i18n.T("notification.feishu.invalidBaseURL"), nil)
		}
		app.BaseURL = baseURL
	}
	if app.BaseURL == "" {
		app.BaseURL = defaultBaseURL
	}
	if secret := input.AppSecret; secret != "" && !strings.Contains(secret, stringutil.PasswordDummy) {
		app.AppSecret = secret
	}
	if app.AppID == "" {
		return envelope.NewError(envelope.InputError, m.i18n.Ts("globals.messages.empty", "name", "`app_id`"), nil)
	}
	if app.AppSecret == "" {
		return envelope.NewError(envelope.InputError, m.i18n.Ts("globals.messages.empty", "name", "`app_secret`"), nil)
	}
	err = m.client.TestConnection(ctx, app)
	m.invalidateEnabledAppCache()
	if err != nil {
		return envelope.NewError(envelope.InputError, m.i18n.Ts("notification.feishu.testFailed", "error", err.Error()), nil)
	}
	return nil
}

func (m *Manager) validateApp(app *models.App) error {
	app.Name = strings.TrimSpace(app.Name)
	if app.Name == "" {
		app.Name = "Feishu"
	}
	app.AppID = strings.TrimSpace(app.AppID)
	app.BaseURL = strings.TrimRight(strings.TrimSpace(app.BaseURL), "/")
	if app.BaseURL == "" {
		app.BaseURL = defaultBaseURL
	}
	if app.AppID == "" {
		return envelope.NewError(envelope.InputError, m.i18n.Ts("globals.messages.empty", "name", "`app_id`"), nil)
	}
	if app.BaseURL != defaultBaseURL && app.BaseURL != larkBaseURL {
		return envelope.NewError(envelope.InputError, m.i18n.T("notification.feishu.invalidBaseURL"), nil)
	}
	if len(app.Name) > appNameMaxLength {
		return envelope.NewError(envelope.InputError, m.i18n.Ts("globals.messages.maxLength", "max", fmt.Sprint(appNameMaxLength)), nil)
	}
	if len(app.AppID) > appIDMaxLength {
		return envelope.NewError(envelope.InputError, m.i18n.Ts("globals.messages.maxLength", "max", fmt.Sprint(appIDMaxLength)), nil)
	}
	return nil
}

func (m *Manager) BindingForUser(userID int) (models.Binding, bool, error) {
	var binding models.Binding
	if err := m.q.GetBindingByUser.Get(&binding, userID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return binding, false, nil
		}
		m.lo.Error("error fetching feishu binding", "user_id", userID, "error", err)
		return binding, false, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return binding, true, nil
}

func (m *Manager) bindingForApp(userID, appID int) (models.Binding, bool, error) {
	var binding models.Binding
	if err := m.q.GetBinding.Get(&binding, userID, appID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return binding, false, nil
		}
		m.lo.Error("error fetching feishu binding", "user_id", userID, "app_id", appID, "error", err)
		return binding, false, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return binding, true, nil
}

func (m *Manager) BindingStatus(userID int) (models.BindingStatus, error) {
	var status models.BindingStatus
	app, found, err := m.getDefaultApp()
	if err != nil || !found {
		return status, err
	}
	status.Configured = app.AppID != ""
	status.FeishuEnabled = status.Configured && app.Enabled && app.AppSecret != ""
	if !status.Configured {
		return status, nil
	}
	binding, bound, err := m.bindingForApp(userID, app.ID)
	if err != nil {
		return status, err
	}
	if bound {
		status.Bound = true
		status.Binding = &models.BindingSummary{
			DisplayName: binding.DisplayName,
			BoundAt:     binding.UpdatedAt,
		}
	}
	return status, nil
}

func (m *Manager) UpsertBinding(userID, appID int, info UserInfo) (models.Binding, error) {
	var binding models.Binding
	if err := m.q.UpsertBinding.Get(&binding, userID, appID, info.OpenID, info.UnionID, info.UserID, info.TenantKey, info.Name, info.AvatarURL); err != nil {
		if dbutil.IsUniqueViolationError(err) {
			return binding, envelope.NewError(envelope.ConflictError, m.i18n.T("notification.feishu.accountAlreadyBound"), nil)
		}
		m.lo.Error("error saving feishu binding", "user_id", userID, "app_id", appID, "error", err)
		return binding, envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return binding, nil
}

func (m *Manager) DeleteBinding(userID int) error {
	app, found, err := m.getDefaultApp()
	if err != nil || !found {
		return err
	}
	tx, err := m.db.Beginx()
	if err != nil {
		m.lo.Error("error starting feishu unbind", "user_id", userID, "app_id", app.ID, "error", err)
		return envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	defer tx.Rollback()
	if _, err := tx.Stmtx(m.q.DeleteBinding).Exec(userID, app.ID); err != nil {
		m.lo.Error("error deleting feishu binding", "user_id", userID, "app_id", app.ID, "error", err)
		return envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	if _, err := tx.Stmtx(m.q.DeleteBindingQueue).Exec(userID, app.ID); err != nil {
		m.lo.Error("error deleting pending feishu notifications", "user_id", userID, "app_id", app.ID, "error", err)
		return envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	if err := tx.Commit(); err != nil {
		m.lo.Error("error committing feishu unbind", "user_id", userID, "app_id", app.ID, "error", err)
		return envelope.NewError(envelope.GeneralError, m.i18n.T("globals.messages.somethingWentWrong"), nil)
	}
	return nil
}

func (m *Manager) Enqueue(payload notificationchannels.FeishuPayload) bool {
	app, enabled, err := m.EnabledApp()
	if err != nil {
		m.lo.Error("error loading feishu app for notification", "user_id", payload.UserID, "error", err)
		return false
	}
	if !enabled {
		return false
	}
	_, bound, err := m.bindingForApp(payload.UserID, app.ID)
	if err != nil {
		m.lo.Error("error checking feishu binding for notification", "user_id", payload.UserID, "error", err)
		return false
	}
	if !bound {
		return false
	}
	linkURL := payload.LinkURL
	if linkURL != "" {
		rootURL, err := m.settings.GetAppRootURL()
		if err != nil {
			m.lo.Error("error loading app root URL for feishu notification", "user_id", payload.UserID, "error", err)
			return false
		}
		if strings.HasPrefix(linkURL, "/") {
			linkURL = strings.TrimRight(rootURL, "/") + linkURL
		}
	}
	if _, err := m.q.Enqueue.Exec(payload.UserID, app.ID, payload.NotificationType, payload.Title, m.notificationBody(payload), linkURL); err != nil {
		m.lo.Error("error queueing feishu notification", "user_id", payload.UserID, "type", payload.NotificationType, "error", err)
		return false
	}
	select {
	case m.wake <- struct{}{}:
	default:
	}
	return true
}

func (m *Manager) notificationBody(payload notificationchannels.FeishuPayload) string {
	var sections []string
	subject := strings.TrimSpace(payload.ConversationSubject)
	if subject != "" && subject != strings.TrimSpace(payload.Title) {
		sections = append(sections, "**"+m.i18n.T("notification.feishu.subjectLabel")+"**\n"+subject)
	}
	if contact := strings.TrimSpace(payload.ContactName); contact != "" {
		sections = append(sections, "**"+m.i18n.T("notification.feishu.contactLabel")+"**\n"+contact)
	}
	body := strings.TrimSpace(payload.Body)
	if body == "" || body == subject {
		return strings.Join(sections, "\n\n")
	}
	if isCustomerReply(payload.NotificationType) {
		reply := "**" + m.i18n.T("notification.feishu.customerReplyLabel") + "**\n" + body
		if len(sections) == 0 {
			return reply
		}
		return strings.Join(sections, "\n\n") + cardDivider + reply
	}
	sections = append(sections, body)
	return strings.Join(sections, "\n\n")
}

func isCustomerReply(notificationType nmodels.NotificationType) bool {
	switch notificationType {
	case nmodels.NotificationTypeNewReply,
		nmodels.NotificationTypeNewReplyParticipating,
		nmodels.NotificationTypeConversationReopened:
		return true
	default:
		return false
	}
}

func (m *Manager) Run(ctx context.Context) {
	var wg sync.WaitGroup
	for range m.workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m.worker(ctx)
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		m.cleanupLoop(ctx)
	}()
	wg.Wait()
}

func (m *Manager) worker(ctx context.Context) {
	ticker := time.NewTicker(queuePollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.drain(ctx)
		case <-m.wake:
			m.drain(ctx)
		}
	}
}

func (m *Manager) drain(ctx context.Context) {
	for ctx.Err() == nil {
		if m.processDue(ctx) == 0 {
			return
		}
	}
}

func (m *Manager) processDue(ctx context.Context) int {
	var items []models.QueueItem
	if err := m.q.ClaimDue.SelectContext(ctx, &items, queueBatch, m.maxAttempts, time.Now().Add(queueLease)); err != nil {
		if !errors.Is(err, context.Canceled) {
			m.lo.Error("error claiming due feishu notifications", "error", err)
		}
		return 0
	}
	for _, item := range items {
		m.processItem(ctx, item)
	}
	return len(items)
}

func (m *Manager) processItem(ctx context.Context, item models.QueueItem) {
	app, found, err := m.GetApp(item.AppID)
	if err != nil {
		m.retryItem(item, err)
		return
	}
	if !found || !app.Enabled || app.AppID == "" || app.AppSecret == "" {
		m.deleteItem(item)
		return
	}
	binding, bound, err := m.bindingForApp(item.UserID, item.AppID)
	if err != nil {
		m.retryItem(item, err)
		return
	}
	if !bound {
		m.deleteItem(item)
		return
	}
	card := m.buildCard(item)
	uuid := fmt.Sprintf("libredesk-%d", item.ID)
	if err := m.client.SendCard(ctx, app, binding.OpenID, card, uuid); err != nil {
		if errors.Is(err, context.Canceled) || ctx.Err() != nil {
			return
		}
		if IsRetryable(err) {
			m.retryItem(item, err)
			return
		}
		m.failItem(item, err)
		return
	}
	m.deleteItem(item)
}

func (m *Manager) buildCard(item models.QueueItem) Card {
	return BuildCard(item.Title, item.Body, item.LinkURL, m.i18n.T("notification.feishu.openConversation"), item.NotificationType)
}

func (m *Manager) retryItem(item models.QueueItem, err error) {
	nextAttempt := item.Attempts + 1
	if nextAttempt >= m.maxAttempts {
		m.failItem(item, err)
		return
	}
	backoff := m.retryBackoff << item.Attempts
	if backoff > maxRetryBackoff || backoff <= 0 {
		backoff = maxRetryBackoff
	}
	if _, dbErr := m.q.RetryClaimed.Exec(item.ID, time.Now().Add(backoff), lastError(err), item.ClaimedAt); dbErr != nil {
		m.lo.Error("error scheduling feishu notification retry", "queue_id", item.ID, "error", dbErr)
	}
}

func (m *Manager) failItem(item models.QueueItem, err error) {
	if _, dbErr := m.q.FailClaimed.Exec(item.ID, m.maxAttempts, lastError(err), item.ClaimedAt); dbErr != nil {
		m.lo.Error("error marking feishu notification failed", "queue_id", item.ID, "error", dbErr)
	}
	m.lo.Error("feishu notification delivery failed", "queue_id", item.ID, "user_id", item.UserID, "app_id", item.AppID, "type", item.NotificationType, "error", err)
}

func (m *Manager) deleteItem(item models.QueueItem) {
	if _, err := m.q.DeleteClaimed.Exec(item.ID, item.ClaimedAt); err != nil {
		m.lo.Error("error deleting delivered feishu notification", "queue_id", item.ID, "error", err)
	}
}

func (m *Manager) cleanupLoop(ctx context.Context) {
	ticker := time.NewTicker(cleanupInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := m.cleanup(ctx); err != nil && !errors.Is(err, context.Canceled) {
				m.lo.Error("error cleaning old feishu notifications", "error", err)
			}
		}
	}
}

func (m *Manager) cleanup(ctx context.Context) error {
	result, err := m.q.DeleteOld.ExecContext(ctx)
	if err != nil {
		return err
	}
	if deleted, err := result.RowsAffected(); err == nil && deleted > 0 {
		m.lo.Info("deleted old feishu notifications", "rows_affected", deleted)
	}
	return nil
}

func lastError(err error) string {
	return truncateRunes(err.Error(), maxLastErrorRunes)
}
