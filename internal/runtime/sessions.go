package runtime

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"sync"
	"time"
)

const adminSessionTTL = 12 * time.Hour

// Sessions holds server-side admin sessions.
//
// The predecessor design put sha256(ADMIN_TOKEN) in the cookie: a constant that
// was identical for every browser, survived restarts, and could not be revoked
// by logging out. Session IDs here are random, expire server-side, and Revoke
// makes a stolen cookie useless immediately.
type Sessions struct {
	mu   sync.Mutex
	ttl  time.Duration
	byID map[string]session
	now  func() time.Time
}

type session struct {
	expires time.Time
}

func NewSessions(ttl time.Duration) *Sessions {
	if ttl <= 0 {
		ttl = adminSessionTTL
	}
	return &Sessions{ttl: ttl, byID: make(map[string]session), now: time.Now}
}

// Issue mints a new session and returns its id and expiry.
func (s *Sessions) Issue() (string, time.Time, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", time.Time{}, err
	}
	id := base64.RawURLEncoding.EncodeToString(raw)
	exp := s.now().Add(s.ttl)

	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked()
	s.byID[id] = session{expires: exp}
	return id, exp, nil
}

// Valid reports whether id names a live session. The lookup is constant-time
// against each candidate so a timing oracle cannot reveal a valid id.
func (s *Sessions) Valid(id string) bool {
	if id == "" {
		return false
	}
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	found := false
	for known, sess := range s.byID {
		if subtle.ConstantTimeCompare([]byte(known), []byte(id)) == 1 {
			if now.Before(sess.expires) {
				found = true
			} else {
				delete(s.byID, known)
			}
		}
	}
	return found
}

// Revoke drops a single session (logout).
func (s *Sessions) Revoke(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.byID, id)
}

// RevokeAll drops every session (e.g. an operator invalidating all logins).
func (s *Sessions) RevokeAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.byID = make(map[string]session)
}

// Count returns the number of live sessions.
func (s *Sessions) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked()
	return len(s.byID)
}

func (s *Sessions) pruneLocked() {
	now := s.now()
	for id, sess := range s.byID {
		if !now.Before(sess.expires) {
			delete(s.byID, id)
		}
	}
}

// TTL is the lifetime granted to newly issued sessions.
func (s *Sessions) TTL() time.Duration { return s.ttl }
