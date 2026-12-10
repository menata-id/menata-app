package installer

import (
	"errors"
	"os"
	"strings"
	"testing"

	"menata.app/internal/metadata"
)

const pageApp = `# The Notes application. A comment an edit must not lose.
id: app_notes
name: Notes
machines: [mch_note]
navigation:
  - id: nav_notes
    label: Notes
    route: /pages/nav_notes
    page:
      layout: stack
      gap: default
      children:
        # The heading a person reads first.
        - static: subheading
          text: Recent notes   # trailing comment
        - static: paragraph
          text: Nothing else on this page.
`

func pageFixture(t *testing.T) (manifest, appFile string) {
	t.Helper()
	manifest, appFile = switchFixture(t)
	if err := os.WriteFile(appFile, []byte(pageApp), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := metadata.LoadApplication(manifest); err != nil {
		t.Fatalf("the fixture itself does not load: %v", err)
	}
	return manifest, appFile
}

// P0 (builder route N4, tracker 2026-12-08): one operation on one component of a `page:`, the heading's words. It is written where the node
// is, addressed by the navigation item and the child indexes from the page's root, with every other line of the file byte-identical (comments
// included) and the Workspace still loading.
func TestEditPageNodeChangesOneComponentsTextAndTouchesNothingElse(t *testing.T) {
	manifest, file := pageFixture(t)
	before, _ := os.ReadFile(file)

	changed, err := EditPageNode(manifest, PageNodeEdit{Nav: "nav_notes", Path: []int{0}, Key: "text", Value: "Latest notes"})
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	got, _ := os.ReadFile(file)
	want := strings.Replace(string(before), "text: Recent notes   # trailing comment", "text: Latest notes   # trailing comment", 1)
	if string(got) != want {
		t.Fatalf("more than one line changed:\n%s", got)
	}
	if _, err := metadata.LoadApplication(manifest); err != nil {
		t.Fatalf("does not load after the edit: %v", err)
	}
	if changed, err := EditPageNode(manifest, PageNodeEdit{Nav: "nav_notes", Path: []int{0}, Key: "text", Value: "Latest notes"}); err != nil || changed {
		t.Fatalf("the same edit again: changed=%v err=%v", changed, err)
	}
}

// What the loader would refuse is refused before anything is written: a node that is not there, a property its kind does not take.
func TestEditPageNodeRefusesWhatIsNotThereOrNotValidAndWritesNothing(t *testing.T) {
	manifest, file := pageFixture(t)
	before, _ := os.ReadFile(file)
	for name, e := range map[string]PageNodeEdit{
		"no such child":     {Nav: "nav_notes", Path: []int{7}, Key: "text", Value: "x"},
		"no such nav item":  {Nav: "nav_missing", Path: []int{0}, Key: "text", Value: "x"},
		"not a property":    {Nav: "nav_notes", Path: []int{0}, Key: "colour", Value: "red"},
		"invalid for kind":  {Nav: "nav_notes", Path: []int{}, Key: "gap", Value: "enormous"},
		"text on the stack": {Nav: "nav_notes", Path: []int{}, Key: "text", Value: "x"},
	} {
		_, err := EditPageNode(manifest, e)
		var rej *RejectedError
		if !errors.As(err, &rej) {
			t.Errorf("%s: want a RejectedError, got %v", name, err)
		}
		if got, _ := os.ReadFile(file); string(got) != string(before) {
			t.Errorf("%s: the file changed", name)
		}
	}
}

// A property the node does not carry yet is written on the line after the one naming its type, at the same indent; an empty value takes it off again,
// and the file is what it was.
func TestEditPageNodeAddsAPropertyAndAnEmptyValueTakesItOff(t *testing.T) {
	manifest, file := pageFixture(t)
	before, _ := os.ReadFile(file)

	if _, err := EditPageNode(manifest, PageNodeEdit{Nav: "nav_notes", Path: []int{1}, Key: "tone", Value: "good"}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(file)
	want := strings.Replace(string(before), "        - static: paragraph\n", "        - static: paragraph\n          tone: good\n", 1)
	if string(got) != want {
		t.Fatalf("the new property is not one line after the type:\n%s", got)
	}
	if _, err := EditPageNode(manifest, PageNodeEdit{Nav: "nav_notes", Path: []int{1}, Key: "tone", Value: ""}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(file); string(got) != string(before) {
		t.Fatalf("taking it off does not bring the file back:\n%s", got)
	}
	if changed, err := EditPageNode(manifest, PageNodeEdit{Nav: "nav_notes", Path: []int{1}, Key: "tone", Value: ""}); err != nil || changed {
		t.Fatalf("taking off what is not there: changed=%v err=%v", changed, err)
	}
}

// A closed property takes one of its choices and nothing else; the root's gap is changed where it is written.
func TestEditPageNodeHoldsAClosedPropertyToItsChoices(t *testing.T) {
	manifest, file := pageFixture(t)
	before, _ := os.ReadFile(file)
	if _, err := EditPageNode(manifest, PageNodeEdit{Nav: "nav_notes", Path: []int{}, Key: "gap", Value: "tight"}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(file)
	if want := strings.Replace(string(before), "      gap: default\n", "      gap: tight\n", 1); string(got) != want {
		t.Fatalf("gap:\n%s", got)
	}
	// Words with a colon in them are quoted, so the file still says what was typed.
	if _, err := EditPageNode(manifest, PageNodeEdit{Nav: "nav_notes", Path: []int{1}, Key: "text", Value: "Total: 5 # of 9"}); err != nil {
		t.Fatal(err)
	}
	loaded, err := metadata.LoadApplication(manifest)
	if err != nil {
		t.Fatal(err)
	}
	app, _ := loaded.Workspace.ApplicationByID("app_notes")
	if got := app.AllNavigation[0].Page.Children[1].Props["text"]; got != "Total: 5 # of 9" {
		t.Fatalf("the words came back as %q", got)
	}
}

// The edit refuses a bad value before it writes, not only when the loader would: the text edit alone, with no Workspace to load, says no.
func TestEditPageNodeJudgesTheValueBeforeAnythingIsWritten(t *testing.T) {
	for name, e := range map[string]PageNodeEdit{
		"a gap that is not one": {Nav: "nav_notes", Path: []int{}, Key: "gap", Value: "enormous"},
		"a switch that is not":  {Nav: "nav_notes", Path: []int{1}, Key: "tone", Value: "maybe"},
		"two lines of words":    {Nav: "nav_notes", Path: []int{0}, Key: "text", Value: "a\nb"},
		"a property it has not": {Nav: "nav_notes", Path: []int{0}, Key: "gap", Value: "tight"},
	} {
		next, err := editPageNode([]byte(pageApp), e)
		var rej *RejectedError
		if next != nil || !errors.As(err, &rej) {
			t.Errorf("%s: next=%v err=%v", name, next != nil, err)
		}
	}
}

// P3 (route N4): a component moves one place among its siblings, taking its own comment and every line of its block with it; nothing else in the file changes.
func TestMovePageNodeSwapsTwoSiblingsAndTheirCommentsTravel(t *testing.T) {
	manifest, file := pageFixture(t)
	before, _ := os.ReadFile(file)

	changed, err := MovePageNode(manifest, PageNodeMove{Nav: "nav_notes", Path: []int{0}, By: 1})
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	got, _ := os.ReadFile(file)
	want := strings.Replace(string(before),
		"        # The heading a person reads first.\n        - static: subheading\n          text: Recent notes   # trailing comment\n        - static: paragraph\n          text: Nothing else on this page.\n",
		"        - static: paragraph\n          text: Nothing else on this page.\n        # The heading a person reads first.\n        - static: subheading\n          text: Recent notes   # trailing comment\n", 1)
	if string(got) != want {
		t.Fatalf("the blocks did not swap as they stand:\n%s", got)
	}
	if _, err := metadata.LoadApplication(manifest); err != nil {
		t.Fatalf("does not load after the move: %v", err)
	}
	// Moving the other way brings the file back.
	if _, err := MovePageNode(manifest, PageNodeMove{Nav: "nav_notes", Path: []int{1}, By: -1}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(file); string(got) != string(before) {
		t.Fatalf("moving back does not bring the file back:\n%s", got)
	}
}

// A move that has nowhere to go, or no component to move, is refused in words and writes nothing.
func TestMovePageNodeRefusesWhatCannotMoveAndWritesNothing(t *testing.T) {
	manifest, file := pageFixture(t)
	before, _ := os.ReadFile(file)
	for name, m := range map[string]PageNodeMove{
		"up from the first":   {Nav: "nav_notes", Path: []int{0}, By: -1},
		"down from the last":  {Nav: "nav_notes", Path: []int{1}, By: 1},
		"the root":            {Nav: "nav_notes", Path: []int{}, By: 1},
		"no such child":       {Nav: "nav_notes", Path: []int{9}, By: 1},
		"no such screen":      {Nav: "nav_missing", Path: []int{0}, By: 1},
		"more than one place": {Nav: "nav_notes", Path: []int{0}, By: 2},
		"no place at all":     {Nav: "nav_notes", Path: []int{0}, By: 0},
	} {
		_, err := MovePageNode(manifest, m)
		var rej *RejectedError
		if !errors.As(err, &rej) {
			t.Errorf("%s: want a RejectedError, got %v", name, err)
		}
		if got, _ := os.ReadFile(file); string(got) != string(before) {
			t.Errorf("%s: the file changed", name)
		}
	}
}

// With a third component after the pair, the block of the one moved down runs to where the third begins (a blank line between them goes with it) and the third stays where it is.
func TestMovePageNodeLeavesAThirdSiblingWhereItIs(t *testing.T) {
	src := strings.Replace(pageApp, "          text: Nothing else on this page.\n", "          text: Nothing else on this page.\n\n        - static: caption\n          text: Last words.\n", 1)
	next, err := movePageNode([]byte(src), PageNodeMove{Nav: "nav_notes", Path: []int{0}, By: 1})
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(src,
		"        # The heading a person reads first.\n        - static: subheading\n          text: Recent notes   # trailing comment\n        - static: paragraph\n          text: Nothing else on this page.\n\n",
		"        - static: paragraph\n          text: Nothing else on this page.\n\n        # The heading a person reads first.\n        - static: subheading\n          text: Recent notes   # trailing comment\n", 1)
	if string(next) != want {
		t.Fatalf("the third sibling moved or the pair did not swap:\n%s", next)
	}
}

// P4: a component is added at the end of a layout's children, written as the runtime's own vocabulary has it, and it is the only thing added to the file.
func TestAddPageNodeAppendsAComponentAfterTheLastChild(t *testing.T) {
	manifest, file := pageFixture(t)
	before, _ := os.ReadFile(file)
	changed, err := AddPageNode(manifest, PageNodeAdd{Nav: "nav_notes", Path: []int{}, Kind: "static", Type: "heading"})
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	got, _ := os.ReadFile(file)
	if want := string(before) + "        - static: heading\n          text: New heading\n"; string(got) != want {
		t.Fatalf("the heading is not the last child, one block, nothing else changed:\n%s", got)
	}
	loaded, err := metadata.LoadApplication(manifest)
	if err != nil {
		t.Fatalf("does not load after the add: %v", err)
	}
	app, _ := loaded.Workspace.ApplicationByID("app_notes")
	if n := len(app.AllNavigation[0].Page.Children); n != 3 {
		t.Fatalf("the page has %d children", n)
	}
}

func TestAddPageNodeRefusesWhatIsNotOfferedAndWritesNothing(t *testing.T) {
	manifest, file := pageFixture(t)
	before, _ := os.ReadFile(file)
	for name, a := range map[string]PageNodeAdd{
		"a link":                {Nav: "nav_notes", Path: []int{}, Kind: "static", Type: "link"},
		"a kind that is none":   {Nav: "nav_notes", Path: []int{}, Kind: "static", Type: "nonsense"},
		"inside a static":       {Nav: "nav_notes", Path: []int{0}, Kind: "static", Type: "heading"},
		"inside nothing":        {Nav: "nav_notes", Path: []int{9}, Kind: "static", Type: "heading"},
		"on no screen":          {Nav: "nav_missing", Path: []int{}, Kind: "static", Type: "heading"},
		"a layout with nothing": {Nav: "nav_notes", Path: []int{}, Kind: "layout", Type: "stack"},
	} {
		_, err := AddPageNode(manifest, a)
		var rej *RejectedError
		if !errors.As(err, &rej) {
			t.Errorf("%s: want a RejectedError, got %v", name, err)
		}
		if got, _ := os.ReadFile(file); string(got) != string(before) {
			t.Errorf("%s: the file changed", name)
		}
	}
}

// A component is removed with every line of its block and the comment above it; a layout is never left with no child, which the loader would refuse.
func TestRemovePageNodeTakesTheBlockAndItsCommentAndNeverEmptiesALayout(t *testing.T) {
	manifest, file := pageFixture(t)
	before, _ := os.ReadFile(file)
	if changed, err := RemovePageNode(manifest, PageNodeRemove{Nav: "nav_notes", Path: []int{0}}); err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	got, _ := os.ReadFile(file)
	want := strings.Replace(string(before), "        # The heading a person reads first.\n        - static: subheading\n          text: Recent notes   # trailing comment\n", "", 1)
	if string(got) != want {
		t.Fatalf("more or less than the one block went:\n%s", got)
	}
	if _, err := metadata.LoadApplication(manifest); err != nil {
		t.Fatalf("does not load after the removal: %v", err)
	}
	mid, _ := os.ReadFile(file)
	for name, r := range map[string]PageNodeRemove{
		"the last child of the layout": {Nav: "nav_notes", Path: []int{0}},
		"the page's own root":          {Nav: "nav_notes", Path: []int{}},
		"no such child":                {Nav: "nav_notes", Path: []int{4}},
	} {
		_, err := RemovePageNode(manifest, r)
		var rej *RejectedError
		if !errors.As(err, &rej) {
			t.Errorf("%s: want a RejectedError, got %v", name, err)
		}
	}
	if after, _ := os.ReadFile(file); string(after) != string(mid) {
		t.Error("a refused removal changed the file")
	}
	// The last of three goes without a trace of the others.
	src := strings.Replace(pageApp, "          text: Nothing else on this page.\n", "          text: Nothing else on this page.\n        - static: caption\n          text: Last words.\n", 1)
	next, err := removePageNode([]byte(src), PageNodeRemove{Nav: "nav_notes", Path: []int{2}})
	if err != nil {
		t.Fatal(err)
	}
	if string(next) != pageApp {
		t.Fatalf("removing the last child did not bring the page back:\n%s", next)
	}
}

// The text edit itself refuses to empty a place, with no Workspace to load; and a blank line that follows the removed block goes with it.
func TestRemovePageNodeJudgesTheTextAlone(t *testing.T) {
	one := strings.Replace(pageApp, "        - static: paragraph\n          text: Nothing else on this page.\n", "", 1)
	if next, err := removePageNode([]byte(one), PageNodeRemove{Nav: "nav_notes", Path: []int{0}}); next != nil || err == nil {
		t.Errorf("the only child was removed: err=%v", err)
	}
	src := strings.Replace(pageApp, "          text: Recent notes   # trailing comment\n", "          text: Recent notes   # trailing comment\n\n", 1)
	next, err := removePageNode([]byte(src), PageNodeRemove{Nav: "nav_notes", Path: []int{0}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(next), "\n\n") {
		t.Errorf("the blank line after the removed block stayed:\n%s", next)
	}
}
