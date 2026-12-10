package ai

import (
	"strings"
	"testing"
)

func TestNormalizeSubject(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "labels and quotes", in: `Title: "Login fails after password reset"`, want: "Login fails after password reset"},
		{name: "chinese label", in: "标题：无法重置密码。", want: "无法重置密码"},
		{name: "code fence and newlines", in: "```\nPayment webhook\nreturns 500\n```", want: "Payment webhook returns 500"},
		{name: "empty", in: "  \n ", want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := normalizeSubject(tc.in); got != tc.want {
				t.Fatalf("normalizeSubject(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestValidSubjectRewrite(t *testing.T) {
	tests := []struct {
		name      string
		current   string
		raw       string
		want      string
		wantValid bool
	}{
		{name: "accepts a specific title", current: "Help", raw: "Login fails after password reset", want: "Login fails after password reset", wantValid: true},
		{name: "accepts when there is no current subject", raw: "Refund not received for order", want: "Refund not received for order", wantValid: true},
		{name: "accepts chinese title", current: "咨询", raw: "登录后无法重置密码", want: "登录后无法重置密码", wantValid: true},
		{name: "accepts unable to log in", current: "", raw: "Unable to log in after email change", want: "Unable to log in after email change", wantValid: true},
		{name: "rejects keep", current: "Login fails", raw: "KEEP", wantValid: false},
		{name: "rejects unchanged title", current: "Login fails", raw: "login fails", wantValid: false},
		{name: "rejects generic english", current: "", raw: "Help", wantValid: false},
		{name: "rejects generic chinese", current: "", raw: "问题", wantValid: false},
		{name: "rejects too short", current: "", raw: "Hi", wantValid: false},
		{name: "rejects too long", current: "", raw: strings.Repeat("登录失败", 40), wantValid: false},
		{name: "rejects refusal", current: "", raw: "I cannot generate a title from this conversation.", wantValid: false},
		{name: "rejects title with no content", current: "", raw: "--- ???", wantValid: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ValidSubjectRewrite(tc.current, tc.raw)
			if ok != tc.wantValid || got != tc.want {
				t.Fatalf("ValidSubjectRewrite(%q, %q) = (%q, %v), want (%q, %v)", tc.current, tc.raw, got, ok, tc.want, tc.wantValid)
			}
		})
	}
}
