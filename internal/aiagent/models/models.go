package models

import (
	"encoding/json"
	"time"

	"github.com/lib/pq"
	"github.com/volatiletech/null/v9"
)

// FAQ suggestion review states.
const (
	FAQStatusPending  = "pending"
	FAQStatusApproved = "approved"
	FAQStatusRejected = "rejected"
)

// Assistant types decide what an assistant is used for.
const (
	// AssistantTypeSupport replies to customers on assigned conversations.
	AssistantTypeSupport = "support"
	// AssistantTypeClassification classifies conversations into categories.
	AssistantTypeClassification = "classification"
)

// Low confidence actions decide what a classification assistant does when its
// answer falls below the configured confidence.
const (
	LowConfidenceSkip     = "skip"
	LowConfidenceFallback = "fallback"
)

// Post-handoff actions decide what a support assistant does after handing a
// conversation to a human.
const (
	PostHandoffFallbackTeam = "fallback_team"
	PostHandoffClassify     = "classify"
)

// Tone and response-length presets shape the customer-facing voice.
var (
	Tones              = []string{"friendly", "professional", "neutral", "casual"}
	ResponseLengths    = []string{"concise", "balanced", "detailed"}
	AssistantTypes     = []string{AssistantTypeSupport, AssistantTypeClassification}
	PostHandoffActions = []string{PostHandoffFallbackTeam, PostHandoffClassify}
)

// DefaultMinConfidence is the confidence a classification result must reach to
// be applied when the assistant does not configure one.
const DefaultMinConfidence = 0.6

// Assistant is one AI assistant: a persona plus the ai_assistant user that carries its identity.
type Assistant struct {
	ID                      int            `db:"id" json:"id"`
	CreatedAt               time.Time      `db:"created_at" json:"created_at"`
	UpdatedAt               time.Time      `db:"updated_at" json:"updated_at"`
	UserID                  int            `db:"user_id" json:"user_id"`
	Name                    string         `db:"name" json:"name"`
	AvatarURL               null.String    `db:"avatar_url" json:"avatar_url"`
	Description             string         `db:"description" json:"description"`
	Instructions            string         `db:"instructions" json:"instructions"`
	Guardrails              string         `db:"guardrails" json:"guardrails"`
	Expectation             string         `db:"expectation" json:"expectation"`
	Tone                    string         `db:"tone" json:"tone"`
	ResponseLength          string         `db:"response_length" json:"response_length"`
	MaxTurns                int            `db:"max_turns" json:"max_turns"`
	FallbackTeamID          null.Int       `db:"fallback_team_id" json:"fallback_team_id"`
	PostHandoffAction       string         `db:"post_handoff_action" json:"post_handoff_action"`
	PostHandoffClassifierID null.Int       `db:"post_handoff_classifier_id" json:"post_handoff_classifier_id"`
	CitationsEnabled        bool           `db:"citations_enabled" json:"citations_enabled"`
	HandoffEnabled          bool           `db:"handoff_enabled" json:"handoff_enabled"`
	Languages               pq.StringArray `db:"languages" json:"languages"`
	Enabled                 bool           `db:"enabled" json:"enabled"`
	ToolIDs                 []int          `db:"-" json:"tool_ids"`

	// Type is either support or classification.
	Type string `db:"type" json:"type"`
	// ClassificationCategories is kept for the database column; classifications
	// now choose from the workspace lists directly, so it is always empty.
	ClassificationCategories json.RawMessage `db:"classification_categories" json:"classification_categories"`
	// MinConfidence is the lowest confidence a classification result may have
	// to be applied.
	MinConfidence float64 `db:"min_confidence" json:"min_confidence"`
	// LowConfidenceAction is skip or fallback.
	LowConfidenceAction string `db:"low_confidence_action" json:"low_confidence_action"`
	// ClassificationTag is added to every conversation the assistant classifies.
	ClassificationTag string `db:"classification_tag" json:"classification_tag"`
	// OverwriteExisting makes a classification replace the team, assignee,
	// priority, SLA policy and tags already set on the conversation instead of
	// only adding to them.
	OverwriteExisting bool `db:"overwrite_existing" json:"overwrite_existing"`

	// RemoveAvatar, when set on a save request, clears the assistant's current avatar.
	RemoveAvatar bool `db:"-" json:"remove_avatar"`
}

// PreviewSource is one knowledge item a preview reply was grounded in.
type PreviewSource struct {
	ID    int     `json:"id"`
	Type  string  `json:"type"`
	Title string  `json:"title"`
	Score float64 `json:"score"`
	URL   string  `json:"url,omitempty"`
}

// RecentConversation is a summary row of a contact's past conversation, fed to the assistant as context.
type RecentConversation struct {
	UUID            string    `db:"uuid"`
	ReferenceNumber string    `db:"reference_number"`
	CreatedAt       time.Time `db:"created_at"`
	Subject         string    `db:"subject"`
	Status          string    `db:"status"`
}

// StatWindow holds the raw counts scanned for one time window.
type StatWindow struct {
	Conversations int     `db:"conversations"`
	Replies       int     `db:"replies"`
	Handoffs      int     `db:"handoffs"`
	Resolves      int     `db:"resolves"`
	Reopened      int     `db:"reopened"`
	CSATCount     int     `db:"csat_count"`
	CSATAvg       float64 `db:"csat_avg"`
	CSATPositive  float64 `db:"csat_positive"`
}

// AssistantStats is the computed window summary with derived rates and trend deltas vs the previous equal window.
type AssistantStats struct {
	RangeDays      int                `json:"range_days"`
	Conversations  int                `json:"conversations"`
	Replies        int                `json:"replies"`
	Handoffs       int                `json:"handoffs"`
	Resolved       int                `json:"resolved"`
	Reopened       int                `json:"reopened"`
	ResolutionRate float64            `json:"resolution_rate"`
	HandoffRate    float64            `json:"handoff_rate"`
	ReopenRate     float64            `json:"reopen_rate"`
	Depth          float64            `json:"depth"`
	CSATCount      int                `json:"csat_count"`
	CSATAvg        float64            `json:"csat_avg"`
	CSATPositive   float64            `json:"csat_positive"`
	Trends         map[string]float64 `json:"trends"`
}

// FAQSuggestion is a candidate Q&A mined from a resolved conversation, awaiting review.
type FAQSuggestion struct {
	ID                          int       `db:"id" json:"id"`
	CreatedAt                   time.Time `db:"created_at" json:"created_at"`
	UpdatedAt                   time.Time `db:"updated_at" json:"updated_at"`
	ConversationID              int       `db:"conversation_id" json:"conversation_id"`
	Question                    string    `db:"question" json:"question"`
	Answer                      string    `db:"answer" json:"answer"`
	Status                      string    `db:"status" json:"status"`
	ReviewedByID                null.Int  `db:"reviewed_by_id" json:"reviewed_by_id"`
	ReviewedAt                  null.Time `db:"reviewed_at" json:"reviewed_at"`
	ConversationUUID            string    `db:"conversation_uuid" json:"conversation_uuid"`
	ConversationReferenceNumber string    `db:"reference_number" json:"conversation_reference_number"`
}
