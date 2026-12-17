package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGetUserEmailFromUserInfoURL(t *testing.T) {
	for _, tt := range []struct {
		name      string
		status    int
		response  map[string]any
		wantEmail string
		wantErr   bool
	}{
		{
			name:      "google email",
			status:    http.StatusOK,
			response:  map[string]any{"email": "user@example.com"},
			wantEmail: "user@example.com",
		},
		{
			name:      "google preferred username",
			status:    http.StatusOK,
			response:  map[string]any{"preferred_username": "user@example.com"},
			wantEmail: "user@example.com",
		},
		{
			name:     "non-200 response",
			status:   http.StatusInternalServerError,
			response: map[string]any{"email": "user@example.com"},
			wantErr:  true,
		},
		{
			name:     "missing email",
			status:   http.StatusOK,
			response: map[string]any{"sub": "user-id"},
			wantErr:  true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer access-token" {
					t.Errorf("Authorization = %q, want Bearer access-token", r.Header.Get("Authorization"))
				}
				w.WriteHeader(tt.status)
				json.NewEncoder(w).Encode(tt.response)
			}))
			defer server.Close()

			email, err := getUserEmailFromUserInfoURL(server.URL, "access-token")
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, want error %v", err, tt.wantErr)
			}
			if email != tt.wantEmail {
				t.Fatalf("email = %q, want %q", email, tt.wantEmail)
			}
		})
	}
}

func TestGetUserEmailFromGraphURL(t *testing.T) {
	for _, tt := range []struct {
		name      string
		status    int
		response  map[string]any
		wantEmail string
		wantErr   bool
	}{
		{
			name:      "mail",
			status:    http.StatusOK,
			response:  map[string]any{"mail": "mail@example.com", "userPrincipalName": "upn@example.com"},
			wantEmail: "mail@example.com",
		},
		{
			name:      "user principal name fallback",
			status:    http.StatusOK,
			response:  map[string]any{"mail": "", "userPrincipalName": "user@example.com"},
			wantEmail: "user@example.com",
		},
		{
			name:     "non-200 response",
			status:   http.StatusUnauthorized,
			response: map[string]any{"mail": "mail@example.com"},
			wantErr:  true,
		},
		{
			name:     "missing email",
			status:   http.StatusOK,
			response: map[string]any{"id": "user-id"},
			wantErr:  true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					t.Errorf("method = %q, want GET", r.Method)
				}
				if r.Header.Get("Authorization") != "Bearer graph-token" {
					t.Errorf("Authorization = %q, want Bearer graph-token", r.Header.Get("Authorization"))
				}
				w.WriteHeader(tt.status)
				json.NewEncoder(w).Encode(tt.response)
			}))
			defer server.Close()

			email, err := getUserEmailFromGraphURL(context.Background(), server.URL, "graph-token")
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, want error %v", err, tt.wantErr)
			}
			if email != tt.wantEmail {
				t.Fatalf("email = %q, want %q", email, tt.wantEmail)
			}
		})
	}
}

func TestGetUserEmailFromProviderRejectsUnknownProvider(t *testing.T) {
	if _, err := getUserEmailFromProvider(context.Background(), "unknown", "", "", "", nil); err == nil {
		t.Fatal("unknown provider accepted")
	}
}
