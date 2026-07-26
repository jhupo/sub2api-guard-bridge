package handlers

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	appruntime "sub2api-guard-bridge/internal/runtime"
	"sub2api-guard-bridge/internal/store"
	"sub2api-guard-bridge/internal/web"
)

const adminCookie = "guard_admin_session"

func (a *API) adminSessionToken() string {
	// derived session value from admin token; not the raw token in cookie if we hash it
	sum := sha256.Sum256([]byte("guard-bridge|" + a.App.AdminToken))
	return hex.EncodeToString(sum[:])
}

func (a *API) adminAuth(r *http.Request) bool {
	want := a.App.AdminToken
	if want == "" {
		return false
	}
	// 1) header
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Admin-Token")), []byte(want)) == 1 {
		return true
	}
	// 2) cookie session
	if c, err := r.Cookie(adminCookie); err == nil {
		if subtle.ConstantTimeCompare([]byte(c.Value), []byte(a.adminSessionToken())) == 1 {
			return true
		}
	}
	// 3) basic auth password == admin token
	if _, pass, ok := r.BasicAuth(); ok {
		if subtle.ConstantTimeCompare([]byte(pass), []byte(want)) == 1 {
			return true
		}
	}
	return false
}

func (a *API) AdminPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	// login submit
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "invalid form", http.StatusBadRequest)
			return
		}
		token := strings.TrimSpace(r.FormValue("token"))
		if subtle.ConstantTimeCompare([]byte(token), []byte(a.App.AdminToken)) == 1 {
			http.SetCookie(w, &http.Cookie{
				Name:     adminCookie,
				Value:    a.adminSessionToken(),
				Path:     "/admin",
				HttpOnly: true,
				SameSite: http.SameSiteLaxMode,
				MaxAge:   int((12 * time.Hour).Seconds()),
			})
			http.Redirect(w, r, "/admin", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(web.LoginHTML("token 错误")))
		return
	}

	if !a.adminAuth(r) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(web.LoginHTML("")))
		return
	}
	if web.AdminHTML == "" {
		http.Error(w, "admin ui not embedded", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(web.AdminHTML))
}

func (a *API) AdminLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     adminCookie,
		Value:    "",
		Path:     "/admin",
		HttpOnly: true,
		MaxAge:   -1,
	})
	http.Redirect(w, r, "/admin", http.StatusFound)
}

func (a *API) AdminMetrics(w http.ResponseWriter, r *http.Request) {
	if !a.adminAuth(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	snap := a.App.Metrics.Snapshot(a.App.Limiter.Inflight(), a.App.Limiter.Max())
	writeJSON(w, http.StatusOK, snap)
}

func (a *API) AdminConfig(w http.ResponseWriter, r *http.Request) {
	if !a.adminAuth(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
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
			writeErr(w, http.StatusBadRequest, "invalid json")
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
		writeJSON(w, http.StatusOK, updated)
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (a *API) AdminEvents(w http.ResponseWriter, r *http.Request) {
	if !a.adminAuth(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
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
	writeJSON(w, http.StatusOK, map[string]any{"items": a.App.Events.List(q)})
}
