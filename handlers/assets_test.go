package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAvatarFileRequiresAuthentication(t *testing.T) {
	server := &Server{}
	request := httptest.NewRequest(http.MethodGet, "/uploads/avatars/00000000-0000-4000-8000-000000000000.png", nil)
	response := httptest.NewRecorder()

	server.ServeAvatarFile(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}

func TestWallpaperImageRequiresAuthentication(t *testing.T) {
	server := &Server{}
	request := httptest.NewRequest(http.MethodGet, "/chat/wallpaper/image?chat_id=demo", nil)
	response := httptest.NewRecorder()

	server.ChatWallpaperImage(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}
