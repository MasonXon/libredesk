package models

import (
	"time"

	"github.com/volatiletech/null/v9"
)

// GitLabIssue maps a conversation to the GitLab issue created for it. A row
// with IssueIID == 0 is a pending import claim that has not created the issue
// yet; ClaimToken and ClaimedAt let a crashed import be recovered.
type GitLabIssue struct {
	ID               int64     `db:"id" json:"id"`
	CreatedAt        time.Time `db:"created_at" json:"created_at"`
	UpdatedAt        time.Time `db:"updated_at" json:"updated_at"`
	ConversationUUID string    `db:"conversation_uuid" json:"conversation_uuid"`
	Project          string    `db:"project" json:"project"`
	IssueIID         int       `db:"issue_iid" json:"issue_iid"`
	IssueURL         string    `db:"issue_url" json:"issue_url"`
	IssueState       string    `db:"issue_state" json:"issue_state"`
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
	IssueNumber           int       `db:"issue_number" json:"issue_number"`
	ConversationUUID      string    `db:"conversation_uuid" json:"conversation_uuid"`
	IssueURL              string    `db:"issue_url" json:"issue_url"`
	IssueState            string    `db:"issue_state" json:"issue_state"`
	LastCommentID         int64     `db:"last_comment_id" json:"last_comment_id"`
	LastOutgoingMessageID int64     `db:"last_outgoing_message_id" json:"last_outgoing_message_id"`
	ClaimToken            string    `db:"claim_token" json:"-"`
	ClaimedAt             null.Time `db:"claimed_at" json:"-"`
}

// GitHubRepo tracks whether a repository already had its first-run baseline.
type GitHubRepo struct {
	Repo      string    `db:"repo" json:"repo"`
	Baselined bool      `db:"baselined" json:"baselined"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
}
