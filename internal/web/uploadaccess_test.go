package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"menata.app/internal/authorization"
	"menata.app/internal/config"
	"menata.app/internal/data"
	"menata.app/internal/domain"
	"menata.app/internal/rendering"
	"menata.app/internal/storage"
)

// A file is part of the record that names it, so downloading it is refused wherever the record's own routes are: to a member
// who holds no role in the Application, and to everyone while the Application is switched off. A shared Machine's file belongs
// to no Application and stays open to the Workspace.
func TestServeUpload_followsTheApplicationOfItsMachine(t *testing.T) {
	pool := authTestPool(t)
	store := data.NewStore(pool)
	ctx := context.Background()
	const email = "upload_app_access@example.com"

	ws, err := store.CreateWorkspace(ctx, "Upload App Access", "upload-app-access-workspace")
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	cleanupAuthTest(t, pool, ws.ID, email)
	wsCtx := data.WithWorkspaceScope(ctx, ws.ID)

	member, err := store.CreateRecord(wsCtx, domain.UserMachineID, map[string]any{"fld_name": "Rina", "fld_email": email})
	if err != nil {
		t.Fatalf("CreateRecord(user): %v", err)
	}
	if err := store.AddMember(wsCtx, ws.ID, member.ID, email, "member", ""); err != nil {
		t.Fatalf("AddMember: %v", err)
	}
	files, err := storage.NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("storage.NewStore: %v", err)
	}
	gated := newUploadOwnedByRecord(t, ctx, store, files, ws.ID, "mch_upload_gated", "fld_file", "a.txt", "gated")
	off := newUploadOwnedByRecord(t, ctx, store, files, ws.ID, "mch_upload_off", "fld_file", "b.txt", "off")
	shared := newUploadOwnedByRecord(t, ctx, store, files, ws.ID, "mch_upload_shared", "fld_file", "c.txt", "shared")

	workspace := domain.Workspace{Slug: ws.Slug, Applications: []domain.Application{
		{ID: "app_gated", Name: "Gated", Machines: []string{"mch_upload_gated"}, Roles: []string{"reviewer"}},
		{ID: "app_off", Name: "Off", Machines: []string{"mch_upload_off"}, Inactive: true},
	}}
	cfg := config.Config{SessionSecret: "test-secret-for-upload-access"}

	get := func(key string) int {
		r := chi.NewRouter()
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				next.ServeHTTP(w, req.WithContext(rendering.WithCurrentWorkspace(req.Context(), workspace, "Test Workspace", false)))
			})
		})
		r.Use(currentApplication())
		r.Use(requireApplicationAccess(store, cfg))
		r.Get("/uploads/*", serveUpload(store, files))
		req := httptest.NewRequest(http.MethodGet, "/uploads/"+key, nil)
		req.AddCookie(&http.Cookie{Name: authorization.SessionCookieName, Value: sessionCookieValueForTest(t, cfg, member.ID, 0)})
		req = req.WithContext(wsCtx)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Code
	}

	if got := get(gated); got != http.StatusForbidden {
		t.Errorf("no role: status = %d, want 403", got)
	}
	if got := get(off); got != http.StatusNotFound {
		t.Errorf("switched-off application: status = %d, want 404", got)
	}
	if got := get(shared); got != http.StatusOK {
		t.Errorf("shared machine: status = %d, want 200", got)
	}
	if err := store.SetMemberAppRole(wsCtx, ws.ID, member.ID, "app_gated", "reviewer"); err != nil {
		t.Fatalf("SetMemberAppRole: %v", err)
	}
	if got := get(gated); got != http.StatusOK {
		t.Errorf("reviewer: status = %d, want 200", got)
	}
}
