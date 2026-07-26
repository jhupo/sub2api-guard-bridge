package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestStoreRotatesAndLimitsFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "events.jsonl")
	event := Event{ID: "1", Path: "/v1/chat/completions", OK: true}
	encoded, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}

	s, err := New(path, 10, int64(len(encoded)+1), 3)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 5; i++ {
		event.ID = string(rune('0' + i))
		s.Enqueue(event)
	}
	s.Close()

	assertEventID(t, path, "5")
	assertEventID(t, path+".1", "4")
	assertEventID(t, path+".2", "3")
	if _, err := os.Stat(path + ".3"); !os.IsNotExist(err) {
		t.Fatalf("unexpected backup beyond maxFiles: %v", err)
	}
}

func TestStorePrunesExcessBackupsOnStartup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "events.jsonl")
	for _, suffix := range []string{".1", ".2", ".3"} {
		if err := os.WriteFile(path+suffix, []byte("old\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	s, err := New(path, 1, 1024, 2)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()

	if _, err := os.Stat(path + ".1"); err != nil {
		t.Fatalf("expected newest backup to remain: %v", err)
	}
	for _, suffix := range []string{".2", ".3"} {
		if _, err := os.Stat(path + suffix); !os.IsNotExist(err) {
			t.Fatalf("backup %s was not pruned: %v", suffix, err)
		}
	}
}

func TestStoreReturnsOpenErrorSynchronously(t *testing.T) {
	_, err := New(t.TempDir(), 1, 1024, 2)
	if err == nil {
		t.Fatal("expected opening a directory as the event file to fail")
	}
}

func TestStoreReopensAfterFileHandleIsLost(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.jsonl")
	s, err := New(path, 2, 1024, 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.file.Close(); err != nil {
		t.Fatal(err)
	}
	s.file = nil
	s.persist(Event{ID: "recovered", OK: true})
	s.Close()

	assertEventID(t, path, "recovered")
}

func TestStoreWithSingleFileTruncatesOnRotation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.jsonl")
	event := Event{ID: "1", OK: true}
	encoded, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(path, 2, int64(len(encoded)+1), 1)
	if err != nil {
		t.Fatal(err)
	}
	s.Enqueue(event)
	event.ID = "2"
	s.Enqueue(event)
	s.Close()

	assertEventID(t, path, "2")
	if _, err := os.Stat(path + ".1"); !os.IsNotExist(err) {
		t.Fatalf("unexpected backup: %v", err)
	}
}

func assertEventID(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var event Event
	if err := json.Unmarshal(data, &event); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	if event.ID != want {
		t.Fatalf("event in %s = %q, want %q", path, event.ID, want)
	}
}
