package execution

import (
	"context"
	"errors"
	"maps"
	"slices"

	"menata.app/internal/data"
	"menata.app/internal/domain"
)

// maySee says whether userID may see one record, judged as that person would be on asking for it: the same rules, their
// own groups, roles and Workspace role. A Machine nothing restricts costs no read. Unanswerable is no.
func maySee(ctx context.Context, store *data.Store, machines map[string]*domain.Machine, machine *domain.Machine, recordID, userID string) bool {
	if machine.Access == nil {
		return true
	}
	rules := data.AccessRules(slices.Collect(maps.Values(machines)))
	workspaceID, _ := data.WorkspaceScope(ctx)
	groups, direct, workspaceRole, err := store.ActorMembership(ctx, workspaceID, userID)
	if err != nil {
		fail(ctx, "notify: reading the membership of %s: %v", userID, err)
		return false
	}
	viewer := data.AccessViewer{UserID: userID, Roles: data.EffectiveRoles(direct, groups), All: workspaceRole == domain.WorkspaceRoleAdmin}
	for _, g := range groups {
		viewer.Groups = append(viewer.Groups, g.ID)
	}
	_, err = store.GetRecord(data.WithAccess(ctx, rules, func() data.AccessViewer { return viewer }), machine.ID, recordID)
	if err != nil && !errors.Is(err, data.ErrRecordNotFound) {
		fail(ctx, "notify: checking what %s may see: %v", userID, err)
	}
	return err == nil
}
