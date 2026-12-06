package aiassist

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"menata.app/internal/domain"
	"menata.app/internal/installer"
)

func figureMachine() *domain.Machine {
	return &domain.Machine{ID: "mch_doc", Name: "Document", Fields: []domain.Field{
		{ID: "fld_title", Name: "Title", Type: domain.FieldTypeText},
		{ID: "fld_amount", Name: "Amount", Type: domain.FieldTypeMoney},
		{ID: "fld_points", Name: "Points", Type: domain.FieldTypeNumber},
		{ID: "fld_p1", Name: "Twin", Type: domain.FieldTypeNumber}, {ID: "fld_p2", Name: "twin", Type: domain.FieldTypeNumber},
	}}
}

// A figure of the list on another screen is read as a place is for the screen, and for what it adds up: a number or amount Field of the Machine (never text, never one of two of one
// name), the words it is called by (the list's name for a count, the Field's for a total, unless said), and asked for alone.
func TestResolveListEditShowsAFigureOrRefusesIt(t *testing.T) {
	machine := figureMachine()
	ctx := placeContext()
	for name, c := range map[string]struct {
		g       GeneratedListEdit
		want    installer.MetricEdit
		refusal string
		unplace bool
	}{
		"a count":                    {GeneratedListEdit{ShowFigure: &GeneratedFigure{Screen: "summary"}}, installer.MetricEdit{Screen: "nav_summary", Label: "Listing"}, "", false},
		"a count with words":         {GeneratedListEdit{ShowFigure: &GeneratedFigure{Screen: "nav_summary", Label: " Open "}}, installer.MetricEdit{Screen: "nav_summary", Label: "Open"}, "", false},
		"a total by name":            {GeneratedListEdit{ShowFigure: &GeneratedFigure{Screen: "Summary", Sum: "amount"}}, installer.MetricEdit{Screen: "nav_summary", Sum: "fld_amount", Label: "Amount"}, "", false},
		"a total by id":              {GeneratedListEdit{ShowFigure: &GeneratedFigure{Screen: "Summary", Sum: "fld_points", Label: "Score"}}, installer.MetricEdit{Screen: "nav_summary", Sum: "fld_points", Label: "Score"}, "", false},
		"taken away":                 {GeneratedListEdit{ShowFigure: &GeneratedFigure{Screen: "Summary", Remove: true}}, installer.MetricEdit{Screen: "nav_summary", Remove: true}, "", false},
		"text cannot be added up":    {GeneratedListEdit{ShowFigure: &GeneratedFigure{Screen: "Summary", Sum: "Title"}}, installer.MetricEdit{}, "cannot be added up", false},
		"a field that is not there":  {GeneratedListEdit{ShowFigure: &GeneratedFigure{Screen: "Summary", Sum: "Nowhere"}}, installer.MetricEdit{}, "write the Field's id", true},
		"two fields of one name":     {GeneratedListEdit{ShowFigure: &GeneratedFigure{Screen: "Summary", Sum: "twin"}}, installer.MetricEdit{}, "two Fields", false},
		"a screen that is not there": {GeneratedListEdit{ShowFigure: &GeneratedFigure{Screen: "Nowhere"}}, installer.MetricEdit{}, "Summary, Reports", true},
		"the list's own screen":      {GeneratedListEdit{ShowFigure: &GeneratedFigure{Screen: "Listing"}}, installer.MetricEdit{}, "draws this list already", false},
		"words over a line":          {GeneratedListEdit{ShowFigure: &GeneratedFigure{Screen: "Summary", Label: "a\nb"}}, installer.MetricEdit{}, "one line", false},
		"with another change":        {GeneratedListEdit{SortField: "x", ShowFigure: &GeneratedFigure{Screen: "Summary"}}, installer.MetricEdit{}, "alone", false},
		"with a place":               {GeneratedListEdit{PlaceOn: &GeneratedPlace{Screen: "Summary"}, ShowFigure: &GeneratedFigure{Screen: "Summary"}}, installer.MetricEdit{}, "alone", false},
	} {
		got, refusal := ResolveListEdit(c.g, machine, "ds_listing", nil, ctx)
		switch {
		case c.refusal != "":
			if refusal == nil || !strings.Contains(refusal.Message, c.refusal) || refusal.Unplaceable != c.unplace {
				t.Errorf("%s: refusal=%v, want one that says %q (unplaceable %v)", name, refusal, c.refusal, c.unplace)
			}
		case refusal != nil:
			t.Errorf("%s: refused: %s", name, refusal.Message)
		case got.Metric == nil || *got.Metric != c.want:
			t.Errorf("%s: figure = %+v, want %+v", name, got.Metric, c.want)
		}
	}
	// A place and a figure are two changes; a place asked for with a figure is refused by the place's own rule too.
	if _, refusal := ResolveListEdit(GeneratedListEdit{PlaceOn: &GeneratedPlace{Screen: "Summary"}, ShowFigure: nil, AddActions: []string{"x"}}, machine, "ds_listing", nil, ctx); refusal == nil {
		t.Error("a place with a button was accepted")
	}
}

