package installer

import (
	"os"
	"strings"
	"testing"
)

// A plan names the files and the text each would have, writes nothing to the installation, and is exactly what applying the same edit then writes.
func TestPlanListEditWritesNothingAndIsWhatEditListThenWrites(t *testing.T) {
	manifest, file := tableFixture(t)
	before, _ := os.ReadFile(file)
	machine := strings.TrimSuffix(file, "applications/notes.yaml") + "note.yaml"
	machineBefore, _ := os.ReadFile(machine)
	five := 5
	edit := ListEdit{
		Dataset: "ds_open_notes", Limit: &five, Columns: []int{2, 0},
		Where: &WhereEdit{All: []Condition{{Field: "fld_s", Op: "not_equals", Value: "Done"}}},
	}
	plan, err := PlanListEdit(manifest, edit)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan) != 2 {
		t.Fatalf("the plan names %d files, want 2 (the Machine's Dataset and the Application's Table): %+v", len(plan), plan)
	}
	if a, _ := os.ReadFile(file); string(a) != string(before) {
		t.Error("planning changed the Application file")
	}
	if m, _ := os.ReadFile(machine); string(m) != string(machineBefore) {
		t.Error("planning changed the Machine file")
	}
	for _, c := range plan {
		if c.Before == c.After {
			t.Errorf("%s is in the plan but would not change", c.Path)
		}
	}
	if changed, err := EditList(manifest, edit); err != nil || !changed {
		t.Fatalf("EditList: changed=%v err=%v", changed, err)
	}
	for _, c := range plan {
		if got, _ := os.ReadFile(c.Path); string(got) != c.After {
			t.Errorf("%s: what was written is not what the plan said", c.Path)
		}
	}
}

// A change that would not load is refused in the plan, with the installation untouched; a change that changes nothing is an empty plan.
func TestPlanListEditRefusesWhatWouldNotLoadAndIsEmptyWhenNothingChanges(t *testing.T) {
	manifest, file := tableFixture(t)
	before, _ := os.ReadFile(file)
	machine := strings.TrimSuffix(file, "applications/notes.yaml") + "note.yaml"
	machineBefore, _ := os.ReadFile(machine)
	if plan, err := PlanListEdit(manifest, ListEdit{Dataset: "ds_open_notes", Where: &WhereEdit{
		All: []Condition{{Field: "fld_nope", Op: "equals", Value: "x"}},
	}}); err == nil {
		t.Fatalf("a condition on a Field that is not there was planned: %+v", plan)
	}
	if plan, err := PlanListEdit(manifest, ListEdit{Dataset: "ds_open_notes", Columns: []int{0, 1, 2}}); err != nil || len(plan) != 0 {
		t.Errorf("the present columns: plan=%+v err=%v, want an empty plan", plan, err)
	}
	if a, _ := os.ReadFile(file); string(a) != string(before) {
		t.Error("a refused plan changed the Application file")
	}
	if m, _ := os.ReadFile(machine); string(m) != string(machineBefore) {
		t.Error("a refused plan changed the Machine file")
	}
}
