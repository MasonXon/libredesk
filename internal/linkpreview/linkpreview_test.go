package linkpreview

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/zerodha/logf"
)

func testManager(client *http.Client, rdb *redis.Client, allowPrivate bool) *Manager {
	lo := logf.New(logf.Opts{Writer: io.Discard})
	return New(client, rdb, &lo, allowPrivate)
}

func TestGetFetchesMetadataAndOEmbed(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oembed":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{
				"title":         "oEmbed title",
				"thumbnail_url": "/thumb.jpg",
				"provider_name": "oEmbed provider",
				"html":          "<iframe>not forwarded</iframe>",
			})
		default:
			w.Header().Set("Content-Type", "text/html")
			io.WriteString(w, `<head>
				<meta property="og:description" content="Page description">
				<link rel="alternate" type="application/json+oembed" href="/oembed">
			</head>`)
		}
	}))
	defer server.Close()

	preview, err := testManager(server.Client(), nil, true).Get(context.Background(), server.URL+"/page")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if preview.Title != "oEmbed title" || preview.Description != "Page description" || preview.SiteName != "oEmbed provider" {
		t.Fatalf("preview = %+v", preview)
	}
	if preview.ImageURL != server.URL+"/thumb.jpg" || preview.Provider != "oembed" {
		t.Fatalf("oEmbed fields = %+v", preview)
	}
}

func TestGetCachesSuccessAndFailure(t *testing.T) {
	hits := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, `<head><title>Cached</title></head>`)
	}))
	defer server.Close()

	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()
	manager := testManager(server.Client(), rdb, true)
	ctx := context.Background()

	for range 2 {
		if _, err := manager.Get(ctx, server.URL); err != nil {
			t.Fatalf("Get: %v", err)
		}
	}
	if hits != 1 {
		t.Fatalf("upstream hits = %d, want 1", hits)
	}

	badHits := 0
	badServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		badHits++
		http.Error(w, "bad", http.StatusBadGateway)
	}))
	defer badServer.Close()
	manager = testManager(badServer.Client(), rdb, true)
	for range 2 {
		if _, err := manager.Get(ctx, badServer.URL); err == nil {
			t.Fatal("expected error")
		}
	}
	if badHits != 1 {
		t.Fatalf("failure upstream hits = %d, want 1", badHits)
	}
}

func TestGetManyDeduplicatesAndCapsURLs(t *testing.T) {
	var total atomic.Int32
	var duplicateHits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		total.Add(1)
		if r.URL.Path == "/duplicate" {
			duplicateHits.Add(1)
		}
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, "<head><title>Preview</title></head>")
	}))
	defer server.Close()

	urls := []string{server.URL + "/duplicate", server.URL + "/duplicate"}
	for i := range 9 {
		urls = append(urls, server.URL+"/page-"+string(rune('a'+i)))
	}
	previews := testManager(server.Client(), nil, true).GetMany(context.Background(), urls)
	if len(previews) != maxPreviewsPerCall || total.Load() != maxPreviewsPerCall {
		t.Fatalf("previews = %d, hits = %d; want %d", len(previews), total.Load(), maxPreviewsPerCall)
	}
	if duplicateHits.Load() != 1 {
		t.Fatalf("duplicate hits = %d, want 1", duplicateHits.Load())
	}
}

func TestGetRejectsUnsafeURLsAndRedirectTarget(t *testing.T) {
	manager := testManager(http.DefaultClient, nil, false)
	for _, rawURL := range []string{
		"http://127.0.0.1/",
		"http://169.254.169.254/latest/meta-data",
		"http://user@example.com/",
		"file:///etc/passwd",
	} {
		if _, err := manager.normalizeURL(rawURL); err == nil {
			t.Errorf("normalizeURL(%q) succeeded", rawURL)
		}
	}

	request, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1/private", nil)
	err := manager.client.CheckRedirect(request, []*http.Request{{}})
	if err == nil {
		t.Fatal("redirect to loopback succeeded")
	}
}

