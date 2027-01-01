package composition

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"menata.app/internal/authorization"
	"menata.app/internal/data"
	"menata.app/internal/domain"
	"menata.app/internal/expression"
	"menata.app/internal/rendering"
)

// ViewGroupItem finds the navigation item of app that is one arrangement of a view group and is the screen the request is on:
// by id for a `page:` item, by the Machine's own route for the Board (a Board is a View of its Machine, not a page).
func ViewGroupItem(app domain.Application, machineID, navID string) (domain.NavigationItem, domain.ViewGroup, bool) {
	for _, item := range app.AllNavigation {
		if item.ViewGroup == "" {
			continue
		}
		if (navID != "" && item.ID == navID) || (navID == "" && item.Route == domain.MachineListRoute(machineID)) {
			g, ok := app.ViewGroupByID(item.ViewGroup)
			return item, g, ok
		}
	}
	return domain.NavigationItem{}, domain.ViewGroup{}, false
}

// ViewHeaderFor is the header a view group's screen draws (domain.ViewGroup) and the request parameters its page must be lowered
// with. The scope parameter is checked here, once, for every arrangement: a value that names no record of the scope Machine is
// dropped from the parameters (the screens show everything, as they do with none) rather than filtering to an empty page.
//
// Every number is counted, never typed: the totals from the group's aggregate Dataset (the whole set, scoped by the same
// parameter the screens carry), the scope's size from its Machine. One read of the scope's Dataset serves the menu, the title and the count.
func ViewHeaderFor(ctx context.Context, l *Loader, app domain.Application, item domain.NavigationItem, group domain.ViewGroup, viewer domain.Actor, params map[string]string, now time.Time) (*rendering.ViewHeader, map[string]string, error) {
	m := l.Machine(group.Machine)
	if m == nil {
		return nil, params, nil
	}
	out := make(map[string]string, len(params))
	for k, v := range params {
		out[k] = v
	}
	var scopeRecords []*data.Record
	var chosen *data.Record
	var scopeCount int
	var cut, pastCut bool
	scope := group.Scope
	var scopeMachine *domain.Machine
	if scope != nil {
		scopeMachine = l.Machine(scope.Machine)
		if scopeMachine == nil {
			return nil, params, nil
		}
		records, err := l.SelectDataset(ctx, scope.Dataset, expression.Context{Today: now.Format("2006-01-02")})
		if err != nil {
			return nil, params, err
		}
		scopeRecords, scopeCount = records, len(records)
		// A list cut at its Dataset's `limit:` is counted whole, and a choice past the cut is looked up on its own: the menu is a
		// window onto the records, not the set of them, so a project beyond it is neither uncounted nor "stale".
		if ds, ok := l.Dataset(scope.Dataset); ok && ds.Limit > 0 && len(records) >= ds.Limit {
			cut = true
			n, err := l.CountSelected(ctx, scope.Dataset, expression.Context{Today: now.Format("2006-01-02")})
			if err != nil {
				return nil, params, err
			}
			scopeCount = max(n, len(records))
		}
		if id := out[scope.Parameter]; id != "" {
			for _, r := range scopeRecords {
				if r.ID == id {
					chosen = r
				}
			}
			if chosen == nil && cut {
				if r, err := l.Record(ctx, scope.Machine, id); err == nil && r != nil {
					chosen, pastCut = r, true
				} else if err != nil && !errors.Is(err, data.ErrRecordNotFound) {
					return nil, params, err
				}
			}
			if chosen == nil {
				delete(out, scope.Parameter)
			}
		}
	}
	// Shared reading matter that says which project it is read for is still readable by someone who has no project yet.
	if item.ScopeOnly && scope != nil && len(scopeRecords) == 0 && !narrowedBy(l, item.Page, scope.Parameter) {
		menu, err := scopeMenuOf(ctx, l, item, scope, scopeMachine, nil, nil, false, false, viewer)
		if err != nil {
			return nil, params, err
		}
		return &rendering.ViewHeader{Title: headingOf(item), Scope: menu}, out, nil
	}
	// A screen of a scoped group is always about one record of the scope. Until one is chosen it offers the choices and reads nothing.
	if scope != nil && chosen == nil {
		menu, err := scopeMenuOf(ctx, l, item, scope, scopeMachine, scopeRecords, nil, cut, false, viewer)
		if err != nil {
			return nil, params, err
		}
		return &rendering.ViewHeader{Title: headingOf(item), Choose: menu}, out, nil
	}
	var total, complete int
	if !item.ScopeOnly {
		agg, err := l.AggregateDataset(ctx, group.Figures.Dataset, expression.Context{Parameters: out, Today: now.Format("2006-01-02")})
		if err != nil {
			return nil, params, err
		}
		total, complete = int(agg.Total[group.Figures.Total]), int(agg.Total[group.Figures.Complete])
	}

	h := &rendering.ViewHeader{Title: headingOf(item)}
	var parts []string
	if item.SummaryCounts {
		words := group.Words.TotalOther
		if total == 1 {
			words = group.Words.TotalOne
		}
		parts = append(parts, domain.FillCount(words, total))
		if board, ok := m.BoardView(); ok && item.Route == domain.MachineListRoute(m.ID) {
			if f, ok := m.FieldByID(board.GroupBy); ok {
				parts = append(parts, strings.ReplaceAll(group.Words.Grouped, domain.ViewFieldToken, f.Name))
			}
		}
		parts = append(parts, domain.FillCount(group.Words.Complete, complete))
	} else if item.Description != "" {
		parts = append(parts, item.Description)
	}
	if scope != nil {
		h.Preset = &rendering.ViewPreset{Field: scope.Field, Value: chosen.ID}
		h.Title = DisplayString(chosen.Values[scopeMachine.LabelField()])
		if scopeMachine.Membership != nil {
			h.Team = "/record-team?" + url.Values{"machine": {scopeMachine.ID}, "record": {chosen.ID}}.Encode()
		}
		if !item.ScopeOnly {
			parts = append(parts, scope.Phrase(true, scopeCount))
		}
	}
	h.Summary = strings.Join(parts, " · ")

	tabs := app.ViewGroupItems(group.ID)
	if item.ScopeOnly {
		tabs = nil
	}
	for _, it := range tabs {
		h.Tabs = append(h.Tabs, rendering.SegmentTab{Label: it.Label, Href: carryScope(group, out, it.Route), Current: it.ID == item.ID})
	}
	if scope != nil {
		menu, err := scopeMenuOf(ctx, l, item, scope, scopeMachine, scopeRecords, chosen, cut, pastCut, viewer)
		if err != nil {
			return nil, params, err
		}
		h.Scope = menu
	}
	return h, out, nil
}

