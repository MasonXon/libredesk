package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/abhinavxd/libredesk/internal/dbutil"
	"github.com/abhinavxd/libredesk/internal/envelope"
	imodels "github.com/abhinavxd/libredesk/internal/inbox/models"
	smodels "github.com/abhinavxd/libredesk/internal/sla/models"
	tmodels "github.com/abhinavxd/libredesk/internal/team/models"
	"github.com/abhinavxd/libredesk/internal/testutil"
	umodels "github.com/abhinavxd/libredesk/internal/user/models"
	"github.com/knadh/stuffbin"
	"github.com/valyala/fasthttp"
	"github.com/volatiletech/null/v9"
	"github.com/zerodha/fastglue"
)

func TestServeStaticFilesRejectsTraversal(t *testing.T) {
	app := newValidatorTestApp(t)
	fs, err := stuffbin.NewLocalFS("/", "../static:static")
	if err != nil {
		t.Fatal(err)
	}
	app.fs = fs

	g := fastglue.NewGlue()
	g.SetContext(app)
	g.GET("/static/public/{all:*}", serveStaticFiles)
	handler := g.Handler()

	tests := []struct {
		path       string
		wantStatus int
	}{
		{"/static/public/launcher-logo.png", fasthttp.StatusOK},
		{"/static/public/../../config.toml", fasthttp.StatusNotFound},
		{"/static/public/%2e%2e/launcher-logo.png", fasthttp.StatusNotFound},
		{"/static/public/%2e%2e/%2e%2e/config.toml", fasthttp.StatusNotFound},
		{"/static/public/%2Fetc%2Fpasswd", fasthttp.StatusNotFound},
		{"/static/public/foo/%2e%2e/launcher-logo.png", fasthttp.StatusNotFound},
	}
	for _, tc := range tests {
		t.Run(tc.path, func(t *testing.T) {
			ctx := &fasthttp.RequestCtx{}
			ctx.Init(&fasthttp.Request{}, nil /** remoteAddr **/, nil /** logger **/)
			ctx.Request.Header.SetMethod("GET")
			ctx.Request.Header.SetHost("desk.example.com")
			ctx.Request.SetRequestURI(tc.path)
			handler(ctx)
			if got := ctx.Response.StatusCode(); got != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", got, tc.wantStatus, ctx.Response.Body())
			}
			if tc.wantStatus == fasthttp.StatusOK && len(ctx.Response.Body()) == 0 {
				t.Fatal("static file response body is empty")
			}
		})
	}
}

func TestMalformedResourceIDReturnsBadRequest(t *testing.T) {
	app := newValidatorTestApp(t)
	handlers := []struct {
		name    string
		handler fastglue.FastRequestHandler
	}{
		{"get inbox", handleGetInbox},
		{"update inbox", handleUpdateInbox},
		{"toggle inbox", handleToggleInbox},
		{"delete inbox", handleDeleteInbox},
		{"verify inbox alias", handleVerifySendForInboxAlias},
		{"get role", handleGetRole},
		{"update role", handleUpdateRole},
		{"delete role", handleDeleteRole},
	}
	for _, h := range handlers {
		for _, id := range []string{"not-a-number", "0", "-1"} {
			t.Run(h.name+"/"+id, func(t *testing.T) {
				ctx := &fasthttp.RequestCtx{}
				ctx.Init(&fasthttp.Request{}, nil /** remoteAddr **/, nil /** logger **/)
				ctx.Request.Header.SetMethod("POST")
				ctx.Request.SetRequestURI(testAppBaseURL + "/api/v1/inboxes/1")
				ctx.SetUserValue("id", id)
				if err := h.handler(&fastglue.Request{RequestCtx: ctx, Context: app}); err != nil {
					t.Fatal(err)
				}
				if got := ctx.Response.StatusCode(); got != fasthttp.StatusBadRequest {
					t.Fatalf("status = %d, want %d; body=%s", got, fasthttp.StatusBadRequest, ctx.Response.Body())
				}
			})
		}
	}
}

func TestValidateSearchQuery(t *testing.T) {
	app := newValidatorTestApp(t)
	tests := []struct {
		name    string
		term    string
		wantErr bool
	}{
		{"normal", "billing issue", false},
		{"max length", strings.Repeat("a", maxSearchQueryBytes), false},
		{"too long", strings.Repeat("a", maxSearchQueryBytes+1), true},
		{"nul byte", "billing\x00issue", true},
		{"invalid utf8", string([]byte{'b', 'i', 'l', 0xff}), true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := validateSearchQuery(app, tc.term)
			if !tc.wantErr {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			envErr, ok := err.(envelope.Error)
			if !ok || envErr.ErrorType != envelope.InputError || envErr.Code != fasthttp.StatusBadRequest {
				t.Fatalf("error = %#v, want 400 InputError", err)
			}
		})
	}
}

