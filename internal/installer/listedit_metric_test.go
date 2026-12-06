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

func figure(e MetricEdit) ListEdit { return ListEdit{Dataset: "ds_open_notes", Metric: &e} }

const figureDatasetLines = "  - id: ds_open_notes_figure_on_nav_summary\n    measures:\n      - id: msr_open_notes_figure_on_nav_summary\n        aggregate: count\n"

const figureMetricLines = "        - component: Metric\n" +
	"          label: Open notes\n" +
	"          binding: { dataset: ds_open_notes_figure_on_nav_summary, measure: msr_open_notes_figure_on_nav_summary, rows: total }\n"

// A figure of a list is shown on another screen as a Dataset of its own (one measure counting the Machine's records, the list's own conditions) and a Metric after the screen's last
// component, and nothing else of either file moves. The same wish again changes nothing, other words change the one line, and taking it away gives back both files byte for byte.
func TestEditListShowsAFigureOfAListOnAnotherScreenAndTakesItAway(t *testing.T) {
	manifest, appFile, machineFile := placeFixture(t)
	appBefore, _ := os.ReadFile(appFile)
	machineBefore, _ := os.ReadFile(machineFile)
	if changed, err := EditList(manifest, figure(MetricEdit{Screen: "nav_summary", Label: "Open notes"})); err != nil || !changed {
		t.Fatalf("making the figure: changed=%v err=%v", changed, err)
	}
	app, _ := os.ReadFile(appFile)
	machine, _ := os.ReadFile(machineFile)
	if want := string(machineBefore) + figureDatasetLines; string(machine) != want {
		t.Errorf("the Machine's file is not the one Dataset more: %s", firstDiff(string(machine), want))
	}
	if want := string(appBefore) + figureMetricLines; string(app) != want {
		t.Errorf("the screen is not the Metric after its last component: %s", firstDiff(string(app), want))
	}
	if _, err := metadata.LoadApplication(manifest); err != nil {
		t.Fatalf("the Workspace does not load: %v", err)
	}
	if changed, err := EditList(manifest, figure(MetricEdit{Screen: "nav_summary", Label: "Open notes"})); err != nil || changed {
		t.Errorf("the same wish again: changed=%v err=%v, want no change", changed, err)
	}
	if changed, err := EditList(manifest, figure(MetricEdit{Screen: "nav_summary", Label: "Notes still open"})); err != nil || !changed {
		t.Fatalf("other words: changed=%v err=%v", changed, err)
	}
	if a, _ := os.ReadFile(appFile); string(a) != string(appBefore)+strings.Replace(figureMetricLines, "Open notes", "Notes still open", 1) {
		t.Errorf("other words changed more than the one line:\n%s", a)
	}
	if changed, err := EditList(manifest, figure(MetricEdit{Screen: "nav_summary", Remove: true})); err != nil || !changed {
		t.Fatalf("taking the figure away: changed=%v err=%v", changed, err)
	}
	if a, _ := os.ReadFile(appFile); string(a) != string(appBefore) {
		t.Errorf("the screen is not what it was: %s", firstDiff(string(a), string(appBefore)))
	}
	if m, _ := os.ReadFile(machineFile); string(m) != string(machineBefore) {
		t.Errorf("the Machine's file is not what it was: %s", firstDiff(string(m), string(machineBefore)))
	}
	if changed, err := EditList(manifest, figure(MetricEdit{Screen: "nav_summary", Remove: true})); err != nil || changed {
		t.Errorf("taking away what is not there: changed=%v err=%v", changed, err)
	}
}

