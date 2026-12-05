package web

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"menata.app/internal/limiter"
)

// TestAPaidRouteIsPacedPerWorkspaceAndPerson: a burst gets through, the call after it is refused with a Retry-After that is a
// whole number of seconds, a refusal never reaches the handler (so it spends nothing at the provider), and another person, or the
// same id in another Workspace, still has a full bucket.
func TestAPaidRouteIsPacedPerWorkspaceAndPerson(t *testing.T) {
	reached := 0
	h := func(w http.ResponseWriter, r *http.Request) { reached++ }
	who := func(r *http.Request) (string, string) { return r.Header.Get("X-Test-Ws"), r.Header.Get("X-Test-User") }
	route := paced(limiter.New(2, 10*time.Second), "test-route", who, h)

	call := func(ws, user string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/x", nil)
		req.Header.Set("X-Test-Ws", ws)
		req.Header.Set("X-Test-User", user)
		rec := httptest.NewRecorder()
		route(rec, req)
		return rec
	}
	for i := 0; i < 2; i++ {
		if rec := call("ws1", "u1"); rec.Code != http.StatusOK {
			t.Fatalf("call %d of the burst answered %d", i+1, rec.Code)
		}
	}
	rec := call("ws1", "u1")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("the call after the burst answered %d, want 429", rec.Code)
	}
	if secs, err := strconv.Atoi(rec.Header().Get("Retry-After")); err != nil || secs < 1 || secs > 10 {
		t.Errorf("Retry-After = %q, want 1..10 seconds", rec.Header().Get("Retry-After"))
	}
	if reached != 2 {
		t.Errorf("the handler ran %d times, want 2 (a refusal must not reach it)", reached)
	}
	if rec := call("ws1", "u2"); rec.Code != http.StatusOK {
		t.Errorf("another person in the Workspace answered %d", rec.Code)
	}
	if rec := call("ws2", "u1"); rec.Code != http.StatusOK {
		t.Errorf("the same person id in another Workspace answered %d", rec.Code)
	}
}
