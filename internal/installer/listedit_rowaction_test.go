package installer

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"menata.app/internal/domain"
	"menata.app/internal/metadata"
)

// editMachineEdges are the Notes Machine's two edges: Finish (Open to Done) and Reopen (Done to Open).
const editMachineEdges = `
transitions:
  - { id: trn_finish, name: Finish, field: fld_s, from: Open, to: Done, action: edit }
  - { id: trn_reopen, name: Reopen, field: fld_s, from: Done, to: Open, action: edit }
`

// rowActionFixture is tableFixture over a Machine that has edges, so a Table can carry a button for one.
func rowActionFixture(t *testing.T) (manifest, appFile string) {
	t.Helper()
	manifest, appFile = tableFixture(t)
	machineFile := filepath.Join(filepath.Dir(manifest), "acme", "note.yaml")
	b, err := os.ReadFile(machineFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(machineFile, append(b, []byte(editMachineEdges)...), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := metadata.LoadApplication(manifest); err != nil {
		t.Fatalf("the row action fixture does not load: %v", err)
	}
	return manifest, appFile
}

const tableBindingLine = "          binding: { dataset: ds_open_notes, rows: records }\n"

const finishButton = "          children:\n" +
	"            - component: Button\n" +
	"              label: Finish\n" +
	"              variant: secondary\n" +
	"              binding: { write: transition, transition: trn_finish }\n"

const deleteButton = "            - component: Button\n" +
	"              label: Delete\n" +
	"              variant: danger\n" +
	"              confirm: Delete this note?\n" +
	"              binding: { write: delete }\n"

func finish(remove bool) ListEdit {
	return ListEdit{Dataset: "ds_open_notes", RowActions: []RowActionEdit{{Edge: "trn_finish", Label: "Finish", Remove: remove}}}
}

// rowActionsAfterLoad is the Table's children as the loader reads them: the component and the binding of each.
func rowActionsAfterLoad(t *testing.T, manifest string) []string {
	t.Helper()
	loaded, err := metadata.LoadApplication(manifest)
	if err != nil {
		t.Fatalf("does not load: %v", err)
	}
	var out []string
	var walk func(n *domain.PageNode)
	walk = func(n *domain.PageNode) {
		if n.Type == string(domain.ComponentTable) {
			for _, c := range n.Children {
				b := ""
				if c.Binding != nil {
					b = c.Binding.Write + ":" + c.Binding.Transition
				}
				out = append(out, c.Type+" "+b)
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

// A button for an edge of the Machine is a child of the list's Table, and adding it writes those lines and moves nothing else: the Table had no children, so the key
// is made, the button sits under it, and the Workspace loads with the button where the loader reads it. Asking again changes nothing, and taking it away gives back the
// very bytes the file had.
func TestEditListAddsAndRemovesAnEdgeButton(t *testing.T) {
	manifest, appFile := rowActionFixture(t)
	before, _ := os.ReadFile(appFile)

	if changed, err := EditList(manifest, finish(false)); err != nil || !changed {
		t.Fatalf("adding the button: changed=%v err=%v", changed, err)
	}
	after, _ := os.ReadFile(appFile)
	if want := strings.Replace(string(before), tableBindingLine, tableBindingLine+finishButton, 1); string(after) != want {
		t.Errorf("the button is not the lines under the Table's own key:\n%s", after)
	}
	if got := rowActionsAfterLoad(t, manifest); len(got) != 1 || got[0] != "Button transition:trn_finish" {
		t.Errorf("the loader does not read the button as the Table's child: %v", got)
	}
	if changed, err := EditList(manifest, finish(false)); err != nil || changed {
		t.Errorf("the same button again: changed=%v err=%v, want no change", changed, err)
	}
	if changed, err := EditList(manifest, finish(true)); err != nil || !changed {
		t.Fatalf("taking it away: changed=%v err=%v", changed, err)
	}
	if gone, _ := os.ReadFile(appFile); string(gone) != string(before) {
		t.Errorf("taking the only button away did not give back the file:\n%s", gone)
	}
	if changed, err := EditList(manifest, finish(true)); err != nil || changed {
		t.Errorf("taking away what is not there: changed=%v err=%v, want no change", changed, err)
	}
}

// A Delete button is the other kind: no edge, and a question before it is done. It joins the buttons the Table already has, after the last of them, and every
// other child keeps its place; taking one of two away leaves the other and the key.
func TestEditListAddsDeleteAfterTheButtonsThereAreAndTakesItAwayAlone(t *testing.T) {
	manifest, appFile := rowActionFixture(t)
	base, _ := os.ReadFile(appFile)
	if _, err := EditList(manifest, finish(false)); err != nil {
		t.Fatal(err)
	}
	one, _ := os.ReadFile(appFile)
	del := ListEdit{Dataset: "ds_open_notes", RowActions: []RowActionEdit{{Delete: true, Label: "Delete", Confirm: "Delete this note?"}}}
	if changed, err := EditList(manifest, del); err != nil || !changed {
		t.Fatalf("adding Delete: changed=%v err=%v", changed, err)
	}
	two, _ := os.ReadFile(appFile)
	if string(two) != string(one)+deleteButton {
		t.Errorf("Delete is not the lines after the button there was:\n%s", two)
	}
	if got := rowActionsAfterLoad(t, manifest); len(got) != 2 || got[0] != "Button transition:trn_finish" || got[1] != "Button delete:" {
		t.Errorf("the children are not Finish then Delete: %v", got)
	}
	del.RowActions[0].Remove = true
	if changed, err := EditList(manifest, del); err != nil || !changed {
		t.Fatalf("taking Delete away: changed=%v err=%v", changed, err)
	}
	if left, _ := os.ReadFile(appFile); string(left) != string(one) {
		t.Errorf("taking Delete away moved more than its lines:\n%s", left)
	}
	if _, err := EditList(manifest, finish(true)); err != nil {
		t.Fatal(err)
	}
	if gone, _ := os.ReadFile(appFile); string(gone) != string(base) {
		t.Errorf("the file is not what it was once both are gone:\n%s", gone)
	}
}

// A comment inside the Table's children and a button that is not ours (an Edit popover) are the page's own: they stay where they are, in order, when a button is
// added after them and when one of ours is taken away.
func TestARowActionEditLeavesTheChildrenItDoesNotOwn(t *testing.T) {
	manifest, appFile := rowActionFixture(t)
	b, _ := os.ReadFile(appFile)
	own := "          children:\n" +
		"            # The page's own Edit; this comment is not ours.\n" +
		"            - component: Popover\n" +
		"              label: Edit\n" +
		"              title: Edit note\n" +
		"              trigger: secondary\n" +
		"              align: end\n" +
		"              density: regular\n" +
		"              children:\n" +
		"                - component: Form\n" +
		"                  submit: Save\n" +
		"                  binding: { write: update }\n"
	seeded := strings.Replace(string(b), tableBindingLine, tableBindingLine+own, 1)
	if err := os.WriteFile(appFile, []byte(seeded), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := metadata.LoadApplication(manifest); err != nil {
		t.Fatalf("the seeded page does not load: %v", err)
	}
	if changed, err := EditList(manifest, finish(false)); err != nil || !changed {
		t.Fatalf("adding after the page's own: changed=%v err=%v", changed, err)
	}
	after, _ := os.ReadFile(appFile)
	if want := seeded[:strings.Index(seeded, own)+len(own)] + strings.TrimPrefix(finishButton, "          children:\n") + seeded[strings.Index(seeded, own)+len(own):]; string(after) != want {
		t.Errorf("the button is not the lines right after the page's own child:\n%s", after)
	}
	if _, err := EditList(manifest, finish(true)); err != nil {
		t.Fatal(err)
	}
	if gone, _ := os.ReadFile(appFile); string(gone) != seeded {
		t.Errorf("taking ours away did not give back the page's own children as they were:\n%s", gone)
	}
}

// What cannot be written as text is refused in words, and a refusal changes nothing: a button that says both an edge and Delete, or neither; a Table whose children
// are written as one flow list; and an edge button asked of a Table where the edge is already a Form the page drew.
func TestARowActionEditThatCannotBePlacedIsRefusedInWords(t *testing.T) {
	manifest, appFile := rowActionFixture(t)
	base, _ := os.ReadFile(appFile)
	flow := strings.Replace(string(base), tableBindingLine, tableBindingLine+"          children: [{ component: Button, label: Delete, binding: { write: delete } }]\n", 1)
	form := strings.Replace(string(base), tableBindingLine, tableBindingLine+"          children:\n            - component: Form\n              submit: Finish\n              binding: { write: transition, transition: trn_finish }\n", 1)
	for name, tc := range map[string]struct {
		app  string
		edit ListEdit
		want string
	}{
		"an edge and Delete":        {string(base), ListEdit{Dataset: "ds_open_notes", RowActions: []RowActionEdit{{Edge: "trn_finish", Delete: true, Label: "x"}}}, "one button"},
		"neither":                   {string(base), ListEdit{Dataset: "ds_open_notes", RowActions: []RowActionEdit{{Label: "x"}}}, "one button"},
		"an edge with no label":     {string(base), ListEdit{Dataset: "ds_open_notes", RowActions: []RowActionEdit{{Edge: "trn_finish"}}}, "needs the words it wears"},
		"an edge the Machine lacks": {string(base), ListEdit{Dataset: "ds_open_notes", RowActions: []RowActionEdit{{Edge: "trn_nope", Label: "Nope"}}}, "trn_nope"},
		"children as a flow list":   {flow, finish(false), "children"},
		"an edge drawn as a form":   {form, finish(true), "form"},
	} {
		if err := os.WriteFile(appFile, []byte(tc.app), 0o644); err != nil {
			t.Fatal(err)
		}
		var rej *RejectedError
		_, err := EditList(manifest, tc.edit)
		if !errors.As(err, &rej) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want a refusal that says %q", name, err, tc.want)
		}
		if now, _ := os.ReadFile(appFile); string(now) != tc.app {
			t.Errorf("%s: a refused edit changed the file", name)
		}
	}
}

// An edit of the row actions is stale when the Application file changed, as the columns and the link are: the buttons live in the page's file.
func TestARowActionEditIsStaleWhenTheApplicationFileChanged(t *testing.T) {
	manifest, appFile := rowActionFixture(t)
	v1, err := ListEditVersion(manifest, finish(false))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(appFile)
	if err := os.WriteFile(appFile, append(b, []byte("# touched\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	v2, _ := ListEditVersion(manifest, finish(false))
	if v1 == v2 {
		t.Error("the version did not move when the page's file changed")
	}
}

// Every Table of records of every sample Workspace takes a Delete button where the Machine can be changed: only the button's own lines are added (six with the key, five
// under a key that is there), none other moves, every comment is still there, the Workspace loads, and taking the button away gives back the very bytes the file had. A Table
// that already has the button changes nothing, and a Machine that cannot be changed refuses it in the loader's words; any other refusal is a regression to see.
func TestARowActionAddsOnlyItsOwnLinesToEverySampleTable(t *testing.T) {
	root := t.TempDir()
	samples := filepath.Join("..", "..", "metadata", "samples")
	shared, _ := filepath.Glob(filepath.Join("..", "..", "metadata", "*.yaml"))
	for _, p := range shared {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, filepath.Base(p)), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	dst := filepath.Join(root, "workspaces")
	err := filepath.WalkDir(samples, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(samples, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		if !strings.HasSuffix(p, ".yaml") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	manifests, _ := filepath.Glob(filepath.Join(dst, "sample-*.yaml"))
	if len(manifests) == 0 {
		t.Fatal("no sample Workspace found")
	}
	added, already, appendOnly := 0, 0, 0
	for _, manifest := range manifests {
		var doc struct {
			Applications []string `yaml:"applications"`
		}
		raw, _ := os.ReadFile(manifest)
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		own := strings.TrimSuffix(filepath.Base(manifest), ".yaml") + "/"
		for _, rel := range doc.Applications {
			if !strings.HasPrefix(rel, own) {
				continue
			}
			file := filepath.Join(filepath.Dir(manifest), rel)
			orig, _ := os.ReadFile(file)
			var n yaml.Node
			if err := yaml.Unmarshal(orig, &n); err != nil || len(n.Content) == 0 {
				continue
			}
			for _, ds := range tableDatasetsOf(n.Content[0]) {
				e := ListEdit{Dataset: ds, RowActions: []RowActionEdit{{Delete: true}}}
				changed, err := EditList(manifest, e)
				after, _ := os.ReadFile(file)
				switch {
				case err != nil && strings.Contains(err.Error(), "append-only"):
					appendOnly++
				case err != nil:
					t.Errorf("%s %s: adding Delete: %v", rel, ds, err)
				case !changed:
					already++
				default:
					added++
					ol, al := strings.Split(string(orig), "\n"), strings.Split(string(after), "\n")
					if d := len(al) - len(ol); d != 5 && d != 6 {
						t.Errorf("%s %s: %d lines became %d, want the button's five or six", rel, ds, len(ol), len(al))
					}
					if !subsequence(ol, al) {
						t.Errorf("%s %s: a line other than the button's moved or changed", rel, ds)
					}
					if commentCount(string(orig)) != commentCount(string(after)) {
						t.Errorf("%s %s: comments %d -> %d", rel, ds, commentCount(string(orig)), commentCount(string(after)))
					}
					if _, err := metadata.LoadApplication(manifest); err != nil {
						t.Errorf("%s %s: the Workspace does not load: %v", rel, ds, err)
					}
					e.RowActions[0].Remove = true
					if changed, err := EditList(manifest, e); err != nil || !changed {
						t.Errorf("%s %s: taking Delete away: changed=%v err=%v", rel, ds, changed, err)
					}
					if back, _ := os.ReadFile(file); string(back) != string(orig) {
						t.Errorf("%s %s: taking Delete away did not give back the file", rel, ds)
					}
				}
				_ = os.WriteFile(file, orig, 0o644)
			}
		}
	}
	t.Logf("added %d, already there %d, append-only %d", added, already, appendOnly)
	if added < 6 {
		t.Errorf("only %d sample Tables took the button; the gate is not looking at what it should", added)
	}
}

// Two edges are two buttons: asking for Reopen while Finish is there adds it (after Finish, the last child, and not before it), and taking Reopen away leaves Finish
// where it was. The page is told which button is which by the edge it runs, not by being a button of an edge.
func TestTwoEdgeButtonsAreToldApartByTheEdge(t *testing.T) {
	manifest, _ := rowActionFixture(t)
	if _, err := EditList(manifest, finish(false)); err != nil {
		t.Fatal(err)
	}
	if _, err := EditList(manifest, ListEdit{Dataset: "ds_open_notes", RowActions: []RowActionEdit{{Delete: true}}}); err != nil {
		t.Fatal(err)
	}
	three := ListEdit{Dataset: "ds_open_notes", RowActions: []RowActionEdit{{Edge: "trn_reopen", Label: "Reopen"}}}
	if changed, err := EditList(manifest, three); err != nil || !changed {
		t.Fatalf("adding Reopen beside Finish and Delete: changed=%v err=%v", changed, err)
	}
	got := rowActionsAfterLoad(t, manifest)
	if len(got) != 3 || got[0] != "Button transition:trn_finish" || got[1] != "Button delete:" || got[2] != "Button transition:trn_reopen" {
		t.Errorf("the children are not Finish, Delete, Reopen in that order: %v", got)
	}
	three.RowActions[0].Remove = true
	if changed, err := EditList(manifest, three); err != nil || !changed {
		t.Fatalf("taking Reopen away: changed=%v err=%v", changed, err)
	}
	if got := rowActionsAfterLoad(t, manifest); len(got) != 2 || got[0] != "Button transition:trn_finish" {
		t.Errorf("taking Reopen away moved Finish or Delete: %v", got)
	}
}
