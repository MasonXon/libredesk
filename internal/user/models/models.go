package models

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"

	rmodels "github.com/abhinavxd/libredesk/internal/role/models"
	tmodels "github.com/abhinavxd/libredesk/internal/team/models"
	"github.com/lib/pq"
	"github.com/volatiletech/null/v9"
)

const (
	UserModel = "user"

	SystemUserEmail = "System"

	// User types
	UserTypeAgent       = "agent"
	UserTypeContact     = "contact"
	UserTypeVisitor     = "visitor"
	UserTypeAIAssistant = "ai_assistant"

	SSOAccessSourceAgent  = "agent"
	SSOAccessSourcePortal = "portal"

	SSOAccessStatusPending  = "pending"
	SSOAccessStatusApproved = "approved"
	SSOAccessStatusRejected = "rejected"

	SSOAccessDecisionAgent   = "agent"
	SSOAccessDecisionContact = "contact"

	// User availability statuses
	Online  = "online"
	Offline = "offline"
	// Away due to inactivity
	Away = "away"
	// Away due to manual setting from sidebar
	AwayManual         = "away_manual"
	AwayAndReassigning = "away_and_reassigning"
)

// ContactPolicy controls whether contact resolution may modify a matched contact.
type ContactPolicy int

const (
	// ContactReuse resolves to the existing contact without modifying it.
	ContactReuse ContactPolicy = iota
	// ContactSync also updates name/email and enriches external_user_id on a match.
	ContactSync
)

type UserCompact struct {
	ID                 int                  `db:"id" json:"id"`
	Type               string               `db:"type" json:"type"`
	FirstName          string               `db:"first_name" json:"first_name"`
	LastName           string               `db:"last_name" json:"last_name"`
	Email              null.String          `db:"email" json:"email"`
	Enabled            bool                 `db:"enabled" json:"enabled"`
	TOTPEnabled        bool                 `db:"totp_enabled" json:"totp_enabled"`
	AvatarURL          null.String          `db:"avatar_url" json:"avatar_url"`
	ExternalUserID     null.String          `db:"external_user_id" json:"external_user_id"`
	AvailabilityStatus string               `db:"availability_status" json:"availability_status"`
	CreatedAt          time.Time            `db:"created_at" json:"created_at"`
	UpdatedAt          time.Time            `db:"updated_at" json:"updated_at"`
	Teams              tmodels.TeamsCompact `db:"teams" json:"teams"`

	Total int `db:"total" json:"-"`
}

type User struct {
	ID                     int                  `db:"id" json:"id"`
	CreatedAt              time.Time            `db:"created_at" json:"created_at"`
	UpdatedAt              time.Time            `db:"updated_at" json:"updated_at"`
	FirstName              string               `db:"first_name" json:"first_name"`
	LastName               string               `db:"last_name" json:"last_name"`
	Email                  null.String          `db:"email" json:"email"`
	Type                   string               `db:"type" json:"type"`
	AvailabilityStatus     string               `db:"availability_status" json:"availability_status"`
	PhoneNumberCountryCode null.String          `db:"phone_number_country_code" json:"phone_number_country_code"`
	PhoneNumber            null.String          `db:"phone_number" json:"phone_number"`
	AvatarURL              null.String          `db:"avatar_url" json:"avatar_url"`
	Enabled                bool                 `db:"enabled" json:"enabled"`
	Password               null.String          `db:"password" json:"-"`
	PasswordSet            bool                 `db:"password_set" json:"-"`
	LastActiveAt           null.Time            `db:"last_active_at" json:"last_active_at"`
	LastLoginAt            null.Time            `db:"last_login_at" json:"last_login_at"`
	Roles                  pq.StringArray       `db:"roles" json:"roles"`
	Permissions            pq.StringArray       `db:"permissions" json:"permissions"`
	Country                null.String          `db:"country" json:"country"`
	Company                null.String          `db:"company" json:"company"`
	TOTPSecret             null.String          `db:"totp_secret" json:"-"`
	TOTPEnabled            bool                 `db:"totp_enabled" json:"totp_enabled"`
	TOTPRecoveryCodes      json.RawMessage      `db:"totp_recovery_codes" json:"-"`
	Meta                   json.RawMessage      `db:"meta" json:"meta"`
	CustomAttributes       json.RawMessage      `db:"custom_attributes" json:"custom_attributes"`
	ExternalUserID         null.String          `db:"external_user_id" json:"external_user_id"`
	Teams                  tmodels.TeamsCompact `db:"teams" json:"teams"`
	ContactChannelID       int                  `db:"contact_channel_id" json:"contact_channel_id,omitempty"`
	NewPassword            string               `db:"-" json:"new_password,omitempty"`
	SendWelcomeEmail       bool                 `db:"-" json:"send_welcome_email,omitempty"`
	InboxID                int                  `json:"-"`
	SourceChannel          null.String          `json:"-"`
	SourceChannelID        null.String          `json:"-"`

	// API Key fields
	APIKey           null.String `db:"api_key" json:"api_key"`
	APIKeyLastUsedAt null.Time   `db:"api_key_last_used_at" json:"api_key_last_used_at"`
	APISecret        null.String `db:"api_secret" json:"-"`

	ChannelIdentities ChannelIdentities `db:"channel_identities" json:"channel_identities,omitempty"`
}

