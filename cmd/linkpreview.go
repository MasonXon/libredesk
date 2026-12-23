package main

import (
	"context"
	"net/http"

	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
)

const maxLinkPreviewURLs = 8

func handleGetLinkPreviews(r *fastglue.Request) error {
	return sendLinkPreviews(r)
}

func handlePortalGetLinkPreviews(r *fastglue.Request) error {
	return sendLinkPreviews(r)
}

func sendLinkPreviews(r *fastglue.Request) error {
	app := r.Context.(*App)
	urls := r.RequestCtx.QueryArgs().PeekMulti("url")
	if len(urls) > maxLinkPreviewURLs {
		urls = urls[:maxLinkPreviewURLs]
	}
	requestURLs := make([]string, 0, len(urls))
	for _, value := range urls {
		requestURLs = append(requestURLs, string(value))
	}
	previews := app.linkPreview.GetMany(context.Background(), requestURLs)
	return r.SendEnvelope(map[string]any{"previews": previews})
}

func handleProxyPreviewImage(r *fastglue.Request) error {
	return proxyPreviewImage(r)
}

func handlePortalProxyPreviewImage(r *fastglue.Request) error {
	return proxyPreviewImage(r)
}

func proxyPreviewImage(r *fastglue.Request) error {
	app := r.Context.(*App)
	rawURL := string(r.RequestCtx.QueryArgs().Peek("url"))
	if rawURL == "" {
		r.RequestCtx.SetStatusCode(fasthttp.StatusBadRequest)
		return nil
	}

	writer := &fastHTTPResponseWriter{ctx: r.RequestCtx, header: make(http.Header)}
	status, err := app.linkPreview.ProxyImage(context.Background(), rawURL, writer)
	if err == nil {
		return nil
	}
	if status != 0 && !writer.wrote {
		r.RequestCtx.SetStatusCode(status)
	}
	return nil
}

type fastHTTPResponseWriter struct {
	ctx    *fasthttp.RequestCtx
	header http.Header
	wrote  bool
}

func (w *fastHTTPResponseWriter) Header() http.Header {
	return w.header
}

func (w *fastHTTPResponseWriter) WriteHeader(statusCode int) {
	if w.wrote {
		return
	}
	for key, values := range w.header {
		for _, value := range values {
			w.ctx.Response.Header.Add(key, value)
		}
	}
	w.ctx.SetStatusCode(statusCode)
	w.wrote = true
}

func (w *fastHTTPResponseWriter) Write(body []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}
	return w.ctx.Write(body)
}
