package linkpreview

import (
	"net/url"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestExtractPreviewPriorityAndRelativeAssets(t *testing.T) {
	base, _ := url.Parse("https://example.com/news/story")
	body := `<html><head>
<title>Plain title</title>
<meta name="description" content="Plain description">
<meta property="twitter:title" content="Twitter title">
<meta property="twitter:image" content="/twitter.png">
<meta property="og:title" content="OG title">
<meta property="og:description" content="OG description">
<meta property="og:image" content="../images/cover.png">
<meta property="og:site_name" content="Example">
<link rel="icon" href="/favicon.ico">
</head><body><meta property="og:title" content="Late"></body></html>`

	preview := extractPreview(strings.NewReader(body), base)
	if preview.Title != "OG title" || preview.Description != "OG description" || preview.SiteName != "Example" {
		t.Fatalf("unexpected preview: %+v", preview)
	}
	if preview.ImageURL != "https://example.com/images/cover.png" {
		t.Fatalf("ImageURL = %q", preview.ImageURL)
	}
	if preview.FaviconURL != "https://example.com/favicon.ico" {
		t.Fatalf("FaviconURL = %q", preview.FaviconURL)
	}
}

func TestExtractPreviewFallsBackToTwitterAndTruncates(t *testing.T) {
	base, _ := url.Parse("https://example.com/")
	body := `<head><meta name="description" content="` + strings.Repeat("d", 350) + `"><meta name="twitter:title" content="` + strings.Repeat("t", 250) + `"></head>`
	preview := extractPreview(strings.NewReader(body), base)
	if utf8.RuneCountInString(preview.Title) != 200 || utf8.RuneCountInString(preview.Description) != 300 {
		t.Fatalf("lengths = title:%d description:%d", utf8.RuneCountInString(preview.Title), utf8.RuneCountInString(preview.Description))
	}
}

func TestExtractPreviewEmpty(t *testing.T) {
	base, _ := url.Parse("https://example.com/")
	if preview := extractPreview(strings.NewReader(`<html><body>nothing</body></html>`), base); preview != (Preview{}) {
		t.Fatalf("preview = %+v, want zero value", preview)
	}
}

func TestExtractPreviewUnescapesTitle(t *testing.T) {
	base, _ := url.Parse("https://example.com/")
	preview := extractPreview(strings.NewReader(`<head><title>Research &amp; Development</title></head>`), base)
	if preview.Title != "Research & Development" {
		t.Fatalf("Title = %q", preview.Title)
	}
}
