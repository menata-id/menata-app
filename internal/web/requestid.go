package web

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"runtime/debug"

	chimw "github.com/go-chi/chi/v5/middleware"
)

// requestIDHeader names the request on the wire. Caddy (or any proxy) may send one; the response always carries one,
// so a person who reports an error can quote it and the log line for that request is one grep away.
const requestIDHeader = "X-Request-Id"

type requestIDKey struct{}

// RequestIDFrom is the id of the request ctx belongs to, "" outside a request. It reads ctx and nothing else, so
// code that is handed only a context (a store, a service) can put the id in what it logs.
func RequestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// maxRequestIDLength bounds an id taken from outside: it is copied into every log line of the request.
const maxRequestIDLength = 128

// validRequestID accepts what a proxy or a tracing library actually sends (letters, digits, '-', '_', '.') and
// nothing that could forge a log line or break the field's one-token shape: no space, no quote, no control byte.
func validRequestID(s string) bool {
	if s == "" || len(s) > maxRequestIDLength {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '_', c == '.':
		default:
			return false
		}
	}
	return true
}

func newRequestID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// crypto/rand does not fail on a working host; an id that is not unique is still better than a request
		// that is not served.
		return "0000000000000000000000000000requ"
	}
	return hex.EncodeToString(b[:])
}

// requestID is the outermost middleware (TestRoutesInstallTheRequestIDAndRecoveryFirst): it keeps a well-formed
// X-Request-Id the proxy sent or mints one, puts it on the response before anything can fail, and on the request's
// ctx for queryDiagnostics and recoverRequest to print.
func requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		id := req.Header.Get(requestIDHeader)
		if !validRequestID(id) {
			id = newRequestID()
		}
		w.Header().Set(requestIDHeader, id)
		next.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), requestIDKey{}, id)))
	})
}

// panicLog is where a recovered panic goes. It is the same dedupe the http.Server's own ErrorLog uses, because
// recovering here means net/http never sees the panic to print it: without it one broken route polled by an open
// tab would write its forty-line stack again on every poll (2026-09-30, panicdedupe.go).
var panicLog = ServerErrorLog()

// recoverRequest turns a panic in any later middleware or handler into a 500 that names the request id, and logs it
// in the shape DedupePanics reads ("http: panic serving <addr>: <message>" first, then the id, then the stack).
// Until 2026-12-03 production had none: only the test harness installed chi's Recoverer, so net/http cut the
// connection and the person saw a reset instead of a page, with no id to quote.
//
// http.ErrAbortHandler is net/http's own "drop this connection" and passes through. When the handler had already begun
// answering, the status it sent stands; a second one would only be an error of its own.
func recoverRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		ww := chimw.NewWrapResponseWriter(w, req.ProtoMajor)
		defer func() {
			rec := recover()
			if rec == nil {
				return
			}
			if rec == http.ErrAbortHandler {
				panic(rec)
			}
			panicLog.Printf("http: panic serving %s: %v\nrid=%s\n%s", req.RemoteAddr, rec, RequestIDFrom(req.Context()), debug.Stack())
			if ww.Status() == 0 {
				http.Error(ww, fmt.Sprintf("Internal Server Error (request %s)", RequestIDFrom(req.Context())), http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(ww, req)
	})
}

// requestIDField is the closing field of the request line: " rid=<id>", or "" when the request never went through
// requestID (a unit test of one middleware). Printed last so the fields read by position or by name keep their place.
func requestIDField(ctx context.Context) string {
	if id := RequestIDFrom(ctx); id != "" {
		return " rid=" + id
	}
	return ""
}
