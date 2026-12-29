package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"

	"github.com/abhinavxd/libredesk/internal/linkpreview"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
)

func linkPreviewTestApp(t *testing.T, allowPrivate bool) *App {
	t.Helper()
	app := newValidatorTestApp(t)
	app.linkPreview = linkpreview.New(http.DefaultClient, nil, app.lo, allowPrivate)
	return app
}

func linkPreviewTestRequest(app *App, requestURI string) (*fastglue.Request, *fasthttp.RequestCtx) {
	ctx := &fasthttp.RequestCtx{}
	ctx.Init(&fasthttp.Request{}, nil, nil)
	ctx.Request.Header.SetMethod(http.MethodGet)
	ctx.Request.SetRequestURI(requestURI)
	return &fastglue.Request{RequestCtx: ctx, Context: app}, ctx
}

func TestGetLinkPreviewsLimitsRequestsToEight(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<head><title>Preview</title></head>"))
	}))
	defer server.Close()

	params := url.Values{}
	for i := range 9 {
		params.Add("url", server.URL+"/page-"+string(rune('a'+i)))
	}
	request, ctx := linkPreviewTestRequest(
		linkPreviewTestApp(t, true),
		"/api/v1/link-previews?"+params.Encode(),
	)
	if err := handleGetLinkPreviews(request); err != nil {
		t.Fatal(err)
	}

	var body struct {
		Data struct {
			Previews []linkpreview.Preview `json:"previews"`
		} `json:"data"`
	}
	if err := json.Unmarshal(ctx.Response.Body(), &body); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if len(body.Data.Previews) != 8 || hits.Load() != 8 {
		t.Fatalf("previews = %d, upstream hits = %d; want 8", len(body.Data.Previews), hits.Load())
	}
}

func TestProxyPreviewImageStatusAndHeaders(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/image":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte("\x89PNG\r\n\x1a\nimage"))
		case "/octet-png":
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write([]byte("\x89PNG\r\n\x1a\nattachment bytes"))
		case "/octet-html":
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write([]byte("<html><body>not an image</body></html>"))
		case "/svg":
			w.Header().Set("Content-Type", "image/svg+xml")
			_, _ = w.Write([]byte("<svg></svg>"))
		case "/missing":
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	app := linkPreviewTestApp(t, true)
	tests := []struct {
		name       string
		rawURL     string
		wantStatus int
		wantType   string
	}{
		{"missing query parameter", "", fasthttp.StatusBadRequest, ""},
		{"unsafe scheme", "javascript:alert(1)", fasthttp.StatusBadRequest, ""},
		{"upstream error", server.URL + "/missing", fasthttp.StatusNotFound, ""},
		{"unsupported type", server.URL + "/svg", fasthttp.StatusUnsupportedMediaType, ""},
		{"octet-stream html", server.URL + "/octet-html", fasthttp.StatusUnsupportedMediaType, ""},
		{"success", server.URL + "/image", fasthttp.StatusOK, "image/png"},
		{"octet-stream image", server.URL + "/octet-png", fasthttp.StatusOK, "image/png"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			uri := "/api/v1/link-previews/image"
			if tc.rawURL != "" {
				uri += "?url=" + url.QueryEscape(tc.rawURL)
			}
			request, ctx := linkPreviewTestRequest(app, uri)
			if err := handleProxyPreviewImage(request); err != nil {
				t.Fatal(err)
			}
			if got := ctx.Response.StatusCode(); got != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", got, tc.wantStatus, ctx.Response.Body())
			}
			if tc.wantStatus == fasthttp.StatusOK {
				if got := string(ctx.Response.Header.Peek("X-Content-Type-Options")); got != "nosniff" {
					t.Fatalf("X-Content-Type-Options = %q", got)
				}
				if got := string(ctx.Response.Header.Peek("Referrer-Policy")); got != "no-referrer" {
					t.Fatalf("Referrer-Policy = %q", got)
				}
				if got := string(ctx.Response.Header.ContentType()); got != tc.wantType {
					t.Fatalf("Content-Type = %q, want %q", got, tc.wantType)
				}
				if got := string(ctx.Response.Header.Peek("Content-Disposition")); got != "inline" {
					t.Fatalf("Content-Disposition = %q, want inline", got)
				}
			}
		})
	}
}

func TestGetLinkPreviewsReturnsImageKindForGenericContentType(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write([]byte("\x89PNG\r\n\x1a\nattachment bytes"))
	}))
	defer server.Close()

	request, ctx := linkPreviewTestRequest(
		linkPreviewTestApp(t, true),
		"/api/v1/link-previews?url="+url.QueryEscape(server.URL+"/comment/97debc67-09af-4eab-b26a-6f131e167647"),
	)
	if err := handleGetLinkPreviews(request); err != nil {
		t.Fatal(err)
	}

	var body struct {
		Data struct {
			Previews []linkpreview.Preview `json:"previews"`
		} `json:"data"`
	}
	if err := json.Unmarshal(ctx.Response.Body(), &body); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if len(body.Data.Previews) != 1 || body.Data.Previews[0].Kind != "image" {
		t.Fatalf("previews = %+v, want one image preview", body.Data.Previews)
	}
}
