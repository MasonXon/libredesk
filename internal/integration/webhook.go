package integration

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ErrWebhookNotConfigured is returned when inbound webhooks are not enabled.
var ErrWebhookNotConfigured = errors.New("integration webhook is not configured")

// gitlabWebhookPayload is the subset of the GitLab webhook payload the sync uses.
type gitlabWebhookPayload struct {
	ObjectKind string `json:"object_kind"`
	Project    struct {
		PathWithNamespace string `json:"path_with_namespace"`
	} `json:"project"`
	User struct {
		Name     string `json:"name"`
		Username string `json:"username"`
	} `json:"user"`
	ObjectAttributes struct {
		ID     int64  `json:"id"`
		Action string `json:"action"`
		IID    int    `json:"iid"`
		Note   string `json:"note"`
		URL    string `json:"url"`
		WebURL string `json:"web_url"`
		Issue  struct {
			IID    int    `json:"iid"`
			Title  string `json:"title"`
			WebURL string `json:"web_url"`
		} `json:"issue"`
	} `json:"object_attributes"`
}

// githubWebhookPayload is the subset of the GitHub webhook payload the sync uses.
type githubWebhookPayload struct {
	Action     string `json:"action"`
	Repository struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
	Issue struct {
		Number      int    `json:"number"`
		Title       string `json:"title"`
		Body        string `json:"body"`
		HTMLURL     string `json:"html_url"`
		State       string `json:"state"`
		PullRequest *struct {
			URL string `json:"url"`
		} `json:"pull_request"`
		User struct {
			Login string `json:"login"`
			Email string `json:"email"`
		} `json:"user"`
	} `json:"issue"`
	Comment struct {
		ID      int64  `json:"id"`
		Body    string `json:"body"`
		HTMLURL string `json:"html_url"`
		User    struct {
			Login string `json:"login"`
		} `json:"user"`
	} `json:"comment"`
}

// VerifyGitLabToken checks the X-Gitlab-Token header against the configured secret.
func VerifyGitLabToken(token, secret string) bool {
	if secret == "" || token == "" {
		return false
	}
	return hmac.Equal([]byte(token), []byte(secret))
}

// VerifyGitHubSignature checks the X-Hub-Signature-256 header against the body.
func VerifyGitHubSignature(body []byte, signature, secret string) bool {
	if secret == "" || signature == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signature))
}

// HandleGitLabWebhook processes a GitLab webhook payload for one instance.
// Notes on tracked issues are imported into the conversation, closed issues
// close the ticket.
func (m *Manager) HandleGitLabWebhook(ctx context.Context, cfg Config, body []byte) error {
	if !cfg.GitLabEnabled {
		return ErrWebhookNotConfigured
	}

	var payload gitlabWebhookPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return fmt.Errorf("decoding GitLab webhook payload: %w", err)
	}
	if !slicesContains(cfg.GitLabProjects, payload.Project.PathWithNamespace) {
		return nil
	}

	switch payload.ObjectKind {
	case "note":
		unlock := m.locks.lock(gitlabIssueLockKey(payload.Project.PathWithNamespace, payload.ObjectAttributes.Issue.IID))
		defer unlock()
		return m.handleGitLabNoteEvent(ctx, cfg, payload)
	case "issue":
		unlock := m.locks.lock(gitlabIssueLockKey(payload.Project.PathWithNamespace, payload.ObjectAttributes.IID))
		defer unlock()
		return m.handleGitLabIssueEvent(ctx, cfg, payload)
	}
	return nil
}

// handleGitLabNoteEvent imports a new note on a tracked issue.
func (m *Manager) handleGitLabNoteEvent(ctx context.Context, cfg Config, payload gitlabWebhookPayload) error {
	if !cfg.GitLabSyncComments {
		return nil
	}
	iid := payload.ObjectAttributes.Issue.IID
	if iid == 0 {
		return nil
	}
	mapping, err := m.findGitLabIssue(payload.Project.PathWithNamespace, iid)
	if err != nil || mapping == nil {
		return err
	}
	if payload.ObjectAttributes.ID <= mapping.LastNoteID {
		return nil
	}

	text := strings.TrimSpace(payload.ObjectAttributes.Note)
	if text == "" || strings.Contains(text, autoMarker) {
		return m.updateGitLabCursor(mapping.ID, payload.ObjectAttributes.ID, mapping.IssueState)
	}

	if err := m.importGitLabNote(ctx, cfg, *mapping, payload.User.Name, text, gitLabNoteURL(payload)); err != nil {
		return err
	}
	return m.updateGitLabCursor(mapping.ID, payload.ObjectAttributes.ID, mapping.IssueState)
}

