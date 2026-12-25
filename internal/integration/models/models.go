package models

import (
	"encoding/json"
	"time"

	"github.com/lib/pq"
	"github.com/volatiletech/null/v9"
)

// Integration is one GitLab, GitHub or Scion connection. Provider-specific connection
// fields live in Config; the columns shared by all providers are kept separate.
type Integration struct {
	ID                    int             `db:"id" json:"id"`
	CreatedAt             time.Time       `db:"created_at" json:"created_at"`
	UpdatedAt             time.Time       `db:"updated_at" json:"updated_at"`
	Provider              string          `db:"provider" json:"provider"`
	Name                  string          `db:"name" json:"name"`
	Enabled               bool            `db:"enabled" json:"enabled"`
	SyncInterval          string          `db:"sync_interval" json:"sync_interval"`
	InboxID               int             `db:"inbox_id" json:"inbox_id"`
	MailCustomer          bool            `db:"mail_customer" json:"mail_customer"`
	CloseOnClose          bool            `db:"close_on_close" json:"close_on_close"`
	ClosedStatus          string          `db:"closed_status" json:"closed_status"`
	SLAWarnBefore         string          `db:"sla_warn_before" json:"sla_warn_before"`
	SLAWarnMode           string          `db:"sla_warn_mode" json:"sla_warn_mode"`
	RedactionEnabled      bool            `db:"redaction_enabled" json:"redaction_enabled"`
	RedactionTerms        pq.StringArray  `db:"redaction_terms" json:"redaction_terms"`
	AIRedactionEnabled    bool            `db:"ai_redaction_enabled" json:"ai_redaction_enabled"`
	AIRedactionURL        string          `db:"ai_redaction_url" json:"ai_redaction_url"`
	AIRedactionKey        string          `db:"ai_redaction_key" json:"ai_redaction_key"`
	AIRedactionModel      string          `db:"ai_redaction_model" json:"ai_redaction_model"`
	AIRedactionProviderID int             `db:"ai_redaction_provider_id" json:"ai_redaction_provider_id"`
	APIToken              string          `db:"api_token" json:"api_token"`
	WebhookSecret         string          `db:"webhook_secret" json:"webhook_secret"`
	Config                json.RawMessage `db:"config" json:"config"`
}

// IntegrationSummary is the secret-free row used by the API list. HasToken
// reports whether an API token is stored without decrypting it.
type IntegrationSummary struct {
	ID                 int       `db:"id" json:"id"`
	CreatedAt          time.Time `db:"created_at" json:"created_at"`
	UpdatedAt          time.Time `db:"updated_at" json:"updated_at"`
	Provider           string    `db:"provider" json:"provider"`
	Name               string    `db:"name" json:"name"`
	Enabled            bool      `db:"enabled" json:"enabled"`
	SyncInterval       string    `db:"sync_interval" json:"sync_interval"`
	RedactionEnabled   bool      `db:"redaction_enabled" json:"redaction_enabled"`
	AIRedactionEnabled bool      `db:"ai_redaction_enabled" json:"ai_redaction_enabled"`
	InboxID            int       `db:"inbox_id" json:"inbox_id"`
	HasToken           bool      `db:"has_token" json:"has_token"`
}

// GitLabIssue maps a conversation to the GitLab issue created for it. A row
// with IssueIID == 0 is a pending import claim that has not created the issue
// yet; ClaimToken and ClaimedAt let a crashed import be recovered.
type GitLabIssue struct {
	ID               int64     `db:"id" json:"id"`
	CreatedAt        time.Time `db:"created_at" json:"created_at"`
	UpdatedAt        time.Time `db:"updated_at" json:"updated_at"`
	IntegrationID    int       `db:"integration_id" json:"integration_id"`
	RuleID           string    `db:"rule_id" json:"rule_id"`
	ConversationUUID string    `db:"conversation_uuid" json:"conversation_uuid"`
	Project          string    `db:"project" json:"project"`
	IssueIID         int       `db:"issue_iid" json:"issue_iid"`
	IssueURL         string    `db:"issue_url" json:"issue_url"`
	IssueState       string    `db:"issue_state" json:"issue_state"`
	MappedStatus     string    `db:"mapped_status" json:"mapped_status"`
	LastNoteID       int64     `db:"last_note_id" json:"last_note_id"`
	ClaimToken       string    `db:"claim_token" json:"-"`
	ClaimedAt        null.Time `db:"claimed_at" json:"-"`
}

