package template

import (
	"html/template"
	"strings"
	"testing"
	"time"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestSSOAccessRequestTemplate(t *testing.T) {
	i18n := testutil.NewI18n(t)
	funcs := template.FuncMap{
		"RootURL":     func() string { return "https://support.example.com" },
		"BrandName":   func() string { return "Support" },
		"LogoURL":     func() string { return "https://support.example.com/static/public/launcher-logo.png" },
		"EmailFooter": func() template.HTML { return template.HTML("") },
		"T":           TranslationFunc(i18n),
		"Lang":        func() string { return i18n.Code() },
	}
	layout, err := template.New("emails").Option("missingkey=error").Funcs(funcs).ParseFiles(
		"../../static/email-templates/base.html",
		"../../static/email-templates/sso-access-request.html",
		"../../static/email-templates/sso-access-approved.html",
		"../../static/email-templates/sso-access-rejected.html",
	)
	if err != nil {
		t.Fatal(err)
	}
	m := &Manager{}
	if err := m.Reload(nil, layout, funcs); err != nil {
		t.Fatal(err)
	}

	got, err := m.RenderInMemoryTemplate(TmplSSOAccessRequest, map[string]any{
		"Email":       "person@example.com",
		"Name":        "Person One",
		"Source":      "portal",
		"Provider":    "Example ID",
		"RequestedAt": time.Date(2026, 12, 16, 10, 30, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"person@example.com",
		"Person One",
		"Customer portal",
		"Example ID",
		"2026-12-16 10:30 UTC",
		"https://support.example.com/admin/sso/requests",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("SSO access email is missing %q: %s", want, got)
		}
	}
}

func TestSSOAccessDecisionTemplates(t *testing.T) {
	i18n := testutil.NewI18n(t)
	funcs := template.FuncMap{
		"RootURL":     func() string { return "https://support.example.com" },
		"BrandName":   func() string { return "Support" },
		"LogoURL":     func() string { return "" },
		"EmailFooter": func() template.HTML { return template.HTML("") },
		"T":           TranslationFunc(i18n),
		"Lang":        func() string { return i18n.Code() },
	}
	layout, err := template.New("emails").Option("missingkey=error").Funcs(funcs).ParseFiles(
		"../../static/email-templates/base.html",
		"../../static/email-templates/sso-access-approved.html",
		"../../static/email-templates/sso-access-rejected.html",
	)
	if err != nil {
		t.Fatal(err)
	}
	m := &Manager{}
	if err := m.Reload(nil, layout, funcs); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name    string
		tmpl    string
		data    map[string]any
		want    []string
		notWant []string
	}{
		{
			name: "approved agent",
			tmpl: TmplSSOAccessApproved,
			data: map[string]any{
				"Email":    "agent@example.com",
				"Name":     "Agent Person",
				"Role":     "agent",
				"LoginURL": "https://support.example.com/",
			},
			want: []string{
				"Agent Person",
				"agent@example.com",
				`href="https://support.example.com/"`,
				"Sign in",
				"as an agent",
				"Sign in with SSO",
			},
			notWant: []string{"/portal/login"},
		},
		{
			name: "approved contact",
			tmpl: TmplSSOAccessApproved,
			data: map[string]any{
				"Email":    "contact@example.com",
				"Name":     "Contact Person",
				"Role":     "contact",
				"LoginURL": "https://support.example.com/portal/login",
			},
			want: []string{
				"Contact Person",
				"contact@example.com",
				`href="https://support.example.com/portal/login"`,
				"customer portal",
				"Sign in",
			},
		},
		{
			name: "approved contact with disabled portal",
			tmpl: TmplSSOAccessApproved,
			data: map[string]any{
				"Email":    "contact@example.com",
				"Name":     "Contact Person",
				"Role":     "contact",
				"LoginURL": "",
			},
			want: []string{
				"The customer portal is currently disabled",
			},
			notWant: []string{
				`class="button"`,
				"https://support.example.com",
			},
		},
		{
			name: "rejected",
			tmpl: TmplSSOAccessRejected,
			data: map[string]any{
				"Email": "rejected@example.com",
				"Name":  "Rejected Person",
			},
			want: []string{
				"Rejected Person",
				"rejected@example.com",
				"Access request not approved",
				"contact your administrator",
			},
			notWant: []string{
				`class="button"`,
				"https://support.example.com",
				"/portal/login",
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := m.RenderInMemoryTemplate(tc.tmpl, tc.data)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range tc.want {
				if !strings.Contains(got, want) {
					t.Fatalf("email is missing %q: %s", want, got)
				}
			}
			for _, notWant := range tc.notWant {
				if strings.Contains(got, notWant) {
					t.Fatalf("email unexpectedly contains %q: %s", notWant, got)
				}
			}
		})
	}
}
