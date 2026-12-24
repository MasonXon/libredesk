package feishu

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/abhinavxd/libredesk/internal/feishu/models"
	"github.com/abhinavxd/libredesk/internal/ssrf"
	"github.com/zerodha/logf"
)

const (
	defaultHTTPTimeout = 10 * time.Second
	tokenRefreshMargin = 5 * time.Minute
	maxResponseBody    = 1 << 20
)

type cachedToken struct {
	token     string
	expiresAt time.Time
}

type Client struct {
	httpClient *http.Client
	lo         *logf.Logger
	mu         sync.Mutex
	tokens     map[string]cachedToken
	now        func() time.Time
}

func NewClient(lo *logf.Logger, dialControl ssrf.Control, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = defaultHTTPTimeout
	}
	transport := ssrf.NewTransport(dialControl, timeout)
	transport.TLSHandshakeTimeout = timeout
	transport.ResponseHeaderTimeout = timeout
	return &Client{
		httpClient: &http.Client{
			Timeout:   timeout,
			Transport: transport,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		lo:     lo,
		tokens: make(map[string]cachedToken),
		now:    time.Now,
	}
}

type APIError struct {
	Code       int
	Msg        string
	HTTPStatus int
	Network    bool
	Err        error
}

func (e *APIError) Error() string {
	switch {
	case e.Network:
		return fmt.Sprintf("feishu request failed: %s", e.Msg)
	case e.Code != 0 && e.Msg != "":
		return fmt.Sprintf("feishu error %d: %s", e.Code, e.Msg)
	case e.Code != 0:
		return fmt.Sprintf("feishu error %d", e.Code)
	case e.HTTPStatus != 0:
		return fmt.Sprintf("feishu HTTP %d: %s", e.HTTPStatus, e.Msg)
	default:
		return "feishu request failed"
	}
}

func (e *APIError) Unwrap() error {
	return e.Err
}

// IsRetryable reports whether err is worth retrying: transport failures,
// rate limits, server errors, and expired/invalid tenant tokens.
func IsRetryable(err error) bool {
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	if apiErr.Network {
		return true
	}
	if apiErr.HTTPStatus == http.StatusTooManyRequests || apiErr.HTTPStatus >= http.StatusInternalServerError {
		return true
	}
	return isTokenInvalid(apiErr.Code) || isRateLimited(apiErr.Code)
}

func isTokenInvalid(code int) bool {
	switch code {
	case 99991661, 99991663, 99991664, 99991668:
		return true
	default:
		return false
	}
}

func isRateLimited(code int) bool {
	return code == 99991400 || code == 99991401
}

func tokenCacheKey(app models.App) string {
	return app.AppID + "|" + strings.TrimRight(app.BaseURL, "/")
}

func (c *Client) InvalidateToken(app models.App) {
	c.mu.Lock()
	delete(c.tokens, tokenCacheKey(app))
	c.mu.Unlock()
}

func (c *Client) GetTenantAccessToken(ctx context.Context, app models.App) (string, error) {
	key := tokenCacheKey(app)
	c.mu.Lock()
	defer c.mu.Unlock()

	if cached, ok := c.tokens[key]; ok && c.now().Add(tokenRefreshMargin).Before(cached.expiresAt) {
		return cached.token, nil
	}

	token, expireSeconds, err := c.fetchTenantAccessToken(ctx, app)
	if err != nil {
		return "", err
	}
	c.tokens[key] = cachedToken{
		token:     token,
		expiresAt: c.now().Add(time.Duration(expireSeconds) * time.Second),
	}
	return token, nil
}

func (c *Client) TestConnection(ctx context.Context, app models.App) error {
	_, _, err := c.fetchTenantAccessToken(ctx, app)
	return err
}

type tenantTokenResponse struct {
	Code              int    `json:"code"`
	Msg               string `json:"msg"`
	TenantAccessToken string `json:"tenant_access_token"`
	Expire            int    `json:"expire"`
}

func (c *Client) fetchTenantAccessToken(ctx context.Context, app models.App) (string, int, error) {
	var resp tenantTokenResponse
	if err := c.doJSON(ctx, http.MethodPost, apiURL(app, "/open-apis/auth/v3/tenant_access_token/internal"), nil, map[string]string{
		"app_id":     app.AppID,
		"app_secret": app.AppSecret,
	}, &resp); err != nil {
		return "", 0, err
	}
	if resp.Code != 0 {
		return "", 0, &APIError{Code: resp.Code, Msg: resp.Msg, HTTPStatus: http.StatusOK}
	}
	if resp.TenantAccessToken == "" {
		return "", 0, &APIError{Msg: "empty tenant_access_token", HTTPStatus: http.StatusOK}
	}
	return resp.TenantAccessToken, resp.Expire, nil
}

func (c *Client) SendCard(ctx context.Context, app models.App, openID string, card Card, uuid string) error {
	content, err := json.Marshal(card)
	if err != nil {
		return fmt.Errorf("marshaling feishu card: %w", err)
	}
	payload := map[string]any{
		"receive_id": openID,
		"msg_type":   "interactive",
		"content":    string(content),
		"uuid":       uuid,
	}

	token, err := c.GetTenantAccessToken(ctx, app)
	if err != nil {
		return err
	}
	err = c.sendMessage(ctx, app, token, payload)
	if err == nil || !isTokenInvalidError(err) {
		return err
	}

	c.InvalidateToken(app)
	token, tokenErr := c.GetTenantAccessToken(ctx, app)
	if tokenErr != nil {
		return tokenErr
	}
	return c.sendMessage(ctx, app, token, payload)
}

func (c *Client) sendMessage(ctx context.Context, app models.App, token string, payload map[string]any) error {
	var resp struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := c.doJSON(ctx, http.MethodPost, apiURL(app, "/open-apis/im/v1/messages?receive_id_type=open_id"), map[string]string{
		"Authorization": "Bearer " + token,
	}, payload, &resp); err != nil {
		return err
	}
	if resp.Code != 0 {
		return &APIError{Code: resp.Code, Msg: resp.Msg, HTTPStatus: http.StatusOK}
	}
	return nil
}

func isTokenInvalidError(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && isTokenInvalid(apiErr.Code)
}

func apiURL(app models.App, path string) string {
	return strings.TrimRight(app.BaseURL, "/") + path
}

func (c *Client) doJSON(ctx context.Context, method, rawURL string, headers map[string]string, body any, out any) error {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("marshaling feishu request: %w", err)
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, reader)
	if err != nil {
		return fmt.Errorf("creating feishu request: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	for key, value := range headers {
		req.Header.Set(key, value)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return &APIError{Network: true, Msg: err.Error(), Err: err}
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
	if err != nil {
		return &APIError{Network: true, Msg: err.Error(), Err: err}
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		var apiResp struct {
			Code             int    `json:"code"`
			Msg              string `json:"msg"`
			Error            string `json:"error"`
			ErrorDescription string `json:"error_description"`
		}
		_ = json.Unmarshal(data, &apiResp)
		message := apiResp.Msg
		if apiResp.ErrorDescription != "" {
			message = apiResp.ErrorDescription
		}
		if message == "" {
			message = apiResp.Error
		}
		if message == "" {
			message = http.StatusText(resp.StatusCode)
		}
		return &APIError{Code: apiResp.Code, Msg: message, HTTPStatus: resp.StatusCode}
	}
	if out != nil && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("decoding feishu response: %w", err)
		}
	}
	return nil
}
