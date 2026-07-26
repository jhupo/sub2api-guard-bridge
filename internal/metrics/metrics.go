package metrics

import (
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

type Snapshot struct {
	Total        int64   `json:"total"`
	Success      int64   `json:"success"`
	Errors       int64   `json:"errors"`
	Limited      int64   `json:"limited"`
	FailOpen     int64   `json:"fail_open"`
	Inflight     int     `json:"inflight"`
	MaxInflight  int     `json:"max_inflight"`
	AvgLatencyMS float64 `json:"avg_latency_ms"`
	P95LatencyMS float64 `json:"p95_latency_ms"`
	QPS          float64 `json:"qps"`
}

const qpsWindowSeconds = 60

type Metrics struct {
	total    atomic.Int64
	success  atomic.Int64
	errors   atomic.Int64
	limited  atomic.Int64
	failopen atomic.Int64

	mu        sync.Mutex
	latencies []int64
	pos       int
	filled    bool
	// Fixed-size per-second counters: O(1) memory regardless of request rate,
	// so the load-shed path never allocates or grows state.
	secCounts [qpsWindowSeconds]int64
	secStamps [qpsWindowSeconds]int64
}

func New() *Metrics {
	return &Metrics{
		latencies: make([]int64, 2048),
	}
}

func (m *Metrics) AddLimited() {
	m.limited.Add(1)
	m.total.Add(1)
	m.mu.Lock()
	m.noteRequestLocked(time.Now())
	m.mu.Unlock()
}

// ObserveFailOpen records a request that was answered "safe" because the
// upstream guard failed (FAIL_MODE=safe). It is deliberately NOT a success:
// the dashboard must show that moderation was skipped.
func (m *Metrics) ObserveFailOpen(latency time.Duration) {
	m.total.Add(1)
	m.failopen.Add(1)
	ms := latency.Milliseconds()
	if ms < 0 {
		ms = 0
	}
	m.mu.Lock()
	m.latencies[m.pos] = ms
	m.pos = (m.pos + 1) % len(m.latencies)
	if m.pos == 0 {
		m.filled = true
	}
	m.noteRequestLocked(time.Now())
	m.mu.Unlock()
}

func (m *Metrics) Observe(success bool, latency time.Duration) {
	m.total.Add(1)
	if success {
		m.success.Add(1)
	} else {
		m.errors.Add(1)
	}
	ms := latency.Milliseconds()
	if ms < 0 {
		ms = 0
	}
	m.mu.Lock()
	m.latencies[m.pos] = ms
	m.pos = (m.pos + 1) % len(m.latencies)
	if m.pos == 0 {
		m.filled = true
	}
	m.noteRequestLocked(time.Now())
	m.mu.Unlock()
}

func (m *Metrics) noteRequestLocked(now time.Time) {
	sec := now.Unix()
	idx := int(sec % qpsWindowSeconds)
	if m.secStamps[idx] != sec {
		m.secStamps[idx] = sec
		m.secCounts[idx] = 0
	}
	m.secCounts[idx]++
}

func (m *Metrics) windowCountLocked(now time.Time) int64 {
	cut := now.Unix() - qpsWindowSeconds
	var total int64
	for i := 0; i < qpsWindowSeconds; i++ {
		if m.secStamps[i] > cut {
			total += m.secCounts[i]
		}
	}
	return total
}

func (m *Metrics) Snapshot(inflight, maxInflight int) Snapshot {
	m.mu.Lock()
	vals := make([]int64, 0, len(m.latencies))
	if m.filled {
		vals = append(vals, m.latencies...)
	} else {
		vals = append(vals, m.latencies[:m.pos]...)
	}
	qps := float64(m.windowCountLocked(time.Now())) / float64(qpsWindowSeconds)
	m.mu.Unlock()

	var sum int64
	for _, v := range vals {
		sum += v
	}
	avg := 0.0
	if len(vals) > 0 {
		avg = float64(sum) / float64(len(vals))
	}
	return Snapshot{
		Total:        m.total.Load(),
		Success:      m.success.Load(),
		Errors:       m.errors.Load(),
		Limited:      m.limited.Load(),
		FailOpen:     m.failopen.Load(),
		Inflight:     inflight,
		MaxInflight:  maxInflight,
		AvgLatencyMS: avg,
		P95LatencyMS: percentile(vals, 0.95),
		QPS:          qps,
	}
}

func percentile(vals []int64, p float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	cp := append([]int64(nil), vals...)
	sort.Slice(cp, func(i, j int) bool { return cp[i] < cp[j] })
	idx := int(float64(len(cp)-1) * p)
	if idx < 0 {
		idx = 0
	}
	if idx >= len(cp) {
		idx = len(cp) - 1
	}
	return float64(cp[idx])
}
