package integration

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/abhinavxd/libredesk/internal/integration/models"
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
	Issue struct {
		IID int `json:"iid"`
	} `json:"issue"`
	ObjectAttributes struct {
		ID          int64                `json:"id"`
		Action      string               `json:"action"`
		IID         int                  `json:"iid"`
		NoteableIID int                  `json:"noteable_iid"`
		State       string               `json:"state"`
		Labels      *gitlabWebhookLabels `json:"labels"`
		Note        string               `json:"note"`
		URL         string               `json:"url"`
		WebURL      string               `json:"web_url"`
		Issue       struct {
			IID    int    `json:"iid"`
			Title  string `json:"title"`
			WebURL string `json:"web_url"`
		} `json:"issue"`
	} `json:"object_attributes"`
}

// noteIID returns the issue a note event belongs to. GitLab sends it as
// noteable_iid, a top-level issue object, or an issue nested in
// object_attributes depending on the version and event source.
func (p gitlabWebhookPayload) noteIID() int {
	switch {
	case p.ObjectAttributes.NoteableIID != 0:
		return p.ObjectAttributes.NoteableIID
	case p.Issue.IID != 0:
		return p.Issue.IID
	default:
		return p.ObjectAttributes.Issue.IID
	}
}

// gitlabWebhookLabels accepts both plain label names and the label objects some
// GitLab versions send in issue events.
type gitlabWebhookLabels []string

func (l *gitlabWebhookLabels) UnmarshalJSON(data []byte) error {
	var names []string
	if err := json.Unmarshal(data, &names); err == nil {
		*l = names
		return nil
	}
	var objects []struct {
		Title string `json:"title"`
		Name  string `json:"name"`
	}
	if err := json.Unmarshal(data, &objects); err != nil {
		return err
	}
	names = make([]string, 0, len(objects))
	for _, object := range objects {
		if object.Title != "" {
			names = append(names, object.Title)
			continue
		}
		names = append(names, object.Name)
	}
	*l = names
	return nil
}

