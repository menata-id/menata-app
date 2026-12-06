package aiassist

import (
	"slices"
	"strings"
	"testing"

	"menata.app/internal/domain"
)

func cardsMachine() map[string]*domain.Machine {
	return map[string]*domain.Machine{"mch_note": {ID: "mch_note", Name: "Note", Fields: []domain.Field{{ID: "fld_t", Name: "Title"}},
		Datasets: []domain.Dataset{{ID: "ds_a"}, {ID: "ds_b"}}}}
}

func collection(dataset, rows string) domain.PageNode {
	return domain.PageNode{Kind: "component", Type: string(domain.ComponentCollection), Binding: &domain.PageBinding{Dataset: dataset, Rows: rows}}
}

// The list a screen draws is its Table; with no Table it is its cards, when it draws exactly one list of cards over a Dataset of a Machine. Several lists of cards leave no way to
// say which is meant, so they are none, and a Collection over a dimension is not a list of records.
func TestTheListAScreenDrawsIsItsTableElseItsOneListOfCards(t *testing.T) {
	machines := cardsMachine()
	table := domain.PageNode{Kind: "component", Type: string(domain.ComponentTable), Binding: &domain.PageBinding{Dataset: "ds_b", Rows: "records"}}
	for name, c := range map[string]struct {
		page    domain.PageNode
		dataset string
		cards   bool
		many    int
	}{
		"one list of cards":              {domain.PageNode{Kind: "layout", Type: "stack", Children: []domain.PageNode{collection("ds_a", "records")}}, "ds_a", true, 0},
		"a Table beside cards":           {domain.PageNode{Kind: "layout", Type: "stack", Children: []domain.PageNode{collection("ds_a", "records"), table}}, "ds_b", false, 0},
		"two lists of cards":             {domain.PageNode{Kind: "layout", Type: "stack", Children: []domain.PageNode{collection("ds_a", "records"), collection("ds_b", "records")}}, "", false, 2},
		"cards over a dimension":         {domain.PageNode{Kind: "layout", Type: "stack", Children: []domain.PageNode{collection("ds_a", "dimension")}}, "", false, 0},
		"cards over a Dataset of no one": {domain.PageNode{Kind: "layout", Type: "stack", Children: []domain.PageNode{collection("ds_zzz", "records")}}, "", false, 0},
	} {
		got := DrawnListOf(&c.page, machines)
		if got.Dataset != c.dataset || got.Cards != c.cards || got.Many != c.many {
			t.Errorf("%s: dataset=%q cards=%v many=%d, want %q %v %d", name, got.Dataset, got.Cards, got.Many, c.dataset, c.cards, c.many)
		}
	}
}

// For cards a wish about what a Table has is refused in words that say so, however it came (the form sends an empty columns box, which asks for nothing); what lives in the Dataset
// and the link to the whole list are resolved as for a Table.
func TestAWishAboutAListOfCardsRefusesWhatNeedsColumns(t *testing.T) {
	machine := cardsMachine()["mch_note"]
	cards := ListEditContext{Cards: true, ListItem: "nav_a", ListName: "Notes", Screens: []ScreenOption{{ID: "nav_a", Label: "Notes"}, {ID: "nav_b", Label: "Summary"}}}
	one := 1
	for name, g := range map[string]GeneratedListEdit{
		"columns":      {Columns: []string{"Title"}},
		"a button":     {AddActions: []string{"Delete"}},
		"a place":      {PlaceOn: &GeneratedPlace{Screen: "Summary", Words: "Latest"}},
		"a button off": {RemoveActions: []string{"Delete"}},
	} {
		if _, refusal := ResolveListEdit(g, machine, "ds_a", nil, cards); refusal == nil || !strings.Contains(refusal.Message, "cards") {
			t.Errorf("%s: %v, want a refusal that says the list is cards", name, refusal)
		}
	}
	e, refusal := ResolveListEdit(GeneratedListEdit{Columns: []string{"", " "}, Limit: &one, SeeAll: "All notes"}, machine, "ds_a", nil, cards)
	if refusal != nil || e.Limit == nil || e.SeeAll == nil || e.Columns != nil {
		t.Errorf("a blank columns box with a limit and a link: %+v %v", e, refusal)
	}
	if _, refusal := ResolveListEdit(GeneratedListEdit{ShowFigure: &GeneratedFigure{Screen: "Summary", Label: "Notes"}}, machine, "ds_a", nil, cards); refusal != nil {
		t.Errorf("a figure of cards: %v", refusal)
	}
	if !slices.Equal(RowActionsOf(&domain.PageNode{Kind: "component", Type: string(domain.ComponentCollection), Children: []domain.PageNode{{Type: string(domain.ComponentButton), Binding: &domain.PageBinding{Write: domain.PageWriteDelete}}}}, machine), nil) {
		t.Error("a button inside a row of cards is drawn on a card, not on a Table's row: it is not a row button")
	}
}

