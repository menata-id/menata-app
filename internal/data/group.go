package data

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Group is a named set of Workspace members that can hold Application roles of its own
// (migration 009, mirroring upstream CAP-O07). Assigning a role to a Group once and then
// managing its membership replaces editing every person's own row.
type Group struct {
	ID          string
	Name        string
	MemberCount int
	// Grants is this Group's role per Application, keyed by Application id -- at most one each,
	// which the table's own primary key enforces.
	Grants map[string]string
}

// EffectiveRoles merges a member's direct role per Application with every role their Groups hold
// there, producing the role *set* per Application.
//
// This is the one place the union rule is expressed, and it is deliberately a pure function with
// no database in sight: CAP-O07 defines effective access as "the union of their direct
// assignment and every role any Group they belong to holds there -- holding a role through either
// path grants it identically", and upstream's own schema comment adds that the set is produced by
// a read-time merge, "not this table". So neither storage shape is multi-valued: a member has one
// direct role per Application (migration 008) and a Group has one per Application (009), and the
// set only ever exists here.
//
// Roles are returned in a stable order -- direct first, then group-granted in the order the
// Groups were given -- so a page's output does not reshuffle between renders. Duplicates collapse:
// holding "approver" directly and through a Group is one role, since either path grants it
// identically.
func EffectiveRoles(direct map[string]string, groups []Group) map[string][]string {
	effective := map[string][]string{}
	add := func(appID, role string) {
		if role == "" {
			return
		}
		if slices.Contains(effective[appID], role) {
			return
		}
		effective[appID] = append(effective[appID], role)
	}
	for appID, role := range direct {
		add(appID, role)
	}
	for _, g := range groups {
		for appID, role := range g.Grants {
			add(appID, role)
		}
	}
	return effective
}

// ListGroups returns every Group in workspaceID, with its member count and grants.
func (s *Store) ListGroups(ctx context.Context, workspaceID string) ([]Group, error) {
	readLogFrom(ctx).record("workspace groups")
	args := []any{workspaceID}
	rows, err := s.pool.Query(ctx, `
		SELECT g.id, g.name, count(m.user_record_id)
		FROM workspace_groups g
		LEFT JOIN workspace_group_members m ON m.group_id = g.id
		WHERE g.workspace_id = $1`+listedTo(ctx, &args)+`
		GROUP BY g.id, g.name
		ORDER BY g.name
	`, args...)
	if err != nil {
		return nil, fmt.Errorf("list groups: %w", err)
	}
	defer rows.Close()

	var groups []Group
	for rows.Next() {
		var g Group
		if err := rows.Scan(&g.ID, &g.Name, &g.MemberCount); err != nil {
			return nil, fmt.Errorf("scan group: %w", err)
		}
		groups = append(groups, g)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return s.attachGrants(ctx, workspaceID, groups)
}

// attachGrants fills Grants for every group in one query rather than one per group -- the same
// N+1 avoidance ListMembers already applies to member roles.
func (s *Store) attachGrants(ctx context.Context, workspaceID string, groups []Group) ([]Group, error) {
	if len(groups) == 0 {
		return groups, nil
	}
	readLogFrom(ctx).recordFor("group grants", workspaceID)
	rows, err := s.pool.Query(ctx, `
		SELECT r.group_id, r.application_id, r.role
		FROM workspace_group_app_roles r
		JOIN workspace_groups g ON g.id = r.group_id
		WHERE g.workspace_id = $1
	`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list group grants: %w", err)
	}
	defer rows.Close()

	byGroup := map[string]map[string]string{}
	for rows.Next() {
		var groupID, appID, role string
		if err := rows.Scan(&groupID, &appID, &role); err != nil {
			return nil, fmt.Errorf("scan group grant: %w", err)
		}
		if byGroup[groupID] == nil {
			byGroup[groupID] = map[string]string{}
		}
		byGroup[groupID][appID] = role
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range groups {
		if g := byGroup[groups[i].ID]; g != nil {
			groups[i].Grants = g
		} else {
			groups[i].Grants = map[string]string{}
		}
	}
	return groups, nil
}

// GetGroup returns one Group, or ErrRecordNotFound. workspaceID is part of the lookup, not just a
// filter: a group id from another Workspace must not resolve here.
func (s *Store) GetGroup(ctx context.Context, workspaceID, groupID string) (*Group, error) {
	g := &Group{ID: groupID}
	readLogFrom(ctx).record("group by id")
	err := s.pool.QueryRow(ctx, `
		SELECT g.name, count(m.user_record_id)
		FROM workspace_groups g
		LEFT JOIN workspace_group_members m ON m.group_id = g.id
		WHERE g.workspace_id = $1 AND g.id = $2
		GROUP BY g.name
	`, workspaceID, groupID).Scan(&g.Name, &g.MemberCount)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrRecordNotFound
		}
		return nil, fmt.Errorf("get group: %w", err)
	}
	filled, err := s.attachGrants(ctx, workspaceID, []Group{*g})
	if err != nil {
		return nil, err
	}
	return &filled[0], nil
}

