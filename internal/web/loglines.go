package web

import (
	"context"
	"log"
	"log/slog"
	"net/http"
	"time"

	"menata.app/internal/aiassist"
	"menata.app/internal/applog"
)

// The lines below are read by name by a person's script or by a test (the log-review guide; internal/web/logcontract_test.go
// holds every one of them against its reader). Each lives in a function of its own so the shape has one home and one
// test; the format string is the contract, and a change to it is a change to the reader in the same commit.

func logAppSwitch(appID, workspaceID string, inactive bool) {
	log.Printf("APP-SWITCH app=%s workspace=%s inactive=%v", appID, workspaceID, inactive)
}

func logAppUndo(appID, workspaceID string) {
	log.Printf("APP-UNDO app=%s workspace=%s", appID, workspaceID)
}

func logBuilderApply(appID, workspaceID string, ops int) {
	log.Printf("BUILDER-APPLY app=%s workspace=%s ops=%d", appID, workspaceID, ops)
}

// logAIProvider is one line a script can read by name: what failed, with which status, for which session.
func logAIProvider(fault aiassist.Fault, status int, sessionID string) {
	log.Printf("AI-PROVIDER fault=%s status=%d session=%s", fault, status, sessionID)
}

// logAIGap is one AI-GAP line (ai-gap-report.sh). The fields that existed first keep their places; a reader picks each by name.
func logAIGap(workspaceID, sessionID string, g aiassist.CapabilityGap) {
	log.Printf("AI-GAP kind=%s workspace=%s session=%s requested=%q note=%q key=%s class=%s ideal=%q shape=%q where=%q intent=%q benchmark=%q",
		g.Kind, workspaceID, sessionID, g.Requested, g.Note, g.CapabilityKey, g.Class, g.IdealCapability, g.WantedShape, g.Where, g.Intent, g.Benchmark)
}

func logExtractFailed(navID, machineID string, bytes int, after time.Duration, err error) {
	log.Printf("AI-EXTRACT-FAIL nav=%s machine=%s bytes=%d after=%s: %q", navID, machineID, bytes, after.Round(time.Millisecond), err.Error())
}

func logExtractEmpty(navID, machineID, extractionID string, bytes int, took time.Duration) {
	log.Printf("AI-EXTRACT-EMPTY nav=%s machine=%s extraction=%s bytes=%d took=%s", navID, machineID, extractionID, bytes, took.Round(time.Millisecond))
}

func logExtractSaved(navID, machineID, extractionID string, bytes, values, rows int, took time.Duration) {
	log.Printf("AI-EXTRACT nav=%s machine=%s extraction=%s bytes=%d values=%d rows=%d took=%s", navID, machineID, extractionID, bytes, values, rows, took.Round(time.Millisecond))
}

// logAssistantLimit: who, where, how far over which cap. rid= closes the line.
func logAssistantLimit(ctx context.Context, workspaceID, userID string, turnsUser, userCap, turnsWorkspace, workspaceCap int) {
	log.Printf("ASSISTANT-LIMIT ws=%s user=%s turns_user=%d/%d turns_workspace=%d/%d%s", workspaceID, userID, turnsUser, userCap, turnsWorkspace, workspaceCap, requestIDField(ctx))
}

// logReadyFail keeps the cause in the log; the probe's body never carries it.
func logReadyFail(ctx context.Context, cause error) {
	log.Printf("READY-FAIL: %v%s", cause, requestIDField(ctx))
}

// logFault writes one free-text failure line through applog: the message is the words the line always had (log-review.md
// §2.1 greps them as phrases), and the level and the request's id are appended after it (`lvl=ERROR rid=<id>`).
func logFault(ctx context.Context, level slog.Level, msg string) {
	applog.L.Log(ctx, level, msg)
}

// responseCtx carries the request id a handler that only holds the ResponseWriter can still read: the requestID
// middleware put it on the response before any handler ran.
func responseCtx(w http.ResponseWriter) context.Context {
	return applog.WithRequestID(context.Background(), w.Header().Get(requestIDHeader))
}
