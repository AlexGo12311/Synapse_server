package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	"Synapse_server/auth"
	"Synapse_server/database"
	"Synapse_server/handlers"
	"Synapse_server/storage"
)

func configuredOrigins() []string {
	raw := strings.TrimSpace(os.Getenv("CORS_ALLOWED_ORIGINS"))
	if raw == "" {
		raw = "null,http://localhost:8080,http://127.0.0.1:8080,http://localhost:5500,http://127.0.0.1:5500,http://localhost:3000,http://127.0.0.1:3000"
	}
	var origins []string
	for _, origin := range strings.Split(raw, ",") {
		if origin = strings.TrimSpace(origin); origin != "" {
			origins = append(origins, origin)
		}
	}
	return origins
}

func originAllowed(origin string, allowed []string) bool {
	for _, candidate := range allowed {
		if candidate == "*" || strings.EqualFold(candidate, origin) {
			return true
		}
	}
	return false
}

func enableCORS(next http.Handler) http.Handler {
	allowed := configuredOrigins()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			if !originAllowed(origin, allowed) {
				http.Error(w, "Origin not allowed", http.StatusForbidden)
				return
			}
			if len(allowed) == 1 && allowed[0] == "*" {
				w.Header().Set("Access-Control-Allow-Origin", "*")
			} else {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Add("Vary", "Origin")
			}
		}

		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Max-Age", "600")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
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

	mux.HandleFunc("/register", api.Register)
	mux.HandleFunc("/login", api.Login)
	mux.HandleFunc("/ws", api.HandleConnections)

	mux.Handle("/history", auth.AuthMiddleware(http.HandlerFunc(api.GetHistory)))
	mux.Handle("/users", auth.AuthMiddleware(http.HandlerFunc(api.GetUsers)))
	mux.Handle("/last-messages", auth.AuthMiddleware(http.HandlerFunc(api.GetLastMessages)))
	mux.Handle("/unread-counts", auth.AuthMiddleware(http.HandlerFunc(api.GetUnreadCounts)))
	mux.Handle("/profile", auth.AuthMiddleware(http.HandlerFunc(api.GetProfile)))
	mux.Handle("/profile/update", auth.AuthMiddleware(http.HandlerFunc(api.UpdateMyProfile)))
	mux.Handle("/profile/avatar", auth.AuthMiddleware(http.HandlerFunc(api.ProfileAvatar)))
	mux.Handle("/chat/wallpaper", auth.AuthMiddleware(http.HandlerFunc(api.ChatWallpaper)))
	mux.Handle("/groups/forward", auth.AuthMiddleware(http.HandlerFunc(api.ForwardGroupMessages)))

	mux.Handle("/groups", auth.AuthMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			api.GetUserGroups(w, r)
		case http.MethodPost:
			api.CreateGroup(w, r)
		default:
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

	mux.Handle("/uploads/", http.StripPrefix("/uploads/", http.FileServer(http.Dir("uploads"))))

	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "8080"
	}
	server := &http.Server{
		Addr:              ":" + port,
		Handler:           enableCORS(mux),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
		// WriteTimeout stays unset because /ws upgrades to long-lived connections.
	}

	serverErrors := make(chan error, 1)
	go func() {
		log.Printf("Synapse server listening on :%s", port)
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
