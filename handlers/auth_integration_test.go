package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"Synapse_server/auth"
	"Synapse_server/database"
	"Synapse_server/storage"
)

func newAuthTestServer(t *testing.T) *Server {
	t.Helper()
	t.Setenv("DB_PATH", filepath.Join(t.TempDir(), "auth-test.db"))
	t.Setenv("SECRET_KEY", strings.Repeat("q", 64))
	if err := auth.InitSecret(); err != nil {
		t.Fatalf("initialize test JWT secret: %v", err)
	}

	db, err := database.New()
	if err != nil {
		t.Fatalf("initialize test database: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close test database: %v", err)
		}
	})
	return NewServer(storage.New(db), storage.NewClientsHub())
}

func TestRegisterLoginAndJWTValidation(t *testing.T) {
	server := newAuthTestServer(t)
	credentials := []byte(`{"username":"demo-tester","password":"test-password-123"}`)

	registerRequest := httptest.NewRequest(http.MethodPost, "/register", bytes.NewReader(credentials))
	registerResponse := httptest.NewRecorder()
	server.Register(registerResponse, registerRequest)
	if registerResponse.Code != http.StatusOK {
		t.Fatalf("register status = %d, want %d; body=%s", registerResponse.Code, http.StatusOK, registerResponse.Body.String())
	}

	loginRequest := httptest.NewRequest(http.MethodPost, "/login", bytes.NewReader(credentials))
	loginResponse := httptest.NewRecorder()
	server.Login(loginResponse, loginRequest)
	if loginResponse.Code != http.StatusOK {
		t.Fatalf("login status = %d, want %d; body=%s", loginResponse.Code, http.StatusOK, loginResponse.Body.String())
	}

	var result struct {
		ID    string `json:"id"`
		Token string `json:"token"`
	}
	if err := json.Unmarshal(loginResponse.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode login response: %v", err)
	}
	if result.ID == "" || result.Token == "" {
		t.Fatal("login response must contain user id and token")
	}
	userID, err := auth.ParseToken(result.Token)
	if err != nil {
		t.Fatalf("parse issued JWT: %v", err)
	}
	if userID != result.ID {
		t.Fatalf("JWT user id = %q, want %q", userID, result.ID)
	}

	wrongPassword := []byte(`{"username":"demo-tester","password":"wrong-password"}`)
	badLoginRequest := httptest.NewRequest(http.MethodPost, "/login", bytes.NewReader(wrongPassword))
	badLoginResponse := httptest.NewRecorder()
	server.Login(badLoginResponse, badLoginRequest)
	if badLoginResponse.Code != http.StatusUnauthorized {
		t.Fatalf("invalid credentials status = %d, want %d", badLoginResponse.Code, http.StatusUnauthorized)
	}
}

func TestAuthHandlersRejectOversizedAndNonPostRequests(t *testing.T) {
	server := newAuthTestServer(t)

	getRequest := httptest.NewRequest(http.MethodGet, "/register", nil)
	getResponse := httptest.NewRecorder()
	server.Register(getResponse, getRequest)
	if getResponse.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /register status = %d, want %d", getResponse.Code, http.StatusMethodNotAllowed)
	}

	largePayload := `{"username":"` + strings.Repeat("x", 9<<10) + `","password":"test"}`
	largeBody := bytes.NewReader([]byte(largePayload))
	largeRequest := httptest.NewRequest(http.MethodPost, "/login", largeBody)
	largeResponse := httptest.NewRecorder()
	server.Login(largeResponse, largeRequest)
	if largeResponse.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized /login status = %d, want %d", largeResponse.Code, http.StatusRequestEntityTooLarge)
	}
}
