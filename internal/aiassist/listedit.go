package aiassist

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"menata.app/internal/domain"
	"menata.app/internal/installer"
)

// GeneratedListEdit is one change to a list that is edited as text in the Workspace's own file (installer.EditList), asked for by a person in the inspector's form or by the
// assistant in a conversation: both are turned into the one installer.ListEdit by ResolveListEdit, so the two doors cannot disagree about what the same wish means.
// Everything is optional; what is left out is left as it is.
type GeneratedListEdit struct {
	// Item is the navigation item whose list this is.
	Item string `json:"item"`
	// Only is a condition of the person's own on the list ("only the ones not Closed"): a Field (its id or its name), how it compares, the value. It replaces the person's
	// own condition the list carries; the conditions the screen owns (its chips and search) stay.
	Only *GeneratedCondition `json:"only,omitempty"`
	// ClearOnly takes the person's own condition away.
	ClearOnly bool `json:"clear_only,omitempty"`
	// Limit is how many rows the list reads.
	Limit *int `json:"limit,omitempty"`
	// SortField and SortDirection order the list by one Field (an id or a name, or created_at or updated_at); direction is asc or desc, asc when empty.
	SortField     string `json:"sort_field,omitempty"`
	SortDirection string `json:"sort_direction,omitempty"`
	// Columns are the Table's columns to keep, by the names ColumnLabels gives them, in the order they are to be drawn; one left out is taken away. A nil slice leaves the
	// columns as they are; an empty one is refused (a list needs a column).
	Columns []string `json:"columns,omitempty"`
	// SeeAll is the words of a link after the list that opens the Machine's whole list ("See all notes"); RemoveSeeAll takes that link away. Not both.
	SeeAll       string `json:"see_all,omitempty"`
	RemoveSeeAll bool   `json:"remove_see_all,omitempty"`
}

// GeneratedCondition is one comparison of a Field with a value.
type GeneratedCondition struct {
	Field string `json:"field"`
	Op    string `json:"op"`
	Value string `json:"value"`
}

// ListEditRefusal says why a wish about a list cannot be placed. Unplaceable is the kind that names something the list does not have (a Field, a column), as opposed to
// a wish that is incomplete or empty; the sentence is for the person, never a code.
type ListEditRefusal struct {
	Unplaceable bool
	Message     string
}

func (r *ListEditRefusal) Error() string { return r.Message }

// TableListOf is the Machine, the Dataset and the Table of the first Table a page draws, "" when it draws none or its Dataset is on no Machine of machines. It is how the
// list a screen shows is found for a text edit: that needs the Dataset, not the model of the list ListOf reads.
func TableListOf(n *domain.PageNode, machines map[string]*domain.Machine) (machineID, dataset string, table *domain.PageNode) {
	if n == nil {
		return "", "", nil
	}
	if n.Kind == "component" && n.Type == string(domain.ComponentTable) && n.Binding != nil && n.Binding.Dataset != "" {
		for id, m := range machines {
			for _, d := range m.Datasets {
				if d.ID == n.Binding.Dataset {
					return id, d.ID, n
				}
			}
		}
	}
	for i := range n.Children {
		if machineID, dataset, table = TableListOf(&n.Children[i], machines); dataset != "" {
			return machineID, dataset, table
		}
	}
	return "", "", nil
}

// ColumnLabels names the columns of a Table the way a person is shown them, one a line: the column's header, else its Field's name, else "Column N"; a name that comes
// twice gets its place after it ("Title (2)"). A form and a conversation are drawn and read with the same names, so a name always points at one column.
func ColumnLabels(table *domain.PageNode, machine *domain.Machine) []string {
	names := map[string]string{}
	for _, f := range machine.Fields {
		names[f.ID] = f.Name
	}
	seen := map[string]int{}
	labels := make([]string, len(table.Columns))
	for i, c := range table.Columns {
		label := strings.TrimSpace(c.Header)
		if label == "" {
			label = names[c.Field]
		}
		if label == "" {
			label = "Column " + strconv.Itoa(i+1)
		}
		seen[label]++
		if seen[label] > 1 {
			label += " (" + strconv.Itoa(seen[label]) + ")"
		}
		labels[i] = label
	}
	return labels
}

