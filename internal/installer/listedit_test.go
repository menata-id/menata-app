package installer

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"menata.app/internal/domain"
	"menata.app/internal/metadata"
)

const editMachine = `# Notes. This comment must survive every edit.
id: mch_note
name: Note
fields:
  - { id: fld_t, name: Title, type: text }   # trailing comment
  - { id: fld_due, name: Due, type: date }
  - { id: fld_s, name: Status, type: status, default: Open, options: [Open, Done] }
datasets:
  # The list the screen shows.
  - id: ds_open_notes
    select: records
    where:
      all:
        - { field: fld_t, op: contains, value: $parameters.q, optional: true }
    sort: [{ field: fld_t }]
    limit: 50
  # Another list; the edit must not reach it.
  - { id: ds_other, select: records, sort: [{ field: fld_t }], limit: 10 }
`

func editFixture(t *testing.T) (manifest, machineFile string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "workspaces")
	for path, body := range map[string]string{
		filepath.Join(root, "user.yaml"):                         "id: mch_user\nname: User\nfields:\n  - id: fld_name\n    name: Name\n    type: text\n",
		filepath.Join(dir, "acme", "note.yaml"):                  editMachine,
		filepath.Join(dir, "acme", "applications", "notes.yaml"): switchApp,
		filepath.Join(dir, "acme.yaml"):                          "workspace: acme\nmachines:\n  - ../user.yaml\n  - acme/note.yaml\napplications:\n  - acme/applications/notes.yaml\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(dir, "acme.yaml"), filepath.Join(dir, "acme", "note.yaml")
}

// U1, "only the ones not finished" (board Tampilan; plan 2026-12-05 §U1): one free condition on the list's Dataset, written
// where the Dataset is, with the screen's own optional condition kept, every other line of the file byte-identical, and the
// Workspace still loading.
func TestEditListAddsAFreeConditionAndTouchesNothingElse(t *testing.T) {
	manifest, file := editFixture(t)
	before, _ := os.ReadFile(file)

	changed, err := EditList(manifest, ListEdit{Dataset: "ds_open_notes", Where: &WhereEdit{
		All: []Condition{{Field: "fld_s", Op: "not_equals", Value: "Done"}},
	}})
	if err != nil || !changed {
		t.Fatalf("EditList: changed=%v err=%v", changed, err)
	}
	after, _ := os.ReadFile(file)

	loaded, err := metadata.LoadApplication(manifest)
	if err != nil {
		t.Fatalf("the Workspace no longer loads: %v", err)
	}
	var found bool
	for _, m := range loaded.Workspace.Machines {
		for _, ds := range m.Datasets {
			if ds.ID != "ds_open_notes" {
				continue
			}
			found = true
			var free, optional int
			for _, c := range ds.Where.All {
				if c.Field == "fld_s" && c.Op == "not_equals" && c.Value == "Done" {
					free++
				}
				if c.Optional {
					optional++
				}
			}
			if free != 1 || optional != 1 {
				t.Errorf("ds_open_notes where: free=%d optional=%d, want 1 and 1", free, optional)
			}
		}
	}
	if !found {
		t.Fatal("ds_open_notes is gone")
	}

	// Outside the Dataset's own lines, nothing may differ.
	lines := func(b []byte) []string { return strings.Split(string(b), "\n") }
	b, a := lines(before), lines(after)
	if a[0] != b[0] || !strings.Contains(string(after), "# trailing comment") || !strings.Contains(string(after), "# Another list; the edit must not reach it.") {
		t.Error("a comment or the first line changed")
	}
	if !strings.Contains(string(after), "- { id: ds_other, select: records, sort: [{ field: fld_t }], limit: 10 }") {
		t.Error("the other Dataset was touched")
	}
	if len(a)-len(b) != 1 {
		t.Errorf("the edit added %d lines, want 1", len(a)-len(b))
	}
}

func editAndRead(t *testing.T, manifest, file string, e ListEdit) (changed bool, after string, err error) {
	t.Helper()
	changed, err = EditList(manifest, e)
	b, _ := os.ReadFile(file)
	return changed, string(b), err
}

