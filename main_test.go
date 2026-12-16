package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestFrontendHandlerServesOnlyWebAssets(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"test.html": "<!doctype html><title>Amini</title>",
		"style.css": "body { color: black; }",
		"app.js":    "console.log('Amini');",
		"main.go":   "package main",
		"chat.db":   "private database",
		".env":      "SECRET_KEY=private",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}

	handler := frontendHandler(root)
	for _, test := range []struct {
		path       string
		wantStatus int
		wantBody   string
	}{
		{path: "/", wantStatus: http.StatusOK, wantBody: "Amini"},
		{path: "/style.css", wantStatus: http.StatusOK, wantBody: "color: black"},
		{path: "/app.js", wantStatus: http.StatusOK, wantBody: "console.log"},
		{path: "/main.go", wantStatus: http.StatusNotFound},
		{path: "/chat.db", wantStatus: http.StatusNotFound},
		{path: "/.env", wantStatus: http.StatusNotFound},
		{path: "/uploads/avatars/image.png", wantStatus: http.StatusNotFound},
	} {
		t.Run(test.path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, test.path, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", rec.Code, test.wantStatus, rec.Body.String())
			}
			if test.wantBody != "" && !contains(rec.Body.String(), test.wantBody) {
				t.Fatalf("response body does not contain %q", test.wantBody)
			}
		})
	}
}

func TestFrontendHandlerRejectsWrites(t *testing.T) {
	handler := frontendHandler(t.TempDir())
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

func contains(value, fragment string) bool {
	for i := 0; i+len(fragment) <= len(value); i++ {
		if value[i:i+len(fragment)] == fragment {
			return true
		}
	}
	return false
}
