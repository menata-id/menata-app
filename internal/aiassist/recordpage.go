package aiassist

import (
	"slices"
	"strings"
)

// A record's page is designed, never derived from the Field list: the model says for each Machine what the page of one record
// shows, or that it needs none (child rows edited on their parent). The writer turns that answer into a navigation item with
// `record_of:`, its Datasets and one `page:` of a fixed shape: the title, where the record stands and the steps it may take,
// an edit form, the chosen facts, the chosen child lists with their add buttons, and the history.

// GeneratedRecordPage is the model's answer for one Machine: None, or a title Field with what else the page shows.
type GeneratedRecordPage struct {
	// None says this Machine's records are read and edited on another record's page (written as `record_page: none`).
	None bool `json:"none,omitempty"`
	// Title is the Field the page is headed by.
	Title string `json:"title,omitempty"`
	// Facts are the other Fields the page shows, in order.
	Facts []string `json:"facts,omitempty"`
	// Lists are the records of other Machines that belong to this one, each with the columns its table shows.
	Lists []GeneratedRecordList `json:"lists,omitempty"`
}

// GeneratedRecordList is one child list: a Machine with exactly one relation Field back to the page's Machine.
type GeneratedRecordList struct {
	Machine string   `json:"machine"`
	Columns []string `json:"columns"`
}

// CheckProposal is Validate plus what is asked of a model's answer and not of stored metadata: every Machine it adds says what
// the page of one record shows. The conversation sends a failing proposal back to the model; a change already accepted is
// written and re-checked with Validate.
func CheckProposal(change GeneratedChange, existing ExistingState) error {
	if err := Validate(change, existing); err != nil {
		return err
	}
	if change.ListEdit != nil || change.Application == nil {
		return nil
	}
	var issues []Issue
	for _, m := range change.Application.Machines {
		if change.Kind == KindUpdateApplication && existing.MachineIDs[m.ID] {
			continue
		}
		if m.RecordPage == nil {
			issues = append(issues, atf(machineAt(m.ID), "machine %q has no record_page: say what the page of one of its records shows (title, facts, lists), or {\"none\": true} for child rows that are read and edited on their parent's page", m.ID))
		}
	}
	if len(issues) > 0 {
		return &ValidationError{Issues: issues}
	}
	return nil
}

// validateRecordPages holds each stated page of a Machine in add (the ones the change brings) to the Machines it brings with
// it: what it names is there, and a child list has one way back. An installed Machine's page is not written by a change.
func validateRecordPages(app *GeneratedApplication, add map[string]bool) []Issue {
	machines := map[string]GeneratedMachine{}
	for _, m := range app.Machines {
		if !add[m.ID] {
			continue
		}
		machines[m.ID] = m
	}
	var issues []Issue
	for _, m := range app.Machines {
		p := m.RecordPage
		if p == nil || !add[m.ID] {
			continue
		}
		address := machineAt(m.ID)
		if p.None {
			if p.Title != "" || len(p.Facts) > 0 || len(p.Lists) > 0 {
				issues = append(issues, atf(address, "machine %q record_page says none and also designs a page: keep one", m.ID))
			}
			continue
		}
		own := fieldIDs(m)
		if !own[p.Title] {
			issues = append(issues, atf(address, "machine %q record_page title %q is not one of its fields", m.ID, p.Title).allowingSet(own))
		}
		for _, f := range p.Facts {
			if !own[f] {
				issues = append(issues, atf(address, "machine %q record_page fact %q is not one of its fields", m.ID, f).allowingSet(own))
			}
		}
		seen := map[string]bool{}
		for _, l := range p.Lists {
			child, ok := machines[l.Machine]
			if !ok || seen[l.Machine] {
				issues = append(issues, atf(address, "machine %q record_page lists %q, which is not a machine this change adds, listed once", m.ID, l.Machine))
				continue
			}
			seen[l.Machine] = true
			if relationBack(child, m.ID) == "" {
				issues = append(issues, atf(address, "machine %q record_page lists %q, which needs exactly one relation field pointing back at %q", m.ID, l.Machine, m.ID))
			}
			columns := fieldIDs(child)
			if len(l.Columns) == 0 {
				issues = append(issues, atf(address, "machine %q record_page list %q has no columns", m.ID, l.Machine).allowingSet(columns))
			}
			for _, c := range l.Columns {
				if !columns[c] {
					issues = append(issues, atf(address, "machine %q record_page list %q column %q is not one of that machine's fields", m.ID, l.Machine, c).allowingSet(columns))
				}
			}
		}
	}
	return issues
}

