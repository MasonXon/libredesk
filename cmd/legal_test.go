package main

import "testing"

func TestLegalRef(t *testing.T) {
	tests := []struct {
		name    string
		version string
		want    string
	}{
		{"release candidate", "v2.11.0-rc.2", "v2.11.0-rc.2"},
		{"release", "v2.11.0", "v2.11.0"},
		{"unknown version", "unknown-version", "main"},
		{"dev", "dev", "main"},
		{"vnext", "vnext", "main"},
		{"v-dev", "v-dev", "main"},
		{"empty", "", "main"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := legalRef(tt.version); got != tt.want {
				t.Fatalf("legalRef(%q) = %q, want %q", tt.version, got, tt.want)
			}
		})
	}
}

func TestLegalURLs(t *testing.T) {
	tests := []struct {
		name string
		got  string
		want string
	}{
		{"source", sourceURL(), legalRepoURL + "/tree/main"},
		{"license", licenseURL(), legalRepoURL + "/blob/main/LICENSE"},
		{"notice", noticeURL(), legalRepoURL + "/blob/main/NOTICE"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Fatalf("%s URL = %q, want %q", tt.name, tt.got, tt.want)
			}
		})
	}
}
