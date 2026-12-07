package aiassist

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"menata.app/internal/domain"
	"menata.app/internal/installer"
	"menata.app/internal/metadata"
)

// ResolvedListEdit is a change's list edit read against the installed Workspace: which Application and menu item it is for, the installer.ListEdit that carries it out and
// the edit in words. It is what Validate, the review and Publish all use, so what was checked is what is shown and what is written.
type ResolvedListEdit struct {
	AppID, Item string
	Edit        installer.ListEdit
	Summary     string
	// AlsoReadBy are the other screens of the Workspace that read the Dataset the edit changes (see OtherReadersOf); the Summary says so.
	AlsoReadBy []string
}

// ResolveListEditChange reads the list edit of an update_application against what is installed. A list edit stands on its own: the Application is left out, so nothing else
// is changed in the same stroke (the text edit would be read against files the change had already moved). The refusal is a sentence for the person.
func ResolveListEditChange(change GeneratedChange, existing ExistingState) (ResolvedListEdit, error) {
	if change.ListEdit == nil {
		return ResolvedListEdit{}, fmt.Errorf("the change carries no list edit")
	}
	if change.Kind != KindUpdateApplication {
		return ResolvedListEdit{}, fmt.Errorf("a list edit changes an installed application: its kind is %q", KindUpdateApplication)
	}
	if change.Application != nil {
		return ResolvedListEdit{}, fmt.Errorf("a list edit stands on its own: leave the application out, and change the application in a separate change")
	}
	app, ok := existing.Applications[change.TargetAppID]
	if !ok {
		return ResolvedListEdit{}, fmt.Errorf("application %q is not installed in this workspace", change.TargetAppID)
	}
	at := slices.IndexFunc(app.Navigation, func(n ExistingNavItem) bool { return n.ID == change.ListEdit.Item })
	if at < 0 {
		return ResolvedListEdit{}, fmt.Errorf("menu item %q is not in application %s", change.ListEdit.Item, change.TargetAppID)
	}
	nav := app.Navigation[at]
	if nav.Page == nil {
		return ResolvedListEdit{}, fmt.Errorf("the screen %q draws no list of records of its own, so there is nothing here to change", nav.Label)
	}
	drawn := DrawnListOf(nav.Page, app.Machines)
	if drawn.Dataset == "" {
		if drawn.Many > 0 {
			return ResolvedListEdit{}, fmt.Errorf("the screen %q draws %d lists of cards, so which one to change is not clear: use the code view", nav.Label, drawn.Many)
		}
		return ResolvedListEdit{}, fmt.Errorf("the screen %q draws no table or list of cards over a list of records, so there is nothing here to change", nav.Label)
	}
	dataset := drawn.Dataset
	machine := app.Machines[drawn.MachineID]
	labels := ColumnLabels(drawn.Node, machine)
	ctx := ListEditContext{ListItem: nav.ID, ListName: nav.Label, Cards: drawn.Cards}
	ctx.Filter, ctx.Search = ControlsOf(machine, dataset)
	for _, n := range app.Navigation {
		if n.Page != nil {
			ctx.Screens = append(ctx.Screens, ScreenOption{ID: n.ID, Label: n.Label})
		}
	}
	edit, refusal := ResolveListEdit(*change.ListEdit, machine, dataset, labels, ctx)
	if refusal != nil {
		return ResolvedListEdit{}, fmt.Errorf("the list %q: %s", nav.Label, refusal.Message)
	}
	readers := existing.OtherReadersOf(dataset, change.TargetAppID, nav.ID)
	return ResolvedListEdit{AppID: change.TargetAppID, Item: nav.ID, Edit: edit, Summary: DescribeListEdit(nav.Label, edit, machine, labels, ctx) + AlsoReadByNote(readers), AlsoReadBy: readers}, nil
}

// OtherReadersOf are the screens of the Workspace, other than the screen item of Application appID, whose page reads the Dataset: the screens of the same and of other
// Applications and the Workspace's own pages, each by the name a person sees (an Application's name goes before a screen of another Application). A Dataset belongs to a
// Machine, not to a screen, so changing it changes every one of them.
func (e ExistingState) OtherReadersOf(dataset, appID, item string) []string {
	var out []string
	appIDs := make([]string, 0, len(e.Applications))
	for id := range e.Applications {
		appIDs = append(appIDs, id)
	}
	slices.Sort(appIDs)
	for _, id := range appIDs {
		app := e.Applications[id]
		for _, nav := range app.Navigation {
			if (id == appID && nav.ID == item) || !pageReadsDataset(nav.Page, dataset) {
				continue
			}
			if id == appID {
				out = append(out, nav.Label)
			} else {
				out = append(out, app.Name+" › "+nav.Label)
			}
		}
	}
	for _, nav := range e.WorkspaceNavigation {
		if pageReadsDataset(nav.Page, dataset) {
			out = append(out, "Workspace › "+nav.Label)
		}
	}
	return out
}

// FigureOf is the words of the Metric on the page that shows the Dataset, and whether there is one.
func FigureOf(n *domain.PageNode, dataset string) (string, bool) {
	if n == nil {
		return "", false
	}
	if n.Type == string(domain.ComponentMetric) && n.Binding != nil && n.Binding.Dataset == dataset {
		return n.Props["label"], true
	}
	for i := range n.Children {
		if words, ok := FigureOf(&n.Children[i], dataset); ok {
			return words, true
		}
	}
	return "", false
}

