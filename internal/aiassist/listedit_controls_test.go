package aiassist

import (
	"slices"
	"strings"
	"testing"

	"menata.app/internal/domain"
	"menata.app/internal/expression"
)

func controlsMachine() *domain.Machine {
	return &domain.Machine{ID: "mch_doc", Name: "Document", Fields: []domain.Field{
		{ID: "fld_title", Name: "Title", Type: domain.FieldTypeText}, {ID: "fld_stage", Name: "Stage", Type: domain.FieldTypeStatus},
		{ID: "fld_note", Name: "Note", Type: domain.FieldTypeLongText}, {ID: "fld_amount", Name: "Amount", Type: domain.FieldTypeMoney},
		{ID: "fld_a", Name: "Twin", Type: domain.FieldTypeText}, {ID: "fld_b", Name: "twin", Type: domain.FieldTypeText},
	}, Datasets: []domain.Dataset{{ID: "ds_listing", Where: &expression.Predicate{
		All: []expression.Comparison{{Field: "fld_stage", Op: "not_equals", Value: "Closed"}, {Field: "fld_stage", Op: "equals", Value: "$parameters.filter", Optional: true}, {Field: "fld_amount", Op: "equals", Value: "$parameters.project", Optional: true}, {Field: "fld_note", Op: "equals", Value: "$parameters.filter"}, {Field: "fld_due", Op: "not_equals", Value: "$parameters.filter", Optional: true}},
		Any: []expression.Comparison{{Field: "fld_title", Op: "contains", Value: "$parameters.q", Optional: true}, {Field: "fld_note", Op: "contains", Value: "$parameters.q", Optional: true}, {Field: "fld_a", Op: "contains", Value: "$parameters.q"}, {Field: "fld_b", Op: "contains", Value: "$parameters.other", Optional: true}, {Field: "fld_amount", Op: "equals", Value: "$parameters.q", Optional: true}},
	}}, {ID: "ds_plain"}}}
}

// The chips and the search box a list has now are read from its Dataset's optional comparisons over the two request parameters, and nothing else counts as one.
func TestAListsChipsAndSearchBoxAreReadFromItsDataset(t *testing.T) {
	m := controlsMachine()
	if filter, search := ControlsOf(m, "ds_listing"); filter != "fld_stage" || !slices.Equal(search, []string{"fld_title", "fld_note"}) {
		t.Errorf("ControlsOf = %q %v, want fld_stage [fld_title fld_note] (the list's own condition, another request parameter and one that is not optional are none of them)", filter, search)
	}
	if filter, search := ControlsOf(m, "ds_plain"); filter != "" || search != nil {
		t.Errorf("a list with no where has controls: %q %v", filter, search)
	}
	if filter, search := ControlsOf(m, "ds_nowhere"); filter != "" || search != nil {
		t.Errorf("a Dataset that is not there has controls: %q %v", filter, search)
	}
}

