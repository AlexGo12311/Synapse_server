package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	"Synapse_server/auth"
	"Synapse_server/database"
	"Synapse_server/handlers"
	"Synapse_server/internal/httpguard"
	"Synapse_server/storage"
)

func configuredOrigins() []string {
	raw := strings.TrimSpace(os.Getenv("CORS_ALLOWED_ORIGINS"))
	if raw == "" {
		raw = "http://localhost:8080,http://127.0.0.1:8080,http://localhost:5500,http://127.0.0.1:5500,http://localhost:3000,http://127.0.0.1:3000"
	}
	var origins []string
	for _, origin := range strings.Split(raw, ",") {
		if origin = strings.TrimSpace(origin); origin != "" && origin != "*" && !strings.EqualFold(origin, "null") {
			origins = append(origins, origin)
		}
	}
	return origins
}

func originAllowed(origin, requestHost string, allowed []string) bool {
	return httpguard.OriginAllowed(origin, requestHost, allowed)
}

func enableCORS(next http.Handler) http.Handler {
	allowed := configuredOrigins()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("X-Frame-Options", "DENY")

		origin := r.Header.Get("Origin")
		if origin != "" {
			if !originAllowed(origin, httpguard.RequestHost(r), allowed) {
				http.Error(w, "Origin not allowed", http.StatusForbidden)
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
		}

		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Max-Age", "600")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func withRateLimit(limiter *httpguard.RateLimiter, bucket string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		allowed, retryAfter := limiter.Allow(httpguard.ClientIP(r) + "|" + bucket)
		if !allowed {
			seconds := int(retryAfter / time.Second)
			if time.Duration(seconds)*time.Second < retryAfter {
				seconds++
			}
			if seconds < 1 {
				seconds = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(seconds))
			http.Error(w, "Too many requests. Please try again later.", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// frontendHandler exposes only web assets from templates/. It deliberately does
// not serve the repository root, uploads/, SQLite files, dotfiles, or Go sources.
func frontendHandler(root string) http.Handler {
	fileServer := http.FileServer(http.Dir(root))
	allowedExtensions := map[string]bool{
		".html": true, ".css": true, ".js": true,
		".svg": true, ".png": true, ".jpg": true, ".jpeg": true, ".webp": true, ".ico": true,
		".woff": true, ".woff2": true, ".ttf": true, ".eot": true,
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		if r.URL.Path == "/" {
			http.ServeFile(w, r, filepath.Join(root, "test.html"))
			return
		}

		cleanPath := path.Clean("/" + r.URL.Path)
		relative := strings.TrimPrefix(cleanPath, "/")
		if relative == "" || !filepath.IsLocal(filepath.FromSlash(relative)) || strings.Contains(relative, "\\") {
			http.NotFound(w, r)
			return
		}
		for _, segment := range strings.Split(relative, "/") {
			if segment == "" || segment == "." || segment == ".." || strings.HasPrefix(segment, ".") {
				http.NotFound(w, r)
				return
			}
		}
		if !allowedExtensions[strings.ToLower(filepath.Ext(relative))] {
			http.NotFound(w, r)
			return
		}

		fullPath := filepath.Join(root, filepath.FromSlash(relative))
		info, err := os.Stat(fullPath)
		if err != nil || !info.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		fileServer.ServeHTTP(w, r)
	})
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	if err := godotenv.Load(); err != nil {
		log.Println(".env not found; using process environment")
	}
	if err := auth.InitSecret(); err != nil {
		return err
	}

	db, err := database.New()
	if err != nil {
		return err
	}
	defer func() {
		if err := db.Close(); err != nil {
			log.Printf("database close: %v", err)
		}
	}()

	store := storage.New(db)
	hub := storage.NewClientsHub()
	api := handlers.NewServer(store, hub)

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	registerLimiter := httpguard.NewRateLimiter(8, time.Minute)
	loginLimiter := httpguard.NewRateLimiter(15, time.Minute)
	mux.Handle("/register", withRateLimit(registerLimiter, "register", http.HandlerFunc(api.Register)))
	mux.Handle("/login", withRateLimit(loginLimiter, "login", http.HandlerFunc(api.Login)))
	mux.HandleFunc("/ws", api.HandleConnections)

	mux.Handle("/history", auth.AuthMiddleware(http.HandlerFunc(api.GetHistory)))
	mux.Handle("/users", auth.AuthMiddleware(http.HandlerFunc(api.GetUsers)))
	mux.Handle("/last-messages", auth.AuthMiddleware(http.HandlerFunc(api.GetLastMessages)))
	mux.Handle("/unread-counts", auth.AuthMiddleware(http.HandlerFunc(api.GetUnreadCounts)))
	mux.Handle("/profile", auth.AuthMiddleware(http.HandlerFunc(api.GetProfile)))
	mux.Handle("/profile/update", auth.AuthMiddleware(http.HandlerFunc(api.UpdateMyProfile)))
	mux.Handle("/profile/avatar", auth.AuthMiddleware(http.HandlerFunc(api.ProfileAvatar)))
	mux.Handle("/uploads/avatars/", auth.AuthMiddleware(http.HandlerFunc(api.ServeAvatarFile)))
	mux.Handle("/chat/wallpaper", auth.AuthMiddleware(http.HandlerFunc(api.ChatWallpaper)))
	mux.Handle("/chat/wallpaper/image", auth.AuthMiddleware(http.HandlerFunc(api.ChatWallpaperImage)))
	mux.Handle("/groups/forward", auth.AuthMiddleware(http.HandlerFunc(api.ForwardGroupMessages)))

	mux.Handle("/groups", auth.AuthMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			api.GetUserGroups(w, r)
		case http.MethodPost:
			api.CreateGroup(w, r)
		default:
			w.Header().Set("Allow", "GET, POST")
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	})))
	mux.Handle("/groups/info", auth.AuthMiddleware(http.HandlerFunc(api.GetGroup)))
	mux.Handle("/groups/history", auth.AuthMiddleware(http.HandlerFunc(api.GetGroupHistory)))
	mux.Handle("/groups/members", auth.AuthMiddleware(http.HandlerFunc(api.AddMember)))
	mux.Handle("/groups/seen", auth.AuthMiddleware(http.HandlerFunc(api.MarkGroupSeen)))
	mux.Handle("/groups/rename", auth.AuthMiddleware(http.HandlerFunc(api.RenameGroup)))
	mux.Handle("/groups/add-members", auth.AuthMiddleware(http.HandlerFunc(api.AddMembersToGroup)))
	mux.Handle("/groups/remove-member", auth.AuthMiddleware(http.HandlerFunc(api.RemoveMemberFromGroup)))
	mux.Handle("/groups/leave", auth.AuthMiddleware(http.HandlerFunc(api.LeaveGroup)))
	mux.Handle("/groups/delete", auth.AuthMiddleware(http.HandlerFunc(api.DeleteGroup)))

	// Root serves the existing frontend while all API and websocket paths above
	// retain their existing endpoints and handlers.
	mux.Handle("/", frontendHandler("templates"))

	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "8080"
	}
	portNumber, err := strconv.Atoi(port)
	if err != nil || portNumber < 1 || portNumber > 65535 {
		return fmt.Errorf("invalid PORT %q: expected a number from 1 to 65535", port)
	}
	host := strings.TrimSpace(os.Getenv("HOST"))
	if host == "" {
		// Quick Tunnel connects to this local-only listener; set HOST=0.0.0.0
		// only when direct LAN access is deliberately required.
		host = "127.0.0.1"
	}
	listenAddr := net.JoinHostPort(host, port)

	generalLimiter := httpguard.NewRateLimiter(300, time.Minute)
	server := &http.Server{
		Addr:              listenAddr,
		Handler:           enableCORS(withRateLimit(generalLimiter, "http", mux)),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
		// WriteTimeout stays unset because /ws upgrades to long-lived connections.
	}

	serverErrors := make(chan error, 1)
	go func() {
		log.Printf("Synapse server listening on %s", listenAddr)
		serverErrors <- server.ListenAndServe()
	}()

	stop, stopCancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopCancel()

	select {
	case err := <-serverErrors:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-stop.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			_ = server.Close()
			return err
		}
		return nil
	}
}
