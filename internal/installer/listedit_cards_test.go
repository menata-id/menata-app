package installer

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"menata.app/internal/metadata"
)

// cardsApp is the Notes application with its list drawn as cards (a Collection whose row is one link to the record) instead of a Table.
const cardsApp = `# The Notes application. A comment the edit must not lose.
id: app_notes
name: Notes
machines: [mch_note]
navigation:
  - id: nav_notes
    label: Notes
    title: Notes
    route: /pages/nav_notes
    page:
      layout: stack
      gap: default
      children:
        - component: Collection
          gap: tight
          divided: true
          empty: Nothing yet.
          binding: { dataset: ds_open_notes, rows: records }
          children:
            - layout: row
              gap: default
              children:
                - static: link
                  from: { text: title, href: record }
`

func cardsFixture(t *testing.T) (manifest, appFile, machineFile string) {
	t.Helper()
	manifest, _ = editFixture(t)
	dir := filepath.Dir(manifest)
	appFile = filepath.Join(dir, "acme", "applications", "notes.yaml")
	machineFile = filepath.Join(dir, "acme", "note.yaml")
	b, err := os.ReadFile(machineFile)
	if err != nil {
		t.Fatal(err)
	}
	// the Machine projects a title, which the row's link reads
	if err := os.WriteFile(machineFile, []byte(strings.Replace(string(b), "datasets:\n", "card_fields:\n  - { role: title, field: fld_t }\ndatasets:\n", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(appFile, []byte(cardsApp+homeScreen), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := metadata.LoadApplication(manifest); err != nil {
		t.Fatalf("the cards fixture does not load: %v", err)
	}
	return manifest, appFile, machineFile
}

// A list drawn as cards takes the link to the whole list as a list drawn as a Table does: the same three lines after it, the same words again change nothing, and taking it away gives
// back the bytes the file had.
func TestAListDrawnAsCardsTakesTheSeeAllLink(t *testing.T) {
	manifest, appFile, _ := cardsFixture(t)
	before, _ := os.ReadFile(appFile)
	// the link goes after the Collection, which is the first item of the page's block list, before the second screen
	at := strings.Index(string(before), "  - id: nav_summary")
	want := string(before[:at]) + seeAllLines + string(before[at:])
	if changed, err := EditList(manifest, ListEdit{Dataset: "ds_open_notes", SeeAll: &SeeAllEdit{Text: "See all notes"}}); err != nil || !changed {
		t.Fatalf("adding the link: changed=%v err=%v", changed, err)
	}
	if got, _ := os.ReadFile(appFile); string(got) != want {
		t.Errorf("the link is not the three lines after the cards: %s", firstDiff(string(got), want))
	}
	if changed, err := EditList(manifest, ListEdit{Dataset: "ds_open_notes", SeeAll: &SeeAllEdit{Text: "See all notes"}}); err != nil || changed {
		t.Errorf("the same words again: changed=%v err=%v", changed, err)
	}
	if changed, err := EditList(manifest, ListEdit{Dataset: "ds_open_notes", SeeAll: &SeeAllEdit{Remove: true}}); err != nil || !changed {
		t.Fatalf("taking it away: changed=%v err=%v", changed, err)
	}
	if got, _ := os.ReadFile(appFile); string(got) != string(before) {
		t.Errorf("taking the link away did not give back the file: %s", firstDiff(string(got), string(before)))
	}
}

// What a Table has and cards do not -- columns, buttons on each row, a small Table on another screen -- is refused in words that say the list is drawn as cards, and writes nothing.
// What lives in the Dataset (the rows, the order) and what is made of it (a figure) work for cards as for a Table.
func TestAListDrawnAsCardsRefusesWhatNeedsColumnsAndTakesWhatLivesInTheDataset(t *testing.T) {
	manifest, appFile, machineFile := cardsFixture(t)
	appBefore, _ := os.ReadFile(appFile)
	machineBefore, _ := os.ReadFile(machineFile)
	for name, e := range map[string]ListEdit{
		"columns":     {Dataset: "ds_open_notes", Columns: []int{0}},
		"row buttons": {Dataset: "ds_open_notes", RowActions: []RowActionEdit{{Delete: true}}},
		"a place":     place(PlaceEdit{Screen: "nav_summary", Label: "Latest notes", Rows: 5}),
	} {
		var rej *RejectedError
		_, err := EditList(manifest, e)
		if !errors.As(err, &rej) || !strings.Contains(err.Error(), "cards") {
			t.Errorf("%s: %v, want a refusal that says the list is drawn as cards", name, err)
		}
	}
	if a, _ := os.ReadFile(appFile); string(a) != string(appBefore) {
		t.Error("a refused edit changed the screen")
	}
	if m, _ := os.ReadFile(machineFile); string(m) != string(machineBefore) {
		t.Error("a refused edit changed the Machine")
	}

	n := 7
	if changed, err := EditList(manifest, ListEdit{Dataset: "ds_open_notes", Limit: &n}); err != nil || !changed {
		t.Fatalf("a number of rows: changed=%v err=%v", changed, err)
	}
	if changed, err := EditList(manifest, figure(MetricEdit{Screen: "nav_summary", Label: "Open notes"})); err != nil || !changed {
		t.Fatalf("a figure of the cards: changed=%v err=%v", changed, err)
	}
	if _, err := metadata.LoadApplication(manifest); err != nil {
		t.Fatalf("the Workspace does not load: %v", err)
	}
}

// Two lists over one Dataset leave no way to say which is meant; so does a see-all link that is not right after the cards.
func TestTwoCardListsOverOneDatasetAreNotGuessedBetween(t *testing.T) {
	manifest, appFile, _ := cardsFixture(t)
	b, _ := os.ReadFile(appFile)
	twice := strings.Replace(string(b), "                  from: { text: title, href: record }\n", "                  from: { text: title, href: record }\n"+
		"        - component: Collection\n          binding: { dataset: ds_open_notes, rows: records }\n          children:\n            - layout: row\n              children:\n                - static: link\n                  from: { text: title, href: record }\n", 1)
	if err := os.WriteFile(appFile, []byte(twice), 0o644); err != nil {
		t.Fatal(err)
	}
	var rej *RejectedError
	if _, err := EditList(manifest, ListEdit{Dataset: "ds_open_notes", SeeAll: &SeeAllEdit{Text: "All"}}); !errors.As(err, &rej) || !strings.Contains(err.Error(), "not clear") {
		t.Errorf("two lists: %v, want a refusal that says which is not clear", err)
	}
}

// A Table stays the list where cards draw the same Dataset too: the link goes after the Table and the cards are left as they are.
func TestATableStaysTheListWhereCardsAlsoDrawTheDataset(t *testing.T) {
	manifest, appFile := tableFixture(t)
	b, _ := os.ReadFile(appFile)
	extra := "  - id: nav_cards\n    label: Cards\n    title: Cards\n    route: /pages/nav_cards\n    page:\n      layout: stack\n      gap: default\n      children:\n        - component: Collection\n          gap: tight\n          binding: { dataset: ds_open_notes, rows: records }\n          children:\n            - layout: row\n              children:\n                - static: caption\n                  text: A note\n"
	if err := os.WriteFile(appFile, append(b, []byte(extra)...), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := metadata.LoadApplication(manifest); err != nil {
		t.Fatalf("the fixture does not load: %v", err)
	}
	if changed, err := EditList(manifest, ListEdit{Dataset: "ds_open_notes", SeeAll: &SeeAllEdit{Text: "See all notes"}}); err != nil || !changed {
		t.Fatalf("adding the link: changed=%v err=%v", changed, err)
	}
	got, _ := os.ReadFile(appFile)
	if want := string(b) + seeAllLines + extra; string(got) != want {
		t.Errorf("the link is not after the Table: %s", firstDiff(string(got), want))
	}
}

// Only a node that draws the Dataset's records is the list: the same component over its dimension or its total is a figure of it, not the list.
func TestOnlyANodeDrawingTheRecordsIsTheList(t *testing.T) {
	var root yaml.Node
	src := "- component: Collection\n  binding: { dataset: ds_x, rows: dimension }\n- component: Collection\n  binding: { dataset: ds_x, rows: records }\n- component: Table\n  binding: { dataset: ds_x, rows: total }\n- component: Collection\n  binding: { dataset: ds_x }\n- component: Collection\n  binding: { dataset: ds_y, rows: records }\n"
	if err := yaml.Unmarshal([]byte(src), &root); err != nil {
		t.Fatal(err)
	}
	if got := len(collectionNodes(&root, "ds_x")); got != 2 {
		t.Errorf("the Collections that draw ds_x's records: %d, want 2 (the one over records and the one that names no rows)", got)
	}
	if got := len(tableNodes(&root, "ds_x")); got != 0 {
		t.Errorf("a Table over a total is taken for the list: %d", got)
	}
}
