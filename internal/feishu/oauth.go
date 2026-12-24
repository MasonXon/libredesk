package feishu

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/abhinavxd/libredesk/internal/feishu/models"
)

type UserInfo struct {
	OpenID    string `json:"open_id"`
	UnionID   string `json:"union_id"`
	UserID    string `json:"user_id"`
	TenantKey string `json:"tenant_key"`
	Name      string `json:"name"`
	AvatarURL string `json:"avatar_url"`
}

// AuthorizeURL builds the Feishu OAuth authorization URL for an agent binding.
func AuthorizeURL(app models.App, state, redirectURI string) string {
	query := url.Values{}
	query.Set("app_id", app.AppID)
	query.Set("redirect_uri", redirectURI)
	query.Set("state", state)
	return strings.TrimRight(app.BaseURL, "/") + "/open-apis/authen/v1/authorize?" + query.Encode()
}

func (c *Client) ExchangeCode(ctx context.Context, app models.App, code, redirectURI string) (string, error) {
	var resp struct {
		Code             int    `json:"code"`
		Msg              string `json:"msg"`
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
		AccessToken      string `json:"access_token"`
		Data             *struct {
			AccessToken string `json:"access_token"`
		} `json:"data"`
	}
	if err := c.doJSON(ctx, http.MethodPost, apiURL(app, "/open-apis/authen/v2/oauth/token"), nil, map[string]string{
		"grant_type":    "authorization_code",
		"client_id":     app.AppID,
		"client_secret": app.AppSecret,
		"code":          code,
		"redirect_uri":  redirectURI,
	}, &resp); err != nil {
		return "", err
	}
	if resp.Code != 0 {
		message := resp.ErrorDescription
		if message == "" {
			message = resp.Msg
		}
		if message == "" {
			message = resp.Error
		}
		return "", &APIError{Code: resp.Code, Msg: message, HTTPStatus: http.StatusOK}
	}
	token := resp.AccessToken
	if token == "" && resp.Data != nil {
		token = resp.Data.AccessToken
	}
	if token == "" {
		return "", &APIError{Msg: "empty user access token", HTTPStatus: http.StatusOK}
	}
	return token, nil
}

func (c *Client) GetUserInfo(ctx context.Context, app models.App, userAccessToken string) (UserInfo, error) {
	var resp struct {
		Code int      `json:"code"`
		Msg  string   `json:"msg"`
		Data UserInfo `json:"data"`
	}
	if err := c.doJSON(ctx, http.MethodGet, apiURL(app, "/open-apis/authen/v1/user_info"), map[string]string{
		"Authorization": "Bearer " + userAccessToken,
	}, nil, &resp); err != nil {
		return UserInfo{}, err
	}
	if resp.Code != 0 {
		return UserInfo{}, &APIError{Code: resp.Code, Msg: resp.Msg, HTTPStatus: http.StatusOK}
	}
	if resp.Data.OpenID == "" {
		return UserInfo{}, &APIError{Msg: "missing open_id in user info", HTTPStatus: http.StatusOK}
	}
	return resp.Data, nil
}
