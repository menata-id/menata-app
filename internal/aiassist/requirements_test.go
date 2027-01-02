package aiassist

import "testing"

func TestRequirementsAreCheckedAgainstTheChange(t *testing.T) {
	change := GeneratedChange{Kind: KindNewApplication, Application: &GeneratedApplication{ID: "app_x", Machines: []GeneratedMachine{{
		ID: "mch_x", Fields: []GeneratedField{{ID: "fld_day"}},
	}}}}
	got := CheckRequirements([]Requirement{
		{Asked: "a date", Status: RequirementBuilt, Parts: []string{"mch_x.fld_day"}},
		{Asked: "a streak", Status: RequirementBuilt, Parts: []string{"mch_x.fld_streak"}},
		{Asked: "holidays", Status: RequirementBuilt},
	}, change, nil)
	for i, want := range []bool{true, false, false} {
		if got[i].PartsFound != want {
			t.Errorf("%s: parts found = %v, want %v", got[i].Asked, got[i].PartsFound, want)
		}
	}
}

// What is not fully built is a gap, once: a named gap it points at is not repeated.
func TestAnUnbuiltRequirementIsAGap(t *testing.T) {
	reply := Reply{
		CapabilityGaps: []CapabilityGap{{CapabilityKey: "streak", Requested: "streak counting"}},
		Requirements: []Requirement{
			{Asked: "a date", Status: RequirementBuilt},
			{Asked: "count the streak", Status: RequirementMissing, GapKey: "streak"},
			{Asked: "skip holidays", Status: RequirementPartial},
		},
	}
	gaps := reply.Gaps()
	if len(gaps) != 2 || gaps[1].Requested != "skip holidays" || gaps[1].CapabilityKey != "skip-holidays" {
		t.Errorf("gaps = %+v", gaps)
	}
}
