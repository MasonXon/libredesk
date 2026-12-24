package integration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	scionPageSize = 200
	// scionMaxIssuePages bounds issue listing. Scion has no updated-since
	// filter, so every pass walks the open issues of the repository.
	scionMaxIssuePages = 50
	// scionMaxSearchPages bounds the recovery searches that run after an
	// interrupted issue creation.
	scionMaxSearchPages     = 10
	scionAttachmentPrefix   = "/hub/v1/attachments/"
	scionMaxAttachmentBytes = 10 << 20
)

// scionIssue is the subset of the Scion issue payload the sync uses. Scion
// returns milliseconds since the epoch instead of RFC 3339 timestamps.
type scionIssue struct {
	Number      int
	Title       string
	Body        string
	Author      string
	State       string
	Labels      []string
	CreatedAtMs int64
	UpdatedAtMs int64
	ClosedAtMs  int64
}

// scionIssueJSON is the wire shape of an issue. Every number is decoded through
// scionInt because proto3 JSON serialises 64-bit integers as strings.
type scionIssueJSON struct {
	Number      scionInt    `json:"number"`
	Title       string      `json:"title"`
	Body        string      `json:"body"`
	Author      scionAuthor `json:"author"`
	State       string      `json:"state"`
	Labels      scionLabels `json:"labels"`
	CreatedAtMs scionInt    `json:"createdAtMs"`
	UpdatedAtMs scionInt    `json:"updatedAtMs"`
	ClosedAtMs  scionInt    `json:"closedAtMs"`
}

// UnmarshalJSON decodes an issue, normalising enum names and integer strings.
func (i *scionIssue) UnmarshalJSON(b []byte) error {
	var raw scionIssueJSON
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	*i = scionIssue{
		Number:      int(raw.Number),
		Title:       raw.Title,
		Body:        raw.Body,
		Author:      string(raw.Author),
		State:       scionStateName(raw.State),
		Labels:      []string(raw.Labels),
		CreatedAtMs: int64(raw.CreatedAtMs),
		UpdatedAtMs: int64(raw.UpdatedAtMs),
		ClosedAtMs:  int64(raw.ClosedAtMs),
	}
	return nil
}

// created returns the issue creation time.
func (i scionIssue) created() time.Time {
	if i.CreatedAtMs <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(i.CreatedAtMs)
}

// scionComment is one issue comment.
type scionComment struct {
	ID          int64
	Body        string
	Author      string
	CreatedAtMs int64
	UpdatedAtMs int64
}

// scionCommentJSON is the wire shape of a comment.
type scionCommentJSON struct {
	ID          scionInt    `json:"id"`
	Body        string      `json:"body"`
	Author      scionAuthor `json:"author"`
	CreatedAtMs scionInt    `json:"createdAtMs"`
	UpdatedAtMs scionInt    `json:"updatedAtMs"`
}

// UnmarshalJSON decodes a comment, tolerating string-encoded integers.
func (c *scionComment) UnmarshalJSON(b []byte) error {
	var raw scionCommentJSON
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	*c = scionComment{
		ID:          int64(raw.ID),
		Body:        raw.Body,
		Author:      string(raw.Author),
		CreatedAtMs: int64(raw.CreatedAtMs),
		UpdatedAtMs: int64(raw.UpdatedAtMs),
	}
	return nil
}

// scionInt decodes proto3 JSON integers, which arrive as numbers for 32-bit
// fields and as strings for 64-bit ones.
type scionInt int64

// UnmarshalJSON accepts both 123 and "123".
func (n *scionInt) UnmarshalJSON(b []byte) error {
	raw := strings.Trim(strings.TrimSpace(string(b)), `"`)
	if raw == "" || raw == "null" {
		*n = 0
		return nil
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		f, floatErr := strconv.ParseFloat(raw, 64)
		if floatErr != nil {
			return fmt.Errorf("scion: invalid integer %q", raw)
		}
		v = int64(f)
	}
	*n = scionInt(v)
	return nil
}

// scionAuthor decodes an author that may be a plain name or an object.
type scionAuthor string

