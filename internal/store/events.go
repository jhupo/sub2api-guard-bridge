package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unicode/utf8"
)

type Event struct {
	ID        string    `json:"id"`
	TS        time.Time `json:"ts"`
	Path      string    `json:"path"`
	Model     string    `json:"model"`
	Profile   string    `json:"profile"`
	Safety    string    `json:"safety"`
	Flagged   bool      `json:"flagged"`
	Categories []string `json:"categories,omitempty"`
	Chars     int       `json:"chars"`
	LatencyMS int64     `json:"latency_ms"`
	OK        bool      `json:"ok"`
	Error     string    `json:"error,omitempty"`
	PromptHash string   `json:"prompt_hash"`
	PromptPreview string `json:"prompt_preview,omitempty"`
}

// Store keeps recent events in memory + append-only JSONL for persistence.
// High write throughput, no CGO.
type Store struct {
	mu       sync.RWMutex
	ring     []Event
	pos      int
	filled   bool
	filePath string
	ch       chan Event
	done     chan struct{}
	wg       sync.WaitGroup
}

func New(path string, ringSize int) (*Store, error) {
	if ringSize <= 0 {
		ringSize = 5000
	}
	s := &Store{
		ring:     make([]Event, ringSize),
		filePath: path,
		ch:       make(chan Event, 8192),
		done:     make(chan struct{}),
	}
	if path != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, err
		}
	}
	s.wg.Add(1)
	go s.loop()
	return s, nil
}

func (s *Store) Close() {
	close(s.done)
	s.wg.Wait()
}

func (s *Store) Enqueue(ev Event) {
	select {
	case s.ch <- ev:
	default:
		// drop on overload; never block request path
	}
}

func (s *Store) loop() {
	defer s.wg.Done()
	var f *os.File
	var enc *json.Encoder
	if s.filePath != "" {
		var err error
		f, err = os.OpenFile(s.filePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err == nil {
			enc = json.NewEncoder(f)
		}
	}
	defer func() {
		if f != nil {
			_ = f.Close()
		}
	}()
	for {
		select {
		case <-s.done:
			// drain
			for {
				select {
				case ev := <-s.ch:
					s.persist(ev, enc)
				default:
					return
				}
			}
		case ev := <-s.ch:
			s.persist(ev, enc)
		}
	}
}

func (s *Store) persist(ev Event, enc *json.Encoder) {
	s.mu.Lock()
	s.ring[s.pos] = ev
	s.pos = (s.pos + 1) % len(s.ring)
	if s.pos == 0 {
		s.filled = true
	}
	s.mu.Unlock()
	if enc != nil {
		_ = enc.Encode(ev)
	}
}

type Query struct {
	Path   string
	Model  string
	Safety string
	OK     *bool
	Limit  int
}

func (s *Store) List(q Query) []Event {
	s.mu.RLock()
	defer s.mu.RUnlock()
	n := s.pos
	if s.filled {
		n = len(s.ring)
	}
	if q.Limit <= 0 || q.Limit > 500 {
		q.Limit = 100
	}
	out := make([]Event, 0, q.Limit)
	// newest first
	for i := 0; i < n && len(out) < q.Limit; i++ {
		idx := s.pos - 1 - i
		if idx < 0 {
			if !s.filled {
				break
			}
			idx += len(s.ring)
		}
		ev := s.ring[idx]
		if ev.ID == "" {
			continue
		}
		if q.Path != "" && ev.Path != q.Path {
			continue
		}
		if q.Model != "" && ev.Model != q.Model {
			continue
		}
		if q.Safety != "" && ev.Safety != q.Safety {
			continue
		}
		if q.OK != nil && ev.OK != *q.OK {
			continue
		}
		out = append(out, ev)
	}
	return out
}

func HashPrompt(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:16])
}

func Preview(text string, n int) string {
	if n <= 0 {
		return ""
	}
	if utf8.RuneCountInString(text) <= n {
		return text
	}
	r := []rune(text)
	return string(r[:n]) + "..."
}