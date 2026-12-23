package linkpreview

import (
	"io"
	"net/url"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
)

type rawPreview struct {
	ogTitle       string
	ogDescription string
	ogImage       string
	ogSiteName    string
	twitterTitle  string
	twitterDesc   string
	twitterImage  string
	title         string
	description   string
	icon          string
	oEmbed        string
}

func extractPreview(r io.Reader, finalURL *url.URL) Preview {
	preview, _ := extractPreviewDocument(r, finalURL)
	return preview
}

func extractPreviewDocument(r io.Reader, finalURL *url.URL) (Preview, string) {
	tokenizer := html.NewTokenizer(r)
	var raw rawPreview
	var title strings.Builder
	inTitle := false

	for {
		tokenType := tokenizer.Next()
		switch tokenType {
		case html.ErrorToken:
			preview := buildPreview(raw, finalURL)
			return preview, resolveOEmbedURL(finalURL, raw.oEmbed)
		case html.TextToken:
			if inTitle {
				title.Write(tokenizer.Text())
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			token := tokenizer.Token()
			switch token.Data {
			case "head":
				continue
			case "body":
				raw.title = title.String()
				preview := buildPreview(raw, finalURL)
				return preview, resolveOEmbedURL(finalURL, raw.oEmbed)
			case "title":
				if !inTitle && raw.title == "" {
					inTitle = tokenType != html.SelfClosingTagToken
				}
			case "meta":
				attrs := attributes(token)
				key := attrs["property"]
				if key == "" {
					key = attrs["name"]
				}
				assignMeta(&raw, key, attrs["content"])
			case "link":
				attrs := attributes(token)
				rel := strings.Fields(strings.ToLower(attrs["rel"]))
				if contains(rel, "icon") && raw.icon == "" {
					raw.icon = attrs["href"]
				}
				if contains(rel, "alternate") && strings.EqualFold(attrs["type"], "application/json+oembed") {
					raw.oEmbed = attrs["href"]
				}
			}
		case html.EndTagToken:
			token := tokenizer.Token()
			switch token.Data {
			case "head":
				raw.title = title.String()
				preview := buildPreview(raw, finalURL)
				return preview, resolveOEmbedURL(finalURL, raw.oEmbed)
			case "title":
				inTitle = false
				if raw.title == "" {
					raw.title = title.String()
				}
			}
		}
	}
}

func assignMeta(raw *rawPreview, key, value string) {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "og:title":
		if raw.ogTitle == "" {
			raw.ogTitle = value
		}
	case "og:description":
		if raw.ogDescription == "" {
			raw.ogDescription = value
		}
	case "og:image", "og:image:url":
		if raw.ogImage == "" {
			raw.ogImage = value
		}
	case "og:site_name":
		if raw.ogSiteName == "" {
			raw.ogSiteName = value
		}
	case "twitter:title":
		if raw.twitterTitle == "" {
			raw.twitterTitle = value
		}
	case "twitter:description":
		if raw.twitterDesc == "" {
			raw.twitterDesc = value
		}
	case "twitter:image", "twitter:image:src":
		if raw.twitterImage == "" {
			raw.twitterImage = value
		}
	case "description":
		if raw.description == "" {
			raw.description = value
		}
	}
}

func buildPreview(raw rawPreview, finalURL *url.URL) Preview {
	title := firstText(200, raw.ogTitle, raw.twitterTitle, raw.title)
	description := firstText(300, raw.ogDescription, raw.twitterDesc, raw.description)
	siteName := truncate(raw.ogSiteName, 200)
	imageURL := firstURL(finalURL, raw.ogImage, raw.twitterImage)
	faviconURL := resolveHTTPURL(finalURL, raw.icon)
	if title == "" && description == "" && siteName == "" && imageURL == "" && faviconURL == "" {
		return Preview{}
	}
	return Preview{
		Title:       title,
		Description: description,
		SiteName:    siteName,
		ImageURL:    imageURL,
		FaviconURL:  faviconURL,
	}
}

func firstText(limit int, values ...string) string {
	for _, value := range values {
		if value = truncate(value, limit); value != "" {
			return value
		}
	}
	return ""
}

func firstURL(base *url.URL, values ...string) string {
	for _, value := range values {
		if resolved := resolveHTTPURL(base, value); resolved != "" {
			return resolved
		}
	}
	return ""
}

func resolveHTTPURL(base *url.URL, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if base != nil {
		parsed = base.ResolveReference(parsed)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return ""
	}
	return parsed.String()
}

func resolveOEmbedURL(base *url.URL, raw string) string {
	return resolveHTTPURL(base, raw)
}

func truncate(value string, limit int) string {
	value = strings.TrimSpace(value)
	if utf8.RuneCountInString(value) <= limit {
		return value
	}
	return strings.TrimSpace(string([]rune(value)[:limit]))
}

func attributes(token html.Token) map[string]string {
	attrs := make(map[string]string, len(token.Attr))
	for _, attr := range token.Attr {
		attrs[strings.ToLower(attr.Key)] = attr.Val
	}
	return attrs
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
