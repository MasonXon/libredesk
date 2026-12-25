package integration

import (
	"database/sql"
	"errors"
	"time"

	"github.com/abhinavxd/libredesk/internal/integration/models"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
	"github.com/volatiletech/null/v9"
)

// queries contains prepared SQL queries.
type queries struct {
	GetLinkedIssueAttrKey *sqlx.Stmt `query:"get-linked-issue-attribute-key"`

	GetGitLabIssueByConversation   *sqlx.Stmt `query:"get-gitlab-issue-by-conversation"`
	ListGitLabIssuesByConversation *sqlx.Stmt `query:"list-gitlab-issues-by-conversation"`
	GetGitLabIssueByProjectIID     *sqlx.Stmt `query:"get-gitlab-issue-by-project-iid"`
	ListGitLabIssues               *sqlx.Stmt `query:"list-gitlab-issues"`
	InsertGitLabIssue              *sqlx.Stmt `query:"insert-gitlab-issue"`
	ClaimGitLabIssue               *sqlx.Stmt `query:"claim-gitlab-issue"`
	TakeGitLabClaim                *sqlx.Stmt `query:"take-gitlab-claim"`
	DeleteGitLabClaim              *sqlx.Stmt `query:"delete-gitlab-claim"`
	DeleteGitLabIssue              *sqlx.Stmt `query:"delete-gitlab-issue"`
	UpdateGitLabIssueCursor        *sqlx.Stmt `query:"update-gitlab-issue-cursor"`
	UpdateGitLabMappedStatus       *sqlx.Stmt `query:"update-gitlab-mapped-status"`

	GetGitHubIssue            *sqlx.Stmt `query:"get-github-issue"`
	ListGitHubIssues          *sqlx.Stmt `query:"list-github-issues"`
	ListGitHubIssuesByConv    *sqlx.Stmt `query:"list-github-issues-by-conversation"`
	InsertGitHubIssue         *sqlx.Stmt `query:"insert-github-issue"`
	ClaimGitHubIssue          *sqlx.Stmt `query:"claim-github-issue"`
	TakeGitHubClaim           *sqlx.Stmt `query:"take-github-claim"`
	RefreshGitHubClaim        *sqlx.Stmt `query:"refresh-github-claim"`
	UpdateGitHubIssueState    *sqlx.Stmt `query:"update-github-issue-state"`
	UpdateGitHubMappedStatus  *sqlx.Stmt `query:"update-github-mapped-status"`
	UpdateGitHubIssueCursors  *sqlx.Stmt `query:"update-github-issue-cursors"`
	UpdateGitHubIssueConv     *sqlx.Stmt `query:"update-github-issue-conversation"`
	DeleteGitHubIssue         *sqlx.Stmt `query:"delete-github-issue"`
	GetConversationByGHIssue  *sqlx.Stmt `query:"get-conversation-by-github-issue"`
	GetGitHubRepo             *sqlx.Stmt `query:"get-github-repo"`
	UpsertGitHubRepoBaselined *sqlx.Stmt `query:"upsert-github-repo-baselined"`

	GetScionIssueByConversation   *sqlx.Stmt `query:"get-scion-issue-by-conversation"`
	ListScionIssuesByConversation *sqlx.Stmt `query:"list-scion-issues-by-conversation"`
	ListScionIssues               *sqlx.Stmt `query:"list-scion-issues"`
	GetScionIssueByRepoNumber     *sqlx.Stmt `query:"get-scion-issue-by-repo-number"`
	InsertScionIssue              *sqlx.Stmt `query:"insert-scion-issue"`
	ClaimScionIssue               *sqlx.Stmt `query:"claim-scion-issue"`
	TakeScionClaim                *sqlx.Stmt `query:"take-scion-claim"`
	DeleteScionClaim              *sqlx.Stmt `query:"delete-scion-claim"`
	DeleteScionIssue              *sqlx.Stmt `query:"delete-scion-issue"`
	UpdateScionIssueCursor        *sqlx.Stmt `query:"update-scion-issue-cursor"`
	UpdateScionMappedStatus       *sqlx.Stmt `query:"update-scion-mapped-status"`
	MarkScionCloseSummaryHandled  *sqlx.Stmt `query:"mark-scion-close-summary-handled"`
	MarkScionReopenSummaryHandled *sqlx.Stmt `query:"mark-scion-reopen-summary-handled"`
	SetScionLabelSummaryKey       *sqlx.Stmt `query:"set-scion-label-summary-key"`
	ClearScionLabelSummaryKey     *sqlx.Stmt `query:"clear-scion-label-summary-key"`

	InsertScionDigestItem        *sqlx.Stmt `query:"insert-scion-digest-item"`
	GetScionDigestPendingStats   *sqlx.Stmt `query:"get-scion-digest-pending-stats"`
	ListScionDigestPendingItems  *sqlx.Stmt `query:"list-scion-digest-pending-items"`
	InsertScionDigestBatch       *sqlx.Stmt `query:"insert-scion-digest-batch"`
	InsertScionSummaryBatch      *sqlx.Stmt `query:"insert-scion-summary-batch"`
	AttachScionDigestItems       *sqlx.Stmt `query:"attach-scion-digest-items"`
	AttachScionDigestItemsAll    *sqlx.Stmt `query:"attach-scion-digest-items-all"`
	UpdateScionDigestBatchCount  *sqlx.Stmt `query:"update-scion-digest-batch-count"`
	GetScionDigestActiveBatch    *sqlx.Stmt `query:"get-scion-digest-active-batch"`
	GetScionDigestBatchByKey     *sqlx.Stmt `query:"get-scion-digest-batch-by-idempotency-key"`
	ClaimScionDigestBatch        *sqlx.Stmt `query:"claim-scion-digest-batch"`
	GetScionDigestBatchItems     *sqlx.Stmt `query:"get-scion-digest-batch-items"`
	GetScionDigestBatchMessage   *sqlx.Stmt `query:"get-scion-digest-batch-message"`
	GetMessageStatusByUUID       *sqlx.Stmt `query:"get-message-status-by-uuid"`
	LinkScionDigestMedia         *sqlx.Stmt `query:"link-scion-digest-media"`
	UpdateScionDigestBatchStatus *sqlx.Stmt `query:"update-scion-digest-batch-status"`
	UpdateScionDigestItemsStatus *sqlx.Stmt `query:"update-scion-digest-items-status"`
	UpdateScionDigestItemStatus  *sqlx.Stmt `query:"update-scion-digest-item-status"`
	CancelScionDigestPending     *sqlx.Stmt `query:"cancel-scion-digest-pending"`
	SkipScionDigestPendingItems  *sqlx.Stmt `query:"skip-scion-digest-pending-items"`

	InsertTriggerLog *sqlx.Stmt `query:"insert-trigger-log"`
	ListTriggerLogs  *sqlx.Stmt `query:"list-trigger-logs"`
	CountTriggerLogs *sqlx.Stmt `query:"count-trigger-logs"`

	InsertSLANotice *sqlx.Stmt `query:"insert-sla-notice"`
	DeleteSLANotice *sqlx.Stmt `query:"delete-sla-notice"`

	EnsureTag                    *sqlx.Stmt `query:"ensure-tag"`
	ListConversationsForOutbound *sqlx.Stmt `query:"list-conversations-for-outbound"`
	ListConversationsWithAttr    *sqlx.Stmt `query:"list-conversations-with-custom-attribute"`
	GetMaxOutgoingMessageID      *sqlx.Stmt `query:"get-max-outgoing-message-id"`
	GetMaxIncomingMessageID      *sqlx.Stmt `query:"get-max-incoming-message-id"`

	ListIntegrations                     *sqlx.Stmt `query:"list-integrations"`
	ListIntegrationSummaries             *sqlx.Stmt `query:"list-integrations-summary"`
	GetIntegration                       *sqlx.Stmt `query:"get-integration"`
	GetIntegrationProvider               *sqlx.Stmt `query:"get-integration-provider"`
	GetConversationRedactionIntegrations *sqlx.Stmt `query:"get-conversation-redaction-integrations"`
	InsertIntegration                    *sqlx.Stmt `query:"insert-integration"`
	UpdateIntegration                    *sqlx.Stmt `query:"update-integration"`
	DeleteIntegration                    *sqlx.Stmt `query:"delete-integration"`
	DeleteIntegrationMappings            *sqlx.Stmt `query:"delete-integration-mappings"`
	ToggleIntegration                    *sqlx.Stmt `query:"toggle-integration"`
}

