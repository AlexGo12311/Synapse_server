package httpguard

import (
	"fmt"
	"net/http/httptest"
	"testing"
	"time"
)

func TestOriginAllowed(t *testing.T) {
	allowed := []string{"http://localhost:5500"}

	if !OriginAllowed("https://demo.trycloudflare.com", "demo.trycloudflare.com", allowed) {
		t.Fatal("same public host should be accepted through HTTPS")
	}
	if !OriginAllowed("http://localhost:5500", "127.0.0.1:8080", allowed) {
		t.Fatal("configured development origin should be accepted")
	}
	for _, origin := range []string{"null", "*", "file://", "https://evil.example/path", "https://evil.example"} {
		if OriginAllowed(origin, "demo.trycloudflare.com", allowed) {
			t.Fatalf("origin %q should not be accepted", origin)
		}
	}
}

func TestRateLimiter(t *testing.T) {
	limiter := NewRateLimiter(2, time.Minute)
	if ok, _ := limiter.Allow("client"); !ok {
		t.Fatal("first request should pass")
	}
	if ok, _ := limiter.Allow("client"); !ok {
		t.Fatal("second request should pass")
	}
	if ok, retry := limiter.Allow("client"); ok || retry <= 0 {
		t.Fatal("third request should be limited with a retry duration")
	}
	if ok, _ := limiter.Allow("another-client"); !ok {
		t.Fatal("limits should be isolated by key")
	}
}

func TestCloudflareHeadersTrustedOnlyFromLoopback(t *testing.T) {
	r := httptest.NewRequest("GET", "http://origin.local/", nil)
	r.RemoteAddr = "127.0.0.1:5000"
	r.Header.Set("CF-Ray", "test-ray")
	r.Header.Set("CF-Connecting-IP", "203.0.113.8")
	r.Header.Set("X-Forwarded-Host", "demo.trycloudflare.com")

	if got := ClientIP(r); got != "203.0.113.8" {
		t.Fatalf("ClientIP() = %q, want Cloudflare edge IP", got)
	}
	if got := RequestHost(r); got != "demo.trycloudflare.com" {
		t.Fatalf("RequestHost() = %q, want forwarded public host", got)
	}

	r.RemoteAddr = "198.51.100.9:5000"
	if got := ClientIP(r); got != "198.51.100.9" {
		t.Fatalf("untrusted CF header changed client IP: got %q", got)
	}
	if got := RequestHost(r); got != "origin.local" {
		t.Fatalf("untrusted forwarded host changed request host: got %q", got)
	}
}

func TestRateLimiterBucketCountIsBounded(t *testing.T) {
	limiter := NewRateLimiter(1, time.Hour)
	for i := 0; i < 5000; i++ {
		limiter.Allow(fmt.Sprintf("client-%d", i))
	}
	if got := len(limiter.buckets); got > 4096 {
		t.Fatalf("rate limiter retained %d buckets, want at most 4096", got)
	}
}
