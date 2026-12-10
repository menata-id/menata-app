package installer

import (
	"os"
	"strings"
	"testing"
)

// N6: a menu item is put in a group, moved to another and taken out of it, each as one line of the file with every other line as it was.
func TestEditNavGroupSetsChangesAndRemovesOneLine(t *testing.T) {
	manifest, file := pageFixture(t)
	before, _ := os.ReadFile(file)
	if changed, err := EditNavGroup(manifest, NavGroupEdit{Nav: "nav_notes", Group: "Reports"}); err != nil || !changed {
		t.Fatalf("set: %v %v", changed, err)
	}
	got, _ := os.ReadFile(file)
	if !strings.Contains(string(got), "    group: Reports\n") {
		t.Fatalf("no group line:\n%s", got)
	}
	if strings.Count(string(got), "\n") != strings.Count(string(before), "\n")+1 {
		t.Fatalf("more than one line was added:\n%s", got)
	}
	if changed, _ := EditNavGroup(manifest, NavGroupEdit{Nav: "nav_notes", Group: "Reports"}); changed {
		t.Error("the same group again changed the file")
	}
	if _, err := EditNavGroup(manifest, NavGroupEdit{Nav: "nav_notes", Group: "Other things"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(file); !strings.Contains(string(got), "    group: Other things\n") || strings.Contains(string(got), "Reports") {
		t.Fatalf("not changed in place:\n%s", got)
	}
	if _, err := EditNavGroup(manifest, NavGroupEdit{Nav: "nav_notes"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(file); string(got) != string(before) {
		t.Fatalf("taking the group off did not give back the file:\n%s", got)
	}
	if changed, err := EditNavGroup(manifest, NavGroupEdit{Nav: "nav_notes"}); err != nil || changed {
		t.Errorf("no group, none asked: %v %v", changed, err)
	}
}

func TestEditNavGroupRefusesWhatNoItemCouldHoldAndWritesNothing(t *testing.T) {
	manifest, file := pageFixture(t)
	before, _ := os.ReadFile(file)
	for name, e := range map[string]NavGroupEdit{
		"an item that is not there": {Nav: "nav_nobody", Group: "X"},
		"two lines":                 {Nav: "nav_notes", Group: "a\nb"},
		"a very long name":          {Nav: "nav_notes", Group: strings.Repeat("x", 61)},
	} {
		if _, err := EditNavGroup(manifest, e); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if after, _ := os.ReadFile(file); string(after) != string(before) {
		t.Fatal("a refused edit wrote the file")
	}
}

func TestEditNavGroupTrimsTheNameItWrites(t *testing.T) {
	got, err := editNavGroup([]byte("id: app_x\nnavigation:\n  - id: nav_a\n    label: A\n    route: /pages/nav_a\n"), NavGroupEdit{Nav: "nav_a", Group: "  Spaced  "})
	if err != nil || !strings.Contains(string(got), "    group: Spaced\n") {
		t.Fatalf("%v\n%s", err, got)
	}
}
