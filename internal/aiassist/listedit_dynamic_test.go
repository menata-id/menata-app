package aiassist

import (
	"strings"
	"testing"

	"menata.app/internal/domain"
	"menata.app/internal/expression"
	"menata.app/internal/installer"
)

// A condition is written in words a person uses, and read against the Field it is about (T1d). A person Field is compared with "me", a date Field with a date or "today",
// "today + 3", "today - 7", a status Field with one of its own options (in the case the person typed it) or "done", where the Machine says which option is done, a number with a
// number; "is empty" asks for no value; the ordered operators belong to dates and numbers and "contains" to text. What cannot be placed is refused in words that say what the
// Field does take, and nothing of it reaches the file.
func dynamicMachine() *domain.Machine {
	return &domain.Machine{ID: "mch_x", Name: "Task", Completion: &domain.Completion{Field: "fld_stage", Done: "Closed"}, Fields: []domain.Field{
		{ID: "fld_title", Name: "Title", Type: domain.FieldTypeText},
		{ID: "fld_owner", Name: "Assignee", Type: domain.FieldTypePerson},
		{ID: "fld_due", Name: "Due date", Type: domain.FieldTypeDate},
		{ID: "fld_hours", Name: "Hours", Type: domain.FieldTypeNumber},
		{ID: "fld_stage", Name: "Stage", Type: domain.FieldTypeStatus, Options: []string{"Open", "Closed", "On hold"}},
		{ID: "fld_kind", Name: "Kind", Type: domain.FieldTypeStatus, Options: []string{"a", "b"}},
	}}
}

func TestAConditionIsReadAgainstTheFieldItIsAbout(t *testing.T) {
	machine := dynamicMachine()
	ok := map[string]struct {
		in   GeneratedCondition
		want installer.Condition
		say  string
	}{
		"me":                   {GeneratedCondition{Field: "Assignee", Op: "equals", Value: "me"}, installer.Condition{Field: "fld_owner", Op: "equals", Value: "$current_user"}, "Assignee is me"},
		"not me, any case":     {GeneratedCondition{Field: "Assignee", Op: "not_equals", Value: " Me "}, installer.Condition{Field: "fld_owner", Op: "not_equals", Value: "$current_user"}, "Assignee is not me"},
		"before today":         {GeneratedCondition{Field: "Due date", Op: "lt", Value: "today"}, installer.Condition{Field: "fld_due", Op: "lt", Value: "$today"}, "Due date is before today"},
		"within three days":    {GeneratedCondition{Field: "Due date", Op: "lte", Value: "today + 3"}, installer.Condition{Field: "fld_due", Op: "lte", Value: "$today+3"}, "Due date is on or before today + 3 days"},
		"tomorrow, singular":   {GeneratedCondition{Field: "Due date", Op: "equals", Value: "Today+1"}, installer.Condition{Field: "fld_due", Op: "equals", Value: "$today+1"}, "Due date is today + 1 day"},
		"a week ago":           {GeneratedCondition{Field: "Due date", Op: "gte", Value: "today-7"}, installer.Condition{Field: "fld_due", Op: "gte", Value: "$today-7"}, "Due date is on or after today - 7 days"},
		"a date as written":    {GeneratedCondition{Field: "Due date", Op: "gt", Value: "2031-01-01"}, installer.Condition{Field: "fld_due", Op: "gt", Value: "2031-01-01"}, "Due date is after 2031-01-01"},
		"done":                 {GeneratedCondition{Field: "Stage", Op: "not_equals", Value: "done"}, installer.Condition{Field: "fld_stage", Op: "not_equals", Value: "$done"}, "Stage is not done"},
		"an option, any case":  {GeneratedCondition{Field: "Stage", Op: "equals", Value: "on hold"}, installer.Condition{Field: "fld_stage", Op: "equals", Value: "On hold"}, "Stage is On hold"},
		"empty takes no value": {GeneratedCondition{Field: "Due date", Op: "is_empty", Value: "ignored"}, installer.Condition{Field: "fld_due", Op: "is_empty"}, "Due date is empty"},
		"a number":             {GeneratedCondition{Field: "Hours", Op: "gte", Value: "40"}, installer.Condition{Field: "fld_hours", Op: "gte", Value: "40"}, "Hours is at least 40"},
		"text contains":        {GeneratedCondition{Field: "Title", Op: "contains", Value: " plan "}, installer.Condition{Field: "fld_title", Op: "contains", Value: "plan"}, "Title contains plan"},
		"text equals me":       {GeneratedCondition{Field: "Title", Op: "equals", Value: "me"}, installer.Condition{Field: "fld_title", Op: "equals", Value: "me"}, "Title is me"},
	}
	for name, c := range ok {
		got, refusal := ResolveListEdit(GeneratedListEdit{Only: &c.in}, machine, "ds_x", nil)
		if refusal != nil {
			t.Errorf("%s: refused: %s", name, refusal.Message)
			continue
		}
		if got.Where == nil || len(got.Where.All) != 1 || got.Where.All[0] != c.want {
			t.Errorf("%s: condition %+v, want %+v", name, got.Where, c.want)
		}
		if said := DescribeListEdit("Tasks", got, machine, nil); !strings.HasSuffix(said, c.say) {
			t.Errorf("%s: the sentence %q does not end with %q", name, said, c.say)
		}
	}
	refused := map[string]struct {
		in  GeneratedCondition
		say string
	}{
		"a person by name":              {GeneratedCondition{Field: "Assignee", Op: "equals", Value: "Casey"}, "me"},
		"a date in words":               {GeneratedCondition{Field: "Due date", Op: "lt", Value: "tomorrow"}, "today"},
		"a date with a bad offset":      {GeneratedCondition{Field: "Due date", Op: "lt", Value: "today + soon"}, "today"},
		"a number in words":             {GeneratedCondition{Field: "Hours", Op: "gte", Value: "many"}, "number"},
		"an option the Field lacks":     {GeneratedCondition{Field: "Stage", Op: "equals", Value: "pending"}, "Open, Closed, On hold"},
		"done where none is declared":   {GeneratedCondition{Field: "Kind", Op: "equals", Value: "done"}, "done"},
		"order on text":                 {GeneratedCondition{Field: "Title", Op: "lt", Value: "m"}, "dates and numbers"},
		"contains on a date":            {GeneratedCondition{Field: "Due date", Op: "contains", Value: "2031"}, "text"},
		"an operator nobody knows":      {GeneratedCondition{Field: "Title", Op: "starts_with", Value: "a"}, "equals"},
		"a sentinel of the runtime":     {GeneratedCondition{Field: "Title", Op: "equals", Value: "$parameters.q"}, "$"},
		"me on a field that is not one": {GeneratedCondition{Field: "Due date", Op: "equals", Value: "me"}, "today"},
	}
	for name, c := range refused {
		_, refusal := ResolveListEdit(GeneratedListEdit{Only: &c.in}, machine, "ds_x", nil)
		if refusal == nil || !strings.Contains(refusal.Message, c.say) {
			t.Errorf("%s: refusal %v, want it to say %q", name, refusal, c.say)
		}
	}
}