func cardListState() ExistingState {
	st := listEditState()
	app := st.Applications["app_x"]
	cards := &domain.PageNode{Kind: "layout", Type: "stack", Children: []domain.PageNode{collection("ds_listing", "records")}}
	app.Navigation = append(app.Navigation, ExistingNavItem{ID: "nav_cards", Label: "Cards", Page: cards},
		ExistingNavItem{ID: "nav_two", Label: "Two", Page: &domain.PageNode{Kind: "layout", Type: "stack", Children: []domain.PageNode{collection("ds_listing", "records"), collection("ds_listing", "records")}}})
	st.Applications["app_x"] = app
	return st
}

// A screen that draws a list of cards is a list the assistant may change: the model is told so (without columns or buttons to ask for), a condition resolves against it, and what a Table
// has is refused in words. A screen with two lists of cards is not guessed at.
func TestTheAssistantMayChangeAListOfCards(t *testing.T) {
	st := cardListState()
	lists := InstalledListsOf(st, "app_x")
	var cards *InstalledList
	for i := range lists {
		if lists[i].Item == "nav_cards" {
			cards = &lists[i]
		}
		if lists[i].Item == "nav_two" {
			t.Error("a screen with two lists of cards is offered as one list")
		}
	}
	if cards == nil || !cards.Cards || len(cards.Columns) != 0 || len(cards.Buttons) != 0 {
		t.Fatalf("the cards are not offered as a list of cards: %+v", cards)
	}
	prompt := SystemPromptFor([]InstalledApplication{{Current: GeneratedApplication{ID: "app_x", Name: "X"}, Lists: lists}}, nil)
	if !strings.Contains(prompt, "nav_cards") || !strings.Contains(prompt, "drawn as cards") {
		t.Error("the prompt does not tell the model the list is cards")
	}

	one := 1
	change := GeneratedChange{Kind: KindUpdateApplication, TargetAppID: "app_x", ListEdit: &GeneratedListEdit{Item: "nav_cards", Limit: &one}}
	r, err := ResolveListEditChange(change, st)
	if err != nil || r.Edit.Limit == nil || *r.Edit.Limit != 1 {
		t.Fatalf("a number of rows for cards: %+v %v", r, err)
	}
	change.ListEdit = &GeneratedListEdit{Item: "nav_cards", Columns: []string{"Title"}}
	if _, err := ResolveListEditChange(change, st); err == nil || !strings.Contains(err.Error(), "cards") {
		t.Errorf("columns for cards: %v, want a refusal that says cards", err)
	}
	change.ListEdit = &GeneratedListEdit{Item: "nav_two", Limit: &one}
	if _, err := ResolveListEditChange(change, st); err == nil || !strings.Contains(err.Error(), "not clear") {
		t.Errorf("two lists of cards: %v, want a refusal that says which is not clear", err)
	}
}
