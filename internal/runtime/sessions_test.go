package runtime

import (
	"testing"
	"time"
)

func TestSessionLifecycle(t *testing.T) {
	s := NewSessions(time.Hour)
	id, exp, err := s.Issue()
	if err != nil {
		t.Fatal(err)
	}
	if id == "" || !exp.After(time.Now()) {
		t.Fatalf("bad session: id=%q exp=%v", id, exp)
	}
	if !s.Valid(id) {
		t.Fatal("freshly issued session should be valid")
	}
	s.Revoke(id)
	if s.Valid(id) {
		t.Fatal("revoked session must not authenticate (logout has to work)")
	}
}

func TestSessionsAreDistinct(t *testing.T) {
	s := NewSessions(time.Hour)
	a, _, _ := s.Issue()
	b, _, _ := s.Issue()
	if a == b {
		t.Fatal("session ids must be unique per login")
	}
	s.Revoke(a)
	if !s.Valid(b) {
		t.Fatal("revoking one session must not affect another")
	}
}

func TestSessionExpires(t *testing.T) {
	s := NewSessions(time.Hour)
	now := time.Unix(1_700_000_000, 0)
	s.now = func() time.Time { return now }
	id, _, _ := s.Issue()
	if !s.Valid(id) {
		t.Fatal("session should be valid before expiry")
	}
	now = now.Add(2 * time.Hour)
	if s.Valid(id) {
		t.Fatal("expired session must be rejected")
	}
	if s.Count() != 0 {
		t.Fatalf("expired session left behind: count=%d", s.Count())
	}
}

func TestRevokeAll(t *testing.T) {
	s := NewSessions(time.Hour)
	a, _, _ := s.Issue()
	b, _, _ := s.Issue()
	s.RevokeAll()
	if s.Valid(a) || s.Valid(b) {
		t.Fatal("RevokeAll must invalidate every session")
	}
}

func TestValidRejectsEmpty(t *testing.T) {
	s := NewSessions(time.Hour)
	if s.Valid("") {
		t.Fatal("empty session id must never authenticate")
	}
}