// narrowedBy says a page reads a Dataset that the scope parameter narrows.
func narrowedBy(l *Loader, n *domain.PageNode, parameter string) bool {
	if n == nil {
		return false
	}
	if n.Binding != nil {
		if ds, ok := l.Dataset(n.Binding.Dataset); ok {
			for _, c := range ds.Where.Comparisons() {
				if c.Value == expression.SentinelParameterPrefix+parameter {
					return true
				}
			}
		}
	}
	for i := range n.Children {
		if narrowedBy(l, &n.Children[i], parameter) {
			return true
		}
	}
	return false
}

// headingOf is the title of a group's screen when no scope record names it.
func headingOf(item domain.NavigationItem) string {
	if item.Heading != "" {
		return item.Heading
	}
	return item.Label
}

// scopeMenuOf is the choices of a group's scope, and the form that makes one more -- offered only to a viewer who may create it,
// and the only thing a Workspace with none yet has to show.
func scopeMenuOf(ctx context.Context, l *Loader, item domain.NavigationItem, scope *domain.ViewScope, machine *domain.Machine, records []*data.Record, chosen *data.Record, cut, pastCut bool, viewer domain.Actor) (*rendering.ViewScopeMenu, error) {
	menu := &rendering.ViewScopeMenu{Label: scope.Switch}
	if scope.New != "" && authorization.AllowsAction(machine, domain.ActionCreate, nil, viewer) {
		relations, err := l.RelationOptions(ctx, machine)
		if err != nil {
			return nil, err
		}
		groups, err := l.GroupOptions(ctx, machine)
		if err != nil {
			return nil, err
		}
		menu.Create = &rendering.ScopeCreate{Label: scope.New, Machine: machine, Relations: relations, Groups: groups, Parameter: scope.Parameter}
	}
	label := machine.LabelField()
	entry := func(r *data.Record) rendering.ViewScopeItem {
		return rendering.ViewScopeItem{Label: DisplayString(r.Values[label]), Href: item.Route + "?" + url.Values{scope.Parameter: {r.ID}}.Encode(), Current: chosen != nil && chosen.ID == r.ID}
	}
	for _, r := range records {
		menu.Items = append(menu.Items, entry(r))
	}
	if cut && scope.More != "" {
		menu.More = domain.FillCount(scope.More, len(records))
	}
	if pastCut {
		menu.Items = append(menu.Items, entry(chosen))
	}
	return menu, nil
}

// carryScope is href with the request's scope choice added, for a link between two screens of the group: the choice is the
// viewer's, so it travels with them. A request with no choice, or a group with no scope, leaves the address as it was.
func carryScope(group domain.ViewGroup, params map[string]string, href string) string {
	if group.Scope == nil || params[group.Scope.Parameter] == "" {
		return href
	}
	base, query, _ := strings.Cut(href, "?")
	q, _ := url.ParseQuery(query)
	if q.Get(group.Scope.Parameter) != "" {
		return href
	}
	q.Set(group.Scope.Parameter, params[group.Scope.Parameter])
	return base + "?" + q.Encode()
}

// ViewCarry is what a `page:` of a view group asks of its links (ir.Resolver.Carry): a link to another screen of the same group
// keeps the scope choice. A link anywhere else (a record, another Application) is left alone.
func ViewCarry(app domain.Application, group domain.ViewGroup, params map[string]string) func(navID, href string) string {
	if group.Scope == nil {
		return nil
	}
	return func(navID, href string) string {
		for _, it := range app.ViewGroupItems(group.ID) {
			if it.ID == navID {
				return carryScope(group, params, href)
			}
		}
		return href
	}
}

// ScopeRecords narrows a group Machine's records to the scope choice -- the Board's half of the declaration the pages carry in
// their Datasets' where:. A group with no scope leaves them all; a scoped one with nothing chosen leaves none.
func ScopeRecords(group domain.ViewGroup, params map[string]string, records []*data.Record) []*data.Record {
	if group.Scope == nil {
		return records
	}
	want := params[group.Scope.Parameter]
	out := make([]*data.Record, 0, len(records))
	for _, r := range records {
		if want != "" && DisplayString(r.Values[group.Scope.Field]) == want {
			out = append(out, r)
		}
	}
	return out
}
