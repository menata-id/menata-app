package web

import (
	"net/url"
	"slices"
	"testing"

	"menata.app/internal/domain"
)

// A column is named in the form by its header, else by its Field's name, else by its place, and a name that comes twice carries its count, so a line of the form points
// at exactly one column whatever the page's author wrote.
func TestColumnLabelsNameEachColumnOnce(t *testing.T) {
	machine := &domain.Machine{Fields: []domain.Field{{ID: "fld_a", Name: "Alpha"}}}
	table := &domain.PageNode{Columns: []domain.PageColumn{
		{Header: "Title", Field: "fld_a"}, {Header: "", Field: "fld_a"}, {Header: "Title"}, {Header: " "}, {Header: "Title", Field: "fld_a"},
	}}
	want := []string{"Title", "Alpha", "Title (2)", "Column 4", "Title (3)"}
	if got := columnLabels(table, machine); !slices.Equal(got, want) {
		t.Errorf("labels = %q, want %q", got, want)
	}
}

// The columns box is read against the labels: the positions to keep in their new order; nothing when the box is not there or says what is drawn.
func TestColumnsFromFormReadsPositionsAndRefusesWhatItCannotPlace(t *testing.T) {
	labels := []string{"Title", "Stage", "Note"}
	for name, c := range map[string]struct {
		form   url.Values
		keep   []int
		status int
	}{
		"not in the form":     {url.Values{}, nil, 0},
		"as drawn":            {url.Values{"columns": {"Title\nStage\nNote"}}, nil, 0},
		"as drawn, with gaps": {url.Values{"columns": {"\n Title \n\nStage\nNote\n"}}, nil, 0},
		"moved and dropped":   {url.Values{"columns": {"Note\nTitle"}}, []int{2, 0}, 0},
		"only dropped":        {url.Values{"columns": {"Title\nNote"}}, []int{0, 2}, 0},
		"unknown":             {url.Values{"columns": {"Title\nNope"}}, nil, 422},
		"twice":               {url.Values{"columns": {"Note\nNote"}}, nil, 400},
		"none":                {url.Values{"columns": {" "}}, nil, 400},
	} {
		keep, status, _ := columnsFromForm(c.form, labels)
		if !slices.Equal(keep, c.keep) || status != c.status {
			t.Errorf("%s: keep=%v status=%d, want keep=%v status=%d", name, keep, status, c.keep, c.status)
		}
	}
}