// UnmarshalJSON accepts "alice" and {"name": "alice"} (or login/username/email).
func (a *scionAuthor) UnmarshalJSON(b []byte) error {
	var name string
	if err := json.Unmarshal(b, &name); err == nil {
		*a = scionAuthor(name)
		return nil
	}
	var obj struct {
		Name     string `json:"name"`
		Login    string `json:"login"`
		Username string `json:"username"`
		Email    string `json:"email"`
	}
	if err := json.Unmarshal(b, &obj); err != nil {
		return err
	}
	switch {
	case obj.Name != "":
		*a = scionAuthor(obj.Name)
	case obj.Login != "":
		*a = scionAuthor(obj.Login)
	case obj.Username != "":
		*a = scionAuthor(obj.Username)
	default:
		*a = scionAuthor(obj.Email)
	}
	return nil
}

// scionLabels decodes labels that may be plain strings or objects.
type scionLabels []string

// UnmarshalJSON accepts ["bug"] and [{"name": "bug"}].
func (l *scionLabels) UnmarshalJSON(b []byte) error {
	var values []json.RawMessage
	if err := json.Unmarshal(b, &values); err != nil {
		return err
	}
	out := make([]string, 0, len(values))
	for _, raw := range values {
		var name string
		if err := json.Unmarshal(raw, &name); err == nil {
			out = append(out, name)
			continue
		}
		var obj struct {
			Name  string `json:"name"`
			Label string `json:"label"`
			Title string `json:"title"`
		}
		if err := json.Unmarshal(raw, &obj); err != nil {
			return err
		}
		switch {
		case obj.Name != "":
			out = append(out, obj.Name)
		case obj.Label != "":
			out = append(out, obj.Label)
		case obj.Title != "":
			out = append(out, obj.Title)
		}
	}
	*l = out
	return nil
}

// scionStateName maps proto3 enum names such as ISSUE_STATE_OPEN, and short
// values such as open, to the lowercase form the sync compares.
func scionStateName(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.LastIndex(s, "_"); i >= 0 {
		s = s[i+1:]
	}
	return strings.ToLower(s)
}

// scionIssueList is the envelope returned by GET /issues.
type scionIssueList struct {
	Issues        []scionIssue `json:"issues"`
	NextPageToken string       `json:"nextPageToken"`
	TotalCount    scionInt     `json:"totalCount"`
}

// scionIssueEnvelope is the envelope returned by issue create, get and update.
type scionIssueEnvelope struct {
	Issue scionIssue `json:"issue"`
}

// scionCommentList is the envelope returned by GET /issues/{n}/comments.
type scionCommentList struct {
	Comments []scionComment `json:"comments"`
}

// scionCommentEnvelope is the envelope returned by comment create.
type scionCommentEnvelope struct {
	Comment scionComment `json:"comment"`
}

// scionConversationMarker is written into the issue body at creation, exactly
// like the GitLab marker, so an interrupted import can find the issue it
// created without trusting an editable title.
func scionConversationMarker(brand, conversationUUID string) string {
	return conversationMarker(brand, conversationUUID)
}

// hasScionConversationMarker reports whether a body carries the marker for the
// given conversation.
func hasScionConversationMarker(body, conversationUUID, brand string) bool {
	return hasConversationMarker(body, conversationUUID, brand)
}

type scionAttachment struct {
	fileName    string
	contentType string
	data        []byte
}

// scionClient talks to the Scion REST API v1.
type scionClient struct {
	c *jsonClient
	// baseURL is the instance root without the API prefix.
	baseURL string
	repo    string
	brand   string

	mu        sync.Mutex
	validated bool
}

// newScionClient returns a client scoped to one repository of the instance.
func newScionClient(cfg Config, repo string) (*scionClient, error) {
	httpClient, err := newScionHTTPClient(cfg)
	if err != nil {
		return nil, err
	}
	baseURL := trimScionBaseURL(cfg.ScionBaseURL)
	return &scionClient{
		c: &jsonClient{
			client:  httpClient,
			baseURL: baseURL + "/api/v1",
			headers: map[string]string{
				"Authorization": "Bearer " + cfg.ScionToken,
				"Accept":        "application/json",
				"User-Agent":    "libredesk",
			},
		},
		baseURL: baseURL,
		repo:    repo,
		brand:   cfg.BrandName,
	}, nil
}

