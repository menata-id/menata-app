package builder

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"menata.app/internal/installer"
	"menata.app/internal/metadata"
)

const pageNav = `  - id: nav_hello
    label: Hello
    route: /pages/nav_hello
    page:
      layout: stack
      gap: default
      children:
        - static: heading
          text: Hello
        - static: paragraph
          text: Goodbye
`

// installedWithPage is installed plus one screen drawn by a `page:`, and the file that holds it.
func installedWithPage(t *testing.T) (manifest, file string) {
	t.Helper()
	manifest = installed(t)
	for path, text := range tree(t, manifest) {
		if strings.Contains(text, "\nnavigation:\n") {
			file = filepath.Join(filepath.Dir(manifest), path)
		}
	}
	if file == "" {
		t.Fatal("the fixture has no Application file with a navigation")
	}
	b, _ := os.ReadFile(file)
	if err := os.WriteFile(file, append(b, []byte(pageNav)...), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := metadata.LoadApplication(manifest); err != nil {
		t.Fatalf("the fixture with a page does not load: %v", err)
	}
	return manifest, file
}

// P2 (builder route N4): a property of a page's component is an operation of the draft -- reviewed in words, written by Commit behind the same lock and
// version check as every other edit, and left alone by the model operations.
func TestAPageNodeEditIsAnOperationOfTheDraft(t *testing.T) {
	manifest, file := installedWithPage(t)
	before, _ := os.ReadFile(file)
	op, err := NewEditPageNode(manifest, installer.PageNodeEdit{Nav: "nav_hello", Path: []int{0}, Key: "text", Value: "Welcome"}, "Change the heading's words to Welcome")
	if err != nil {
		t.Fatal(err)
	}
	if op.Kind != OpEditPageNode || Capability(op.Kind) != "navItemDoc.page" {
		t.Fatalf("op %q, capability %q", op.Kind, Capability(op.Kind))
	}
	plan, err := Review(manifest, appID, []Op{op})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(file); string(got) != string(before) {
		t.Fatal("reviewing wrote the file")
	}
	var said bool
	for _, it := range plan.Plan.Items {
		said = said || strings.Contains(it.What, "Welcome")
	}
	if !said {
		t.Fatalf("the plan does not say what changes: %+v", plan.Plan.Items)
	}
	if err := Commit(manifest, appID, []Op{op}, plan.Version, nil); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(file)
	if want := strings.Replace(string(before), "text: Hello", "text: Welcome", 1); string(got) != want {
		t.Fatalf("Commit changed more than the one line:\n%s", got)
	}
}

// Two edits of one property in one draft are not both applied: the person publishes or discards the first. Edits of different properties of one node are.
func TestTwoEditsOfOnePropertyInOneDraftAreRefused(t *testing.T) {
	manifest, _ := installedWithPage(t)
	mk := func(key, value string, path ...int) Op {
		op, err := NewEditPageNode(manifest, installer.PageNodeEdit{Nav: "nav_hello", Path: path, Key: key, Value: value}, "x")
		if err != nil {
			t.Fatal(err)
		}
		return op
	}
	if _, err := Review(manifest, appID, []Op{mk("text", "A", 0), mk("text", "B", 0)}); err == nil {
		t.Error("two edits of the same property were accepted")
	}
	if _, err := Review(manifest, appID, []Op{mk("text", "A", 0), mk("gap", "tight")}); err != nil {
		t.Errorf("edits of two different properties: %v", err)
	}
}

// A draft made against a page that has changed since is not applied blind.
func TestAPageNodeEditMadeAgainstAnOlderFileIsStale(t *testing.T) {
	manifest, file := installedWithPage(t)
	op, err := NewEditPageNode(manifest, installer.PageNodeEdit{Nav: "nav_hello", Path: []int{0}, Key: "text", Value: "Welcome"}, "x")
	if err != nil {
		t.Fatal(err)
	}
	version, _ := Version(manifest)
	b, _ := os.ReadFile(file)
	if err := os.WriteFile(file, []byte(strings.Replace(string(b), "gap: default", "gap: tight", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Review(manifest, appID, []Op{op}); !errors.Is(err, ErrStale) {
		t.Errorf("Review: %v, want ErrStale", err)
	}
	if err := Commit(manifest, appID, []Op{op}, version, nil); err == nil {
		t.Error("Commit applied an edit made against an older file")
	}
}

// P3: moving a component is an operation of the draft too -- reviewed in words, written by Commit, and one move to a screen: a second move, or an edit after one, was
// addressed by places the first has changed, so it is refused until the first is published or discarded. An edit before a move is addressed by the places as they are.
func TestAPageNodeMoveIsAnOperationOfTheDraft(t *testing.T) {
	manifest, file := installedWithPage(t)
	before, _ := os.ReadFile(file)
	move, err := NewMovePageNode(manifest, installer.PageNodeMove{Nav: "nav_hello", Path: []int{0}, By: 1}, "Move the heading down")
	if err != nil {
		t.Fatal(err)
	}
	if move.Kind != OpMovePageNode || Capability(move.Kind) != "navItemDoc.page" {
		t.Fatalf("op %q, capability %q", move.Kind, Capability(move.Kind))
	}
	plan, err := Review(manifest, appID, []Op{move})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(file); string(got) != string(before) {
		t.Fatal("reviewing wrote the file")
	}
	var said bool
	for _, it := range plan.Plan.Items {
		said = said || strings.Contains(it.What, "Move the heading down")
	}
	if !said {
		t.Fatalf("the plan does not say what changes: %+v", plan.Plan.Items)
	}
	if err := Commit(manifest, appID, []Op{move}, plan.Version, nil); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(file)
	if strings.Index(string(got), "Goodbye") > strings.Index(string(got), "text: Hello") {
		t.Fatalf("the heading did not move below the paragraph:\n%s", got)
	}
}

func TestAMoveLeavesNoLaterOperationOnThatPageAddressedByOldPlaces(t *testing.T) {
	manifest, _ := installedWithPage(t)
	mv := func(path int, by int) Op {
		op, err := NewMovePageNode(manifest, installer.PageNodeMove{Nav: "nav_hello", Path: []int{path}, By: by}, "x")
		if err != nil {
			t.Fatal(err)
		}
		return op
	}
	ed := func(path int) Op {
		op, err := NewEditPageNode(manifest, installer.PageNodeEdit{Nav: "nav_hello", Path: []int{path}, Key: "text", Value: "A"}, "x")
		if err != nil {
			t.Fatal(err)
		}
		return op
	}
	if _, err := Review(manifest, appID, []Op{mv(0, 1), mv(1, -1)}); err == nil {
		t.Error("two moves on one screen were accepted")
	}
	if _, err := Review(manifest, appID, []Op{mv(0, 1), ed(0)}); err == nil {
		t.Error("an edit after a move, addressed by the places before it, was accepted")
	}
	if _, err := Review(manifest, appID, []Op{ed(0), mv(0, 1)}); err != nil {
		t.Errorf("an edit before a move: %v", err)
	}
}

// A move made against a page that has changed since is not applied blind either.
func TestAPageNodeMoveMadeAgainstAnOlderFileIsStale(t *testing.T) {
	manifest, file := installedWithPage(t)
	op, err := NewMovePageNode(manifest, installer.PageNodeMove{Nav: "nav_hello", Path: []int{0}, By: 1}, "x")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(file)
	if err := os.WriteFile(file, []byte(strings.Replace(string(b), "gap: default", "gap: tight", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Review(manifest, appID, []Op{op}); !errors.Is(err, ErrStale) {
		t.Errorf("Review: %v, want ErrStale", err)
	}
}

// P4: adding and removing a component are operations of the draft too, held to the same one-change-to-a-screen rule as a move, because a removal moves the places after it.
func TestAddingAndRemovingAComponentAreOperationsOfTheDraft(t *testing.T) {
	manifest, file := installedWithPage(t)
	before, _ := os.ReadFile(file)
	add, err := NewAddPageNode(manifest, installer.PageNodeAdd{Nav: "nav_hello", Path: []int{}, Kind: "static", Type: "caption"}, "Add a caption")
	if err != nil {
		t.Fatal(err)
	}
	rm, err := NewRemovePageNode(manifest, installer.PageNodeRemove{Nav: "nav_hello", Path: []int{1}}, "Remove the paragraph")
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range []Op{add, rm} {
		if Capability(op.Kind) != "navItemDoc.page" {
			t.Errorf("%s edits %q", op.Kind, Capability(op.Kind))
		}
	}
	if _, err := Review(manifest, appID, []Op{add, rm}); err == nil {
		t.Error("an addition and a removal on one screen were both accepted")
	}
	plan, err := Review(manifest, appID, []Op{add})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(file); string(got) != string(before) {
		t.Fatal("reviewing wrote the file")
	}
	if err := Commit(manifest, appID, []Op{add}, plan.Version, nil); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(file)
	if !strings.HasSuffix(string(got), "        - static: caption\n          text: New caption\n") {
		t.Fatalf("the caption is not the last child:\n%s", got)
	}
	// What is staged against an older file is not applied blind.
	if _, err := Review(manifest, appID, []Op{rm}); !errors.Is(err, ErrStale) {
		t.Errorf("a removal staged before the file changed: %v, want ErrStale", err)
	}
}

func TestARemovalIsWrittenByCommit(t *testing.T) {
	manifest, file := installedWithPage(t)
	rm, err := NewRemovePageNode(manifest, installer.PageNodeRemove{Nav: "nav_hello", Path: []int{1}}, "Remove the paragraph")
	if err != nil {
		t.Fatal(err)
	}
	plan, err := Review(manifest, appID, []Op{rm})
	if err != nil {
		t.Fatal(err)
	}
	if err := Commit(manifest, appID, []Op{rm}, plan.Version, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(file); strings.Contains(string(got), "Goodbye") {
		t.Fatalf("the paragraph is still there:\n%s", got)
	}
}

// U05: a new page is an operation of the draft -- reviewed in words, written by Commit, refused when a draft adds two of one name, and stale when the file changed after it was staged.
func TestAddingAPageIsAnOperationOfTheDraft(t *testing.T) {
	manifest, file := installedWithPage(t)
	before, _ := os.ReadFile(file)
	add, err := NewAddPage(manifest, installer.PageAdd{App: appID, Label: "Rejected Documents", Icon: "inbox"}, "Add the page Rejected Documents")
	if err != nil {
		t.Fatal(err)
	}
	if Capability(add.Kind) != "navItemDoc.page" {
		t.Errorf("capability %q", Capability(add.Kind))
	}
	plan, err := Review(manifest, appID, []Op{add})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(file); string(got) != string(before) {
		t.Fatal("reviewing wrote the file")
	}
	var said bool
	for _, it := range plan.Plan.Items {
		said = said || strings.Contains(it.What, "Rejected Documents")
	}
	if !said {
		t.Fatalf("the plan does not say what changes: %+v", plan.Plan.Items)
	}
	if _, err := Review(manifest, appID, []Op{add, add}); err == nil {
		t.Error("two pages of one name in one draft were accepted")
	}
	if err := Commit(manifest, appID, []Op{add}, plan.Version, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(file); !strings.Contains(string(got), "- id: nav_rejected_documents") {
		t.Fatalf("the page was not written:\n%s", got)
	}
	if _, err := Review(manifest, appID, []Op{add}); !errors.Is(err, ErrStale) {
		t.Errorf("a page staged before the file changed: %v, want ErrStale", err)
	}
}

// N6: a menu item's group is an operation of the draft -- reviewed in words, written by Commit, held to one change of a group to an item per draft, and stale when the file changed.
func TestAMenuItemsGroupIsAnOperationOfTheDraft(t *testing.T) {
	manifest, file := installedWithPage(t)
	op, err := NewSetMenuGroup(manifest, installer.NavGroupEdit{Nav: "nav_hello", Group: "Reports"}, "Put Hello in the group Reports")
	if err != nil {
		t.Fatal(err)
	}
	if Capability(op.Kind) != "navItemDoc.group" {
		t.Errorf("capability %q", Capability(op.Kind))
	}
	plan, err := Review(manifest, appID, []Op{op})
	if err != nil {
		t.Fatal(err)
	}
	var said bool
	for _, it := range plan.Plan.Items {
		said = said || strings.Contains(it.What, "group Reports")
	}
	if !said {
		t.Fatalf("the plan does not say what changes: %+v", plan.Plan.Items)
	}
	if _, err := Review(manifest, appID, []Op{op, op}); err == nil {
		t.Error("two group changes of one item in one draft were accepted")
	}
	if err := Commit(manifest, appID, []Op{op}, plan.Version, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(file); !strings.Contains(string(got), "    group: Reports\n") {
		t.Fatalf("the group was not written:\n%s", got)
	}
	if _, err := Review(manifest, appID, []Op{op}); !errors.Is(err, ErrStale) {
		t.Errorf("a group staged before the file changed: %v, want ErrStale", err)
	}
}
