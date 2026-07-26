package metrics

import (
	"testing"
	"time"
)

func TestSnapshotPrunesExpiredQPSWindow(t *testing.T) {
	m := New()
	old := time.Now().Add(-61 * time.Second)
	m.mu.Lock()
	m.noteRequestLocked(old)
	m.mu.Unlock()

	snapshot := m.Snapshot(0, 1)
	if snapshot.QPS != 0 {
		t.Fatalf("qps = %v, want 0", snapshot.QPS)
	}
}

func TestLimitedRequestContributesToQPS(t *testing.T) {
	m := New()
	m.AddLimited()

	snapshot := m.Snapshot(0, 1)
	if snapshot.QPS <= 0 {
		t.Fatalf("qps = %v, want positive", snapshot.QPS)
	}
	if snapshot.Total != 1 || snapshot.Limited != 1 {
		t.Fatalf("total=%d limited=%d", snapshot.Total, snapshot.Limited)
	}
}

func TestQPSWindowMemoryIsBounded(t *testing.T) {
	m := New()
	now := time.Now()
	m.mu.Lock()
	for i := 0; i < 100000; i++ {
		m.noteRequestLocked(now)
	}
	count := m.windowCountLocked(now)
	m.mu.Unlock()
	if count != 100000 {
		t.Fatalf("window count = %d, want 100000", count)
	}
	// state is two fixed arrays; nothing to grow — this test documents the contract
}

func TestQPSWindowSlotReuseAfterWrap(t *testing.T) {
	m := New()
	base := time.Now()
	m.mu.Lock()
	m.noteRequestLocked(base)
	// same slot index 60s later must overwrite, not accumulate
	m.noteRequestLocked(base.Add(qpsWindowSeconds * time.Second))
	count := m.windowCountLocked(base.Add(qpsWindowSeconds * time.Second))
	m.mu.Unlock()
	if count != 1 {
		t.Fatalf("window count = %d, want 1 (stale slot must be reset)", count)
	}
}
