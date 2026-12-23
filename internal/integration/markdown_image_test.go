package integration

import (
	"html"
	"strings"
	"testing"
)

// TestMarkdownImagesToHTML covers turning Markdown images into img tags while
// leaving every other link alone.
func TestMarkdownImagesToHTML(t *testing.T) {
	const uploadUUID = "12345678-1234-1234-1234-123456789abc"
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "https image",
			in:   `see ![a screenshot](https://example.com/a.png) here`,
			want: `see <img src="https://example.com/a.png" alt="a screenshot"> here`,
		},
		{
			name: "http image",
			in:   `![logo](http://example.com/logo.svg)`,
			want: `<img src="http://example.com/logo.svg" alt="logo">`,
		},
		{
			name: "app inline upload",
			in:   `![x](/uploads/` + uploadUUID + `)`,
			want: `<img src="/uploads/` + uploadUUID + `" alt="x">`,
		},
		{
			name: "relative image stays markdown text",
			in:   `![x](/uploads/a.png)`,
			want: `![x](/uploads/a.png)`,
		},
		{
			name: "non-uuid inline upload stays markdown text",
			in:   `![x](/uploads/` + uploadUUID + `/extra.png)`,
			want: `![x](/uploads/` + uploadUUID + `/extra.png)`,
		},
		{
			name: "javascript image stays markdown text",
			in:   `![x](javascript:alert(1))`,
			want: `![x](javascript:alert(1))`,
		},
		{
			name: "data image stays markdown text",
			in:   `![x](data:image/png;base64,AAAA)`,
			want: `![x](data:image/png;base64,AAAA)`,
		},
		{
			name: "plain markdown link is untouched",
			in:   `[docs](https://example.com/docs)`,
			want: `[docs](https://example.com/docs)`,
		},
		{
			name: "multiple images",
			in:   `![a](https://example.com/a.png) and ![b](https://example.com/b.png)`,
			want: `<img src="https://example.com/a.png" alt="a"> and <img src="https://example.com/b.png" alt="b">`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := markdownImagesToHTML(tc.in); got != tc.want {
				t.Fatalf("markdownImagesToHTML(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

// TestMarkdownImagesSurviveEscaping covers the import path: bodies are escaped
// first, then images are converted, so embedded HTML cannot slip through.
func TestMarkdownImagesSurviveEscaping(t *testing.T) {
	body := "![shot](https://example.com/a.png)<script>alert(1)</script>"
	got := markdownImagesToHTML(html.EscapeString(body))

	if !strings.Contains(got, `<img src="https://example.com/a.png" alt="shot">`) {
		t.Fatalf("image was not converted: %q", got)
	}
	if strings.Contains(got, "<script>") {
		t.Fatalf("raw HTML from the issue body survived: %q", got)
	}
	if !strings.Contains(got, "&lt;script&gt;") {
		t.Fatalf("the rest of the body is not escaped text: %q", got)
	}
}
