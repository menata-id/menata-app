package aiassist

import (
	"fmt"
	"slices"
	"strings"

	"menata.app/internal/domain"
	"menata.app/internal/installer"
)

// resolvePlace reads a wish to show the list on another screen against the screens the Application has. The screen is its menu item id or its name in any case; it is not the
// list's own screen, which already draws it. How many rows is 1 to 50 and the words of the link one line; a place is asked for alone.
func resolvePlace(g GeneratedListEdit, e installer.ListEdit, machine *domain.Machine, ctx ListEditContext) (installer.ListEdit, *ListEditRefusal) {
	if g.Only != nil || g.ClearOnly || g.Limit != nil || g.SortField != "" || g.Columns != nil || g.SeeAll != "" || g.RemoveSeeAll || len(g.AddActions)+len(g.RemoveActions) > 0 || g.ShowFigure != nil {
		return e, &ListEditRefusal{Message: "showing the list on another screen is a change of its own: ask for it alone"}
	}
	p := g.PlaceOn
	screen, refusal := resolveScreen(p.Screen, ctx)
	if refusal != nil {
		return e, refusal
	}
	found := []ScreenOption{screen}
	place := installer.PlaceEdit{Screen: found[0].ID, Remove: p.Remove}
	if p.Remove {
		e.Place = &place
		return e, nil
	}
	if p.Rows != nil {
		if *p.Rows < 1 || *p.Rows > 50 {
			return e, &ListEditRefusal{Message: "a place shows between 1 and 50 rows"}
		}
		place.Rows = *p.Rows
	}
	words := strings.TrimSpace(p.Words)
	if len([]rune(words)) > 80 || strings.ContainsAny(words, "\n\r\t") {
		return e, &ListEditRefusal{Message: "the words of the link to the whole list are one line of at most 80 characters"}
	}
	place.Words = words
	place.Label = strings.TrimSpace(ctx.ListName)
	if place.Label == "" {
		place.Label = machine.Name
	}
	e.Place = &place
	return e, nil
}

// resolveScreen reads the name a person gives a screen against the screens the Application has: its id or its name in any case, never the list's own screen, which already draws
// the list. What is wrong is said with the screens there are.
func resolveScreen(name string, ctx ListEditContext) (ScreenOption, *ListEditRefusal) {
	name = strings.TrimSpace(name)
	var found []ScreenOption
	for _, s := range ctx.Screens {
		if strings.EqualFold(s.Label, name) || s.ID == name {
			found = append(found, s)
		}
	}
	names := make([]string, 0, len(ctx.Screens))
	for _, s := range ctx.Screens {
		if s.ID != ctx.ListItem {
			names = append(names, s.Label)
		}
	}
	switch {
	case name == "":
		return ScreenOption{}, &ListEditRefusal{Message: "say which screen it is to be shown on; it may be " + strings.Join(names, ", ")}
	case len(found) == 0:
		return ScreenOption{}, &ListEditRefusal{Unplaceable: true, Message: fmt.Sprintf("no screen called %q in this application; it may be %s", name, strings.Join(names, ", "))}
	case len(found) > 1:
		return ScreenOption{}, &ListEditRefusal{Message: fmt.Sprintf("two screens are called %q, so the name does not say which; use the screen's id", name)}
	case found[0].ID == ctx.ListItem:
		return ScreenOption{}, &ListEditRefusal{Message: fmt.Sprintf("%q is the screen that draws this list already; name another one", found[0].Label)}
	}
	return found[0], nil
}

// placeWords says in words what a place does: where, how many of the newest, and the link.
func placeWords(p *installer.PlaceEdit, ctx ListEditContext) string {
	screen := p.Screen
	if i := slices.IndexFunc(ctx.Screens, func(s ScreenOption) bool { return s.ID == p.Screen }); i >= 0 {
		screen = ctx.Screens[i].Label
	}
	if p.Remove {
		return "no longer shown on " + screen
	}
	rows, words := p.Rows, strings.TrimSpace(p.Words)
	if rows == 0 {
		rows = 5
	}
	if words == "" {
		words = "See all"
	}
	return fmt.Sprintf("shown on %s: its newest %d records as a small table, with a link \"%s\" to the whole list", screen, rows, words)
}
