package web

import (
	"net/http"

	"menata.app/internal/composition"
	"menata.app/internal/data"
)

// runRemoveTeamMember takes a person out of the team of one record. The row id names the Machine, the record and the person;
// everything else is read again here, through the record's access rule: the caller must manage the record, its Group must be
// a team made for a record (never a Group the Workspace keeps for something else), and the manager stays.
func runRemoveTeamMember(w http.ResponseWriter, req *http.Request, env actionEnv, record string) (string, bool) {
	ctx := req.Context()
	machineID, recordID, user, ok := composition.ParseTeamRowID(record)
	m := machinesFor(ctx)[machineID]
	if !ok || m == nil || m.Membership == nil {
		http.NotFound(w, req)
		return "", false
	}
	rec, err := env.store.GetRecord(ctx, m.ID, recordID)
	if err != nil {
		recordError(w, err)
		return "", false
	}
	actor := pageViewer(currentActor(req, env.store, env.cfg), env.cfg)
	team := composition.DisplayString(rec.Values[m.Membership.Group])
	if !m.ManagedBy(rec.Values, actor) || !data.IsTeam(team) || user == composition.DisplayString(rec.Values[m.Membership.Manager]) {
		http.Error(w, "only the owner of this record or an admin removes people from it, and the owner stays", http.StatusForbidden)
		return "", false
	}
	workspaceID, _ := data.WorkspaceScope(ctx)
	if err := env.store.RemoveGroupMember(ctx, workspaceID, team, user); err != nil {
		serverError(w, err)
		return "", false
	}
	return "", true
}
