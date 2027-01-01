package metadata

import (
	"strings"
	"testing"

	"menata.app/internal/domain"
)

// TestAccessRefusesARuleThatWouldNotRestrict: each of these would load as a Machine that reads as restricted and is not, or that
// nobody could see.
func TestAccessRefusesARuleThatWouldNotRestrict(t *testing.T) {
	apps := []domain.Application{{ID: "app_x", Roles: []string{"lead"}}}
	house := func(rule *domain.AccessRule) *domain.Machine {
		return &domain.Machine{ID: "mch_house", ApplicationID: "app_x", Access: rule, Fields: []domain.Field{
			{ID: "fld_team", Type: domain.FieldTypeGroup},
			{ID: "fld_name", Type: domain.FieldTypeText},
			{ID: "fld_up", Type: domain.FieldTypeRelation, RelatedMachine: "mch_note"},
		}}
	}
	note := func(rule *domain.AccessRule) *domain.Machine {
		return &domain.Machine{ID: "mch_note", ApplicationID: "app_x", Access: rule, Fields: []domain.Field{
			{ID: "fld_house", Type: domain.FieldTypeRelation, RelatedMachine: "mch_house"},
		}}
	}
	team := &domain.AccessRule{Read: []domain.AccessArm{{Group: "fld_team"}, {AppRole: "lead"}}}
	follow := &domain.AccessRule{From: "fld_house"}
	if err := validateAccess(apps, []*domain.Machine{house(team), note(follow)}); err != nil {
		t.Fatalf("a sound rule was refused: %v", err)
	}
	for name, c := range map[string]struct {
		house, note *domain.AccessRule
		want        string
	}{
		"neither":            {&domain.AccessRule{}, follow, "exactly one of read:"},
		"both":               {&domain.AccessRule{From: "fld_up", Read: team.Read}, follow, "exactly one of read:"},
		"two kinds in one":   {&domain.AccessRule{Read: []domain.AccessArm{{Group: "fld_team", AppRole: "lead"}}}, follow, "exactly one of group:"},
		"unknown field":      {&domain.AccessRule{Read: []domain.AccessArm{{Group: "fld_nope"}}}, follow, "not a field"},
		"wrong type":         {&domain.AccessRule{Read: []domain.AccessArm{{Person: "fld_name"}}}, follow, "want person"},
		"unknown role":       {&domain.AccessRule{Read: []domain.AccessArm{{AppRole: "boss"}}}, follow, "declares no role"},
		"open parent":        {nil, follow, "declares no access:"},
		"from not relation":  {team, &domain.AccessRule{From: "fld_nope"}, "not a relation"},
		"from goes in loops": {&domain.AccessRule{From: "fld_up"}, follow, "leads back"},
	} {
		err := validateAccess(apps, []*domain.Machine{house(c.house), note(c.note)})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want an issue saying %q", name, err, c.want)
		}
	}
}
