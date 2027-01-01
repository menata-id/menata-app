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
	// Group is a `group` Field of the record.
	Group string
	// Manager is a `person` Field of the record.
	Manager string
}