type conversationAttr struct {
	UUID             string `db:"uuid"`
	CustomAttributes []byte `db:"custom_attributes"`
}

// getGitLabIssue returns one integration's mapping for a conversation, or nil
// when absent.
func (m *Manager) getGitLabIssue(integrationID int, conversationUUID, ruleID string) (*models.GitLabIssue, error) {
	var issue models.GitLabIssue
	if err := m.q.GetGitLabIssueByConversation.Get(&issue, conversationUUID, integrationID, ruleID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &issue, nil
}

// listGitLabIssuesByConversation returns every integration's mappings for a
// conversation.
func (m *Manager) listGitLabIssuesByConversation(conversationUUID string) ([]models.GitLabIssue, error) {
	issues := []models.GitLabIssue{}
	if err := m.q.ListGitLabIssuesByConversation.Select(&issues, conversationUUID); err != nil {
		return nil, err
	}
	return issues, nil
}

// listGitLabIssues returns every GitLab mapping.
func (m *Manager) listGitLabIssues() ([]models.GitLabIssue, error) {
	issues := []models.GitLabIssue{}
	if err := m.q.ListGitLabIssues.Select(&issues); err != nil {
		return nil, err
	}
	return issues, nil
}

// findGitLabIssue returns the mapping for a project issue, or nil when absent.
func (m *Manager) findGitLabIssue(project string, iid int) (*models.GitLabIssue, error) {
	var issue models.GitLabIssue
	if err := m.q.GetGitLabIssueByProjectIID.Get(&issue, project, iid); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &issue, nil
}

// insertGitLabIssue links an issue to a conversation. It returns nil when the
// write was fenced out: another attempt already linked the conversation or
// holds a live claim on it.
func (m *Manager) insertGitLabIssue(
	integrationID int,
	conversationUUID, ruleID, project string,
	iid int,
	url, state string,
	lastNoteID int64,
	claimToken string,
) (*models.GitLabIssue, error) {
	var issue models.GitLabIssue
	if err := m.q.InsertGitLabIssue.Get(
		&issue,
		integrationID,
		ruleID,
		conversationUUID,
		project,
		iid,
		url,
		state,
		lastNoteID,
		claimToken,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &issue, nil
}

// deleteGitLabIssue removes a stale issue mapping by id.
func (m *Manager) deleteGitLabIssue(id int64) error {
	_, err := m.q.DeleteGitLabIssue.Exec(id)
	return err
}

// updateGitLabCursor persists how far the issue notes were consumed.
func (m *Manager) updateGitLabCursor(id, lastNoteID int64, state string) error {
	_, err := m.q.UpdateGitLabIssueCursor.Exec(id, lastNoteID, state)
	return err
}

// updateGitLabMappedStatus records the last status derived from the issue.
func (m *Manager) updateGitLabMappedStatus(id int64, status string) error {
	_, err := m.q.UpdateGitLabMappedStatus.Exec(id, status)
	return err
}

// getGitHubIssue returns the GitHub mapping for a repo issue, or nil when absent.
// Issue numbers are unique within a repo, so the lookup is independent of rules.
func (m *Manager) getGitHubIssue(repo string, number int) (*models.GitHubIssue, error) {
	var issue models.GitHubIssue
	if err := m.q.GetGitHubIssue.Get(&issue, repo, number); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &issue, nil
}

// listGitHubIssues returns every GitHub mapping.
func (m *Manager) listGitHubIssues() ([]models.GitHubIssue, error) {
	issues := []models.GitHubIssue{}
	if err := m.q.ListGitHubIssues.Select(&issues); err != nil {
		return nil, err
	}
	return issues, nil
}

// listGitHubIssuesByConversation returns the GitHub mappings for a conversation.
func (m *Manager) listGitHubIssuesByConversation(uuid string) ([]models.GitHubIssue, error) {
	issues := []models.GitHubIssue{}
	if err := m.q.ListGitHubIssuesByConv.Select(&issues, uuid); err != nil {
		return nil, err
	}
	return issues, nil
}

// insertGitHubIssue records a mapping. An empty conversation UUID records a
// baselined issue that must never be imported. Existing rows are left untouched.
func (m *Manager) insertGitHubIssue(repo, ruleID string, number int, conversationUUID, url, state string, lastCommentID, lastOutgoingID int64) error {
	_, err := m.q.InsertGitHubIssue.Exec(
		repo,
		ruleID,
		number,
		null.NewString(conversationUUID, conversationUUID != ""),
		url,
		state,
		lastCommentID,
		lastOutgoingID,
	)
	return err
}

// claimGitHubIssue reserves a GitHub issue for import, returning nil when a
// mapping (baselined or imported) already exists or another worker holds a live
// claim. A claim taken over from a crashed import is returned like a fresh one;
// the caller always looks for a conversation created by the earlier attempt.
func (m *Manager) claimGitHubIssue(repo, ruleID string, number int, url, state string) (*models.GitHubIssue, error) {
	token, err := newClaimToken()
	if err != nil {
		return nil, err
	}

	var claimed models.GitHubIssue
	if err := m.q.ClaimGitHubIssue.Get(&claimed, repo, ruleID, number, url, state, token); err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}

		existing, err := m.getGitHubIssue(repo, number)
		if err != nil || existing == nil {
			return nil, err
		}
		if !claimRecoverable(existing.ConversationUUID, existing.ClaimToken, existing.ClaimedAt, time.Now(), importClaimLease) {
			return nil, nil
		}

		if err := m.q.TakeGitHubClaim.Get(&claimed, repo, ruleID, number, url, state, token, existing.ClaimToken); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, nil
			}
			return nil, err
		}
		return &claimed, nil
	}
	return &claimed, nil
}

