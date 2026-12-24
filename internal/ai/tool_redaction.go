package ai

import (
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/abhinavxd/libredesk/internal/ai/models"
	"github.com/abhinavxd/libredesk/internal/envelope"
	"github.com/abhinavxd/libredesk/internal/redact"
	"github.com/jmoiron/sqlx/types"
)

const (
	maxToolRedactionTerms   = 50
	maxToolRedactionTermLen = 200
)

type toolRedaction struct {
	Enabled bool     `json:"enabled"`
	Preset  string   `json:"preset"`
	Terms   []string `json:"terms"`
}

type rawToolRedaction struct {
	Enabled *bool    `json:"enabled"`
	Preset  string   `json:"preset"`
	Terms   []string `json:"terms"`
}

func defaultToolRedaction() toolRedaction {
	return toolRedaction{Enabled: true, Preset: redact.PresetDefault, Terms: []string{}}
}

// parseToolRedaction parses the stored config for execution. Empty, invalid or
// unknown values fall back to the default so redaction fails closed.
func parseToolRedaction(raw types.JSONText) toolRedaction {
	cfg := defaultToolRedaction()
	if strings.TrimSpace(string(raw)) == "" {
		return cfg
	}
	var in rawToolRedaction
	if err := json.Unmarshal(raw, &in); err != nil {
		return cfg
	}
	if in.Preset != "" {
		if in.Preset != redact.PresetDefault && in.Preset != redact.PresetCredentialsOnly {
			return defaultToolRedaction()
		}
		cfg.Preset = in.Preset
	}
	if in.Enabled != nil {
		cfg.Enabled = *in.Enabled
	}
	terms := cleanRedactionTerms(in.Terms)
	if len(terms) > maxToolRedactionTerms {
		terms = terms[:maxToolRedactionTerms]
	}
	for index, term := range terms {
		if runes := []rune(term); len(runes) > maxToolRedactionTermLen {
			terms[index] = string(runes[:maxToolRedactionTermLen])
		}
	}
	cfg.Terms = terms
	return cfg
}

func (m *Manager) normalizeToolRedaction(t *models.Tool) error {
	if strings.TrimSpace(string(t.Redaction)) == "" {
		t.Redaction = encodeToolRedaction(defaultToolRedaction())
		return nil
	}
	var in rawToolRedaction
	if err := json.Unmarshal(t.Redaction, &in); err != nil {
		return envelope.NewError(envelope.InputError, m.i18n.T("admin.ai.tool.redactionInvalid"), nil)
	}
	cfg := defaultToolRedaction()
	if in.Enabled != nil {
		cfg.Enabled = *in.Enabled
	}
	if in.Preset != "" {
		if in.Preset != redact.PresetDefault && in.Preset != redact.PresetCredentialsOnly {
			return envelope.NewError(envelope.InputError, m.i18n.T("admin.ai.tool.redactionPresetInvalid"), nil)
		}
		cfg.Preset = in.Preset
	}
	cfg.Terms = cleanRedactionTerms(in.Terms)
	if len(cfg.Terms) > maxToolRedactionTerms {
		return envelope.NewError(envelope.InputError, m.i18n.Ts("admin.ai.tool.redactionTermsTooMany", "max", strconv.Itoa(maxToolRedactionTerms)), nil)
	}
	for _, term := range cfg.Terms {
		if utf8.RuneCountInString(term) > maxToolRedactionTermLen {
			return envelope.NewError(envelope.InputError, m.i18n.Ts("admin.ai.tool.redactionTermTooLong", "max", strconv.Itoa(maxToolRedactionTermLen)), nil)
		}
	}
	t.Redaction = encodeToolRedaction(cfg)
	return nil
}

func encodeToolRedaction(cfg toolRedaction) types.JSONText {
	if cfg.Terms == nil {
		cfg.Terms = []string{}
	}
	b, _ := json.Marshal(cfg)
	return types.JSONText(b)
}

func cleanRedactionTerms(terms []string) []string {
	cleaned := make([]string, 0, len(terms))
	for _, term := range terms {
		if term = strings.TrimSpace(term); term != "" {
			cleaned = append(cleaned, term)
		}
	}
	return cleaned
}

func applyToolRedaction(cfg toolRedaction, text string) string {
	if !cfg.Enabled {
		return text
	}
	out, _ := redact.ApplyRules(redact.RulesForPreset(cfg.Preset), text)
	out, _ = redact.ApplyTerms(cfg.Terms, out)
	return out
}
