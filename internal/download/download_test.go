package download

import (
	"context"
	"errors"
	"net"
	"net/http"
	"testing"
)

func TestRetryable(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"network", &net.OpError{Op: "dial", Err: errors.New("connection refused")}, true},
		{"server error", &httpStatusError{URL: "x", Status: http.StatusInternalServerError}, true},
		{"rate limit", &httpStatusError{URL: "x", Status: http.StatusTooManyRequests}, true},
		{"not found", &httpStatusError{URL: "x", Status: http.StatusNotFound}, false},
		{"canceled", context.Canceled, false},
		{"corrupt payload", &transientError{err: errors.New("checksum mismatch")}, true},
	}

	for _, tc := range cases {
		if got := retryable(tc.err); got != tc.want {
			t.Errorf("%s: retryable = %v, want %v", tc.name, got, tc.want)
		}
	}
}
