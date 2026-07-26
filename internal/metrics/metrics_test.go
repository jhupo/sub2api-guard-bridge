package metrics

import (
	"testing"
	"time"
)

func TestSnapshotPrunesExpiredQPSWindow(t *testing.T) {
	m := New()
	m.window = append(m.window, time.Now().Add(-61*time.Second))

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
