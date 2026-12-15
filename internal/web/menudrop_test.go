package web

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"menata.app/internal/aiassist"
)

// N6 (U03 "Susunan menu", "Seret untuk mengurutkan dan menyarangkan"): where a dragged menu item lands is worked out from the staged list, one level of nesting only.
func TestMenuDropSaysWhereTheItemLands(t *testing.T) {
	list := []aiassist.GeneratedMenuItem{{ID: "a"}, {ID: "b"}, {ID: "c", Parent: "b"}, {ID: "d"}}
	cases := []struct {
		name, item, to, place string
		position              int
		parent                string
		refused               bool
	}{
		{"before a later item", "a", "d", "before", 3, "", false},
		{"before an earlier item", "d", "a", "before", 1, "", false},
		{"after a top item with children lands after its children", "a", "b", "after", 3, "", false},
		{"into an item is last among its children", "d", "b", "into", 4, "b", false},
		{"before a child joins its parent", "d", "c", "before", 3, "b", false},
		{"after a child joins its parent", "d", "c", "after", 4, "b", false},
		{"an item with children cannot be nested", "b", "a", "into", 0, "", true},
		{"nothing nests under a child", "d", "c", "into", 0, "", true},
		{"an item is not dropped on itself", "a", "a", "before", 0, "", true},
		{"an item is not nested under its own child", "b", "c", "before", 0, "", true},
		{"unknown place", "a", "d", "beside", 0, "", true},
		{"unknown target", "a", "zz", "before", 0, "", true},
	}
	for _, c := range cases {
		position, parent, err := menuDrop(list, c.item, c.to, c.place)
		if (err != nil) != c.refused {
			t.Errorf("%s: error %v, refused want %v", c.name, err, c.refused)
			continue
		}
		if err == nil && (position != c.position || parent != c.parent) {
			t.Errorf("%s: position %d parent %q, want %d %q", c.name, position, parent, c.position, c.parent)
		}
	}
}

// Dropping a row on a group's heading puts the item in that group, at the top level, after the group's last item.
func TestMenuDropOnAGroupHeading(t *testing.T) {
	list := []aiassist.GeneratedMenuItem{{ID: "a"}, {ID: "g1"}, {ID: "b"}, {ID: "g2"}}
	groups := map[string]string{"g1": "Reports", "g2": "Reports"}
	position, parent, err := menuDropInGroup(list, "a", "Reports", func(id string) string { return groups[id] })
	if err != nil || position != 4 || parent != "" {
		t.Errorf("position %d parent %q error %v, want 4 and none: after the group's last item, counted once the item has left its place", position, parent, err)
	}
	if _, _, err := menuDropInGroup(list, "a", "Nowhere", func(id string) string { return groups[id] }); err == nil {
		t.Error("a heading no item sits under was accepted")
	}
}

func TestDroppingAMenuItemIsADraftChangeThatPublishWrites(t *testing.T) {
	s := newInstallTestSetup(t, "bdrop")
	app := "app_document_tracking"
	file := filepath.Join(filepath.Dir(s.manifestPath), s.slug, "applications", "tracking.yaml")
	read := func() string { b, _ := os.ReadFile(file); return string(b) }
	first := "nav_document_tracking"
	if code := s.postTo(t, "/runtime-actions/add_menu_item?record="+url.QueryEscape(app+"/navigation"), url.Values{"label": {"Everything"}, "machine": {"mch_document"}}).Code; code != http.StatusSeeOther {
		t.Fatalf("adding an item: %d", code)
	}
	if code := s.postTo(t, "/runtime-actions/publish_draft?record="+app, url.Values{}).Code; code != http.StatusSeeOther {
		t.Fatalf("publishing: %d", code)
	}
	s.reloadWorkspace(t)
	text := read()
	i := strings.Index(text, "label: Everything")
	idLine := text[strings.LastIndex(text[:i], "id: "):i]
	second := strings.TrimSpace(strings.TrimPrefix(strings.Split(idLine, "\n")[0], "id: "))
	drop := func(item, to, place string) int {
		return s.postTo(t, "/runtime-actions/move_menu_item?record="+url.QueryEscape(app+"/navigation/"+item), url.Values{"onto": {"item:" + to}, "place": {place}}).Code
	}
	before := read()
	if code := drop(second, first, "into"); code != http.StatusSeeOther {
		t.Fatalf("staging a drop: %d", code)
	}
	if read() != before {
		t.Fatal("staging a drop wrote the file")
	}
	if code := s.postTo(t, "/runtime-actions/publish_draft?record="+app, url.Values{}).Code; code != http.StatusSeeOther {
		t.Fatalf("publishing: %d", code)
	}
	if !strings.Contains(read(), "parent: "+first) {
		t.Fatalf("the drop is not in the file:\n%s", read())
	}
	s.reloadWorkspace(t)
	if code := drop(first, second, "into"); code < 400 {
		t.Errorf("an item with a child was nested: %d", code)
	}
}

