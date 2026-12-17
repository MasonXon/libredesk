package integration

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"
	"time"

	"github.com/abhinavxd/libredesk/internal/ssrf"
)

const (
	httpTimeout      = 30 * time.Second
	maxResponseBody  = 4 << 20
	errorBodySnippet = 300
)

// jsonClient is a small JSON HTTP client shared by the GitLab and GitHub clients.
type jsonClient struct {
	client  *http.Client
	baseURL string
	headers map[string]string
}

// httpError is a non-2xx answer from a tracker. Callers inspect the status to
// tell a definitive rejection from a failure that may have happened after the
// request took effect.
type httpError struct {
	Method     string
	Path       string
	StatusCode int
	Body       string
}

func (e *httpError) Error() string {
	return fmt.Sprintf("%s %s: HTTP %d: %s", e.Method, e.Path, e.StatusCode, e.Body)
}

// httpStatus returns the HTTP status carried by err, or 0 when the request
// never got an answer (transport error, decoding failure).
func httpStatus(err error) int {
	var he *httpError
	if errors.As(err, &he) {
		return he.StatusCode
	}
	return 0
}

// do performs a request and decodes a successful JSON response into out.
// It returns the HTTP status code; a status >= 400 also returns an error
// carrying a snippet of the response body.
func (c *jsonClient) do(ctx context.Context, method, path string, query url.Values, body, out any) (int, error) {
	endpoint := c.baseURL + path
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}

	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		reader = bytes.NewReader(raw)
	}

	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return 0, err
	}
	for k, v := range c.headers {
		req.Header.Set(k, v)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
	if err != nil {
		return resp.StatusCode, err
	}
	if resp.StatusCode >= http.StatusBadRequest {
		return resp.StatusCode, &httpError{
			Method:     method,
			Path:       path,
			StatusCode: resp.StatusCode,
			Body:       truncate(string(raw), errorBodySnippet),
		}
	}
	if out == nil || len(raw) == 0 {
		return resp.StatusCode, nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return resp.StatusCode, fmt.Errorf("decoding %s %s response: %w", method, path, err)
	}
	return resp.StatusCode, nil
}

// doMultipart uploads a single file field and decodes a successful JSON
// response into out.
func (c *jsonClient) doMultipart(ctx context.Context, path, field, filename, contentType string, content []byte, out any) (int, error) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)

	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", mime.FormatMediaType("form-data", map[string]string{
		"name":     field,
		"filename": filename,
	}))
	header.Set("Content-Type", contentType)
	part, err := writer.CreatePart(header)
	if err != nil {
		return 0, err
	}
	if _, err := part.Write(content); err != nil {
		return 0, err
	}
	if err := writer.Close(); err != nil {
		return 0, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, &body)
	if err != nil {
		return 0, err
	}
	for k, v := range c.headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := c.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
	if err != nil {
		return resp.StatusCode, err
	}
	if resp.StatusCode >= http.StatusBadRequest {
		return resp.StatusCode, &httpError{
			Method:     http.MethodPost,
			Path:       path,
			StatusCode: resp.StatusCode,
			Body:       truncate(string(raw), errorBodySnippet),
		}
	}
	if out == nil || len(raw) == 0 {
		return resp.StatusCode, nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return resp.StatusCode, fmt.Errorf("decoding POST %s response: %w", path, err)
	}
	return resp.StatusCode, nil
}

// newHTTPClient builds a client for the GitLab API.
func newHTTPClient(control ssrf.Control) *http.Client {
	transport := ssrf.NewTransport(control, 3*time.Second)
	return &http.Client{Timeout: httpTimeout, Transport: transport}
}

// truncate cuts a string to at most n bytes, preserving valid boundaries.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// newGitHubHTTPClient builds a client that trusts a configured CA bundle, or
// skips verification when explicitly allowed for TLS-intercepting proxies.
func newGitHubHTTPClient(cfg Config) (*http.Client, error) {
	return newTrackerHTTPClient(cfg.GitHubCACert, cfg.GitHubTLSInsecure, "github", cfg.dialControl)
}

// newScionHTTPClient is the Scion counterpart of newGitHubHTTPClient.
func newScionHTTPClient(cfg Config) (*http.Client, error) {
	return newTrackerHTTPClient(cfg.ScionCACert, cfg.ScionTLSInsecure, "scion", cfg.dialControl)
}

// newTrackerHTTPClient builds a client that trusts a configured CA bundle, or
// skips verification when explicitly allowed for TLS-intercepting proxies.
func newTrackerHTTPClient(caCert string, insecure bool, provider string, control ssrf.Control) (*http.Client, error) {
	if caCert == "" && !insecure {
		return newHTTPClient(control), nil
	}

	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	if caCert != "" {
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM([]byte(caCert)) {
			return nil, fmt.Errorf("%s CA certificate is not valid PEM", provider)
		}
		tlsConfig.RootCAs = pool
	}
	if insecure {
		tlsConfig.InsecureSkipVerify = true
	}

	transport := ssrf.NewTransport(control, 3*time.Second)
	transport.TLSClientConfig = tlsConfig
	return &http.Client{Timeout: httpTimeout, Transport: transport}, nil
}

func trimRightSlash(s string) string {
	return strings.TrimRight(strings.TrimSpace(s), "/")
}
