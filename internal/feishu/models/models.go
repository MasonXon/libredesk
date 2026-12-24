package models

import (
	"strings"
	"time"

	nmodels "github.com/abhinavxd/libredesk/internal/notification/models"
	"github.com/abhinavxd/libredesk/internal/stringutil"
)

// App is a Feishu self-built application configuration.
type App struct {
	ID          int       `db:"id" json:"id"`
	CreatedAt   time.Time `db:"created_at" json:"created_at"`
	UpdatedAt   time.Time `db:"updated_at" json:"updated_at"`
	Name        string    `db:"name" json:"name"`
	AppID       string    `db:"app_id" json:"app_id"`
	AppSecret   string    `db:"app_secret" json:"app_secret"`
	BaseURL     string    `db:"base_url" json:"base_url"`
	Enabled     bool      `db:"enabled" json:"enabled"`
	IsDefault   bool      `db:"is_default" json:"is_default"`
	HasSecret   bool      `db:"-" json:"has_secret"`
	RedirectURI string    `db:"-" json:"redirect_uri"`
}

// MaskSecret replaces the stored app secret with the API mask.
func (a *App) MaskSecret() {
	if a.HasSecret {
		a.AppSecret = strings.Repeat(stringutil.PasswordDummy, 10)
		return
	}
	a.AppSecret = ""
}

// Binding links an agent to a Feishu account for the default application.
type Binding struct {
	ID           int64     `db:"id" json:"id"`
	CreatedAt    time.Time `db:"created_at" json:"created_at"`
	UpdatedAt    time.Time `db:"updated_at" json:"updated_at"`
	UserID       int       `db:"user_id" json:"user_id"`
	AppID        int       `db:"app_id" json:"app_id"`
	OpenID       string    `db:"open_id" json:"open_id"`
	UnionID      string    `db:"union_id" json:"union_id"`
	FeishuUserID string    `db:"feishu_user_id" json:"feishu_user_id"`
	TenantKey    string    `db:"tenant_key" json:"tenant_key"`
	DisplayName  string    `db:"display_name" json:"display_name"`
	AvatarURL    string    `db:"avatar_url" json:"avatar_url"`
}

type BindingSummary struct {
	DisplayName string    `json:"display_name"`
	BoundAt     time.Time `json:"bound_at"`
}

// BindingStatus is the agent-facing Feishu binding state.
type BindingStatus struct {
	Configured    bool            `json:"configured"`
	Bound         bool            `json:"bound"`
	FeishuEnabled bool            `json:"feishu_enabled"`
	Binding       *BindingSummary `json:"binding,omitempty"`
}

// QueueItem is one persisted Feishu notification delivery.
type QueueItem struct {
	ID               int64                    `db:"id"`
	CreatedAt        time.Time                `db:"created_at"`
	ClaimedAt        time.Time                `db:"claimed_at"`
	UserID           int                      `db:"user_id"`
	AppID            int                      `db:"app_id"`
	NotificationType nmodels.NotificationType `db:"notification_type"`
	Title            string                   `db:"title"`
	Body             string                   `db:"body"`
	LinkURL          string                   `db:"link_url"`
	Attempts         int                      `db:"attempts"`
	SendAt           time.Time                `db:"send_at"`
	LastError        string                   `db:"last_error"`
}
