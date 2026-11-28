package client

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func shortRetryPolicy() RetryPolicy {
	return RetryPolicy{
		RetryMax:     4,
		RetryWaitMin: 5 * time.Millisecond,
		RetryWaitMax: 50 * time.Millisecond,
	}
}

func writeOrgOK(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"id":   "org_1",
		"name": "Acme",
		"slug": "acme",
	})
}

func TestClientRetries429WithRetryAfter(t *testing.T) {
	t.Parallel()

	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		if n == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		writeOrgOK(w)
	}))
	t.Cleanup(server.Close)

	c := New(server.URL, "test-token",
		WithRetryPolicy(shortRetryPolicy()),
		WithRateLimit(0),
	)

	start := time.Now()
	org, err := c.GetOrganization(context.Background())
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("GetOrganization: %v", err)
	}
	if org.ID != "org_1" {
		t.Fatalf("org.ID = %q", org.ID)
	}
	if got := attempts.Load(); got < 2 {
		t.Fatalf("attempts = %d, want at least 2", got)
	}
	if elapsed < 900*time.Millisecond {
		t.Fatalf("elapsed = %v, want >= 900ms to honour Retry-After", elapsed)
	}
}

func TestClientRetries503(t *testing.T) {
	t.Parallel()

	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		if n == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		writeOrgOK(w)
	}))
	t.Cleanup(server.Close)

	c := New(server.URL, "test-token",
		WithRetryPolicy(shortRetryPolicy()),
		WithRateLimit(0),
	)

	org, err := c.GetOrganization(context.Background())
	if err != nil {
		t.Fatalf("GetOrganization: %v", err)
	}
	if org.ID != "org_1" {
		t.Fatalf("org.ID = %q", org.ID)
	}
	if got := attempts.Load(); got < 2 {
		t.Fatalf("attempts = %d, want at least 2", got)
	}
}

func TestClientDoesNotRetry400(t *testing.T) {
	t.Parallel()

	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"title":  "Bad Request",
			"status": 400,
			"code":   "bad_request",
			"detail": "invalid",
		})
	}))
	t.Cleanup(server.Close)

	c := New(server.URL, "test-token",
		WithRetryPolicy(shortRetryPolicy()),
		WithRateLimit(0),
	)

	_, err := c.GetOrganization(context.Background())
	if err == nil {
		t.Fatal("expected error")
	}
	var problem *ProblemError
	if !errors.As(err, &problem) {
		t.Fatalf("err = %v, want ProblemError", err)
	}
	if problem.Status != 400 {
		t.Fatalf("status = %d, want 400", problem.Status)
	}
	if got := attempts.Load(); got != 1 {
		t.Fatalf("attempts = %d, want 1 (no retry)", got)
	}
}

func TestClientRetriesTransportError(t *testing.T) {
	t.Parallel()

	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		if n == 1 {
			hj, ok := w.(http.Hijacker)
			if !ok {
				t.Fatal("hijacking not supported")
			}
			conn, _, err := hj.Hijack()
			if err != nil {
				t.Fatalf("Hijack: %v", err)
			}
			_ = conn.Close()
			return
		}
		writeOrgOK(w)
	}))
	t.Cleanup(server.Close)

	c := New(server.URL, "test-token",
		WithRetryPolicy(shortRetryPolicy()),
		WithRateLimit(0),
	)

	org, err := c.GetOrganization(context.Background())
	if err != nil {
		t.Fatalf("GetOrganization: %v", err)
	}
	if org.ID != "org_1" {
		t.Fatalf("org.ID = %q", org.ID)
	}
	if got := attempts.Load(); got < 2 {
		t.Fatalf("attempts = %d, want at least 2", got)
	}
}

func TestClientRateLimiterPacesRequests(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeOrgOK(w)
	}))
	t.Cleanup(server.Close)

	// 60/min => 1 token/sec; burst is 3, so the 4th request must wait ~1s.
	c := New(server.URL, "test-token",
		WithRetryPolicy(RetryPolicy{RetryMax: 0, RetryWaitMin: time.Millisecond, RetryWaitMax: time.Millisecond}),
		WithRateLimit(60),
	)

	start := time.Now()
	for i := 0; i < 4; i++ {
		if _, err := c.GetOrganization(context.Background()); err != nil {
			t.Fatalf("GetOrganization #%d: %v", i+1, err)
		}
	}
	elapsed := time.Since(start)
	if elapsed < 900*time.Millisecond {
		t.Fatalf("elapsed = %v, want >= 900ms for rate limiter pacing", elapsed)
	}
}
