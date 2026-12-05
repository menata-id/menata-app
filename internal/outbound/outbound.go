// Package outbound is the one way this runtime calls another service over HTTP: a request that may be tried again
// is tried again, once, after the wait the service asked for, and never past the caller's own deadline.
//
// What it retries is narrow on purpose. A reply of 429, 502, 503 or 504 says "not now" and a second attempt can
// cure it; a 402 (no credit) or 401/403 (a refused key) is the same answer every time and retrying only spends
// the caller's time (aiassist.Fault names the same split for people). A request that timed out is not retried
// either: it has already spent its whole budget. A connection that was refused or reset before any answer is.
// Anything it will not retry comes back untouched, so the caller classifies the final answer exactly as it
// classified the only one.
package outbound

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"
)

// Client wraps an *http.Client with a bounded retry.
type Client struct {
	HTTP *http.Client
	// Attempts is the most times one request is sent, the first included; below 1 means 1 (no retry).
	Attempts int
	// MaxWait is the longest this client waits between two attempts. A service that asks for longer is answered
	// with its own reply and no retry: the caller gives the person the truth instead of holding a request open.
	MaxWait time.Duration
	// Sleep waits d or until ctx ends; nil means a timer. Tests replace it.
	Sleep func(ctx context.Context, d time.Duration) error
}

// Retryable says whether an HTTP status is a "not now" a later attempt can cure.
func Retryable(status int) bool {
	switch status {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

// Do sends req, retrying within the rules above. The request must be repeatable: a body needs req.GetBody, which
// http.NewRequest sets for a bytes.Reader, strings.Reader or bytes.Buffer; without it the request is sent once.
// The response of the last attempt is returned whatever its status; the caller closes its body.
func (c Client) Do(req *http.Request) (*http.Response, error) {
	attempts := max(c.Attempts, 1)
	maxWait := c.MaxWait
	if maxWait <= 0 {
		maxWait = 5 * time.Second
	}
	if req.Body != nil && req.GetBody == nil {
		attempts = 1
	}
	ctx := req.Context()
	for attempt := 1; ; attempt++ {
		if attempt > 1 && req.GetBody != nil {
			body, err := req.GetBody()
			if err != nil {
				return nil, err
			}
			req.Body = body
		}
		resp, err := c.HTTP.Do(req)
		var wait time.Duration
		switch {
		case err != nil:
			if !refusedBeforeAnswering(err) {
				return nil, err
			}
			wait = backoff(attempt)
		case Retryable(resp.StatusCode):
			wait = retryAfter(resp.Header.Get("Retry-After"), backoff(attempt))
		default:
			return resp, nil
		}
		if attempt >= attempts || wait > maxWait || ctx.Err() != nil || deadlineBefore(ctx, wait) {
			return resp, err
		}
		if resp != nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			_ = resp.Body.Close()
		}
		if serr := c.sleep(ctx, wait); serr != nil {
			return nil, serr
		}
	}
}

func (c Client) sleep(ctx context.Context, d time.Duration) error {
	if c.Sleep != nil {
		return c.Sleep(ctx, d)
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// backoff is the wait after attempt n when the service named none: 1s, 2s, 4s...
func backoff(attempt int) time.Duration {
	return time.Second << min(attempt-1, 6)
}

// retryAfter reads a Retry-After header (seconds or an HTTP date); fallback stands in for a missing or unreadable one.
func retryAfter(h string, fallback time.Duration) time.Duration {
	if h == "" {
		return fallback
	}
	if s, err := strconv.Atoi(h); err == nil && s >= 0 {
		return time.Duration(s) * time.Second
	}
	if t, err := http.ParseTime(h); err == nil {
		return max(time.Until(t), 0)
	}
	return fallback
}

// refusedBeforeAnswering is a connection that never carried the request to an answer: refused or reset while dialling.
// A timeout is excluded -- that attempt has already used its budget.
func refusedBeforeAnswering(err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return false
	}
	var oe *net.OpError
	return errors.As(err, &oe) && oe.Op == "dial"
}

func deadlineBefore(ctx context.Context, wait time.Duration) bool {
	dl, ok := ctx.Deadline()
	return ok && time.Until(dl) <= wait
}
