package aiassist

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"menata.app/internal/domain"
	"menata.app/internal/expression"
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
	// AddActions and RemoveActions are the buttons each row of the Table draws, by the names RowActionNames gives them: an edge's ("Finish") or "Delete". Who is shown a
	// button, and on which records, is what the Machine's rules say for the edge, so a wish does not name roles.
	AddActions    []string `json:"add_actions,omitempty"`
	RemoveActions []string `json:"remove_actions,omitempty"`
	// PlaceOn shows the list on another screen of the Application (a small Table of its newest records and a link to the whole list), or takes it away. It is asked for alone.
	PlaceOn *GeneratedPlace `json:"place_on,omitempty"`
	// ShowFigure shows a figure of the list on another screen as a Metric (how many records, or the total of a number Field), or takes it away. It is asked for alone.
	ShowFigure *GeneratedFigure `json:"show_figure,omitempty"`
	// Controls gives the list chips and a search box above it, or takes them away. It is asked for alone.
	Controls *GeneratedControls `json:"controls,omitempty"`
}

// GeneratedPlace is a list shown on another screen: the screen by its menu item id or its name, how many of the newest records (1 to 50, 5 when left out), the words of the link
// to the whole list ("See all" when left out), or Remove to take it away.
type GeneratedPlace struct {
	Screen string `json:"screen"`
	Rows   *int   `json:"rows,omitempty"`
	Words  string `json:"words,omitempty"`
	Remove bool   `json:"remove,omitempty"`
}

// ScreenOption is a screen of the Application a list may be shown on.
type ScreenOption struct{ ID, Label string }

