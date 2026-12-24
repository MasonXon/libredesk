package ai

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/abhinavxd/libredesk/internal/ai/models"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/testutil"
	"github.com/jmoiron/sqlx/types"
	"github.com/zerodha/logf"
)

func newRedactionTestManager(t *testing.T) *Manager {
	t.Helper()
	lo := logf.New(logf.Opts{})
	return &Manager{lo: &lo, i18n: testutil.NewI18n(t)}
}

func TestParseToolRedaction(t *testing.T) {
	defaults := defaultToolRedaction()
	tests := []struct {
		name string
		raw  string
		want toolRedaction
	}{
		{"empty", "", defaults},
		{"blank", "   ", defaults},
		{"invalid json", "not json", defaults},
		{"unknown preset", `{"enabled":false,"preset":"bogus","terms":["x"]}`, defaults},
		{"empty object", `{}`, defaults},
		{"disabled", `{"enabled":false,"preset":"credentials_only","terms":["Acme"]}`, toolRedaction{Enabled: false, Preset: "credentials_only", Terms: []string{"Acme"}}},
		{"trims terms", `{"enabled":true,"preset":"default","terms":[" Foo ","","  ","Bar"]}`, toolRedaction{Enabled: true, Preset: "default", Terms: []string{"Foo", "Bar"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseToolRedaction(types.JSONText(tt.raw))
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("parseToolRedaction(%q) = %+v, want %+v", tt.raw, got, tt.want)
			}
		})
	}
}

func TestParseToolRedactionLimitsTerms(t *testing.T) {
	terms := make([]string, maxToolRedactionTerms+10)
	for index := range terms {
		terms[index] = fmt.Sprintf("term-%02d", index)
	}
	terms[0] = strings.Repeat("敏", maxToolRedactionTermLen+5)
	raw, err := json.Marshal(map[string]any{"enabled": true, "preset": "default", "terms": terms})
	if err != nil {
		t.Fatal(err)
	}

	got := parseToolRedaction(types.JSONText(raw))
	if len(got.Terms) != maxToolRedactionTerms {
		t.Fatalf("term count = %d, want %d", len(got.Terms), maxToolRedactionTerms)
	}
	if got.Terms[0] != strings.Repeat("敏", maxToolRedactionTermLen) {
		t.Fatalf("first term length = %d runes, want %d", len([]rune(got.Terms[0])), maxToolRedactionTermLen)
	}
	if got.Terms[1] != "term-01" || got.Terms[maxToolRedactionTerms-1] != "term-49" {
		t.Fatalf("term order changed: first=%q last=%q", got.Terms[1], got.Terms[maxToolRedactionTerms-1])
	}
}