// What the model is told a list shows, and the sentences a person reads, use the same words for the conditions a list already carries.
func TestACarriedConditionIsToldInTheSameWords(t *testing.T) {
	machine := dynamicMachine()
	machine.Datasets = []domain.Dataset{{ID: "ds_x", Limit: 10, Where: whereOf(
		comparison("fld_owner", "equals", "$current_user"), comparison("fld_due", "lt", "$today+3"), comparison("fld_stage", "not_equals", "$done"), comparison("fld_due", "is_empty", ""))}}
	got := describeListNow(machine, "ds_x")
	for _, want := range []string{"only where Assignee is me", "only where Due date is before today + 3 days", "only where Stage is not done", "only where Due date is empty"} {
		if !strings.Contains(got, want) {
			t.Errorf("the list is told as %q, lacking %q", got, want)
		}
	}
}

// The schema asks the model for the operators and says what a value may be.
func TestTheSchemaOffersEveryOperatorAndTheWordsForAValue(t *testing.T) {
	only := generatedListConditionSchema
	for _, op := range []string{"equals", "not_equals", "contains", "is_empty", "lt", "lte", "gt", "gte"} {
		found := false
		for _, e := range only.Properties["op"].Enum {
			found = found || e == op
		}
		if !found {
			t.Errorf("the operator %q is not offered to the model", op)
		}
	}
	for _, key := range only.Required {
		if key == "value" {
			t.Error("a condition that takes no value (is_empty) must not be made to carry one")
		}
	}
	for _, want := range []string{"me", "today", "done"} {
		if !strings.Contains(only.Properties["value"].Description, want) {
			t.Errorf("the value's description does not teach %q", want)
		}
	}
}

func comparison(field, op, value string) expression.Comparison {
	return expression.Comparison{Field: field, Op: expression.Op(op), Value: value}
}

func whereOf(c ...expression.Comparison) *expression.Predicate { return &expression.Predicate{All: c} }
