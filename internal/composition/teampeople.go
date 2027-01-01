package composition

import (
	"context"

	"menata.app/internal/data"
	"menata.app/internal/domain"
)

// Who may be picked on a record that belongs to a team (domain.TeamRoot). A form cannot always know which team's record it
// is filling, so a picker offers everyone the viewer shares some record with (circle), and the write is judged against the
// one record's own team (OutsideTeam). An admin is offered and may name anyone.

// circle is the viewer and everyone on the team of, or managing, a record of root the viewer may see.
func circle(ctx context.Context, store *data.Store, root *domain.Machine, viewerID string) (map[string]bool, error) {
	workspaceID, _ := data.WorkspaceScope(ctx)
	ids, err := store.TeamPeople(ctx, workspaceID, root.ID, root.Membership.Group, root.Membership.Manager)
	if err != nil {
		return nil, err
	}
	people := map[string]bool{viewerID: true}
	for _, id := range ids {
		people[id] = true
	}
	return people, nil
}

// OutsideTeam is the person Field of values that names someone who is not among the record's people, or "". Only a Field
// this write changes is judged -- all of them when the write moves the record under another parent -- so a record naming
// someone who has since left can still be saved. before is the stored values, empty for a new record.
func OutsideTeam(ctx context.Context, store *data.Store, machines map[string]*domain.Machine, m *domain.Machine, values, before map[string]any, actor domain.Actor) (string, error) {
	root := domain.TeamRoot(machines, m)
	if root == nil || actor.WorkspaceRole == domain.WorkspaceRoleAdmin {
		return "", nil
	}
	now := map[string]any{}
	for k, v := range before {
		now[k] = v
	}
	for k, v := range values {
		now[k] = v
	}
	moved := m != root && len(before) > 0 && DisplayString(now[m.Access.From]) != DisplayString(before[m.Access.From])
	var judged []domain.Field
	for _, f := range m.Fields {
		who := DisplayString(now[f.ID])
		if f.Type == domain.FieldTypePerson && who != "" && who != actor.ID && (moved || who != DisplayString(before[f.ID])) {
			judged = append(judged, f)
		}
	}
	if len(judged) == 0 {
		return "", nil
	}
	people, err := teamOf(ctx, store, machines, root, m, now, before, actor.ID)
	if err != nil {
		return "", err
	}
	for _, f := range judged {
		if !people[DisplayString(now[f.ID])] {
			return f.Name, nil
		}
	}
	return "", nil
}

// teamOf follows a record of m up to the record of root it belongs to and answers who is on that one. A record not under
// any yet (a new root, an empty reference) is judged against the viewer's circle.
func teamOf(ctx context.Context, store *data.Store, machines map[string]*domain.Machine, root, m *domain.Machine, values, before map[string]any, viewerID string) (map[string]bool, error) {
	for m != root {
		f, _ := m.FieldByID(m.Access.From)
		id := DisplayString(values[f.ID])
		if id == "" {
			return circle(ctx, store, root, viewerID)
		}
		rec, err := store.GetRecord(ctx, f.RelatedMachine, id)
		if err != nil {
			return nil, err
		}
		m, values, before = machines[f.RelatedMachine], rec.Values, rec.Values
	}
	// A new record of root has no team of its own yet.
	if len(before) == 0 {
		return circle(ctx, store, root, viewerID)
	}
	team := DisplayString(before[root.Membership.Group])
	if team == "" {
		return circle(ctx, store, root, viewerID)
	}
	workspaceID, _ := data.WorkspaceScope(ctx)
	members, err := store.GroupMemberIDs(ctx, workspaceID, team)
	if err != nil {
		return nil, err
	}
	people := map[string]bool{DisplayString(before[root.Membership.Manager]): true}
	for _, id := range members {
		people[id] = true
	}
	return people, nil
}