// findGitHubConversation returns the conversation carrying the github_issue
// attribute, or "" when there is none. It recovers a conversation created by an
// import that crashed before linking its mapping.
func (m *Manager) findGitHubConversation(issueURL string) (string, error) {
	var uuid string
	if err := m.q.GetConversationByGHIssue.Get(&uuid, issueURL); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		return "", err
	}
	return uuid, nil
}

// acquireGitLabClaim reserves a conversation for GitLab issue creation. owned
// is false when the conversation already has an issue or another worker holds a
// live claim. recovered reports that a crashed import's claim was taken over,
// in which case the issue may already exist and must be looked up first.
func (m *Manager) acquireGitLabClaim(integrationID int, conversationUUID, ruleID, project string) (claim *models.GitLabIssue, owned, recovered bool, err error) {
	existing, err := m.getGitLabIssue(integrationID, conversationUUID, ruleID)
	if err != nil {
		return nil, false, false, err
	}
	if existing != nil {
		return m.recoverGitLabClaim(existing, project)
	}

	token, err := newClaimToken()
	if err != nil {
		return nil, false, false, err
	}

	var inserted models.GitLabIssue
	if err := m.q.ClaimGitLabIssue.Get(&inserted, integrationID, ruleID, conversationUUID, project, token); err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, false, false, err
		}
		// Lost the insert race; re-read and try to take over a stale claim.
		existing, err = m.getGitLabIssue(integrationID, conversationUUID, ruleID)
		if err != nil || existing == nil {
			return nil, false, false, err
		}
		return m.recoverGitLabClaim(existing, project)
	}
	return &inserted, true, false, nil
}

