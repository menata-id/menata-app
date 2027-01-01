package domain

// AccessRule (`access:` on a Machine) says who may see that Machine's records, and with it who may change or delete them. A Machine
// without one is seen by everyone who may open its Application. A Workspace admin sees everything.
//
// Either Read names the people (any arm is enough), or From names a reference Field of this Machine and the record is seen by whoever
// sees the record it points at. A record whose From Field is empty is seen only by a Workspace admin.
type AccessRule struct {
	Read []AccessArm
	From string
}

// AccessArm is one way to be let in; exactly one of its members is set.
type AccessArm struct {
	// Group is a `group` Field of the record: a member of the Workspace Group it holds.
	Group string
	// Person is a `person` Field of the record: the person it holds.
	Person string
	// AppRole is a role of the Application that claims the Machine: its holder sees every record.
	AppRole string
}

// MembershipRule (`membership: {group, manager}`) says a record of a Machine has people of its own: the Group that holds
// them and the person who manages it. The runtime writes both when a record is made (execution.FoundTeam).
type MembershipRule struct {
	// Role is what someone invited to a record is given in the Application that owns it, when that Application declares
	// roles and they hold none there: without one they could not open it.
	Role string
	// Group is a `group` Field of the record.
	Group string
	// Manager is a `person` Field of the record.
	Manager string
}

// ManagedBy says actor manages the people of a record of m whose values are stored: its manager, or a Workspace admin.
func (m *Machine) ManagedBy(stored map[string]any, actor Actor) bool {
	if actor.WorkspaceRole == WorkspaceRoleAdmin {
		return true
	}
	return m.Membership != nil && actor.ID != "" && stored[m.Membership.Manager] == actor.ID
}

// membershipLock is why actor may not change a membership Field of an existing record, or "". Which team a record has is an
// admin's to change; who manages it, the manager's too. A record not yet made (no stored values) locks neither.
func (m *Machine) membershipLock(f Field, stored map[string]any, actor Actor) string {
	r := m.Membership
	switch {
	case r == nil || len(stored) == 0 || actor.WorkspaceRole == WorkspaceRoleAdmin:
		return ""
	case f.ID == r.Group:
		return f.Name + " can be changed only by an admin"
	case f.ID == r.Manager && !m.ManagedBy(stored, actor):
		return f.Name + " can be changed only by the current one or an admin"
	}
	return ""
}

// TeamRoot is the Machine whose `membership:` says whose people a record of m is among: m itself, or the one its `access:
// {from}` chain reaches. Nil when there is none.
func TeamRoot(machines map[string]*Machine, m *Machine) *Machine {
	for seen := map[string]bool{}; m != nil && !seen[m.ID]; {
		seen[m.ID] = true
		if m.Membership != nil {
			return m
		}
		if m.Access == nil || m.Access.From == "" {
			return nil
		}
		f, ok := m.FieldByID(m.Access.From)
		if !ok {
			return nil
		}
		m = machines[f.RelatedMachine]
	}
	return nil
}
