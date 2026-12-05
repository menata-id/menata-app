package data

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func outboxCtx() context.Context {
	return WithWorkspaceScope(context.Background(), "ws_dataoutbox_one")
}

func cleanOutbox(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	del := func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM outbox_emails WHERE workspace_id LIKE 'ws_dataoutbox_%' OR workspace_id = 'ws_store_test'`); err != nil {
			t.Errorf("clean outbox: %v", err)
		}
	}
	del()
	t.Cleanup(del)
}

func ownClaims(emails []OutboxEmail) (out []OutboxEmail) {
	for _, e := range emails {
		if e.WorkspaceID == "ws_dataoutbox_one" || strings.HasPrefix(e.WorkspaceID, "ws_dataoutbox_") {
			out = append(out, e)
		}
	}
	return out
}

// An email queued inside a write commits with it and is gone with its rollback: the queue is never ahead of, or behind, the data it describes.
func TestEnqueueEmailJoinsTheCallersTransaction(t *testing.T) {
	pool := storePool(t)
	cleanOutbox(t, pool)
	store := NewStore(pool)
	ctx := outboxCtx()
	boom := errors.New("boom")
	_ = store.InTx(ctx, func(ctx context.Context) error {
		if _, err := store.EnqueueEmail(ctx, "a@example.com", "s", "b", ""); err != nil {
			t.Fatal(err)
		}
		return boom
	})
	if got := ownClaims(mustClaim(t, store, 50)); len(got) != 0 {
		t.Fatalf("a rolled-back write left %d queued emails", len(got))
	}
	if err := store.InTx(ctx, func(ctx context.Context) error {
		_, err := store.EnqueueEmail(ctx, "a@example.com", "s", "b", "")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if got := ownClaims(mustClaim(t, store, 50)); len(got) != 1 {
		t.Fatalf("a committed write queued %d emails, want 1", len(got))
	}
}

func mustClaim(t *testing.T, s *Store, n int) []OutboxEmail {
	t.Helper()
	got, err := s.ClaimEmails(context.Background(), n, time.Minute, "ws_dataoutbox_%")
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestEnqueueEmailWithAKeyIsIdempotent(t *testing.T) {
	pool := storePool(t)
	cleanOutbox(t, pool)
	store := NewStore(pool)
	ctx := outboxCtx()
	first, err := store.EnqueueEmail(ctx, "a@example.com", "s", "b", "outbox-test-key")
	if err != nil || !first {
		t.Fatalf("first = %v, %v", first, err)
	}
	second, err := store.EnqueueEmail(ctx, "a@example.com", "s", "b", "outbox-test-key")
	if err != nil || second {
		t.Fatalf("a repeat of the same fact queued again: %v, %v", second, err)
	}
}

// A claimed email is not handed out again while its lease runs, and is handed out again when the lease has run out (the worker died).
func TestAClaimedEmailReturnsWhenItsLeaseRunsOut(t *testing.T) {
	pool := storePool(t)
	cleanOutbox(t, pool)
	store := NewStore(pool)
	if _, err := store.EnqueueEmail(outboxCtx(), "a@example.com", "s", "b", ""); err != nil {
		t.Fatal(err)
	}
	first := ownClaims(mustClaim(t, store, 50))
	if len(first) != 1 || first[0].Attempts != 1 {
		t.Fatalf("first claim = %+v", first)
	}
	if again := ownClaims(mustClaim(t, store, 50)); len(again) != 0 {
		t.Fatalf("a claimed email was handed out again inside its lease: %+v", again)
	}
	if _, err := pool.Exec(context.Background(), `UPDATE outbox_emails SET next_attempt_at = now() - interval '1 second' WHERE id = $1`, first[0].ID); err != nil {
		t.Fatal(err)
	}
	back := ownClaims(mustClaim(t, store, 50))
	if len(back) != 1 || back[0].Attempts != 2 {
		t.Fatalf("after the lease: %+v, want the same email on attempt 2", back)
	}
}

func TestAFailedAttemptWaitsAndTheLastOneStops(t *testing.T) {
	pool := storePool(t)
	cleanOutbox(t, pool)
	store := NewStore(pool)
	if _, err := store.EnqueueEmail(outboxCtx(), "a@example.com", "s", "b", ""); err != nil {
		t.Fatal(err)
	}
	c := ownClaims(mustClaim(t, store, 50))[0]
	if err := store.RescheduleEmail(context.Background(), c.ID, time.Hour, "smtp down", false); err != nil {
		t.Fatal(err)
	}
	if got := ownClaims(mustClaim(t, store, 50)); len(got) != 0 {
		t.Fatalf("an email told to wait an hour was claimed now: %+v", got)
	}
	_, _ = pool.Exec(context.Background(), `UPDATE outbox_emails SET next_attempt_at = now() WHERE id = $1`, c.ID)
	if err := store.RescheduleEmail(context.Background(), c.ID, time.Second, "smtp down", true); err != nil {
		t.Fatal(err)
	}
	_, _ = pool.Exec(context.Background(), `UPDATE outbox_emails SET next_attempt_at = now() WHERE id = $1`, c.ID)
	if got := ownClaims(mustClaim(t, store, 50)); len(got) != 0 {
		t.Fatalf("a failed email was claimed again: %+v", got)
	}
	_, failed, _, err := store.OutboxCounts(context.Background())
	if err != nil || failed < 1 {
		t.Fatalf("failed count = %d, %v", failed, err)
	}
}

// One Workspace's burst does not take the relay's turn from another's single email: the pick is every Workspace's oldest first.
func TestClaimingSharesTheRelayAcrossWorkspaces(t *testing.T) {
	pool := storePool(t)
	cleanOutbox(t, pool)
	store := NewStore(pool)
	busy := WithWorkspaceScope(context.Background(), "ws_dataoutbox_busy")
	quiet := WithWorkspaceScope(context.Background(), "ws_dataoutbox_quiet")
	for i := 0; i < 6; i++ {
		if _, err := store.EnqueueEmail(busy, "a@example.com", "s", "b", ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.EnqueueEmail(quiet, "q@example.com", "s", "b", ""); err != nil {
		t.Fatal(err)
	}
	// The relay can take two this pass. The busy Workspace has six waiting and queued first; the quiet one's single email must still be one of the two.
	got := mustClaim(t, store, 2)
	seen := map[string]bool{}
	for _, e := range got {
		seen[e.WorkspaceID] = true
	}
	if len(got) != 2 || !seen["ws_dataoutbox_busy"] || !seen["ws_dataoutbox_quiet"] {
		t.Fatalf("two slots went to %+v, want one to each Workspace", got)
	}
}

// The running server's Store leaves mail for addresses that can never exist alone; a Store a test builds still claims it, so fixtures can test.
func TestTheServersStoreSkipsReservedDomains(t *testing.T) {
	pool := storePool(t)
	cleanOutbox(t, pool)
	store := NewStore(pool)
	ctx := outboxCtx()
	for _, to := range []string{"a@example.com", "b@example.org", "c@host.test", "d@x.invalid"} {
		if _, err := store.EnqueueEmail(ctx, to, "s", "b", ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.EnqueueEmail(ctx, "real@mail.example.com", "s", "b", ""); err != nil {
		t.Fatal(err)
	}
	server := NewStore(pool)
	server.SkipReservedRecipients()
	got := ownClaims(mustClaim(t, server, 100))
	if len(got) != 1 || got[0].Recipient != "real@mail.example.com" {
		t.Fatalf("the server's store claimed %+v, want only real@mail.example.com", got)
	}
	if rest := ownClaims(mustClaim(t, store, 100)); len(rest) != 4 {
		t.Fatalf("a test's store claimed %d of the reserved rows, want 4", len(rest))
	}
}