func TestDescribeListEditSaysWhatAFigureIs(t *testing.T) {
	machine := figureMachine()
	ctx := placeContext()
	count := installer.ListEdit{Dataset: "ds_listing", Metric: &installer.MetricEdit{Screen: "nav_summary", Label: "Open"}}
	if got := DescribeListEdit("Listing", count, machine, nil, ctx); !strings.Contains(got, `a figure shown on Summary: how many records it holds, called "Open"`) {
		t.Errorf("the count is not said: %s", got)
	}
	sum := installer.ListEdit{Dataset: "ds_listing", Metric: &installer.MetricEdit{Screen: "nav_summary", Sum: "fld_amount", Label: "Value"}}
	if got := DescribeListEdit("Listing", sum, machine, nil, ctx); !strings.Contains(got, `the total of Amount, called "Value"`) {
		t.Errorf("the total is not said: %s", got)
	}
	off := installer.ListEdit{Dataset: "ds_listing", Metric: &installer.MetricEdit{Screen: "nav_summary", Remove: true}}
	if got := DescribeListEdit("Listing", off, machine, nil, ctx); !strings.Contains(got, "its figure no longer shown on Summary") {
		t.Errorf("taking it away is not said: %s", got)
	}
}

// The assistant door: the reply decodes, the schema offers a figure with its screen required, the prompt teaches it, and the change resolves against the Application's screens.
func TestTheAssistantMayAskForAFigureOnAnotherScreen(t *testing.T) {
	raw := `{"message":"How many are open, on Summary.","change":{"kind":"update_application","target_app_id":"app_x","list_edit":{"item":"nav_listing","show_figure":{"screen":"Summary","label":"Open","sum":""}}}}`
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	var r Reply
	if err := dec.Decode(&r); err != nil {
		t.Fatal(err)
	}
	if f := r.Change.ListEdit.ShowFigure; f == nil || f.Screen != "Summary" || f.Label != "Open" {
		t.Fatalf("the figure did not decode as written: %+v", r.Change.ListEdit)
	}
	fig := generatedChangeSchema.Properties["list_edit"].Properties["show_figure"]
	if fig.Type != "OBJECT" || !slices.Contains(fig.Required, "screen") || fig.Properties["sum"].Type != "STRING" || fig.Properties["remove"].Type != "BOOLEAN" {
		t.Errorf("the schema does not offer a figure with its screen required: %+v", fig)
	}
	if !slices.Contains(generatedChangeSchema.Properties["list_edit"].PropertyOrdering, "show_figure") {
		t.Error("the property order omits show_figure")
	}
	if prompt := SystemPromptFor(nil, nil); !strings.Contains(prompt, "show_figure") || !strings.Contains(prompt, "who is looking") {
		t.Error("the prompt does not teach the figure and what it cannot be")
	}
	state := listEditState()
	app := state.Applications["app_x"]
	app.Navigation = append(app.Navigation, ExistingNavItem{ID: "nav_summary", Label: "Summary", Page: &domain.PageNode{Kind: "layout", Type: "stack"}})
	state.Applications["app_x"] = app
	state.NavIDs["nav_summary"] = true
	resolved, err := ResolveListEditChange(*r.Change, state)
	if err != nil || resolved.Edit.Metric == nil || resolved.Edit.Metric.Screen != "nav_summary" || !strings.Contains(resolved.Summary, "a figure shown on Summary") {
		t.Fatalf("the change does not resolve to the figure: %+v %v", resolved, err)
	}
	if err := Validate(*r.Change, state); err != nil {
		t.Errorf("a good figure: %v", err)
	}
}
