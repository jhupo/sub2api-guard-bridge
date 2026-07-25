package server

import (
	"log"
	"net/http"
	"time"

	"sub2api-guard-bridge/internal/config"
	"sub2api-guard-bridge/internal/handlers"
	appruntime "sub2api-guard-bridge/internal/runtime"
)

func New(cfg config.Config, app *appruntime.App) *http.Server {
	api := handlers.NewAPI(app)
	mux := http.NewServeMux()

	mux.HandleFunc("/healthz", api.Healthz)
	mux.HandleFunc("/readyz", api.Healthz)
	mux.HandleFunc("/v1/models", api.Models)
	mux.HandleFunc("/v1/chat/completions", api.ChatCompletions)
	mux.HandleFunc("/v1/moderations", api.Moderations)

	mux.HandleFunc("/admin/api/metrics", api.AdminMetrics)
	mux.HandleFunc("/admin/api/config", api.AdminConfig)
	mux.HandleFunc("/admin/api/events", api.AdminEvents)
	mux.HandleFunc("/admin/logout", api.AdminLogout)
	mux.HandleFunc("/admin", api.AdminPage)
	mux.HandleFunc("/admin/", api.AdminPage)

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/admin", http.StatusFound)
			return
		}
		http.NotFound(w, r)
	})

	// Keep server write timeout tight and aligned with configured upstream timeout.
	writeTO := cfg.UpstreamTimeout + 500*time.Millisecond
	if writeTO < 3*time.Second {
		writeTO = 3 * time.Second
	}
	// hard cap for safety; sub2api node max is 30s
	if writeTO > 31*time.Second {
		writeTO = 31 * time.Second
	}

	log.Printf("routes ready; upstream_timeout=%s write_timeout=%s", cfg.UpstreamTimeout, writeTO)
	return &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           withRecover(mux),
		ReadHeaderTimeout: 2 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      writeTO,
		IdleTimeout:       30 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
}

func withRecover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic: %v path=%s", rec, r.URL.Path)
				http.Error(w, "internal error", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}