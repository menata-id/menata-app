package execution

import (
	"context"

	"menata.app/internal/data"
	"menata.app/internal/domain"
)

// FoundTeam gives a new record of a Machine with `membership:` the person who manages it and a team of its own. The manager
// is whoever the values name, else the creator. A Group named in the values is kept when the creator is a Workspace admin, or
// belongs to it and it was not made for another record; otherwise a new team is made, holding the manager, so nobody
// attaches a record to another's team and then manages its people. It writes
// both into values, and does nothing for a Machine without membership. Call it inside the transaction that inserts the record.
func FoundTeam(ctx context.Context, store *data.Store, m *domain.Machine, values map[string]any, actor domain.Actor) error {
	rule := m.Membership
	if rule == nil {
		return nil
	}
	manager := displayString(values[rule.Manager])
	if manager == "" {
		manager = actor.ID
		values[rule.Manager] = manager
	}
	if team := displayString(values[rule.Group]); team != "" && (actor.WorkspaceRole == "admin" || (actor.Groups[team] && !data.IsTeam(team))) {
		return nil
	}
	name := m.Name
	if title := displayString(values[m.CardFieldFor(domain.CardFieldRoleTitle)]); title != "" {
		name = title
	}
	workspaceID, _ := data.WorkspaceScope(ctx)
	group, err := store.CreateGroupOf(ctx, workspaceID, name, manager)
	if err != nil {
		return err
	}
	values[rule.Group] = group
	return nil
}