// GitHubIssue maps a GitHub issue to the conversation imported from it. A row
// with an empty ConversationUUID either records an issue that existed before
// the first sync (baseline, empty ClaimToken) or is an import claim in flight
// (ClaimToken and ClaimedAt set).
type GitHubIssue struct {
	ID                    int64     `db:"id" json:"id"`
	CreatedAt             time.Time `db:"created_at" json:"created_at"`
	UpdatedAt             time.Time `db:"updated_at" json:"updated_at"`
	Repo                  string    `db:"repo" json:"repo"`
	RuleID                string    `db:"rule_id" json:"rule_id"`
	IssueNumber           int       `db:"issue_number" json:"issue_number"`
	ConversationUUID      string    `db:"conversation_uuid" json:"conversation_uuid"`
	IssueURL              string    `db:"issue_url" json:"issue_url"`
	IssueState            string    `db:"issue_state" json:"issue_state"`
	MappedStatus          string    `db:"mapped_status" json:"mapped_status"`
	LastCommentID         int64     `db:"last_comment_id" json:"last_comment_id"`
	LastOutgoingMessageID int64     `db:"last_outgoing_message_id" json:"last_outgoing_message_id"`
	ClaimToken            string    `db:"claim_token" json:"-"`
	ClaimedAt             null.Time `db:"claimed_at" json:"-"`
}

// ScionIssue maps a conversation to the Scion issue created for it. A row with
// IssueNumber == 0 is a pending import claim, recovered after a crash by its
// claim token.
type ScionIssue struct {
	ID                    int64     `db:"id" json:"id"`
	CreatedAt             time.Time `db:"created_at" json:"created_at"`
	UpdatedAt             time.Time `db:"updated_at" json:"updated_at"`
	IntegrationID         int       `db:"integration_id" json:"integration_id"`
	RuleID                string    `db:"rule_id" json:"rule_id"`
	ConversationUUID      string    `db:"conversation_uuid" json:"conversation_uuid"`
	Repo                  string    `db:"repo" json:"repo"`
	IssueNumber           int       `db:"issue_number" json:"issue_number"`
	IssueURL              string    `db:"issue_url" json:"issue_url"`
	IssueState            string    `db:"issue_state" json:"issue_state"`
	MappedStatus          string    `db:"mapped_status" json:"mapped_status"`
	LastCommentID         int64     `db:"last_comment_id" json:"last_comment_id"`
	LastOutgoingMessageID int64     `db:"last_outgoing_message_id" json:"last_outgoing_message_id"`
	LastIncomingMessageID int64     `db:"last_incoming_message_id" json:"last_incoming_message_id"`
	CloseSummaryKey       string    `db:"close_summary_key" json:"close_summary_key"`
	ReopenSummaryKey      string    `db:"reopen_summary_key" json:"reopen_summary_key"`
	LabelSummaryKey       string    `db:"label_summary_key" json:"label_summary_key"`
	ClaimToken            string    `db:"claim_token" json:"-"`
	ClaimedAt             null.Time `db:"claimed_at" json:"-"`
}

// ScionDigestItem is one imported Scion comment waiting to be sent to the
// customer in a digest reply. CreatedAt is the server-side import time used
// for the silence and maximum-wait triggers.
type ScionDigestItem struct {
	ID               int64           `db:"id" json:"id"`
	CreatedAt        time.Time       `db:"created_at" json:"created_at"`
	UpdatedAt        time.Time       `db:"updated_at" json:"updated_at"`
	IntegrationID    int             `db:"integration_id" json:"integration_id"`
	MappingID        int64           `db:"mapping_id" json:"mapping_id"`
	ConversationUUID string          `db:"conversation_uuid" json:"conversation_uuid"`
	Repo             string          `db:"repo" json:"repo"`
	IssueNumber      int             `db:"issue_number" json:"issue_number"`
	CommentID        int64           `db:"comment_id" json:"comment_id"`
	Author           string          `db:"author" json:"author"`
	CommentCreatedAt time.Time       `db:"comment_created_at" json:"comment_created_at"`
	BodyHTML         string          `db:"body_html" json:"body_html"`
	BodyText         string          `db:"body_text" json:"body_text"`
	Media            json.RawMessage `db:"media" json:"media"`
	Status           string          `db:"status" json:"status"`
	BatchID          null.Int64      `db:"batch_id" json:"batch_id"`
	SkipReason       string          `db:"skip_reason" json:"skip_reason"`
}

