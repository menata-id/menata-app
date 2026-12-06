package aiassist

import (
	"slices"
	"strings"
	"testing"

	"menata.app/internal/domain"
	"menata.app/internal/installer"
)

// rowActionMachine is a Machine with the edges a button can be for and the ones it cannot: Finish (an agent's, Open to Done), Reopen (anyone's who may edit), Approve (another
// Action's edge), Pay (asks for a proof, so a form's), and a second edge named "Close" twice over.
func rowActionMachine() *domain.Machine {
	return &domain.Machine{
		ID: "mch_t", Name: "Ticket",
		Fields: []domain.Field{
			{ID: "fld_s", Name: "Stage", Type: domain.FieldTypeStatus},
			{ID: "fld_proof", Name: "Proof", RequiredWhen: &domain.FieldCondition{Field: "fld_s", Equals: "Paid"}},
		},
		Transitions: []domain.Transition{
			{ID: "trn_finish", Name: "Finish", Field: "fld_s", From: "Open", To: "Done", Action: domain.ActionEdit, Roles: []string{"agent"}},
			{ID: "trn_reopen", Name: "Reopen", Field: "fld_s", From: "Done", To: "Open", Action: domain.ActionEdit},
			{ID: "trn_approve", Name: "Approve", Field: "fld_s", From: "Open", To: "Approved", Action: domain.ActionDecide},
			{ID: "trn_pay", Name: "Pay", Field: "fld_s", From: "Done", To: "Paid", Action: domain.ActionEdit},
			{ID: "trn_close_a", Name: "Close", Field: "fld_s", From: "Open", To: "Closed", Action: domain.ActionEdit},
			{ID: "trn_close_b", Name: "Close", Field: "fld_s", From: "Done", To: "Closed", Action: domain.ActionEdit},
		},
	}
}

// A button is asked for by the name a person reads (an edge's, in any case, or its id, or "Delete") and one wish becomes one RowActionEdit each, with the words the button
// wears and, for Delete, the question it asks; what no button can be is refused in words that say why, and an ambiguous name is not guessed.
func TestResolveListEditPlacesRowActionsOrRefusesThem(t *testing.T) {
	machine := rowActionMachine()
	appendOnly := rowActionMachine()
	appendOnly.AppendOnly = true
	for name, c := range map[string]struct {
		edit    GeneratedListEdit
		machine *domain.Machine
		want    []installer.RowActionEdit
		refusal string
		unplace bool
	}{
		"an edge by its name":          {GeneratedListEdit{AddActions: []string{"finish"}}, machine, []installer.RowActionEdit{{Edge: "trn_finish", Label: "Finish"}}, "", false},
		"an edge by its id":            {GeneratedListEdit{AddActions: []string{" trn_reopen "}}, machine, []installer.RowActionEdit{{Edge: "trn_reopen", Label: "Reopen"}}, "", false},
		"delete":                       {GeneratedListEdit{AddActions: []string{"DELETE"}}, machine, []installer.RowActionEdit{{Delete: true, Label: "Delete", Confirm: "Delete this ticket?"}}, "", false},
		"taking one away":              {GeneratedListEdit{RemoveActions: []string{"Finish"}}, machine, []installer.RowActionEdit{{Edge: "trn_finish", Label: "Finish", Remove: true}}, "", false},
		"one added, one removed":       {GeneratedListEdit{AddActions: []string{"Reopen"}, RemoveActions: []string{"Delete"}}, machine, []installer.RowActionEdit{{Edge: "trn_reopen", Label: "Reopen"}, {Delete: true, Label: "Delete", Confirm: "Delete this ticket?", Remove: true}}, "", false},
		"blank names are no names":     {GeneratedListEdit{AddActions: []string{"", " Finish "}}, machine, []installer.RowActionEdit{{Edge: "trn_finish", Label: "Finish"}}, "", false},
		"a name no button has":         {GeneratedListEdit{AddActions: []string{"Archive"}}, machine, nil, "Archive", true},
		"two edges, one name":          {GeneratedListEdit{AddActions: []string{"Close"}}, machine, nil, "two edges", false},
		"another action's edge":        {GeneratedListEdit{AddActions: []string{"Approve"}}, machine, nil, "edit edges", false},
		"an edge that asks":            {GeneratedListEdit{AddActions: []string{"Pay"}}, machine, nil, "form", false},
		"on a Machine kept as written": {GeneratedListEdit{AddActions: []string{"Delete"}}, appendOnly, nil, "never changed", false},
		"the same name both ways":      {GeneratedListEdit{AddActions: []string{"Finish"}, RemoveActions: []string{"finish"}}, machine, nil, "both", false},
		"a name twice":                 {GeneratedListEdit{AddActions: []string{"Finish", "finish"}}, machine, nil, "twice", false},
		"a name twice, taken away":     {GeneratedListEdit{RemoveActions: []string{"Delete", "delete"}}, machine, nil, "twice", false},
	} {
		got, refusal := ResolveListEdit(c.edit, c.machine, "ds_x", nil)
		switch {
		case c.refusal != "":
			if refusal == nil || !strings.Contains(refusal.Message, c.refusal) || refusal.Unplaceable != c.unplace {
				t.Errorf("%s: refusal=%v, want one that says %q (unplaceable %v)", name, refusal, c.refusal, c.unplace)
			}
		case refusal != nil:
			t.Errorf("%s: refused: %s", name, refusal.Message)
		case !slices.Equal(got.RowActions, c.want):
			t.Errorf("%s: row actions = %+v, want %+v", name, got.RowActions, c.want)
		}
	}
}

