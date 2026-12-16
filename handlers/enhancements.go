package handlers

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"Synapse_server/auth"
	"Synapse_server/storage"

	"github.com/google/uuid"
)

const maxWallpaperBytes = 5 << 20

func enhancementUserID(r *http.Request) (string, bool) {
	userID, ok := r.Context().Value(auth.UserContextKey).(string)
	return userID, ok && userID != ""
}

func (s *Server) ChatWallpaper(w http.ResponseWriter, r *http.Request) {
	userID, ok := enhancementUserID(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	switch r.Method {
	case http.MethodGet:
		chatID := strings.TrimSpace(r.URL.Query().Get("chat_id"))
		if chatID == "" {
			http.Error(w, "chat_id required", http.StatusBadRequest)
			return
		}
		s.getChatWallpaper(w, userID, chatID)
	case http.MethodPost:
		s.uploadChatWallpaper(w, r, userID)
	case http.MethodDelete:
		chatID := strings.TrimSpace(r.URL.Query().Get("chat_id"))
		if chatID == "" {
			http.Error(w, "chat_id required", http.StatusBadRequest)
			return
		}
		s.removeChatWallpaper(w, userID, chatID)
	default:
		w.Header().Set("Allow", "GET, POST, DELETE")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) checkChatWallpaperAccess(w http.ResponseWriter, userID, chatID string) bool {
	allowed, err := s.store.CanAccessChat(userID, chatID)
	if err != nil {
		log.Printf("chat wallpaper access check: %v", err)
		http.Error(w, "Unable to verify chat access", http.StatusInternalServerError)
		return false
	}
	if !allowed {
		http.Error(w, "Chat not found or access denied", http.StatusForbidden)
		return false
	}
	return true
}

func (s *Server) getChatWallpaper(w http.ResponseWriter, userID, chatID string) {
	if !s.checkChatWallpaperAccess(w, userID, chatID) {
		return
	}
	wallpaper, err := s.store.GetChatWallpaper(userID, chatID)
	if err != nil {
		http.Error(w, "Failed to load wallpaper", http.StatusInternalServerError)
		return
	}
	writeEnhancementJSON(w, http.StatusOK, map[string]string{"wallpaper": wallpaper})
}

func (s *Server) uploadChatWallpaper(w http.ResponseWriter, r *http.Request, userID string) {
	r.Body = http.MaxBytesReader(w, r.Body, maxWallpaperBytes+(256<<10))
	if err := r.ParseMultipartForm(maxWallpaperBytes); err != nil {
		http.Error(w, "Wallpaper must be an image no larger than 5 MB", http.StatusRequestEntityTooLarge)
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	chatID := strings.TrimSpace(r.FormValue("chat_id"))
	if chatID == "" {
		http.Error(w, "chat_id required", http.StatusBadRequest)
		return
	}
	if !s.checkChatWallpaperAccess(w, userID, chatID) {
		return
	}

	file, _, err := r.FormFile("wallpaper")
	if err != nil {
		http.Error(w, "wallpaper file required", http.StatusBadRequest)
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxWallpaperBytes+1))
	if err != nil {
		http.Error(w, "Failed to read wallpaper", http.StatusBadRequest)
		return
	}
	if len(data) == 0 || len(data) > maxWallpaperBytes {
		http.Error(w, "Wallpaper must be between 1 byte and 5 MB", http.StatusRequestEntityTooLarge)
		return
	}

	contentType := http.DetectContentType(data)
	ext := ""
	switch contentType {
	case "image/jpeg":
		ext = ".jpg"
	case "image/png":
		ext = ".png"
	default:
		http.Error(w, "Only JPEG and PNG wallpapers are supported", http.StatusUnsupportedMediaType)
		return
	}
	config, _, decodeErr := image.DecodeConfig(bytes.NewReader(data))
	if decodeErr != nil || config.Width < 1 || config.Height < 1 || config.Width > 8192 || config.Height > 8192 {
		http.Error(w, "Invalid image dimensions (maximum 8192 × 8192)", http.StatusBadRequest)
		return
	}

	const uploadDir = "uploads/chat-wallpapers"
	if err := os.MkdirAll(uploadDir, 0750); err != nil {
		http.Error(w, "Unable to store wallpaper", http.StatusInternalServerError)
		return
	}
	filename := uuid.NewString() + ext
	diskPath := filepath.Join(uploadDir, filename)
	if err := os.WriteFile(diskPath, data, 0640); err != nil {
		http.Error(w, "Unable to store wallpaper", http.StatusInternalServerError)
		return
	}

	oldWallpaper, _ := s.store.GetChatWallpaper(userID, chatID)
	publicPath := "/" + filepath.ToSlash(filepath.Join(uploadDir, filename))
	if err := s.store.SetChatWallpaper(userID, chatID, publicPath); err != nil {
		_ = os.Remove(diskPath)
		http.Error(w, "Unable to save wallpaper preference", http.StatusInternalServerError)
		return
	}
	removeWallpaperFile(oldWallpaper)
	writeEnhancementJSON(w, http.StatusCreated, map[string]string{"wallpaper": publicPath})
}

func (s *Server) removeChatWallpaper(w http.ResponseWriter, userID, chatID string) {
	if !s.checkChatWallpaperAccess(w, userID, chatID) {
		return
	}
	oldWallpaper, err := s.store.GetChatWallpaper(userID, chatID)
	if err != nil {
		http.Error(w, "Failed to load wallpaper preference", http.StatusInternalServerError)
		return
	}
	if err := s.store.DeleteChatWallpaper(userID, chatID); err != nil {
		http.Error(w, "Failed to remove wallpaper preference", http.StatusInternalServerError)
		return
	}
	removeWallpaperFile(oldWallpaper)
	writeEnhancementJSON(w, http.StatusOK, map[string]string{"wallpaper": ""})
}

func removeWallpaperFile(publicPath string) {
	const prefix = "/uploads/chat-wallpapers/"
	if !strings.HasPrefix(publicPath, prefix) {
		return
	}
	filename := filepath.Base(publicPath)
	if filename == "." || filename == string(filepath.Separator) {
		return
	}
	_ = os.Remove(filepath.Join("uploads", "chat-wallpapers", filename))
}

type forwardGroupRequest struct {
	SourceGroupID string   `json:"source_group_id"`
	MessageID string `json:"message_id"`
	TargetGroupIDs []string `json:"target_group_ids"`
}

func (s *Server) ForwardGroupMessages(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, ok := enhancementUserID(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var req forwardGroupRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}
	req.SourceGroupID = strings.TrimSpace(req.SourceGroupID)
	req.MessageID = strings.TrimSpace(req.MessageID)
	if req.SourceGroupID == "" || req.MessageID == "" || len(req.TargetGroupIDs) == 0 || len(req.TargetGroupIDs) > 20 {
		http.Error(w, "source_group_id, message_id and 1–20 target groups are required", http.StatusBadRequest)
		return
	}

	messages, err := s.store.ForwardGroupMessage(userID, req.SourceGroupID, req.MessageID, req.TargetGroupIDs)
	if errors.Is(err, storage.ErrGroupAccess) {
		http.Error(w, "You must be a member of the source and every destination group", http.StatusForbidden)
		return
	}
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "Source message or group not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, fmt.Sprintf("Unable to forward message: %v", err), http.StatusInternalServerError)
		return
	}

	for _, msg := range messages {
		payload := map[string]any{
			"type": "group_message", "id": msg.ID, "group_id": msg.GroupID,
			"sender": msg.Sender, "username": msg.Username, "data": msg.Data,
			"created_at": msg.CreatedAt, "status": msg.Status,
			"forwarded_from": msg.ForwardedFrom,
			"forwarded_from_group": msg.ForwardedFromGroup,
		}
		s.hub.Mutex.Lock()
		for memberID := range s.hub.Groups[msg.GroupID] {
			if client, exists := s.hub.Clients[memberID]; exists {
				if err := client.WriteJSON(payload); err != nil {
					log.Printf("forward broadcast to %s: %v", memberID, err)
				}
			}
		}
		s.hub.Mutex.Unlock()
	}
	writeEnhancementJSON(w, http.StatusCreated, map[string]any{"messages": messages})
}

func writeEnhancementJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

// ChatWallpaperImage returns the current user's selected wallpaper only after
// verifying both chat membership and the exact file stored for that chat.
func (s *Server) ChatWallpaperImage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, ok := enhancementUserID(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	chatID := strings.TrimSpace(r.URL.Query().Get("chat_id"))
	if chatID == "" {
		http.Error(w, "chat_id required", http.StatusBadRequest)
		return
	}
	if !s.checkChatWallpaperAccess(w, userID, chatID) {
		return
	}

	publicPath, err := s.store.GetChatWallpaper(userID, chatID)
	if err != nil || !strings.HasPrefix(publicPath, "/uploads/chat-wallpapers/") {
		http.NotFound(w, r)
		return
	}
	name := strings.TrimPrefix(publicPath, "/uploads/chat-wallpapers/")
	if name == "" || filepath.Base(name) != name {
		http.NotFound(w, r)
		return
	}
	ext := strings.ToLower(filepath.Ext(name))
	if ext != ".jpg" && ext != ".jpeg" && ext != ".png" {
		http.NotFound(w, r)
		return
	}
	if _, err := uuid.Parse(strings.TrimSuffix(name, ext)); err != nil {
		http.NotFound(w, r)
		return
	}

	diskPath := filepath.Join("uploads", "chat-wallpapers", name)
	info, err := os.Stat(diskPath)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxWallpaperBytes {
		http.NotFound(w, r)
		return
	}
	file, err := os.Open(diskPath)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()

	contentType := "image/jpeg"
	if ext == ".png" {
		contentType = "image/png"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, name, info.ModTime(), file)
}
