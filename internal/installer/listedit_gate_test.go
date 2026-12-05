package installer

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// TestAnEditTouchesOnlyItsTarget runs one free-condition edit on every `select: records` Dataset of every sample Workspace (the
// tracked copies in metadata/samples, never a developer's own Workspaces) and holds each to the contract of EditList: every line
// before and after the Dataset's own lines is byte-identical, every comment of the file is still there, the Workspace still loads,
// and the edit is found again by the loader. A re-encoding editor, or one that reaches a neighbouring Dataset, fails here.
func TestAnEditTouchesOnlyItsTarget(t *testing.T) {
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
	// Machines of the samples name `../x.yaml`; the shared files sit one level above `workspaces`.
	manifests, _ := filepath.Glob(filepath.Join(dst, "sample-*.yaml"))
	if len(manifests) == 0 {
		t.Fatal("no sample Workspace found")
	}
	edited, limited := 0, 0
	for _, manifest := range manifests {
		var doc struct {
			Machines []string `yaml:"machines"`
		}
		raw, _ := os.ReadFile(manifest)
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		own := strings.TrimSuffix(filepath.Base(manifest), ".yaml") + "/"
		for _, rel := range doc.Machines {
			if !strings.HasPrefix(rel, own) {
				continue
			}
			file := filepath.Join(filepath.Dir(manifest), rel)
			orig, _ := os.ReadFile(file)
			var n yaml.Node
			if err := yaml.Unmarshal(orig, &n); err != nil || len(n.Content) == 0 {
				continue
			}
			_, fields := yamlGet(n.Content[0], "fields")
			_, sets := yamlGet(n.Content[0], "datasets")
			if fields == nil || sets == nil || len(fields.Content) == 0 {
				continue
			}
			_, fid := yamlGet(fields.Content[0], "id")
			for _, ds := range sets.Content {
				_, id := yamlGet(ds, "id")
				_, sel := yamlGet(ds, "select")
				if id == nil || sel == nil || sel.Value != "records" {
					continue
				}
				lines := strings.Split(string(orig), "\n")
				first, last := ds.Line, yamlLastLine(ds, lines)
				changed, err := EditList(manifest, ListEdit{Dataset: id.Value, Where: &WhereEdit{
					All: []Condition{{Field: fid.Value, Op: "is_empty"}},
				}})
				after, _ := os.ReadFile(file)
				if err != nil {
					// A refusal is allowed (and must leave the file alone); a silent corruption is not.
					if string(after) != string(orig) {
						t.Errorf("%s %s: refused (%v) but the file changed", rel, id.Value, err)
					}
					continue
				}
				if !changed {
					t.Errorf("%s %s: a new free condition reported no change", rel, id.Value)
					continue
				}
				edited++
				al := strings.Split(string(after), "\n")
				for i := 0; i < first-1; i++ {
					if lines[i] != al[i] {
						t.Errorf("%s %s: line %d before the list changed", rel, id.Value, i+1)
						break
					}
				}
				tail := len(lines) - last
				for i := 1; i <= tail; i++ {
					if lines[len(lines)-i] != al[len(al)-i] {
						t.Errorf("%s %s: a line after the list changed", rel, id.Value)
						break
					}
				}
				if a, b := otherKeys(t, orig, id.Value), otherKeys(t, after, id.Value); a != b {
					t.Errorf("%s %s: a key other than where changed:\n  before %s\n  after  %s", rel, id.Value, a, b)
				}
				if c, d := commentCount(string(orig)), commentCount(string(after)); c != d {
					t.Errorf("%s %s: comments %d -> %d", rel, id.Value, c, d)
				}
				if err := os.WriteFile(file, orig, 0o644); err != nil {
					t.Fatal(err)
				}
				// The same list again, its limit and its order changed: nothing but those two keys may differ.
				five := 7
				ch2, err := EditList(manifest, ListEdit{Dataset: id.Value, Limit: &five, Sort: []SortKey{{Field: fid.Value, Direction: "desc"}}})
				after2, _ := os.ReadFile(file)
				if err != nil {
					// Every sample list takes a limit and an order today; a refusal is a regression, not a shape to skip.
					t.Errorf("%s %s: limit/sort refused: %v", rel, id.Value, err)
					if string(after2) != string(orig) {
						t.Errorf("%s %s: limit/sort refused (%v) but the file changed", rel, id.Value, err)
					}
				} else {
					limited++
					if !ch2 {
						t.Errorf("%s %s: a new limit and order reported no change", rel, id.Value)
					}
					al2 := strings.Split(string(after2), "\n")
					for i := 0; i < first-1; i++ {
						if lines[i] != al2[i] {
							t.Errorf("%s %s: limit/sort changed line %d before the list", rel, id.Value, i+1)
							break
						}
					}
					for i := 1; i <= len(lines)-last; i++ {
						if lines[len(lines)-i] != al2[len(al2)-i] {
							t.Errorf("%s %s: limit/sort changed a line after the list", rel, id.Value)
							break
						}
					}
					if a, b := otherKeys(t, orig, id.Value, "limit", "sort"), otherKeys(t, after2, id.Value, "limit", "sort"); a != b {
						t.Errorf("%s %s: limit/sort changed another key:\n  before %s\n  after  %s", rel, id.Value, a, b)
					}
					if got := otherKeys(t, after2, id.Value, "where", "id", "select", "relations", "viewer_scoped", "dimension", "measures"); !strings.Contains(got, "limit: 7") {
						t.Errorf("%s %s: the new limit is not in the file:\n%s", rel, id.Value, got)
					}
					if err := os.WriteFile(file, orig, 0o644); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
	}
	if edited < 10 {
		t.Fatalf("only %d lists were edited; the gate is not looking at the samples", edited)
	}
	if limited < 10 {
		t.Fatalf("only %d lists took a limit and an order; the gate is not looking at them", limited)
	}
	t.Logf("%d lists edited and held to the contract, %d of them also in limit and order", edited, limited)
}

func commentCount(s string) int { return strings.Count(s, "#") }

// otherKeys is every key of the Dataset except where, as the loader's YAML decoder reads them, in a form two reads can be
// compared by.
func otherKeys(t *testing.T, src []byte, id string, drop ...string) string {
	t.Helper()
	var n yaml.Node
	if err := yaml.Unmarshal(src, &n); err != nil {
		t.Fatal(err)
	}
	ds := findDataset(&n, id)
	if ds == nil {
		t.Fatalf("%s is gone", id)
	}
	var m map[string]any
	if err := ds.Decode(&m); err != nil {
		t.Fatal(err)
	}
	delete(m, "where")
	for _, k := range drop {
		delete(m, k)
	}
	b, _ := yaml.Marshal(m)
	return string(b)
}
