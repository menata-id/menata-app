package aiassist

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"menata.app/internal/domain"
	"menata.app/internal/installer"
)

func placeContext() ListEditContext {
	return ListEditContext{
		Screens:  []ScreenOption{{ID: "nav_listing", Label: "Listing"}, {ID: "nav_summary", Label: "Summary"}, {ID: "nav_reports", Label: "Reports"}, {ID: "nav_reports2", Label: "reports"}},
		ListItem: "nav_listing", ListName: "Listing",
	}
}

// A wish to show the list on another screen is read against the screens the Application has: by name in any case or by id, never the list's own screen, between 1 and 50 rows, a
// link of one line, and asked for alone. What is refused says why, and the unknown screen is told which screens there are.
func TestResolveListEditPlacesAListOnAnotherScreenOrRefusesIt(t *testing.T) {
	machine := &domain.Machine{ID: "mch_doc", Name: "Document"}
	three, zero, many := 3, 0, 51
	for name, c := range map[string]struct {
		g       GeneratedListEdit
		want    installer.PlaceEdit
		refusal string
		unplace bool
	}{
		"by name":                    {GeneratedListEdit{PlaceOn: &GeneratedPlace{Screen: " summary "}}, installer.PlaceEdit{Screen: "nav_summary", Label: "Listing"}, "", false},
		"by id, with rows, words":    {GeneratedListEdit{PlaceOn: &GeneratedPlace{Screen: "nav_summary", Rows: &three, Words: " Every one "}}, installer.PlaceEdit{Screen: "nav_summary", Label: "Listing", Rows: 3, Words: "Every one"}, "", false},
		"taken away":                 {GeneratedListEdit{PlaceOn: &GeneratedPlace{Screen: "Summary", Remove: true}}, installer.PlaceEdit{Screen: "nav_summary", Remove: true}, "", false},
		"a screen that is not there": {GeneratedListEdit{PlaceOn: &GeneratedPlace{Screen: "Nowhere"}}, installer.PlaceEdit{}, "Summary, Reports", true},
		"no screen named":            {GeneratedListEdit{PlaceOn: &GeneratedPlace{}}, installer.PlaceEdit{}, "which screen", false},
		"two of one name":            {GeneratedListEdit{PlaceOn: &GeneratedPlace{Screen: "reports"}}, installer.PlaceEdit{}, "two screens", false},
		"the list's own screen":      {GeneratedListEdit{PlaceOn: &GeneratedPlace{Screen: "Listing"}}, installer.PlaceEdit{}, "draws this list already", false},
		"no rows":                    {GeneratedListEdit{PlaceOn: &GeneratedPlace{Screen: "Summary", Rows: &zero}}, installer.PlaceEdit{}, "between 1 and 50", false},
		"too many rows":              {GeneratedListEdit{PlaceOn: &GeneratedPlace{Screen: "Summary", Rows: &many}}, installer.PlaceEdit{}, "between 1 and 50", false},
		"words over a line":          {GeneratedListEdit{PlaceOn: &GeneratedPlace{Screen: "Summary", Words: "a\nb"}}, installer.PlaceEdit{}, "one line", false},
		"with another change":        {GeneratedListEdit{SortField: "x", PlaceOn: &GeneratedPlace{Screen: "Summary"}}, installer.PlaceEdit{}, "alone", false},
		"with a button":              {GeneratedListEdit{AddActions: []string{"Finish"}, PlaceOn: &GeneratedPlace{Screen: "Summary"}}, installer.PlaceEdit{}, "alone", false},
	} {
		got, refusal := ResolveListEdit(c.g, machine, "ds_listing", nil, placeContext())
		switch {
		case c.refusal != "":
			if refusal == nil || !strings.Contains(refusal.Message, c.refusal) || refusal.Unplaceable != c.unplace {
				t.Errorf("%s: refusal=%v, want one that says %q (unplaceable %v)", name, refusal, c.refusal, c.unplace)
			}
		case refusal != nil:
			t.Errorf("%s: refused: %s", name, refusal.Message)
		case got.Place == nil || *got.Place != c.want:
			t.Errorf("%s: place = %+v, want %+v", name, got.Place, c.want)
		}
	}
}

