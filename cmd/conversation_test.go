package main

import (
	"testing"

	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/valyala/fasthttp"
)

func TestContactContentType(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantType string
		wantOK   bool
	}{
		{"empty defaults to html", "", cmodels.ContentTypeHTML, true},
		{"html", cmodels.ContentTypeHTML, cmodels.ContentTypeHTML, true},
		{"text", cmodels.ContentTypeText, cmodels.ContentTypeText, true},
		{"markdown", "markdown", "", false},
		{"uppercase", "HTML", "", false},
		{"leading whitespace", " text", "", false},
		{"MIME type", "text/plain", "", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotType, gotOK := contactContentType(tc.input)
			if gotType != tc.wantType || gotOK != tc.wantOK {
				t.Fatalf("contactContentType(%q) = (%q, %t), want (%q, %t)", tc.input, gotType, gotOK, tc.wantType, tc.wantOK)
			}
		})
	}
}

func TestValidateCreateConversationRejectsInvalidContentType(t *testing.T) {
	app := newValidatorTestApp(t)

	_, err := validateCreateConversationRequest(createConversationRequest{InboxID: 1, ContentType: "markdown"}, app)

	assertValidation(t, err, true)
	envErr, ok := err.(envelope.Error)
	if !ok || envErr.Code != fasthttp.StatusBadRequest {
		t.Fatalf("error = %#v, want 400 envelope.Error", err)
	}
	if want := "Invalid content type"; envErr.Message != want {
		t.Fatalf("message = %q, want %q", envErr.Message, want)
	}
}
