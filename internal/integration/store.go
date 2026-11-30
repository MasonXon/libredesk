package integration

import (
	"database/sql"
	"errors"
	"time"

	"github.com/abhinavxd/libredesk/internal/integration/models"
	"github.com/jmoiron/sqlx"
	"github.com/volatiletech/null/v9"
)

// queries contains prepared SQL queries.
type queries struct {
	GetGitLabIssueByConversation *sqlx.Stmt `query:"get-gitlab-issue-by-conversation"`
	GetGitLabIssueByProjectIID   *sqlx.Stmt `query:"get-gitlab-issue-by-project-iid"`
	ListGitLabIssues             *sqlx.Stmt `query:"list-gitlab-issues"`
	InsertGitLabIssue            *sqlx.Stmt `query:"insert-gitlab-issue"`
	UpdateGitLabIssueCursor      *sqlx.Stmt `query:"update-gitlab-issue-cursor"`

	GetGitHubIssue            *sqlx.Stmt `query:"get-github-issue"`
	ListGitHubIssues          *sqlx.Stmt `query:"list-github-issues"`
	ListGitHubIssuesByConv    *sqlx.Stmt `query:"list-github-issues-by-conversation"`
	InsertGitHubIssue         *sqlx.Stmt `query:"insert-github-issue"`
	ClaimGitHubIssue          *sqlx.Stmt `query:"claim-github-issue"`
	UpdateGitHubIssueState    *sqlx.Stmt `query:"update-github-issue-state"`
	UpdateGitHubIssueCursors  *sqlx.Stmt `query:"update-github-issue-cursors"`
	UpdateGitHubIssueConv     *sqlx.Stmt `query:"update-github-issue-conversation"`
	DeleteGitHubIssue         *sqlx.Stmt `query:"delete-github-issue"`
	GetGitHubRepo             *sqlx.Stmt `query:"get-github-repo"`
	UpsertGitHubRepoBaselined *sqlx.Stmt `query:"upsert-github-repo-baselined"`

	InsertSLANotice *sqlx.Stmt `query:"insert-sla-notice"`
	DeleteSLANotice *sqlx.Stmt `query:"delete-sla-notice"`

	EnsureTag                 *sqlx.Stmt `query:"ensure-tag"`
	ListConversationsByTag    *sqlx.Stmt `query:"list-conversations-by-tag"`
	ListConversationsWithAttr *sqlx.Stmt `query:"list-conversations-with-custom-attribute"`
	GetMaxOutgoingMessageID   *sqlx.Stmt `query:"get-max-outgoing-message-id"`
}

type conversationAttr struct {
	UUID             string `db:"uuid"`
	CustomAttributes []byte `db:"custom_attributes"`
}

// getGitLabIssue returns the GitLab mapping for a conversation, or nil when absent.
func (m *Manager) getGitLabIssue(conversationUUID string) (*models.GitLabIssue, error) {
	var issue models.GitLabIssue
	if err := m.q.GetGitLabIssueByConversation.Get(&issue, conversationUUID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &issue, nil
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

// insertGitLabIssue records or updates the mapping for a conversation.
func (m *Manager) insertGitLabIssue(conversationUUID, project string, iid int, url, state string, lastNoteID int64) (*models.GitLabIssue, error) {
	var issue models.GitLabIssue
	if err := m.q.InsertGitLabIssue.Get(&issue, conversationUUID, project, iid, url, state, lastNoteID); err != nil {
		return nil, err
	}
	return &issue, nil
}

// updateGitLabCursor persists how far the issue notes were consumed.
func (m *Manager) updateGitLabCursor(id, lastNoteID int64, state string) error {
	_, err := m.q.UpdateGitLabIssueCursor.Exec(id, lastNoteID, state)
	return err
}

// getGitHubIssue returns the GitHub mapping for a repo issue, or nil when absent.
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
func (m *Manager) insertGitHubIssue(repo string, number int, conversationUUID, url, state string, lastCommentID, lastOutgoingID int64) error {
	_, err := m.q.InsertGitHubIssue.Exec(
		repo,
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
// mapping (baselined or imported) already exists.
func (m *Manager) claimGitHubIssue(repo string, number int, url, state string) (*models.GitHubIssue, error) {
	var issue models.GitHubIssue
	if err := m.q.ClaimGitHubIssue.Get(&issue, repo, number, url, state); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &issue, nil
}

// updateGitHubIssueState stores the latest issue state and URL.
func (m *Manager) updateGitHubIssueState(repo string, number int, state, url string) error {
	_, err := m.q.UpdateGitHubIssueState.Exec(repo, number, state, url)
	return err
}

// updateGitHubCursors persists comment and outgoing message cursors.
func (m *Manager) updateGitHubCursors(repo string, number int, lastCommentID, lastOutgoingID int64, state string) error {
	_, err := m.q.UpdateGitHubIssueCursors.Exec(repo, number, lastCommentID, lastOutgoingID, state)
	return err
}

// updateGitHubIssueConversation links an issue to a conversation.
func (m *Manager) updateGitHubIssueConversation(repo string, number int, uuid string) error {
	_, err := m.q.UpdateGitHubIssueConv.Exec(repo, number, uuid)
	return err
}

// deleteGitHubIssue removes a mapping.
func (m *Manager) deleteGitHubIssue(repo string, number int) error {
	_, err := m.q.DeleteGitHubIssue.Exec(repo, number)
	return err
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

// insertSLANotice records a notice. It reports false when the notice already exists.
func (m *Manager) insertSLANotice(conversationUUID, metric string, deadline time.Time, noticeType string) (bool, error) {
	res, err := m.q.InsertSLANotice.Exec(conversationUUID, metric, deadline, noticeType)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// deleteSLANotice removes a notice whose GitLab comment failed to post.
func (m *Manager) deleteSLANotice(conversationUUID, metric string, deadline time.Time, noticeType string) error {
	_, err := m.q.DeleteSLANotice.Exec(conversationUUID, metric, deadline, noticeType)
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

// listConversationsByTag returns conversation UUIDs carrying a tag, paginated.
func (m *Manager) listConversationsByTag(name string, page, pageSize int) ([]string, error) {
	uuids := []string{}
	if err := m.q.ListConversationsByTag.Select(&uuids, name, pageSize, (page-1)*pageSize); err != nil {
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
