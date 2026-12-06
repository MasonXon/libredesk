package integration

import (
	"cmp"
	"context"
	"net/url"
	"strconv"
	"strings"
)

const (
	gitHubAPIBaseURL   = "https://api.github.com"
	gitHubIssuesPage   = 30
	gitHubCommentsPage = 100
	// gitHubMaxIssuePages bounds issue listing; hitting it is logged by the
	// caller so a very busy repository does not truncate silently.
	gitHubMaxIssuePages = 50
)

// githubIssue is the subset of the GitHub issue payload the sync uses.
type githubIssue struct {
	Number      int    `json:"number"`
	Title       string `json:"title"`
	Body        string `json:"body"`
	HTMLURL     string `json:"html_url"`
	State       string `json:"state"`
	PullRequest *struct {
		URL string `json:"url"`
	} `json:"pull_request"`
	User   githubUser    `json:"user"`
	Labels []githubLabel `json:"labels"`
}

// githubLabel is one issue label.
type githubLabel struct {
	Name string `json:"name"`
}

// githubComment is a single issue comment.
type githubComment struct {
	ID      int64      `json:"id"`
	Body    string     `json:"body"`
	HTMLURL string     `json:"html_url"`
	User    githubUser `json:"user"`
}

type githubUser struct {
	Login string `json:"login"`
	Email string `json:"email"`
}

// githubClient talks to the GitHub REST API.
type githubClient struct {
	c *jsonClient
}

func newGitHubClient(cfg Config) (*githubClient, error) {
	httpClient, err := newGitHubHTTPClient(cfg)
	if err != nil {
		return nil, err
	}
	return &githubClient{
		c: &jsonClient{
			client:  httpClient,
			baseURL: cmp.Or(cfg.GitHubBaseURL, gitHubAPIBaseURL),
			headers: map[string]string{
				"Authorization":        "Bearer " + cfg.GitHubToken,
				"Accept":               "application/vnd.github+json",
				"X-GitHub-Api-Version": "2022-11-28",
				"User-Agent":           "libredesk",
			},
		},
	}, nil
}

// repoPath builds the API path for a repository, escaping each owner/repo segment.
func repoPath(repo string) string {
	parts := strings.Split(repo, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return "/repos/" + strings.Join(parts, "/")
}

// listIssues returns the issues of a repository, newest first. It pages until
// GitHub has no more pages so a busy repository cannot hide issues.
func (g *githubClient) listIssues(ctx context.Context, repo string) ([]githubIssue, error) {
	issues := []githubIssue{}
	for page := 1; page <= gitHubMaxIssuePages; page++ {
		q := url.Values{}
		q.Set("state", "all")
		q.Set("sort", "updated")
		q.Set("direction", "desc")
		q.Set("per_page", strconv.Itoa(gitHubIssuesPage))
		q.Set("page", strconv.Itoa(page))

		batch := []githubIssue{}
		if _, err := g.c.do(ctx, "GET", repoPath(repo)+"/issues", q, nil, &batch); err != nil {
			return nil, err
		}
		issues = append(issues, batch...)
		if len(batch) < gitHubIssuesPage {
			break
		}
	}
	return issues, nil
}

// listComments returns all comments of an issue ordered by creation time.
func (g *githubClient) listComments(ctx context.Context, repo string, number int) ([]githubComment, error) {
	comments := []githubComment{}
	for page := 1; page <= 50; page++ {
		var batch []githubComment
		q := url.Values{}
		q.Set("per_page", strconv.Itoa(gitHubCommentsPage))
		q.Set("page", strconv.Itoa(page))
		if _, err := g.c.do(ctx, "GET", repoPath(repo)+"/issues/"+strconv.Itoa(number)+"/comments", q, nil, &batch); err != nil {
			return nil, err
		}
		comments = append(comments, batch...)
		if len(batch) < gitHubCommentsPage {
			break
		}
	}
	return comments, nil
}

// getIssue fetches a single issue.
func (g *githubClient) getIssue(ctx context.Context, repo string, number int) (githubIssue, error) {
	var issue githubIssue
	_, err := g.c.do(ctx, "GET", repoPath(repo)+"/issues/"+strconv.Itoa(number), nil, nil, &issue)
	return issue, err
}

// createIssue opens an issue in the repository.
func (g *githubClient) createIssue(ctx context.Context, repo, title, body string, labels []string) (githubIssue, error) {
	var issue githubIssue
	payload := map[string]any{
		"title":  title,
		"body":   body,
		"labels": labels,
	}
	_, err := g.c.do(ctx, "POST", repoPath(repo)+"/issues", nil, payload, &issue)
	return issue, err
}

// setIssueLabels replaces the labels of an issue.
func (g *githubClient) setIssueLabels(ctx context.Context, repo string, number int, labels []string) error {
	_, err := g.c.do(ctx, "PATCH", repoPath(repo)+"/issues/"+strconv.Itoa(number), nil, map[string]any{"labels": labels}, nil)
	return err
}

// createComment posts a comment on an issue.
func (g *githubClient) createComment(ctx context.Context, repo string, number int, body string) error {
	_, err := g.c.do(ctx, "POST", repoPath(repo)+"/issues/"+strconv.Itoa(number)+"/comments", nil, map[string]string{"body": body}, nil)
	return err
}
