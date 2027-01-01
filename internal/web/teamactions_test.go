package web

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"menata.app/internal/authorization"
	"menata.app/internal/composition"
	"menata.app/internal/config"
	"menata.app/internal/data"
	"menata.app/internal/domain"
	"menata.app/internal/metadata"
	"menata.app/internal/storage"
)

// A house's own team: its owner is offered Remove and may use it; another member of the team may not, nobody removes the
// owner, and someone outside the team is neither shown it nor let change it.
func TestRecordTeamIsTheOwnersToTrim(t *testing.T) {
	_, manifest, _ := stageCase(t, "testdata/cases/house_project")
	app, err := metadata.LoadApplication(manifest)
	if err != nil {
		t.Fatal(err)
	}
	pool := authTestPool(t)
	store := data.NewStore(pool)
	ctx := context.Background()
	ws, err := store.CreateWorkspace(ctx, "Team Trim", "team-trim-test")
	if err != nil {
		t.Fatal(err)
	}
	installed := app.Workspace
	installed.Slug = ws.Slug
	cfg := config.Config{SessionSecret: "team-trim-secret", TemplatePath: realLibrary(t)}
	wsCtx := data.WithWorkspaceScope(ctx, ws.ID)
	people := map[string]string{}
	for _, name := range []string{"owner", "member", "outsider"} {
		email := "team_" + name + "@example.com"
		cleanupAuthTest(t, pool, ws.ID, email)
		u, err := store.CreateRecord(wsCtx, domain.UserMachineID, map[string]any{})
		if err != nil {
			t.Fatal(err)
		}
		if err := store.AddMember(ctx, ws.ID, u.ID, email, "member", ""); err != nil {
			t.Fatal(err)
		}
		if err := store.SetMemberAppRole(ctx, ws.ID, u.ID, installed.Applications[0].ID, "member"); err != nil {
			t.Fatal(err)
		}
		people[name] = u.ID
	}
	team, err := store.CreateGroupOf(wsCtx, ws.ID, "Elm house", people["owner"])
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetGroupMembers(ctx, team, []string{people["owner"], people["member"]}); err != nil {
		t.Fatal(err)
	}
	house, err := store.CreateRecord(wsCtx, "mch_house", map[string]any{"fld_name": "Elm house", "fld_owner": people["owner"], "fld_team": team})
	if err != nil {
		t.Fatal(err)
	}
	files, err := storage.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h := Routes(Deps{UserMachine: userMachineOf(t, app), Store: store, Files: files, Cfg: cfg,
		Workspaces: map[string]domain.Workspace{ws.Slug: installed}, DefaultWorkspaceID: ws.ID})
	do := func(who, method, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.AddCookie(&http.Cookie{Name: authorization.SessionCookieName, Value: sessionCookieValueForTest(t, cfg, people[who], 0)})
		req.AddCookie(&http.Cookie{Name: authorization.CSRFCookieName, Value: "t"})
		req.Header.Set("X-CSRF-Token", "t")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	page := "/record-team?" + url.Values{"machine": {"mch_house"}, "record": {house.ID}}.Encode()
	for who, offered := range map[string]bool{"owner": true, "member": false, "outsider": false} {
		rec := do(who, http.MethodGet, page)
		if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "remove_team_member") != offered || strings.Contains(rec.Body.String(), "Elm house") != (who != "outsider") {
			t.Errorf("%s: %d, offered Remove %v", who, rec.Code, strings.Contains(rec.Body.String(), "remove_team_member"))
		}
	}
	remove := func(who, person string) int {
		return do(who, http.MethodPost, "/runtime-actions/remove_team_member?"+url.Values{"record": {composition.TeamRowID("mch_house", house.ID, people[person])}}.Encode()).Code
	}
	inTeam := func() []string {
		ids, err := store.GroupMemberIDs(ctx, ws.ID, team)
		if err != nil {
			t.Fatal(err)
		}
		slices.Sort(ids)
		return ids
	}
	both := inTeam()
	for _, c := range []struct{ who, person string }{{"member", "owner"}, {"member", "member"}, {"outsider", "member"}, {"owner", "owner"}} {
		if code := remove(c.who, c.person); code < 400 || !slices.Equal(inTeam(), both) {
			t.Errorf("%s removing %s = %d, team %v", c.who, c.person, code, inTeam())
		}
	}
	if code := remove("owner", "member"); code >= 400 || !slices.Equal(inTeam(), []string{people["owner"]}) {
		t.Errorf("the owner removing a member = %d, team %v", code, inTeam())
	}

	// Inviting: only the owner, nobody joins before confirming, and confirming joins the team without a second membership.
	post := func(who, action, record string, form url.Values) int {
		req := httptest.NewRequest(http.MethodPost, "/runtime-actions/"+action+"?"+url.Values{"record": {record}}.Encode(), strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: authorization.SessionCookieName, Value: sessionCookieValueForTest(t, cfg, people[who], 0)})
		req.AddCookie(&http.Cookie{Name: authorization.CSRFCookieName, Value: "t"})
		req.Header.Set("X-CSRF-Token", "t")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	target := "mch_house|" + house.ID
	const newcomer, back = "team_new@example.com", "team_member@example.com"
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM credentials WHERE email = $1`, newcomer)
		_, _ = pool.Exec(ctx, `DELETE FROM outbox_emails WHERE workspace_id = $1`, ws.ID)
	})
	waiting := func() []string {
		out, err := store.ListGroupInvites(ctx, ws.ID, team)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	for _, who := range []string{"member", "outsider"} {
		if code := post(who, "invite_team_member", target, url.Values{"email": {newcomer}}); code < 400 || len(waiting()) != 0 {
			t.Errorf("%s inviting = %d, waiting %v", who, code, waiting())
		}
	}
	for _, email := range []string{newcomer, back} {
		if code := post("owner", "invite_team_member", target, url.Values{"email": {email}}); code >= 400 {
			t.Fatalf("the owner inviting %s = %d", email, code)
		}
	}
	if !slices.Equal(waiting(), []string{back, newcomer}) || !slices.Equal(inTeam(), []string{people["owner"]}) {
		t.Fatalf("after inviting: waiting %v, team %v (nobody joins before confirming)", waiting(), inTeam())
	}
	if body := do("owner", http.MethodGet, page).Body.String(); !strings.Contains(body, newcomer) || !strings.Contains(body, "invite_team_member") || !strings.Contains(body, "cancel_team_invite") {
		t.Error("the owner is not shown who is waiting, with its actions")
	}
	if body := do("member", http.MethodGet, page).Body.String(); strings.Contains(body, newcomer) {
		t.Error("an invited address is shown to someone who does not manage the house")
	}
	row := composition.TeamRowID("mch_house", house.ID, newcomer)
	if code := post("member", "cancel_team_invite", row, nil); code < 400 || len(waiting()) != 2 {
		t.Errorf("a member cancelling = %d", code)
	}
	if code := post("owner", "resend_team_invite", row, nil); code >= 400 {
		t.Errorf("resend = %d", code)
	}
	if code := post("owner", "cancel_team_invite", row, nil); code >= 400 || !slices.Equal(waiting(), []string{back}) {
		t.Errorf("cancel = %d, waiting %v", code, waiting())
	}
	if _, err := store.GetPendingInvite(ctx, ws.ID, newcomer); err == nil {
		t.Error("a cancelled invitation to one team is still an invitation")
	}
	// An existing member accepts: same record, their role kept, now in the team.
	invite, err := store.GetPendingInvite(ctx, ws.ID, back)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetMemberAppRole(ctx, ws.ID, people["member"], installed.Applications[0].ID, "editor"); err != nil {
		t.Fatal(err)
	}
	if names := joinedNames(ctx, store, ws.ID, back); !slices.Equal(names, []string{"Elm house"}) {
		t.Errorf("the accept page names %v", names)
	}
	user := userMachineOf(t, app)
	if err := admitInvitedMember(ctx, user, store, *invite); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(inTeam(), both) {
		t.Errorf("an existing member accepting: team %v, want %v", inTeam(), both)
	}
	if roles, err := store.AppRolesOf(ctx, ws.ID, people["member"]); err != nil || roles[installed.Applications[0].ID] != "editor" {
		t.Errorf("their role was replaced: %v %v", roles, err)
	}
	if members, err := store.ListMemberships(ctx, back); err != nil || len(members) != 1 {
		t.Errorf("memberships = %d %v, want the one they had", len(members), err)
	}
	// Someone new accepts: a member, with the role `membership:` names, in this team and no other.
	if code := post("owner", "invite_team_member", target, url.Values{"email": {newcomer}}); code >= 400 {
		t.Fatalf("inviting again = %d", code)
	}
	if err := store.CreateCredential(ctx, newcomer, "New Person", "x", true); err != nil {
		t.Fatal(err)
	}
	invite, err = store.GetPendingInvite(ctx, ws.ID, newcomer)
	if err != nil {
		t.Fatal(err)
	}
	if err := admitInvitedMember(ctx, user, store, *invite); err != nil {
		t.Fatal(err)
	}
	joined, ok, err := resolveWorkspaceMembership(ctx, store, newcomer, ws.ID)
	if err != nil || !ok || !slices.Contains(inTeam(), joined) {
		t.Fatalf("the newcomer is not in the team: %v %v %v", joined, ok, err)
	}
	if roles, err := store.AppRolesOf(ctx, ws.ID, joined); err != nil || roles[installed.Applications[0].ID] != "member" {
		t.Errorf("the newcomer's role = %v %v, want member", roles, err)
	}
	if _, err := store.GetPendingInvite(ctx, ws.ID, newcomer); err == nil {
		t.Error("the accepted invitation is still waiting")
	}

	// A person an admin deactivated is not invited back by a house's owner, and an invitation already out does not let them in.
	if code := post("owner", "remove_team_member", composition.TeamRowID("mch_house", house.ID, joined), nil); code >= 400 {
		t.Fatalf("removing the newcomer = %d", code)
	}
	if code := post("owner", "invite_team_member", target, url.Values{"email": {newcomer}}); code >= 400 {
		t.Fatalf("inviting them again = %d", code)
	}
	invite, err = store.GetPendingInvite(ctx, ws.ID, newcomer)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE workspace_members SET deactivated_at = now() WHERE workspace_id = $1 AND user_record_id = $2`, ws.ID, joined); err != nil {
		t.Fatal(err)
	}
	if err := admitInvitedMember(ctx, user, store, *invite); !errors.Is(err, errDeactivatedMember) || slices.Contains(inTeam(), joined) {
		t.Errorf("accepting while deactivated = %v, team %v", err, inTeam())
	}
	if code := post("owner", "resend_team_invite", row, nil); code < 400 {
		t.Errorf("inviting a deactivated person = %d", code)
	}
}
