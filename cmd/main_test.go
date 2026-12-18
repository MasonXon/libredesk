package main

import (
	"strings"
	"testing"

	"github.com/valyala/fasthttp"
)

func TestServerHandlerRecoversPanic(t *testing.T) {
	app := newValidatorTestApp(t)
	handler := wrapServerHandler(app, func(*fasthttp.RequestCtx) {
		panic("boom")
	})
	ctx := newServerTestRequest("/")
	handler(ctx)
	if got := ctx.Response.StatusCode(); got != fasthttp.StatusInternalServerError {
		t.Fatalf("status = %d, want %d; body=%s", got, fasthttp.StatusInternalServerError, ctx.Response.Body())
	}
}

func TestServerHandlerRejectsOversizedRequestURI(t *testing.T) {
	app := newValidatorTestApp(t)
	called := false
	handler := wrapServerHandler(app, func(*fasthttp.RequestCtx) {
		called = true
	})
	ctx := newServerTestRequest("/" + strings.Repeat("a", maxRequestURILength))
	handler(ctx)
	if got := ctx.Response.StatusCode(); got != fasthttp.StatusRequestURITooLong {
		t.Fatalf("status = %d, want %d; body=%s", got, fasthttp.StatusRequestURITooLong, ctx.Response.Body())
	}
	if called {
		t.Fatal("handler ran for an oversized request URI")
	}
}

func newServerTestRequest(uri string) *fasthttp.RequestCtx {
	ctx := &fasthttp.RequestCtx{}
	ctx.Init(&fasthttp.Request{}, nil /** remoteAddr **/, nil /** logger **/)
	ctx.Request.Header.SetMethod("GET")
	ctx.Request.SetRequestURI(uri)
	return ctx
}
