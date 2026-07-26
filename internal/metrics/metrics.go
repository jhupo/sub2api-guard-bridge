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
	Inflight     int     `json:"inflight"`
	MaxInflight  int     `json:"max_inflight"`
	AvgLatencyMS float64 `json:"avg_latency_ms"`
	P95LatencyMS float64 `json:"p95_latency_ms"`
	QPS          float64 `json:"qps"`
}

type Metrics struct {
	total   atomic.Int64
	success atomic.Int64
	errors  atomic.Int64
	limited atomic.Int64

	mu        sync.Mutex
	latencies []int64
	pos       int
	filled    bool
	window    []time.Time
}

func New() *Metrics {
	return &Metrics{
		latencies: make([]int64, 2048),
		window:    make([]time.Time, 0, 4096),
	}
}

func (m *Metrics) AddLimited() {
	m.limited.Add(1)
	m.total.Add(1)
	now := time.Now()
	m.mu.Lock()
	m.window = append(m.window, now)
	m.trimWindowLocked(now)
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
	now := time.Now()
	m.mu.Lock()
	m.latencies[m.pos] = ms
	m.pos = (m.pos + 1) % len(m.latencies)
	if m.pos == 0 {
		m.filled = true
	}
	m.window = append(m.window, now)
	m.trimWindowLocked(now)
	m.mu.Unlock()
}

func (m *Metrics) Snapshot(inflight, maxInflight int) Snapshot {
	m.mu.Lock()
	m.trimWindowLocked(time.Now())
	vals := make([]int64, 0, len(m.latencies))
	if m.filled {
		vals = append(vals, m.latencies...)
	} else {
		vals = append(vals, m.latencies[:m.pos]...)
	}
	qps := float64(len(m.window)) / 60.0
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

func (m *Metrics) trimWindowLocked(now time.Time) {
	cut := now.Add(-60 * time.Second)
	idx := 0
	for idx < len(m.window) && m.window[idx].Before(cut) {
		idx++
	}
	if idx > 0 {
		m.window = m.window[idx:]
	}
}