// recoverGitLabClaim takes over a stale, pending claim under the project being
// synced now. A pending GitLab row keeps its conversation UUID (the column is
// NOT NULL), so "not linked" is issue_iid == 0 here instead of an empty UUID as
// on GitHub.
func (m *Manager) recoverGitLabClaim(existing *models.GitLabIssue, project string) (*models.GitLabIssue, bool, bool, error) {
	if existing.IssueIID > 0 {
		return nil, false, false, nil
	}
	if !claimLeaseExpired(existing.ClaimToken, existing.ClaimedAt, time.Now(), importClaimLease) {
		return nil, false, false, nil
	}

	token, err := newClaimToken()
	if err != nil {
		return nil, false, false, err
	}

	var claim models.GitLabIssue
	if err := m.q.TakeGitLabClaim.Get(&claim, existing.IntegrationID, existing.ConversationUUID, existing.RuleID, token, existing.ClaimToken, project); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, false, false, nil
		}
		return nil, false, false, err
	}
	return &claim, true, true, nil
}

// releaseGitLabClaim drops this attempt's pending claim, leaving the
// conversation free for the next pass. The token makes sure a claim taken over
// by another worker is not deleted.
func (m *Manager) releaseGitLabClaim(integrationID int, conversationUUID, ruleID, token string) {
	if token == "" {
		return
	}
	if _, err := m.q.DeleteGitLabClaim.Exec(integrationID, conversationUUID, ruleID, token); err != nil {
		m.lo.Error("error releasing GitLab issue claim", "conversation_uuid", conversationUUID, "error", err)
	}
}

