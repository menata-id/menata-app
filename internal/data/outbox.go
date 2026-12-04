package data

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// The states of a queued email. `pending` is everything not yet delivered, including one being retried; `failed` is one given up on after its
// last attempt, kept (not deleted) so a person can see what was never delivered and why.
const (
	OutboxPending = "pending"
	OutboxSent    = "sent"
	OutboxFailed  = "failed"
)

// OutboxEmail is one queued email as the worker sees it.
type OutboxEmail struct {
	ID                 int64
	WorkspaceID        string
	Recipient, Subject string
	Body               string
	Attempts           int
	CreatedAt, SentAt  time.Time
	Status, LastError  string
	NextAttemptAt      time.Time
}

// SkipReservedRecipients makes ClaimEmails leave alone mail addressed to a domain that can never be delivered (RFC 2606: example.com, .org,
// .net, and the .test, .invalid, .example top levels). The running server asks for it: the shared development database is also the test
// database, whose fixtures write to those addresses, and a worker relaying them would send real traffic for every test run. A Store a test builds
// does not ask, so a test can claim its own rows.
func (s *Store) SkipReservedRecipients() { s.skipReserved = true }

const reservedRecipient = `recipient ~* '@(example\.(com|org|net)|[^@]*\.(test|invalid|example))$'`

// EnqueueEmail queues one email for the Workspace on ctx (none is allowed: a registration's verification has no Workspace yet). It writes
// through the transaction ctx carries, so an email queued inside a write commits with it and vanishes with its rollback.
//
// dedupeKey, when not empty, makes the call idempotent: a second call with the same key queues nothing and reports queued=false. A caller
// that can run twice for one fact (a scheduled rule on its next tick) passes one.
func (s *Store) EnqueueEmail(ctx context.Context, recipient, subject, body, dedupeKey string) (queued bool, err error) {
	if recipient == "" {
		return false, errors.New("enqueue email: no recipient")
	}
	workspaceID, _ := workspaceScopeFrom(ctx)
	var key any
	if dedupeKey != "" {
		key = dedupeKey
	}
	tag, err := s.q(ctx).Exec(ctx, `INSERT INTO outbox_emails (workspace_id, recipient, subject, body, dedupe_key)
		VALUES ($1, $2, $3, $4, $5) ON CONFLICT (dedupe_key) WHERE dedupe_key IS NOT NULL DO NOTHING`,
		workspaceID, recipient, subject, body, key)
	if err != nil {
		return false, fmt.Errorf("enqueue email: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// ClaimEmails takes up to limit due emails for sending and moves each one's next_attempt_at forward by lease, counting the attempt. The pick is
// round-robin across Workspaces (every Workspace's oldest first, then every one's second), so one Workspace's burst cannot take the relay's
// whole rate from another's single email. workspaceLike, when not empty, is a SQL LIKE pattern restricting the claim to the Workspaces it matches: the server passes ""; a test sharing
// its database with other tests' rows passes its own (Workspace ids hold no wildcard). A claimed row that is neither marked sent nor rescheduled (the process died) becomes due again
// when the lease runs out.
func (s *Store) ClaimEmails(ctx context.Context, limit int, lease time.Duration, workspaceLike string) ([]OutboxEmail, error) {
	rows, err := s.pool.Query(ctx, `
		WITH due AS (
			SELECT id, row_number() OVER (PARTITION BY workspace_id ORDER BY id) AS turn
			FROM outbox_emails WHERE status = 'pending' AND next_attempt_at <= now() AND ($3 = '' OR workspace_id LIKE $3)`+s.reservedFilter()+`
		), picked AS (
			SELECT o.id FROM outbox_emails o JOIN due USING (id)
			ORDER BY due.turn, o.id LIMIT $1 FOR UPDATE OF o SKIP LOCKED
		)
		UPDATE outbox_emails o SET attempts = o.attempts + 1, next_attempt_at = now() + $2::interval
		FROM picked WHERE o.id = picked.id
		RETURNING o.id, o.workspace_id, o.recipient, o.subject, o.body, o.attempts`, limit, fmt.Sprintf("%d seconds", int(lease.Seconds())), workspaceLike)
	if err != nil {
		return nil, fmt.Errorf("claim emails: %w", err)
	}
	defer rows.Close()
	var out []OutboxEmail
	for rows.Next() {
		var e OutboxEmail
		if err := rows.Scan(&e.ID, &e.WorkspaceID, &e.Recipient, &e.Subject, &e.Body, &e.Attempts); err != nil {
			return nil, fmt.Errorf("claim emails: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) reservedFilter() string {
	if s.skipReserved {
		return " AND NOT (" + reservedRecipient + ")"
	}
	return ""
}

// MarkEmailSent records a delivery.
func (s *Store) MarkEmailSent(ctx context.Context, id int64) error {
	if _, err := s.pool.Exec(ctx, `UPDATE outbox_emails SET status = 'sent', sent_at = now(), last_error = '' WHERE id = $1`, id); err != nil {
		return fmt.Errorf("mark email sent: %w", err)
	}
	return nil
}

// RescheduleEmail records a failed attempt and when to try again; giveUp marks it `failed` instead and it is not tried again.
func (s *Store) RescheduleEmail(ctx context.Context, id int64, after time.Duration, cause string, giveUp bool) error {
	status := OutboxPending
	if giveUp {
		status = OutboxFailed
	}
	if _, err := s.pool.Exec(ctx, `UPDATE outbox_emails SET status = $2, last_error = $3, next_attempt_at = now() + $4::interval WHERE id = $1`,
		id, status, cleanDetail(cause, 300), fmt.Sprintf("%d seconds", int(after.Seconds()))); err != nil {
		return fmt.Errorf("reschedule email: %w", err)
	}
	return nil
}

// OutboxCounts is how many emails are in each state, for the log line a person reads when mail seems not to arrive.
func (s *Store) OutboxCounts(ctx context.Context) (pending, failed int, oldestPending time.Duration, err error) {
	var oldest *time.Time
	err = s.pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE status = 'pending'), count(*) FILTER (WHERE status = 'failed'),
		min(created_at) FILTER (WHERE status = 'pending') FROM outbox_emails`).Scan(&pending, &failed, &oldest)
	if oldest != nil {
		oldestPending = time.Since(*oldest)
	}
	return pending, failed, oldestPending, err
}

// TrimSentEmails deletes delivered emails older than keep, so the table does not grow without bound; failed ones are kept.
func (s *Store) TrimSentEmails(ctx context.Context, keep time.Duration) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM outbox_emails WHERE status = 'sent' AND sent_at < now() - $1::interval`, fmt.Sprintf("%d seconds", int(keep.Seconds()))); err != nil {
		return fmt.Errorf("trim sent emails: %w", err)
	}
	return nil
}
