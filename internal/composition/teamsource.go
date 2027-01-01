package composition

import (
	"context"
	"errors"
	"strings"

	"menata.app/internal/data"
	"menata.app/internal/domain"
)

// teamRecord is the record a membership screen's request names, when its Machine has `membership:` and the viewer may see
// it. The read applies the record's access rule, so a record the viewer may not see is simply not there.
func teamRecord(ctx context.Context, l *Loader, source string) (*domain.Machine, *data.Record, error) {
	m := l.machines[l.sourceParam(source, "machine")]
	id := l.sourceParam(source, "record")
	if m == nil || m.Membership == nil || id == "" {
		return nil, nil, nil
	}
	rec, err := l.store.GetRecord(ctx, m.ID, id)
	if errors.Is(err, data.ErrRecordNotFound) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	l.reads++
	return m, rec, nil
}

func recordTeamProvider(ctx context.Context, l *Loader, _ domain.Actor) ([]*data.Record, error) {
	m, rec, err := teamRecord(ctx, l, "record_team")
	if rec == nil || err != nil {
		return nil, err
	}
	return []*data.Record{{ID: rec.ID, MachineID: "mch_record_team", WorkspaceID: rec.WorkspaceID,
		Values: map[string]any{"fld_id": rec.ID, "fld_title": DisplayString(rec.Values[m.LabelField()])}}}, nil
}

// TeamRowID and ParseTeamRowID are a member row's id.
func TeamRowID(machine, record, user string) string { return machine + "|" + record + "|" + user }

// ParseTeamRowID splits a TeamRowID.
func ParseTeamRowID(id string) (machine, record, user string, ok bool) {
	parts := strings.SplitN(id, "|", 3) // an address may itself hold the separator
	if len(parts) != 3 {
		return "", "", "", false
	}
	return parts[0], parts[1], parts[2], true
}

// recordTeamInviteProvider is the record, for whoever may add people to it: a team made for it, and its manager or an admin.
func recordTeamInviteProvider(ctx context.Context, l *Loader, viewer domain.Actor) ([]*data.Record, error) {
	m, rec, err := teamRecord(ctx, l, "record_team_invite")
	if rec == nil || err != nil {
		return nil, err
	}
	if !m.ManagedBy(rec.Values, viewer) || !data.IsTeam(DisplayString(rec.Values[m.Membership.Group])) {
		return nil, nil
	}
	return []*data.Record{{ID: m.ID + "|" + rec.ID, MachineID: "mch_record_team_invite", WorkspaceID: rec.WorkspaceID,
		Values: map[string]any{"fld_id": m.ID + "|" + rec.ID, "fld_title": DisplayString(rec.Values[m.LabelField()])}}}, nil
}

// recordTeamMembersProvider lists the manager first, then the team. A row's id carries the Machine, the record and the
// person, which is all the remove action is told.
func recordTeamMembersProvider(ctx context.Context, l *Loader, viewer domain.Actor) ([]*data.Record, error) {
	m, rec, err := teamRecord(ctx, l, "record_team_members")
	if rec == nil || err != nil {
		return nil, err
	}
	manager := DisplayString(rec.Values[m.Membership.Manager])
	workspaceID, _ := data.WorkspaceScope(ctx)
	var ids []string
	if team := DisplayString(rec.Values[m.Membership.Group]); team != "" {
		if ids, err = l.store.GroupMemberIDs(ctx, workspaceID, team); err != nil {
			return nil, err
		}
		l.reads++
	}
	names, err := l.PersonNames(ctx)
	if err != nil {
		return nil, err
	}
	removes := m.ManagedBy(rec.Values, viewer) && data.IsTeam(DisplayString(rec.Values[m.Membership.Group]))
	row := func(user, role, removable string) *data.Record {
		id := TeamRowID(m.ID, rec.ID, user)
		return &data.Record{ID: id, MachineID: "mch_record_team_member", WorkspaceID: workspaceID,
			Values: map[string]any{"fld_id": id, "fld_title": names[user], "fld_status": role, "fld_removable": removable}}
	}
	var out []*data.Record
	if manager != "" {
		out = append(out, row(manager, "Owner", "no"))
	}
	for _, user := range ids {
		if user == manager {
			continue
		}
		removable := "no"
		if removes {
			removable = "yes"
		}
		out = append(out, row(user, "Member", removable))
	}
	if !removes {
		return out, nil // who has been asked is the manager's to see: these are addresses
	}
	invited, err := l.store.ListGroupInvites(ctx, workspaceID, DisplayString(rec.Values[m.Membership.Group]))
	if err != nil {
		return nil, err
	}
	l.reads++
	for _, email := range invited {
		id := TeamRowID(m.ID, rec.ID, email)
		out = append(out, &data.Record{ID: id, MachineID: "mch_record_team_member", WorkspaceID: workspaceID,
			Values: map[string]any{"fld_id": id, "fld_title": email, "fld_status": "Invited", "fld_removable": "no"}})
	}
	return out, nil
}