// GroupMemberIDs returns the user record ids belonging to one Group of workspaceID. The Workspace is in the statement, not
// left to the caller: a Group id from another Workspace resolves to nobody.
func (s *Store) GroupMemberIDs(ctx context.Context, workspaceID, groupID string) ([]string, error) {
	readLogFrom(ctx).record("group member ids")
	rows, err := s.pool.Query(ctx, `
		SELECT gm.user_record_id
		FROM workspace_group_members gm
		JOIN workspace_groups g ON g.id = gm.group_id
		WHERE g.workspace_id = $1 AND gm.group_id = $2
	`, workspaceID, groupID)
	if err != nil {
		return nil, fmt.Errorf("list group members: %w", err)
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan group member: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// GroupIDsForMember returns the ids of the Groups userRecordID belongs to in one Workspace, as a
// set ready for domain.Actor.
//
// One narrow query rather than GroupsByMember below, because the caller is every authenticated
// request: this runs on the indexed member column (idx_workspace_group_members_user) and returns
// ids only -- no names, no member counts, no grants. GroupsByMember answers a different question
// (who is in what, for the whole Members list) and would read every Group in the Workspace to
// answer this one.
//
// Workspace-scoped through the join, not filtered afterwards: a Group id from another Workspace
// must not resolve here even if the membership row somehow named it, since a Permission gate reads
// the result.
func (s *Store) GroupIDsForMember(ctx context.Context, workspaceID, userRecordID string) (map[string]bool, error) {
	if userRecordID == "" {
		return nil, nil
	}
	readLogFrom(ctx).record("group ids for member")
	rows, err := s.pool.Query(ctx, `
		SELECT m.group_id
		FROM workspace_group_members m
		JOIN workspace_groups g ON g.id = m.group_id
		WHERE m.user_record_id = $1 AND g.workspace_id = $2
	`, userRecordID, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list groups for member: %w", err)
	}
	defer rows.Close()

	ids := make(map[string]bool)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan group id: %w", err)
		}
		ids[id] = true
	}
	return ids, rows.Err()
}

// GroupsForMember returns the Groups one member belongs to, each carrying its own grants.
//
// **This is the per-member counterpart of GroupsByMember, and choosing between them is the whole
// point of having both.** GroupsByMember answers "who is in what" for the entire Workspace, which
// is right for the Members list and wrong for one person: it reads every Group and every group
// membership in the Workspace to answer a question about one row. GetMembership was doing exactly
// that on every authenticated request earlier, which is what this method exists to stop.
//
// The grant comes back on the same row as the Group through a LEFT JOIN, so a Group holding no
// grant at all still appears -- it still gates a CAP-F24 approver_group even when it grants no
// role. MemberCount is deliberately not populated: it costs an aggregate over the whole Workspace
// and only the Groups admin screen renders it (groups.templ), fed by ListGroups/GetGroup.
//
// Workspace-scoped through the join rather than filtered afterwards, the same reasoning
// GroupIDsForMember gives: a Group id from another Workspace must not resolve here, since a
// Permission gate reads the result.
func (s *Store) GroupsForMember(ctx context.Context, workspaceID, userRecordID string) ([]Group, error) {
	if userRecordID == "" {
		return nil, nil
	}
	readLogFrom(ctx).recordFor("groups for member", userRecordID)
	rows, err := s.pool.Query(ctx, `
		SELECT g.id, g.name, r.application_id, r.role
		FROM workspace_group_members m
		JOIN workspace_groups g ON g.id = m.group_id
		LEFT JOIN workspace_group_app_roles r ON r.group_id = g.id
		WHERE m.user_record_id = $1 AND g.workspace_id = $2
		ORDER BY g.name
	`, userRecordID, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list groups for member: %w", err)
	}
	defer rows.Close()

	var groups []Group
	byID := map[string]int{}
	for rows.Next() {
		var id, name string
		var appID, role *string
		if err := rows.Scan(&id, &name, &appID, &role); err != nil {
			return nil, fmt.Errorf("scan member group: %w", err)
		}
		i, seen := byID[id]
		if !seen {
			groups = append(groups, Group{ID: id, Name: name, Grants: map[string]string{}})
			i = len(groups) - 1
			byID[id] = i
		}
		if appID != nil && role != nil {
			groups[i].Grants[*appID] = *role
		}
	}
	return groups, rows.Err()
}