// A wish is laid over what the list has: chips keep the box, a box keeps the chips, taking one away keeps the other, Fields come by name or id, and the controls resolve to ids
// with the words that name them. What is no status Field for chips, no text Field for the box, too many, twice, ambiguous, already so, or not alone is refused in words.
func TestAWishForControlsIsLaidOverWhatTheListHas(t *testing.T) {
	m := controlsMachine()
	none := ListEditContext{}
	both := ListEditContext{Filter: "fld_stage", Search: []string{"fld_title"}}
	for name, c := range map[string]struct {
		w      GeneratedControls
		ctx    ListEditContext
		filter string
		search []string
	}{
		"chips on a bare list":          {GeneratedControls{FilterBy: "Stage"}, none, "fld_stage", nil},
		"a box on a bare list":          {GeneratedControls{SearchIn: []string{"title", "fld_note"}}, none, "", []string{"fld_title", "fld_note"}},
		"chips keep the box":            {GeneratedControls{FilterBy: "fld_stage"}, ListEditContext{Search: []string{"fld_title"}}, "fld_stage", []string{"fld_title"}},
		"a box keeps the chips":         {GeneratedControls{SearchIn: []string{"Note"}}, ListEditContext{Filter: "fld_stage"}, "fld_stage", []string{"fld_note"}},
		"the chips taken away":          {GeneratedControls{RemoveFilter: true}, both, "", []string{"fld_title"}},
		"the box taken away":            {GeneratedControls{RemoveSearch: true}, both, "fld_stage", nil},
		"a box replaced and chips kept": {GeneratedControls{SearchIn: []string{"Note", "Title"}}, both, "fld_stage", []string{"fld_note", "fld_title"}},
	} {
		e, refusal := ResolveListEdit(GeneratedListEdit{Controls: &c.w}, m, "ds_listing", nil, c.ctx)
		if refusal != nil || e.Controls == nil || e.Controls.Filter != c.filter || !slices.Equal(e.Controls.Search, c.search) {
			t.Errorf("%s: %+v %v, want chips %q and box %v", name, e.Controls, refusal, c.filter, c.search)
		}
	}
	e, _ := ResolveListEdit(GeneratedListEdit{Controls: &GeneratedControls{FilterBy: "Stage", SearchIn: []string{"Title", "Note"}}}, m, "ds_listing", nil, none)
	if e.Controls == nil || e.Controls.FilterName != "Stage" || !slices.Equal(e.Controls.SearchNames, []string{"Title", "Note"}) {
		t.Errorf("the controls do not carry the words that name them: %+v", e.Controls)
	}
	if words := DescribeListEdit("Listing", e, m, nil); !strings.Contains(words, "filter chips by Stage") || !strings.Contains(words, "a search box over Title, Note") {
		t.Errorf("the words of the edit: %q", words)
	}
	gone, _ := ResolveListEdit(GeneratedListEdit{Controls: &GeneratedControls{RemoveFilter: true, RemoveSearch: true}}, m, "ds_listing", nil, both)
	if gone.Controls == nil || gone.Controls.Filter != "" || len(gone.Controls.Search) != 0 || !strings.Contains(DescribeListEdit("Listing", gone, m, nil), "no filter chips or search box") {
		t.Errorf("taking both away: %+v", gone.Controls)
	}

	one := 1
	for name, c := range map[string]struct {
		g   GeneratedListEdit
		ctx ListEditContext
		say string
	}{
		"chips by a text Field":     {GeneratedListEdit{Controls: &GeneratedControls{FilterBy: "Title"}}, none, "status Field"},
		"a box over a status":       {GeneratedListEdit{Controls: &GeneratedControls{SearchIn: []string{"Stage"}}}, none, "text Fields"},
		"a box over an amount":      {GeneratedListEdit{Controls: &GeneratedControls{SearchIn: []string{"Amount"}}}, none, "text Fields"},
		"five Fields":               {GeneratedListEdit{Controls: &GeneratedControls{SearchIn: []string{"fld_title", "fld_note", "fld_a", "fld_b", "Title"}}}, none, "twice"},
		"a Field that is not there": {GeneratedListEdit{Controls: &GeneratedControls{FilterBy: "Nowhere"}}, none, "no Field"},
		"two Fields of one name":    {GeneratedListEdit{Controls: &GeneratedControls{SearchIn: []string{"twin"}}}, none, "two Fields"},
		"given and taken away":      {GeneratedListEdit{Controls: &GeneratedControls{FilterBy: "Stage", RemoveFilter: true}}, none, "not both"},
		"as it is already":          {GeneratedListEdit{Controls: &GeneratedControls{FilterBy: "Stage", SearchIn: []string{"Title"}}}, both, "nothing to change"},
		"nothing asked":             {GeneratedListEdit{Controls: &GeneratedControls{}}, none, "nothing to change"},
		"with a limit":              {GeneratedListEdit{Limit: &one, Controls: &GeneratedControls{FilterBy: "Stage"}}, none, "alone"},
		"with a figure":             {GeneratedListEdit{ShowFigure: &GeneratedFigure{Screen: "x"}, Controls: &GeneratedControls{FilterBy: "Stage"}}, none, "alone"},
	} {
		if _, refusal := ResolveListEdit(c.g, m, "ds_listing", nil, c.ctx); refusal == nil || !strings.Contains(refusal.Message, c.say) {
			t.Errorf("%s: %v, want a refusal naming %q", name, refusal, c.say)
		}
	}
}

