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
