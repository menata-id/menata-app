package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"menata.app/internal/authorization"
	"menata.app/internal/config"
	"menata.app/internal/data"
	"menata.app/internal/domain"
	"menata.app/internal/metadata"
	"menata.app/internal/storage"
)

// A project made from a screen's menu opens that screen on it; the address stays on this host whatever was sent.
func TestOnRecordOpensTheSameScreenOnTheNewRecord(t *testing.T) {
	for current, want := range map[string]string{
		"https://example.test/machines/mch_activity_work?house=rec_old": "/machines/mch_activity_work?house=rec_new",
		"https://example.test/machines/mch_activity_work?view=board":    "/machines/mch_activity_work?house=rec_new&view=board",
		"https://example.test/pages/nav_notes":                          "/pages/nav_notes?house=rec_new",
		"https://elsewhere.test//evil.example/x":                        "",
		"":                                                              "",
	} {
		if got := onRecord(current, "house", "rec_new"); got != want {
			t.Errorf("onRecord(%q) = %q, want %q", current, got, want)
		}
	}
}

// The menu's form asks for it and the create route answers with the screen it was sent from, on the record it just made.
func TestMakingAProjectFromTheMenuOpensIt(t *testing.T) {
	_, manifest, _ := stageCase(t, "testdata/cases/house_project")
	app, err := metadata.LoadApplication(manifest)
	if err != nil {
		t.Fatal(err)
	}
	pool := authTestPool(t)
	store := data.NewStore(pool)
	ctx := context.Background()
	ws, err := store.CreateWorkspace(ctx, "New scope", "newscope-test")
	if err != nil {
		t.Fatal(err)
	}
	installed := app.Workspace
	installed.Slug = ws.Slug
	const email = "newscope_a@example.com"
	cleanupAuthTest(t, pool, ws.ID, email)
	cfg := config.Config{SessionSecret: "newscope-secret", TemplatePath: realLibrary(t)}
	u, err := store.CreateRecord(data.WithWorkspaceScope(ctx, ws.ID), domain.UserMachineID, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.CreateCredential(ctx, email, "Ana", "x", true); err != nil {
		t.Fatal(err)
	}
	if err := store.AddMember(ctx, ws.ID, u.ID, email, "member", ""); err != nil {
		t.Fatal(err)
	}
	if err := store.SetMemberAppRole(ctx, ws.ID, u.ID, installed.Applications[0].ID, "member"); err != nil {
		t.Fatal(err)
	}
	files, err := storage.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h := Routes(Deps{UserMachine: userMachineOf(t, app), Store: store, Files: files, Cfg: cfg,
		Workspaces: map[string]domain.Workspace{ws.Slug: installed}, DefaultWorkspaceID: ws.ID})
	tok := csrfTokenFor(t, h, "/machines/mch_house/records")
	body := url.Values{"fld_name": {"Pine house"}, domain.FormThenParam: {domain.FormThenScope + "house"}}.Encode()
	req := httptest.NewRequest(http.MethodPost, "/machines/mch_house/records", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	req.Header.Set("HX-Current-URL", "http://x/pages/nav_notes?house=rec_old")
	req.Header.Set("X-CSRF-Token", tok.value)
	req.AddCookie(tok.cookie)
	req.AddCookie(&http.Cookie{Name: authorization.SessionCookieName, Value: sessionCookieValueForTest(t, cfg, u.ID, 0)})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if to := rec.Header().Get("HX-Redirect"); !strings.HasPrefix(to, "/pages/nav_notes?house=rec_") || strings.HasSuffix(to, "rec_old") {
		t.Fatalf("status %d, HX-Redirect = %q, want the notes screen on the new house\n%s", rec.Code, to, rec.Body.String())
	}
}
