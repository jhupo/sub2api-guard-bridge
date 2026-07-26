package stats

import (
	"sync"
	"testing"
	"time"
)

func fixedClock(base time.Time) (*Collector, func(time.Duration)) {
	now := base
	c := New()
	c.now = func() time.Time { return now }
	return c, func(d time.Duration) { now = now.Add(d) }
}

func TestReportAggregatesOutcomes(t *testing.T) {
	c, _ := fixedClock(time.Unix(1_700_000_000, 0))
	c.Add(Sample{Outcome: OutcomeSafe, Path: "/v1/moderations", Model: "m1", LatencyMS: 10})
	c.Add(Sample{Outcome: OutcomeUnsafe, Path: "/v1/moderations", Model: "m1", Categories: []string{"violence"}, Flagged: true, LatencyMS: 30})
	c.Add(Sample{Outcome: OutcomeFailOpen, Path: "/v1/moderations", Model: "m2", LatencyMS: 2500})
	c.Add(Sample{Outcome: OutcomeLimited, Path: "/v1/moderations", Model: "m2"})

	r := c.Report(60)
	if r.Total != 4 || r.Safe != 1 || r.Unsafe != 1 || r.FailOpen != 1 || r.Limited != 1 {
		t.Fatalf("unexpected totals: %+v", r)
	}
	if r.Flagged != 1 || r.FlaggedRate != 0.25 {
		t.Fatalf("flagged=%d rate=%v", r.Flagged, r.FlaggedRate)
	}
	// limited requests never reached upstream, so they must not skew latency
	wantAvg := float64(10+30+2500) / 3
	if r.AvgLatencyMS != wantAvg {
		t.Fatalf("avg latency = %v, want %v", r.AvgLatencyMS, wantAvg)
	}
	if r.MaxLatencyMS != 2500 {
		t.Fatalf("max latency = %d", r.MaxLatencyMS)
	}
	if len(r.TopCategories) != 1 || r.TopCategories[0].Label != "violence" {
		t.Fatalf("top categories = %+v", r.TopCategories)
	}
	if len(r.Series) != 60 {
		t.Fatalf("series length = %d, want 60", len(r.Series))
	}
	if last := r.Series[len(r.Series)-1]; last.Total != 4 {
		t.Fatalf("latest bucket total = %d, want 4", last.Total)
	}
}

func TestReportDropsSamplesOlderThanWindow(t *testing.T) {
	c, advance := fixedClock(time.Unix(1_700_000_000, 0))
	c.Add(Sample{Outcome: OutcomeSafe})
	advance(90 * time.Minute)
	c.Add(Sample{Outcome: OutcomeUnsafe})

	r := c.Report(60)
	if r.Total != 1 || r.Unsafe != 1 || r.Safe != 0 {
		t.Fatalf("stale bucket leaked into window: %+v", r)
	}
}

func TestBucketReuseAfterFullWrap(t *testing.T) {
	c, advance := fixedClock(time.Unix(1_700_000_000, 0))
	c.Add(Sample{Outcome: OutcomeSafe})
	// exactly one full ring later the same slot index is reused
	advance(Window * time.Minute)
	c.Add(Sample{Outcome: OutcomeUnsafe})

	r := c.Report(Window)
	if r.Total != 1 || r.Safe != 0 || r.Unsafe != 1 {
		t.Fatalf("wrapped bucket was not reset: %+v", r)
	}
}

func TestLabelCardinalityIsCapped(t *testing.T) {
	c, _ := fixedClock(time.Unix(1_700_000_000, 0))
	for i := 0; i < 500; i++ {
		c.Add(Sample{Outcome: OutcomeSafe, Model: string(rune('a'+i%26)) + string(rune('a'+i/26))})
	}
	c.mu.Lock()
	size := len(c.buckets[int((c.now().Unix()/60)%Window)].byModel)
	c.mu.Unlock()
	if size > maxLabelsPerBucket+1 { // +1 for the "(other)" sentinel
		t.Fatalf("label map grew to %d entries, want <= %d", size, maxLabelsPerBucket+1)
	}
}

func TestConcurrentAddAndReport(t *testing.T) {
	// exercises the collector from many goroutines; under `go test -race`
	// (CI) this fails loudly on any unsynchronized field access.
	c := New()
	outcomes := []Outcome{OutcomeSafe, OutcomeUnsafe, OutcomeControversial, OutcomeFailOpen, OutcomeError, OutcomeLimited}
	var wg sync.WaitGroup
	for w := 0; w < 8; w++ {
		wg.Add(1)
		go func(base int) {
			defer wg.Done()
			for i := 0; i < 500; i++ {
				c.Add(Sample{
					Outcome:    outcomes[(base+i)%len(outcomes)],
					Path:       "/v1/moderations",
					Model:      "m",
					Categories: []string{"violence"},
					Flagged:    i%2 == 0,
					LatencyMS:  int64(i % 40),
				})
			}
		}(w)
	}
	for r := 0; r < 4; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				_ = c.Report(60)
			}
		}()
	}
	wg.Wait()

	rep := c.Report(60)
	if rep.Total != 8*500 {
		t.Fatalf("total = %d, want %d", rep.Total, 8*500)
	}
}

func TestReportClampsWindow(t *testing.T) {
	c, _ := fixedClock(time.Unix(1_700_000_000, 0))
	if got := c.Report(0).WindowMinutes; got != 60 {
		t.Fatalf("Report(0) window = %d, want 60", got)
	}
	if got := c.Report(99999).WindowMinutes; got != 60 {
		t.Fatalf("Report(99999) window = %d, want 60", got)
	}
	if got := c.Report(Window).WindowMinutes; got != Window {
		t.Fatalf("Report(Window) window = %d", got)
	}
}
