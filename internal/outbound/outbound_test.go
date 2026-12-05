package outbound

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// answers serves the given statuses in turn (the last repeats) and records each body it was sent.
func answers(t *testing.T, retryAfter string, statuses ...int) (*httptest.Server, *atomic.Int32, *[]string) {
	t.Helper()
	var n atomic.Int32
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		i := int(n.Add(1)) - 1
		if i >= len(statuses) {
			i = len(statuses) - 1
		}
		if retryAfter != "" {
			w.Header().Set("Retry-After", retryAfter)
		}
		w.WriteHeader(statuses[i])
	}))
	t.Cleanup(srv.Close)
	return srv, &n, &bodies
}

func noWait(waits *[]time.Duration) func(context.Context, time.Duration) error {
	return func(_ context.Context, d time.Duration) error { *waits = append(*waits, d); return nil }
}

func post(t *testing.T, ctx context.Context, url string) *http.Request {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader("payload"))
	if err != nil {
		t.Fatal(err)
	}
	return req
}

func TestANotNowAnswerIsRetriedAfterTheWaitItAskedFor(t *testing.T) {
	srv, n, bodies := answers(t, "2", 429, 200)
	var waits []time.Duration
	c := Client{HTTP: srv.Client(), Attempts: 2, Sleep: noWait(&waits)}
	resp, err := c.Do(post(t, context.Background(), srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != 200 || n.Load() != 2 {
		t.Fatalf("status %d after %d sends, want 200 after 2", resp.StatusCode, n.Load())
	}
	if len(waits) != 1 || waits[0] != 2*time.Second {
		t.Errorf("waited %v, want [2s] (the Retry-After)", waits)
	}
	if got := *bodies; len(got) != 2 || got[0] != "payload" || got[1] != "payload" {
		t.Errorf("bodies sent = %q, want the payload both times", got)
	}
}

func TestAnAnswerNoRetryCanCureIsReturnedAtOnce(t *testing.T) {
	for _, status := range []int{402, 401, 403, 400, 500} {
		srv, n, _ := answers(t, "", status)
		c := Client{HTTP: srv.Client(), Attempts: 3, Sleep: noWait(new([]time.Duration))}
		resp, err := c.Do(post(t, context.Background(), srv.URL))
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != status || n.Load() != 1 {
			t.Errorf("%d: status %d after %d sends, want it returned after 1", status, resp.StatusCode, n.Load())
		}
	}
}

func TestAServiceThatAsksForALongWaitIsAnsweredWithItsOwnReply(t *testing.T) {
	srv, n, _ := answers(t, "600", 429, 200)
	c := Client{HTTP: srv.Client(), Attempts: 3, MaxWait: 5 * time.Second, Sleep: noWait(new([]time.Duration))}
	resp, err := c.Do(post(t, context.Background(), srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != 429 || n.Load() != 1 {
		t.Errorf("status %d after %d sends, want the 429 after 1 (10 minutes is not a wait to hold a request for)", resp.StatusCode, n.Load())
	}
}

func TestRetriesStopAtTheAttemptLimitAndReturnTheLastAnswer(t *testing.T) {
	srv, n, _ := answers(t, "0", 503)
	c := Client{HTTP: srv.Client(), Attempts: 3, Sleep: noWait(new([]time.Duration))}
	resp, err := c.Do(post(t, context.Background(), srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != 503 || n.Load() != 3 {
		t.Errorf("status %d after %d sends, want 503 after 3", resp.StatusCode, n.Load())
	}
}

func TestNoRetryIsStartedPastTheCallersDeadline(t *testing.T) {
	srv, n, _ := answers(t, "5", 429, 200)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	c := Client{HTTP: srv.Client(), Attempts: 3, MaxWait: time.Minute, Sleep: noWait(new([]time.Duration))}
	resp, err := c.Do(post(t, ctx, srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != 429 || n.Load() != 1 {
		t.Errorf("status %d after %d sends, want the 429 after 1 (the wait would outlive the deadline)", resp.StatusCode, n.Load())
	}
}

func TestAConnectionRefusedIsRetriedButATimeoutIsNot(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close() // nothing listens now
	var waits []time.Duration
	c := Client{HTTP: &http.Client{Timeout: time.Second}, Attempts: 3, Sleep: noWait(&waits)}
	if _, err := c.Do(post(t, context.Background(), url)); err == nil {
		t.Fatal("a closed port answered")
	}
	if len(waits) != 2 {
		t.Errorf("waited %d times for a refused connection, want 2 (3 attempts)", len(waits))
	}

	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(500 * time.Millisecond) }))
	defer slow.Close()
	waits = nil
	c = Client{HTTP: &http.Client{Timeout: 50 * time.Millisecond}, Attempts: 3, Sleep: noWait(&waits)}
	if _, err := c.Do(post(t, context.Background(), slow.URL)); err == nil {
		t.Fatal("a slow server answered inside its timeout")
	}
	if len(waits) != 0 {
		t.Errorf("a timed-out request was retried %d times; it had already spent its budget", len(waits))
	}
}
