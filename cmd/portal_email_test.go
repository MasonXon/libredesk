package main

import (
	"strings"
	"testing"
)

func TestValidPortalEmail(t *testing.T) {
	tests := []struct {
		name  string
		email string
		want  bool
	}{
		{"normal", "nobody@example.invalid", true},
		{"max local part", strings.Repeat("a", 64) + "@x.invalid", true},
		{"local part too long", strings.Repeat("a", 65) + "@x.invalid", false},
		{"total too long", strings.Repeat("a", 64) + "@" + strings.Repeat("b", 190) + ".invalid", false},
		{"overlong local part", strings.Repeat("a", 4000) + "@x.invalid", false},
		{"no at sign", "nobody", false},
		{"empty domain", "nobody@", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := validPortalEmail(tt.email); got != tt.want {
				t.Errorf("validPortalEmail(%q) = %v, want %v", tt.email, got, tt.want)
			}
		})
	}
}