// getScionIssue returns one integration's mapping for a conversation, or nil
// when absent.
func (m *Manager) getScionIssue(integrationID int, conversationUUID, ruleID string) (*models.ScionIssue, error) {
	var issue models.ScionIssue
	if err := m.q.GetScionIssueByConversation.Get(&issue, conversationUUID, integrationID, ruleID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &issue, nil
}

// listScionIssuesByConversation returns every integration's Scion mappings for
// a conversation.
func (m *Manager) listScionIssuesByConversation(conversationUUID string) ([]models.ScionIssue, error) {
	issues := []models.ScionIssue{}
	if err := m.q.ListScionIssuesByConversation.Select(&issues, conversationUUID); err != nil {
		return nil, err
	}
	return issues, nil
}

// listScionIssues returns every Scion mapping.
func (m *Manager) listScionIssues() ([]models.ScionIssue, error) {
	issues := []models.ScionIssue{}
	if err := m.q.ListScionIssues.Select(&issues); err != nil {
		return nil, err
	}
	return issues, nil
}

// findScionIssue returns the mapping for a repository issue, or nil when absent.
func (m *Manager) findScionIssue(repo string, number int) (*models.ScionIssue, error) {
	var issue models.ScionIssue
	if err := m.q.GetScionIssueByRepoNumber.Get(&issue, repo, number); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &issue, nil
}

// insertScionIssue links an issue to a conversation. It returns nil when the
// write was fenced out by a live claim.
func (m *Manager) insertScionIssue(
	integrationID int,
	conversationUUID, ruleID, repo string,
	number int,
	url, state string,
	lastCommentID int64,
	lastOutgoingID int64,
	lastIncomingID int64,
	claimToken string,
) (*models.ScionIssue, error) {
	var issue models.ScionIssue
	if err := m.q.InsertScionIssue.Get(
		&issue,
		integrationID,
		ruleID,
		conversationUUID,
		repo,
		number,
		url,
		state,
		lastCommentID,
		lastOutgoingID,
		lastIncomingID,
		claimToken,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &issue, nil
}

// deleteScionIssue removes a stale issue mapping by id.
func (m *Manager) deleteScionIssue(id int64) error {
	_, err := m.q.DeleteScionIssue.Exec(id)
	return err
}

// All cursors must advance together without one pass replaying the other
// direction's history.
func (m *Manager) updateScionCursor(id, lastCommentID, lastOutgoingID, lastIncomingID int64, state string) error {
	_, err := m.q.UpdateScionIssueCursor.Exec(id, lastCommentID, lastOutgoingID, lastIncomingID, state)
	return err
}

// updateScionMappedStatus records the last status derived from the issue.
func (m *Manager) updateScionMappedStatus(id int64, status string) error {
	_, err := m.q.UpdateScionMappedStatus.Exec(id, status)
	return err
}

// acquireScionClaim reserves a conversation for Scion issue creation. owned is
// false when the conversation already has an issue or another worker holds a
// live claim. recovered reports that a crashed import's claim was taken over.
func (m *Manager) acquireScionClaim(integrationID int, conversationUUID, ruleID, repo string) (claim *models.ScionIssue, owned, recovered bool, err error) {
	existing, err := m.getScionIssue(integrationID, conversationUUID, ruleID)
	if err != nil {
		return nil, false, false, err
	}
	if existing != nil {
		return m.recoverScionClaim(existing, repo)
	}

	token, err := newClaimToken()
	if err != nil {
		return nil, false, false, err
	}

	var inserted models.ScionIssue
	if err := m.q.ClaimScionIssue.Get(&inserted, integrationID, ruleID, conversationUUID, repo, token); err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, false, false, err
		}
		existing, err = m.getScionIssue(integrationID, conversationUUID, ruleID)
		if err != nil || existing == nil {
			return nil, false, false, err
		}
		return m.recoverScionClaim(existing, repo)
	}
	return &inserted, true, false, nil
}

