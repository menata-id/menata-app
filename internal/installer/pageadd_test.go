package installer

import (
	"os"
	"strings"
	"testing"

	"menata.app/internal/metadata"
)

// U05: a new page is a navigation item written after the last one, with a page that loads (a placeholder paragraph, because a place with nothing in it does not),
// and every other line of the file is as it was.
func TestAddPageWritesOneNavigationItemAndTouchesNothingElse(t *testing.T) {
	manifest, file := pageFixture(t)
	before, _ := os.ReadFile(file)
	id, err := AddPage(manifest, PageAdd{App: "app_notes", Label: "Rejected Documents", Title: "Documents we sent back", Description: "Each with its reason", Icon: "inbox"})
	if err != nil {
		t.Fatal(err)
	}
	if id != "nav_rejected_documents" {
		t.Errorf("id = %q", id)
	}
	got, _ := os.ReadFile(file)
	if !strings.HasPrefix(string(got), string(before)) {
		t.Fatalf("the file changed before its end:\n%s", got)
	}
	for _, want := range []string{"  - id: nav_rejected_documents\n", "    label: Rejected Documents\n", "    route: /pages/nav_rejected_documents\n", "    title: Documents we sent back\n", "    description: Each with its reason\n", "    icon: inbox\n", "    page:\n      layout: stack\n"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("the item lacks %q:\n%s", want, got)
		}
	}
	if _, err := metadata.LoadApplication(manifest); err != nil {
		t.Fatalf("does not load: %v", err)
	}
	// The same name again is a different screen with its own id, never the first one overwritten.
	id2, err := AddPage(manifest, PageAdd{App: "app_notes", Label: "Rejected Documents"})
	if err != nil || id2 == id {
		t.Fatalf("second page: id %q err %v", id2, err)
	}
}

func TestAddPageRefusesWhatNoPageCouldBeAndWritesNothing(t *testing.T) {
	manifest, file := pageFixture(t)
	before, _ := os.ReadFile(file)
	for name, a := range map[string]PageAdd{
		"no name":             {App: "app_notes"},
		"a name of two lines": {App: "app_notes", Label: "a\nb"},
		"an icon not drawn":   {App: "app_notes", Label: "X", Icon: "not-an-icon"},
		"an unknown role":     {App: "app_notes", Label: "X", VisibleTo: []string{"nobody-has-this"}},
		"another application": {App: "app_other", Label: "X"},
	} {
		_, err := AddPage(manifest, a)
		if err == nil {
			t.Errorf("%s: accepted", name)
		} else if name == "an icon not drawn" && !strings.Contains(err.Error(), "not an icon") {
			t.Errorf("an icon not drawn is refused for another reason: %v", err)
		} else if name == "a name of two lines" && !strings.Contains(err.Error(), "one line") {
			t.Errorf("a name of two lines is refused for another reason than being two lines: %v", err)
		}
	}
	if after, _ := os.ReadFile(file); string(after) != string(before) {
		t.Fatal("a refused page changed the file")
	}
}

func TestAddPageMayLeaveTheMenuAndNameWhoSeesIt(t *testing.T) {
	manifest, file := pageFixture(t)
	if _, err := AddPage(manifest, PageAdd{App: "app_notes", Label: "Hidden", NotInMenu: true}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(file); !strings.Contains(string(got), "    in_menu: false\n") {
		t.Fatalf("not out of the menu:\n%s", got)
	}
}

// The menu is not always the last thing in the file: the item goes after the last one and before whatever follows, at the indentation the others have.
func TestAddPageGoesAfterTheLastItemAndBeforeWhatFollowsIt(t *testing.T) {
	src := "id: app_x\nname: X\nnavigation:\n  - id: nav_a\n    label: A\n    route: /pages/nav_a\n    page:\n      layout: stack\n      children:\n        - static: paragraph\n          text: Hi\n# next\ninactive: false\n"
	got, id, err := addPage([]byte(src), PageAdd{App: "app_x", Label: "B"}, map[string]bool{"nav_a": true})
	if err != nil || id != "nav_b" {
		t.Fatalf("%q %v", id, err)
	}
	i, j, k := strings.Index(string(got), "nav_a"), strings.Index(string(got), "  - id: nav_b\n"), strings.Index(string(got), "# next")
	if !(i < j && j < k) {
		t.Fatalf("not between the last item and what follows:\n%s", got)
	}
	_, id2, _ := addPage([]byte(src), PageAdd{App: "app_x", Label: "A"}, map[string]bool{"nav_a": true})
	if id2 != "nav_a_2" {
		t.Errorf("a taken id was reused: %q", id2)
	}
	if _, id3, _ := addPage([]byte(src), PageAdd{App: "app_x", Label: "???"}, nil); id3 != "nav_page" {
		t.Errorf("a name with no words: %q", id3)
	}
}

func TestAddPageTrimsTheNameItWrites(t *testing.T) {
	got, _, err := addPage([]byte("id: app_x\nnavigation:\n  - id: nav_a\n    label: A\n    route: /pages/nav_a\n"), PageAdd{App: "app_x", Label: "  Spaced  "}, nil)
	if err != nil || !strings.Contains(string(got), "    label: Spaced\n") {
		t.Fatalf("%v\n%s", err, got)
	}
}
