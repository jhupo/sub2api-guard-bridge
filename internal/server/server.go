package server

import (
	"log"
	"net/http"
	"strings"
	"time"

	"sub2api-guard-bridge/internal/config"
	"sub2api-guard-bridge/internal/handlers"
	appruntime "sub2api-guard-bridge/internal/runtime"
	"sub2api-guard-bridge/internal/web"
)

func New(cfg config.Config, app *appruntime.App) *http.Server {
	api := handlers.NewAPI(app)
	mux := http.NewServeMux()

	// guard API (called by sub2api)
	mux.HandleFunc("/healthz", api.Healthz)
	mux.HandleFunc("/readyz", api.Healthz)
	mux.HandleFunc("/v1/models", api.Models)
	mux.HandleFunc("/v1/chat/completions", api.ChatCompletions)
	mux.HandleFunc("/v1/moderations", api.Moderations)

	// admin API (called by the SPA)
	mux.HandleFunc("/admin/api/login", api.AdminLogin)
	mux.HandleFunc("/admin/api/logout", api.AdminLogout)
	mux.HandleFunc("/admin/api/session", api.AdminSession)
	mux.HandleFunc("/admin/api/metrics", api.AdminMetrics)
	mux.HandleFunc("/admin/api/stats", api.AdminStats)
	mux.HandleFunc("/admin/api/config", api.AdminConfig)
	mux.HandleFunc("/admin/api/events", api.AdminEvents)

	// admin SPA (static assets + history fallback)
	mux.Handle("/admin", http.RedirectHandler("/admin/", http.StatusFound))
	mux.Handle("/admin/", web.SPAHandler("/admin/"))

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/admin/", http.StatusFound)
			return
		}
		http.NotFound(w, r)
	})

	// Must cover the worst validated handler budget: queue_wait_ms (<=30s)
	// + upstream_timeout_ms (<=30s) + headroom to serialize the response.
	// WriteTimeout spans the whole handler, not just the write.
	const writeTO = 65 * time.Second

	log.Printf("routes ready; upstream_timeout=%s write_timeout=%s", cfg.UpstreamTimeout, writeTO)
	return &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           withSecurityHeaders(web.InlineScriptHashes())(withRecover(mux)),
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

// withSecurityHeaders hardens the admin SPA: the CSP allows only same-origin
// assets (the bundle is self-hosted, no CDN) plus the exact hashes of the SPA's
// own inline bootstrap scripts, and framing is denied so the admin UI cannot be
// clickjacked. Passing the hashes keeps script-src strict — no 'unsafe-inline'.
func withSecurityHeaders(scriptHashes []string) func(http.Handler) http.Handler {
	scriptSrc := "'self'"
	if len(scriptHashes) > 0 {
		scriptSrc += " " + strings.Join(scriptHashes, " ")
	}
	csp := "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; " +
		"script-src " + scriptSrc + "; connect-src 'self'; font-src 'self' data:; " +
		"object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'"
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("Referrer-Policy", "no-referrer")
			h.Set("X-Frame-Options", "DENY")
			h.Set("Content-Security-Policy", csp)
			next.ServeHTTP(w, r)
		})
	}
}
