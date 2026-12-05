// Package limiter is a token bucket per key, in memory: the pace limit for a route that spends money or a shared resource
// (the model provider), keyed by who is spending it -- (Workspace, person), never the address alone, so one noisy person
// cannot use up another's turn and one Workspace's script cannot be hidden behind a shared proxy.
//
// It limits a burst, not a total: the hourly totals stay with the stored counts that survive a restart
// (web.overAssistantBudget, the document reader's count). A restart empties the buckets, which only lets a short burst
// through once; that is the cost of keeping no state, and it is why the buckets are small. With more than one process
// they would not be shared (the outbox, which is in the database, is).
package limiter

import (
	"sync"
	"time"
)

// Buckets holds one bucket per key. The zero value is not usable; use New.
type Buckets struct {
	mu    sync.Mutex
	burst float64
	every time.Duration // one token returns this often
	now   func() time.Time
	m     map[string]*bucket
	swept time.Time
}

type bucket struct {
	tokens float64
	at     time.Time
}

// New returns Buckets that allow a burst of `burst` calls and then one per `every`.
func New(burst int, every time.Duration) *Buckets {
	return &Buckets{burst: float64(max(burst, 1)), every: every, now: time.Now, m: map[string]*bucket{}}
}

// WithClock replaces the clock, for tests.
func (b *Buckets) WithClock(now func() time.Time) *Buckets { b.now = now; return b }

// Allow takes one token from key's bucket. When none is left it takes nothing and returns how long until one is.
func (b *Buckets) Allow(key string) (ok bool, wait time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	b.sweep(now)
	k := b.m[key]
	if k == nil {
		k = &bucket{tokens: b.burst, at: now}
		b.m[key] = k
	}
	k.tokens = min(b.burst, k.tokens+float64(now.Sub(k.at))/float64(b.every))
	k.at = now
	if k.tokens >= 1 {
		k.tokens--
		return true, 0
	}
	return false, time.Duration((1 - k.tokens) * float64(b.every))
}

// sweep forgets keys whose bucket has refilled completely: they cannot be told apart from a key never seen, so the map
// holds only people who spent a token recently. Run at most once a minute.
func (b *Buckets) sweep(now time.Time) {
	if now.Sub(b.swept) < time.Minute {
		return
	}
	b.swept = now
	for key, k := range b.m {
		if k.tokens+float64(now.Sub(k.at))/float64(b.every) >= b.burst {
			delete(b.m, key)
		}
	}
}
