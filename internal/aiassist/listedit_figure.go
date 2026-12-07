package aiassist

import (
	"fmt"
	"strings"

	"menata.app/internal/domain"
	"menata.app/internal/installer"
)

// GeneratedFigure is a figure of the list shown on another screen as a Metric: how many records it holds, or the total of a number Field ("Amount"), under the words it is called by
// (the list's name, or the Field's, when left out), or Remove to take it off that screen.
type GeneratedFigure struct {
	Screen string `json:"screen"`
	Label  string `json:"label,omitempty"`
	// Sum is a number or money Field of the Machine, by its name or id; empty counts the records.
	Sum    string `json:"sum,omitempty"`
	Remove bool   `json:"remove,omitempty"`
}

// resolveFigure reads a wish to show a figure of the list on another screen: the screen as for a place, the Field to add up (a number or money Field of the Machine, by name or id,
// two of one name not guessed between), the words it is called by, and the wish asked for alone.
func resolveFigure(g GeneratedListEdit, e installer.ListEdit, machine *domain.Machine, ctx ListEditContext) (installer.ListEdit, *ListEditRefusal) {
	if g.Only != nil || g.ClearOnly || g.Limit != nil || g.SortField != "" || g.Columns != nil || g.SeeAll != "" || g.RemoveSeeAll || len(g.AddActions)+len(g.RemoveActions) > 0 || g.PlaceOn != nil || g.Controls != nil {
		return e, &ListEditRefusal{Message: "showing a figure of the list on another screen is a change of its own: ask for it alone"}
	}
	f := g.ShowFigure
	screen, refusal := resolveScreen(f.Screen, ctx)
	if refusal != nil {
		return e, refusal
	}
	m := installer.MetricEdit{Screen: screen.ID, Remove: f.Remove}
	var field *domain.Field
	if name := strings.TrimSpace(f.Sum); name != "" {
		var found []domain.Field
		for _, fd := range machine.Fields {
			if strings.EqualFold(fd.Name, name) || fd.ID == name {
				found = append(found, fd)
			}
		}
		switch {
		case len(found) == 0:
			return e, &ListEditRefusal{Unplaceable: true, Message: fmt.Sprintf("this list has no Field %q to add up; write the Field's id instead", name)}
		case len(found) > 1:
			return e, &ListEditRefusal{Message: fmt.Sprintf("two Fields are called %q, so the name does not say which; write the Field's id instead", name)}
		case found[0].Type != domain.FieldTypeNumber && found[0].Type != domain.FieldTypeMoney:
			return e, &ListEditRefusal{Message: fmt.Sprintf("%q is not a number or an amount, so it cannot be added up; a figure can count the records instead", found[0].Name)}
		}
		field = &found[0]
		m.Sum = field.ID
	}
	if !f.Remove {
		label := strings.TrimSpace(f.Label)
		switch {
		case label == "" && field != nil:
			label = field.Name
		case label == "":
			label = strings.TrimSpace(ctx.ListName)
		}
		if label == "" {
			label = machine.Name
		}
		if len([]rune(label)) > 80 || strings.ContainsAny(label, "\n\r\t") {
			return e, &ListEditRefusal{Message: "the words of a figure are one line of at most 80 characters"}
		}
		m.Label = label
	}
	e.Metric = &m
	return e, nil
}

// figureWords says in words what a figure does: where, what it counts or adds up, and what it is called.
func figureWords(m *installer.MetricEdit, machine *domain.Machine, ctx ListEditContext) string {
	screen := m.Screen
	for _, s := range ctx.Screens {
		if s.ID == m.Screen {
			screen = s.Label
		}
	}
	if m.Remove {
		return "its figure no longer shown on " + screen
	}
	what := "how many records it holds"
	if m.Sum != "" {
		what = "the total of " + m.Sum
		for _, f := range machine.Fields {
			if f.ID == m.Sum {
				what = "the total of " + f.Name
			}
		}
	}
	return fmt.Sprintf("a figure shown on %s: %s, called \"%s\"", screen, what, m.Label)
}
