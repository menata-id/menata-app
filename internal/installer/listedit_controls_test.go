package installer

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"menata.app/internal/metadata"
)

func controls(c ControlsEdit) ListEdit { return ListEdit{Dataset: "ds_open_notes", Controls: &c} }

var bothControls = ControlsEdit{Filter: "fld_s", FilterName: "Status", Search: []string{"fld_t"}, SearchNames: []string{"Title"}}

// controlsFixture is the Table fixture with a list that has one condition of its own and none that a screen owns.
func controlsFixture(t *testing.T) (manifest, appFile, machineFile string) {
	t.Helper()
	manifest, appFile = tableFixture(t)
	machineFile = strings.TrimSuffix(appFile, "applications/notes.yaml") + "note.yaml"
	b, err := os.ReadFile(machineFile)
	if err != nil {
		t.Fatal(err)
	}
	own := strings.Replace(string(b), "- { field: fld_t, op: contains, value: $parameters.q, optional: true }", "- { field: fld_s, op: not_equals, value: Done }", 1)
	if own == string(b) {
		t.Fatal("the fixture's list did not become one with a condition of its own")
	}
	if err := os.WriteFile(machineFile, []byte(own), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := metadata.LoadApplication(manifest); err != nil {
		t.Fatalf("the controls fixture does not load: %v", err)
	}
	return manifest, appFile, machineFile
}

const (
	controlsWhereLines = "      all:\n        - { field: fld_s, op: not_equals, value: Done }\n        - { field: fld_s, op: equals, value: $parameters.filter, optional: true }\n      any:\n        - { field: fld_t, op: contains, value: $parameters.q, optional: true }\n"
	chipsDatasetLines  = "  - id: ds_open_notes_filter\n    dimension: fld_s\n    measures:\n      - id: msr_open_notes_filter\n        aggregate: count\n        where:\n          all:\n            - { field: fld_s, op: not_equals, value: Done }\n"
	barLinesText       = "        - layout: row\n          gap: tight\n          align: center\n          children:\n            - component: FilterChips\n              label: Status\n              query: filter\n              all: All\n              binding: { dataset: ds_open_notes_filter, measure: msr_open_notes_filter, rows: dimension }\n            - component: SearchBox\n              label: Search\n              query: q\n              placeholder: Search title\n"
)

// A list is given filter chips and a search box as the assistant's own lists have them: the conditions the screen owns are added to the list's Dataset (its own condition kept as it
// was), the chips count by a Dataset of their own that holds the list's conditions, and a row of the two controls goes right before the list. The same wish again changes nothing,
// less of it changes less, and taking it all away gives back both files byte for byte.
func TestAListIsGivenFilterChipsAndASearchBoxAndTheyAreTakenAway(t *testing.T) {
	manifest, appFile, machineFile := controlsFixture(t)
	appBefore, _ := os.ReadFile(appFile)
	machineBefore, _ := os.ReadFile(machineFile)
	if changed, err := EditList(manifest, controls(bothControls)); err != nil || !changed {
		t.Fatalf("giving the controls: changed=%v err=%v", changed, err)
	}
	app, _ := os.ReadFile(appFile)
	machine, _ := os.ReadFile(machineFile)
	wantMachine := strings.Replace(string(machineBefore), "      all:\n        - { field: fld_s, op: not_equals, value: Done }\n", controlsWhereLines, 1) + chipsDatasetLines
	if string(machine) != wantMachine {
		t.Errorf("the Machine's file is not the conditions and the chips' Dataset added: %s", firstDiff(string(machine), wantMachine))
	}
	wantApp := strings.Replace(string(appBefore), "        - component: Table\n", barLinesText+"        - component: Table\n", 1)
	if string(app) != wantApp {
		t.Errorf("the screen is not the row of controls before the list: %s", firstDiff(string(app), wantApp))
	}
	if _, err := metadata.LoadApplication(manifest); err != nil {
		t.Fatalf("the Workspace does not load: %v", err)
	}
	if changed, err := EditList(manifest, controls(bothControls)); err != nil || changed {
		t.Errorf("the same wish again: changed=%v err=%v, want no change", changed, err)
	}

	searchOnly := ControlsEdit{Search: []string{"fld_t"}, SearchNames: []string{"Title"}}
	if changed, err := EditList(manifest, controls(searchOnly)); err != nil || !changed {
		t.Fatalf("keeping only the search box: changed=%v err=%v", changed, err)
	}
	machine, _ = os.ReadFile(machineFile)
	if strings.Contains(string(machine), "ds_open_notes_filter") || strings.Contains(string(machine), "$parameters.filter") {
		t.Errorf("the chips are still in the Machine's file:\n%s", machine)
	}
	if app, _ = os.ReadFile(appFile); strings.Contains(string(app), "FilterChips") || !strings.Contains(string(app), "SearchBox") {
		t.Errorf("the screen is not left with the search box alone:\n%s", app)
	}

	if changed, err := EditList(manifest, controls(ControlsEdit{})); err != nil || !changed {
		t.Fatalf("taking them away: changed=%v err=%v", changed, err)
	}
	if a, _ := os.ReadFile(appFile); string(a) != string(appBefore) {
		t.Errorf("the screen is not what it was: %s", firstDiff(string(a), string(appBefore)))
	}
	if m, _ := os.ReadFile(machineFile); string(m) != string(machineBefore) {
		t.Errorf("the Machine's file is not what it was: %s", firstDiff(string(m), string(machineBefore)))
	}
	if changed, err := EditList(manifest, controls(ControlsEdit{})); err != nil || changed {
		t.Errorf("taking away what is not there: changed=%v err=%v", changed, err)
	}
}

func refusedIn(t *testing.T, name string, manifest string, e ListEdit, say string, files ...string) {
	t.Helper()
	before := map[string]string{}
	for _, f := range files {
		b, _ := os.ReadFile(f)
		before[f] = string(b)
	}
	var rej *RejectedError
	if _, err := EditList(manifest, e); !errors.As(err, &rej) || !strings.Contains(err.Error(), say) {
		t.Errorf("%s: %v, want a refusal in words naming %q", name, err, say)
	}
	for f, was := range before {
		if now, _ := os.ReadFile(f); string(now) != was {
			t.Errorf("%s: a refused edit changed %s", name, filepath.Base(f))
		}
	}
}

// What cannot be had is refused in words and writes nothing: a list that already has a search of its own (the fixture's, written in all:), a search beside the list's own any-of, a
// screen that has chips of its own over the same request, a list about the viewer (the chips count everyone), what asks for more than a search box looks in, and a change that is not
// alone.
func TestControlsAreRefusedInWordsWhereTheyWouldFightOrWiden(t *testing.T) {
	manifest, appFile, machineFile := controlsFixture(t)
	files := []string{appFile, machineFile}
	machine, _ := os.ReadFile(machineFile)
	app, _ := os.ReadFile(appFile)

	// the list's own search, as the Table fixture writes it
	if err := os.WriteFile(machineFile, []byte(strings.Replace(string(machine), "- { field: fld_s, op: not_equals, value: Done }", "- { field: fld_t, op: contains, value: $parameters.q, optional: true }", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	refusedIn(t, "a search of its own", manifest, controls(bothControls), "of its own", files...)

	// the list's own any-of
	anyOf := strings.Replace(string(machine), "      all:\n        - { field: fld_s, op: not_equals, value: Done }\n", "      any:\n        - { field: fld_s, op: equals, value: Open }\n        - { field: fld_s, op: equals, value: Done }\n", 1)
	if err := os.WriteFile(machineFile, []byte(anyOf), 0o644); err != nil {
		t.Fatal(err)
	}
	refusedIn(t, "a search beside an any-of", manifest, controls(bothControls), "any-of condition of its own", files...)
	if changed, err := EditList(manifest, controls(ControlsEdit{Filter: "fld_s", FilterName: "Status"})); err != nil || !changed {
		t.Errorf("chips beside an any-of do not widen anything: changed=%v err=%v", changed, err)
	}
	if err := os.WriteFile(machineFile, machine, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(appFile, app, 0o644); err != nil {
		t.Fatal(err)
	}

	// chips of the screen's own
	own := strings.Replace(string(app), "        - component: Table\n", "        - component: FilterChips\n          label: Mine\n          query: filter\n          all: All\n          options: \"a=A\"\n        - component: Table\n", 1)
	if err := os.WriteFile(appFile, []byte(own), 0o644); err != nil {
		t.Fatal(err)
	}
	refusedIn(t, "chips of the screen's own", manifest, controls(bothControls), "fight", files...)
	if err := os.WriteFile(appFile, app, 0o644); err != nil {
		t.Fatal(err)
	}

	// a value the record's page gives, which an aggregate cannot take
	page := strings.Replace(string(machine), "- { field: fld_s, op: not_equals, value: Done }", "- { field: fld_t, op: equals, value: $parameters.contract }", 1)
	if err := os.WriteFile(machineFile, []byte(page), 0o644); err != nil {
		t.Fatal(err)
	}
	refusedIn(t, "a value from the page", manifest, controls(ControlsEdit{Filter: "fld_s", FilterName: "Status"}), "$parameters", files...)
	if err := os.WriteFile(machineFile, machine, 0o644); err != nil {
		t.Fatal(err)
	}

	// who is looking
	viewer := strings.Replace(string(machine), "- { field: fld_s, op: not_equals, value: Done }", "- { field: fld_t, op: equals, value: $current_user }", 1)
	if err := os.WriteFile(machineFile, []byte(viewer), 0o644); err != nil {
		t.Fatal(err)
	}
	refusedIn(t, "a list about the viewer", manifest, controls(ControlsEdit{Filter: "fld_s", FilterName: "Status"}), "who is looking", files...)
	if err := os.WriteFile(machineFile, machine, 0o644); err != nil {
		t.Fatal(err)
	}

	for name, c := range map[string]struct {
		e   ListEdit
		say string
	}{
		"five search fields": {controls(ControlsEdit{Search: []string{"fld_a", "fld_b", "fld_c", "fld_d", "fld_e"}, SearchNames: []string{"a", "b", "c", "d", "e"}}), "at most"},
		"names that differ":  {controls(ControlsEdit{Search: []string{"fld_t"}}), "at most"},
		"chips unnamed":      {controls(ControlsEdit{Filter: "fld_s"}), "words that name"},
		"a field twice":      {controls(ControlsEdit{Search: []string{"fld_t", "fld_t"}, SearchNames: []string{"a", "b"}}), "twice"},
		"not alone":          {ListEdit{Dataset: "ds_open_notes", Limit: new(int), Controls: &ControlsEdit{}}, "alone"},
	} {
		refusedIn(t, name, manifest, c.e, c.say, files...)
	}
}

// Another Field for the chips makes the Dataset they count by again, and the screen's row follows; the list's own conditions stay as they were through all of it.
func TestChipsFollowAnotherFieldAndTheListsOwnConditionsStay(t *testing.T) {
	manifest, appFile, machineFile := controlsFixture(t)
	if _, err := EditList(manifest, controls(bothControls)); err != nil {
		t.Fatal(err)
	}
	if changed, err := EditList(manifest, controls(ControlsEdit{Filter: "fld_due", FilterName: "Due", Search: bothControls.Search, SearchNames: bothControls.SearchNames})); err != nil || !changed {
		t.Fatalf("other Field: changed=%v err=%v", changed, err)
	}
	machine, _ := os.ReadFile(machineFile)
	app, _ := os.ReadFile(appFile)
	for _, want := range []string{"dimension: fld_due", "{ field: fld_due, op: equals, value: $parameters.filter, optional: true }", "{ field: fld_s, op: not_equals, value: Done }"} {
		if !strings.Contains(string(machine), want) {
			t.Errorf("the Machine's file lacks %q:\n%s", want, machine)
		}
	}
	if strings.Contains(string(machine), "dimension: fld_s") || strings.Contains(string(machine), "{ field: fld_s, op: equals, value: $parameters.filter") {
		t.Errorf("the old chips are still in the Machine's file:\n%s", machine)
	}
	if !strings.Contains(string(app), "label: Due") || strings.Contains(string(app), "label: Status") || strings.Count(string(app), "FilterChips") != 1 {
		t.Errorf("the screen's row does not follow the Field:\n%s", app)
	}
}

// A list drawn as cards has its controls before the Collection as a Table has them before the Table.
func TestCardsHaveTheirControlsBeforeThem(t *testing.T) {
	manifest, appFile, machineFile := cardsFixture(t)
	mb, _ := os.ReadFile(machineFile)
	if err := os.WriteFile(machineFile, []byte(strings.Replace(string(mb), "- { field: fld_t, op: contains, value: $parameters.q, optional: true }", "- { field: fld_s, op: not_equals, value: Done }", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if changed, err := EditList(manifest, controls(ControlsEdit{Search: []string{"fld_t"}, SearchNames: []string{"Title"}})); err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	app, _ := os.ReadFile(appFile)
	at, coll := strings.Index(string(app), "SearchBox"), strings.Index(string(app), "component: Collection")
	if at < 0 || coll < 0 || at > coll {
		t.Errorf("the search box is not before the cards:\n%s", app)
	}
}

// The version of a controls edit moves when the screen's file changes, and a hand-written comment in the row is not rewritten over.
func TestControlsAreStaleWhenTheScreenChangesAndKeepACommentedRow(t *testing.T) {
	manifest, appFile, _ := controlsFixture(t)
	e := controls(bothControls)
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
	if err := os.WriteFile(appFile, b, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := EditList(manifest, e); err != nil {
		t.Fatal(err)
	}
	done, _ := os.ReadFile(appFile)
	commented := strings.Replace(string(done), "              query: filter\n", "              query: filter # the chips\n", 1)
	if err := os.WriteFile(appFile, []byte(commented), 0o644); err != nil {
		t.Fatal(err)
	}
	refusedIn(t, "a comment inside the row", manifest, controls(ControlsEdit{Search: bothControls.Search, SearchNames: bothControls.SearchNames}), "comment", appFile)
}

// own is the comparisons a Dataset or a measure holds that nothing optional marks, as text.
func ownComparisons(n *yaml.Node) []string {
	if n == nil {
		return nil
	}
	var out []string
	var walk func(*yaml.Node)
	walk = func(x *yaml.Node) {
		if x.Kind == yaml.MappingNode {
			_, f := yamlGet(x, "field")
			_, op := yamlGet(x, "op")
			_, opt := yamlGet(x, "optional")
			_, ifp := yamlGet(x, "if_param")
			if f != nil && op != nil && opt == nil && ifp == nil {
				_, v := yamlGet(x, "value")
				val := ""
				if v != nil {
					val = v.Value
				}
				out = append(out, f.Value+"|"+op.Value+"|"+val)
				return
			}
		}
		for _, c := range x.Content {
			walk(c)
		}
	}
	walk(n)
	slices.Sort(out)
	return out
}

// Every Table of every sample Workspace is either given its controls and has them taken away again byte for byte, or refused in words (a screen that has its own, a list about the
// viewer, a form this edit cannot copy). What is made is looked into, not only loaded: the list keeps every condition it had, and the chips count under exactly those.
func TestControlsCanBeMadeAndUndoneForEverySampleList(t *testing.T) {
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
	if err := filepath.WalkDir(samples, func(p string, d fs.DirEntry, err error) error {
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
	}); err != nil {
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
		for _, rel := range doc.Applications {
			if !strings.HasPrefix(rel, own) {
				continue
			}
			orig, _ := os.ReadFile(filepath.Join(filepath.Dir(manifest), rel))
			var n yaml.Node
			if err := yaml.Unmarshal(orig, &n); err != nil || len(n.Content) == 0 {
				continue
			}
			for _, ds := range tableDatasetsOf(n.Content[0]) {
				path, _, err := datasetFile(manifest, ds)
				if err != nil {
					continue
				}
				mb, _ := os.ReadFile(path)
				var m yaml.Node
				if yaml.Unmarshal(mb, &m) != nil || len(m.Content) == 0 {
					continue
				}
				c := ControlsEdit{}
				_, fields := yamlGet(m.Content[0], "fields")
				if fields != nil {
					for _, f := range fields.Content {
						_, id := yamlGet(f, "id")
						_, typ := yamlGet(f, "type")
						_, name := yamlGet(f, "name")
						if id == nil || typ == nil || name == nil {
							continue
						}
						if typ.Value == "status" && c.Filter == "" {
							c.Filter, c.FilterName = id.Value, name.Value
						}
						if typ.Value == "text" && len(c.Search) < 2 {
							c.Search, c.SearchNames = append(c.Search, id.Value), append(c.SearchNames, name.Value)
						}
					}
				}
				if c.Filter == "" && len(c.Search) == 0 {
					continue
				}
				e := ListEdit{Dataset: ds, Controls: &c}
				snap := snapshot()
				_, err = EditList(manifest, e)
				switch {
				case err != nil && (strings.Contains(err.Error(), "of its own") || strings.Contains(err.Error(), "fight") || strings.Contains(err.Error(), "who is looking") || strings.Contains(err.Error(), "$parameters") || strings.Contains(err.Error(), "block list") || strings.Contains(err.Error(), "widen") || strings.Contains(err.Error(), "bare condition") || strings.Contains(err.Error(), "form this edit cannot copy") || strings.Contains(err.Error(), "not clear") || strings.Contains(err.Error(), "comment") || strings.Contains(err.Error(), "flow") || strings.Contains(err.Error(), "laid out")):
					refused++
				case err != nil:
					t.Errorf("%s %s: giving the controls: %v", rel, ds, err)
				default:
					made++
					if _, err := metadata.LoadApplication(manifest); err != nil {
						t.Errorf("%s %s: the Workspace does not load: %v", rel, ds, err)
					}
					var after yaml.Node
					b, _ := os.ReadFile(path)
					_ = yaml.Unmarshal(b, &after)
					list, chips := findDataset(&after, ds), findDataset(&after, ChipsDatasetID(ds))
					var before yaml.Node
					_ = yaml.Unmarshal(mb, &before)
					if was, now := ownComparisons(findDataset(&before, ds)), ownComparisons(list); !slices.Equal(was, now) {
						t.Errorf("%s %s: the list's own conditions changed: %v became %v", rel, ds, was, now)
					}
					if c.Filter != "" {
						if chips == nil {
							t.Errorf("%s %s: there is no Dataset for the chips", rel, ds)
						} else if _, ms := yamlGet(chips, "measures"); ms == nil || len(ms.Content) != 1 {
							t.Errorf("%s %s: the chips' Dataset has no single measure", rel, ds)
						} else if _, w := yamlGet(ms.Content[0], "where"); !slices.Equal(ownComparisons(w), ownComparisons(list)) {
							t.Errorf("%s %s: the chips count under %v, not the list's %v", rel, ds, ownComparisons(w), ownComparisons(list))
						}
					}
					if _, err := EditList(manifest, ListEdit{Dataset: ds, Controls: &ControlsEdit{}}); err != nil {
						t.Errorf("%s %s: taking the controls away: %v", rel, ds, err)
					}
					for r, was := range snap {
						if now := snapshot()[r]; now != was {
							t.Errorf("%s %s: %s is not what it was after taking the controls away", rel, ds, r)
						}
					}
				}
				for r, was := range snap {
					_ = os.WriteFile(filepath.Join(filepath.Dir(manifest), r), []byte(was), 0o644)
				}
			}
		}
	}
	t.Logf("made and undone %d, refused in words %d", made, refused)
	if made < 2 {
		t.Errorf("only %d sample lists could have controls; the gate is not looking at what it should", made)
	}
}

// The chips are on the list's own screen, so what that screen gives the list is theirs too: a scope the list takes if it is sent (a view group's) counts as the list counts. The two parameters the controls themselves write are not copied, or the chips would count only the records of the chip chosen.
func TestChipsCountAsTheListCountsUnderTheScreensRequest(t *testing.T) {
	manifest, _, machineFile := controlsFixture(t)
	b, _ := os.ReadFile(machineFile)
	scoped := strings.Replace(string(b), "        - { field: fld_s, op: not_equals, value: Done }\n", "        - { field: fld_s, op: not_equals, value: Done }\n        - { field: fld_due, op: equals, value: $parameters.proj, optional: true }\n", 1)
	if scoped == string(b) {
		t.Fatal("the fixture was not scoped")
	}
	if err := os.WriteFile(machineFile, []byte(scoped), 0o644); err != nil {
		t.Fatal(err)
	}
	if changed, err := EditList(manifest, controls(bothControls)); err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	after, _ := os.ReadFile(machineFile)
	chips := string(after)[strings.Index(string(after), "- id: ds_open_notes_filter"):]
	for _, want := range []string{"{ field: fld_s, op: not_equals, value: Done }", "{ field: fld_due, op: equals, value: $parameters.proj, optional: true }"} {
		if !strings.Contains(chips, want) {
			t.Errorf("the chips do not count under %q:\n%s", want, chips)
		}
	}
	if strings.Contains(chips, "$parameters.filter") || strings.Contains(chips, "$parameters.q") {
		t.Errorf("the chips count under the very controls they belong to:\n%s", chips)
	}
}
