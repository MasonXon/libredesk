package oauth

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"golang.org/x/oauth2"
)

type oauthRoundTripFunc func(*http.Request) (*http.Response, error)

func (f oauthRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestRefreshMicrosoftGraphTokenRejectsEmptyRefreshToken(t *testing.T) {
	if _, err := RefreshMicrosoftGraphToken(context.Background(), "client-id", "client-secret", "tenant-id", ""); err == nil {
		t.Fatal("empty refresh token accepted")
	}
}

func TestRefreshMicrosoftGraphTokenExchangesRefreshToken(t *testing.T) {
	var tokenRequest *http.Request
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{
		Transport: oauthRoundTripFunc(func(req *http.Request) (*http.Response, error) {
			tokenRequest = req
			return &http.Response{
				StatusCode: http.StatusOK,
				Status:     "200 OK",
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"access_token":"graph-token","token_type":"Bearer","expires_in":3600}`)),
				Request:    req,
			}, nil
		}),
	})

	token, err := RefreshMicrosoftGraphToken(ctx, "client-id", "client-secret", "tenant-id", "refresh-token")
	if err != nil {
		t.Fatalf("RefreshMicrosoftGraphToken: %v", err)
	}
	if token.AccessToken != "graph-token" {
		t.Fatalf("access token = %q, want %q", token.AccessToken, "graph-token")
	}
	if tokenRequest == nil {
		t.Fatal("token endpoint was not called")
	}
	if tokenRequest.URL.Host != "login.microsoftonline.com" || tokenRequest.URL.Path != "/tenant-id/oauth2/v2.0/token" {
		t.Fatalf("token URL = %s, want Microsoft tenant endpoint", tokenRequest.URL)
	}
	if err := tokenRequest.ParseForm(); err != nil {
		t.Fatalf("parsing token request: %v", err)
	}
	if got := tokenRequest.Form.Get("grant_type"); got != "refresh_token" {
		t.Fatalf("grant_type = %q, want refresh_token", got)
	}
	if got := tokenRequest.Form.Get("refresh_token"); got != "refresh-token" {
		t.Fatalf("refresh_token = %q, want refresh-token", got)
	}
}
