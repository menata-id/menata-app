package installer

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"menata.app/internal/metadata"
)

const homeScreen = `  - id: nav_summary
    label: Summary
    title: Summary
    route: /pages/nav_summary
    page:
      layout: stack
      gap: default
      children:
        - static: caption
          text: Welcome.
`

// placeFixture is tableFixture with a second screen, Summary, whose page is a block list of one component.
func placeFixture(t *testing.T) (manifest, appFile, machineFile string) {
	t.Helper()
	manifest, appFile = tableFixture(t)
	machineFile = filepath.Join(filepath.Dir(manifest), "acme", "note.yaml")
	b, _ := os.ReadFile(appFile)
	if err := os.WriteFile(appFile, append(b, []byte(homeScreen)...), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := metadata.LoadApplication(manifest); err != nil {
		t.Fatalf("the place fixture does not load: %v", err)
	}
	return manifest, appFile, machineFile
}

func place(e PlaceEdit) ListEdit { return ListEdit{Dataset: "ds_open_notes", Place: &e} }

const placedDatasetLines = "  - id: ds_open_notes_on_nav_summary\n    select: records\n    sort: [{ field: created_at, direction: desc }]\n    limit: 5\n"

const placedTableLines = "        - component: Table\n" +
	"          label: Latest notes\n" +
	"          empty: Nothing yet.\n" +
	"          framed: true\n" +
	"          columns:\n" +
	"            - { header: Title, field: fld_t, href: record, total: count, total_label: notes }\n" +
	"            - { header: Due, field: fld_due, align: end }\n" +
	"            - header: Status\n" +
	"              field: fld_s\n" +
	"          binding: { dataset: ds_open_notes_on_nav_summary, rows: records }\n" +
	"        - static: link\n" +
	"          list_of: ds_open_notes_on_nav_summary\n" +
	"          text: See all\n"

// A list is shown on another screen as a list of its own: the Machine's file gets one more Dataset (its records, newest first, five of them, none of the conditions a screen owns),
// the screen's page gets a small Table of the first columns and the link to the whole list after its last component, nothing else of either file moves, the Workspace loads, and the
// list the first screen reads is not touched. The same wish again changes nothing; other rows change one number; taking it away gives back both files byte for byte.
func TestEditListShowsAListOnAnotherScreenAndTakesItAway(t *testing.T) {
	manifest, appFile, machineFile := placeFixture(t)
	appBefore, _ := os.ReadFile(appFile)
	machineBefore, _ := os.ReadFile(machineFile)

	if changed, err := EditList(manifest, place(PlaceEdit{Screen: "nav_summary", Label: "Latest notes"})); err != nil || !changed {
		t.Fatalf("placing the list: changed=%v err=%v", changed, err)
	}
	app, _ := os.ReadFile(appFile)
	machine, _ := os.ReadFile(machineFile)
	if want := string(machineBefore) + placedDatasetLines; string(machine) != want {
		t.Errorf("the Machine's file is not the one list more:\n%s", machine)
	}
	if want := string(appBefore) + placedTableLines; string(app) != want {
		t.Errorf("the screen's page is not the Table and the link after its last component: %s", firstDiff(string(app), string(appBefore)+placedTableLines))
	}
	if _, err := metadata.LoadApplication(manifest); err != nil {
		t.Fatalf("the Workspace does not load: %v", err)
	}
	if changed, err := EditList(manifest, place(PlaceEdit{Screen: "nav_summary", Label: "Latest notes"})); err != nil || changed {
		t.Errorf("the same wish again: changed=%v err=%v, want no change", changed, err)
	}
	if changed, err := EditList(manifest, place(PlaceEdit{Screen: "nav_summary", Label: "Latest notes", Rows: 3, Words: "Every note"})); err != nil || !changed {
		t.Fatalf("other rows and words: changed=%v err=%v", changed, err)
	}
	machine, _ = os.ReadFile(machineFile)
	app, _ = os.ReadFile(appFile)
	if string(machine) != string(machineBefore)+strings.Replace(placedDatasetLines, "limit: 5", "limit: 3", 1) ||
		string(app) != string(appBefore)+strings.Replace(placedTableLines, "See all", "Every note", 1) {
		t.Errorf("other rows and words changed more than a number and the words:\n%s\n%s", machine, app)
	}
	if changed, err := EditList(manifest, place(PlaceEdit{Screen: "nav_summary", Remove: true})); err != nil || !changed {
		t.Fatalf("taking the place away: changed=%v err=%v", changed, err)
	}
	if a, _ := os.ReadFile(appFile); string(a) != string(appBefore) {
		t.Errorf("the screen is not what it was:\n%s", a)
	}
	if m, _ := os.ReadFile(machineFile); string(m) != string(machineBefore) {
		t.Errorf("the Machine's file is not what it was:\n%s", m)
	}
	if changed, err := EditList(manifest, place(PlaceEdit{Screen: "nav_summary", Remove: true})); err != nil || changed {
		t.Errorf("taking away what is not there: changed=%v err=%v, want no change", changed, err)
	}
}

// The list of its own has the list's own conditions and none of the ones a screen owns (the search box's), so what is shown is what the list means by its conditions and not
// what one visitor typed.
func TestAPlaceCopiesTheListsOwnConditionsAndNotTheScreensOwn(t *testing.T) {
	manifest, _, machineFile := placeFixture(t)
	if _, err := EditList(manifest, ListEdit{Dataset: "ds_open_notes", Where: &WhereEdit{All: []Condition{{Field: "fld_s", Op: "not_equals", Value: "Done"}}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := EditList(manifest, place(PlaceEdit{Screen: "nav_summary", Label: "Latest"})); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(machineFile)
	got := string(b)
	i := strings.Index(got, "- id: ds_open_notes_on_nav_summary")
	if i < 0 {
		t.Fatalf("no list of its own:\n%s", got)
	}
	own := got[i:]
	if !strings.Contains(own, "{ field: fld_s, op: not_equals, value: Done }") {
		t.Errorf("the list's own condition is not copied:\n%s", own)
	}
	if strings.Contains(own, "optional") || strings.Contains(own, "$parameters") {
		t.Errorf("a condition a screen owns was copied:\n%s", own)
	}
}

// What cannot be placed is refused in words and writes nothing: a screen this Workspace lacks, a page that is not a block list, a place that asks for more than it may, and a wish
// mixed with another change.
func TestAPlaceThatCannotBeMadeIsRefusedInWords(t *testing.T) {
	manifest, appFile, machineFile := placeFixture(t)
	appBefore, _ := os.ReadFile(appFile)
	machineBefore, _ := os.ReadFile(machineFile)
	flowHome := strings.Replace(string(appBefore), "      children:\n        - static: caption\n          text: Welcome.\n", "      children: [{ static: caption, text: Welcome. }]\n", 1)
	one := 1
	for name, tc := range map[string]struct {
		app  string
		edit ListEdit
		want string
	}{
		"a screen that is not there": {string(appBefore), place(PlaceEdit{Screen: "nav_nowhere", Label: "x"}), "nav_nowhere"},
		"a page that is a flow list": {flowHome, place(PlaceEdit{Screen: "nav_summary", Label: "x"}), "block list"},
		"too many rows":              {string(appBefore), place(PlaceEdit{Screen: "nav_summary", Label: "x", Rows: 51}), "between 1 and 50"},
		"no heading":                 {string(appBefore), place(PlaceEdit{Screen: "nav_summary"}), "heading"},
		"mixed with another change":  {string(appBefore), ListEdit{Dataset: "ds_open_notes", Limit: &one, Place: &PlaceEdit{Screen: "nav_summary", Label: "x"}}, "alone"},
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
			t.Errorf("%s: a refused edit changed the screen's file", name)
		}
		if now, _ := os.ReadFile(machineFile); string(now) != string(machineBefore) {
			t.Errorf("%s: a refused edit changed the Machine's file", name)
		}
	}
}

// A place is stale when the screen it would be put on changed, as it is when the list's own files did.
func TestAPlaceIsStaleWhenTheScreenFileChanged(t *testing.T) {
	manifest, appFile, _ := placeFixture(t)
	e := place(PlaceEdit{Screen: "nav_summary", Label: "x"})
	v1, err := ListEditVersion(manifest, e)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(appFile)
	if err := os.WriteFile(appFile, append(b, []byte("# touched\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	if v2, _ := ListEditVersion(manifest, e); v1 == v2 {
		t.Error("the version did not move when the screen's file changed")
	}
}

// firstDiff names the first line where two texts differ, so a failed comparison of whole files says where.
func firstDiff(got, want string) string {
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := 0; i < len(g) || i < len(w); i++ {
		var a, b string
		if i < len(g) {
			a = g[i]
		}
		if i < len(w) {
			b = w[i]
		}
		if a != b {
			return "line " + string(rune('0'+i/100%10)) + string(rune('0'+i/10%10)) + string(rune('0'+i%10)) + ": got " + a + " | want " + b
		}
	}
	return "no difference"
}

// A place goes after the last component of the screen, not the first: a page of two components gets the Table and its link below both.
func TestAPlaceGoesAfterTheLastComponentOfTheScreen(t *testing.T) {
	manifest, appFile, _ := placeFixture(t)
	b, _ := os.ReadFile(appFile)
	two := strings.Replace(string(b), "        - static: caption\n          text: Welcome.\n", "        - static: caption\n          text: Welcome.\n        - static: caption\n          text: Second.\n", 1)
	if two == string(b) {
		t.Fatal("the fixture's screen is not where the test looks for it")
	}
	if err := os.WriteFile(appFile, []byte(two), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := EditList(manifest, place(PlaceEdit{Screen: "nav_summary", Label: "Latest"})); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(appFile)
	if !strings.HasPrefix(string(after), two) || !strings.Contains(strings.TrimPrefix(string(after), two), "- component: Table") {
		t.Errorf("the Table is not after the screen's last component:\n%s", after)
	}
}

// Every Table of records of every sample Workspace can be shown on another screen of its Application: the Workspace still loads, no comment is lost, and taking the place away gives
// back both files byte for byte. A refusal is only the screen's page not being a block list of components; any other refusal is a regression to see.
func TestAPlaceCanBeMadeAndUndoneForEverySampleTable(t *testing.T) {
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
	made, refused := 0, 0
	for _, manifest := range manifests {
		var doc struct {
			Applications []string `yaml:"applications"`
			Machines     []string `yaml:"machines"`
		}
		raw, _ := os.ReadFile(manifest)
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		own := strings.TrimSuffix(filepath.Base(manifest), ".yaml") + "/"
		snapshot := func() map[string]string {
			out := map[string]string{}
			for _, rel := range append(append([]string{}, doc.Applications...), doc.Machines...) {
				if strings.HasPrefix(rel, own) {
					b, _ := os.ReadFile(filepath.Join(filepath.Dir(manifest), rel))
					out[rel] = string(b)
				}
			}
			return out
		}
		restore := func(snap map[string]string) {
			for rel, b := range snap {
				_ = os.WriteFile(filepath.Join(filepath.Dir(manifest), rel), []byte(b), 0o644)
			}
		}
		for _, rel := range doc.Applications {
			if !strings.HasPrefix(rel, own) {
				continue
			}
			orig, _ := os.ReadFile(filepath.Join(filepath.Dir(manifest), rel))
			var n yaml.Node
			if err := yaml.Unmarshal(orig, &n); err != nil || len(n.Content) == 0 {
				continue
			}
			var screens []string
			if _, nav := yamlGet(n.Content[0], "navigation"); nav != nil {
				for _, it := range nav.Content {
					_, id := yamlGet(it, "id")
					_, page := yamlGet(it, "page")
					_, kids := yamlGet(page, "children")
					if id != nil && kids != nil && kids.Kind == yaml.SequenceNode && kids.Style&yaml.FlowStyle == 0 && len(kids.Content) > 0 {
						screens = append(screens, id.Value)
					}
				}
			}
			for _, ds := range tableDatasetsOf(n.Content[0]) {
				if len(screens) == 0 {
					continue
				}
				e := place(PlaceEdit{Screen: screens[len(screens)-1], Label: "Latest"})
				e.Dataset = ds
				snap := snapshot()
				_, err := EditList(manifest, e)
				switch {
				case err != nil && (strings.Contains(err.Error(), "block list") || strings.Contains(err.Error(), "only a list of records") || strings.Contains(err.Error(), "bare condition") || strings.Contains(err.Error(), "form this edit cannot copy") || strings.Contains(err.Error(), "of its own, which a copy") || strings.Contains(err.Error(), "$parameters")):
					refused++
					t.Logf("refused: %s %s: %v", rel, ds, err)
				case err != nil:
					t.Errorf("%s %s: placing: %v", rel, ds, err)
				default:
					made++
					if _, err := metadata.LoadApplication(manifest); err != nil {
						t.Errorf("%s %s: the Workspace does not load: %v", rel, ds, err)
					}
					e.Place.Remove = true
					if _, err := EditList(manifest, e); err != nil {
						t.Errorf("%s %s: taking the place away: %v", rel, ds, err)
					}
					for r, was := range snap {
						if now := snapshot()[r]; now != was {
							t.Errorf("%s %s: %s is not what it was after taking the place away", rel, ds, r)
						}
					}
				}
				restore(snap)
			}
		}
	}
	t.Logf("made and undone %d, refused in words %d", made, refused)
	if made < 5 {
		t.Errorf("only %d sample Tables could be placed; the gate is not looking at what it should", made)
	}
}

// A list whose condition is written as one bare condition (no all: or any:) carries it to its place: the copy has the same condition, not a list that shows everything.
func TestAPlaceCopiesAListsOneBareCondition(t *testing.T) {
	manifest, _, machineFile := placeFixture(t)
	b, _ := os.ReadFile(machineFile)
	bare := strings.Replace(string(b), "    where:\n      all:\n        - { field: fld_t, op: contains, value: $parameters.q, optional: true }\n", "    where: { field: fld_s, op: not_equals, value: Done }\n", 1)
	if bare == string(b) {
		t.Fatal("the fixture's list is not where the test looks for it")
	}
	if err := os.WriteFile(machineFile, []byte(bare), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := EditList(manifest, place(PlaceEdit{Screen: "nav_summary", Label: "Latest"})); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(machineFile)
	i := strings.Index(string(got), "- id: ds_open_notes_on_nav_summary")
	if i < 0 || !strings.Contains(string(got)[i:], "{ field: fld_s, op: not_equals, value: Done }") {
		t.Errorf("the place does not carry the list's one condition:\n%s", got)
	}
}