func fieldIDs(m GeneratedMachine) map[string]bool {
	out := make(map[string]bool, len(m.Fields))
	for _, f := range m.Fields {
		out[f.ID] = true
	}
	return out
}

// relationBack is m's one relation Field naming target, or "" when it has none or several.
func relationBack(m GeneratedMachine, target string) string {
	found := ""
	for _, f := range m.Fields {
		if f.Type == "relation" && f.RelatedMachine == target {
			if found != "" {
				return ""
			}
			found = f.ID
		}
	}
	return found
}

// recordPages is what an application's stated pages are written as: the navigation items, and the Datasets each Machine's file
// gains. Only Machines in add get one (all of a new application's; an update's new ones).
type recordPages struct {
	nav      []navItemDoc
	datasets map[string][]datasetDoc
}

// recordPageListLimit bounds a child list on a record page.
const recordPageListLimit = 100

func planRecordPages(app *GeneratedApplication, add map[string]bool, menu []GeneratedMenuItem, menuIDs []string, taken map[string]bool) recordPages {
	out := recordPages{datasets: map[string][]datasetDoc{}}
	machines := map[string]GeneratedMachine{}
	for _, m := range app.Machines {
		machines[m.ID] = m
	}
	hasPage := func(id string) bool {
		p := machines[id].RecordPage
		return p != nil && !p.None
	}
	appName := strings.TrimPrefix(app.ID, "app_")
	for _, m := range app.Machines {
		if !add[m.ID] || !hasPage(m.ID) {
			continue
		}
		navID := uniqueNavID("nav_"+appName+"_"+strings.TrimPrefix(m.ID, "mch_")+"_record", taken)
		taken[navID] = true
		stem := "ds_" + strings.TrimPrefix(navID, "nav_")
		one := stem + "_one"
		out.datasets[m.ID] = append(out.datasets[m.ID], datasetDoc{
			ID: one, Select: "records", Where: &wherePredDoc{Field: "id", Op: "equals", Value: "$parameters.id"}, Limit: 1,
		})
		lists := map[string]string{}
		for _, l := range m.RecordPage.Lists {
			ds := stem + "_" + strings.TrimPrefix(l.Machine, "mch_")
			lists[l.Machine] = ds
			out.datasets[l.Machine] = append(out.datasets[l.Machine], datasetDoc{
				ID: ds, Select: "records",
				Where: &wherePredDoc{Field: relationBack(machines[l.Machine], m.ID), Op: "equals", Value: "$parameters.id"},
				Limit: recordPageListLimit,
			})
		}
		page := recordPageNode(m, machines, hasPage, one, lists)
		item := navItemDoc{ID: navID, Label: m.Name, Route: "/pages/" + navID, RecordOf: m.ID, Page: &page}
		// Deleting the record returns to the Machine's own menu entry, when it has one.
		for i, n := range menu {
			if n.MachineID == m.ID {
				item.BackTo = menuIDs[i]
				break
			}
		}
		out.nav = append(out.nav, item)
	}
	return out
}

// askable reports whether a Form may ask for f: what the runtime writes itself is not asked, and neither is a status a
// declared step moves.
func askable(m GeneratedMachine, f GeneratedField) bool {
	if f.Compute != nil || f.Stamp != "" || f.Type == "file" {
		return false
	}
	return !slices.ContainsFunc(m.Transitions, func(t GeneratedTransition) bool { return t.Field == f.ID })
}