// ResolveListEdit turns a wish about a list into the installer.ListEdit that carries it out, against the Machine the list is over, the Dataset it reads and the names of
// its Table's columns. A Field is taken by id or by name, and refused when two Fields answer to the name rather than guessed. Nothing is written.
func ResolveListEdit(g GeneratedListEdit, machine *domain.Machine, dataset string, labels []string) (installer.ListEdit, *ListEditRefusal) {
	e := installer.ListEdit{Dataset: dataset}
	fieldOf := func(name string, extra ...string) (string, bool) {
		name = strings.TrimSpace(name)
		if slices.Contains(extra, name) {
			return name, true
		}
		found := ""
		for _, f := range machine.Fields {
			if strings.EqualFold(name, f.Name) || name == f.ID {
				if found != "" && found != f.ID {
					return "", false // two Fields answer to this name: guessing one would put the wrong condition on the list
				}
				found = f.ID
			}
		}
		return found, found != ""
	}
	notAField := func(name string) *ListEditRefusal {
		return &ListEditRefusal{Unplaceable: true, Message: fmt.Sprintf("%q is not a field of %s, or more than one field has that name -- write the field's id instead", name, machine.Name)}
	}
	switch {
	case g.ClearOnly:
		e.Where = &installer.WhereEdit{} // the person's own condition goes; the screen's own stay
	case g.Only != nil && strings.TrimSpace(g.Only.Field) != "":
		id, ok := fieldOf(g.Only.Field)
		if !ok {
			return e, notAField(g.Only.Field)
		}
		value := strings.TrimSpace(g.Only.Value)
		if g.Only.Op == "" || value == "" {
			return e, &ListEditRefusal{Message: "a condition needs how it compares and the value to compare with"}
		}
		e.Where = &installer.WhereEdit{All: []installer.Condition{{Field: id, Op: g.Only.Op, Value: value}}}
	}
	if g.Limit != nil {
		if *g.Limit < 1 {
			return e, &ListEditRefusal{Message: "a list reads at least one record: write a whole number, 1 or more"}
		}
		n := *g.Limit
		e.Limit = &n
	}
	if name := strings.TrimSpace(g.SortField); name != "" {
		id, ok := fieldOf(name, "created_at", "updated_at")
		if !ok {
			return e, notAField(name)
		}
		direction := g.SortDirection
		if direction != "asc" && direction != "desc" {
			direction = "asc"
		}
		e.Sort = []installer.SortKey{{Field: id, Direction: direction}}
	}
	if g.Columns != nil {
		var keep []int
		for _, line := range g.Columns {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			at := slices.Index(labels, line)
			switch {
			case at < 0:
				return e, &ListEditRefusal{Unplaceable: true, Message: fmt.Sprintf("%q is not a column of this list; its columns are: %s", line, strings.Join(labels, ", "))}
			case slices.Contains(keep, at):
				return e, &ListEditRefusal{Message: fmt.Sprintf("%q is named twice: a column is drawn once", line)}
			}
			keep = append(keep, at)
		}
		if len(keep) == 0 {
			return e, &ListEditRefusal{Message: "a list needs at least one column"}
		}
		if !(len(keep) == len(labels) && slices.IsSorted(keep)) {
			e.Columns = keep // the columns as they are drawn are no change
		}
	}
	switch words := strings.TrimSpace(g.SeeAll); {
	case g.RemoveSeeAll && words != "":
		return e, &ListEditRefusal{Message: "the link to the whole list is either given its words or taken away, not both"}
	case g.RemoveSeeAll:
		e.SeeAll = &installer.SeeAllEdit{Remove: true}
	case words != "":
		if len([]rune(words)) > 80 || strings.ContainsAny(words, "\n\r\t") {
			return e, &ListEditRefusal{Message: "the words of the link to the whole list are one line of at most 80 characters"}
		}
		e.SeeAll = &installer.SeeAllEdit{Text: words}
	}
	if e.Where == nil && e.Limit == nil && e.Sort == nil && e.Columns == nil && e.SeeAll == nil {
		return e, &ListEditRefusal{Message: "there is nothing to change: ask for a condition, a number of rows, an order, other columns or a link to the whole list"}
	}
	return e, nil
}

// DescribeListEdit says in words what a resolved edit would do to the list named list, for a draft bar or a review: its condition, its rows, its order, its columns.
func DescribeListEdit(list string, e installer.ListEdit, machine *domain.Machine, labels []string) string {
	name := func(id string) string {
		for _, f := range machine.Fields {
			if f.ID == id {
				return f.Name
			}
		}
		return id
	}
	var parts []string
	if e.Where != nil {
		if len(e.Where.All)+len(e.Where.Any) == 0 {
			parts = append(parts, "no condition of its own")
		}
		for _, c := range append(slices.Clone(e.Where.All), e.Where.Any...) {
			parts = append(parts, "only where "+name(c.Field)+" "+opWords(c.Op)+" "+c.Value)
		}
	}
	if e.Limit != nil {
		parts = append(parts, fmt.Sprintf("reads %d rows", *e.Limit))
	}
	for _, k := range e.Sort {
		dir := "oldest or smallest first"
		if k.Direction == "desc" {
			dir = "newest or largest first"
		}
		parts = append(parts, "ordered by "+name(k.Field)+", "+dir)
	}
	if e.Columns != nil {
		var shown []string
		for _, i := range e.Columns {
			if i >= 0 && i < len(labels) {
				shown = append(shown, labels[i])
			}
		}
		parts = append(parts, "columns "+strings.Join(shown, ", "))
	}
	if e.SeeAll != nil {
		if e.SeeAll.Remove {
			parts = append(parts, "no link to the whole list")
		} else {
			parts = append(parts, "a link \""+e.SeeAll.Text+"\" to the whole list")
		}
	}
	return "list " + list + ": " + strings.Join(parts, "; ")
}

// opWords is a comparison in the words a person reads it in; an operator it does not know is shown as written.
func opWords(op string) string {
	switch op {
	case "equals":
		return "is"
	case "not_equals":
		return "is not"
	case "contains":
		return "contains"
	}
	return strings.ReplaceAll(op, "_", " ")
}