// GroupsByMember returns every member's Groups for one Workspace, keyed by user record id.
//
// One query, stitched in Go: the Members list needs a Source per row, and asking per member would
// be exactly the N+1 ListMembers already avoids for roles.
func (s *Store) GroupsByMember(ctx context.Context, workspaceID string) (map[string][]Group, error) {
	groups, err := s.ListGroups(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	return s.GroupsByMemberFrom(ctx, workspaceID, groups)
}

// GroupsByMemberFrom is GroupsByMember over a Group list the caller already holds -- the join
// half, without the read half.
//
// It exists because a request can legitimately need the Workspace's Groups twice for two
// different shapes: once as a flat list (the approver picker's own options) and once keyed by
// member (the Members list's Source column). Reading them twice to answer that is what
// /documents/new was doing; composition.Loader now reads them once and hands them here.
func (s *Store) GroupsByMemberFrom(ctx context.Context, workspaceID string, groups []Group) (map[string][]Group, error) {
	byID := make(map[string]Group, len(groups))
	for _, g := range groups {
		byID[g.ID] = g
	}

	readLogFrom(ctx).record("group memberships")
	rows, err := s.pool.Query(ctx, `
		SELECT m.user_record_id, m.group_id
		FROM workspace_group_members m
		JOIN workspace_groups g ON g.id = m.group_id
		WHERE g.workspace_id = $1
		ORDER BY g.name
	`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list memberships by group: %w", err)
	}
	defer rows.Close()

	byMember := map[string][]Group{}
	for rows.Next() {
		var userRecordID, groupID string
		if err := rows.Scan(&userRecordID, &groupID); err != nil {
			return nil, fmt.Errorf("scan group membership: %w", err)
		}
		if g, ok := byID[groupID]; ok {
			byMember[userRecordID] = append(byMember[userRecordID], g)
		}
	}
	return byMember, rows.Err()
}

// CreateGroup adds a Group to workspaceID and returns it.
func (s *Store) CreateGroup(ctx context.Context, workspaceID, name string) (*Group, error) {
	g := &Group{ID: newID("grp_"), Name: name, Grants: map[string]string{}}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO workspace_groups (id, workspace_id, name) VALUES ($1, $2, $3)
	`, g.ID, workspaceID, name)
	if err != nil {
		return nil, fmt.Errorf("create group: %w", err)
	}
	return g, nil
}

// teamPrefix starts the id of a Group made for one record (CreateGroupOf). Its name is the record's, so it is listed only
// to its own members and to whoever sees every record.
const teamPrefix = "tem_"

// IsTeam says a Group was made for one record (CreateGroupOf).
func IsTeam(groupID string) bool { return strings.HasPrefix(groupID, teamPrefix) }

// RemoveGroupMember takes one person out of a Group of workspaceID.
func (s *Store) RemoveGroupMember(ctx context.Context, workspaceID, groupID, userRecordID string) error {
	_, err := s.q(ctx).Exec(ctx, `DELETE FROM workspace_group_members m USING workspace_groups g
		WHERE m.group_id = g.id AND g.id = $1 AND g.workspace_id = $2 AND m.user_record_id = $3`, groupID, workspaceID, userRecordID)
	if err != nil {
		return fmt.Errorf("remove group member: %w", err)
	}
	return nil
}

// JoinGroup adds one person to a Group of workspaceID; a Group that no longer exists is joined by nobody.
func (s *Store) JoinGroup(ctx context.Context, workspaceID, groupID, userRecordID string) error {
	_, err := s.q(ctx).Exec(ctx, `INSERT INTO workspace_group_members (group_id, user_record_id)
		SELECT id, $3 FROM workspace_groups WHERE id = $1 AND workspace_id = $2 ON CONFLICT DO NOTHING`, groupID, workspaceID, userRecordID)
	if err != nil {
		return fmt.Errorf("join group: %w", err)
	}
	return nil
}

// TeamPeople returns everyone who manages, or is on the team of, a record of machineID the request's viewer may see
// (`membership:`), in one statement. The two Field ids are the Machine's declared ones.
func (s *Store) TeamPeople(ctx context.Context, workspaceID, machineID, groupField, managerField string) ([]string, error) {
	readLogFrom(ctx).record("people of teams")
	args := []any{workspaceID, machineID, groupField, managerField}
	rows, err := s.q(ctx).Query(ctx, `WITH seen AS (SELECT data->>$3 AS team, data->>$4 AS manager FROM records
			WHERE workspace_id = $1 AND machine_id = $2`+andAccess(ctx, machineID, workspaceID, &args)+`)
		SELECT manager FROM seen WHERE manager <> ''
		UNION SELECT m.user_record_id FROM seen JOIN workspace_groups g ON g.id = seen.team AND g.workspace_id = $1
			JOIN workspace_group_members m ON m.group_id = g.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("list people of teams: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// listedTo is the condition ListGroups adds for the viewer ctx carries: nothing without one, or for one who sees everything.
func listedTo(ctx context.Context, args *[]any) string {
	policy, ok := ctx.Value(accessKey{}).(accessPolicy)
	if !ok {
		return ""
	}
	v := policy.viewer()
	if v.All {
		return ""
	}
	*args = append(*args, teamPrefix, v.Groups)
	return fmt.Sprintf(" AND (NOT starts_with(g.id, $%d) OR g.id = ANY($%d))", len(*args)-1, len(*args))
}

// CreateGroupOf adds a Group holding one member and returns its id. It joins the transaction ctx carries, so a record and
// the team made for it are written together or not at all.
func (s *Store) CreateGroupOf(ctx context.Context, workspaceID, name, userRecordID string) (string, error) {
	id := newID(teamPrefix)
	err := s.InTx(ctx, func(ctx context.Context) error {
		if _, err := s.q(ctx).Exec(ctx, `INSERT INTO workspace_groups (id, workspace_id, name) VALUES ($1, $2, $3)`, id, workspaceID, name); err != nil {
			return fmt.Errorf("create group: %w", err)
		}
		if _, err := s.q(ctx).Exec(ctx, `INSERT INTO workspace_group_members (group_id, user_record_id) VALUES ($1, $2)`, id, userRecordID); err != nil {
			return fmt.Errorf("add group member: %w", err)
		}
		return nil
	})
	return id, err
}

// DeleteGroup removes a Group. Its members and grants go with it via ON DELETE CASCADE, which is
// the honest behaviour: a grant belongs to the Group that holds it, and a membership to the Group
// it is in -- neither means anything once the Group is gone.
func (s *Store) DeleteGroup(ctx context.Context, workspaceID, groupID string) error {
	ct, err := s.pool.Exec(ctx, `
		DELETE FROM workspace_groups WHERE workspace_id = $1 AND id = $2
	`, workspaceID, groupID)
	if err != nil {
		return fmt.Errorf("delete group: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrRecordNotFound
	}
	return nil
}

// SetGroupMembers replaces a Group's membership wholesale, which is what the ported detail screen
// submits: its member chips and add-member checkboxes are one form describing the intended final
// set, not a sequence of add/remove operations.
func (s *Store) SetGroupMembers(ctx context.Context, groupID string, userRecordIDs []string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("set group members: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `DELETE FROM workspace_group_members WHERE group_id = $1`, groupID); err != nil {
		return fmt.Errorf("clear group members: %w", err)
	}
	for _, id := range userRecordIDs {
		if _, err := tx.Exec(ctx, `
			INSERT INTO workspace_group_members (group_id, user_record_id) VALUES ($1, $2)
			ON CONFLICT DO NOTHING
		`, groupID, id); err != nil {
			return fmt.Errorf("add group member: %w", err)
		}
	}
	return tx.Commit(ctx)
}

// SetGroupAppRole assigns or clears a Group's role in one Application. An empty role DELETEs the
// row rather than storing "", exactly as SetMemberAppRole does -- absence is how "no role here" is
// said on both sides.
func (s *Store) SetGroupAppRole(ctx context.Context, groupID, applicationID, role string) error {
	if role == "" {
		_, err := s.pool.Exec(ctx, `
			DELETE FROM workspace_group_app_roles WHERE group_id = $1 AND application_id = $2
		`, groupID, applicationID)
		if err != nil {
			return fmt.Errorf("clear group app role: %w", err)
		}
		return nil
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO workspace_group_app_roles (group_id, application_id, role)
		VALUES ($1, $2, $3)
		ON CONFLICT (group_id, application_id) DO UPDATE SET role = EXCLUDED.role
	`, groupID, applicationID, role)
	if err != nil {
		return fmt.Errorf("set group app role: %w", err)
	}
	return nil
}

// ActorMembership returns everything a domain.Actor needs beyond its own id: the Groups this
// member belongs to (each with its per-Application grants), their own direct per-Application
// roles, and their Workspace role. The caller merges the first two through EffectiveRoles, which
// stays the one place CAP-O07's union rule is expressed.
//
// It replaces GroupIDsForMember at the one call site that needs roles as well (internal/web's
// currentActor, on every permission-checking request), and is deliberately two narrow queries
// rather than ListGroups + attachGrants: those read *every* Group in the Workspace to answer a
// question about one member, which is the N+1-in-reverse this method exists to avoid. The grants
// come back on the same row as the Group through a LEFT JOIN, so a Group holding no grant at all
// still appears -- it still gates a CAP-F24 approver_group even when it grants no role.
func (s *Store) ActorMembership(ctx context.Context, workspaceID, userRecordID string) ([]Group, map[string]string, string, error) {
	if userRecordID == "" {
		return nil, nil, "", nil
	}
	groups, err := s.GroupsForMember(ctx, workspaceID, userRecordID)
	if err != nil {
		return nil, nil, "", err
	}

	direct, err := s.appRolesFor(ctx, workspaceID, userRecordID)
	if err != nil {
		return nil, nil, "", err
	}

	// The Workspace role rides along on the same read (CAP-P01's workspace_role arm). A missing
	// membership row is "" rather than an error: an identity with no membership -- the shared
	// admin credential's placeholder -- holds no Workspace role, and "" satisfies no Permission
	// that asks for one, which is the fail-closed direction.
	readLogFrom(ctx).recordFor("membership", userRecordID)
	var workspaceRole string
	err = s.pool.QueryRow(ctx, `
		SELECT workspace_role FROM workspace_members
		WHERE workspace_id = $1 AND user_record_id = $2
	`, workspaceID, userRecordID).Scan(&workspaceRole)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, "", fmt.Errorf("read workspace role: %w", err)
	}
	return groups, direct, workspaceRole, nil
}

// UsersHoldingAppRole is every active member of workspaceID who holds role in applicationID, directly or through a
// Group that grants it -- the same union EffectiveRoles computes for one person, answered for everyone at once so a
// notification to a role is one query rather than one per member. A deactivated member holds the role on paper and
// is not an audience. The result is sorted so a run is reproducible.
func (s *Store) UsersHoldingAppRole(ctx context.Context, workspaceID, applicationID, role string) ([]string, error) {
	if workspaceID == "" || applicationID == "" || role == "" {
		return nil, nil
	}
	readLogFrom(ctx).record("users holding an application role")
	rows, err := s.pool.Query(ctx, `
		SELECT user_record_id FROM (
			SELECT r.user_record_id
			FROM workspace_member_app_roles r
			WHERE r.workspace_id = $1 AND r.application_id = $2 AND r.role = $3
			UNION
			SELECT gm.user_record_id
			FROM workspace_group_members gm
			JOIN workspace_groups g ON g.id = gm.group_id
			JOIN workspace_group_app_roles gr ON gr.group_id = g.id
			WHERE g.workspace_id = $1 AND gr.application_id = $2 AND gr.role = $3
		) holders
		WHERE EXISTS (
			SELECT 1 FROM workspace_members wm
			WHERE wm.workspace_id = $1 AND wm.user_record_id = holders.user_record_id AND wm.deactivated_at IS NULL
		)
		ORDER BY user_record_id
	`, workspaceID, applicationID, role)
	if err != nil {
		return nil, fmt.Errorf("users holding app role: %w", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan role holder: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// ActiveGroupMemberIDs is every active member of one Group of workspaceID. A Group id from another Workspace resolves to
// nobody, because the Workspace is in the statement.
func (s *Store) ActiveGroupMemberIDs(ctx context.Context, workspaceID, groupID string) ([]string, error) {
	if workspaceID == "" || groupID == "" {
		return nil, nil
	}
	readLogFrom(ctx).record("group member ids")
	rows, err := s.pool.Query(ctx, `
		SELECT gm.user_record_id
		FROM workspace_group_members gm
		JOIN workspace_groups g ON g.id = gm.group_id
		JOIN workspace_members wm ON wm.workspace_id = g.workspace_id AND wm.user_record_id = gm.user_record_id
		WHERE gm.group_id = $2 AND g.workspace_id = $1 AND wm.deactivated_at IS NULL
		ORDER BY gm.user_record_id
	`, workspaceID, groupID)
	if err != nil {
		return nil, fmt.Errorf("group member ids: %w", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan group member: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