// The Menu section's tree is the arrangement: an entry is picked up and takes a drop, a group's heading takes one, and nothing else in the tree does.
func TestTheMenuSectionsRowsAreMovableAndAGroupsHeadingTakesADrop(t *testing.T) {
	s := newInstallTestSetup(t, "bdroprows")
	app := "app_document_tracking"
	item := app + "/navigation/nav_document_tracking"
	if code := s.postTo(t, "/runtime-actions/edit_menu_item?record="+url.QueryEscape(item), url.Values{"label": {"Documents"}, "position": {"1"}, "group": {"Reports"}}).Code; code != http.StatusSeeOther {
		t.Fatalf("staging a group: %d", code)
	}
	if code := s.postTo(t, "/runtime-actions/publish_draft?record="+app, url.Values{}).Code; code != http.StatusSeeOther {
		t.Fatalf("publishing: %d", code)
	}
	s.reloadWorkspace(t)
	menu := s.getAs(t, "/builder/"+app+"?node="+url.QueryEscape(app+"/sections/menu")).Body.String()
	for _, want := range []string{`data-tree-onto="group:Reports"`, `data-tree-onto="item:nav_document_tracking"`, `data-tree-move="/runtime-actions/move_menu_item?record=`, "menataTreeMove"} {
		if !strings.Contains(menu, want) {
			t.Errorf("the menu's tree lacks %q", want)
		}
	}
	if !strings.Contains(menu, "bottom bar on a phone") {
		t.Errorf("the arrangement does not say which items are the bar at the bottom of a phone")
	}
	if other := s.getAs(t, "/builder/"+app).Body.String(); strings.Contains(other, "data-tree-move") || strings.Contains(other, "menataTreeMove") {
		t.Errorf("a tree that is not showing the menu's arrangement carries the drag")
	}
}

func TestPluralTakesIesAfterAConsonantY(t *testing.T) {
	for n, want := range map[string]string{"entry": "4 entries", "screen": "4 screens", "day": "4 days", "key": "4 keys"} {
		if got := plural2(4, n); got != want {
			t.Errorf("%s: %q, want %q", n, got, want)
		}
	}
	if plural2(1, "entry") != "1 entry" {
		t.Error("one entry")
	}
}

// A menu is drawn by priority, so the list shows that order, and a drop is placed in it: a menu whose declared order is not the drawn order is still written out
// the way it was seen with the item put where it was dropped.
func TestTheArrangementIsTheOrderTheMenuIsDrawnIn(t *testing.T) {
	s := newInstallTestSetup(t, "bdroporder")
	app := "app_document_tracking"
	file := filepath.Join(filepath.Dir(s.manifestPath), s.slug, "applications", "tracking.yaml")
	first := "nav_document_tracking"
	if code := s.postTo(t, "/runtime-actions/add_menu_item?record="+url.QueryEscape(app+"/navigation"), url.Values{"label": {"Everything"}, "machine": {"mch_document"}}).Code; code != http.StatusSeeOther {
		t.Fatalf("adding an item: %d", code)
	}
	if code := s.postTo(t, "/runtime-actions/publish_draft?record="+app, url.Values{}).Code; code != http.StatusSeeOther {
		t.Fatalf("publishing: %d", code)
	}
	b, _ := os.ReadFile(file)
	text := string(b)
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if strings.HasSuffix(line, "label: Everything") {
			lines[i] = line + "\n" + strings.TrimSuffix(line, "label: Everything") + "priority: 1"
		}
	}
	for i, line := range lines {
		if strings.HasSuffix(line, "label: Documents") {
			lines[i] = line + "\n" + strings.TrimSuffix(line, "label: Documents") + "priority: 2"
			break
		}
	}
	if err := os.WriteFile(file, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	s.reloadWorkspace(t)
	idEverything := first + "_document"
	rows := func() []string {
		page := s.getAs(t, "/builder/"+app+"?node="+url.QueryEscape(app+"/sections/menu")).Body.String()
		i, j := strings.Index(page, `data-tree-onto="item:`+first+`"`), strings.Index(page, `data-tree-onto="item:`+idEverything+`"`)
		if i < 0 || j < 0 {
			t.Fatalf("the list lacks an item (%d, %d)", i, j)
		}
		if j < i {
			return []string{idEverything, first}
		}
		return []string{first, idEverything}
	}
	if got := rows(); got[0] != idEverything {
		t.Fatalf("the list is not in the order the menu is drawn: %v", got)
	}
	if r := s.postTo(t, "/runtime-actions/move_menu_item?record="+url.QueryEscape(app+"/navigation/"+idEverything), url.Values{"onto": {"item:" + first}, "place": {"after"}}); r.Code != http.StatusSeeOther {
		t.Fatalf("staging a drop: %d %s", r.Code, r.Body.String())
	}
	if r := s.postTo(t, "/runtime-actions/publish_draft?record="+app, url.Values{}); r.Code != http.StatusSeeOther {
		t.Fatalf("publishing: %d %s", r.Code, r.Body.String())
	}
	s.reloadWorkspace(t)
	if got := rows(); got[0] != first {
		t.Errorf("after the drop the menu is drawn %v, not the item first", got)
	}
}
