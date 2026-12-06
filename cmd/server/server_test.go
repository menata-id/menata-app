package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"regexp"
	"testing"
	"time"
)

// TestServerTimeoutsOutlastTheAIClient: every timeout is set (K20), and WriteTimeout stays above the 60s
// Gemini client timeout in internal/aiassist, so bounding the server cannot cut the assistant off mid-answer.
func TestServerTimeoutsOutlastTheAIClient(t *testing.T) {
	s := newServer(":0", http.NotFoundHandler())
	for name, d := range map[string]time.Duration{
		"ReadHeaderTimeout": s.ReadHeaderTimeout, "ReadTimeout": s.ReadTimeout,
		"WriteTimeout": s.WriteTimeout, "IdleTimeout": s.IdleTimeout,
	} {
		if d <= 0 {
			t.Errorf("%s is unset -- http.Server waits forever on that stage", name)
		}
	}
	const geminiClientTimeout = 60 * time.Second // internal/aiassist.NewClientFromConfig
	if s.WriteTimeout <= geminiClientTimeout {
		t.Errorf("WriteTimeout %v does not outlast the %v Gemini client timeout", s.WriteTimeout, geminiClientTimeout)
	}
}

// listenLocal opens the loopback listener a serve test hands to serve.
func listenLocal(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return ln
}

// TestShutdownLetsARequestInFlightFinish: SIGTERM (systemctl restart, a deploy) stops accepting new connections but the
// request already running is answered. Until 2026-12-03 main called ListenAndServe and nothing else, so a restart cut
// every request that was mid-answer, a Gemini call among them.
func TestShutdownLetsARequestInFlightFinish(t *testing.T) {
	started := make(chan struct{})
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		time.Sleep(300 * time.Millisecond)
		_, _ = w.Write([]byte("done"))
	})}
	ln := listenLocal(t)
	ctx, stop := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() { served <- serve(ctx, srv, ln, 5*time.Second) }()

	type result struct {
		body string
		err  error
	}
	got := make(chan result, 1)
	go func() {
		resp, err := http.Get("http://" + ln.Addr().String())
		if err != nil {
			got <- result{err: err}
			return
		}
		defer func() { _ = resp.Body.Close() }()
		b, _ := io.ReadAll(resp.Body)
		got <- result{body: string(b)}
	}()

	<-started
	stop() // the signal arrives while the handler is running
	if r := <-got; r.err != nil || r.body != "done" {
		t.Fatalf("the request in flight was not answered: body %q err %v", r.body, r.err)
	}
	if err := <-served; err != nil {
		t.Fatalf("serve returned %v after a clean shutdown", err)
	}
	if c, err := net.DialTimeout("tcp", ln.Addr().String(), time.Second); err == nil {
		_ = c.Close()
		t.Error("the listener still accepts connections after shutdown")
	}
}

// TestShutdownGivesUpAfterTheGrace: a request that outlives the grace must not hold the process (and the restart)
// forever; serve cuts it and says so.
func TestShutdownGivesUpAfterTheGrace(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	started := make(chan struct{})
	srv := &http.Server{Handler: http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		close(started)
		<-release
	})}
	ln := listenLocal(t)
	ctx, stop := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() { served <- serve(ctx, srv, ln, 100*time.Millisecond) }()
	go func() { _, _ = http.Get("http://" + ln.Addr().String()) }()
	<-started
	stop()
	select {
	case err := <-served:
		if err == nil {
			t.Error("serve reported a clean shutdown although a request was cut")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("serve did not return after the grace ran out")
	}
}

// TestServeReportsAListenerFailure: a Serve error that is not a shutdown (the listener died) is returned, not swallowed.
func TestServeReportsAListenerFailure(t *testing.T) {
	ln := listenLocal(t)
	_ = ln.Close()
	err := serve(context.Background(), &http.Server{Handler: http.NotFoundHandler()}, ln, time.Second)
	if err == nil {
		t.Fatal("serve on a closed listener returned nil")
	}
}

// TestSchedulerStopsWhenTheContextEnds: runScheduler's loop was `for range ticker.C`, which cannot be stopped; the
// process could only be killed, and a tick in progress was cut mid-write with it.
func TestSchedulerStopsWhenTheContextEnds(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		runScheduler(ctx, nil, nil, time.Hour) // never ticks: dh and store are not touched
		close(done)
	}()
	stop()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("runScheduler kept running after its context ended")
	}
}

type fakePinger struct{ err error }

func (f fakePinger) Ping(context.Context) error { return f.err }

// /ready must turn 503 the moment the process is told to stop (before Shutdown), and while the database does not
// answer; either alone is enough, and neither may be mistaken for the other.
func TestReadyCheckFollowsTheDatabaseAndTheStopSignal(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	if err := readyCheck(ctx, fakePinger{})(context.Background()); err != nil {
		t.Fatalf("a running process with a live database is not ready: %v", err)
	}
	if err := readyCheck(ctx, fakePinger{err: errors.New("down")})(context.Background()); err == nil {
		t.Error("a dead database still reads as ready")
	}
	stop()
	if err := readyCheck(ctx, fakePinger{})(context.Background()); err == nil {
		t.Error("a process that has been told to stop still reads as ready")
	}
}

// TestWorkspaceUnavailableLineKeepsItsShape: the log-review guide names this line ("WORKSPACE UNAVAILABLE"); the slug is quoted
// and the cause follows a colon, so a reader can take the slug whole and everything after the colon as the reason.
func TestWorkspaceUnavailableLineKeepsItsShape(t *testing.T) {
	var buf bytes.Buffer
	flags := log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(log.LstdFlags)
	defer func() { log.SetOutput(os.Stderr); log.SetFlags(flags) }()
	logWorkspaceUnavailable("acme", errors.New("mch_x: unknown field type"))
	shape := regexp.MustCompile(`^\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2} WORKSPACE UNAVAILABLE "acme": mch_x: unknown field type\n$`)
	if !shape.MatchString(buf.String()) {
		t.Errorf("the line no longer matches %s:\n%q", shape, buf.String())
	}
}

// TestTheServerRunsTheOutboxWorkerAndSkipsReservedDomains: queued mail is only delivered if main starts the worker, and the server's Store must be
// the one that leaves RFC 2606 addresses alone (the test fixtures sharing the database write to them). Neither is visible to a unit test of the
// worker, so the wiring is held here.
func TestTheServerRunsTheOutboxWorkerAndSkipsReservedDomains(t *testing.T) {
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"outbox.Run(ctx, store,", "store.SkipReservedRecipients()"} {
		if !bytes.Contains(src, []byte(want)) {
			t.Errorf("cmd/server/main.go no longer contains %q", want)
		}
	}
}
