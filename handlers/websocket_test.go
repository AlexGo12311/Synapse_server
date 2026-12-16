package handlers

import (
	"net/http/httptest"
	"testing"
)

func TestCheckWebSocketOrigin(t *testing.T) {
	t.Setenv("CORS_ALLOWED_ORIGINS", "")

	sameOrigin := httptest.NewRequest("GET", "https://demo.trycloudflare.com/ws", nil)
	sameOrigin.Host = "demo.trycloudflare.com"
	sameOrigin.Header.Set("Origin", "https://demo.trycloudflare.com")
	if !checkWebSocketOrigin(sameOrigin) {
		t.Fatal("same public HTTPS origin should be accepted")
	}

	foreignOrigin := httptest.NewRequest("GET", "https://demo.trycloudflare.com/ws", nil)
	foreignOrigin.Host = "demo.trycloudflare.com"
	foreignOrigin.Header.Set("Origin", "https://attacker.example")
	if checkWebSocketOrigin(foreignOrigin) {
		t.Fatal("foreign origin should be rejected")
	}

	missingOrigin := httptest.NewRequest("GET", "https://demo.trycloudflare.com/ws", nil)
	if checkWebSocketOrigin(missingOrigin) {
		t.Fatal("missing origin should be rejected for browser websocket endpoint")
	}
}
