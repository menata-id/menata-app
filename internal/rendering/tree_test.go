package rendering

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"menata.app/internal/domain"
	"menata.app/internal/ir"
)

func treeItem(text string) ir.UINode {
	return ir.UINode{Kind: ir.NodeStatic, Type: string(domain.StaticParagraph), Props: map[string]string{"text": text}}
}

func renderTree(t *testing.T, outline string, leaves ...string) string {
	t.Helper()
	n := ir.UINode{Kind: ir.NodeComponent, Type: string(domain.ComponentTree), Props: map[string]string{"label": "Files", "query": "path", "outline": outline, "empty": "No files."}}
	for _, l := range leaves {
		n.Children = append(n.Children, treeItem(l))
	}
	var buf bytes.Buffer
	if err := uiNode(n).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	return withScripts(t, buf.String())
}

// Rows of one folder that arrive together share one heading, a folder inside a folder nests, a row at the top sits beside the folders, and the
// order given is the order drawn.
func TestTree_groupsConsecutiveRowsUnderOneFolderAndNestsThem(t *testing.T) {
	got := renderTree(t, "a\t0\na\t0\na/b\t0\n\t0", "one", "two", "three", "four")
	if n := strings.Count(got, "<details"); n != 2 {
		t.Errorf("want folders a and a/b, got %d <details>:\n%s", n, got)
	}
	if strings.Count(got, ">a</summary>") != 1 || strings.Count(got, ">b</summary>") != 1 {
		t.Errorf("each folder is named once:\n%s", got)
	}
	order := []string{">a</summary>", "one", "two", ">b</summary>", "three", "four"}
	at := 0
	for _, w := range order {
		i := strings.Index(got[at:], w)
		if i < 0 {
			t.Fatalf("%q not found in order after offset %d:\n%s", w, at, got)
		}
		at += i
	}
	if !strings.Contains(got[strings.Index(got, ">b</summary>"):], "three") || strings.Index(got, "four") < strings.LastIndex(got, "</details>") {
		t.Errorf("three belongs inside b and four is outside every folder:\n%s", got)
	}
}

func TestTree_marksOnlyTheSelectedRowAndSaysWhatToSelectBy(t *testing.T) {
	got := renderTree(t, "a\t0\na\t1", "one", "two")
	if strings.Count(got, `aria-current="true"`) != 1 || !strings.Contains(got, `data-selection="path"`) {
		t.Fatalf("one row marked and the parameter named:\n%s", got)
	}
	if !strings.Contains(got[strings.Index(got, `aria-current="true"`):], "two") {
		t.Errorf("the second row is the selected one:\n%s", got)
	}
}

func TestTree_withNoRowsSaysWhy(t *testing.T) {
	if got := renderTree(t, ""); !strings.Contains(got, "No files.") || strings.Contains(got, "<ul") {
		t.Errorf("an empty tree says why and draws no list:\n%s", got)
	}
}

// A row that heads a folder (the next rows sit under a folder of its own name) is that folder's heading, not a row and then a second heading of the same
// name: the builder's "Page" with its components is drawn once, and the row keeps its place as the folder's summary.
func TestTree_aRowThatHeadsAFolderIsTheFoldersHeadingNotASecondOne(t *testing.T) {
	got := renderTree(t, "v\t0\tPage\nv/Page\t1\tone\nv/Page\t0\ttwo", "head", "one", "two")
	if n := strings.Count(got, "<details"); n != 2 {
		t.Fatalf("want the folder v and the row Page as the heading of its own (not a third), got %d <details>:\n%s", n, got)
	}
	if strings.Contains(got, ">Page</summary>") {
		t.Errorf("a second heading named Page was drawn:\n%s", got)
	}
	i := strings.Index(got, "head")
	if i < 0 || !strings.Contains(got[strings.LastIndex(got[:i], "<summary"):i], "<summary") {
		t.Errorf("the Page row is not a summary:\n%s", got)
	}
	if strings.Count(got, `aria-current="true"`) != 1 || !strings.Contains(got[strings.Index(got, `aria-current="true"`):], "one") {
		t.Errorf("the selection stays on the row it names:\n%s", got)
	}
	// A row that is not followed by a folder of its name stays a row, whatever the leaf of the one before it.
	if got := renderTree(t, "v\t0\tPage\nv/Other\t0\tx", "head", "x"); !strings.Contains(got, ">Other</summary>") {
		t.Errorf("a folder with another name is not the row's:\n%s", got)
	}
}

