package web

import (
	"context"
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
}
