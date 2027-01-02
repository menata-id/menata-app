package web

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"menata.app/internal/config"
	"menata.app/internal/data"
	"menata.app/internal/domain"
)

// A trial refuses what loading cannot see: a form that cannot give a required Field its value, and a create permission no
// role can meet. It keeps nothing.
func TestATrialFindsWhatCannotBeSaved(t *testing.T) {
	pool := authTestPool(t)
	store := data.NewStore(pool)
	row, err := store.CreateWorkspace(context.Background(), "trial publish", fmt.Sprintf("trial-%d", time.Now().UnixNano()))
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM workspaces WHERE id = $1`, row.ID) })
	ctx := data.WithWorkspaceScope(context.Background(), row.ID)

	name := domain.Field{ID: "fld_name", Name: "Name", Type: domain.FieldTypeText, Required: true}
	machine := func(extra ...domain.Field) *domain.Machine {
		return &domain.Machine{ID: "mch_trial_note", Name: "Note", ApplicationID: "app_trial", Fields: append([]domain.Field{name}, extra...)}
	}
	// Only the person the record names may create it, and nothing on a new record names anyone.
	closed := machine(domain.Field{ID: "fld_owner", Name: "Owner", Type: domain.FieldTypePerson})
	closed.Permissions = []domain.Permission{{ID: "prm_create", Action: domain.ActionCreate, ActorField: "fld_owner"}}
	for _, tc := range []struct {
		name    string
		machine *domain.Machine
		want    string
	}{
		{"saves", machine(), ""},
		{"a required group its form does not draw", machine(domain.Field{ID: "fld_team", Name: "Team", Type: domain.FieldTypeGroup, Required: true}), `field "fld_team" is required`},
		{"a create permission nobody can meet", closed, "nobody can add"},
	} {
		ws := domain.Workspace{Machines: []*domain.Machine{tc.machine}, Applications: []domain.Application{{ID: "app_trial", Roles: []string{"member"}}}}
		problems, err := trialWorkspace(ctx, store, config.Config{}, ws, "app_trial", "rec_publisher")
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		got := strings.Join(problems, "\n")
		if (tc.want == "") != (got == "") || !strings.Contains(got, tc.want) {
			t.Errorf("%s: problems = %q, want %q", tc.name, got, tc.want)
		}
	}
	var kept int
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM records WHERE workspace_id = $1`, row.ID).Scan(&kept); err != nil || kept != 0 {
		t.Errorf("records kept = %d (%v), want 0", kept, err)
	}
}
