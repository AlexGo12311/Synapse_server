package handlers

import (
	"bytes"
	"encoding/json"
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

	"github.com/google/uuid"
)

const maxAvatarBytes = 4 << 20

type UpdateProfileRequest struct {
	Bio          string  `json:"bio"`
	Location     string  `json:"location"`
	Birthday     string  `json:"birthday"`
	ProfileColor string  `json:"profile_color"`
	Latitude     float64 `json:"latitude"`
	Longitude    float64 `json:"longitude"`
}

func profileUserID(r *http.Request) (string, bool) {
	userID, ok := r.Context().Value(auth.UserContextKey).(string)
	return userID, ok && userID != ""
}

// GetProfile returns the public profile and avatar URL for any authenticated viewer.
func (s *Server) GetProfile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if _, ok := profileUserID(r); !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	targetID := strings.TrimSpace(r.URL.Query().Get("user_id"))
	if targetID == "" {
		http.Error(w, "user_id required", http.StatusBadRequest)
		return
	}

	profile, err := s.store.GetProfile(targetID)
	if err != nil {
		http.Error(w, "User not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(profile)
}

// UpdateMyProfile updates the authenticated user's text profile fields.
func (s *Server) UpdateMyProfile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodPut {
		w.Header().Set("Allow", "POST, PUT")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, ok := profileUserID(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	var req UpdateProfileRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&req); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}
	if err := s.store.UpdateProfile(userID, req.Bio, req.Location, req.Birthday, req.ProfileColor, req.Latitude, req.Longitude); err != nil {
		http.Error(w, "Failed to update profile", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

// ProfileAvatar uploads or removes the current user's public profile photo.
func (s *Server) ProfileAvatar(w http.ResponseWriter, r *http.Request) {
	userID, ok := profileUserID(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	switch r.Method {
	case http.MethodPost:
		s.uploadProfileAvatar(w, r, userID)
	case http.MethodDelete:
		s.removeProfileAvatar(w, userID)
	default:
		w.Header().Set("Allow", "POST, DELETE")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) uploadProfileAvatar(w http.ResponseWriter, r *http.Request, userID string) {
	r.Body = http.MaxBytesReader(w, r.Body, maxAvatarBytes+(128<<10))
	if err := r.ParseMultipartForm(maxAvatarBytes); err != nil {
		http.Error(w, "Avatar must be an image no larger than 4 MB", http.StatusRequestEntityTooLarge)
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, _, err := r.FormFile("avatar")
	if err != nil {
		http.Error(w, "avatar file required", http.StatusBadRequest)
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxAvatarBytes+1))
	if err != nil || len(data) == 0 || len(data) > maxAvatarBytes {
		http.Error(w, "Avatar must be between 1 byte and 4 MB", http.StatusRequestEntityTooLarge)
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
		http.Error(w, "Only JPEG and PNG avatars are supported", http.StatusUnsupportedMediaType)
		return
	}
	config, _, decodeErr := image.DecodeConfig(bytes.NewReader(data))
	if decodeErr != nil || config.Width < 1 || config.Height < 1 || config.Width > 4096 || config.Height > 4096 {
		http.Error(w, "Invalid avatar dimensions (maximum 4096 × 4096)", http.StatusBadRequest)
		return
	}

	const uploadDir = "uploads/avatars"
	if err := os.MkdirAll(uploadDir, 0750); err != nil {
		http.Error(w, "Unable to store avatar", http.StatusInternalServerError)
		return
	}
	filename := uuid.NewString() + ext
	diskPath := filepath.Join(uploadDir, filename)
	if err := os.WriteFile(diskPath, data, 0640); err != nil {
		http.Error(w, "Unable to store avatar", http.StatusInternalServerError)
		return
	}

	oldAvatar, err := s.store.GetAvatarURL(userID)
	if err != nil {
		_ = os.Remove(diskPath)
		http.Error(w, "Unable to load current avatar", http.StatusInternalServerError)
		return
	}
	avatarURL := "/" + filepath.ToSlash(filepath.Join(uploadDir, filename))
	if err := s.store.SetAvatarURL(userID, avatarURL); err != nil {
		_ = os.Remove(diskPath)
		http.Error(w, "Unable to save avatar", http.StatusInternalServerError)
		return
	}
	removeAvatarFile(oldAvatar)
	s.broadcastAvatarUpdate(userID, avatarURL)
	writeEnhancementJSON(w, http.StatusCreated, map[string]string{"avatar_url": avatarURL})
}

func (s *Server) removeProfileAvatar(w http.ResponseWriter, userID string) {
	oldAvatar, err := s.store.GetAvatarURL(userID)
	if err != nil {
		http.Error(w, "Unable to load current avatar", http.StatusInternalServerError)
		return
	}
	if err := s.store.SetAvatarURL(userID, ""); err != nil {
		http.Error(w, "Unable to remove avatar", http.StatusInternalServerError)
		return
	}
	removeAvatarFile(oldAvatar)
	s.broadcastAvatarUpdate(userID, "")
	writeEnhancementJSON(w, http.StatusOK, map[string]string{"avatar_url": ""})
}

func removeAvatarFile(publicPath string) {
	const prefix = "/uploads/avatars/"
	if !strings.HasPrefix(publicPath, prefix) {
		return
	}
	filename := filepath.Base(publicPath)
	if filename == "." || filename == string(filepath.Separator) {
		return
	}
	_ = os.Remove(filepath.Join("uploads", "avatars", filename))
}

func (s *Server) broadcastAvatarUpdate(userID, avatarURL string) {
	username, _ := s.store.GetUserByID(userID)
	s.hub.Mutex.Lock()
	defer s.hub.Mutex.Unlock()
	for id, client := range s.hub.Clients {
		if id == userID {
			continue
		}
		if err := client.WriteJSON(map[string]any{
			"type": "profile_avatar",
			"user_id": userID,
			"username": username,
			"avatar_url": avatarURL,
		}); err != nil {
			log.Printf("avatar update broadcast to %s: %v", id, err)
		}
	}
}
 
// ServeAvatarFile serves only UUID-named profile images and requires a valid
// logged-in session. It does not expose the uploads directory or list files.
func (s *Server) ServeAvatarFile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if _, ok := profileUserID(r); !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	const prefix = "/uploads/avatars/"
	name := strings.TrimPrefix(r.URL.Path, prefix)
	if name == r.URL.Path || name == "" || filepath.Base(name) != name {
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

	diskPath := filepath.Join("uploads", "avatars", name)
	info, err := os.Stat(diskPath)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxAvatarBytes {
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
	w.Header().Set("Cache-Control", "private, max-age=300")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, name, info.ModTime(), file)
}
