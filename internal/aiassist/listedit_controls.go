package aiassist

import (
	"fmt"
	"slices"
	"strings"

	"menata.app/internal/domain"
	"menata.app/internal/installer"
)

// GeneratedControls is a wish about what the list's screen offers to narrow it by: chips over one status Field, a search box over some text Fields, each by name or id. What the wish
// leaves out stays as the list has it now; RemoveFilter and RemoveSearch take one away.
type GeneratedControls struct {
	FilterBy     string   `json:"filter_by,omitempty"`
	SearchIn     []string `json:"search_in,omitempty"`
	RemoveFilter bool     `json:"remove_filter,omitempty"`
	RemoveSearch bool     `json:"remove_search,omitempty"`
}

// ControlsOf are the chips and the search box a list has now, as the Fields they read: the Field its chips filter by ("" for none) and the Fields its box looks in. They are the
// optional comparisons of the list's Dataset over the filter and the search request, which is how the assistant's own lists and the builder write them.
func ControlsOf(machine *domain.Machine, dataset string) (filter string, search []string) {
	for _, d := range machine.Datasets {
		if d.ID != dataset || d.Where == nil {
			continue
		}
		for _, c := range d.Where.All {
			if c.Optional && c.Value == "$parameters.filter" && string(c.Op) == "equals" {
				filter = c.Field
			}
		}
		for _, c := range d.Where.Any {
			if c.Optional && c.Value == "$parameters.q" && string(c.Op) == "contains" {
				search = append(search, c.Field)
			}
		}
	}
	return filter, search
}

// resolveControls reads a wish about the chips and the search box: the Fields by name or id (two of one name not guessed between), chips over a status Field and a box over text
// Fields, at most four, and the wish asked for alone. The wish is laid over what the list has now (the context's Filter and Search), so asking for chips keeps the box.
func resolveControls(g GeneratedListEdit, e installer.ListEdit, machine *domain.Machine, ctx ListEditContext) (installer.ListEdit, *ListEditRefusal) {
	if g.Only != nil || g.ClearOnly || g.Limit != nil || g.SortField != "" || g.Columns != nil || g.SeeAll != "" || g.RemoveSeeAll || len(g.AddActions)+len(g.RemoveActions) > 0 || g.PlaceOn != nil || g.ShowFigure != nil {
		return e, &ListEditRefusal{Message: "a filter or a search box on the list is a change of its own: ask for it alone"}
	}
	w := g.Controls
	if w.FilterBy != "" && w.RemoveFilter || len(w.SearchIn) > 0 && w.RemoveSearch {
		return e, &ListEditRefusal{Message: "the chips or the search box are either given Fields or taken away, not both"}
	}
	fieldNamed := func(name string) (domain.Field, *ListEditRefusal) {
		var found []domain.Field
		for _, f := range machine.Fields {
			if strings.EqualFold(f.Name, name) || f.ID == name {
				found = append(found, f)
			}
		}
		switch {
		case len(found) == 0:
			return domain.Field{}, &ListEditRefusal{Unplaceable: true, Message: fmt.Sprintf("this list has no Field %q; write the Field's id instead", name)}
		case len(found) > 1:
			return domain.Field{}, &ListEditRefusal{Message: fmt.Sprintf("two Fields are called %q, so the name does not say which; write the Field's id instead", name)}
		}
		return found[0], nil
	}
	c := installer.ControlsEdit{Filter: ctx.Filter, Search: slices.Clone(ctx.Search)}
	switch {
	case w.RemoveFilter:
		c.Filter = ""
	case strings.TrimSpace(w.FilterBy) != "":
		f, refusal := fieldNamed(strings.TrimSpace(w.FilterBy))
		if refusal != nil {
			return e, refusal
		}
		if f.Type != domain.FieldTypeStatus {
			return e, &ListEditRefusal{Message: fmt.Sprintf("chips filter by a status Field, and %q is not one", f.Name)}
		}
		c.Filter = f.ID
	}
	switch {
	case w.RemoveSearch:
		c.Search = nil
	case len(w.SearchIn) > 0:
		c.Search = nil
		for _, name := range w.SearchIn {
			if strings.TrimSpace(name) == "" {
				continue
			}
			f, refusal := fieldNamed(strings.TrimSpace(name))
			if refusal != nil {
				return e, refusal
			}
			if f.Type != domain.FieldTypeText && f.Type != domain.FieldTypeLongText {
				return e, &ListEditRefusal{Message: fmt.Sprintf("a search box looks in text Fields, and %q is not one", f.Name)}
			}
			if slices.Contains(c.Search, f.ID) {
				return e, &ListEditRefusal{Message: fmt.Sprintf("%q is named twice: a search box looks in a Field once", f.Name)}
			}
			c.Search = append(c.Search, f.ID)
		}
		if len(c.Search) > 4 {
			return e, &ListEditRefusal{Message: "a search box looks in at most four Fields"}
		}
	}
	if c.Filter == ctx.Filter && slices.Equal(c.Search, ctx.Search) {
		return e, &ListEditRefusal{Message: "the list already has exactly these controls: there is nothing to change"}
	}
	names := map[string]string{}
	for _, f := range machine.Fields {
		names[f.ID] = f.Name
	}
	c.FilterName = names[c.Filter]
	for _, id := range c.Search {
		c.SearchNames = append(c.SearchNames, names[id])
	}
	if (c.Filter != "" && strings.TrimSpace(c.FilterName) == "") || slices.ContainsFunc(c.SearchNames, func(n string) bool { return strings.TrimSpace(n) == "" }) {
		return e, &ListEditRefusal{Message: "a Field the controls name has no name of its own to show: name the Field first"}
	}
	e.Controls = &c
	return e, nil
}

// controlsWords says in words what the controls would be: the chips and the box, or neither.
func controlsWords(c *installer.ControlsEdit, machine *domain.Machine) string {
	names := map[string]string{}
	for _, f := range machine.Fields {
		names[f.ID] = f.Name
	}
	var parts []string
	if c.Filter != "" {
		parts = append(parts, "filter chips by "+names[c.Filter])
	}
	if len(c.Search) > 0 {
		var in []string
		for _, id := range c.Search {
			in = append(in, names[id])
		}
		parts = append(parts, "a search box over "+strings.Join(in, ", "))
	}
	if len(parts) == 0 {
		return "no filter chips or search box"
	}
	return "above it: " + strings.Join(parts, " and ")
}