func scionAttachmentPath(rawURL string) (string, bool) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", false
	}
	path := parsed.Path
	id, ok := strings.CutPrefix(path, scionAttachmentPrefix)
	if !ok || id == "" || strings.ContainsRune(path, '\\') {
		return "", false
	}
	for _, segment := range strings.Split(id, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return "", false
		}
		for _, r := range segment {
			if r < 0x20 || r == 0x7f {
				return "", false
			}
		}
	}
	escapedPath := parsed.EscapedPath()
	if !strings.HasPrefix(escapedPath, scionAttachmentPrefix) {
		return "", false
	}
	lowerEscapedPath := strings.ToLower(escapedPath)
	if strings.Contains(lowerEscapedPath, "%2f") || strings.Contains(lowerEscapedPath, "%25") {
		return "", false
	}
	if parsed.RawQuery != "" {
		escapedPath += "?" + parsed.RawQuery
	}
	return escapedPath, true
}

func (s *scionClient) downloadAttachment(ctx context.Context, path string) (scionAttachment, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.baseURL+path, nil)
	if err != nil {
		return scionAttachment{}, err
	}
	for key, value := range s.c.headers {
		req.Header.Set(key, value)
	}
	req.Header.Set("Accept", "image/*")

	resp, err := s.c.client.Do(req)
	if err != nil {
		return scionAttachment{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, errorBodySnippet+1))
		return scionAttachment{}, &httpError{
			Method:     http.MethodGet,
			Path:       path,
			StatusCode: resp.StatusCode,
			Body:       truncate(string(raw), errorBodySnippet),
		}
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, scionMaxAttachmentBytes+1))
	if err != nil {
		return scionAttachment{}, err
	}
	if len(data) > scionMaxAttachmentBytes {
		return scionAttachment{}, errors.New("Scion attachment exceeds 10 MiB")
	}

	contentType := http.DetectContentType(data)
	var extension string
	switch contentType {
	case "image/png":
		extension = ".png"
	case "image/jpeg":
		extension = ".jpg"
	case "image/gif":
		extension = ".gif"
	case "image/webp":
		extension = ".webp"
	default:
		return scionAttachment{}, fmt.Errorf("Scion attachment is not a supported image: %q", contentType)
	}

	fileName := "attachment" + extension
	if _, params, err := mime.ParseMediaType(resp.Header.Get("Content-Disposition")); err == nil {
		if name := strings.TrimSpace(params["filename"]); name != "" {
			fileName = name
		}
	}
	return scionAttachment{fileName: fileName, contentType: contentType, data: data}, nil
}

// scionOrgPath reports the organization path of an issue scope. Admins enter
// the web path (orgs/OpenCSG/csghub); Scion's event payloads and Hub RPCs use
// the org: prefix instead, so both forms are accepted.
func scionOrgPath(scope string) (string, bool) {
	scope = strings.TrimSpace(scope)
	if org, ok := strings.CutPrefix(scope, "org:"); ok {
		org = strings.Trim(org, "/")
		return org, org != ""
	}
	if org, ok := strings.CutPrefix(scope, "orgs/"); ok {
		org = strings.Trim(org, "/")
		return org, org != ""
	}
	return "", false
}

// normalizeScionScope rewrites an organization scope to the path admins enter.
func normalizeScionScope(scope string) string {
	scope = strings.TrimSpace(scope)
	if org, ok := scionOrgPath(scope); ok {
		return "orgs/" + org
	}
	return scope
}

func normalizeScionScopes(scopes []string) []string {
	out := make([]string, len(scopes))
	for i, scope := range scopes {
		out[i] = normalizeScionScope(scope)
	}
	return out
}

