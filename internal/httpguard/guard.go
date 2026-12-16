package httpguard

import (
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// OriginAllowed accepts the current request host or an explicitly configured
// development origin. Opaque ("null") origins and wildcard entries are denied.
func OriginAllowed(origin, requestHost string, allowed []string) bool {
	origin = strings.TrimSpace(origin)
	if origin == "" || strings.EqualFold(origin, "null") {
		return false
	}

	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.Opaque != "" {
		return false
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return false
	}
	if parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return false
	}

	if requestHost != "" && strings.EqualFold(parsed.Host, requestHost) {
		return true
	}
	for _, candidate := range allowed {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" || candidate == "*" || strings.EqualFold(candidate, "null") {
			continue
		}
		if strings.EqualFold(candidate, origin) {
			return true
		}
	}
	return false
}

// RequestHost returns the public host seen by a trusted local Cloudflare
// Tunnel connector when it supplies X-Forwarded-Host. Forwarded headers from
// non-loopback peers are never trusted.
func RequestHost(r *http.Request) string {
	host := r.Host
	if !isLoopbackPeer(r.RemoteAddr) || strings.TrimSpace(r.Header.Get("CF-Ray")) == "" {
		return host
	}
	forwarded := strings.TrimSpace(r.Header.Get("X-Forwarded-Host"))
	if forwarded == "" || strings.ContainsAny(forwarded, " /\\,") {
		return host
	}
	return forwarded
}

// ClientIP uses Cloudflare's edge-provided address only for a local connector
// carrying a CF-Ray header. Other clients are identified by RemoteAddr.
func ClientIP(r *http.Request) string {
	if isLoopbackPeer(r.RemoteAddr) && strings.TrimSpace(r.Header.Get("CF-Ray")) != "" {
		if forwarded := net.ParseIP(strings.TrimSpace(r.Header.Get("CF-Connecting-IP"))); forwarded != nil {
			return forwarded.String()
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		if ip := net.ParseIP(host); ip != nil {
			return ip.String()
		}
		return host
	}
	if ip := net.ParseIP(r.RemoteAddr); ip != nil {
		return ip.String()
	}
	return r.RemoteAddr
}

func isLoopbackPeer(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

type rateWindow struct {
	start time.Time
	count int
}

// RateLimiter is a bounded in-memory fixed-window limiter for a single process.
type RateLimiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	buckets map[string]rateWindow
}

func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	return &RateLimiter{
		limit:   limit,
		window:  window,
		buckets: make(map[string]rateWindow),
	}
}

// Allow returns whether key may proceed and how long the caller should wait
// before retrying when its window is exhausted.
func (l *RateLimiter) Allow(key string) (bool, time.Duration) {
	if l == nil || l.limit <= 0 || l.window <= 0 {
		return true, 0
	}

	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	entry, exists := l.buckets[key]
	if !exists || now.Sub(entry.start) >= l.window {
		entry = rateWindow{start: now}
	}

	if entry.count >= l.limit {
		return false, l.window - now.Sub(entry.start)
	}

	entry.count++
	l.buckets[key] = entry

	// Keep memory bounded even if an attacker sends requests from many
	// distinct addresses. Expired keys are pruned first; if all entries are
	// fresh, evict the oldest window to enforce the hard cap.
	const maxBuckets = 4096
	if len(l.buckets) > maxBuckets {
		for bucketKey, bucket := range l.buckets {
			if now.Sub(bucket.start) >= l.window {
				delete(l.buckets, bucketKey)
			}
		}
		if len(l.buckets) > maxBuckets {
			var oldestKey string
			var oldestStart time.Time
			for bucketKey, bucket := range l.buckets {
				if oldestKey == "" || bucket.start.Before(oldestStart) {
					oldestKey = bucketKey
					oldestStart = bucket.start
				}
			}
			delete(l.buckets, oldestKey)
		}
	}
	return true, 0
}