func TestGetRejectsNonHTML(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{}`)
	}))
	defer server.Close()
	manager := testManager(server.Client(), nil, false)
	if _, err := manager.Get(context.Background(), server.URL); err == nil {
		t.Fatal("expected non-HTML response to fail")
	}
}

func TestGetReturnsImageKind(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		io.WriteString(w, "\x89PNG\r\n\x1a\n")
	}))
	defer server.Close()
	preview, err := testManager(server.Client(), nil, true).Get(context.Background(), server.URL)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if preview.Kind != "image" {
		t.Fatalf("Kind = %q", preview.Kind)
	}
}

func TestGetUsesTimeoutAndNoCookies(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Errorf("unexpected credential headers: %v", r.Header)
		}
		<-r.Context().Done()
	}))
	defer server.Close()
	client := server.Client()
	client.Jar = &cookieJar{cookies: []*http.Cookie{{Name: "session", Value: "secret"}}}
	manager := testManager(client, nil, true)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := manager.Get(ctx, server.URL); err == nil {
		t.Fatal("expected timeout")
	}
}

type cookieJar struct {
	cookies []*http.Cookie
}

func (j *cookieJar) SetCookies(*url.URL, []*http.Cookie) {}
func (j *cookieJar) Cookies(*url.URL) []*http.Cookie     { return j.cookies }

func TestProxyImage(t *testing.T) {
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 16)...)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write(png)
	}))
	defer server.Close()

	recorder := httptest.NewRecorder()
	status, err := testManager(server.Client(), nil, true).ProxyImage(context.Background(), server.URL, recorder)
	if err != nil || status != http.StatusOK {
		t.Fatalf("ProxyImage = %d, %v", status, err)
	}
	if got := recorder.Header().Get("Content-Type"); got != "image/png" {
		t.Fatalf("Content-Type = %q", got)
	}
	if recorder.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing nosniff header")
	}
	if recorder.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("missing referrer policy")
	}
}

func TestProxyImageRejectsSVGHTMLAndOversize(t *testing.T) {
	cases := []struct {
		name        string
		contentType string
		body        string
		want        int
	}{
		{"svg", "image/svg+xml", `<svg></svg>`, http.StatusUnsupportedMediaType},
		{"html", "image/png", `<html><script></script></html>`, http.StatusUnsupportedMediaType},
		{"octet-stream", "application/octet-stream", "\x89PNG\r\n\x1a\n", http.StatusUnsupportedMediaType},
		{"oversize", "image/png", "\x89PNG\r\n\x1a\n" + strings.Repeat("x", imageBodyLimit+1), http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", tc.contentType)
				io.WriteString(w, tc.body)
			}))
			defer server.Close()
			status, err := testManager(server.Client(), nil, true).ProxyImage(context.Background(), server.URL, httptest.NewRecorder())
			if err == nil || status != tc.want {
				t.Fatalf("ProxyImage = %d, %v; want status %d", status, err, tc.want)
			}
		})
	}
}

func TestProxyImageAllowsAVIF(t *testing.T) {
	avif := append([]byte("\x00\x00\x00\x18ftypavif"), make([]byte, 32)...)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/avif")
		w.Write(avif)
	}))
	defer server.Close()

	status, err := testManager(server.Client(), nil, true).ProxyImage(
		context.Background(),
		server.URL,
		httptest.NewRecorder(),
	)
	if err != nil || status != http.StatusOK {
		t.Fatalf("ProxyImage = %d, %v", status, err)
	}
}

func TestProxyImageUsesSniffedContentType(t *testing.T) {
	webp := append([]byte("RIFF\x00\x00\x00\x00WEBPVP8 "), make([]byte, 20)...)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write(webp)
	}))
	defer server.Close()

	recorder := httptest.NewRecorder()
	status, err := testManager(server.Client(), nil, true).ProxyImage(
		context.Background(),
		server.URL,
		recorder,
	)
	if err != nil || status != http.StatusOK {
		t.Fatalf("ProxyImage = %d, %v", status, err)
	}
	if got := recorder.Header().Get("Content-Type"); got != "image/webp" {
		t.Fatalf("Content-Type = %q, want image/webp", got)
	}
}