// A row that heads a folder is a flex summary (no marker of its own on a line above its words), and its words take the room beside whatever the row ends with.
func TestTree_aHeadingRowSitsOnOneLineWithItsMark(t *testing.T) {
	got := renderTree(t, "v\t0\tPage\nv/Page\t0\tone", "head", "one")
	i := strings.Index(got, "head")
	if i < 0 || !strings.Contains(got[strings.LastIndex(got[:i], "<summary"):i], "flex") {
		t.Errorf("the heading row is not laid out as one line:\n%s", got)
	}
}

// A quiet link with a mark is the mark alone, named by its words and not drawn as a button.
func TestQuietLinkWithAMarkIsTheMarkAloneNamedByItsWords(t *testing.T) {
	n := ir.UINode{Kind: ir.NodeStatic, Type: string(domain.StaticLink), Props: map[string]string{"href": "/x", "text": "Add to Views", "variant": "quiet", "icon": "plus"}}
	var buf bytes.Buffer
	if err := uiNode(n).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	got := buf.String()
	if !strings.Contains(got, `aria-label="Add to Views"`) || !strings.Contains(got, "<svg") || strings.Contains(got, ">Add to Views<") || strings.Contains(got, "bg-") {
		t.Errorf("not a bare mark with an accessible name:\n%s", got)
	}
}

// A row's name is at most two lines and ends in an ellipsis, so a long name (a rule is a sentence) keeps the tree's rows short yet still shows what tells it from the next.
func TestTree_aRowsNamesEndInAnEllipsisAfterTwoLines(t *testing.T) {
	for name, got := range map[string]string{
		"a row":         renderTree(t, "\t0\tx", "one"),
		"a heading row": renderTree(t, "v\t0\tPage\nv/Page\t0\tone", "head", "one"),
	} {
		if !strings.Contains(got, "[&amp;_a]:line-clamp-2") || !strings.Contains(got, "[&amp;_a]:min-w-0") {
			t.Errorf("%s does not truncate its names:\n%s", name, got)
		}
	}
}

// A folder at the top starts open; one inside another starts closed, (the browser's own mark says it opens) until the selected row is inside it -- so a long list under a
// folder (a Machine's rules) is one click away and the row selected is never hidden.
func TestTree_aNestedFolderStartsClosedUnlessTheSelectedRowIsInside(t *testing.T) {
	closed := renderTree(t, "a\t0\na/b\t0", "one", "two")
	if strings.Count(closed, "<details open>") != 1 || strings.Count(closed, "<details>") != 1 {
		t.Errorf("want the top folder open and the nested one closed:\n%s", closed)
	}
	if got := renderTree(t, "a\t0\na/b\t1", "one", "two"); strings.Count(got, "<details open>") != 2 {
		t.Errorf("a folder holding the selected row is closed:\n%s", got)
	}
}

// A row with a move path is picked up (draggable) and a row with an onto word takes a drop; both travel as data for the one script that moves rows,
// and the tree carries the looks a drop shows (read from the Theme), so the script writes no colour.
func TestTree_aMovableRowIsDraggableAndATargetNamesWhatADropMeans(t *testing.T) {
	got := renderTree(t, "m\t0\ta\t/runtime-actions/move?record=x\titem:a\nm\t0\tb\t\tgroup:G\nm\t0\tc", "one", "two", "three")
	for _, want := range []string{`draggable="true"`, `data-tree-move="/runtime-actions/move?record=x"`, `data-tree-onto="item:a"`, `data-tree-onto="group:G"`, `data-tree-into=`, `data-tree-before=`, `data-tree-after=`, "menataTreeMove"} {
		if !strings.Contains(got, want) {
			t.Errorf("the tree lacks %q:\n%s", want, got)
		}
	}
	if !strings.Contains(got, "cursor-grab") || !strings.Contains(got, "<svg") {
		t.Errorf("a row that can be picked up shows no grip and no grab cursor:\n%s", got)
	}
	if n := strings.Count(got, `draggable="true"`); n != 1 {
		t.Errorf("%d draggable rows, want only the one with a move path", n)
	}
	if plain := renderTree(t, "m\t0\ta", "one"); strings.Contains(plain, "menataTreeMove") || strings.Contains(plain, "data-tree-into") {
		t.Errorf("a tree nothing moves in carries the script or the looks:\n%s", plain)
	}
}
