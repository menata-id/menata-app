package outbox

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"menata.app/internal/data"
)

const testWorkspace = "ws_outbox_worker"

func testStore(t *testing.T) (*data.Store, *pgxpool.Pool, context.Context) {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL to run internal/outbox's integration tests")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	clean := func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM outbox_emails WHERE workspace_id = $1`, testWorkspace)
	}
	clean()
	t.Cleanup(clean)
	return data.NewStore(pool), pool, data.WithWorkspaceScope(context.Background(), testWorkspace)
}

type relay struct {
	mu   sync.Mutex
	down bool
	got  []string
	hang chan struct{}
}

func (r *relay) Send(ctx context.Context, to, _, _ string) error {
	if r.hang != nil {
		<-r.hang
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.down {
		return errors.New("smtp: connection refused")
	}
	r.got = append(r.got, to)
	return nil
}

func (r *relay) set(down bool) { r.mu.Lock(); r.down = down; r.mu.Unlock() }
func (r *relay) delivered() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.got...)
}

func makeDue(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `UPDATE outbox_emails SET next_attempt_at = now() - interval '1 second' WHERE workspace_id = $1 AND status = 'pending'`, testWorkspace); err != nil {
		t.Fatal(err)
	}
}

// The case the document-approval scenario asks of mail: the relay is down when the email is queued, the process is restarted, and the email still arrives once the
// relay is back. "Restarted" is a second, independent Pass with nothing remembered in memory: everything it knows is in the table.
func TestAnEmailQueuedWhileTheRelayIsDownArrivesAfterItReturns(t *testing.T) {
	store, pool, ctx := testStore(t)
	r := &relay{down: true}
	if _, err := store.EnqueueEmail(ctx, "approver@example.com", "Approve", "please", ""); err != nil {
		t.Fatal(err)
	}
	if n, err := Pass(context.Background(), store, r, Options{Workspace: testWorkspace}); err != nil || n != 0 {
		t.Fatalf("with the relay down a pass delivered %d (%v)", n, err)
	}
	// The process restarts: nothing but the table survives. The relay comes back; the email's wait has run out.
	r.set(false)
	makeDue(t, pool)
	if n, err := Pass(context.Background(), store, r, Options{Workspace: testWorkspace}); err != nil || n != 1 {
		t.Fatalf("after the relay returned a pass delivered %d (%v), want 1", n, err)
	}
	if got := r.delivered(); len(got) != 1 || got[0] != "approver@example.com" {
		t.Fatalf("delivered %v", got)
	}
	if n, _ := Pass(context.Background(), store, r, Options{Workspace: testWorkspace}); n != 0 || len(r.delivered()) != 1 {
		t.Fatalf("a delivered email was sent again")
	}
}

func TestAnEmailThatNeverGetsThroughIsGivenUpAndKept(t *testing.T) {
	store, pool, ctx := testStore(t)
	r := &relay{down: true}
	if _, err := store.EnqueueEmail(ctx, "a@example.com", "s", "b", ""); err != nil {
		t.Fatal(err)
	}
	o := Options{MaxAttempts: 3, Workspace: testWorkspace}
	for i := 0; i < 3; i++ {
		_, _ = Pass(context.Background(), store, r, o)
		makeDue(t, pool)
	}
	var status, cause string
	if err := pool.QueryRow(context.Background(), `SELECT status, last_error FROM outbox_emails WHERE workspace_id = $1`, testWorkspace).Scan(&status, &cause); err != nil {
		t.Fatal(err)
	}
	if status != data.OutboxFailed || cause == "" {
		t.Fatalf("after its last attempt: status %q, cause %q; want failed with the cause kept", status, cause)
	}
	r.set(false)
	if n, _ := Pass(context.Background(), store, r, o); n != 0 {
		t.Fatal("a failed email was tried again")
	}
}

// SMTPMailer does not read its ctx: the worker must not wait on a relay that hangs.
func TestAHungRelayDoesNotHoldTheWorker(t *testing.T) {
	store, _, ctx := testStore(t)
	r := &relay{hang: make(chan struct{})}
	defer close(r.hang)
	if _, err := store.EnqueueEmail(ctx, "a@example.com", "s", "b", ""); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		_, _ = Pass(context.Background(), store, r, Options{SendTimeout: 100 * time.Millisecond, Workspace: testWorkspace})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("a pass waited on a hung relay past its send timeout")
	}
}

func TestBackoffGrowsAndIsCapped(t *testing.T) {
	if Backoff(1) != 30*time.Second || Backoff(2) != time.Minute || Backoff(3) != 2*time.Minute {
		t.Errorf("backoff = %v %v %v", Backoff(1), Backoff(2), Backoff(3))
	}
	if Backoff(50) != time.Hour {
		t.Errorf("backoff never reaches its cap: %v", Backoff(50))
	}
}