// ScionDigestPendingStats aggregates the pending comments of one mapping.
type ScionDigestPendingStats struct {
	Count        int64      `db:"count"`
	FirstAt      null.Time  `db:"first_at"`
	LastAt       null.Time  `db:"last_at"`
	MinCommentID null.Int64 `db:"min_comment_id"`
	MaxCommentID null.Int64 `db:"max_comment_id"`
}

// ScionDigestBatch combines a set of pending comments into one customer reply.
// ClaimedAt leases the batch to one worker while it renders and queues it.
type ScionDigestBatch struct {
	ID               int64           `db:"id" json:"id"`
	CreatedAt        time.Time       `db:"created_at" json:"created_at"`
	UpdatedAt        time.Time       `db:"updated_at" json:"updated_at"`
	IntegrationID    int             `db:"integration_id" json:"integration_id"`
	MappingID        int64           `db:"mapping_id" json:"mapping_id"`
	ConversationUUID string          `db:"conversation_uuid" json:"conversation_uuid"`
	RuleID           string          `db:"rule_id" json:"rule_id"`
	Repo             string          `db:"repo" json:"repo"`
	IssueNumber      int             `db:"issue_number" json:"issue_number"`
	TriggerReason    string          `db:"trigger_reason" json:"trigger_reason"`
	Status           string          `db:"status" json:"status"`
	IdempotencyKey   string          `db:"idempotency_key" json:"idempotency_key"`
	MessageUUID      null.String     `db:"message_uuid" json:"message_uuid"`
	CommentCount     int             `db:"comment_count" json:"comment_count"`
	FirstCommentAt   time.Time       `db:"first_comment_at" json:"first_comment_at"`
	LastCommentAt    time.Time       `db:"last_comment_at" json:"last_comment_at"`
	Attempts         int             `db:"attempts" json:"attempts"`
	NextAttemptAt    null.Time       `db:"next_attempt_at" json:"next_attempt_at"`
	ClaimedAt        null.Time       `db:"claimed_at" json:"claimed_at"`
	LastError        string          `db:"last_error" json:"last_error"`
	Summary          string          `db:"summary" json:"summary"`
	Snapshot         json.RawMessage `db:"snapshot" json:"snapshot"`
}

// TriggerLog is one executed inbound webhook or outbound trigger. Message carries
// the error returned by the provider so the admin UI can explain a failure.
type TriggerLog struct {
	ID               int64     `db:"id" json:"id"`
	CreatedAt        time.Time `db:"created_at" json:"created_at"`
	IntegrationID    int       `db:"integration_id" json:"integration_id"`
	Source           string    `db:"source" json:"source"`
	Event            string    `db:"event" json:"event"`
	EventID          string    `db:"event_id" json:"event_id"`
	Status           string    `db:"status" json:"status"`
	HTTPStatus       int       `db:"http_status" json:"http_status"`
	HTTPStatusScope  string    `db:"http_status_scope" json:"http_status_scope"`
	Repo             string    `db:"repo" json:"repo"`
	IssueNumber      int       `db:"issue_number" json:"issue_number"`
	ConversationUUID string    `db:"conversation_uuid" json:"conversation_uuid"`
	RuleID           string    `db:"rule_id" json:"rule_id"`
	Message          string    `db:"message" json:"message"`
	DurationMs       int       `db:"duration_ms" json:"duration_ms"`
}

// GitHubRepo tracks whether a repository already had its first-run baseline.
type GitHubRepo struct {
	Repo      string    `db:"repo" json:"repo"`
	Baselined bool      `db:"baselined" json:"baselined"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
}
