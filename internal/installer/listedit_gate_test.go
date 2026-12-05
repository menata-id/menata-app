package installer

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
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

// TestAColumnEditTouchesOnlyTheColumns runs a reversal and a removal of the last column on every sample Table bound to a list: the lines outside the columns' own are
// byte-identical, the same column lines remain (a reversal loses and gains none), no comment goes, and the Workspace loads (EditList verifies). A Table whose Dataset another
// Table also draws is refused as unclear, which is allowed; any other refusal is a regression.
func TestAColumnEditTouchesOnlyTheColumns(t *testing.T) {
	root := t.TempDir()
	samples := filepath.Join("..", "..", "metadata", "samples")
	shared, _ := filepath.Glob(filepath.Join("..", "..", "metadata", "*.yaml"))
	for _, p := range shared {
		b, _ := os.ReadFile(p)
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
		b, _ := os.ReadFile(p)
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	}); err != nil {
		t.Fatal(err)
	}
	manifests, _ := filepath.Glob(filepath.Join(dst, "sample-*.yaml"))
	reversed, dropped, unclear := 0, 0, 0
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
			if yaml.Unmarshal(orig, &n) != nil {
				continue
			}
			lines := strings.Split(string(orig), "\n")
			var tables []*yaml.Node
			var find func(*yaml.Node)
			find = func(x *yaml.Node) {
				if x.Kind == yaml.MappingNode {
					if _, c := yamlGet(x, "component"); c != nil && c.Value == "Table" {
						if _, b := yamlGet(x, "binding"); b != nil {
							if _, r := yamlGet(b, "rows"); r != nil && r.Value == "records" {
								tables = append(tables, x)
							}
						}
					}
				}
				for _, c := range x.Content {
					find(c)
				}
			}
			find(&n)
			for _, tb := range tables {
				_, b := yamlGet(tb, "binding")
				_, ds := yamlGet(b, "dataset")
				_, cols := yamlGet(tb, "columns")
				if ds == nil || cols == nil || cols.Kind != yaml.SequenceNode || len(cols.Content) < 2 {
					continue
				}
				count := len(cols.Content)
				first, last := cols.Content[0].Line, yamlLastLine(cols.Content[count-1], lines)
				for name, keep := range map[string][]int{"reverse": reverse(count), "drop last": ascending(count - 1)} {
					changed, err := EditList(manifest, ListEdit{Dataset: ds.Value, Columns: keep})
					after, _ := os.ReadFile(file)
					if err != nil {
						if strings.Contains(err.Error(), "Tables draw") {
							unclear++
						} else {
							t.Errorf("%s %s (%s): refused: %v", rel, ds.Value, name, err)
						}
						if string(after) != string(orig) {
							t.Errorf("%s %s (%s): refused but the file changed", rel, ds.Value, name)
						}
						continue
					}
					if !changed {
						t.Errorf("%s %s (%s): reported no change", rel, ds.Value, name)
					}
					al := strings.Split(string(after), "\n")
					for i := 0; i < first-1; i++ {
						if lines[i] != al[i] {
							t.Errorf("%s %s (%s): line %d before the columns changed", rel, ds.Value, name, i+1)
							break
						}
					}
					for i := 1; i <= len(lines)-last; i++ {
						if lines[len(lines)-i] != al[len(al)-i] {
							t.Errorf("%s %s (%s): a line after the columns changed", rel, ds.Value, name)
							break
						}
					}
					if name == "reverse" {
						a, c := append([]string{}, lines[first-1:last]...), append([]string{}, al[first-1:first-1+(last-first+1)]...)
						sort.Strings(a)
						sort.Strings(c)
						if strings.Join(a, "\n") != strings.Join(c, "\n") {
							t.Errorf("%s %s: a reversal lost or gained a column line", rel, ds.Value)
						}
						reversed++
					} else {
						dropped++
					}
					if cc, d := commentCount(string(orig)), commentCount(string(after)); name == "reverse" && cc != d {
						t.Errorf("%s %s: comments %d -> %d", rel, ds.Value, cc, d)
					}
					if err := os.WriteFile(file, orig, 0o644); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
	}
	if reversed < 5 || dropped < 5 {
		t.Fatalf("only %d reversals and %d removals ran; the gate is not looking at the samples", reversed, dropped)
	}
	t.Logf("%d reversals and %d removals held to the contract, %d refused as unclear", reversed, dropped, unclear)
}

func reverse(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = n - 1 - i
	}
	return out
}

func ascending(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}
	return out
}
