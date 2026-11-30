package integration

import (
	"errors"
	"fmt"
	"net/http"
	"testing"
)

func TestHTTPStatus(t *testing.T) {
	if got := httpStatus(&httpError{StatusCode: http.StatusNotFound}); got != http.StatusNotFound {
		t.Fatalf("httpStatus() = %d, want %d", got, http.StatusNotFound)
	}
	if got := httpStatus(fmt.Errorf("wrapped: %w", &httpError{StatusCode: http.StatusBadGateway})); got != http.StatusBadGateway {
		t.Fatalf("httpStatus(wrapped) = %d, want %d", got, http.StatusBadGateway)
	}
	if got := httpStatus(errors.New("connection reset")); got != 0 {
		t.Fatalf("httpStatus(transport error) = %d, want 0", got)
	}
}

// A create call may fail after GitLab already opened the issue. Only a
// definitive refusal lets the caller drop the claim and try again; everything
// else must stay inconclusive so the next pass adopts the issue first.
func TestGitLabCreateRejected(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{name: "validation error", err: &httpError{StatusCode: http.StatusUnprocessableEntity}, want: true},
		{name: "bad request", err: &httpError{StatusCode: http.StatusBadRequest}, want: true},
		{name: "forbidden", err: &httpError{StatusCode: http.StatusForbidden}, want: true},
		{name: "wrapped validation error", err: fmt.Errorf("creating: %w", &httpError{StatusCode: http.StatusUnprocessableEntity}), want: true},
		{name: "request timeout", err: &httpError{StatusCode: http.StatusRequestTimeout}, want: false},
		{name: "rate limited", err: &httpError{StatusCode: http.StatusTooManyRequests}, want: false},
		{name: "server error", err: &httpError{StatusCode: http.StatusInternalServerError}, want: false},
		{name: "gateway timeout", err: &httpError{StatusCode: http.StatusGatewayTimeout}, want: false},
		{name: "transport failure", err: errors.New("connection reset by peer"), want: false},
		{name: "decoding failure", err: fmt.Errorf("decoding response: %w", errors.New("unexpected end of JSON")), want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := gitlabCreateRejected(tc.err); got != tc.want {
				t.Fatalf("gitlabCreateRejected() = %v, want %v", got, tc.want)
			}
		})
	}
}
