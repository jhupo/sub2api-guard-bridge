// Package stats aggregates guard traffic into fixed-size per-minute buckets.
//
// It is independent of the audit event store: statistics stay complete even
// when RECORD_MODE is "hits" or "off", and memory is constant regardless of
// request rate (a ring of Window minute buckets).
package stats

import (
	"sort"
	"sync"
	"time"
)

// Window is how many minute buckets are retained (24h).
const Window = 1440

// Outcome is the terminal disposition of one guard request.
type Outcome string

const (
	OutcomeSafe          Outcome = "safe"
	OutcomeControversial Outcome = "controversial"
	OutcomeUnsafe        Outcome = "unsafe"
	OutcomeError         Outcome = "error"
	OutcomeFailOpen      Outcome = "fail_open"
	OutcomeLimited       Outcome = "limited"
)

// Sample is one observed request.
type Sample struct {
	Outcome    Outcome
	Path       string
	Model      string
	Profile    string
	Categories []string
	Flagged    bool
	LatencyMS  int64
}

type bucket struct {
	minute int64 // unix minute; 0 means unused

	total     int64
	safe      int64
	controv   int64
	unsafe    int64
	errors    int64
	failOpen  int64
	limited   int64
	flagged   int64
	latSum    int64
	latCount  int64
	latMaxMS  int64
	byCat     map[string]int64
	byModel   map[string]int64
	byPath    map[string]int64
	byProfile map[string]int64
}

func (b *bucket) reset(minute int64) {
	*b = bucket{minute: minute}
}

// Collector is safe for concurrent use.
type Collector struct {
	mu      sync.Mutex
	buckets [Window]bucket
	now     func() time.Time
}

func New() *Collector { return &Collector{now: time.Now} }

// Add records one request. It never blocks on I/O and allocates only when a
// new label value appears within the current minute.
func (c *Collector) Add(s Sample) {
	minute := c.now().Unix() / 60
	idx := int(minute % Window)

	c.mu.Lock()
	defer c.mu.Unlock()
	b := &c.buckets[idx]
	if b.minute != minute {
		b.reset(minute)
	}
	b.total++
	switch s.Outcome {
	case OutcomeSafe:
		b.safe++
	case OutcomeControversial:
		b.controv++
	case OutcomeUnsafe:
		b.unsafe++
	case OutcomeError:
		b.errors++
	case OutcomeFailOpen:
		b.failOpen++
	case OutcomeLimited:
		b.limited++
	}
	if s.Flagged {
		b.flagged++
	}
	if s.Outcome != OutcomeLimited {
		b.latSum += s.LatencyMS
		b.latCount++
		if s.LatencyMS > b.latMaxMS {
			b.latMaxMS = s.LatencyMS
		}
	}
	bumpLabel(&b.byCat, s.Categories...)
	if s.Model != "" {
		bumpLabel(&b.byModel, s.Model)
	}
	if s.Path != "" {
		bumpLabel(&b.byPath, s.Path)
	}
	if s.Profile != "" {
		bumpLabel(&b.byProfile, s.Profile)
	}
}

// bumpLabel caps distinct label values per bucket so a caller that sends
// unbounded model names cannot grow memory without limit.
const maxLabelsPerBucket = 64

func bumpLabel(m *map[string]int64, keys ...string) {
	for _, k := range keys {
		if k == "" {
			continue
		}
		if *m == nil {
			*m = make(map[string]int64, 8)
		}
		if _, ok := (*m)[k]; !ok && len(*m) >= maxLabelsPerBucket {
			(*m)["(other)"]++
			continue
		}
		(*m)[k]++
	}
}

// Point is one minute of the time series.
type Point struct {
	TS            time.Time `json:"ts"`
	Total         int64     `json:"total"`
	Safe          int64     `json:"safe"`
	Controversial int64     `json:"controversial"`
	Unsafe        int64     `json:"unsafe"`
	Errors        int64     `json:"errors"`
	FailOpen      int64     `json:"fail_open"`
	Limited       int64     `json:"limited"`
	Flagged       int64     `json:"flagged"`
	AvgLatencyMS  float64   `json:"avg_latency_ms"`
	MaxLatencyMS  int64     `json:"max_latency_ms"`
}

// LabelCount is one entry of a top-N breakdown.
type LabelCount struct {
	Label string `json:"label"`
	Count int64  `json:"count"`
}