// What a list may be given is told to the person (and to the model) by the names of its buttons: the edges that can be a button and Delete, each once, and the ones that
// are not a button's are not named.
func TestRowActionNamesAreTheButtonsAListMayHave(t *testing.T) {
	got := RowActionNames(rowActionMachine())
	want := []string{"Finish", "Reopen", "Delete"}
	for _, w := range want {
		if !slices.Contains(got, w) {
			t.Errorf("%q is a button this list may have and is not named: %v", w, got)
		}
	}
	for _, not := range []string{"Approve", "Pay"} {
		if slices.Contains(got, not) {
			t.Errorf("%q cannot be a button and is named: %v", not, got)
		}
	}
	if slices.Contains(RowActionNames(&domain.Machine{Name: "Log", AppendOnly: true}), "Delete") {
		t.Error("a Machine whose records are never removed is offered Delete")
	}
	if n := len(got); n != len(slices.Compact(slices.Sorted(slices.Values(got)))) {
		t.Errorf("a name is told twice: %v", got)
	}
}

// The buttons a Table draws now are read from the page as loaded: an edge's button by the edge's name, Delete as Delete, and what is not one of these (an Edit popover, a
// link, a form for an edge) is not counted, because this editor does not own it.
func TestRowActionsOfReadsOnlyTheButtonsThisEditorOwns(t *testing.T) {
	table := &domain.PageNode{Type: string(domain.ComponentTable), Children: []domain.PageNode{
		{Type: string(domain.ComponentPopover)},
		{Type: string(domain.ComponentButton), Binding: &domain.PageBinding{Write: domain.PageWriteTransition, Transition: "trn_finish"}},
		{Type: string(domain.ComponentForm), Binding: &domain.PageBinding{Write: domain.PageWriteTransition, Transition: "trn_reopen"}},
		{Type: string(domain.ComponentButton), Binding: &domain.PageBinding{Write: domain.PageWriteDelete}},
	}}
	if got, want := RowActionsOf(table, rowActionMachine()), []string{"Finish", "Delete"}; !slices.Equal(got, want) {
		t.Errorf("row actions = %v, want %v", got, want)
	}
}

// A draft bar and a review say what a button would do and who it is for, from the edge's own rules: the roles that may take it and the state a record is in for it to be
// drawn. Delete says it is for whoever may delete.
func TestDescribeListEditSaysWhoSeesARowAction(t *testing.T) {
	machine := rowActionMachine()
	e := installer.ListEdit{Dataset: "ds_x", RowActions: []installer.RowActionEdit{
		{Edge: "trn_finish", Label: "Finish"}, {Edge: "trn_reopen", Label: "Reopen"}, {Delete: true, Label: "Delete"}, {Edge: "trn_finish", Label: "Finish", Remove: true},
	}}
	got := DescribeListEdit("All tickets", e, machine, nil)
	for _, want := range []string{
		`a "Finish" button on each row, for agent where Stage is Open`,
		`a "Reopen" button on each row, for whoever may edit a ticket where Stage is Done`,
		`a "Delete" button on each row, for whoever may delete a ticket`,
		`no "Finish" button on each row`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the description does not say %q:\n%s", want, got)
		}
	}
}
