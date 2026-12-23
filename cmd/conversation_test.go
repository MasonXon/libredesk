package main

import (
	"io"
	"testing"

	cmodels "github.com/abhinavxd/libredesk/internal/conversation/models"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/testutil"
	usermgr "github.com/abhinavxd/libredesk/internal/user"
	"github.com/jmoiron/sqlx"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/logf"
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

func TestResolveContactPhone(t *testing.T) {
	app := newValidatorTestApp(t)
	tests := []struct {
		name             string
		phone            string
		countryCode      string
		wantPhone        string
		wantCountryCode  string
		wantErrorMessage string
	}{
		{
			name: "both empty",
		},
		{
			name:             "phone only",
			phone:            "+919876543210",
			wantErrorMessage: app.i18n.Ts("globals.messages.required", "name", "`phone_number_country_code`"),
		},
		{
			name:             "country code only",
			countryCode:      "IN",
			wantErrorMessage: app.i18n.Ts("globals.messages.required", "name", "`phone_number`"),
		},
		{
			name:             "unknown country code",
			phone:            "+919876543210",
			countryCode:      "ZZ",
			wantErrorMessage: app.i18n.T("globals.messages.pickValidPhoneCountry"),
		},
		{
			name:             "phone country mismatch",
			phone:            "+14155552671",
			countryCode:      "IN",
			wantErrorMessage: app.i18n.T("globals.messages.phoneCountryMismatch"),
		},
		{
			name:            "international plus",
			phone:           "+91 98765 43210",
			countryCode:     "IN",
			wantPhone:       "9876543210",
			wantCountryCode: "IN",
		},
		{
			name:            "international double zero",
			phone:           "0091 98765 43210",
			countryCode:     "IN",
			wantPhone:       "9876543210",
			wantCountryCode: "IN",
		},
		{
			name:            "national trunk zero",
			phone:           "098765 43210",
			countryCode:     "IN",
			wantPhone:       "9876543210",
			wantCountryCode: "IN",
		},
		{
			name:            "normalizes country code",
			phone:           "+919876543210",
			countryCode:     " in ",
			wantPhone:       "9876543210",
			wantCountryCode: "IN",
		},
		{
			name:             "local number too long",
			phone:            "+91 123456789012345678901",
			countryCode:      "IN",
			wantErrorMessage: app.i18n.T("validation.invalidPhone"),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			phone, countryCode, err := resolveContactPhone(app, createConversationRequest{
				PhoneNumber:            tc.phone,
				PhoneNumberCountryCode: tc.countryCode,
			})
			if tc.wantErrorMessage != "" {
				if err == nil {
					t.Fatal("expected validation error, got nil")
				}
				envErr, ok := err.(envelope.Error)
				if !ok || envErr.Code != fasthttp.StatusBadRequest || envErr.ErrorType != envelope.InputError {
					t.Fatalf("error = %#v, want 400 InputError", err)
				}
				if envErr.Message != tc.wantErrorMessage {
					t.Fatalf("message = %q, want %q", envErr.Message, tc.wantErrorMessage)
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveContactPhone: %v", err)
			}
			if phone != tc.wantPhone || countryCode != tc.wantCountryCode {
				t.Fatalf("got (%q, %q), want (%q, %q)", phone, countryCode, tc.wantPhone, tc.wantCountryCode)
			}
		})
	}
}

func TestResolveEmailContact(t *testing.T) {
	app, db := newEmailContactTestApp(t)

	t.Run("sync stores phone for a new contact", func(t *testing.T) {
		req := createConversationRequest{
			Email:                  "new-email-contact@example.com",
			FirstName:              "New",
			LastName:               "Contact",
			PhoneNumber:            "+91 98765 43210",
			PhoneNumberCountryCode: "IN",
		}

		contactID, to, err := resolveEmailContact(app, req, true)
		if err != nil {
			t.Fatalf("resolveEmailContact: %v", err)
		}
		if len(to) != 1 || to[0] != req.Email {
			t.Fatalf("to = %v, want [%s]", to, req.Email)
		}
		assertContactPhone(t, db, contactID, "9876543210", "IN")
	})

	t.Run("sync fills an empty phone on an existing contact", func(t *testing.T) {
		const email = "existing-email-contact@example.com"
		var existingID int
		if err := db.Get(&existingID, `INSERT INTO users (type, email, first_name, last_name)
			VALUES ('contact', $1, 'Existing', '') RETURNING id`, email); err != nil {
			t.Fatalf("inserting existing contact: %v", err)
		}

		req := createConversationRequest{
			Email:                  email,
			FirstName:              "Updated",
			PhoneNumber:            "+91 98765 43210",
			PhoneNumberCountryCode: "IN",
		}
		contactID, to, err := resolveEmailContact(app, req, true)
		if err != nil {
			t.Fatalf("resolveEmailContact: %v", err)
		}
		if contactID != existingID {
			t.Fatalf("contact ID = %d, want %d", contactID, existingID)
		}
		if len(to) != 1 || to[0] != email {
			t.Fatalf("to = %v, want [%s]", to, email)
		}
		assertContactPhone(t, db, contactID, "9876543210", "IN")
	})

	t.Run("reuse leaves an empty phone and uses the stored email", func(t *testing.T) {
		const (
			storedEmail = "stored-email-contact@example.com"
			externalID  = "ext-email-contact"
		)
		var existingID int
		if err := db.Get(&existingID, `INSERT INTO users (type, email, first_name, last_name, external_user_id)
			VALUES ('contact', $1, 'Existing', '', $2) RETURNING id`, storedEmail, externalID); err != nil {
			t.Fatalf("inserting existing contact: %v", err)
		}

		req := createConversationRequest{
			Email:                  "incoming-email-contact@example.com",
			ExternalUserID:         externalID,
			FirstName:              "Incoming",
			ReuseContact:           true,
			PhoneNumber:            "+91 98765 43210",
			PhoneNumberCountryCode: "IN",
		}
		contactID, to, err := resolveEmailContact(app, req, true)
		if err != nil {
			t.Fatalf("resolveEmailContact: %v", err)
		}
		if contactID != existingID {
			t.Fatalf("contact ID = %d, want %d", contactID, existingID)
		}
		if len(to) != 1 || to[0] != storedEmail {
			t.Fatalf("to = %v, want [%s]", to, storedEmail)
		}
		assertContactPhone(t, db, contactID, "", "")
	})
}

func newEmailContactTestApp(t *testing.T) (*App, *sqlx.DB) {
	t.Helper()
	db := testutil.NewDB(t, "cmd_resolve_email_contact")
	lo := logf.New(logf.Opts{Writer: io.Discard})
	lang := testutil.NewI18n(t)
	users, err := usermgr.New(lang, usermgr.Opts{DB: db, Lo: &lo})
	if err != nil {
		t.Fatalf("creating user manager: %v", err)
	}
	return &App{lo: &lo, i18n: lang, user: users}, db
}

func assertContactPhone(t *testing.T, db *sqlx.DB, contactID int, wantPhone, wantCountryCode string) {
	t.Helper()
	var phone, countryCode string
	if err := db.QueryRow(`SELECT COALESCE(phone_number, ''), COALESCE(phone_number_country_code, '')
		FROM users WHERE id = $1`, contactID).Scan(&phone, &countryCode); err != nil {
		t.Fatalf("fetching contact phone: %v", err)
	}
	if phone != wantPhone || countryCode != wantCountryCode {
		t.Fatalf("phone = (%q, %q), want (%q, %q)", phone, countryCode, wantPhone, wantCountryCode)
	}
}
