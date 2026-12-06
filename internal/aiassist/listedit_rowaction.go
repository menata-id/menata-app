package aiassist

import (
	"fmt"
	"slices"
	"strings"

	"menata.app/internal/domain"
	"menata.app/internal/installer"
)

// RowActionNames are the buttons a list over machine may have on each row, by the names a person reads: an edge that one click can run (an edge of the edit Action that asks
// for nothing before it moves a record) by its name, and Delete unless the Machine's records are never removed. Each name once; it is what the form and the assistant are told.
func RowActionNames(machine *domain.Machine) []string {
	var out []string
	for _, e := range machine.Transitions {
		if buttonEdge(machine, e) && !slices.Contains(out, edgeName(e)) {
			out = append(out, edgeName(e))
		}
	}
	if !machine.AppendOnly {
		out = append(out, "Delete")
	}
	return out
}

// RowActionsOf are the buttons the Table draws now that this editor owns -- a Button that runs an edge, by the edge's name, and a Button that deletes, as Delete -- in the
// order the page has them. An Edit popover, a link, or a form for an edge is the page's own and is not counted.
func RowActionsOf(table *domain.PageNode, machine *domain.Machine) []string {
	var out []string
	if table == nil || table.Type != string(domain.ComponentTable) {
		return out // the buttons inside a card are the card's, not a Table's row buttons
	}
	for _, c := range table.Children {
		if c.Type != string(domain.ComponentButton) || c.Binding == nil {
			continue
		}
		switch c.Binding.Write {
		case domain.PageWriteDelete:
			out = append(out, "Delete")
		case domain.PageWriteTransition:
			name := c.Binding.Transition
			for _, e := range machine.Transitions {
				if e.ID == c.Binding.Transition {
					name = edgeName(e)
				}
			}
			out = append(out, name)
		}
	}
	return out
}

func edgeName(e domain.Transition) string {
	if strings.TrimSpace(e.Name) != "" {
		return e.Name
	}
	return e.ID
}

// buttonEdge says whether a click can run e: it is an edge of the edit Action (the only kind a page's button takes) and asks for nothing first.
func buttonEdge(machine *domain.Machine, e domain.Transition) bool {
	return e.Action == domain.ActionEdit && len(machine.TransitionInputs(e)) == 0
}

// resolveRowActions reads the buttons a wish adds and takes away against the Machine's edges, each named once. A name is an edge's name in any case, or its id, or "Delete"; two
// edges of one name are not guessed between.
func resolveRowActions(g GeneratedListEdit, machine *domain.Machine) ([]installer.RowActionEdit, *ListEditRefusal) {
	var out []installer.RowActionEdit
	seen := map[string]string{} // the button, and whether it is being added or taken away
	for _, side := range []struct {
		names  []string
		remove bool
	}{{g.AddActions, false}, {g.RemoveActions, true}} {
		for _, raw := range side.names {
			name := strings.TrimSpace(raw)
			if name == "" {
				continue
			}
			a, refusal := rowActionNamed(machine, name, side.remove)
			if refusal != nil {
				return nil, refusal
			}
			key := a.Edge
			if a.Delete {
				key = "delete"
			}
			switch prior, ok := seen[key]; {
			case ok && (prior == "remove") != side.remove:
				return nil, &ListEditRefusal{Message: fmt.Sprintf("%q is both added and taken away", name)}
			case ok:
				return nil, &ListEditRefusal{Message: fmt.Sprintf("%q is named twice", name)}
			}
			seen[key] = map[bool]string{false: "add", true: "remove"}[side.remove]
			a.Remove = side.remove
			out = append(out, a)
		}
	}
	return out, nil
}

func rowActionNamed(machine *domain.Machine, name string, remove bool) (installer.RowActionEdit, *ListEditRefusal) {
	noun := strings.ToLower(strings.TrimSpace(machine.Name))
	if strings.EqualFold(name, "delete") {
		if machine.AppendOnly && !remove {
			return installer.RowActionEdit{}, &ListEditRefusal{Message: fmt.Sprintf("a %s is never changed or removed once written, so a row has no Delete button", noun)}
		}
		return installer.RowActionEdit{Delete: true, Label: "Delete", Confirm: "Delete this " + noun + "?"}, nil
	}
	var found []domain.Transition
	for _, e := range machine.Transitions {
		if strings.EqualFold(edgeName(e), name) || e.ID == name {
			found = append(found, e)
		}
	}
	switch len(found) {
	case 0:
		return installer.RowActionEdit{}, &ListEditRefusal{Unplaceable: true, Message: fmt.Sprintf("no button called %q for this list; it may have %s", name, strings.Join(RowActionNames(machine), ", "))}
	case 1:
	default:
		ids := make([]string, len(found))
		for i, e := range found {
			ids[i] = e.ID
		}
		return installer.RowActionEdit{}, &ListEditRefusal{Message: fmt.Sprintf("two edges are called %q (%s), so the name does not say which; name the edge by its id", name, strings.Join(ids, ", "))}
	}
	e := found[0]
	if !remove {
		switch {
		case e.Action != domain.ActionEdit:
			return installer.RowActionEdit{}, &ListEditRefusal{Message: fmt.Sprintf("%q is taken by the %s action, and a button on a list takes edit edges only", edgeName(e), e.Action)}
		case len(machine.TransitionInputs(e)) > 0:
			return installer.RowActionEdit{}, &ListEditRefusal{Message: fmt.Sprintf("%q asks for something before a %s moves on, so it is a form and not a button; draw it in the code view", edgeName(e), noun)}
		case machine.AppendOnly:
			return installer.RowActionEdit{}, &ListEditRefusal{Message: fmt.Sprintf("a %s is never changed or removed once written, so a row has no %q button", noun, edgeName(e))}
		}
	}
	return installer.RowActionEdit{Edge: e.ID, Label: edgeName(e)}, nil
}

// rowActionWords says what one button is and who it is for, from the Machine's own rules: an edge's roles and the state a record is in for it to be drawn, or whoever may
// delete. The page declares no roles of its own, so this is what a viewer will in fact see.
func rowActionWords(machine *domain.Machine, a installer.RowActionEdit) string {
	noun := strings.ToLower(strings.TrimSpace(machine.Name))
	label := a.Label
	if label == "" {
		label = "Delete"
	}
	if a.Remove {
		return fmt.Sprintf("no %q button on each row", label)
	}
	if a.Delete {
		return fmt.Sprintf("a %q button on each row, for whoever may delete a %s", label, noun)
	}
	who := "whoever may edit a " + noun
	where := ""
	for _, e := range machine.Transitions {
		if e.ID != a.Edge {
			continue
		}
		if len(e.Roles) > 0 {
			who = strings.Join(e.Roles, " or ")
		}
		if e.From != "" {
			for _, f := range machine.Fields {
				if f.ID == e.Field {
					where = " where " + f.Name + " is " + e.From
				}
			}
		}
	}
	return fmt.Sprintf("a %q button on each row, for %s%s", label, who, where)
}