// Report is the aggregate over the requested window.
type Report struct {
	WindowMinutes int          `json:"window_minutes"`
	From          time.Time    `json:"from"`
	To            time.Time    `json:"to"`
	Total         int64        `json:"total"`
	Safe          int64        `json:"safe"`
	Controversial int64        `json:"controversial"`
	Unsafe        int64        `json:"unsafe"`
	Errors        int64        `json:"errors"`
	FailOpen      int64        `json:"fail_open"`
	Limited       int64        `json:"limited"`
	Flagged       int64        `json:"flagged"`
	FlaggedRate   float64      `json:"flagged_rate"`
	ErrorRate     float64      `json:"error_rate"`
	AvgLatencyMS  float64      `json:"avg_latency_ms"`
	MaxLatencyMS  int64        `json:"max_latency_ms"`
	Series        []Point      `json:"series"`
	TopCategories []LabelCount `json:"top_categories"`
	TopModels     []LabelCount `json:"top_models"`
	ByPath        []LabelCount `json:"by_path"`
	ByProfile     []LabelCount `json:"by_profile"`
}

// Report returns the aggregate for the last `minutes` minutes (clamped to
// [1, Window]). Buckets are emitted oldest-first, including empty minutes so
// the chart has a continuous x axis.
func (c *Collector) Report(minutes int) Report {
	if minutes <= 0 || minutes > Window {
		minutes = 60
	}
	nowMinute := c.now().Unix() / 60
	first := nowMinute - int64(minutes) + 1

	rep := Report{
		WindowMinutes: minutes,
		From:          time.Unix(first*60, 0).UTC(),
		To:            time.Unix((nowMinute+1)*60, 0).UTC(),
		Series:        make([]Point, 0, minutes),
	}
	cats := map[string]int64{}
	models := map[string]int64{}
	paths := map[string]int64{}
	profiles := map[string]int64{}
	var latSum, latCount int64

	c.mu.Lock()
	for m := first; m <= nowMinute; m++ {
		b := &c.buckets[int(((m%Window)+Window)%Window)]
		p := Point{TS: time.Unix(m*60, 0).UTC()}
		if b.minute == m {
			p.Total, p.Safe, p.Controversial = b.total, b.safe, b.controv
			p.Unsafe, p.Errors, p.FailOpen = b.unsafe, b.errors, b.failOpen
			p.Limited, p.Flagged, p.MaxLatencyMS = b.limited, b.flagged, b.latMaxMS
			if b.latCount > 0 {
				p.AvgLatencyMS = float64(b.latSum) / float64(b.latCount)
			}
			rep.Total += b.total
			rep.Safe += b.safe
			rep.Controversial += b.controv
			rep.Unsafe += b.unsafe
			rep.Errors += b.errors
			rep.FailOpen += b.failOpen
			rep.Limited += b.limited
			rep.Flagged += b.flagged
			latSum += b.latSum
			latCount += b.latCount
			if b.latMaxMS > rep.MaxLatencyMS {
				rep.MaxLatencyMS = b.latMaxMS
			}
			mergeCounts(cats, b.byCat)
			mergeCounts(models, b.byModel)
			mergeCounts(paths, b.byPath)
			mergeCounts(profiles, b.byProfile)
		}
		rep.Series = append(rep.Series, p)
	}
	c.mu.Unlock()

	if latCount > 0 {
		rep.AvgLatencyMS = float64(latSum) / float64(latCount)
	}
	if rep.Total > 0 {
		rep.FlaggedRate = float64(rep.Flagged) / float64(rep.Total)
		rep.ErrorRate = float64(rep.Errors) / float64(rep.Total)
	}
	rep.TopCategories = topN(cats, 10)
	rep.TopModels = topN(models, 10)
	rep.ByPath = topN(paths, 10)
	rep.ByProfile = topN(profiles, 10)
	return rep
}

func mergeCounts(dst, src map[string]int64) {
	for k, v := range src {
		dst[k] += v
	}
}

func topN(m map[string]int64, n int) []LabelCount {
	out := make([]LabelCount, 0, len(m))
	for k, v := range m {
		out = append(out, LabelCount{Label: k, Count: v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count == out[j].Count {
			return out[i].Label < out[j].Label
		}
		return out[i].Count > out[j].Count
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}
