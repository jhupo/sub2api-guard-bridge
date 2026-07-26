// Package web serves the embedded admin single-page application.
package web

import (
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strings"
)

// dist is produced by `npm run build` in ../../web (Vite outDir).
// The all: prefix keeps files whose names start with "_" or ".".
//
//go:embed all:dist
var dist embed.FS

// FS returns the built SPA rooted at its dist directory.
func FS() (fs.FS, error) { return fs.Sub(dist, "dist") }

// Available reports whether a real build is embedded (as opposed to the
// placeholder shipped so `go build` works without running npm).
func Available() bool {
	f, err := FS()
	if err != nil {
		return false
	}
	_, err = fs.Stat(f, "index.html")
	return err == nil
}

var reInlineScript = regexp.MustCompile(`(?is)<script(?:\s[^>]*)?>(.*?)</script>`)
var reHasSrc = regexp.MustCompile(`(?is)<script[^>]*\ssrc\s*=`)

// InlineScriptHashes returns CSP source expressions (`'sha256-…'`) for every
// inline <script> in the embedded index.html. This lets the CSP keep
// script-src locked to 'self' + these exact hashes — the SPA's own bootstrap
// script (theme flash prevention) runs, but arbitrary injected inline scripts
// are still blocked. Hashing the actual embedded bytes means the CSP can never
// drift out of sync with what Vite emitted.
func InlineScriptHashes() []string {
	f, err := FS()
	if err != nil {
		return nil
	}
	data, err := fs.ReadFile(f, "index.html")
	if err != nil {
		return nil
	}
	var out []string
	for _, m := range reInlineScript.FindAllStringSubmatch(string(data), -1) {
		full, body := m[0], m[1]
		if reHasSrc.MatchString(full) {
			continue // external script, governed by 'self'
		}
		if strings.TrimSpace(body) == "" {
			continue
		}
		sum := sha256.Sum256([]byte(body))
		out = append(out, "'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'")
	}
	return out
}

// SPAHandler serves static assets under prefix and falls back to index.html
// for client-side routes (history API), so a deep link like /admin/logs works
// on a hard refresh.
func SPAHandler(prefix string) http.Handler {
	sub, err := FS()
	if err != nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "admin ui not embedded", http.StatusInternalServerError)
		})
	}
	files := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rel := strings.TrimPrefix(r.URL.Path, prefix)
		rel = strings.TrimPrefix(rel, "/")
		if rel == "" {
			rel = "index.html"
		}
		_, statErr := fs.Stat(sub, path.Clean(rel))
		exists := statErr == nil
		if !exists {
			// unknown path: let the SPA router handle it. Rewrite to the prefix
			// root (not ".../index.html") so the file server serves index.html
			// directly instead of 301-redirecting /index.html -> ./
			r = r.Clone(r.Context())
			r.URL.Path = prefix
		}
		// Only content-hashed asset files that actually exist may be cached
		// immutably. A missing asset is rewritten to index.html and MUST NOT
		// inherit the long cache, or a client on a stale index would pin HTML
		// under an old chunk URL for a year and never recover across a deploy.
		if exists && strings.HasPrefix(rel, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-store")
		}
		http.StripPrefix(prefix, files).ServeHTTP(w, r)
	})
}