// recoverScionClaim takes over a stale pending claim under the repository
// configured now, so a replaced repository cannot pin a claim forever.
func (m *Manager) recoverScionClaim(existing *models.ScionIssue, repo string) (*models.ScionIssue, bool, bool, error) {
	if existing.IssueNumber > 0 {
		return nil, false, false, nil
	}
	if !claimLeaseExpired(existing.ClaimToken, existing.ClaimedAt, time.Now(), importClaimLease) {
		return nil, false, false, nil
	}

	token, err := newClaimToken()
	if err != nil {
		return nil, false, false, err
	}

	var claim models.ScionIssue
	if err := m.q.TakeScionClaim.Get(&claim, existing.IntegrationID, existing.ConversationUUID, existing.RuleID, token, existing.ClaimToken, repo); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, false, false, nil
		}
		return nil, false, false, err
	}
	return &claim, true, true, nil
}

// releaseScionClaim drops this attempt's pending claim, leaving the conversation
// free for the next pass.
func (m *Manager) releaseScionClaim(integrationID int, conversationUUID, ruleID, token string) {
	if token == "" {
		return
	}
	if _, err := m.q.DeleteScionClaim.Exec(integrationID, conversationUUID, ruleID, token); err != nil {
		m.lo.Error("error releasing Scion issue claim", "conversation_uuid", conversationUUID, "error", err)
	}
}

// updateGitHubIssueState stores the latest issue state and URL.
func (m *Manager) updateGitHubIssueState(repo, ruleID string, number int, state, url string) error {
	_, err := m.q.UpdateGitHubIssueState.Exec(repo, ruleID, number, state, url)
	return err
}

// updateGitHubMappedStatus records the last status derived from the issue.
func (m *Manager) updateGitHubMappedStatus(repo, ruleID string, number int, status string) error {
	_, err := m.q.UpdateGitHubMappedStatus.Exec(repo, ruleID, number, status)
	return err
}

// updateGitHubCursors persists comment and outgoing message cursors.
func (m *Manager) updateGitHubCursors(repo, ruleID string, number int, lastCommentID, lastOutgoingID int64, state string) error {
	_, err := m.q.UpdateGitHubIssueCursors.Exec(repo, ruleID, number, lastCommentID, lastOutgoingID, state)
	return err
}

