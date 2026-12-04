package web

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func probe(check func(context.Context) error) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	readiness(check).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ready", nil))
	return rec
}

func TestReadyAnswers200WhenTheCheckPassesAndWhenThereIsNone(t *testing.T) {
	for name, check := range map[string]func(context.Context) error{
		"passing": func(context.Context) error { return nil },
		"none":    nil,
	} {
		if rec := probe(check); rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: got %d cache-control %q, want 200 no-store", name, rec.Code, rec.Header().Get("Cache-Control"))
		}
	}
}

// The cause of a failure is for the log; the probe is public and its body must not carry a driver message.
func TestReadyAnswers503WithoutTheCause(t *testing.T) {
	rec := probe(func(context.Context) error { return errors.New("dial tcp 10.0.0.5:5432: secret-host refused") })
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("got %d, want 503", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "secret-host") {
		t.Errorf("the body leaks the cause: %q", rec.Body.String())
	}
}

// A check that never returns must still be answered inside readyTimeout: the check is handed a ctx that ends.
func TestReadyGivesTheCheckADeadline(t *testing.T) {
	start := time.Now()
	rec := probe(func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() })
	if rec.Code != http.StatusServiceUnavailable || time.Since(start) > readyTimeout+time.Second {
		t.Errorf("a hanging check answered %d after %s, want 503 within about %s", rec.Code, time.Since(start), readyTimeout)
	}
}

// TestRoutesServeReadyFromDepsReady reads router.go: /ready must be wired to Deps.Ready, or a probe would answer 200
// whatever the database does. The tests above pass against whatever they are handed, so only this one notices.
func TestRoutesServeReadyFromDepsReady(t *testing.T) {
	src, err := os.ReadFile("router.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), `r.Get("/ready", readiness(d.Ready))`) {
		t.Error(`Routes must register r.Get("/ready", readiness(d.Ready))`)
	}
}