// ListEditContext is what a wish needs to know besides the Machine: the screens the Application has (the list's own among them) and the name of the list's own screen, which the
// place borrows for its heading.
type ListEditContext struct {
	// Cards says the list is drawn as cards (a Collection), which have no columns.
	Cards bool
	// Filter and Search are the Fields the list's chips filter by and its search box looks in now.
	Filter   string
	Search   []string
	Screens  []ScreenOption
	ListItem string
	ListName string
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

// DrawnList is the list a screen draws, as a text edit changes it: the Machine and the Dataset, the node that draws it and whether that is a list of cards (a Collection) rather than a
// Table. Many is how many lists of cards the screen draws when there is no Table and more than one, so that none is the list: which is meant cannot be told.
type DrawnList struct {
	MachineID, Dataset string
	Node               *domain.PageNode
	Cards              bool
	Many               int
}

// DrawnListOf is the list a page draws: its first Table, else its one list of cards over a records Dataset of a Machine of machines. A Table keeps the place it always had; cards
// are the list only where there is no Table and exactly one of them.
func DrawnListOf(n *domain.PageNode, machines map[string]*domain.Machine) DrawnList {
	if machineID, dataset, table := TableListOf(n, machines); dataset != "" {
		return DrawnList{MachineID: machineID, Dataset: dataset, Node: table}
	}
	var found []DrawnList
	var walk func(*domain.PageNode)
	walk = func(n *domain.PageNode) {
		if n == nil {
			return
		}
		if n.Kind == "component" && n.Type == string(domain.ComponentCollection) && n.Binding != nil && n.Binding.Dataset != "" && (n.Binding.Rows == "" || n.Binding.Rows == "records") {
			for id, m := range machines {
				if slices.ContainsFunc(m.Datasets, func(d domain.Dataset) bool { return d.ID == n.Binding.Dataset }) {
					found = append(found, DrawnList{MachineID: id, Dataset: n.Binding.Dataset, Node: n, Cards: true})
					break
				}
			}
		}
		for i := range n.Children {
			walk(&n.Children[i])
		}
	}
	walk(n)
	switch len(found) {
	case 0:
		return DrawnList{}
	case 1:
		return found[0]
	}
	return DrawnList{Many: len(found)}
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
func ResolveListEdit(g GeneratedListEdit, machine *domain.Machine, dataset string, labels []string, ctx ...ListEditContext) (installer.ListEdit, *ListEditRefusal) {
	e := installer.ListEdit{Dataset: dataset}
	var c ListEditContext
	if len(ctx) > 0 {
		c = ctx[0]
	}
	if g.Controls != nil {
		return resolveControls(g, e, machine, c)
	}
	if g.ShowFigure != nil {
		return resolveFigure(g, e, machine, c)
	}
	if c.Cards {
		if refusal := cardsRefusal(g); refusal != nil {
			return e, refusal
		}
	}
	if g.PlaceOn != nil {
		return resolvePlace(g, e, machine, c)
	}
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
		cond, refusal := resolveCondition(machine, id, *g.Only)
		if refusal != nil {
			return e, refusal
		}
		e.Where = &installer.WhereEdit{All: []installer.Condition{cond}}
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
	if g.Columns != nil && !c.Cards { // cards have no columns; cardsRefusal has said so to a wish that named one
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
	if actions, refusal := resolveRowActions(g, machine); refusal != nil {
		return e, refusal
	} else if len(actions) > 0 {
		e.RowActions = actions
	}
	if e.Where == nil && e.Limit == nil && e.Sort == nil && e.Columns == nil && e.SeeAll == nil && e.RowActions == nil {
		return e, &ListEditRefusal{Message: "there is nothing to change: ask for a condition, a number of rows, an order, other columns, a link to the whole list or a button on each row"}
	}
	return e, nil
}

// cardsRefusal is what a list drawn as cards cannot be asked for, in words: columns, buttons on each row and a small Table on another screen all need the columns of a Table. A columns
// box with nothing in it asks for nothing (a form sends it whatever the list), so it is not refused.
func cardsRefusal(g GeneratedListEdit) *ListEditRefusal {
	const why = "this list is drawn as cards, which have no columns, no buttons on a row and no small Table to show elsewhere"
	for _, line := range g.Columns {
		if strings.TrimSpace(line) != "" {
			return &ListEditRefusal{Message: why + ", so " + fmt.Sprintf("%q is not a column of it", strings.TrimSpace(line))}
		}
	}
	for _, names := range [][]string{g.AddActions, g.RemoveActions} {
		for _, name := range names {
			if strings.TrimSpace(name) != "" {
				return &ListEditRefusal{Message: why}
			}
		}
	}
	if g.PlaceOn != nil {
		return &ListEditRefusal{Message: why}
	}
	return nil
}

// DescribeListEdit says in words what a resolved edit would do to the list named list, for a draft bar or a review: its condition, its rows, its order, its columns.
func DescribeListEdit(list string, e installer.ListEdit, machine *domain.Machine, labels []string, ctx ...ListEditContext) string {
	if e.Controls != nil {
		return "list " + list + ": " + controlsWords(e.Controls, machine)
	}
	if e.Place != nil {
		var c ListEditContext
		if len(ctx) > 0 {
			c = ctx[0]
		}
		return "list " + list + ": " + placeWords(e.Place, c)
	}
	if e.Metric != nil {
		var c ListEditContext
		if len(ctx) > 0 {
			c = ctx[0]
		}
		return "list " + list + ": " + figureWords(e.Metric, machine, c)
	}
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
			parts = append(parts, "only where "+conditionWords(machine, c.Field, c.Op, c.Value))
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
	for _, a := range e.RowActions {
		parts = append(parts, rowActionWords(machine, a))
	}
	return "list " + list + ": " + strings.Join(parts, "; ")
}

// conditionOps are the comparisons a person may ask for, by the names the loader knows them under.
var conditionOps = []string{"equals", "not_equals", "contains", "is_empty", "lt", "lte", "gt", "gte"}

// resolveCondition reads one wish of a condition against the Field it is about: how it compares is one of conditionOps and suits the Field's type, and the value is read in the
// words a person uses -- "me" for a person, a date or "today", "today + 3", "today - 7" for a date, one of its own options (in any case) or "done" for a status, a number for a
// number -- into what the loader reads. Anything else is refused in words that say what the Field takes.
func resolveCondition(machine *domain.Machine, fieldID string, c GeneratedCondition) (installer.Condition, *ListEditRefusal) {
	var f *domain.Field
	for i := range machine.Fields {
		if machine.Fields[i].ID == fieldID {
			f = &machine.Fields[i]
		}
	}
	cannot := func(format string, args ...any) (installer.Condition, *ListEditRefusal) {
		return installer.Condition{}, &ListEditRefusal{Unplaceable: true, Message: fmt.Sprintf(format, args...)}
	}
	op := strings.TrimSpace(c.Op)
	if op == "" {
		return installer.Condition{}, &ListEditRefusal{Message: "a condition needs how it compares and the value to compare with"}
	}
	if !slices.Contains(conditionOps, op) {
		return cannot("%q is not a way to compare: it is one of %s", op, strings.Join(conditionOps, ", "))
	}
	typ := domain.FieldTypeText
	if f != nil && f.Type != "" {
		typ = f.Type // a Field with no type (a bare fixture) is read as text
	}
	name := fieldID
	if f != nil {
		name = f.Name
	}
	switch {
	case op == "is_empty":
		return installer.Condition{Field: fieldID, Op: op}, nil
	case op == "contains" && typ != domain.FieldTypeText && typ != domain.FieldTypeLongText:
		return cannot("contains is for text: %s is a %s field", name, typ)
	case slices.Contains([]string{"lt", "lte", "gt", "gte"}, op) && typ != domain.FieldTypeDate && !typ.IsNumeric():
		return cannot("before, after, at least and at most are for dates and numbers: %s is a %s field", name, typ)
	}
	raw := strings.TrimSpace(c.Value)
	if raw == "" {
		return installer.Condition{}, &ListEditRefusal{Message: "a condition needs how it compares and the value to compare with"}
	}
	if strings.HasPrefix(raw, "$") {
		return cannot("%q is not words: write what the value means (me, today, done, a date, a number or a word)", raw)
	}
	lower := strings.ToLower(raw)
	switch {
	case typ == domain.FieldTypePerson:
		if lower != "me" {
			return cannot("a person is compared with me (is me, is not me): %q names no one the runtime can match", raw)
		}
		return installer.Condition{Field: fieldID, Op: op, Value: "$current_user"}, nil
	case typ == domain.FieldTypeDate:
		value, ok := dateValue(raw)
		if !ok {
			return cannot("a date is written as 2031-01-31, today, today + 3 or today - 7: %q is none of these", raw)
		}
		return installer.Condition{Field: fieldID, Op: op, Value: value}, nil
	case typ.IsNumeric():
		if _, err := strconv.ParseFloat(raw, 64); err != nil {
			return cannot("%s is a number: %q is not one", name, raw)
		}
		return installer.Condition{Field: fieldID, Op: op, Value: raw}, nil
	case typ == domain.FieldTypeStatus && f != nil:
		if lower == "done" && machine.Completion != nil && machine.Completion.Field == f.ID {
			return installer.Condition{Field: fieldID, Op: op, Value: "$done"}, nil
		}
		for _, o := range f.Options {
			if strings.EqualFold(o, raw) {
				return installer.Condition{Field: fieldID, Op: op, Value: o}, nil
			}
		}
		if lower == "done" {
			return cannot("this Machine does not say which %s means done: use one of %s", name, strings.Join(f.Options, ", "))
		}
		return cannot("%s is one of %s: %q is none of them", name, strings.Join(f.Options, ", "), raw)
	}
	return installer.Condition{Field: fieldID, Op: op, Value: raw}, nil
}

var todayWords = regexp.MustCompile(`^today(?:\s*([+-])\s*(\d+))?$`)

// dateValue reads a date as a person writes it into what the loader compares with: "today", "today + 3" and "today - 7" are `$today`, `$today+3` and `$today-7`; a date
// written 2031-01-31 stays as it is.
func dateValue(raw string) (string, bool) {
	lower := strings.ToLower(strings.TrimSpace(raw))
	if m := todayWords.FindStringSubmatch(lower); m != nil {
		if m[1] == "" {
			return "$today", true
		}
		n, err := strconv.Atoi(m[2])
		if err != nil || n > expression.MaxTodayOffsetDays {
			return "", false
		}
		return "$today" + m[1] + strconv.Itoa(n), true
	}
	if _, err := time.Parse("2006-01-02", raw); err == nil {
		return raw, true
	}
	return "", false
}

// conditionWords says a comparison in the words a person reads it in: "Assignee is me", "Due date is on or before today + 3 days", "Stage is not done", "Hours is at least 40".
func conditionWords(machine *domain.Machine, fieldID, op, value string) string {
	name, typ := fieldID, domain.FieldTypeText
	for _, f := range machine.Fields {
		if f.ID == fieldID {
			name = f.Name
			if f.Type != "" {
				typ = f.Type
			}
		}
	}
	var how string
	switch op {
	case "equals":
		how = "is"
	case "not_equals":
		how = "is not"
	case "contains":
		how = "contains"
	case "is_empty":
		return name + " is empty"
	case "lt", "lte", "gt", "gte":
		words := map[string][2]string{"lt": {"is before", "is less than"}, "lte": {"is on or before", "is at most"}, "gt": {"is after", "is more than"}, "gte": {"is on or after", "is at least"}}[op]
		how = words[1]
		if typ == domain.FieldTypeDate {
			how = words[0]
		}
	default:
		how = strings.ReplaceAll(op, "_", " ")
	}
	return name + " " + how + " " + valueWords(value)
}

// valueWords is a value the way a person says it: the loader's references back into words.
func valueWords(value string) string {
	switch {
	case value == "$current_user":
		return "me"
	case value == "$done":
		return "done"
	case strings.HasPrefix(value, "$today"):
		days, ok := expression.TodayOffset(value)
		switch {
		case !ok:
			return value
		case days == 0:
			return "today"
		case days > 0:
			return "today + " + strconv.Itoa(days) + dayWord(days)
		default:
			return "today - " + strconv.Itoa(-days) + dayWord(-days)
		}
	}
	return value
}

func dayWord(n int) string {
	if n == 1 {
		return " day"
	}
	return " days"
}
