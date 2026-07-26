package handlers

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"sub2api-guard-bridge/internal/config"
	"sub2api-guard-bridge/internal/profile"
	appruntime "sub2api-guard-bridge/internal/runtime"
	"sub2api-guard-bridge/internal/store"
)

func TestAdminAuthAcceptsCookieHeaderAndTokenButNotStaleSessions(t *testing.T) {
	events, err := store.New("", 10, 1024, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer events.Close()
	const token = "a-unique-admin-token"
	app := appruntime.NewApp(config.Config{MaxInflight: 1, RecordMode: "off"}, events, token)
	api := NewAPI(app)

	id, _, err := app.Sessions.Issue()
	if err != nil {
		t.Fatal(err)
	}

	withCookie := httptest.NewRequest("GET", "/admin/api/config", nil)
	withCookie.AddCookie(&http.Cookie{Name: adminCookie, Value: id})

	withHeader := httptest.NewRequest("GET", "/admin/api/config", nil)
	withHeader.Header.Set(adminSessionHeader, id)

	withToken := httptest.NewRequest("GET", "/admin/api/config", nil)
	withToken.Header.Set("X-Admin-Token", token)

	for name, r := range map[string]*http.Request{
		"cookie": withCookie, "session header": withHeader, "admin token": withToken,
	} {
		if !api.adminAuth(r) {
			t.Errorf("%s should authenticate", name)
		}
	}

	anon := httptest.NewRequest("GET", "/admin/api/config", nil)
	if api.adminAuth(anon) {
		t.Error("unauthenticated request must be rejected")
	}

	// a stale cookie must not mask a valid header session, or a client holding
	// both would be locked out until it cleared the cookie
	masked := httptest.NewRequest("GET", "/admin/api/config", nil)
	masked.AddCookie(&http.Cookie{Name: adminCookie, Value: "stale-dead-session"})
	masked.Header.Set(adminSessionHeader, id)
	if !api.adminAuth(masked) {
		t.Error("valid header session must authenticate despite a dead cookie")
	}

	// logout must invalidate both transports at once
	app.Sessions.Revoke(id)
	if api.adminAuth(withCookie) || api.adminAuth(withHeader) {
		t.Error("revoked session must be rejected on every transport")
	}
}

func TestLoginRateLimiter(t *testing.T) {
	l := newLoginLimiter()
	now := time.Now()
	for i := 0; i < loginMaxAttempts; i++ {
		if !l.allow("10.0.0.1", now) {
			t.Fatalf("attempt %d should be allowed", i+1)
		}
	}
	if l.allow("10.0.0.1", now) {
		t.Fatal("attempt beyond the limit must be blocked")
	}
	if !l.allow("10.0.0.2", now) {
		t.Fatal("a different client must not be affected")
	}
	// the window slides
	if !l.allow("10.0.0.1", now.Add(loginWindow+time.Second)) {
		t.Fatal("attempts must be allowed again after the window passes")
	}
}

func TestExtractBearerIsCaseInsensitive(t *testing.T) {
	tests := []struct {
		header string
		token  string
		ok     bool
	}{
		{"Bearer sk-123", "sk-123", true},
		{"bearer sk-123", "sk-123", true},
		{"BEARER sk-123", "sk-123", true},
		{"Bearer   sk-123  ", "sk-123", true},
		{"Bearer ", "", false},
		{"sk-raw-key", "sk-raw-key", true},
		{"", "", false},
	}
	for _, tt := range tests {
		r := httptest.NewRequest("POST", "/v1/moderations", nil)
		if tt.header != "" {
			r.Header.Set("Authorization", tt.header)
		}
		tok, ok := extractBearer(r)
		if tok != tt.token || ok != tt.ok {
			t.Errorf("extractBearer(%q) = (%q, %v), want (%q, %v)", tt.header, tok, ok, tt.token, tt.ok)
		}
	}
}

func TestOversizedBodyReturns413(t *testing.T) {
	events, err := store.New("", 10, 1024, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer events.Close()
	app := appruntime.NewApp(config.Config{MaxInflight: 1, RecordMode: "off"}, events, "a-unique-admin-token")
	api := NewAPI(app)

	body := `{"model":"m","input":"` + strings.Repeat("x", 2<<20) + `"}`
	r := httptest.NewRequest("POST", "/v1/moderations", strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer sk-test")
	w := httptest.NewRecorder()
	api.Moderations(w, r)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", w.Code)
	}
}

func TestFailOpenIsAuditedInHitsMode(t *testing.T) {
	events, err := store.New("", 10, 1024, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer events.Close()
	app := appruntime.NewApp(config.Config{
		MaxInflight:        1,
		RecordMode:         "hits",
		RecordPreviewRunes: 20,
	}, events, "a-unique-admin-token")
	api := NewAPI(app)

	// fail-open path: ok=true, failOpen=true, upstream error attached
	api.record("/v1/moderations", "model", "profile", "prompt",
		profile.Verdict{UserSafety: profile.Safe, Profile: "fail_open"},
		false, true, true, time.Millisecond, errors.New("upstream status 503"))

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		items := events.List(store.Query{Limit: 10})
		if len(items) == 1 {
			ev := items[0]
			if ev.Safety != "fail_open" {
				t.Fatalf("safety = %q, want fail_open", ev.Safety)
			}
			if !ev.OK {
				t.Fatalf("fail-open request served a response; OK should stay true: %#v", ev)
			}
			if ev.Error == "" {
				t.Fatal("fail-open event must carry the upstream error")
			}
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("fail-open event was not recorded in hits mode")
}

func TestSanitizeUpstreamErrRedactsSecrets(t *testing.T) {
	err := errors.New(`upstream status 401: {"error":{"message":"Incorrect API key provided: nvapi-abc123def456ghi"}}`)
	got := sanitizeUpstreamErr(err)
	if strings.Contains(got, "nvapi-abc123def456ghi") {
		t.Fatalf("credential leaked into sanitized error: %q", got)
	}
	if !strings.Contains(got, "[redacted]") {
		t.Fatalf("expected redaction marker in %q", got)
	}
}

func TestRecordKeepsUpstreamErrorsInHitsMode(t *testing.T) {
	events, err := store.New("", 10, 1024, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer events.Close()
	app := appruntime.NewApp(config.Config{
		MaxInflight:        1,
		RecordMode:         "hits",
		RecordPreviewRunes: 20,
	}, events, "a-unique-admin-token")
	api := NewAPI(app)

	api.record("/v1/chat/completions", "model", "profile", "prompt", profile.Verdict{}, false, false, false, time.Millisecond, errors.New("upstream status 401"))
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		items := events.List(store.Query{Limit: 10})
		if len(items) == 1 {
			if items[0].OK || items[0].Safety != "error" || !strings.Contains(items[0].Error, "401") {
				t.Fatalf("unexpected event: %#v", items[0])
			}
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("error event was not recorded")
}
