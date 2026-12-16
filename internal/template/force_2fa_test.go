package template

import (
	"html/template"
	"strings"
	"testing"

	"github.com/abhinavxd/libredesk/internal/testutil"
)

func TestForce2FAReminderTemplate(t *testing.T) {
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
		"../../static/email-templates/force-2fa.html",
	)
	if err != nil {
		t.Fatal(err)
	}
	m := &Manager{}
	if err := m.Reload(nil, layout, funcs); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name      string
		hours     int
		setupPath string
		want      []string
		absent    []string
	}{
		{
			name:      "grace deadline",
			hours:     48,
			setupPath: "/account/profile?setup2fa=1",
			want:      []string{"https://support.example.com/account/profile?setup2fa=1", "within 48 hours."},
			absent:    []string{"required immediately."},
		},
		{
			name:      "one hour deadline",
			hours:     1,
			setupPath: "/account/profile?setup2fa=1",
			want:      []string{"within 1 hour."},
			absent:    []string{"within 1 hours."},
		},
		{
			name:      "immediate setup",
			hours:     0,
			setupPath: "/portal/account/profile?setup2fa=1",
			want:      []string{"https://support.example.com/portal/account/profile?setup2fa=1", "required immediately."},
			absent:    []string{"within 0 hours."},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := m.RenderInMemoryTemplate(TmplForce2FAReminder, map[string]any{
				"Hours":     tc.hours,
				"SetupPath": tc.setupPath,
			})
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range tc.want {
				if !strings.Contains(got, want) {
					t.Fatalf("reminder is missing %q: %s", want, got)
				}
			}
			for _, absent := range tc.absent {
				if strings.Contains(got, absent) {
					t.Fatalf("reminder unexpectedly contains %q: %s", absent, got)
				}
			}
		})
	}
}
