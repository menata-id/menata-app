package applog

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

// emit runs f with the std logger writing to a buffer, with the date prefix and nothing else.
func emit(t *testing.T, f func()) string {
	t.Helper()
	var buf bytes.Buffer
	out, flags := log.Writer(), log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(log.LstdFlags)
	defer func() { log.SetOutput(out); log.SetFlags(flags) }()
	f()
	return buf.String()
}

var datePrefix = regexp.MustCompile(`^\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2} `)

// withoutDate drops the timestamp so two lines written a second apart compare.
func withoutDate(s string) string { return datePrefix.ReplaceAllString(s, "") }

// TestHandlerWritesWhatLogPrintfWrote is the whole claim a migration of an existing line rests on: the structured call and
// the format string it replaces print the same bytes. The cases are the shapes the contract lines have today.
func TestHandlerWritesWhatLogPrintfWrote(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name string
		old  func()
		new  func()
	}{
		{"unquoted fields",
			func() { log.Printf("APP-SWITCH app=%s workspace=%s inactive=%v", "app_a", "ws_a", true) },
			func() { L.InfoContext(ctx, "APP-SWITCH", "app", "app_a", "workspace", "ws_a", "inactive", true) }},
		{"an empty value stays empty, as %s printed it",
			func() { log.Printf("AI-REJECT stage=%s workspace=%s", "publish", "") },
			func() { L.InfoContext(ctx, "AI-REJECT", "stage", "publish", "workspace", "") }},
		{"quoted fields",
			func() { log.Printf("AI-GAP requested=%q key=%s ideal=%q", `a "board"`, "board-view", "A board.") },
			func() {
				L.InfoContext(ctx, "AI-GAP", "requested", Q(`a "board"`), "key", "board-view", "ideal", Q("A board."))
			}},
		{"ints",
			func() { log.Printf("BUILDER-APPLY app=%s ops=%d", "app_a", 3) },
			func() { L.InfoContext(ctx, "BUILDER-APPLY", "app", "app_a", "ops", 3) }},
		{"durations print as %s did",
			func() { log.Printf("AI-EXTRACT took=%s", 1500*time.Millisecond) },
			func() { L.InfoContext(ctx, "AI-EXTRACT", "took", 1500*time.Millisecond) }},
		{"an error prints its text",
			func() { log.Printf("READY-FAIL cause=%v", errors.New("dial refused")) },
			func() { L.InfoContext(ctx, "READY-FAIL", "cause", errors.New("dial refused")) }},
		{"the request id closes the line",
			func() { log.Printf("ASSISTANT-LIMIT ws=%s turns_user=%d/%d rid=%s", "ws_a", 41, 40, "abc") },
			func() {
				L.InfoContext(WithRequestID(ctx, "abc"), "ASSISTANT-LIMIT", "ws", "ws_a", "turns_user", fmt.Sprintf("%d/%d", 41, 40))
			}},
		{"a message alone",
			func() { log.Printf("menata-app stopped") },
			func() { L.InfoContext(ctx, "menata-app stopped") }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			want, got := emit(t, c.old), emit(t, c.new)
			if !datePrefix.MatchString(got) {
				t.Fatalf("the line has no date prefix every reader anchors on: %q", got)
			}
			if withoutDate(got) != withoutDate(want) {
				t.Errorf("structured call and log.Printf disagree:\n  log.Printf: %q\n  applog:     %q", withoutDate(want), withoutDate(got))
			}
		})
	}
}

// Warnings and errors say so after the attributes and before the request id, which stays last.
func TestWarnAndErrorAddTheirLevelBeforeTheRequestID(t *testing.T) {
	ctx := WithRequestID(context.Background(), "abc")
	if got := withoutDate(emit(t, func() { L.WarnContext(ctx, "snapshot failed", "file", "a.yaml") })); got != "snapshot failed file=a.yaml lvl=WARN rid=abc\n" {
		t.Errorf("warn: %q", got)
	}
	if got := withoutDate(emit(t, func() { L.ErrorContext(ctx, "internal error", "err", errors.New("boom")) })); got != "internal error err=boom lvl=ERROR rid=abc\n" {
		t.Errorf("error: %q", got)
	}
	if got := withoutDate(emit(t, func() { L.Info("no request here") })); got != "no request here\n" {
		t.Errorf("a line outside a request printed %q", got)
	}
}

// Debug records are not written (the threshold is INFO); and one record is exactly one line.
func TestDebugIsDroppedAndOneRecordIsOneLine(t *testing.T) {
	if got := emit(t, func() { L.Debug("noise") }); got != "" {
		t.Errorf("a debug record was written: %q", got)
	}
	if got := emit(t, func() { L.Info("x", "a", 1) }); strings.Count(got, "\n") != 1 {
		t.Errorf("want one line, got %q", got)
	}
}

// The handler writes through the std logger (that is what keeps the date prefix and every test's capture) and so must never be
// installed as the slog default: slog.SetDefault points log.Printf at the default handler, and a handler that writes through
// log would then call itself. Read from the source, because the failure is a stack overflow, not a test failure.
func TestTheHandlerWritesThroughTheStdLoggerAndNeverInstallsItself(t *testing.T) {
	src, err := os.ReadFile("applog.go")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(src), "SetDefault(") {
		t.Error("applog installs a default logger")
	}
	if !strings.Contains(string(src), "log.Output(3, ") {
		t.Error("the handler no longer writes through the std logger, so the date prefix and every test capture are gone")
	}
}