// githubWebhookPayload is the subset of the GitHub webhook payload the sync uses.
type githubWebhookPayload struct {
	Action     string `json:"action"`
	Repository struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
	Issue struct {
		Number      int           `json:"number"`
		Title       string        `json:"title"`
		Body        string        `json:"body"`
		HTMLURL     string        `json:"html_url"`
		State       string        `json:"state"`
		Labels      []githubLabel `json:"labels"`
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
	return verifySHA256Signature(body, signature, secret)
}

// VerifyScionSignature checks the X-Scion-Signature-256 header against the body.
// Scion signs with HMAC-SHA256 in GitHub's "sha256=<hex>" format. Scion gives
// every repository subscription its own signing secret, so a multi-repository
// integration accepts any of the secrets listed in the field, separated by
// commas or whitespace.
func VerifyScionSignature(body []byte, signature, secrets string) bool {
	for _, secret := range strings.FieldsFunc(secrets, func(r rune) bool {
		return r == ',' || unicode.IsSpace(r)
	}) {
		if verifySHA256Signature(body, signature, secret) {
			return true
		}
	}
	return false
}

// verifySHA256Signature verifies a "sha256=<hex>" HMAC of the raw body.
func verifySHA256Signature(body []byte, signature, secret string) bool {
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
		unlock := m.locks.lock(gitlabIssueLockKey(payload.Project.PathWithNamespace, payload.noteIID()))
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
	iid := payload.noteIID()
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

// handleGitLabIssueEvent turns a newly opened issue into a ticket and mirrors
// state changes of tracked issues into the conversation.
func (m *Manager) handleGitLabIssueEvent(ctx context.Context, cfg Config, payload gitlabWebhookPayload) error {
	switch payload.ObjectAttributes.Action {
	case "open":
		return m.importGitLabIssueFromWebhook(ctx, cfg, payload)
	case "update", "reopen":
		return m.updateGitLabIssueStatusFromWebhook(ctx, cfg, payload)
	case "close":
		return m.closeGitLabIssueFromWebhook(ctx, cfg, payload)
	}
	return nil
}

// updateGitLabIssueStatusFromWebhook applies the state mapping of an updated or
// reopened issue. It never creates a ticket.
func (m *Manager) updateGitLabIssueStatusFromWebhook(ctx context.Context, cfg Config, payload gitlabWebhookPayload) error {
	iid := payload.ObjectAttributes.IID
	if iid == 0 {
		return nil
	}
	mapping, err := m.findGitLabIssue(payload.Project.PathWithNamespace, iid)
	if err != nil || mapping == nil {
		return err
	}
	state, labels, err := m.gitlabIssueStateFromWebhook(ctx, cfg, payload)
	if err != nil {
		return err
	}
	if _, err := m.applyGitLabStatusMapping(cfg, *mapping, state, labels); err != nil {
		return err
	}
	return m.updateGitLabCursor(mapping.ID, mapping.LastNoteID, state)
}

// gitlabIssueStateFromWebhook reads the state and labels from the payload and
// only falls back to the API when the event omits them.
func (m *Manager) gitlabIssueStateFromWebhook(ctx context.Context, cfg Config, payload gitlabWebhookPayload) (string, []string, error) {
	if payload.ObjectAttributes.State != "" && payload.ObjectAttributes.Labels != nil {
		return payload.ObjectAttributes.State, []string(*payload.ObjectAttributes.Labels), nil
	}
	issue, err := newGitLabClient(cfg, payload.Project.PathWithNamespace).getIssue(ctx, payload.ObjectAttributes.IID)
	if err != nil {
		return "", nil, err
	}
	return issue.State, issue.Labels, nil
}

// importGitLabIssueFromWebhook creates a ticket for a newly opened issue. The
// payload does not reliably carry the author, the description or the labels,
// so the issue is fetched from the API and imported like a polled one.
func (m *Manager) importGitLabIssueFromWebhook(ctx context.Context, cfg Config, payload gitlabWebhookPayload) error {
	if !cfg.GitLabInboundEnabled {
		return nil
	}
	iid := payload.ObjectAttributes.IID
	if iid == 0 {
		return nil
	}
	project := payload.Project.PathWithNamespace
	gl := newGitLabClient(cfg, project)
	issue, err := gl.getIssue(ctx, iid)
	if err != nil {
		m.lo.Error("error fetching the GitLab issue of a webhook event", "project", project, "issue_iid", iid, "error", err)
		return err
	}
	m.importGitLabIssue(ctx, cfg, gl, project, issue)
	return nil
}

// closeGitLabIssueFromWebhook records that the issue was closed and closes the
// conversation when the instance asks for it.
func (m *Manager) closeGitLabIssueFromWebhook(ctx context.Context, cfg Config, payload gitlabWebhookPayload) error {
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

	state, labels, err := m.gitlabIssueStateFromWebhook(ctx, cfg, payload)
	if err != nil {
		return err
	}
	closedByRule, err := m.applyGitLabStatusMapping(cfg, *mapping, state, labels)
	if err != nil {
		return err
	}
	applied := closedByRule && mapping.MappedStatus != ""

	url := payload.ObjectAttributes.WebURL
	if url == "" {
		url = payload.ObjectAttributes.Issue.WebURL
	}
	if err := m.notifyIssueClosed(cfg, *mapping, url, !applied); err != nil {
		return err
	}
	if !applied && !closedByRule && cfg.CloseOnClose {
		if err := m.updateGitLabMappedStatus(mapping.ID, cfg.ClosedStatus); err != nil {
			return err
		}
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
		return m.updateGitHubCursors(repo, mapping.RuleID, mapping.IssueNumber, payload.Comment.ID, mapping.LastOutgoingMessageID, mapping.IssueState)
	}

	if err := m.importGitHubComment(ctx, cfg, *mapping, payload.Comment.User.Login, text, payload.Comment.HTMLURL); err != nil {
		return err
	}
	return m.updateGitHubCursors(repo, mapping.RuleID, mapping.IssueNumber, payload.Comment.ID, mapping.LastOutgoingMessageID, mapping.IssueState)
}

// handleGitHubIssueEvent imports a newly opened issue and mirrors state changes.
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
			Labels:  payload.Issue.Labels,
			User: githubUser{
				Login: payload.Issue.User.Login,
				Email: payload.Issue.User.Email,
			},
		}
		m.createGitHubTicket(ctx, cfg, gh, repo, issue)
		return nil
	case "reopened", "labeled", "unlabeled":
		mapping, err := m.getGitHubIssue(repo, payload.Issue.Number)
		if err != nil || mapping == nil || mapping.ConversationUUID == "" {
			return err
		}
		if _, err := m.applyGitHubStatusMapping(cfg, *mapping, payload.Issue.State, githubLabelNames(payload.Issue.Labels)); err != nil {
			return err
		}
		if mapping.IssueState != payload.Issue.State {
			return m.updateGitHubIssueState(repo, mapping.RuleID, payload.Issue.Number, payload.Issue.State, payload.Issue.HTMLURL)
		}
		return nil
	case "closed":
		mapping, err := m.getGitHubIssue(repo, payload.Issue.Number)
		if err != nil || mapping == nil || mapping.ConversationUUID == "" {
			return err
		}
		if mapping.IssueState == "closed" {
			return nil
		}
		closedByRule, err := m.applyGitHubStatusMapping(cfg, *mapping, payload.Issue.State, githubLabelNames(payload.Issue.Labels))
		if err != nil {
			return err
		}
		applied := closedByRule && mapping.MappedStatus != ""
		actor, err := m.systemUser()
		if err != nil {
			return err
		}
		note := fmt.Sprintf("GitHub issue %s#%d 已关闭：%s", repo, payload.Issue.Number, payload.Issue.HTMLURL)
		if _, err := m.convo.SendPrivateNote(nil, actor.ID, mapping.ConversationUUID, note, nil); err != nil {
			return err
		}
		if cfg.CloseOnClose && !applied {
			if err := m.closeConversation(cfg, mapping.ConversationUUID, actor); err != nil {
				return err
			}
			if !closedByRule {
				if err := m.updateGitHubMappedStatus(repo, mapping.RuleID, payload.Issue.Number, cfg.ClosedStatus); err != nil {
					return err
				}
			}
		}
		return m.updateGitHubIssueState(repo, mapping.RuleID, payload.Issue.Number, "closed", mapping.IssueURL)
	}
	return nil
}