func TestSendErrorEnvelopeMapsInputErrors(t *testing.T) {
	app := newValidatorTestApp(t)
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantType   string
	}{
		{"invalid input", fmt.Errorf("%w: bad filter", dbutil.ErrInvalidInput), fasthttp.StatusBadRequest, envelope.InputError},
		{"too many groups", dbutil.ErrTooManyGroups, fasthttp.StatusBadRequest, envelope.InputError},
		{"server error", errors.New("database unavailable"), fasthttp.StatusInternalServerError, envelope.GeneralError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := &fasthttp.RequestCtx{}
			ctx.Init(&fasthttp.Request{}, nil, nil)
			ctx.Request.SetRequestURI(testAppBaseURL + "/api/v1/conversations")
			if err := sendErrorEnvelope(&fastglue.Request{RequestCtx: ctx, Context: app}, tc.err); err != nil {
				t.Fatal(err)
			}
			if got := ctx.Response.StatusCode(); got != tc.wantStatus {
				t.Fatalf("status = %d, want %d", got, tc.wantStatus)
			}
			var body struct {
				ErrorType string `json:"error_type"`
			}
			if err := json.Unmarshal(ctx.Response.Body(), &body); err != nil {
				t.Fatal(err)
			}
			if body.ErrorType != tc.wantType {
				t.Fatalf("error_type = %q, want %q", body.ErrorType, tc.wantType)
			}
		})
	}
}

func TestCompactAgentDTOOmitsSensitiveFields(t *testing.T) {
	agents := []umodels.UserCompact{{
		ID:                 7,
		Type:               umodels.UserTypeAgent,
		FirstName:          "Ada",
		LastName:           "Lovelace",
		Email:              null.StringFrom("ada@example.com"),
		Enabled:            true,
		TOTPEnabled:        true,
		AvatarURL:          null.StringFrom("/uploads/ada.png"),
		ExternalUserID:     null.StringFrom("external-7"),
		AvailabilityStatus: umodels.Online,
		Teams:              tmodels.TeamsCompact{{ID: 3, Name: "Support"}},
	}}

	dtos := compactAgentDTOs(agents)
	if len(dtos) != 1 {
		t.Fatalf("got %d DTOs, want 1", len(dtos))
	}
	keys := testutil.JSONKeys(t, dtos[0])
	for _, want := range []string{"id", "type", "first_name", "last_name", "enabled", "avatar_url", "availability_status", "teams"} {
		if !keys[want] {
			t.Fatalf("missing key %q in %v", want, keys)
		}
	}
	for _, forbidden := range []string{"email", "totp_enabled", "created_at", "updated_at", "external_user_id"} {
		if keys[forbidden] {
			t.Fatalf("sensitive key %q leaked in %v", forbidden, keys)
		}
	}

	empty, err := json.Marshal(compactAgentDTOs(nil))
	if err != nil {
		t.Fatal(err)
	}
	if string(empty) != "[]" {
		t.Fatalf("empty compact agents = %s, want []", empty)
	}
}

func TestRedactInboxForNonManager(t *testing.T) {
	inbox := imodels.Inbox{
		ID:           4,
		Name:         "Support",
		Channel:      "email",
		Enabled:      true,
		Config:       json.RawMessage(`{"imap":[{"host":"imap.example.com"}]}`),
		Secret:       null.StringFrom("inbox-secret"),
		WebhookURL:   "https://desk.example.com/webhooks/whatsapp/4",
		TokenInvalid: true,
	}

	redactInboxForNonManager(&inbox)

	if inbox.Config != nil {
		t.Fatalf("config = %s, want nil", inbox.Config)
	}
	if inbox.Secret.Valid {
		t.Fatalf("secret = %q, want empty", inbox.Secret.String)
	}
	if inbox.WebhookURL != "" {
		t.Fatalf("webhook URL = %q, want empty", inbox.WebhookURL)
	}
	if inbox.TokenInvalid {
		t.Fatal("token invalid flag leaked")
	}
	if inbox.ID != 4 || inbox.Name != "Support" || inbox.Channel != "email" || !inbox.Enabled {
		t.Fatalf("non-sensitive fields changed: %+v", inbox)
	}
}

func TestRedactSLANotifications(t *testing.T) {
	slas := []smodels.SLAPolicy{
		{ID: 1, Name: "Gold", Notifications: smodels.SlaNotifications{{Type: "first_response"}}},
		{ID: 2, Name: "Silver", Notifications: smodels.SlaNotifications{{Type: "resolution"}}},
	}

	redactSLANotifications(slas)

	for _, sla := range slas {
		if sla.Notifications != nil {
			t.Fatalf("SLA %d notifications = %+v, want nil", sla.ID, sla.Notifications)
		}
	}
	if slas[0].Name != "Gold" || slas[1].Name != "Silver" {
		t.Fatalf("SLA fields changed: %+v", slas)
	}
}
