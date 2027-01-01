package execution

import (
	"context"
	"slices"
	"testing"

	"menata.app/internal/data"
	"menata.app/internal/domain"
)

// A record of a Machine with membership gets a team of its own, holding whoever manages it; a team the creator is not in
// is not one they can attach their record to.
func TestFoundTeam(t *testing.T) {
	pool := testPool(t)
	store := data.NewStore(pool)
	ctx := context.Background()
	ws, err := store.CreateWorkspace(ctx, "Found Team", "found-team-workspace")
	if err != nil {
		t.Fatal(err)
	}
	cleanupTest(t, pool, ws.ID, "unused_found_team@example.com")
	wsCtx := data.WithWorkspaceScope(ctx, ws.ID)
	m := &domain.Machine{ID: "mch_place", Name: "Place",
		Fields:     []domain.Field{{ID: "fld_name", Type: domain.FieldTypeText}, {ID: "fld_owner", Type: domain.FieldTypePerson}, {ID: "fld_team", Type: domain.FieldTypeGroup}},
		CardFields: []domain.CardField{{Field: "fld_name", Role: domain.CardFieldRoleTitle}},
		Membership: &domain.MembershipRule{Group: "fld_team", Manager: "fld_owner"}}

	for name, c := range map[string]struct {
		values map[string]any
		actor  domain.Actor
		keeps  bool
		member string
	}{
		"nothing chosen":          {map[string]any{}, domain.Actor{ID: "usr_a"}, false, "usr_a"},
		"made for someone else":   {map[string]any{"fld_owner": "usr_b"}, domain.Actor{ID: "usr_a", WorkspaceRole: "admin"}, false, "usr_b"},
		"a team the maker is in":  {map[string]any{"fld_team": "grp_x"}, domain.Actor{ID: "usr_a", Groups: map[string]bool{"grp_x": true}}, true, "usr_a"},
		"a team they are not in":  {map[string]any{"fld_team": "grp_x"}, domain.Actor{ID: "usr_a"}, false, "usr_a"},
		"an admin chooses a team": {map[string]any{"fld_team": "grp_x"}, domain.Actor{ID: "usr_a", WorkspaceRole: "admin"}, true, "usr_a"},
	} {
		c.values["fld_name"] = name
		if err := FoundTeam(wsCtx, store, m, c.values, c.actor); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if c.values["fld_owner"] != c.member {
			t.Errorf("%s: owner %v, want %s", name, c.values["fld_owner"], c.member)
		}
		team, _ := c.values["fld_team"].(string)
		if (team == "grp_x") != c.keeps {
			t.Errorf("%s: team %q, kept %v", name, team, c.keeps)
		}
		if c.keeps {
			continue
		}
		g, err := store.GetGroup(ctx, ws.ID, team)
		ids, err2 := store.GroupMemberIDs(ctx, ws.ID, team)
		if err != nil || err2 != nil || g.Name != name || !slices.Equal(ids, []string{c.member}) {
			t.Errorf("%s: group %+v members %v (%v %v)", name, g, ids, err, err2)
		}
	}
	none := map[string]any{}
	if err := FoundTeam(wsCtx, store, &domain.Machine{ID: "mch_plain"}, none, domain.Actor{ID: "usr_a"}); err != nil || len(none) != 0 {
		t.Errorf("a Machine without membership was written to: %v %v", none, err)
	}
}
