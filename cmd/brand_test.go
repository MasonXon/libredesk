package main

import "testing"

func TestBrandString(t *testing.T) {
	tests := []struct {
		name  string
		brand string
		in    string
		want  string
	}{
		{name: "welcome subject", brand: "CSGHub", in: "Welcome to Libredesk", want: "Welcome to CSGHub"},
		{name: "legacy binary name", brand: "CSGHub", in: "Powered by libredesk", want: "Powered by CSGHub"},
		{name: "no brand mention", brand: "CSGHub", in: "Reset Password", want: "Reset Password"},
		{name: "brand equals upstream", brand: "libredesk", in: "Welcome to Libredesk", want: "Welcome to libredesk"},
		{name: "brand containing upstream name is not rescanned", brand: "LibreDesk Pro", in: "Welcome to Libredesk", want: "Welcome to LibreDesk Pro"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &constants{BrandName: tt.brand}
			if got := c.BrandString(tt.in); got != tt.want {
				t.Errorf("BrandString(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestEmailLogoURL(t *testing.T) {
	tests := []struct {
		name   string
		consts constants
		want   string
	}{
		{
			name:   "configured logo wins",
			consts: constants{AppBaseURL: "https://support.example.com", LogoURL: "https://cdn.example.com/logo.png"},
			want:   "https://cdn.example.com/logo.png",
		},
		{
			name:   "fallback uses bundled asset",
			consts: constants{AppBaseURL: "https://support.example.com/"},
			want:   "https://support.example.com/static/public/launcher-logo.png",
		},
		{
			name:   "fallback without root URL",
			consts: constants{},
			want:   "/static/public/launcher-logo.png",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.consts.EmailLogoURL(); got != tt.want {
				t.Errorf("EmailLogoURL() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestEmailFooterHTML(t *testing.T) {
	tests := []struct {
		name   string
		consts constants
		want   string
	}{
		{
			name:   "empty disables footer",
			consts: constants{BrandName: "CSGHub"},
			want:   "",
		},
		{
			name: "html is inserted as-is",
			consts: constants{
				BrandName:   "CSGHub",
				EmailFooter: `<span>Powered by <a href="https://example.com">CSGHub</a></span>`,
			},
			want: `<span>Powered by <a href="https://example.com">CSGHub</a></span>`,
		},
		{
			name:   "upstream brand is replaced",
			consts: constants{BrandName: "CSGHub", EmailFooter: `<span>Powered by libredesk</span>`},
			want:   `<span>Powered by CSGHub</span>`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(tt.consts.EmailFooterHTML()); got != tt.want {
				t.Errorf("EmailFooterHTML() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLoginFooterHTML(t *testing.T) {
	tests := []struct {
		name   string
		consts constants
		want   string
	}{
		{
			name:   "empty disables footer",
			consts: constants{BrandName: "CSGHub"},
			want:   "",
		},
		{
			name: "html is inserted as-is",
			consts: constants{
				BrandName:   "CSGHub",
				LoginFooter: `<span>Powered by <a href="https://example.com">CSGHub</a></span>`,
			},
			want: `<span>Powered by <a href="https://example.com">CSGHub</a></span>`,
		},
		{
			name:   "upstream brand is replaced",
			consts: constants{BrandName: "CSGHub", LoginFooter: `<span>Powered by libredesk</span>`},
			want:   `<span>Powered by CSGHub</span>`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(tt.consts.LoginFooterHTML()); got != tt.want {
				t.Errorf("LoginFooterHTML() = %q, want %q", got, tt.want)
			}
		})
	}
}