func escapeScionPath(path string) string {
	parts := strings.Split(path, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

// scionRepoPath builds the API path for a repository or an organization issue
// scope, escaping each segment.
func scionRepoPath(repo string) string {
	if org, ok := scionOrgPath(repo); ok {
		return "/orgs/" + escapeScionPath(org)
	}
	return "/repos/" + escapeScionPath(strings.Trim(repo, "/"))
}

func (s *scionClient) issuesPath() string {
	return scionRepoPath(s.repo) + "/-/issues"
}

// scionReservedRepoNamespaces are the first path parts the Scion web app
// already uses. A repository under one of them keeps the older /src/ prefix.
// Mirrors RESERVED in web/src/lib/routes.ts.
var scionReservedRepoNamespaces = map[string]bool{
	"src": true, "login": true, "search": true, "settings": true,
	"profile": true, "users": true, "orgs": true, "admin": true,
	"assets": true, "hub": true, "ci": true, "mcp": true, "oauth": true,
	".well-known": true,
}

// scionRepoURLName is the repository name the web UI reads: a personal
// repository's "user/" prefix is not part of the address.
func scionRepoURLName(repo string) string {
	parts := strings.Split(repo, "/")
	if len(parts) >= 3 && parts[0] == "user" {
		return strings.Join(parts[1:], "/")
	}
	return repo
}

// issueURL builds the browser URL of an issue. It mirrors Scion's own link
// builder, since the API returns no web URL: the "user/" prefix is dropped and
// repositories under a reserved first path part live under /src/. Organization
// issues live at /orgs/{org}/issues/{number}.
func (s *scionClient) issueURL(number int) string {
	base := strings.TrimRight(s.baseURL, "/")
	if org, ok := scionOrgPath(s.repo); ok {
		return base + "/orgs/" + escapeScionPath(org) + "/issues/" + strconv.Itoa(number)
	}
	name := scionRepoURLName(strings.Trim(s.repo, "/"))
	prefix := "/"
	if scionReservedRepoNamespaces[strings.Split(name, "/")[0]] {
		prefix = "/src/"
	}
	return base + prefix + escapeScionPath(name) + "/issues/" + strconv.Itoa(number)
}

// ping verifies the instance is reachable and the token can read the
// repository or organization issue scope.
func (s *scionClient) ping(ctx context.Context) error {
	if _, ok := scionOrgPath(s.repo); ok {
		// /orgs/{org} alone is not a REST resource; its issues are.
		q := url.Values{}
		q.Set("pageSize", "1")
		_, err := s.c.do(ctx, "GET", s.issuesPath(), q, nil, nil)
		return err
	}
	_, err := s.c.do(ctx, "GET", scionRepoPath(s.repo), nil, nil, nil)
	return err
}

// listIssues returns the repository's open issues, newest first. Scion pages
// with an opaque token and has no updated-since filter, so callers compare the
// returned issues with their own state.
func (s *scionClient) listIssues(ctx context.Context) ([]scionIssue, error) {
	issues := []scionIssue{}
	seen := map[string]bool{}
	token := ""
	for page := 0; page < scionMaxIssuePages; page++ {
		q := url.Values{}
		q.Set("state", "open")
		q.Set("pageSize", strconv.Itoa(scionPageSize))
		if token != "" {
			q.Set("pageToken", token)
		}

		var batch scionIssueList
		if _, err := s.c.do(ctx, "GET", s.issuesPath(), q, nil, &batch); err != nil {
			return nil, err
		}
		issues = append(issues, batch.Issues...)
		if batch.NextPageToken == "" || seen[batch.NextPageToken] {
			break
		}
		seen[batch.NextPageToken] = true
		token = batch.NextPageToken
	}
	return issues, nil
}

// getIssue fetches a single issue.
func (s *scionClient) getIssue(ctx context.Context, number int) (scionIssue, error) {
	var out scionIssueEnvelope
	_, err := s.c.do(ctx, "GET", s.issuesPath()+"/"+strconv.Itoa(number), nil, nil, &out)
	return out.Issue, err
}

// validate checks that the configured repository or organization exists before
// the client writes to it. Scion accepts issues for a missing repository, which
// would otherwise create an issue that no web page can show.
func (s *scionClient) validate(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.validated {
		return nil
	}
	if err := s.ping(ctx); err != nil {
		return err
	}
	s.validated = true
	return nil
}

// createIssue opens an issue and returns it.
func (s *scionClient) createIssue(ctx context.Context, title, body string, labels []string) (scionIssue, error) {
	// The sync path validates before claiming, but direct callers still need the
	// check; validate caches success so this adds no extra request.
	if err := s.validate(ctx); err != nil {
		return scionIssue{}, err
	}

	payload := map[string]any{
		"title": title,
		"body":  body,
	}
	if len(labels) > 0 {
		payload["labels"] = labels
	}

	var out scionIssueEnvelope
	_, err := s.c.do(ctx, "POST", s.issuesPath(), nil, payload, &out)
	return out.Issue, err
}

// listComments returns all comments of an issue ordered by id.
func (s *scionClient) listComments(ctx context.Context, number int) ([]scionComment, error) {
	var out scionCommentList
	if _, err := s.c.do(ctx, "GET", s.issuesPath()+"/"+strconv.Itoa(number)+"/comments", nil, nil, &out); err != nil {
		return nil, err
	}
	comments := out.Comments
	sort.Slice(comments, func(i, j int) bool { return comments[i].ID < comments[j].ID })
	return comments, nil
}

// createComment posts a comment on an issue.
func (s *scionClient) createComment(ctx context.Context, number int, body string) error {
	_, err := s.c.do(ctx, "POST", s.issuesPath()+"/"+strconv.Itoa(number)+"/comments", nil, map[string]string{
		"body": body,
	}, nil)
	return err
}

// addIssueLabels merges labels into the issue without touching the existing
// ones. Scion rejects a label the repository never defined, so callers filter
// the list with listLabels first.
func (s *scionClient) addIssueLabels(ctx context.Context, number int, labels []string) error {
	_, err := s.c.do(ctx, "PATCH", s.issuesPath()+"/"+strconv.Itoa(number), nil, map[string]any{
		"addLabels": labels,
	}, nil)
	return err
}

// listLabels returns the repository's label names.
func (s *scionClient) listLabels(ctx context.Context) ([]string, error) {
	var out struct {
		Labels []struct {
			Name string `json:"name"`
		} `json:"labels"`
	}
	if _, err := s.c.do(ctx, "GET", scionRepoPath(s.repo)+"/-/labels", nil, nil, &out); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(out.Labels))
	for _, label := range out.Labels {
		if label.Name != "" {
			names = append(names, label.Name)
		}
	}
	return names, nil
}

// findIssueByConversation finds the issue whose body carries the marker for a
// conversation. The marker is verified locally, so the search never adopts an
// unrelated issue.
func (s *scionClient) findIssueByConversation(ctx context.Context, conversationUUID string) (*scionIssue, error) {
	return s.searchIssue(ctx, conversationUUID, func(issue scionIssue) bool {
		return hasScionConversationMarker(issue.Body, conversationUUID, s.brand)
	})
}

// findIssueByTitle finds an issue with exactly the given title. It recovers an
// issue created by an interrupted import that predates the marker.
func (s *scionClient) findIssueByTitle(ctx context.Context, title string) (*scionIssue, error) {
	return s.searchIssue(ctx, title, func(issue scionIssue) bool {
		return issue.Title == title
	})
}

// searchIssue pages through the issue search until match returns true. query
// matches words in the title, body or issue number; a server that rejects the
// parameter is retried without it so recovery still works.
func (s *scionClient) searchIssue(ctx context.Context, query string, match func(scionIssue) bool) (*scionIssue, error) {
	found, err := s.searchIssuePages(ctx, query, match)
	if err == nil || query == "" {
		return found, err
	}
	return s.searchIssuePages(ctx, "", match)
}

// searchIssuePages runs one paginated search, optionally filtered by query.
func (s *scionClient) searchIssuePages(ctx context.Context, query string, match func(scionIssue) bool) (*scionIssue, error) {
	token := ""
	seen := map[string]bool{}
	for page := 0; page < scionMaxSearchPages; page++ {
		q := url.Values{}
		q.Set("state", "all")
		if query != "" {
			q.Set("query", query)
		}
		q.Set("pageSize", strconv.Itoa(scionPageSize))
		if token != "" {
			q.Set("pageToken", token)
		}

		var batch scionIssueList
		if _, err := s.c.do(ctx, "GET", s.issuesPath(), q, nil, &batch); err != nil {
			return nil, err
		}
		for i := range batch.Issues {
			if match(batch.Issues[i]) {
				return &batch.Issues[i], nil
			}
		}
		if batch.NextPageToken == "" || seen[batch.NextPageToken] {
			break
		}
		seen[batch.NextPageToken] = true
		token = batch.NextPageToken
	}
	return nil, nil
}

// createRejected reports whether a failed create call definitely did not open
// an issue: a 4xx answer means the tracker refused the request. A timeout, a
// 5xx or an unreadable response is inconclusive, because the issue may exist
// even though the client never learned its number.
func createRejected(err error) bool {
	status := httpStatus(err)
	if status < http.StatusBadRequest || status >= http.StatusInternalServerError {
		return false
	}
	return status != http.StatusRequestTimeout && status != http.StatusTooManyRequests
}