func datasetWhere(t *testing.T, manifest, id string) (all, any int) {
	t.Helper()
	loaded, err := metadata.LoadApplication(manifest)
	if err != nil {
		t.Fatalf("does not load: %v", err)
	}
	for _, m := range loaded.Workspace.Machines {
		for _, ds := range m.Datasets {
			if ds.ID == id && ds.Where != nil {
				return len(ds.Where.All), len(ds.Where.Any)
			}
		}
	}
	return 0, 0
}

// A Dataset written as one flow line takes a where on that line, and nothing else in the file moves.
func TestEditListWritesAWhereIntoAFlowLineDataset(t *testing.T) {
	manifest, file := editFixture(t)
	before, _ := os.ReadFile(file)
	changed, after, err := editAndRead(t, manifest, file, ListEdit{Dataset: "ds_other", Where: &WhereEdit{
		All: []Condition{{Field: "fld_s", Op: "equals", Value: "Open"}},
	}})
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	if n := strings.Count(after, "\n"); n != strings.Count(string(before), "\n") {
		t.Errorf("a flow-line edit changed the line count: %d", n)
	}
	if all, _ := datasetWhere(t, manifest, "ds_other"); all != 1 {
		t.Errorf("ds_other where.all = %d, want 1", all)
	}
	if !strings.Contains(after, "limit: 10") || !strings.Contains(after, "sort: [{ field: fld_t }]") {
		t.Error("the flow line lost a key")
	}
}

