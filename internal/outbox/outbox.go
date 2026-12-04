// Package outbox sends the emails the runtime has queued (data.Store.EnqueueEmail). An email is a row first and a message second: the row
// is written in the caller's transaction, so it is never lost to an SMTP outage, a slow relay, a rate limit or a restart, and this worker
// delivers it at least once, retrying with a growing wait until it succeeds or its attempts run out (then it is `failed`, logged, and kept).
//
// One relay serves every Workspace and Application, so the worker owns the rate: at most PerTick emails per Interval, picked round-robin
// across Workspaces (data.Store.ClaimEmails) so one Workspace's burst never takes another's turn.
package outbox

import (
	"context"
	"fmt"
	"time"

	"menata.app/internal/applog"
	"menata.app/internal/data"
	"menata.app/internal/mail"
)

// Options are the worker's limits. Zero values are replaced by DefaultOptions' (a test sets only what it varies).
type Options struct {
	Interval    time.Duration // how often a pass runs; also the longest an email waits when the queue is idle
	PerTick     int           // emails sent per pass: Interval and PerTick together are the rate into the relay
	Lease       time.Duration // how long a claimed email is held before another pass may take it (a worker that died mid-send)
	SendTimeout time.Duration // the longest one send may take
	MaxAttempts int           // after this many failures an email is `failed`
	KeepSent    time.Duration // delivered emails older than this are deleted
	Workspace   string        // when set, a pass serves that Workspace only (tests that share a database); the server leaves it empty
}

// DefaultOptions: two emails a second (the relay is shared by every Workspace), a ten-second wait at worst, eight attempts spread over about
// a day (30 s, 1 min, 2, 4 ... capped at an hour).
func DefaultOptions() Options {
	return Options{Interval: time.Second, PerTick: 2, Lease: 2 * time.Minute, SendTimeout: 30 * time.Second, MaxAttempts: 8, KeepSent: 30 * 24 * time.Hour}
}

func (o Options) filled() Options {
	d := DefaultOptions()
	if o.Interval <= 0 {
		o.Interval = d.Interval
	}
	if o.PerTick <= 0 {
		o.PerTick = d.PerTick
	}
	if o.Lease <= 0 {
		o.Lease = d.Lease
	}
	if o.SendTimeout <= 0 {
		o.SendTimeout = d.SendTimeout
	}
	if o.MaxAttempts <= 0 {
		o.MaxAttempts = d.MaxAttempts
	}
	if o.KeepSent <= 0 {
		o.KeepSent = d.KeepSent
	}
	return o
}

// Backoff is how long an email waits after its attempt-th failure: 30 s, doubling, capped at an hour.
func Backoff(attempt int) time.Duration {
	d := 30 * time.Second
	for i := 1; i < attempt && d < time.Hour; i++ {
		d *= 2
	}
	if d > time.Hour {
		d = time.Hour
	}
	return d
}

// Run passes until ctx ends. A pass never panics the process: a database error is logged and the next pass tries again.
func Run(ctx context.Context, store *data.Store, mailer mail.Mailer, o Options) {
	o = o.filled()
	tick := time.NewTicker(o.Interval)
	defer tick.Stop()
	trimmed := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		if _, err := Pass(ctx, store, mailer, o); err != nil && ctx.Err() == nil {
			applog.L.Warn("outbox pass failed", "err", err)
		}
		if time.Since(trimmed) > time.Hour {
			trimmed = time.Now()
			if err := store.TrimSentEmails(ctx, o.KeepSent); err != nil && ctx.Err() == nil {
				applog.L.Warn("outbox trim failed", "err", err)
			}
		}
	}
}

// Pass claims up to PerTick due emails and sends each, returning how many were delivered.
func Pass(ctx context.Context, store *data.Store, mailer mail.Mailer, o Options) (sent int, err error) {
	o = o.filled()
	claimed, err := store.ClaimEmails(ctx, o.PerTick, o.Lease, o.Workspace)
	if err != nil {
		return 0, err
	}
	for _, e := range claimed {
		if ctx.Err() != nil {
			return sent, nil // shutting down: what is claimed and unsent comes back when its lease runs out
		}
		cause := send(ctx, mailer, e, o.SendTimeout)
		if cause == nil {
			if err := store.MarkEmailSent(ctx, e.ID); err != nil {
				applog.L.Warn("outbox could not record a delivery", "id", e.ID, "err", err)
			}
			sent++
			continue
		}
		giveUp := e.Attempts >= o.MaxAttempts
		if err := store.RescheduleEmail(ctx, e.ID, Backoff(e.Attempts), cause.Error(), giveUp); err != nil {
			applog.L.Warn("outbox could not record a failure", "id", e.ID, "err", err)
		}
		if giveUp {
			applog.L.Error("OUTBOX-GIVEUP email never delivered", "id", e.ID, "workspace", e.WorkspaceID, "attempts", e.Attempts, "err", cause)
		} else {
			applog.L.Warn("OUTBOX-RETRY email not delivered, will retry", "id", e.ID, "workspace", e.WorkspaceID, "attempts", e.Attempts, "wait", Backoff(e.Attempts), "err", cause)
		}
	}
	return sent, nil
}

// send runs the mailer under a deadline it cannot ignore: SMTPMailer does not read its ctx, so a hung relay is abandoned here (its goroutine
// ends when the connection does) instead of holding the worker, and the email is retried later.
func send(ctx context.Context, mailer mail.Mailer, e data.OutboxEmail, limit time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done <- fmt.Errorf("mailer panicked: %v", r)
			}
		}()
		done <- mailer.Send(ctx, e.Recipient, e.Subject, e.Body)
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return fmt.Errorf("send abandoned: %w", ctx.Err())
	}
}