func TestNormalizeToolRedaction(t *testing.T) {
	m := newRedactionTestManager(t)
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{"empty", "", `{"enabled":true,"preset":"default","terms":[]}`},
		{"blank", "  ", `{"enabled":true,"preset":"default","terms":[]}`},
		{"empty object", `{}`, `{"enabled":true,"preset":"default","terms":[]}`},
		{"disabled", `{"enabled":false}`, `{"enabled":false,"preset":"default","terms":[]}`},
		{"credentials only", `{"preset":"credentials_only"}`, `{"enabled":true,"preset":"credentials_only","terms":[]}`},
		{"terms", `{"terms":[" Acme ",""," preprod "]}`, `{"enabled":true,"preset":"default","terms":["Acme","preprod"]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tool := &models.Tool{Redaction: types.JSONText(tt.raw)}
			if err := m.normalizeToolRedaction(tool); err != nil {
				t.Fatalf("normalizeToolRedaction: %v", err)
			}
			if string(tool.Redaction) != tt.want {
				t.Fatalf("canonical redaction = %s, want %s", tool.Redaction, tt.want)
			}
		})
	}
}

func TestNormalizeToolRedactionRejectsInvalid(t *testing.T) {
	m := newRedactionTestManager(t)
	tooMany := make([]string, maxToolRedactionTerms+1)
	for index := range tooMany {
		tooMany[index] = "term"
	}
	tooManyJSON, err := json.Marshal(tooMany)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name     string
		raw      string
		contains string
	}{
		{"invalid json", "not json", "Invalid redaction settings."},
		{"unknown preset", `{"preset":"bogus"}`, "Choose a valid redaction preset."},
		{"too many terms", `{"terms":` + string(tooManyJSON) + `}`, "At most 50 sensitive terms"},
		{"term too long", `{"terms":["` + strings.Repeat("a", maxToolRedactionTermLen+1) + `"]}`, "at most 200 characters"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tool := &models.Tool{Redaction: types.JSONText(tt.raw)}
			err := m.normalizeToolRedaction(tool)
			e, ok := err.(envelope.Error)
			if !ok || e.ErrorType != envelope.InputError {
				t.Fatalf("error = %#v, want InputError", err)
			}
			if !strings.Contains(e.Message, tt.contains) {
				t.Fatalf("error message = %q, want %q", e.Message, tt.contains)
			}
		})
	}
}

func TestNormalizeToolRedactionBoundaries(t *testing.T) {
	m := newRedactionTestManager(t)
	terms := make([]string, maxToolRedactionTerms)
	for index := range terms {
		terms[index] = strings.Repeat("敏", maxToolRedactionTermLen)
	}
	raw, err := json.Marshal(map[string]any{"terms": terms})
	if err != nil {
		t.Fatal(err)
	}
	tool := &models.Tool{Redaction: types.JSONText(raw)}
	if err := m.normalizeToolRedaction(tool); err != nil {
		t.Fatalf("normalizeToolRedaction: %v", err)
	}
	parsed := parseToolRedaction(tool.Redaction)
	if len(parsed.Terms) != maxToolRedactionTerms || len([]rune(parsed.Terms[0])) != maxToolRedactionTermLen {
		t.Fatalf("boundary terms changed: count=%d runes=%d", len(parsed.Terms), len([]rune(parsed.Terms[0])))
	}
}

func TestApplyToolRedaction(t *testing.T) {
	const text = "Authorization: Bearer abc123 alice@example.com 10.0.0.1 acme corp"
	tests := []struct {
		name string
		cfg  toolRedaction
		want string
	}{
		{"disabled", toolRedaction{Enabled: false, Preset: "default"}, text},
		{"default", defaultToolRedaction(), "Authorization: [已脱敏] [邮箱已脱敏] [IP已脱敏] acme corp"},
		{"credentials only", toolRedaction{Enabled: true, Preset: "credentials_only"}, "Authorization: [已脱敏] alice@example.com 10.0.0.1 acme corp"},
		{"unknown preset", toolRedaction{Enabled: true, Preset: "bogus"}, "Authorization: [已脱敏] [邮箱已脱敏] [IP已脱敏] acme corp"},
		{"terms", toolRedaction{Enabled: true, Preset: "credentials_only", Terms: []string{"Acme Corp"}}, "Authorization: [已脱敏] alice@example.com 10.0.0.1 [信息已脱敏]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := applyToolRedaction(tt.cfg, text); got != tt.want {
				t.Fatalf("applyToolRedaction = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestValidateToolInputRedaction(t *testing.T) {
	m := newRedactionTestManager(t)
	base := func() *models.Tool {
		return &models.Tool{Name: "get_order", URL: "https://api.example.com/order", Method: "GET", Parameters: types.JSONText(`{}`)}
	}

	valid := base()
	if err := m.validateToolInput(valid); err != nil {
		t.Fatalf("validateToolInput: %v", err)
	}
	if string(valid.Redaction) != `{"enabled":true,"preset":"default","terms":[]}` {
		t.Fatalf("empty redaction normalized to %s", valid.Redaction)
	}

	for _, raw := range []string{"not json", `{"preset":"bogus"}`, `{"terms":["` + strings.Repeat("a", 201) + `"]}`} {
		tool := base()
		tool.Redaction = types.JSONText(raw)
		err := m.validateToolInput(tool)
		e, ok := err.(envelope.Error)
		if !ok || e.ErrorType != envelope.InputError {
			t.Fatalf("validateToolInput(%s) = %#v, want InputError", raw, err)
		}
	}
}
