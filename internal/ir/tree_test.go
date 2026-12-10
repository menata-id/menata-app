package ir

import (
	"strings"
	"testing"

	"menata.app/internal/domain"
)

func treeBound(props map[string]string) domain.PageNode {
	return domain.PageNode{
		Kind: "component", Type: string(domain.ComponentTree), Props: props,
		Binding:  &domain.PageBinding{Dataset: "ds_a", Rows: domain.PageRowsRecords},
		Children: []domain.PageNode{{Kind: "static", Type: "link", From: map[string]string{"text": domain.PageTitleLeafRole, "href": "link"}}},
	}
}

func treeFile(path string) map[string]string {
	leaf := path
	if i := strings.LastIndex(path, "/"); i >= 0 {
		leaf = path[i+1:]
	}
	return map[string]string{"title": path, domain.PageTitleLeafRole: leaf, domain.PageRecordIDRole: path, "link": "/f?path=" + path}
}

// A Tree is a records-bound list whose rows sit under the folders their title names, and the row the request selected is marked: the
// outline (one `folder<TAB>selected` line per item, in item order) is produced by lowering from the records and the request, so a page
// writes neither a depth nor a selection.
func TestLowerTree_outlinesTheFoldersAndMarksTheSelectedRow(t *testing.T) {
	recs := []map[string]string{treeFile("applications/a.yaml"), treeFile("applications/b.yaml"), treeFile("machines/m/x.yaml"), treeFile("root.yaml")}
	r := Resolver{
		Records: func(domain.PageBinding) (RecordSet, error) { return RecordSet{Records: recs}, nil },
		Query:   func(n string) string { return map[string]string{"path": "applications/b.yaml"}[n] },
	}
	out, err := lowerTree(treeBound(map[string]string{"label": "Files", "query": "path"}), r, "p")
	if err != nil || len(out) != 1 {
		t.Fatalf("%v %v", out, err)
	}
	tree := out[0]
	if tree.Type != "Tree" || len(tree.Children) != 4 {
		t.Fatalf("tree = %+v", tree)
	}
	if want := "applications\t0\ta.yaml\napplications\t1\tb.yaml\nmachines/m\t0\tx.yaml\n\t0\troot.yaml"; tree.Props["outline"] != want {
		t.Errorf("outline = %q, want %q", tree.Props["outline"], want)
	}
	if got := tree.Children[2].Props["text"]; got != "x.yaml" {
		t.Errorf("the item template reads the leaf: text = %q", got)
	}
}

func TestLowerTree_noRowIsSelectedWhenTheRequestNamesNone(t *testing.T) {
	r := Resolver{
		Records: func(domain.PageBinding) (RecordSet, error) {
			return RecordSet{Records: []map[string]string{treeFile("a/b.yaml")}}, nil
		},
		Query: func(string) string { return "" },
	}
	out, err := lowerTree(treeBound(map[string]string{"label": "Files", "query": "path"}), r, "p")
	if err != nil || out[0].Props["outline"] != "a\t0\tb.yaml" {
		t.Fatalf("%v %v", out, err)
	}
}

func TestLowerTree_refusesWhatLoweringAloneKnows(t *testing.T) {
	r := Resolver{Records: func(domain.PageBinding) (RecordSet, error) { return RecordSet{}, nil }, Query: func(string) string { return "" }}
	for name, props := range map[string]map[string]string{
		"an outline written": {"label": "Files", "query": "path", "outline": "a\t1"},
		"no label":           {"query": "path"},
		"no query parameter": {"label": "Files"},
	} {
		if _, err := lowerTree(treeBound(props), r, "p"); err == nil {
			t.Errorf("%s: want a refusal", name)
		}
	}
	two := treeBound(map[string]string{"label": "Files", "query": "path"})
	two.Children = append(two.Children, two.Children[0])
	if _, err := lowerTree(two, r, "p"); err == nil {
		t.Error("two item templates: want a refusal")
	}
}

// A title cannot bend the outline: tabs, newlines and empty segments are read out of the folder, and a record whose template draws nothing
// (a `when:` that does not hold for it) leaves its row out instead of failing the screen.
func TestLowerTree_oddTitlesAndEmptyRowsDoNotBendTheOutline(t *testing.T) {
	bad := treeFile("a\nb/c.yaml")
	bad["kind"] = "file"
	forged := treeFile("x\t1\ny//z/q.yaml")
	forged["kind"] = "file"
	empty := map[string]string{"title": "d/", domain.PageTitleLeafRole: "", domain.PageRecordIDRole: "d/", "link": "/f", "kind": "dir"}
	r := Resolver{Records: func(domain.PageBinding) (RecordSet, error) {
		return RecordSet{Records: []map[string]string{bad, forged, empty, withKind(treeFile("/top.yaml"))}}, nil
	}, Query: func(string) string { return "" }}
	node := treeBound(map[string]string{"label": "Files", "query": "path"})
	node.Children = []domain.PageNode{{Kind: "static", Type: "link", When: &domain.PageCondition{Role: "kind", Is: "file"}, From: node.Children[0].From}}
	out, err := lowerTree(node, r, "p")
	if err != nil {
		t.Fatal(err)
	}
	tree := out[0]
	lines := strings.Split(tree.Props["outline"], "\n")
	if len(lines) != len(tree.Children) || len(lines) != 3 {
		t.Fatalf("one outline line per drawn row: %q for %d rows", tree.Props["outline"], len(tree.Children))
	}
	if want := "a b\t0\tc.yaml\nx 1 y/z\t0\tq.yaml\n\t0\ttop.yaml"; tree.Props["outline"] != want {
		t.Errorf("outline = %q", tree.Props["outline"])
	}
}

func withKind(m map[string]string) map[string]string { m["kind"] = "file"; return m }

// A row that can be moved or dropped on says so in the outline: the path a drag is posted to (only one inside the app) and the word a drop means.
func TestLowerTree_aRowThatMovesAndTakesDropsSaysSoInTheOutline(t *testing.T) {
	a, b, c := treeFile("m/a"), treeFile("m/b"), treeFile("m/c")
	a["move"], a["onto"] = "/runtime-actions/move?record=x", "item:a"
	b["move"], b["onto"] = "https://elsewhere.example/x", "group:G"
	r := Resolver{Records: func(domain.PageBinding) (RecordSet, error) {
		return RecordSet{Records: []map[string]string{a, b, c}}, nil
	}}
	out, err := lowerTree(treeBound(map[string]string{"label": "Files", "query": "path"}), r, "p")
	if err != nil {
		t.Fatal(err)
	}
	if want := "m\t0\ta\t/runtime-actions/move?record=x\titem:a\nm\t0\tb\t\tgroup:G\nm\t0\tc"; out[0].Props["outline"] != want {
		t.Errorf("outline = %q, want %q", out[0].Props["outline"], want)
	}
}