func TestDescribeListEditSaysWhereAListIsShown(t *testing.T) {
	machine := &domain.Machine{Name: "Document"}
	ctx := placeContext()
	on := installer.ListEdit{Dataset: "ds_listing", Place: &installer.PlaceEdit{Screen: "nav_summary", Label: "Listing", Rows: 3, Words: "Every one"}}
	if got := DescribeListEdit("Listing", on, machine, nil, ctx); !strings.Contains(got, `shown on Summary: its newest 3 records as a small table, with a link "Every one" to the whole list`) {
		t.Errorf("the place is not said: %s", got)
	}
	def := installer.ListEdit{Dataset: "ds_listing", Place: &installer.PlaceEdit{Screen: "nav_summary", Label: "Listing"}}
	if got := DescribeListEdit("Listing", def, machine, nil, ctx); !strings.Contains(got, `its newest 5 records`) || !strings.Contains(got, `"See all"`) {
		t.Errorf("the defaults are not said: %s", got)
	}
	off := installer.ListEdit{Dataset: "ds_listing", Place: &installer.PlaceEdit{Screen: "nav_summary", Remove: true}}
	if got := DescribeListEdit("Listing", off, machine, nil, ctx); !strings.Contains(got, "no longer shown on Summary") {
		t.Errorf("taking it away is not said: %s", got)
	}
}

// The assistant door: the reply decodes, the schema offers the place with its screen required, the model is told which other screens a list may be shown on, and Validate and the
// resolved change carry the place through ResolveListEditChange (the screens come from the Application).
func TestTheAssistantMayAskToShowAListOnAnotherScreen(t *testing.T) {
	raw := `{"message":"The five newest on Summary.","change":{"kind":"update_application","target_app_id":"app_x","list_edit":{"item":"nav_listing","place_on":{"screen":"Summary","rows":5,"words":"All of them"}}}}`
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	var r Reply
	if err := dec.Decode(&r); err != nil {
		t.Fatal(err)
	}
	if p := r.Change.ListEdit.PlaceOn; p == nil || p.Screen != "Summary" || p.Rows == nil || *p.Rows != 5 || p.Words != "All of them" {
		t.Fatalf("the place did not decode as written: %+v", r.Change.ListEdit)
	}
	place := generatedChangeSchema.Properties["list_edit"].Properties["place_on"]
	if place.Type != "OBJECT" || !slices.Contains(place.Required, "screen") || place.Properties["rows"].Type != "INTEGER" || place.Properties["remove"].Type != "BOOLEAN" {
		t.Errorf("the schema does not offer the place as an object with its screen required: %+v", place)
	}
	if !slices.Contains(generatedChangeSchema.Properties["list_edit"].PropertyOrdering, "place_on") {
		t.Error("the property order omits place_on")
	}
	state := listEditState()
	app := state.Applications["app_x"]
	app.Navigation = append(app.Navigation, ExistingNavItem{ID: "nav_summary", Label: "Summary", Page: &domain.PageNode{Kind: "layout", Type: "stack"}})
	state.Applications["app_x"] = app
	state.NavIDs["nav_summary"] = true
	lists := InstalledListsOf(state, "app_x")
	if len(lists) == 0 || !slices.Equal(lists[0].Screens, []string{"Summary"}) {
		t.Fatalf("the model is not told the other screens: %+v", lists)
	}
	if prompt := SystemPromptFor([]InstalledApplication{{Current: GeneratedApplication{ID: "app_x", Name: "X"}, Lists: lists}}, nil); !strings.Contains(prompt, "it may be shown on: Summary") || !strings.Contains(prompt, "place_on") {
		t.Error("the prompt does not teach the place or name the screens")
	}
	resolved, err := ResolveListEditChange(*r.Change, state)
	if err != nil || resolved.Edit.Place == nil || resolved.Edit.Place.Screen != "nav_summary" || resolved.Edit.Place.Rows != 5 {
		t.Fatalf("the change does not resolve to the place: %+v %v", resolved, err)
	}
	if !strings.Contains(resolved.Summary, "shown on Summary") {
		t.Errorf("the summary does not say it: %s", resolved.Summary)
	}
	if err := Validate(*r.Change, state); err != nil {
		t.Errorf("a good place: %v", err)
	}
	r.Change.ListEdit.PlaceOn.Screen = "Nowhere"
	if err := Validate(*r.Change, state); err == nil || !strings.Contains(err.Error(), "Summary") {
		t.Errorf("a screen that is not there: %v", err)
	}
}