type Force2FAScope struct {
	All    bool
	Agents bool
	Admins bool
}

func (s Force2FAScope) Covers(userType string, isAdmin bool) bool {
	if s.All && (userType == UserTypeAgent || userType == UserTypeContact) {
		return true
	}
	if userType != UserTypeAgent {
		return false
	}
	return s.Agents || (isAdmin && s.Admins)
}

func (s Force2FAScope) Any() bool {
	return s.All || s.Agents || s.Admins
}

type Force2FARecipient struct {
	ID        int    `db:"id"`
	Type      string `db:"type"`
	Email     string `db:"email"`
	FirstName string `db:"first_name"`
	LastName  string `db:"last_name"`
}

type SSOAccessRecipient struct {
	ID        int    `db:"id"`
	Email     string `db:"email"`
	FirstName string `db:"first_name"`
	LastName  string `db:"last_name"`
}

type SSOAccessRequest struct {
	ID            int         `db:"id" json:"id"`
	CreatedAt     time.Time   `db:"created_at" json:"created_at"`
	UpdatedAt     time.Time   `db:"updated_at" json:"updated_at"`
	Email         string      `db:"email" json:"email"`
	FirstName     string      `db:"first_name" json:"first_name"`
	LastName      string      `db:"last_name" json:"last_name"`
	Source        string      `db:"source" json:"source"`
	ProviderID    null.Int    `db:"provider_id" json:"provider_id"`
	ProviderName  string      `db:"provider_name" json:"provider_name"`
	EmailVerified bool        `db:"email_verified" json:"email_verified"`
	Status        string      `db:"status" json:"status"`
	Decision      null.String `db:"decision" json:"decision"`
	DecidedBy     null.Int    `db:"decided_by" json:"decided_by"`
	DecidedAt     null.Time   `db:"decided_at" json:"decided_at"`
	CreatedUserID null.Int    `db:"created_user_id" json:"created_user_id"`
}

type SSOAccessAllowedDomain struct {
	ID                   int         `db:"id" json:"id"`
	Domain               string      `db:"domain" json:"domain"`
	RequireEmailVerified bool        `db:"require_email_verified" json:"require_email_verified"`
	RoleID               null.Int    `db:"role_id" json:"role_id"`
	RoleName             null.String `db:"role_name" json:"role_name"`
	CreatedAt            time.Time   `db:"created_at" json:"created_at"`
	CreatedBy            null.Int    `db:"created_by" json:"created_by"`
}

// ChannelIdentity is a per-channel identifier (e.g. a WhatsApp phone) linked to a contact.
type ChannelIdentity struct {
	Channel    string `db:"channel" json:"channel"`
	Identifier string `db:"identifier" json:"identifier"`
}

type ChannelIdentities []ChannelIdentity

func (c *ChannelIdentities) Scan(src interface{}) error {
	if src == nil {
		*c = nil
		return nil
	}
	switch v := src.(type) {
	case []byte:
		return json.Unmarshal(v, c)
	default:
		return fmt.Errorf("unsupported type for ChannelIdentities: %T", src)
	}
}

// ChatUser is a user with limited fields for live chat.
type ChatUser struct {
	ID                 int         `db:"id" json:"id"`
	FirstName          string      `db:"first_name" json:"first_name"`
	LastName           string      `db:"last_name" json:"last_name"`
	AvatarURL          null.String `db:"avatar_url" json:"avatar_url"`
	AvailabilityStatus string      `db:"availability_status" json:"availability_status"`
	Type               string      `db:"type" json:"type"`
	ActiveAt           null.Time   `db:"active_at" json:"active_at"`
	Expectation        string      `db:"expectation" json:"expectation,omitempty"`
}

type Note struct {
	ID        int         `db:"id" json:"id"`
	CreatedAt time.Time   `db:"created_at" json:"created_at"`
	UpdatedAt time.Time   `db:"updated_at" json:"updated_at"`
	ContactID int         `db:"contact_id" json:"contact_id"`
	Note      string      `db:"note" json:"note"`
	UserID    int         `db:"user_id" json:"user_id"`
	FirstName string      `db:"first_name" json:"first_name"`
	LastName  string      `db:"last_name" json:"last_name"`
	AvatarURL null.String `db:"avatar_url" json:"avatar_url"`
}

type OfflineUser struct {
	ID   int    `db:"id"`
	Type string `db:"type"`
}

func (u *User) FullName() string {
	return u.FirstName + " " + u.LastName
}

func (u *User) HasAdminRole() bool {
	return slices.Contains(u.Roles, rmodels.RoleAdmin)
}

func (u *User) IsSystemUser() bool {
	return u.Email.String == SystemUserEmail
}