// scionWebhookPayload is the scion.hub.event/v1 collaboration event a repository
// webhook delivers. Only issue events are used; the rest are ignored.
type scionWebhookPayload struct {
	Schema      string      `json:"schema"`
	ID          string      `json:"id"`
	Type        string      `json:"type"`
	Repo        string      `json:"repo"`
	Actor       string      `json:"actor"`
	SubjectKind string      `json:"subject_kind"`
	Number      scionInt    `json:"number"`
	Title       string      `json:"title"`
	Body        string      `json:"body"`
	Labels      scionLabels `json:"labels"`
	URL         string      `json:"url"`
}

// HandleScionWebhook handles a Hub collaboration webhook. The event is used as
// a trigger only: the issue and its comments are read from the API, so the
// webhook path and the polling pass share one source of truth and the comment
// cursor stays correct. Delivery is at least once, so every action here is
// idempotent.
func (m *Manager) HandleScionWebhook(ctx context.Context, cfg Config, body []byte) (err error) {
	started := time.Now()
	log := models.TriggerLog{
		IntegrationID: cfg.ID,
		Source:        triggerSourceWebhook,
		Status:        triggerStatusSuccess,
	}
	defer func() {
		if err != nil {
			log.Status = triggerStatusFailed
			log.Message = err.Error()
			if errors.Is(err, ErrWebhookNotConfigured) {
				log.HTTPStatus = http.StatusForbidden
				log.HTTPStatusScope = triggerHTTPStatusResponse
			} else {
				log.HTTPStatus = httpStatus(err)
				if log.HTTPStatus > 0 {
					log.HTTPStatusScope = triggerHTTPStatusUpstream
				}
			}
		}
		log.DurationMs = int(time.Since(started).Milliseconds())
		m.recordTriggerLog(log)
	}()

	if !cfg.ScionEnabled {
		return ErrWebhookNotConfigured
	}

	var payload scionWebhookPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return fmt.Errorf("decoding Scion webhook payload: %w", err)
	}
	log.Event = payload.Type
	log.EventID = payload.ID
	log.Repo = normalizeScionScope(payload.Repo)
	log.IssueNumber = clampIssueNumber(int64(payload.Number))

	if payload.Schema != "" && payload.Schema != "scion.hub.event/v1" {
		log.Status = triggerStatusIgnored
		log.Message = "unsupported event schema"
		return nil
	}
	if payload.SubjectKind != "" && payload.SubjectKind != "issue" {
		log.Status = triggerStatusIgnored
		log.Message = "unsupported subject kind"
		return nil
	}
	repo := scionWebhookRepo(cfg, payload.Repo)
	number := clampIssueNumber(int64(payload.Number))
	if repo == "" {
		log.Status = triggerStatusIgnored
		log.Message = "repository is not configured for this integration"
		return nil
	}
	if number <= 0 {
		log.Status = triggerStatusIgnored
		log.Message = "event has no issue number"
		return nil
	}
	log.Repo = repo

	sc, err := newScionClient(cfg, repo)
	if err != nil {
		return err
	}

	unlock := m.locks.lock(gitlabIssueLockKey(repo, number))
	defer unlock()

	switch payload.Type {
	case "issue.created":
		if !cfg.ScionInboundEnabled {
			log.Status = triggerStatusIgnored
			log.Message = "inbound sync is disabled"
			return nil
		}
		issue, err := sc.getIssue(ctx, number)
		if err != nil {
			return err
		}
		handled, err := m.importScionIssue(ctx, cfg, sc, repo, issue)
		if err != nil {
			return err
		}
		if !handled {
			log.Status = triggerStatusIgnored
			log.Message = "issue does not match the inbound filters"
		}
		return nil
	case "issue.updated", "issue.commented", "issue.closed", "issue.reopened":
		mapping, err := m.findScionIssue(repo, number)
		if err != nil {
			return err
		}
		if mapping == nil || mapping.IssueNumber == 0 {
			// An update may have made an issue eligible for import (its labels,
			// for example). Import applies the same filters as the polling pass.
			if payload.Type == "issue.updated" && cfg.ScionInboundEnabled {
				issue, err := sc.getIssue(ctx, number)
				if err != nil {
					return err
				}
				handled, err := m.importScionIssue(ctx, cfg, sc, repo, issue)
				if err != nil {
					return err
				}
				if !handled {
					log.Status = triggerStatusIgnored
					log.Message = "issue does not match the inbound filters"
				}
				return nil
			}
			log.Status = triggerStatusIgnored
			log.Message = "issue is not tracked by this integration"
			return nil
		}
		handled, err := m.syncScionIssue(ctx, cfg, sc, *mapping)
		if err != nil {
			return err
		}
		if !handled {
			log.Status = triggerStatusIgnored
			log.Message = "issue conversation is unavailable"
		}
		return nil
	}

	log.Status = triggerStatusIgnored
	log.Message = "unsupported event type"
	return nil
}

// scionWebhookRepo maps the event's scope to the configured path. Organization
// issues arrive as org:{org}; integrations store the web path orgs/{org}.
func scionWebhookRepo(cfg Config, payloadRepo string) string {
	repo := normalizeScionScope(payloadRepo)
	if repo == "" || !slicesContains(cfg.ScionRepositories, repo) {
		return ""
	}
	return repo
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