func recordPageNode(m GeneratedMachine, machines map[string]GeneratedMachine, hasPage func(string) bool, one string, lists map[string]string) pageNodeDoc {
	p := m.RecordPage
	top := []pageNodeDoc{{Static: "heading", From: map[string]string{"text": "field:" + p.Title}}}
	if len(m.Transitions) > 0 {
		status := m.Transitions[0].Field
		top = append(top, pageNodeDoc{Component: "Stepper", Label: fieldName(m, status), From: map[string]string{"steps": "steps:" + status}})
	}
	var actions []pageNodeDoc
	for _, t := range m.Transitions {
		actions = append(actions, pageNodeDoc{
			Component: "Button", Variant: "primary", From: map[string]string{"describes": "title"},
			Binding: &pageBindingDoc{Write: "transition", Transition: t.ID},
		})
	}
	var edited []string
	for _, id := range append([]string{p.Title}, p.Facts...) {
		for _, f := range m.Fields {
			if f.ID == id && askable(m, f) && !slices.Contains(edited, id) {
				edited = append(edited, id)
			}
		}
	}
	if len(edited) > 0 {
		actions = append(actions, popover("Edit", "Edit "+m.Name, pageNodeDoc{
			Component: "Form", Submit: "Save", Fields: edited, Binding: &pageBindingDoc{Write: "update"},
		}))
	}
	if len(actions) > 0 {
		top = append(top, pageNodeDoc{Layout: "row", Children: actions})
	}
	for _, id := range p.Facts {
		top = append(top,
			pageNodeDoc{Static: "overline", Text: fieldName(m, id)},
			pageNodeDoc{Static: "paragraph", From: map[string]string{"text": "field:" + id}})
	}
	children := []pageNodeDoc{{
		Component: "Collection", Gap: "default", Binding: &pageBindingDoc{Dataset: one, Rows: "records"},
		Children: []pageNodeDoc{{Layout: "stack", Gap: "default", Children: top}},
	}}
	for _, l := range p.Lists {
		child := machines[l.Machine]
		var columns []tableColumnDoc
		for i, id := range l.Columns {
			c := tableColumnDoc{Header: fieldName(child, id), Field: id}
			if i == 0 && hasPage(child.ID) {
				c.Href = "record"
			}
			columns = append(columns, c)
		}
		binding := &pageBindingDoc{Dataset: lists[l.Machine], Rows: "records"}
		children = append(children,
			pageNodeDoc{Component: "Table", Label: child.Name, Empty: listEmptyWords, Framed: true, Columns: columns, Binding: binding})
		via := relationBack(child, m.ID)
		asked := []string{via}
		for _, f := range child.Fields {
			if f.ID != via && askable(child, f) {
				asked = append(asked, f.ID)
			}
		}
		children = append(children, popover("Add "+child.Name, "New "+child.Name, pageNodeDoc{
			Component: "Form", Submit: "Save", Fields: asked,
			Binding: &pageBindingDoc{Dataset: lists[l.Machine], Write: "create"},
			Values:  map[string]string{via: "$parameters.id"},
		}))
	}
	children = append(children,
		pageNodeDoc{Static: "subheading", Text: "History"},
		pageNodeDoc{
			Component: "Collection", Empty: "Nothing has happened yet.", Divided: true, Gap: "default",
			Binding: &pageBindingDoc{Dataset: "ds_record_activity", Rows: "records"},
			Children: []pageNodeDoc{{Layout: "stack", Gap: "tight", Children: []pageNodeDoc{
				{Static: "paragraph", From: map[string]string{"text": "title"}},
				{Static: "overline", From: map[string]string{"text": "created:label"}},
			}}},
		})
	return pageNodeDoc{Layout: "stack", Gap: "default", Children: children}
}

func popover(label, title string, form pageNodeDoc) pageNodeDoc {
	return pageNodeDoc{
		Component: "Popover", Label: label, Title: title, Trigger: "secondary", Align: "start", Density: "regular",
		Children: []pageNodeDoc{form},
	}
}

func fieldName(m GeneratedMachine, id string) string {
	for _, f := range m.Fields {
		if f.ID == id {
			return f.Name
		}
	}
	return id
}
