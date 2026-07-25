package concurrency

import (
	"context"
	"errors"
	"sync/atomic"
	"time"
)

var ErrLimited = errors.New("max inflight exceeded")

// Limiter is a dynamically resizable concurrency gate.
// Safe for concurrent Acquire/Release/SetMax.
type Limiter struct {
	cur atomic.Int64
	max atomic.Int64
}

func NewLimiter(max int) *Limiter {
	if max <= 0 {
		max = 256
	}
	l := &Limiter{}
	l.max.Store(int64(max))
	return l
}

func (l *Limiter) Max() int     { return int(l.max.Load()) }
func (l *Limiter) Inflight() int { return int(l.cur.Load()) }

func (l *Limiter) SetMax(max int) {
	if max <= 0 {
		max = 1
	}
	l.max.Store(int64(max))
}

// Acquire tries to take a slot. wait<=0: non-blocking; wait>0: poll until deadline.
func (l *Limiter) Acquire(ctx context.Context, wait time.Duration) (func(), error) {
	try := func() bool {
		for {
			cur := l.cur.Load()
			max := l.max.Load()
			if cur >= max {
				return false
			}
			if l.cur.CompareAndSwap(cur, cur+1) {
				return true
			}
		}
	}
	if try() {
		return l.release, nil
	}
	if wait <= 0 {
		return nil, ErrLimited
	}
	deadline := time.Now().Add(wait)
	ticker := time.NewTicker(2 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
			if try() {
				return l.release, nil
			}
			if time.Now().After(deadline) {
				return nil, ErrLimited
			}
		}
	}
}

func (l *Limiter) release() {
	for {
		cur := l.cur.Load()
		if cur <= 0 {
			return
		}
		if l.cur.CompareAndSwap(cur, cur-1) {
			return
		}
	}
}