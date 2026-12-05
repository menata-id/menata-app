package limiter

import (
	"testing"
	"time"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func TestABurstIsAllowedThenPaced(t *testing.T) {
	c := &clock{t: time.Unix(1000, 0)}
	b := New(3, 10*time.Second).WithClock(c.now)
	for i := 0; i < 3; i++ {
		if ok, _ := b.Allow("a"); !ok {
			t.Fatalf("call %d of the burst was refused", i+1)
		}
	}
	ok, wait := b.Allow("a")
	if ok || wait != 10*time.Second {
		t.Fatalf("4th call: ok=%v wait=%v, want refused with a 10s wait", ok, wait)
	}
	c.t = c.t.Add(4 * time.Second)
	if _, wait := b.Allow("a"); wait != 6*time.Second {
		t.Errorf("after 4s the wait is %v, want 6s", wait)
	}
	c.t = c.t.Add(6 * time.Second)
	if ok, _ := b.Allow("a"); !ok {
		t.Error("a token returned after one interval, but the call was refused")
	}
}

func TestOnePersonsBurstIsNotAnothers(t *testing.T) {
	c := &clock{t: time.Unix(1000, 0)}
	b := New(1, time.Minute).WithClock(c.now)
	if ok, _ := b.Allow("ws1|u1"); !ok {
		t.Fatal("first call refused")
	}
	if ok, _ := b.Allow("ws1|u1"); ok {
		t.Fatal("second call by the same person allowed")
	}
	if ok, _ := b.Allow("ws1|u2"); !ok {
		t.Error("another person in the same Workspace was refused for u1's spending")
	}
	if ok, _ := b.Allow("ws2|u1"); !ok {
		t.Error("the same person id in another Workspace was refused")
	}
}

func TestRefilledBucketsAreForgotten(t *testing.T) {
	c := &clock{t: time.Unix(1000, 0)}
	b := New(2, time.Second).WithClock(c.now)
	for i := 0; i < 100; i++ {
		b.Allow(string(rune('a'+i%26)) + string(rune('A'+i/26)))
	}
	c.t = c.t.Add(5 * time.Minute)
	b.Allow("fresh")
	if len(b.m) != 1 {
		t.Errorf("%d keys held after everyone refilled, want only the one just seen", len(b.m))
	}
}
