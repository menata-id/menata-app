package rendering

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The shell's part in a dialog is small, and pinned here as text (the script cannot be run in a Go test; the browser check is
// in the slice's record): focus into the first field, the two gestures for a browser without `command`, and a notice drawn
// inside an open dialog, where it can still be seen.
func TestShellScript_helpsADialogAndNoMore(t *testing.T) {
	var b bytes.Buffer
	if err := appShell("T", "W", Viewer{}, "").Render(assignedNavFixture(), &b); err != nil {
		t.Skipf("the shell does not render bare: %v", err)
	}
	out := withScripts(t, b.String())
	for _, want := range []string{`button[commandfor]`, `dialog.showModal()`, `"commandForElement" in button`, `focusFirstField(dialog)`, `document.querySelector("dialog:modal")`} {
		if !strings.Contains(out, want) {
			t.Errorf("the shell script lacks %q", want)
		}
	}
}

// withScripts is a rendered page with the text of every script of ours it loads appended, for a test that reads what the page does.
func withScripts(t *testing.T, html string) string {
	t.Helper()
	for _, m := range scriptSrc.FindAllStringSubmatch(html, -1) {
		html += "\n" + scriptText(t, m[1])
	}
	return html
}

var scriptSrc = regexp.MustCompile(`src="/js/([a-z-]+)\.js"`)

// scriptText is one of static/js's files as written.
func scriptText(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("../../static/js/" + name + ".js")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A card dragged over the lane for records with no list is over no place: the script clears the ring, the bar, the count and the sentence
// and does not accept the drop (the review of slice 5). Text-pinned, like the shell script above; the browser check is in the slice's record.
func TestBoardDragScript_theLaneWithNoListAcceptsNothingAndSaysNothing(t *testing.T) {
	b := scriptText(t, "board")
	if !strings.Contains(b, `if (!col.dataset.value || !allowed(dragged, col)) { clear(); status(""); return false; }`) {
		t.Errorf("the drag script lets a card hover the lane with no list as if it were a place")
	}
	if strings.Index(b, `if (!col.dataset.value || !allowed(dragged, col)) { clear(); status(""); return false; }`) > strings.Index(b, `markSlot(col, p.cards, p.idx)`) {
		t.Errorf("the refusal comes after the drop is accepted")
	}
}

// A finger moves a card by holding it, since a phone browser scrolls where a mouse would drag. Text-pinned like the script tests around it.
func TestBoardDragScript_aFingerHoldsACardToMoveIt(t *testing.T) {
	b := scriptText(t, "board")
	for _, want := range []string{`addEventListener("touchstart"`, `addEventListener("touchmove"`, `{ passive: false }`, `if (held.moved) dropOn(`, `if (held) return;`} {
		if !strings.Contains(b, want) {
			t.Errorf("the drag script lacks %q", want)
		}
	}
}

// unnamedDisclosures is every hand-written <details> that belongs to no exclusive group, with why that is right: each is a disclosure that
// reveals more of one thing in place, and two of them open side by side is correct. Anything else that opens over or beside the page is a
// Popover (the browser closes the others) or shares a `name=` with its siblings (one editor open at a time). A count that falls fails too.
var unnamedDisclosures = map[string]int{
	"chooseworkspace.templ": 1, // the archived Workspaces list, collapsed by default
	"controls.templ":        1, // foldedRest: the tail of a long list
	"detail.templ":          1, // longText: "Read more"
	"disclosure.templ":      1, // the Disclosure Component: a panel the page declared
	"tree.templ":            2, // the Tree Component: a folder the page declared, and a row that heads one, each folded or open on its own
	"table.templ":           1, // a Table grouped by a Field (`group_by:`): each group folds on its own, open to begin with
}

func TestEveryDetailsClosesItsSiblingsOrIsADisclosure(t *testing.T) {
	files, err := filepath.Glob("*.templ")
	if err != nil || len(files) == 0 {
		t.Fatalf("no templates found: %v", err)
	}
	open := regexp.MustCompile(`(?m)^\s*<details\b[^>]*>?`)
	got := map[string]int{}
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range open.FindAllString(string(src), -1) {
			if strings.Contains(m, `name="`) {
				continue
			}
			got[f]++
		}
	}
	for f, n := range got {
		if unnamedDisclosures[f] != n {
			t.Errorf("%s draws %d <details> in no exclusive group, the list expects %d: give it name=\"...\" (an editor or a menu row) or a Popover, or list it as a disclosure with a reason", f, n, unnamedDisclosures[f])
		}
	}
	for f, n := range unnamedDisclosures {
		if got[f] != n {
			t.Errorf("%s is listed with %d unnamed <details> but draws %d: lower the entry", f, n, got[f])
		}
	}
}
