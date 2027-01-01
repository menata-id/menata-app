package web

import (
	"net/http"
	"net/mail"
	"slices"
	"strings"

	"menata.app/internal/composition"
	"menata.app/internal/data"
	"menata.app/internal/domain"
	"menata.app/internal/rendering"
)

// teamTarget is the record a row id names, read again through its access rule, when the caller manages it and its Group is
// a team made for a record (never a Group the Workspace keeps for something else). It answers the request itself otherwise.
func teamTarget(w http.ResponseWriter, req *http.Request, env actionEnv, machineID, recordID string) (m *domain.Machine, rec *data.Record, team string, ok bool) {
	ctx := req.Context()
	m = machinesFor(ctx)[machineID]
	if m == nil || m.Membership == nil {
		http.NotFound(w, req)
		return nil, nil, "", false
	}
	rec, err := env.store.GetRecord(ctx, m.ID, recordID)
	if err != nil {
		recordError(w, err)
		return nil, nil, "", false
	}
	actor := pageViewer(currentActor(req, env.store, env.cfg), env.cfg)
	team = composition.DisplayString(rec.Values[m.Membership.Group])
	if !m.ManagedBy(rec.Values, actor) || !data.IsTeam(team) {
		http.Error(w, "only the owner of this record or an admin changes its people", http.StatusForbidden)
		return nil, nil, "", false
	}
	return m, rec, team, true
}

// runRemoveTeamMember takes a person out of the team of one record; the manager stays.
func runRemoveTeamMember(w http.ResponseWriter, req *http.Request, env actionEnv, record string) (string, bool) {
	machineID, recordID, user, ok := composition.ParseTeamRowID(record)
	if !ok {
		http.NotFound(w, req)
		return "", false
	}
	m, rec, team, ok := teamTarget(w, req, env, machineID, recordID)
	if !ok {
		return "", false
	}
	if user == composition.DisplayString(rec.Values[m.Membership.Manager]) {
		http.Error(w, "the owner stays", http.StatusForbidden)
		return "", false
	}
	ctx := req.Context()
	workspaceID, _ := data.WorkspaceScope(ctx)
	if err := env.store.RemoveGroupMember(ctx, workspaceID, team, user); err != nil {
		serverError(w, err)
		return "", false
	}
	return "", true
}

// maxTeamInvites bounds how many invitations one record may have waiting: its manager is not an admin, and each one is
// an email the Workspace sends.
const maxTeamInvites = 20

// runInviteTeamMember invites an address to the record's team. Nothing about the address is answered: whether it has an
// account or is in the Workspace shows only to whoever reads its mail.
func runInviteTeamMember(w http.ResponseWriter, req *http.Request, env actionEnv, record string) (string, bool) {
	machineID, recordID, ok := strings.Cut(record, "|")
	if !ok {
		http.NotFound(w, req)
		return "", false
	}
	m, rec, team, ok := teamTarget(w, req, env, machineID, recordID)
	if !ok {
		return "", false
	}
	email := normalizeEmail(req.FormValue("email"))
	if address, err := mail.ParseAddress(email); err != nil || address.Address != email {
		http.Error(w, "enter an email address", http.StatusUnprocessableEntity)
		return "", false
	}
	return sendTeamInvite(w, req, env, m, rec, team, email)
}

func sendTeamInvite(w http.ResponseWriter, req *http.Request, env actionEnv, m *domain.Machine, rec *data.Record, team, email string) (string, bool) {
	ctx := req.Context()
	workspaceID, _ := data.WorkspaceScope(ctx)
	waiting, err := env.store.ListGroupInvites(ctx, workspaceID, team)
	if err != nil {
		serverError(w, err)
		return "", false
	}
	if len(waiting) >= maxTeamInvites && !slices.Contains(waiting, email) {
		http.Error(w, "too many invitations are waiting here: cancel some first", http.StatusUnprocessableEntity)
		return "", false
	}
	if off, err := deactivated(ctx, env.store, email, workspaceID); err != nil {
		serverError(w, err)
		return "", false
	} else if off {
		http.Error(w, "that account cannot be added: ask an admin", http.StatusUnprocessableEntity)
		return "", false
	}
	if userID, member, err := resolveWorkspaceMembership(ctx, env.store, email, workspaceID); err != nil {
		serverError(w, err)
		return "", false
	} else if member {
		in, err := env.store.GroupMemberIDs(ctx, workspaceID, team)
		if err != nil {
			serverError(w, err)
			return "", false
		}
		if slices.Contains(in, userID) {
			http.Error(w, "that person is already here", http.StatusUnprocessableEntity)
			return "", false
		}
	}
	roles := map[string]string{}
	for _, a := range rendering.CurrentWorkspace(ctx).Applications {
		if m.Membership.Role != "" && slices.Contains(a.Machines, m.ID) {
			roles[a.ID] = m.Membership.Role
		}
	}
	if err := env.store.InviteToGroup(ctx, workspaceID, email, team, roles); err != nil {
		serverError(w, err)
		return "", false
	}
	sendInviteEmail(ctx, env.store, env.cfg, email, workspaceID, composition.DisplayString(rec.Values[m.LabelField()]))
	return "", true
}

func runResendTeamInvite(w http.ResponseWriter, req *http.Request, env actionEnv, record string) (string, bool) {
	return onWaitingInvite(w, req, env, record, func(m *domain.Machine, rec *data.Record, team, email string) (string, bool) {
		return sendTeamInvite(w, req, env, m, rec, team, email)
	})
}

func runCancelTeamInvite(w http.ResponseWriter, req *http.Request, env actionEnv, record string) (string, bool) {
	return onWaitingInvite(w, req, env, record, func(_ *domain.Machine, _ *data.Record, team, email string) (string, bool) {
		workspaceID, _ := data.WorkspaceScope(req.Context())
		if err := env.store.CancelGroupInvite(req.Context(), workspaceID, email, team); err != nil {
			serverError(w, err)
			return "", false
		}
		return "", true
	})
}

// onWaitingInvite runs then for an invitation really waiting at the record a row id names.
func onWaitingInvite(w http.ResponseWriter, req *http.Request, env actionEnv, record string, then func(*domain.Machine, *data.Record, string, string) (string, bool)) (string, bool) {
	machineID, recordID, email, ok := composition.ParseTeamRowID(record)
	if !ok {
		http.NotFound(w, req)
		return "", false
	}
	m, rec, team, ok := teamTarget(w, req, env, machineID, recordID)
	if !ok {
		return "", false
	}
	workspaceID, _ := data.WorkspaceScope(req.Context())
	waiting, err := env.store.ListGroupInvites(req.Context(), workspaceID, team)
	if err != nil {
		serverError(w, err)
		return "", false
	}
	if !slices.Contains(waiting, email) {
		http.NotFound(w, req)
		return "", false
	}
	return then(m, rec, team, email)
}
