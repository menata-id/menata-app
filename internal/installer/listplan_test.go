package installer

import (
	"os"
	"path/filepath"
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

// A manifest may name a file any distance from itself (the shared files of a host laid out as it likes), and the check still runs on a copy that keeps their places: the
// plan is not refused for where the files sit, and it still writes nothing.
func TestPlanListEditCopiesFilesWhateverTheirDistanceFromTheManifest(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "hosts", "one", "workspaces")
	manifest := filepath.Join(dir, "acme.yaml")
	for path, body := range map[string]string{
		filepath.Join(root, "user.yaml"):                         "id: mch_user\nname: User\nfields:\n  - id: fld_name\n    name: Name\n    type: text\n",
		filepath.Join(dir, "acme", "note.yaml"):                  editMachine,
		filepath.Join(dir, "acme", "applications", "notes.yaml"): switchApp,
		manifest: "workspace: acme\nmachines:\n  - ../../../user.yaml\n  - acme/note.yaml\napplications:\n  - acme/applications/notes.yaml\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	limit := 7
	plan, err := PlanListEdit(manifest, ListEdit{Dataset: "ds_open_notes", Limit: &limit})
	if err != nil || len(plan) != 1 || !strings.Contains(plan[0].After, "limit: 7") {
		t.Fatalf("plan: %+v err=%v", plan, err)
	}
	if after, _ := os.ReadFile(filepath.Join(dir, "acme", "note.yaml")); string(after) != editMachine {
		t.Error("planning wrote the live file")
	}
}
