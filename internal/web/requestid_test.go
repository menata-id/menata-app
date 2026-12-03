package web

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
)

var hex32 = regexp.MustCompile(`^[0-9a-f]{32}$`)

// serve runs one request through requestID around h and returns the recorder and the id h saw on its ctx.
func serveWithRequestID(t *testing.T, h http.HandlerFunc, header string) (*httptest.ResponseRecorder, string) {
	t.Helper()
	var seen string
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	if header != "" {
		req.Header.Set("X-Request-Id", header)
	}
	requestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = RequestIDFrom(r.Context())
		h(w, r)
	})).ServeHTTP(rec, req)
	return rec, seen
}

// TestRequestIDIsMintedAndEchoed: a request with none gets a fresh 32-hex id on the response and on its ctx (so a
// log line and the page a person reports agree), and two requests never share one.
func TestRequestIDIsMintedAndEchoed(t *testing.T) {
	rec, seen := serveWithRequestID(t, func(http.ResponseWriter, *http.Request) {}, "")
	got := rec.Header().Get("X-Request-Id")
	if !hex32.MatchString(got) {
		t.Fatalf("minted id %q is not 32 hex characters", got)
	}
	if seen != got {
		t.Errorf("ctx carries %q but the response header says %q", seen, got)
	}
	rec2, _ := serveWithRequestID(t, func(http.ResponseWriter, *http.Request) {}, "")
	if rec2.Header().Get("X-Request-Id") == got {
		t.Errorf("two requests were given the same id %q", got)
	}
}

// TestRequestIDKeepsAProxysAndRefusesAnythingElse: the reverse proxy's id is kept so one id follows the request
// across both logs; a value that could forge a log line (a newline, a space), or that is long enough to bloat every
// line, is replaced rather than echoed.
func TestRequestIDKeepsAProxysAndRefusesAnythingElse(t *testing.T) {
	rec, seen := serveWithRequestID(t, func(http.ResponseWriter, *http.Request) {}, "caddy-7f3a.9_B")
	if rec.Header().Get("X-Request-Id") != "caddy-7f3a.9_B" || seen != "caddy-7f3a.9_B" {
		t.Errorf("a well-formed proxy id was not kept: header %q ctx %q", rec.Header().Get("X-Request-Id"), seen)
	}
	for name, bad := range map[string]string{
		"space":   "a b",
		"newline": "abc\nANOMALY(panic) forged",
		"quote":   `a"b`,
		"long":    strings.Repeat("a", 129),
	} {
		rec, _ := serveWithRequestID(t, func(http.ResponseWriter, *http.Request) {}, bad)
		if got := rec.Header().Get("X-Request-Id"); !hex32.MatchString(got) {
			t.Errorf("%s: a malformed incoming id was echoed or not replaced: %q", name, got)
		}
	}
}

// TestAPanickingHandlerAnswers500WithItsRequestID: production had no recoverer (only the test harness did), so
// net/http cut the connection and the person saw a reset, not a page. The answer is a 500 that names the request id.
func TestAPanickingHandlerAnswers500WithItsRequestID(t *testing.T) {
	var buf bytes.Buffer
	prev := panicLog
	panicLog = log.New(DedupePanics(&buf), "", 0)
	defer func() { panicLog = prev }()

	rec := httptest.NewRecorder()
	h := requestID(recoverRequest(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") })))
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("a panicking handler answered %d, want 500", rec.Code)
	}
	id := rec.Header().Get("X-Request-Id")
	if !hex32.MatchString(id) || !strings.Contains(rec.Body.String(), id) {
		t.Errorf("the 500 does not name its request id %q:\n%s", id, rec.Body.String())
	}
	out := buf.String()
	if !strings.Contains(out, "http: panic serving") || !strings.Contains(out, "boom") || !strings.Contains(out, "rid="+id) {
		t.Errorf("the panic was not logged with its message and request id:\n%s", out)
	}
}

// TestARepeatedPanicIsStillDedupedAfterRecovery: the stack of a route polled by an open tab was a quarter of the log
// (2026-09-30); recovering here must keep going through DedupePanics, or the fix would bring that back.
func TestARepeatedPanicIsStillDedupedAfterRecovery(t *testing.T) {
	var buf bytes.Buffer
	prev := panicLog
	panicLog = log.New(DedupePanics(&buf), "", 0)
	defer func() { panicLog = prev }()

	h := recoverRequest(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("same cause") }))
	for i := 0; i < 3; i++ {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/x", nil))
	}
	if n := strings.Count(buf.String(), "[running]:"); n != 1 {
		t.Errorf("%d stacks were written for one repeated cause, want 1:\n%s", n, buf.String())
	}
}

// TestARecoveredPanicAfterTheHeaderIsNotAnotherResponse: once a handler has begun answering, a second status line
// is an error of its own; the recoverer only logs then.
func TestARecoveredPanicAfterTheHeaderKeepsTheStatus(t *testing.T) {
	prev := panicLog
	panicLog = log.New(DedupePanics(&bytes.Buffer{}), "", 0)
	defer func() { panicLog = prev }()

	rec := httptest.NewRecorder()
	recoverRequest(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		panic("late")
	})).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))
	if rec.Code != http.StatusAccepted {
		t.Errorf("status became %d after a panic that came after the 202", rec.Code)
	}
}

// TestAbortedHandlersStayAborted: http.ErrAbortHandler is net/http's own "drop this connection" signal (a
// streaming copy whose client left); turning it into a 500 would write into a dead connection and log noise.
func TestAbortedHandlersStayAborted(t *testing.T) {
	defer func() {
		if r := recover(); r != http.ErrAbortHandler {
			t.Errorf("recoverRequest swallowed http.ErrAbortHandler (got %v)", r)
		}
	}()
	recoverRequest(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) })).
		ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/x", nil))
}

// TestDiagnosticLineCarriesTheRequestID: the line a periodic review greps names the same id the person was shown.
// It closes the line, after ws=, so everything read by position or by name stays where it was.
func TestDiagnosticLineCarriesTheRequestID(t *testing.T) {
	var buf bytes.Buffer
	flags := log.Flags()
	log.SetFlags(0)
	log.SetOutput(&buf)
	defer func() { log.SetOutput(os.Stderr); log.SetFlags(flags) }()

	rec := httptest.NewRecorder()
	requestID(queryDiagnostics(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/t", nil))

	id := rec.Header().Get("X-Request-Id")
	if !strings.Contains(buf.String(), " rid="+id) || !strings.HasSuffix(strings.TrimSpace(buf.String()), "rid="+id) {
		t.Errorf("the request line does not end with rid=%s:\n%s", id, buf.String())
	}
}

// TestRoutesInstallTheRequestIDAndRecoveryFirst reads router.go: the two are the first middleware Routes registers,
// so a panic in any later one (csrf, auth, workspace resolution) is still answered and still carries an id. The
// panic test above passes against whatever it is given, so only this one can notice the line being removed or moved.
func TestRoutesInstallTheRequestIDAndRecoveryFirst(t *testing.T) {
	src, err := os.ReadFile("router.go")
	if err != nil {
		t.Fatal(err)
	}
	var uses []string
	for _, l := range strings.Split(string(src), "\n") {
		if l = strings.TrimSpace(l); strings.HasPrefix(l, "r.Use(") {
			uses = append(uses, l)
		}
	}
	if len(uses) < 3 || uses[0] != "r.Use(requestID)" || uses[1] != "r.Use(recoverRequest)" {
		t.Errorf("Routes must register requestID then recoverRequest before any other r.Use; got %v", uses)
	}
}