// ReadsDataset says whether any part of the page is bound to the Dataset.
func ReadsDataset(n *domain.PageNode, dataset string) bool { return pageReadsDataset(n, dataset) }

// pageReadsDataset says whether any part of the page is bound to the Dataset.
func pageReadsDataset(n *domain.PageNode, dataset string) bool {
	if n == nil {
		return false
	}
	if n.Binding != nil && n.Binding.Dataset == dataset {
		return true
	}
	for i := range n.Children {
		if pageReadsDataset(&n.Children[i], dataset) {
			return true
		}
	}
	return false
}

// AlsoReadByNote is the sentence that says other screens read what an edit changes, or nothing when none does.
func AlsoReadByNote(readers []string) string {
	if len(readers) == 0 {
		return ""
	}
	return " -- also read by " + strings.Join(readers, ", ") + ", which change with it"
}

// previewListEdit is Preview for a list edit: the files the edit would change, each with its diff, and nothing written. It reads the edit against the Workspace as
// installed and plans it the way the builder's Review does, on a copy.
func previewListEdit(workspaceManifestPath string, change GeneratedChange) ([]FileChange, error) {
	loaded, err := metadata.LoadApplication(workspaceManifestPath)
	if err != nil {
		return nil, fmt.Errorf("load workspace: %w", err)
	}
	resolved, err := ResolveListEditChange(change, ExistingStateFrom(loaded.Workspace))
	if err != nil {
		return nil, installer.Rejected(err)
	}
	plan, err := installer.PlanListEdit(workspaceManifestPath, resolved.Edit)
	if err != nil {
		return nil, err
	}
	out := make([]FileChange, 0, len(plan))
	for _, f := range plan {
		rel, err := filepath.Rel(filepath.Dir(workspaceManifestPath), f.Path)
		if err != nil {
			return nil, err
		}
		out = append(out, FileChange{Path: filepath.ToSlash(rel), Status: "changed", Diff: installer.UnifiedDiff(f.Before, f.After)})
	}
	return out, nil
}

// InstalledListsOf are the lists of an installed Application a list edit may change, each as the model is told of it: its menu item, its name, its Table's columns by the
// names a person sees, and what it reads and shows now.
func InstalledListsOf(existing ExistingState, appID string) []InstalledList {
	app := existing.Applications[appID]
	var out []InstalledList
	for _, nav := range app.Navigation {
		if nav.Page == nil {
			continue
		}
		drawn := DrawnListOf(nav.Page, app.Machines)
		dataset, table := drawn.Dataset, drawn.Node
		if dataset == "" {
			continue
		}
		machine := app.Machines[drawn.MachineID]
		now := describeListNow(machine, dataset)
		if words, ok := SeeAllOf(nav.Page, dataset); ok {
			now += "; with a link \"" + words + "\" to the whole list"
		}
		if readers := existing.OtherReadersOf(dataset, appID, nav.ID); len(readers) > 0 {
			now += "; also read by " + strings.Join(readers, ", ") + " (a change to this list changes them too)"
		}
		out = append(out, InstalledList{Item: nav.ID, Label: nav.Label, Columns: ColumnLabels(table, machine), Cards: drawn.Cards, Now: strings.TrimPrefix(now, "; "), Buttons: RowActionsOf(table, machine), ButtonNames: RowActionNames(machine), Screens: otherScreens(app, nav.ID)})
	}
	return out
}

// otherScreens are the names of the Application's screens that draw a page, other than the one named, which a list may be shown on.
func otherScreens(app ExistingApplicationState, except string) []string {
	var out []string
	for _, n := range app.Navigation {
		if n.Page != nil && n.ID != except {
			out = append(out, n.Label)
		}
	}
	return out
}

// describeListNow says what a Dataset reads and in what order, and the conditions it holds that are not the screen's own (the chips' and the search box's).
func describeListNow(machine *domain.Machine, dataset string) string {
	name := func(id string) string {
		for _, f := range machine.Fields {
			if f.ID == id {
				return f.Name
			}
		}
		return id
	}
	var ds *domain.Dataset
	for i := range machine.Datasets {
		if machine.Datasets[i].ID == dataset {
			ds = &machine.Datasets[i]
		}
	}
	if ds == nil {
		return ""
	}
	var parts []string
	if ds.Limit > 0 {
		parts = append(parts, "reads "+strconv.Itoa(ds.Limit)+" rows")
	}
	for _, k := range ds.Sort {
		dir := "oldest or smallest first"
		if k.Direction == "desc" {
			dir = "newest or largest first"
		}
		parts = append(parts, "ordered by "+name(k.Field)+", "+dir)
	}
	if ds.Where != nil {
		for _, c := range append(slices.Clone(ds.Where.All), ds.Where.Any...) {
			if c.Optional || c.IfParam != "" {
				continue // the screen's own: its chips and its search box
			}
			parts = append(parts, "only where "+conditionWords(machine, c.Field, string(c.Op), c.Value))
		}
	}
	return strings.Join(parts, "; ")
}

// SeeAllOf is the words of the link on the page that opens the Dataset's whole list (`static: link` with `list_of:` the Dataset), and whether there is one.
func SeeAllOf(n *domain.PageNode, dataset string) (string, bool) {
	if n == nil {
		return "", false
	}
	if n.Kind == "static" && n.Type == "link" && n.ListOf == dataset {
		return n.Props["text"], true
	}
	for i := range n.Children {
		if words, ok := SeeAllOf(&n.Children[i], dataset); ok {
			return words, true
		}
	}
	return "", false
}
