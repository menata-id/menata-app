package data

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// ErrPendingInviteNotFound is returned when no unaccepted invitation matches a Workspace/email
// pair -- which is how acceptance tells "this link is still live" from "this was already accepted,
// revoked, or never sent".
var ErrPendingInviteNotFound = errors.New("pending invite not found")

// PendingInvite is an invitation that has been sent but not yet accepted (migration 011).
//
// It is deliberately NOT a membership: membership begins when the invitation is accepted, so
// nobody who has agreed to nothing appears in a member list, in an approver picker, or in any
// authorization lookup. AppRoles carries the per-Application roles the inviting admin chose,
// parked here until there is a member to attach them to.
type PendingInvite struct {
	WorkspaceID   string
	Email         string
	WorkspaceRole string
	AppRoles      map[string]string
	// Groups are joined on acceptance: the teams a record's manager invited this person to.
	Groups []string
}

// CreatePendingInvite records an invitation, replacing any earlier unaccepted one for the same
// Workspace/email pair -- re-inviting someone is a correction (often of the role), not a second
// invitation, and the emailed token carries no role of its own, so the newest choice is simply
// the one that applies when they accept.
func (s *Store) CreatePendingInvite(ctx context.Context, inv PendingInvite) error {
	appRoles := inv.AppRoles
	if appRoles == nil {
		appRoles = map[string]string{}
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO pending_invites (workspace_id, email, workspace_role, app_roles)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (workspace_id, email)
		DO UPDATE SET workspace_role = EXCLUDED.workspace_role,
		              app_roles = CASE WHEN pending_invites.workspace_invited THEN EXCLUDED.app_roles
		                               ELSE pending_invites.app_roles || EXCLUDED.app_roles END,
		              workspace_invited = TRUE,
		              created_at = NOW()
	`, inv.WorkspaceID, inv.Email, inv.WorkspaceRole, appRoles)
	if err != nil {
		return fmt.Errorf("create pending invite: %w", err)
	}
	return nil
}

// GetPendingInvite returns one unaccepted invitation, or ErrPendingInviteNotFound.
func (s *Store) GetPendingInvite(ctx context.Context, workspaceID, email string) (*PendingInvite, error) {
	inv := &PendingInvite{WorkspaceID: workspaceID, Email: email}
	readLogFrom(ctx).record("pending invite by email")
	err := s.pool.QueryRow(ctx, `
		SELECT workspace_role, app_roles, groups
		FROM pending_invites
		WHERE workspace_id = $1 AND email = $2
	`, workspaceID, email).Scan(&inv.WorkspaceRole, &inv.AppRoles, &inv.Groups)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrPendingInviteNotFound
		}
		return nil, fmt.Errorf("get pending invite: %w", err)
	}
	return inv, nil
}

// ListPendingInvites returns every unaccepted invitation into workspaceID, for the "Waiting to
// accept" section of the Workspace Members screen -- shown separately from members, because that
// is exactly what they are not yet.
func (s *Store) ListPendingInvites(ctx context.Context, workspaceID string) ([]PendingInvite, error) {
	readLogFrom(ctx).record("pending invites")
	rows, err := s.pool.Query(ctx, `
		SELECT email, workspace_role, app_roles
		FROM pending_invites
		WHERE workspace_id = $1
		ORDER BY created_at
	`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list pending invites: %w", err)
	}
	defer rows.Close()

	var invites []PendingInvite
	for rows.Next() {
		inv := PendingInvite{WorkspaceID: workspaceID}
		if err := rows.Scan(&inv.Email, &inv.WorkspaceRole, &inv.AppRoles); err != nil {
			return nil, fmt.Errorf("scan pending invite: %w", err)
		}
		invites = append(invites, inv)
	}
	return invites, rows.Err()
}

// DeletePendingInvite removes an invitation, whether because it was just accepted (the membership
// it described now exists) or because an admin revoked it. Silent on a missing row: both callers
// are removing something they want gone, and it already is.
func (s *Store) DeletePendingInvite(ctx context.Context, workspaceID, email string) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM pending_invites WHERE workspace_id = $1 AND email = $2`, workspaceID, email); err != nil {
		return fmt.Errorf("delete pending invite: %w", err)
	}
	return nil
}

// InviteToGroup records that email is asked to join groupID. An invitation already waiting gains the Group, and keeps the
// roles an admin chose for it.
func (s *Store) InviteToGroup(ctx context.Context, workspaceID, email, groupID string, appRoles map[string]string) error {
	if appRoles == nil {
		appRoles = map[string]string{}
	}
	_, err := s.q(ctx).Exec(ctx, `
		INSERT INTO pending_invites (workspace_id, email, workspace_role, app_roles, groups, workspace_invited)
		VALUES ($1, $2, 'member', $3, ARRAY[$4], FALSE)
		ON CONFLICT (workspace_id, email)
		DO UPDATE SET app_roles = $3::jsonb || pending_invites.app_roles,
		              groups = array_append(array_remove(pending_invites.groups, $4), $4),
		              created_at = NOW()
	`, workspaceID, email, appRoles, groupID)
	if err != nil {
		return fmt.Errorf("invite to group: %w", err)
	}
	return nil
}

// ListGroupInvites returns the addresses invited to groupID and not yet accepted.
func (s *Store) ListGroupInvites(ctx context.Context, workspaceID, groupID string) ([]string, error) {
	readLogFrom(ctx).record("pending invites of a group")
	rows, err := s.q(ctx).Query(ctx, `SELECT email FROM pending_invites WHERE workspace_id = $1 AND $2 = ANY(groups) ORDER BY email`, workspaceID, groupID)
	if err != nil {
		return nil, fmt.Errorf("list group invites: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// CancelGroupInvite withdraws the invitation to one Group. An invitation that existed only for teams, and names none
// any more, is removed with it.
func (s *Store) CancelGroupInvite(ctx context.Context, workspaceID, email, groupID string) error {
	return s.InTx(ctx, func(ctx context.Context) error {
		if _, err := s.q(ctx).Exec(ctx, `UPDATE pending_invites SET groups = array_remove(groups, $3) WHERE workspace_id = $1 AND email = $2`, workspaceID, email, groupID); err != nil {
			return fmt.Errorf("cancel group invite: %w", err)
		}
		if _, err := s.q(ctx).Exec(ctx, `DELETE FROM pending_invites WHERE workspace_id = $1 AND email = $2 AND groups = '{}' AND NOT workspace_invited`, workspaceID, email); err != nil {
			return fmt.Errorf("cancel group invite: %w", err)
		}
		return nil
	})
}