// updateGitHubIssueConversation links an issue to a conversation. It reports
// false when the write was fenced out because the claim token changed.
func (m *Manager) updateGitHubIssueConversation(repo, ruleID string, number int, uuid, claimToken string) (bool, error) {
	res, err := m.q.UpdateGitHubIssueConv.Exec(repo, ruleID, number, uuid, claimToken)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// refreshGitHubClaim renews a claim and reports whether this attempt still
// holds it.
func (m *Manager) refreshGitHubClaim(repo, ruleID string, number int, claimToken string) (bool, error) {
	var id int64
	if err := m.q.RefreshGitHubClaim.Get(&id, repo, ruleID, number, claimToken); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// deleteGitHubIssue removes a mapping this attempt still holds. It reports
// false when the token no longer matches, so a stale attempt never deletes
// another worker's mapping.
func (m *Manager) deleteGitHubIssue(repo, ruleID string, number int, claimToken string) (bool, error) {
	res, err := m.q.DeleteGitHubIssue.Exec(repo, ruleID, number, claimToken)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// releaseGitHubClaim drops this attempt's pending claim without touching the
// conversation, so the next pass retries the import immediately.
func (m *Manager) releaseGitHubClaim(repo, ruleID string, number int, claimToken string) {
	if claimToken == "" {
		return
	}
	if _, err := m.deleteGitHubIssue(repo, ruleID, number, claimToken); err != nil {
		m.lo.Error("error releasing GitHub issue claim", "repo", repo, "number", number, "error", err)
	}
}

// getGitHubRepo returns the baseline state of a repository, or nil when absent.
func (m *Manager) getGitHubRepo(repo string) (*models.GitHubRepo, error) {
	var r models.GitHubRepo
	if err := m.q.GetGitHubRepo.Get(&r, repo); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &r, nil
}

// markGitHubRepoBaselined records that a repository had its first-run baseline.
func (m *Manager) markGitHubRepoBaselined(repo string) error {
	_, err := m.q.UpsertGitHubRepoBaselined.Exec(repo)
	return err
}

// insertSLANotice records a notice for one tracker destination. It reports
// false when the same notice was already posted there.
func (m *Manager) insertSLANotice(conversationUUID, metric string, deadline time.Time, noticeType, target string) (bool, error) {
	res, err := m.q.InsertSLANotice.Exec(conversationUUID, metric, deadline, noticeType, target)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// deleteSLANotice removes a notice whose comment failed to post.
func (m *Manager) deleteSLANotice(conversationUUID, metric string, deadline time.Time, noticeType, target string) error {
	_, err := m.q.DeleteSLANotice.Exec(conversationUUID, metric, deadline, noticeType, target)
	return err
}

// ensureTags creates missing tags so conversations can be tagged with them.
func (m *Manager) ensureTags(names []string) error {
	for _, name := range names {
		if _, err := m.q.EnsureTag.Exec(name); err != nil {
			return err
		}
	}
	return nil
}

// listConversationsForOutbound returns conversation UUIDs matching every
// non-empty trigger dimension, paginated.
func (m *Manager) listConversationsForOutbound(trigger triggerConfig, page, pageSize int) ([]string, error) {
	uuids := []string{}
	if triggerEmpty(trigger) {
		return uuids, nil
	}
	if err := m.q.ListConversationsForOutbound.Select(
		&uuids,
		pq.Array(lowerStrings(trigger.Tags)),
		pq.Array(lowerStrings(trigger.Statuses)),
		pq.Array(lowerStrings(trigger.Priorities)),
		pageSize,
		(page-1)*pageSize,
	); err != nil {
		return nil, err
	}
	return uuids, nil
}

// listConversationsWithAttr returns conversations that have a custom attribute key.
func (m *Manager) listConversationsWithAttr(key string, page, pageSize int) ([]conversationAttr, error) {
	rows := []conversationAttr{}
	if err := m.q.ListConversationsWithAttr.Select(&rows, key, pageSize, (page-1)*pageSize); err != nil {
		return nil, err
	}
	return rows, nil
}

// maxOutgoingMessageID returns the highest public outgoing message ID of a conversation.
func (m *Manager) maxOutgoingMessageID(uuid string) (int64, error) {
	var id int64
	if err := m.q.GetMaxOutgoingMessageID.Get(&id, uuid); err != nil {
		return 0, err
	}
	return id, nil
}

// maxIncomingMessageID returns the highest public incoming message ID of a conversation.
func (m *Manager) maxIncomingMessageID(uuid string) (int64, error) {
	var id int64
	if err := m.q.GetMaxIncomingMessageID.Get(&id, uuid); err != nil {
		return 0, err
	}
	return id, nil
}

// maxPublicMessageIDs returns the highest public outgoing and incoming message
// IDs of a conversation.
func (m *Manager) maxPublicMessageIDs(uuid string) (int64, int64, error) {
	outgoingID, err := m.maxOutgoingMessageID(uuid)
	if err != nil {
		return 0, 0, err
	}
	incomingID, err := m.maxIncomingMessageID(uuid)
	if err != nil {
		return 0, 0, err
	}
	return outgoingID, incomingID, nil
}
