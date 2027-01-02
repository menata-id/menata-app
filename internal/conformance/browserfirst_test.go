package conformance

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Where the browser has a facility, the runtime uses it and does not write its own (docs/contributing/client-scripts.md, "The browser
// first"). Closing on Escape or on a tap outside, opening one menu at a time, keeping focus inside a dialog and dimming the
// page are what `popover` and `<dialog>` do; the shell once did each by hand, and each copy behaved a little differently.
//
// What this reads: our scripts for the marks of such a copy, and our templates for a hand-drawn full-screen shade. It cannot
// tell a copy written some other way, and it does not judge one: a listed use says why the browser has no facility for it.
var ownDismissal = map[string]struct {
	count  int
	reason string
}{
	"board.js":         {4, "a card's editor is a <details> that edits in place: its close mark and Escape close it; Escape also cancels a card lifted with the keyboard"},
	"calendar-move.js": {2, "Escape cancels a card lifted with the keyboard: a gesture in progress, which no browser facility knows of"},
}

var dismissalMark = regexp.MustCompile(`"Escape"|\.open = (?:false|true)|\.contains\(e\.target\)|window\.(?:confirm|alert)\(`)

func TestTheBrowsersOwnDismissalIsNotWrittenAgain(t *testing.T) {
	scripts, err := filepath.Glob(filepath.Join(repoRoot(), "static", "js", "*.js"))
	if err != nil || len(scripts) == 0 {
		t.Fatalf("no script found (err %v)", err)
	}
	seen := map[string]bool{}
	for _, path := range scripts {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		name := filepath.Base(path)
		seen[name] = true
		if got, want := len(dismissalMark.FindAll(src, -1)), ownDismissal[name].count; got != want {
			t.Errorf("static/js/%s closes or opens something by hand %d time(s), recorded %d: use `popover` (a menu) or `<dialog>` "+
				"(a form), which the browser closes itself; if it has no facility for this, record it with its reason", name, got, want)
		}
	}
	for name := range ownDismissal {
		if !seen[name] {
			t.Errorf("ownDismissal lists %s, which is gone", name)
		}
	}
	for name, src := range renderingTemplSources(t) {
		if strings.Contains(stripTemplComments(src), "fixed inset-0") {
			t.Errorf("%s draws its own full-screen shade: a `<dialog>` or a `popover` brings its `::backdrop`, and with it an inert page", name)
		}
	}
}

// A script is one closed function: nothing it declares is a global another file can lean on or overwrite.
func TestEveryScriptKeepsItsNamesToItself(t *testing.T) {
	scripts, err := filepath.Glob(filepath.Join(repoRoot(), "static", "js", "*.js"))
	if err != nil || len(scripts) == 0 {
		t.Fatalf("no script found (err %v)", err)
	}
	for _, path := range scripts {
		// pwa.js is one statement that declares nothing.
		if filepath.Base(path) == "pwa.js" {
			continue
		}
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		first := ""
		for _, line := range strings.Split(string(src), "\n") {
			if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "//") {
				first = line
				break
			}
		}
		if first != "(function () {" {
			t.Errorf("static/js/%s starts with %q: wrap it in (function () { ... })(); so it adds no global", filepath.Base(path), first)
		}
	}
}
