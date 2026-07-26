package handlers

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	appruntime "sub2api-guard-bridge/internal/runtime"
	"sub2api-guard-bridge/internal/stats"
	"sub2api-guard-bridge/internal/store"
)

const (
	adminCookie = "guard_admin_session"
	// Header fallback for contexts where the browser will not persist the
	// session cookie (embedded webviews, cross-origin dev servers). It carries
	// the same short-lived, revocable session id as the cookie — strictly less
	// sensitive than the long-lived X-Admin-Token header already accepted.
	adminSessionHeader = "X-Admin-Session"
)

// loginLimiter throttles admin password guessing per client IP.
type loginLimiter struct {
	mu       sync.Mutex
	attempts map[string][]time.Time
}

const (
	loginWindow      = time.Minute
	loginMaxAttempts = 10
	loginMaxClients  = 4096
)

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{attempts: make(map[string][]time.Time)}
}

// allow records an attempt and reports whether it may proceed.
func (l *loginLimiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cut := now.Add(-loginWindow)
	// bound the map: drop clients whose attempts have all aged out
	if len(l.attempts) > loginMaxClients {
		for k, ts := range l.attempts {
			if len(ts) == 0 || ts[len(ts)-1].Before(cut) {
				delete(l.attempts, k)
			}
		}
	}
	kept := l.attempts[key][:0]
	for _, t := range l.attempts[key] {
		if t.After(cut) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= loginMaxAttempts {
		l.attempts[key] = kept
		return false
	}
	l.attempts[key] = append(kept, now)
	return true
}

func clientIP(r *http.Request) string {
	// no trusted proxy configuration, so use the peer address only —
	// honoring X-Forwarded-For here would let anyone reset their own quota
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// sessionCandidates returns every session id the request offers. Both are
// checked: a stale cookie must not mask a valid header session, or a client
// holding one would be locked out until it managed to clear the cookie.
func (a *API) sessionCandidates(r *http.Request) []string {
	var out []string
	if c, err := r.Cookie(adminCookie); err == nil && c.Value != "" {
		out = append(out, c.Value)
	}
	if v := strings.TrimSpace(r.Header.Get(adminSessionHeader)); v != "" {
		out = append(out, v)
	}
	return out
}

// activeSession returns the first candidate that names a live session.
func (a *API) activeSession(r *http.Request) (string, bool) {
	for _, id := range a.sessionCandidates(r) {
		if a.App.Sessions.Valid(id) {
			return id, true
		}
	}
	return "", false
}

func (a *API) adminAuth(r *http.Request) bool {
	want := a.App.AdminToken
	if want == "" {
		return false
	}
	// machine clients: static admin token header
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Admin-Token")), []byte(want)) == 1 {
		return true
	}
	// browser: server-side session, via cookie or header (revocable, expiring)
	if _, ok := a.activeSession(r); ok {
		return true
	}
	return false
}

// requireAdmin writes the 401 response itself when authentication fails.
func (a *API) requireAdmin(w http.ResponseWriter, r *http.Request) bool {
	if a.adminAuth(r) {
		w.Header().Set("Cache-Control", "no-store")
		return true
	}
	writeErr(w, http.StatusUnauthorized, "unauthorized")
	return false
}

func (a *API) setSessionCookie(w http.ResponseWriter, r *http.Request, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     adminCookie,
		Value:    value,
		Path:     "/",
		HttpOnly: true,
		Secure:   isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   maxAge,
	})
}

func isHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

type loginReq struct {
	Token string `json:"token"`
}

// AdminLogin exchanges the admin token for a revocable session cookie.
func (a *API) AdminLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !a.logins.allow(clientIP(r), time.Now()) {
		writeErr(w, http.StatusTooManyRequests, "too many login attempts, try again shortly")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	var body loginReq
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeDecodeErr(w, err)
		return
	}
	token := strings.TrimSpace(body.Token)
	if a.App.AdminToken == "" || subtle.ConstantTimeCompare([]byte(token), []byte(a.App.AdminToken)) != 1 {
		log.Printf("admin login failed ip=%s", clientIP(r))
		writeErr(w, http.StatusUnauthorized, "invalid admin token")
		return
	}
	id, exp, err := a.App.Sessions.Issue()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "unable to start session")
		return
	}
	a.setSessionCookie(w, r, id, int(time.Until(exp).Seconds()))
	log.Printf("admin login ok ip=%s", clientIP(r))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"expires_at": exp.UTC(),
		"session":    id,
	})
}

// AdminLogout revokes every session the request presents, so logging out from
// one transport cannot leave the other still authenticated.
func (a *API) AdminLogout(w http.ResponseWriter, r *http.Request) {
	// POST-only: a cross-site top-level GET navigation carries the SameSite=Lax
	// cookie, so allowing GET would let any page log the operator out (CSRF).
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	for _, id := range a.sessionCandidates(r) {
		a.App.Sessions.Revoke(id)
	}
	a.setSessionCookie(w, r, "", -1)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// AdminSession reports whether the caller is authenticated, for the SPA's
// route guard.
func (a *API) AdminSession(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !a.adminAuth(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"authenticated": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"version":       a.App.Version,
		"started_at":    a.App.StartedAt.UTC(),
		"sessions":      a.App.Sessions.Count(),
	})
}

func (a *API) AdminMetrics(w http.ResponseWriter, r *http.Request) {
	if !a.requireAdmin(w, r) {
		return
	}
	snap := a.App.Metrics.Snapshot(a.App.Limiter.Inflight(), a.App.Limiter.Max())
	writeJSON(w, http.StatusOK, snap)
}

// AdminStats serves the analytics time series and aggregates.
func (a *API) AdminStats(w http.ResponseWriter, r *http.Request) {
	if !a.requireAdmin(w, r) {
		return
	}
	minutes := 60
	if v := r.URL.Query().Get("minutes"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= stats.Window {
			minutes = n
		}
	}
	writeJSON(w, http.StatusOK, a.App.Stats.Report(minutes))
}

func (a *API) AdminConfig(w http.ResponseWriter, r *http.Request) {
	if !a.requireAdmin(w, r) {
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, a.App.View())
	case http.MethodPut, http.MethodPost:
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		var body appruntime.ConfigView
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&body); err != nil {
			writeDecodeErr(w, err)
			return
		}
		if err := dec.Decode(&struct{}{}); err != io.EOF {
			writeErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		updated, err := a.App.Update(body)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		log.Printf("admin config updated ip=%s upstream=%s fail_mode=%s record_mode=%s max_inflight=%d",
			clientIP(r), updated.UpstreamBaseURL, updated.FailMode, updated.RecordMode, updated.MaxInflight)
		writeJSON(w, http.StatusOK, updated)
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (a *API) AdminEvents(w http.ResponseWriter, r *http.Request) {
	if !a.requireAdmin(w, r) {
		return
	}
	q := store.Query{
		Path:   r.URL.Query().Get("path"),
		Model:  r.URL.Query().Get("model"),
		Safety: r.URL.Query().Get("safety"),
		Limit:  100,
	}
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			q.Limit = n
		}
	}
	if v := r.URL.Query().Get("ok"); v != "" {
		b := strings.EqualFold(v, "true") || v == "1"
		q.OK = &b
	}
	if v := r.URL.Query().Get("flagged"); v != "" {
		b := strings.EqualFold(v, "true") || v == "1"
		q.Flagged = &b
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": a.App.Events.List(q)})
}
