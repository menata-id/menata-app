package web

import (
	"context"
	"strings"
	"testing"

	"menata.app/internal/config"
	"menata.app/internal/data"
	"menata.app/internal/domain"
	"menata.app/internal/rendering"
)

// The invitation names the Workspace and asks for what the accept page will ask: an account that exists confirms its
// password, a new email creates an account.
func TestInviteEmailFitsWhetherAnAccountExists(t *testing.T) {
	pool := authTestPool(t)
	store := data.NewStore(pool)
	ctx := context.Background()
	ws, err := store.CreateWorkspace(ctx, "Invite Mail", "invite-mail-test")
	if err != nil {
		t.Fatal(err)
	}
	const known, stranger = "mail_known@example.com", "mail_stranger@example.com"
	for _, email := range []string{known, stranger} {
		cleanupAuthTest(t, pool, ws.ID, email)
		t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM credentials WHERE email = $1`, email) })
	}
	if err := store.CreateCredential(ctx, known, "Kira", "x", true); err != nil {
		t.Fatal(err)
	}
	wsCtx := rendering.WithCurrentWorkspace(data.WithWorkspaceScope(ctx, ws.ID), domain.Workspace{Slug: ws.Slug}, "House Club", false)
	for _, c := range []struct{ email, want, hates string }{
		{known, "confirm with your password", "Set your password"},
		{stranger, "Set your password", "confirm with your password"},
	} {
		sendInviteEmail(wsCtx, store, config.Config{SessionSecret: "invite-mail-secret", AppBaseURL: "http://example.test"}, c.email, ws.ID, "")
		var subject, body string
		if err := pool.QueryRow(ctx, `SELECT subject, body FROM outbox_emails WHERE recipient = $1`, c.email).Scan(&subject, &body); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(subject, "House Club") || !strings.Contains(body, "House Club") || !strings.Contains(body, c.want) || strings.Contains(body, c.hates) {
			t.Errorf("%s: subject %q, body %q", c.email, subject, body)
		}
	}
}
