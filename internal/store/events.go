package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type Event struct {
	ID            string    `json:"id"`
	TS            time.Time `json:"ts"`
	Path          string    `json:"path"`
	Model         string    `json:"model"`
	Profile       string    `json:"profile"`
	Safety        string    `json:"safety"`
	Flagged       bool      `json:"flagged"`
	Categories    []string  `json:"categories,omitempty"`
	Chars         int       `json:"chars"`
	LatencyMS     int64     `json:"latency_ms"`
	OK            bool      `json:"ok"`
	Error         string    `json:"error,omitempty"`
	PromptHash    string    `json:"prompt_hash"`
	PromptPreview string    `json:"prompt_preview,omitempty"`
}

// Store keeps recent events in memory + append-only JSONL for persistence.
// High write throughput, no CGO.
type Store struct {
	mu       sync.RWMutex
	ring     []Event
	pos      int
	filled   bool
	filePath string
	file     *os.File
	fileSize int64
	maxBytes int64
	maxFiles int
	lastLog  time.Time
	retryAt  time.Time
	ch       chan Event
	done     chan struct{}
	wg       sync.WaitGroup
}

func New(path string, ringSize int, maxBytes int64, maxFiles int) (*Store, error) {
	if ringSize <= 0 {
		ringSize = 5000
	}
	if maxFiles <= 0 {
		maxFiles = 1
	}
	s := &Store{
		ring:     make([]Event, ringSize),
		filePath: path,
		maxBytes: maxBytes,
		maxFiles: maxFiles,
		ch:       make(chan Event, 8192),
		done:     make(chan struct{}),
	}
	if path != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, err
		}
		if err := s.pruneBackups(); err != nil {
			return nil, err
		}
		if err := s.openActive(); err != nil {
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
	defer func() {
		if s.file != nil {
			_ = s.file.Close()
		}
	}()
	for {
		select {
		case <-s.done:
			// drain
			for {
				select {
				case ev := <-s.ch:
					s.persist(ev)
				default:
					return
				}
			}
		case ev := <-s.ch:
			s.persist(ev)
		}
	}
}

func (s *Store) persist(ev Event) {
	s.mu.Lock()
	s.ring[s.pos] = ev
	s.pos = (s.pos + 1) % len(s.ring)
	if s.pos == 0 {
		s.filled = true
	}
	s.mu.Unlock()
	if !s.ensureFile() {
		return
	}

	line, err := json.Marshal(ev)
	if err != nil {
		s.logError("encode audit event", err)
		return
	}
	line = append(line, '\n')
	if s.maxBytes > 0 && s.fileSize > 0 && s.fileSize+int64(len(line)) > s.maxBytes {
		if err := s.rotate(); err != nil {
			s.logError("rotate audit log", err)
		}
	}
	if s.file == nil {
		return
	}
	n, err := s.file.Write(line)
	s.fileSize += int64(n)
	if err != nil {
		s.logError("write audit log", err)
	} else if n != len(line) {
		s.logError("write audit log", fmt.Errorf("short write: wrote %d of %d bytes", n, len(line)))
	}
}

func (s *Store) rotate() error {
	active := s.file
	s.file = nil
	if err := active.Close(); err != nil {
		return s.reopen(fmt.Errorf("close active file: %w", err))
	}

	if s.maxFiles == 1 {
		if err := os.Remove(s.filePath); err != nil && !os.IsNotExist(err) {
			return s.reopen(fmt.Errorf("remove active file: %w", err))
		}
	} else {
		oldest := s.backupPath(s.maxFiles - 1)
		if err := os.Remove(oldest); err != nil && !os.IsNotExist(err) {
			return s.reopen(fmt.Errorf("remove oldest backup: %w", err))
		}
		for i := s.maxFiles - 2; i >= 1; i-- {
			if err := os.Rename(s.backupPath(i), s.backupPath(i+1)); err != nil && !os.IsNotExist(err) {
				return s.reopen(fmt.Errorf("shift backup %d: %w", i, err))
			}
		}
		if err := os.Rename(s.filePath, s.backupPath(1)); err != nil && !os.IsNotExist(err) {
			return s.reopen(fmt.Errorf("archive active file: %w", err))
		}
	}

	f, err := os.OpenFile(s.filePath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return s.reopen(fmt.Errorf("create active file: %w", err))
	}
	s.file = f
	s.fileSize = 0
	s.retryAt = time.Time{}
	return nil
}

func (s *Store) reopen(cause error) error {
	s.file = nil
	if err := s.openActive(); err != nil {
		s.fileSize = 0
		s.retryAt = time.Now().Add(5 * time.Second)
		return fmt.Errorf("%v; reopen active file: %w", cause, err)
	}
	return cause
}

func (s *Store) ensureFile() bool {
	if s.file != nil {
		return true
	}
	if s.filePath == "" || time.Now().Before(s.retryAt) {
		return false
	}
	if err := s.openActive(); err != nil {
		s.retryAt = time.Now().Add(5 * time.Second)
		s.logError("reopen audit log", err)
		return false
	}
	return true
}

func (s *Store) openActive() error {
	f, err := os.OpenFile(s.filePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return err
	}
	s.file = f
	s.fileSize = info.Size()
	s.retryAt = time.Time{}
	return nil
}

func (s *Store) pruneBackups() error {
	entries, err := os.ReadDir(filepath.Dir(s.filePath))
	if err != nil {
		return err
	}
	prefix := filepath.Base(s.filePath) + "."
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), prefix) {
			continue
		}
		n, err := strconv.Atoi(strings.TrimPrefix(entry.Name(), prefix))
		if err != nil || n <= 0 || n < s.maxFiles {
			continue
		}
		if err := os.Remove(filepath.Join(filepath.Dir(s.filePath), entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) backupPath(index int) string {
	return s.filePath + "." + strconv.Itoa(index)
}

func (s *Store) logError(action string, err error) {
	now := time.Now()
	if now.Sub(s.lastLog) < time.Minute {
		return
	}
	s.lastLog = now
	log.Printf("event store: %s: %v", action, err)
}

type Query struct {
	Path    string
	Model   string
	Safety  string
	OK      *bool
	Flagged *bool
	Limit   int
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
		if q.Flagged != nil && ev.Flagged != *q.Flagged {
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
