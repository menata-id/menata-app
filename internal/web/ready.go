package web

import (
	"context"
	"log"
	"net/http"
	"time"
)

// readyTimeout bounds the readiness check: a probe that hangs on a stuck database must answer "not ready", not hang
// with it.
const readyTimeout = 2 * time.Second

// readiness answers GET /ready: 200 when check returns nil, 503 when it fails. It is the second of two questions a
// proxy or an operator asks. /health says the process is alive and answers without touching anything; /ready says
// the process can do its job now (its database answers, and it has not begun stopping), so a deploy or a restart can
// hold traffic until it does and stop sending it before the process goes. The body never carries the cause: the probe
// is public, and the cause (a connection string's host, a driver message) is for the log. A nil check is ready, for a
// Deps that has no dependency to ask about (a unit test).
func readiness(check func(context.Context) error) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if check != nil {
			ctx, cancel := context.WithTimeout(req.Context(), readyTimeout)
			defer cancel()
			if err := check(ctx); err != nil {
				log.Printf("READY-FAIL: %v%s", err, requestIDField(req.Context()))
				http.Error(w, "not ready", http.StatusServiceUnavailable)
				return
			}
		}
		_, _ = w.Write([]byte("ready")) // a failed write of a probe body is not actionable
	}
}