// handleGitLabIssueEvent mirrors an issue state change into the conversation.
func (m *Manager) handleGitLabIssueEvent(ctx context.Context, cfg Config, payload gitlabWebhookPayload) error {
	if payload.ObjectAttributes.Action != "close" {
		return nil
	}
	iid := payload.ObjectAttributes.IID
	if iid == 0 {
		return nil
	}
	mapping, err := m.findGitLabIssue(payload.Project.PathWithNamespace, iid)
	if err != nil || mapping == nil {
		return err
	}
	if mapping.IssueState == "closed" {
		return nil
	}

	url := payload.ObjectAttributes.WebURL
	if url == "" {
		url = payload.ObjectAttributes.Issue.WebURL
	}
	if err := m.notifyIssueClosed(cfg, *mapping, url); err != nil {
		return err
	}
	return m.updateGitLabCursor(mapping.ID, mapping.LastNoteID, "closed")
}

// gitLabNoteURL returns the note URL from the payload.
func gitLabNoteURL(payload gitlabWebhookPayload) string {
	if payload.ObjectAttributes.URL != "" {
		return payload.ObjectAttributes.URL
	}
	return payload.ObjectAttributes.WebURL
}

// HandleGitHubWebhook processes a GitHub webhook payload for one instance.
// New issues become tickets, comments are imported as private notes.
func (m *Manager) HandleGitHubWebhook(ctx context.Context, cfg Config, event string, body []byte) error {
	if !cfg.GitHubEnabled {
		return ErrWebhookNotConfigured
	}

	var payload githubWebhookPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return fmt.Errorf("decoding GitHub webhook payload: %w", err)
	}
	repo := payload.Repository.FullName
	if repo == "" {
		return nil
	}
	if !slicesContains(cfg.GitHubRepositories, repo) {
		return nil
	}

	switch event {
	case "issue_comment":
		unlock := m.locks.lock(githubIssueLockKey(repo, payload.Issue.Number))
		defer unlock()
		return m.handleGitHubCommentEvent(ctx, cfg, payload, repo)
	case "issues":
		unlock := m.locks.lock(githubIssueLockKey(repo, payload.Issue.Number))
		defer unlock()
		return m.handleGitHubIssueEvent(ctx, cfg, payload, repo)
	}
	return nil
}

// handleGitHubCommentEvent imports a new issue comment as a private note.
func (m *Manager) handleGitHubCommentEvent(ctx context.Context, cfg Config, payload githubWebhookPayload, repo string) error {
	// Comment import is opt-in, exactly as in the periodic pass. The cursor is
	// left alone so comments posted while it was disabled are imported once it
	// is enabled again.
	if !cfg.GitHubSyncComments {
		return nil
	}

	mapping, err := m.getGitHubIssue(repo, payload.Issue.Number)
	if err != nil || mapping == nil || mapping.ConversationUUID == "" {
		return err
	}
	if payload.Comment.ID <= mapping.LastCommentID {
		return nil
	}

	text := strings.TrimSpace(payload.Comment.Body)
	if text == "" || strings.Contains(text, autoMarker) {
		return m.updateGitHubCursors(repo, mapping.IssueNumber, payload.Comment.ID, mapping.LastOutgoingMessageID, mapping.IssueState)
	}

	if err := m.importGitHubComment(ctx, cfg, *mapping, payload.Comment.User.Login, text, payload.Comment.HTMLURL); err != nil {
		return err
	}
	return m.updateGitHubCursors(repo, mapping.IssueNumber, payload.Comment.ID, mapping.LastOutgoingMessageID, mapping.IssueState)
}

// handleGitHubIssueEvent imports a newly opened issue and mirrors closed ones.
func (m *Manager) handleGitHubIssueEvent(ctx context.Context, cfg Config, payload githubWebhookPayload, repo string) error {
	switch payload.Action {
	case "opened":
		if !cfg.GitHubInboundEnabled {
			return nil
		}
		if payload.Issue.PullRequest != nil {
			return nil
		}
		gh, err := newGitHubClient(cfg)
		if err != nil {
			return err
		}
		issue := githubIssue{
			Number:  payload.Issue.Number,
			Title:   payload.Issue.Title,
			Body:    payload.Issue.Body,
			HTMLURL: payload.Issue.HTMLURL,
			State:   payload.Issue.State,
			User: githubUser{
				Login: payload.Issue.User.Login,
				Email: payload.Issue.User.Email,
			},
		}
		m.createGitHubTicket(ctx, cfg, gh, repo, issue)
		return nil
	case "closed":
		mapping, err := m.getGitHubIssue(repo, payload.Issue.Number)
		if err != nil || mapping == nil || mapping.ConversationUUID == "" {
			return err
		}
		if mapping.IssueState == "closed" {
			return nil
		}
		actor, err := m.systemUser()
		if err != nil {
			return err
		}
		note := fmt.Sprintf("GitHub issue %s#%d 已关闭：%s", repo, payload.Issue.Number, payload.Issue.HTMLURL)
		if _, err := m.convo.SendPrivateNote(nil, actor.ID, mapping.ConversationUUID, note, nil); err != nil {
			return err
		}
		if cfg.CloseOnClose {
			m.closeConversation(cfg, mapping.ConversationUUID, actor)
		}
		return m.updateGitHubIssueState(repo, payload.Issue.Number, "closed", mapping.IssueURL)
	}
	return nil
}

// slicesContains reports whether the list contains the value.
func slicesContains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}
