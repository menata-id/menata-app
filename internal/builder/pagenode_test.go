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
