package integration

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	mmodels "github.com/abhinavxd/libredesk/internal/media/models"
)

const (
	gitlabPageSize       = 100
	gitlabUploadMaxBytes = 10 << 20
	// gitlabMaxIssuePages bounds issue listing; hitting it is logged by the
	// caller so a very busy project does not truncate silently.
	gitlabMaxIssuePages = 50
)

type gitlabUploadDownload struct {
	fileName    string
	contentType string
	data        []byte
}

// gitlabIssue is the subset of the GitLab issue payload the sync uses.
type gitlabIssue struct {
	IID         int       `json:"iid"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	WebURL      string    `json:"web_url"`
	State       string    `json:"state"`
	CreatedAt   time.Time `json:"created_at"`
	Labels      []string  `json:"labels"`
	Author      struct {
		Username string `json:"username"`
		Name     string `json:"name"`
	} `json:"author"`
}

// gitlabConversationMarker is written into the issue description at creation.
// It is the durable key an interrupted import uses to find the issue it created
// before crashing; the title cannot serve that purpose because it can be edited.
func gitlabConversationMarker(brand, conversationUUID string) string {
	return conversationMarker(brand, conversationUUID)
}

// hasGitLabConversationMarker reports whether a description carries the marker
// of the given conversation.
func hasGitLabConversationMarker(description, conversationUUID, brand string) bool {
	return hasConversationMarker(description, conversationUUID, brand)
}

// gitlabNote is a single issue note.
type gitlabNote struct {
	ID     int64  `json:"id"`
	Body   string `json:"body"`
	System bool   `json:"system"`
	WebURL string `json:"web_url"`
	Author struct {
		Name string `json:"name"`
	} `json:"author"`
}

// gitlabUpload is the subset of the project upload payload the sync uses.
type gitlabUpload struct {
	Alt      string `json:"alt"`
	URL      string `json:"url"`
	FullPath string `json:"full_path"`
	Markdown string `json:"markdown"`
}

// gitlabClient talks to the GitLab REST API v4.
type gitlabClient struct {
	c       *jsonClient
	project string
	brand   string
}

// newGitLabClient returns a client scoped to one project of the instance.
func newGitLabClient(cfg Config, project string) *gitlabClient {
	return &gitlabClient{
		c: &jsonClient{
			client:  newHTTPClient(cfg.dialControl),
			baseURL: cfg.GitLabBaseURL,
			headers: map[string]string{"PRIVATE-TOKEN": cfg.GitLabToken},
		},
		project: project,
		brand:   cfg.BrandName,
	}
}

func (g *gitlabClient) issuesPath() string {
	return "/api/v4/projects/" + url.PathEscape(g.project) + "/issues"
}

// ping verifies the instance is reachable and the token can read the project.
// It is the connectivity check that runs before a sync pass.
func (g *gitlabClient) ping(ctx context.Context) error {
	_, err := g.c.do(ctx, "GET", "/api/v4/projects/"+url.PathEscape(g.project), nil, nil, nil)
	return err
}

// listIssues returns the project's opened issues, newest first.
func (g *gitlabClient) listIssues(ctx context.Context, project string) ([]gitlabIssue, error) {
	issues := []gitlabIssue{}
	path := "/api/v4/projects/" + url.PathEscape(project) + "/issues"
	for page := 1; page <= gitlabMaxIssuePages; page++ {
		q := url.Values{}
		q.Set("state", "opened")
		q.Set("scope", "all")
		q.Set("order_by", "created_at")
		q.Set("sort", "desc")
		q.Set("per_page", strconv.Itoa(gitlabPageSize))
		q.Set("page", strconv.Itoa(page))

		batch := []gitlabIssue{}
		if _, err := g.c.do(ctx, "GET", path, q, nil, &batch); err != nil {
			return nil, err
		}
		issues = append(issues, batch...)
		if len(batch) < gitlabPageSize {
			break
		}
	}
	return issues, nil
}

// uploadFile stores a file in the project and returns the Markdown snippet
// GitLab renders for it. Project uploads are permanent, unlike the signed
// LibreDesk media URL an image came from.
func (g *gitlabClient) uploadFile(ctx context.Context, filename, contentType string, content []byte) (gitlabUpload, error) {
	var upload gitlabUpload
	_, err := g.c.doMultipart(ctx,
		"/api/v4/projects/"+url.PathEscape(g.project)+"/uploads",
		"file", filename, contentType, content, &upload)
	return upload, err
}

// downloadUpload reads a project upload through the API, falling back to the
// project web path for GitLab versions that do not expose the API download.
func (g *gitlabClient) downloadUpload(ctx context.Context, project, rawPath string) (gitlabUploadDownload, error) {
	secret, fileName, err := gitLabUploadPath(rawPath)
	if err != nil {
		return gitlabUploadDownload{}, err
	}

	apiPath := "/api/v4/projects/" + url.PathEscape(project) + "/uploads/" +
		url.PathEscape(secret) + "/" + url.PathEscape(fileName)
	data, contentType, status, err := g.download(ctx, strings.TrimRight(g.c.baseURL, "/")+apiPath)
	if err != nil && status != http.StatusNotFound {
		return gitlabUploadDownload{}, err
	}
	if status == http.StatusNotFound {
		webPath := projectWebPath(project) + "/uploads/" + url.PathEscape(secret) + "/" + url.PathEscape(fileName)
		data, contentType, _, err = g.download(ctx, strings.TrimRight(g.c.baseURL, "/")+"/"+webPath)
		if err != nil {
			return gitlabUploadDownload{}, err
		}
	}
	return gitlabUploadDownload{fileName: fileName, contentType: contentType, data: data}, nil
}

func gitLabUploadPath(rawPath string) (string, string, error) {
	parsed, err := url.Parse(rawPath)
	if err != nil || parsed.Scheme != "" || parsed.Host != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", "", fmt.Errorf("invalid GitLab upload path %q", rawPath)
	}
	parts := strings.Split(strings.TrimPrefix(parsed.Path, "/"), "/")
	if len(parts) != 3 || parts[0] != "uploads" || parts[1] == "" || parts[2] == "" ||
		parts[1] == "." || parts[1] == ".." || parts[2] == "." || parts[2] == ".." ||
		path.Base(parts[2]) != parts[2] {
		return "", "", fmt.Errorf("invalid GitLab upload path %q", rawPath)
	}
	return parts[1], parts[2], nil
}

func projectWebPath(project string) string {
	parts := strings.Split(strings.Trim(project, "/"), "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}

func (g *gitlabClient) download(ctx context.Context, endpoint string) ([]byte, string, int, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, "", 0, err
	}
	for key, value := range g.c.headers {
		request.Header.Set(key, value)
	}
	response, err := g.c.client.Do(request)
	if err != nil {
		return nil, "", 0, err
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, "", response.StatusCode, &httpError{
			Method:     http.MethodGet,
			Path:       request.URL.Path,
			StatusCode: response.StatusCode,
		}
	}

	data, err := io.ReadAll(io.LimitReader(response.Body, gitlabUploadMaxBytes+1))
	if err != nil {
		return nil, "", response.StatusCode, err
	}
	if len(data) > gitlabUploadMaxBytes {
		return nil, "", response.StatusCode, errors.New("GitLab upload exceeds 10 MiB")
	}
	contentType := mmodels.NormalizeContentType(response.Header.Get("Content-Type"))
	if !isGitLabUploadImage(contentType) {
		return nil, "", response.StatusCode, fmt.Errorf("GitLab upload is not a supported image: %q", contentType)
	}
	return data, contentType, response.StatusCode, nil
}

func isGitLabUploadImage(contentType string) bool {
	contentType = mmodels.NormalizeContentType(contentType)
	return strings.HasPrefix(contentType, "image/") && contentType != "image/svg+xml"
}

// createIssue opens an issue and returns its IID, URL and state.
func (g *gitlabClient) createIssue(ctx context.Context, title, description string, labels []string) (gitlabIssue, error) {
	payload := map[string]any{
		"title":       title,
		"description": description,
	}
	if len(labels) > 0 {
		payload["labels"] = strings.Join(labels, ",")
	}

	var issue gitlabIssue
	_, err := g.c.do(ctx, "POST", g.issuesPath(), nil, payload, &issue)
	return issue, err
}

// getIssue fetches a single issue.
func (g *gitlabClient) getIssue(ctx context.Context, iid int) (gitlabIssue, error) {
	var issue gitlabIssue
	_, err := g.c.do(ctx, "GET", g.issuesPath()+"/"+strconv.Itoa(iid), nil, nil, &issue)
	return issue, err
}

// findIssueByTitle finds an issue with exactly the given title. It is used to
// recover an issue created by an interrupted import instead of creating a
// duplicate.
func (g *gitlabClient) findIssueByTitle(ctx context.Context, title string) (*gitlabIssue, error) {
	for page := 1; page <= 10; page++ {
		q := url.Values{}
		q.Set("search", title)
		q.Set("in", "title")
		q.Set("state", "all")
		q.Set("per_page", strconv.Itoa(gitlabPageSize))
		q.Set("page", strconv.Itoa(page))

		batch := []gitlabIssue{}
		if _, err := g.c.do(ctx, "GET", g.issuesPath(), q, nil, &batch); err != nil {
			return nil, err
		}
		for i := range batch {
			if batch[i].Title == title {
				return &batch[i], nil
			}
		}
		if len(batch) < gitlabPageSize {
			break
		}
	}
	return nil, nil
}

// findIssueByConversation finds the issue whose description carries the marker
// for a conversation. The marker is verified locally, so a loose full-text match
// never adopts an unrelated issue.
func (g *gitlabClient) findIssueByConversation(ctx context.Context, conversationUUID string) (*gitlabIssue, error) {
	for page := 1; page <= 10; page++ {
		q := url.Values{}
		q.Set("search", conversationUUID)
		q.Set("in", "description")
		q.Set("state", "all")
		q.Set("per_page", strconv.Itoa(gitlabPageSize))
		q.Set("page", strconv.Itoa(page))

		batch := []gitlabIssue{}
		if _, err := g.c.do(ctx, "GET", g.issuesPath(), q, nil, &batch); err != nil {
			return nil, err
		}
		for i := range batch {
			if hasGitLabConversationMarker(batch[i].Description, conversationUUID, g.brand) {
				return &batch[i], nil
			}
		}
		if len(batch) < gitlabPageSize {
			break
		}
	}
	return nil, nil
}

// listNotes returns all notes of an issue ordered by creation time.
func (g *gitlabClient) listNotes(ctx context.Context, iid int) ([]gitlabNote, error) {
	notes := []gitlabNote{}
	for page := 1; page <= 50; page++ {
		var batch []gitlabNote
		q := url.Values{}
		q.Set("per_page", strconv.Itoa(gitlabPageSize))
		q.Set("page", strconv.Itoa(page))
		q.Set("sort", "asc")
		q.Set("order_by", "created_at")
		if _, err := g.c.do(ctx, "GET", g.issuesPath()+"/"+strconv.Itoa(iid)+"/notes", q, nil, &batch); err != nil {
			return nil, err
		}
		notes = append(notes, batch...)
		if len(batch) < gitlabPageSize {
			break
		}
	}
	return notes, nil
}

// addIssueLabels adds labels to an issue without touching its existing ones.
func (g *gitlabClient) addIssueLabels(ctx context.Context, iid int, labels []string) error {
	if len(labels) == 0 {
		return nil
	}
	payload := map[string]any{"add_labels": strings.Join(labels, ",")}
	_, err := g.c.do(ctx, "PUT", g.issuesPath()+"/"+strconv.Itoa(iid), nil, payload, nil)
	return err
}

// createNote posts a comment on an issue.
func (g *gitlabClient) createNote(ctx context.Context, iid int, body string) error {
	_, err := g.c.do(ctx, "POST", g.issuesPath()+"/"+strconv.Itoa(iid)+"/notes", nil, map[string]string{"body": body}, nil)
	return err
}
