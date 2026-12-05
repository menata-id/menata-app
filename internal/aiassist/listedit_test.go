package aiassist

import (
	"slices"
	"testing"

	"menata.app/internal/domain"
	"menata.app/internal/installer"
)

// A column is named by its header, else by its Field's name, else by its place, and a name that comes twice carries its count, so a line of a form or a sentence of the
// assistant points at exactly one column whatever the page's author wrote.
func TestColumnLabelsNameEachColumnOnce(t *testing.T) {
	machine := &domain.Machine{Fields: []domain.Field{{ID: "fld_a", Name: "Alpha"}}}
	table := &domain.PageNode{Columns: []domain.PageColumn{
		{Header: "Title", Field: "fld_a"}, {Header: "", Field: "fld_a"}, {Header: "Title"}, {Header: " "}, {Header: "Title", Field: "fld_a"},
	}}
	want := []string{"Title", "Alpha", "Title (2)", "Column 4", "Title (3)"}
	if got := ColumnLabels(table, machine); !slices.Equal(got, want) {
		t.Errorf("labels = %q, want %q", got, want)
	}
}

// One wish, one ListEdit: the columns are read against the labels into the positions to keep in their new order; what asks for nothing, for a column the list lacks, or for
// a Field two names answer to, is refused in words and says whether it named something the list does not have.
func TestResolveListEditPlacesAWishOrRefusesIt(t *testing.T) {
	machine := &domain.Machine{Name: "Doc", Fields: []domain.Field{{ID: "fld_t", Name: "Title"}, {ID: "fld_s", Name: "Stage"}, {ID: "fld_s2", Name: "stage"}}}
	labels := []string{"Title", "Stage", "Note"}
	one := 1
	zero := 0
	for name, c := range map[string]struct {
		edit        GeneratedListEdit
		keep        []int
		refused     bool
		unplaceable bool
	}{
		"columns as drawn and a limit":   {GeneratedListEdit{Columns: []string{"Title", "Stage", "Note"}, Limit: &one}, nil, false, false},
		"as drawn, with gaps":            {GeneratedListEdit{Columns: []string{"", " Title ", "Stage", "", "Note"}, Limit: &one}, nil, false, false},
		"moved and dropped":              {GeneratedListEdit{Columns: []string{"Note", "Title"}}, []int{2, 0}, false, false},
		"only dropped":                   {GeneratedListEdit{Columns: []string{"Title", "Note"}}, []int{0, 2}, false, false},
		"unknown column":                 {GeneratedListEdit{Columns: []string{"Title", "Nope"}}, nil, true, true},
		"column twice":                   {GeneratedListEdit{Columns: []string{"Note", "Note"}}, nil, true, false},
		"no column":                      {GeneratedListEdit{Columns: []string{" "}}, nil, true, false},
		"nothing at all":                 {GeneratedListEdit{}, nil, true, false},
		"columns as drawn and nothing":   {GeneratedListEdit{Columns: []string{"Title", "Stage", "Note"}}, nil, true, false},
		"a limit of nothing":             {GeneratedListEdit{Limit: &zero}, nil, true, false},
		"two fields answer to one name":  {GeneratedListEdit{Only: &GeneratedCondition{Field: "stage", Op: "equals", Value: "x"}}, nil, true, true},
		"a condition on no field":        {GeneratedListEdit{Only: &GeneratedCondition{Field: "Nowhere", Op: "equals", Value: "x"}}, nil, true, true},
		"a condition without its value":  {GeneratedListEdit{Only: &GeneratedCondition{Field: "Title", Op: "equals"}}, nil, true, false},
		"an order by a field of no name": {GeneratedListEdit{SortField: "Nowhere"}, nil, true, true},
	} {
		got, refusal := ResolveListEdit(c.edit, machine, "ds_x", labels)
		if (refusal != nil) != c.refused || (refusal != nil && refusal.Unplaceable != c.unplaceable) {
			t.Errorf("%s: refusal=%v, want refused=%v unplaceable=%v", name, refusal, c.refused, c.unplaceable)
			continue
		}
		if refusal == nil && !slices.Equal(got.Columns, c.keep) {
			t.Errorf("%s: columns kept = %v, want %v", name, got.Columns, c.keep)
		}
	}
	got, refusal := ResolveListEdit(GeneratedListEdit{Only: &GeneratedCondition{Field: "Title", Op: "contains", Value: " Plan "}, SortField: "created_at", SortDirection: "sideways"}, machine, "ds_x", labels)
	if refusal != nil || got.Where == nil || len(got.Where.All) != 1 || got.Where.All[0] != (installer.Condition{Field: "fld_t", Op: "contains", Value: "Plan"}) || len(got.Sort) != 1 || got.Sort[0].Field != "created_at" || got.Sort[0].Direction != "asc" {
		t.Errorf("a name is taken for its Field, a value is trimmed and an unknown direction is asc: %+v %v", got, refusal)
	}
}
