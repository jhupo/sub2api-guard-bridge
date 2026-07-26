package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// These tests only run meaningfully against a real embedded SPA build. When
// only the placeholder dist is present (a bare `go build` without `npm run
// build`), they skip rather than fail.
func builtSPA(t *testing.T) {
	t.Helper()
	if !Available() {
		t.Skip("no SPA build embedded (run `npm --prefix web run build`)")
	}
}

func TestInlineScriptHashesMatchBuiltIndex(t *testing.T) {
	builtSPA(t)
	hashes := InlineScriptHashes()
	if len(hashes) == 0 {
		t.Fatal("expected at least one inline-script hash for the theme bootstrap")
	}
	for _, h := range hashes {
		if !strings.HasPrefix(h, "'sha256-") || !strings.HasSuffix(h, "'") {
			t.Fatalf("malformed CSP hash: %q", h)
		}
	}
}

func TestSPAHandlerServesIndexAndFallback(t *testing.T) {
	builtSPA(t)
	h := SPAHandler("/admin/")

	// root serves index.html and must not be cached
	root := httptest.NewRecorder()
	h.ServeHTTP(root, httptest.NewRequest("GET", "/admin/", nil))
	if root.Code != http.StatusOK {
		t.Fatalf("GET /admin/ = %d", root.Code)
	}
	if cc := root.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("index Cache-Control = %q, want no-store", cc)
	}

	// a client-side route falls back to index.html (history API)
	deep := httptest.NewRecorder()
	h.ServeHTTP(deep, httptest.NewRequest("GET", "/admin/logs", nil))
	if deep.Code != http.StatusOK {
		t.Fatalf("GET /admin/logs = %d, want 200 (SPA fallback)", deep.Code)
	}
}

func TestSPAHandlerDoesNotImmutableCacheMissingAsset(t *testing.T) {
	builtSPA(t)
	h := SPAHandler("/admin/")
	// a stale/nonexistent hashed chunk must NOT be pinned in cache for a year,
	// or clients never recover across a deploy
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/admin/assets/does-not-exist-deadbeef.js", nil))
	if cc := rec.Header().Get("Cache-Control"); strings.Contains(cc, "immutable") {
		t.Fatalf("missing asset got immutable cache %q (cache poisoning)", cc)
	}
}

func TestSPAHandlerNoPathTraversal(t *testing.T) {
	builtSPA(t)
	h := SPAHandler("/admin/")
	// an escape attempt must not leak files outside dist; the embed.FS sandbox
	// rejects it and we fall back to index.html (200), never a 200 with go.mod
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/admin/../../go.mod", nil))
	body := rec.Body.String()
	if strings.Contains(body, "module sub2api-guard-bridge") {
		t.Fatal("path traversal leaked go.mod")
	}
}