// The figure adds a Field up when asked, holds the list's own conditions (and none a screen owns), and says so in the measure; changing a count into a sum is taking it away and making
// it again, so it is refused.
func TestAFigureCanAddAFieldUpAndHoldsTheListsOwnConditions(t *testing.T) {
	manifest, _, machineFile := placeFixture(t)
	b, _ := os.ReadFile(machineFile)
	withNumber := strings.Replace(string(b), "  - { id: fld_due, name: Due, type: date }\n", "  - { id: fld_due, name: Due, type: date }\n  - { id: fld_amt, name: Amount, type: number }\n", 1)
	if err := os.WriteFile(machineFile, []byte(withNumber), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := EditList(manifest, ListEdit{Dataset: "ds_open_notes", Where: &WhereEdit{All: []Condition{{Field: "fld_s", Op: "not_equals", Value: "Done"}}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := EditList(manifest, figure(MetricEdit{Screen: "nav_summary", Label: "Open amount", Sum: "fld_amt"})); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(machineFile)
	i := strings.Index(string(got), "- id: ds_open_notes_figure_on_nav_summary")
	if i < 0 {
		t.Fatalf("no Dataset of its own:\n%s", got)
	}
	own := string(got)[i:]
	for _, want := range []string{"aggregate: sum", "field: fld_amt", "{ field: fld_s, op: not_equals, value: Done }"} {
		if !strings.Contains(own, want) {
			t.Errorf("the figure's Dataset lacks %q:\n%s", want, own)
		}
	}
	if strings.Contains(own, "optional") || strings.Contains(own, "$parameters") {
		t.Errorf("a condition a screen owns was copied:\n%s", own)
	}
	var rej *RejectedError
	if _, err := EditList(manifest, figure(MetricEdit{Screen: "nav_summary", Label: "Open amount"})); !errors.As(err, &rej) || !strings.Contains(err.Error(), "make it again") {
		t.Errorf("a sum asked for as a count: %v, want a refusal that says to make it again", err)
	}
}

// What cannot be a figure is refused in words and writes nothing: a screen this Workspace lacks, no words, a condition about who is looking (a number has no viewer), and a wish
// mixed with another change.
func TestAFigureThatCannotBeMadeIsRefusedInWords(t *testing.T) {
	manifest, appFile, machineFile := placeFixture(t)
	appBefore, _ := os.ReadFile(appFile)
	machineBefore, _ := os.ReadFile(machineFile)
	viewer := strings.Replace(string(machineBefore), "    where:\n      all:\n        - { field: fld_t, op: contains, value: $parameters.q, optional: true }\n", "    where: { field: fld_t, op: equals, value: $current_user }\n", 1)
	one := 1
	for name, tc := range map[string]struct {
		machine string
		edit    ListEdit
		want    string
	}{
		"a screen that is not there":   {string(machineBefore), figure(MetricEdit{Screen: "nav_nowhere", Label: "x"}), "nav_nowhere"},
		"no words":                     {string(machineBefore), figure(MetricEdit{Screen: "nav_summary"}), "words it is called by"},
		"a condition about the viewer": {viewer, figure(MetricEdit{Screen: "nav_summary", Label: "x"}), "who is looking"},
		"mixed with another change":    {string(machineBefore), ListEdit{Dataset: "ds_open_notes", Limit: &one, Metric: &MetricEdit{Screen: "nav_summary", Label: "x"}}, "alone"},
	} {
		if err := os.WriteFile(machineFile, []byte(tc.machine), 0o644); err != nil {
			t.Fatal(err)
		}
		var rej *RejectedError
		_, err := EditList(manifest, tc.edit)
		if !errors.As(err, &rej) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want a refusal that says %q", name, err, tc.want)
		}
		if now, _ := os.ReadFile(machineFile); string(now) != tc.machine {
			t.Errorf("%s: a refused edit changed the Machine's file", name)
		}
		if now, _ := os.ReadFile(appFile); string(now) != string(appBefore) {
			t.Errorf("%s: a refused edit changed the screen's file", name)
		}
	}
}

func TestAFigureIsStaleWhenTheScreenFileChanged(t *testing.T) {
	manifest, appFile, _ := placeFixture(t)
	e := figure(MetricEdit{Screen: "nav_summary", Label: "x"})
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

// Every Table of records of every sample Workspace can have a figure shown on another screen of its Application and taken away again, byte for byte; what is refused is refused in
// words (a condition about the viewer or the page, a Dataset with more than a copy would hold).
func TestAFigureCanBeMadeAndUndoneForEverySampleList(t *testing.T) {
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
				e := figure(MetricEdit{Screen: screens[len(screens)-1], Label: "Figure"})
				e.Dataset = ds
				snap := snapshot()
				_, err := EditList(manifest, e)
				switch {
				case err != nil && (strings.Contains(err.Error(), "block list") || strings.Contains(err.Error(), "who is looking") || strings.Contains(err.Error(), "$parameters") || strings.Contains(err.Error(), "of its own, which a copy") || strings.Contains(err.Error(), "form this edit cannot copy")):
					refused++
				case err != nil:
					t.Errorf("%s %s: making the figure: %v", rel, ds, err)
				default:
					made++
					if _, err := metadata.LoadApplication(manifest); err != nil {
						t.Errorf("%s %s: the Workspace does not load: %v", rel, ds, err)
					}
					e.Metric.Remove = true
					if _, err := EditList(manifest, e); err != nil {
						t.Errorf("%s %s: taking the figure away: %v", rel, ds, err)
					}
					for r, was := range snap {
						if now := snapshot()[r]; now != was {
							t.Errorf("%s %s: %s is not what it was after taking the figure away", rel, ds, r)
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
	if made < 5 {
		t.Errorf("only %d sample lists could have a figure; the gate is not looking at what it should", made)
	}
}

// A figure goes after the last component of the screen, and asking again for the words it already has, written another way (quoted), changes nothing.
func TestAFigureGoesAfterTheLastComponentAndSameWordsQuotedAreNoChange(t *testing.T) {
	manifest, appFile, _ := placeFixture(t)
	b, _ := os.ReadFile(appFile)
	two := strings.Replace(string(b), "        - static: caption\n          text: Welcome.\n", "        - static: caption\n          text: Welcome.\n        - static: caption\n          text: Second.\n", 1)
	if two == string(b) {
		t.Fatal("the fixture's screen is not where the test looks for it")
	}
	if err := os.WriteFile(appFile, []byte(two), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := EditList(manifest, figure(MetricEdit{Screen: "nav_summary", Label: "Open notes"})); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(appFile)
	if !strings.HasPrefix(string(after), two) || !strings.Contains(strings.TrimPrefix(string(after), two), "- component: Metric") {
		t.Fatalf("the Metric is not after the screen's last component:\n%s", after)
	}
	quoted := strings.Replace(string(after), "label: Open notes", `label: "Open notes"`, 1)
	if err := os.WriteFile(appFile, []byte(quoted), 0o644); err != nil {
		t.Fatal(err)
	}
	if changed, err := EditList(manifest, figure(MetricEdit{Screen: "nav_summary", Label: "Open notes"})); err != nil || changed {
		t.Errorf("the same words, quoted in the file: changed=%v err=%v, want no change", changed, err)
	}
}