// Five different text Fields are too many for one box; the model is offered the wish and told how it works.
func TestTheModelCanAskForControlsAndIsToldHowTheyWork(t *testing.T) {
	m := controlsMachine()
	m.Fields = append(m.Fields, domain.Field{ID: "fld_c", Name: "C", Type: domain.FieldTypeText}, domain.Field{ID: "fld_d", Name: "D", Type: domain.FieldTypeText})
	if _, refusal := ResolveListEdit(GeneratedListEdit{Controls: &GeneratedControls{SearchIn: []string{"Title", "Note", "fld_a", "fld_b", "C"}}}, m, "ds_listing", nil, ListEditContext{}); refusal == nil || !strings.Contains(refusal.Message, "at most four") {
		t.Errorf("five text Fields: %v, want a refusal naming four", refusal)
	}
	edit := generatedChangeSchema.Properties["list_edit"]
	controls, ok := edit.Properties["controls"]
	if !ok || !slices.Contains(edit.PropertyOrdering, "controls") || controls.Properties["filter_by"].Type != "STRING" || controls.Properties["search_in"].Type != "ARRAY" {
		t.Error("the schema does not offer controls: filter_by as a name and search_in as a list")
	}
	prompt := SystemPromptFor([]InstalledApplication{{Current: GeneratedApplication{ID: "app_x", Name: "X"}, Lists: []InstalledList{{Item: "nav_listing", Label: "Listing", Columns: []string{"Title"}}}}}, nil)
	for _, want := range []string{`"controls"`, "filter_by", "search_in", "status field", "text fields"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the prompt lacks %q", want)
		}
	}
}

// The assistant's change is read against what is installed: the chips and the box the list has now are those of its Dataset, so a wish for the box alone keeps them.
func TestAControlsChangeIsReadAgainstTheListsInstalledControls(t *testing.T) {
	st := listEditState()
	app := st.Applications["app_x"]
	m := app.Machines["mch_doc"]
	m.Datasets = []domain.Dataset{{ID: "ds_listing", Where: &expression.Predicate{
		All: []expression.Comparison{{Field: "fld_stage", Op: "equals", Value: "$parameters.filter", Optional: true}}}}}
	change := GeneratedChange{Kind: KindUpdateApplication, TargetAppID: "app_x", ListEdit: &GeneratedListEdit{Item: "nav_listing", Controls: &GeneratedControls{SearchIn: []string{"Title"}}}}
	r, err := ResolveListEditChange(change, st)
	if err != nil || r.Edit.Controls == nil || r.Edit.Controls.Filter != "fld_stage" || !slices.Equal(r.Edit.Controls.Search, []string{"fld_title"}) {
		t.Fatalf("the box was asked for and the chips kept: %+v %v", r.Edit.Controls, err)
	}
	if !strings.Contains(r.Summary, "filter chips by Stage") || !strings.Contains(r.Summary, "a search box over Title") {
		t.Errorf("the summary: %q", r.Summary)
	}
	change.ListEdit.Controls = &GeneratedControls{FilterBy: "Stage"}
	if _, err := ResolveListEditChange(change, st); err == nil || !strings.Contains(err.Error(), "nothing to change") {
		t.Errorf("the chips it already has: %v", err)
	}
}