// Asking for the state a list is already in writes nothing; asking for none removes only the free conditions and leaves the
// screen's own.
func TestEditListIsIdempotentAndRemovesOnlyFreeConditions(t *testing.T) {
	manifest, file := editFixture(t)
	free := &WhereEdit{All: []Condition{{Field: "fld_s", Op: "not_equals", Value: "Done"}}}
	if _, err := EditList(manifest, ListEdit{Dataset: "ds_open_notes", Where: free}); err != nil {
		t.Fatal(err)
	}
	mid, _ := os.ReadFile(file)
	changed, err := EditList(manifest, ListEdit{Dataset: "ds_open_notes", Where: free})
	if err != nil || changed {
		t.Fatalf("second identical edit: changed=%v err=%v", changed, err)
	}
	if again, _ := os.ReadFile(file); string(again) != string(mid) {
		t.Fatal("an unchanged edit rewrote the file")
	}
	if _, err := EditList(manifest, ListEdit{Dataset: "ds_open_notes", Where: &WhereEdit{}}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(file)
	if !strings.Contains(string(b), "optional: true") || strings.Contains(string(b), "not_equals") {
		t.Errorf("clearing the free conditions did the wrong thing:\n%s", b)
	}
}

// A condition on a Field the Machine does not have is refused by the loader, and the file is put back byte for byte.
func TestEditListPutsTheFileBackWhenTheWorkspaceStopsLoading(t *testing.T) {
	manifest, file := editFixture(t)
	before, _ := os.ReadFile(file)
	changed, err := EditList(manifest, ListEdit{Dataset: "ds_open_notes", Where: &WhereEdit{
		All: []Condition{{Field: "fld_nope", Op: "equals", Value: "x"}},
	}})
	if err == nil || changed {
		t.Fatalf("changed=%v err=%v, want a refusal", changed, err)
	}
	if after, _ := os.ReadFile(file); string(after) != string(before) {
		t.Error("the file was not put back")
	}
	if _, err := metadata.LoadApplication(manifest); err != nil {
		t.Errorf("the Workspace no longer loads after the rollback: %v", err)
	}
}

// Ids repeat across Workspaces and a file every Workspace shares is nobody's to edit.
func TestEditListRefusesAListThisWorkspaceDoesNotOwn(t *testing.T) {
	manifest, _ := editFixture(t)
	_, err := EditList(manifest, ListEdit{Dataset: "ds_nowhere", Where: &WhereEdit{}})
	var rej *RejectedError
	if !errors.As(err, &rej) {
		t.Fatalf("an unknown list: err=%v, want a RejectedError", err)
	}
}

// A where block with a comment line in it is refused rather than silently losing the comment.
func TestEditListRefusesToDropACommentInsideTheWhere(t *testing.T) {
	manifest, file := editFixture(t)
	b, _ := os.ReadFile(file)
	with := strings.Replace(string(b), "      all:\n", "      all:\n        # keep me\n", 1)
	if with == string(b) {
		t.Fatal("fixture edit did not apply")
	}
	if err := os.WriteFile(file, []byte(with), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := EditList(manifest, ListEdit{Dataset: "ds_open_notes", Where: &WhereEdit{
		All: []Condition{{Field: "fld_s", Op: "equals", Value: "Open"}},
	}})
	if err == nil || changed {
		t.Fatalf("changed=%v err=%v, want a refusal", changed, err)
	}
	if after, _ := os.ReadFile(file); string(after) != with {
		t.Error("a refused edit changed the file")
	}
}

// A list declared in a file every Workspace shares (../user.yaml) is not this Workspace's to change: the edit is refused and the
// shared file is left exactly as it was.
func TestEditListRefusesASharedFile(t *testing.T) {
	manifest, _ := editFixture(t)
	shared := filepath.Join(filepath.Dir(manifest), "..", "user.yaml")
	b, _ := os.ReadFile(shared)
	with := string(b) + "datasets:\n  - { id: ds_everyone, select: records, sort: [{ field: fld_name }], limit: 5 }\n"
	if err := os.WriteFile(shared, []byte(with), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := EditList(manifest, ListEdit{Dataset: "ds_everyone", Where: &WhereEdit{
		All: []Condition{{Field: "fld_name", Op: "is_empty"}},
	}})
	var rej *RejectedError
	if changed || !errors.As(err, &rej) {
		t.Fatalf("changed=%v err=%v, want a RejectedError", changed, err)
	}
	if after, _ := os.ReadFile(shared); string(after) != with {
		t.Error("the shared file was changed")
	}
}

// A limit and an order are written where they stand, on a block Dataset and on a one-line flow map alike, and asking again for what is there writes nothing.
func TestEditListChangesTheLimitAndTheOrderInPlace(t *testing.T) {
	manifest, file := editFixture(t)
	three := 3
	for _, id := range []string{"ds_open_notes", "ds_other"} {
		changed, after, err := editAndRead(t, manifest, file, ListEdit{Dataset: id, Limit: &three, Sort: []SortKey{{Field: "fld_due", Direction: "asc"}, {Field: "fld_t", Direction: "desc"}}})
		if err != nil || !changed {
			t.Fatalf("%s: changed=%v err=%v", id, changed, err)
		}
		if !strings.Contains(after, "limit: 3") || !strings.Contains(after, "{ field: fld_due, direction: asc }, { field: fld_t, direction: desc }") {
			t.Errorf("%s: the new limit or order is not in the file:\n%s", id, after)
		}
		again, err := EditList(manifest, ListEdit{Dataset: id, Limit: &three, Sort: []SortKey{{Field: "fld_due", Direction: "asc"}, {Field: "fld_t", Direction: "desc"}}})
		if err != nil || again {
			t.Errorf("%s: the same edit twice: changed=%v err=%v", id, again, err)
		}
	}
	b, _ := os.ReadFile(file)
	if !strings.Contains(string(b), "optional: true") || !strings.Contains(string(b), "# Another list; the edit must not reach it.") {
		t.Error("a limit or order edit lost the screen's condition or a comment")
	}
}

// A zero limit, an empty order and an unknown direction are refused before any file is read.
func TestEditListRefusesAnImpossibleLimitOrOrder(t *testing.T) {
	manifest, file := editFixture(t)
	before, _ := os.ReadFile(file)
	zero := 0
	for name, e := range map[string]ListEdit{
		"zero limit":    {Dataset: "ds_other", Limit: &zero},
		"empty order":   {Dataset: "ds_other", Sort: []SortKey{}},
		"bad direction": {Dataset: "ds_other", Sort: []SortKey{{Field: "fld_t", Direction: "sideways"}}},
	} {
		if changed, err := EditList(manifest, e); err == nil || changed {
			t.Errorf("%s: changed=%v err=%v, want a refusal", name, changed, err)
		}
	}
	if after, _ := os.ReadFile(file); string(after) != string(before) {
		t.Error("a refused edit changed the file")
	}
}

const tableApp = `# The Notes application. A comment the edit must not lose.
id: app_notes
name: Notes
machines: [mch_note]
navigation:
  - id: nav_notes
    label: Notes
    title: Notes
    route: /pages/nav_notes
    page:
      layout: stack
      gap: default
      children:
        - component: Table
          label: Notes
          empty: Nothing yet.
          framed: true
          columns:
            - { header: Title, field: fld_t, href: record, total: count, total_label: notes }
            # between the first and the second column
            - { header: Due, field: fld_due, align: end }
            - header: Status
              field: fld_s
          binding: { dataset: ds_open_notes, rows: records }
`

func tableFixture(t *testing.T) (manifest, appFile string) {
	t.Helper()
	manifest, _ = editFixture(t)
	appFile = filepath.Join(filepath.Dir(manifest), "acme", "applications", "notes.yaml")
	if err := os.WriteFile(appFile, []byte(tableApp), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := metadata.LoadApplication(manifest); err != nil {
		t.Fatalf("the Table fixture does not load: %v", err)
	}
	return manifest, appFile
}

func headersAfterLoad(t *testing.T, manifest string) []string {
	t.Helper()
	loaded, err := metadata.LoadApplication(manifest)
	if err != nil {
		t.Fatalf("does not load: %v", err)
	}
	var out []string
	var walk func(n *domain.PageNode)
	walk = func(n *domain.PageNode) {
		if n.Type == string(domain.ComponentTable) {
			for _, c := range n.Columns {
				out = append(out, c.Header)
			}
		}
		for i := range n.Children {
			walk(&n.Children[i])
		}
	}
	for _, a := range loaded.Workspace.Applications {
		for i := range a.Navigation {
			if a.Navigation[i].Page != nil {
				walk(a.Navigation[i].Page)
			}
		}
	}
	return out
}

// Columns are reordered and dropped by moving their text: a column keeps its alignment, total and block layout, the comment between columns stays where it was,
// and a second call asking for the same order writes nothing.
func TestEditListMovesAndDropsColumnsAsWritten(t *testing.T) {
	manifest, file := tableFixture(t)
	changed, err := EditList(manifest, ListEdit{Dataset: "ds_open_notes", Columns: []int{2, 0}})
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	if got := headersAfterLoad(t, manifest); !reflect.DeepEqual(got, []string{"Status", "Title"}) {
		t.Fatalf("the columns after the edit are %v, want [Status Title]", got)
	}
	b, _ := os.ReadFile(file)
	text := string(b)
	// The comment sat between the first and the second column; it is still between the two columns now at the front and the back.
	const moved = "              field: fld_s\n            # between the first and the second column\n            - { header: Title,"
	if !strings.Contains(text, moved) {
		t.Errorf("the comment between the columns did not stay between them:\n%s", text)
	}
	for _, want := range []string{"total: count, total_label: notes", "- header: Status\n              field: fld_s\n", "# The Notes application. A comment the edit must not lose."} {
		if !strings.Contains(text, want) {
			t.Errorf("the edit lost %q:\n%s", want, text)
		}
	}
	// Two columns remain, so keeping both in their present order is the state it is already in.
	again, err := EditList(manifest, ListEdit{Dataset: "ds_open_notes", Columns: []int{0, 1}})
	if err != nil || again {
		t.Fatalf("asking for the present order: changed=%v err=%v, want no change", again, err)
	}
	if after, _ := os.ReadFile(file); string(after) != text {
		t.Error("an edit that changes nothing rewrote the file")
	}
}

// A position the Table does not have, a repeated one and an empty list are refused and leave the file as it was.
func TestEditListRefusesColumnsThatCannotBe(t *testing.T) {
	manifest, file := tableFixture(t)
	before, _ := os.ReadFile(file)
	for name, cols := range map[string][]int{"past the end": {0, 5}, "repeated": {1, 1}, "negative": {-1}, "none": {}} {
		if changed, err := EditList(manifest, ListEdit{Dataset: "ds_open_notes", Columns: cols}); err == nil || changed {
			t.Errorf("%s: changed=%v err=%v, want a refusal", name, changed, err)
		}
	}
	if after, _ := os.ReadFile(file); string(after) != string(before) {
		t.Error("a refused edit changed the file")
	}
}
