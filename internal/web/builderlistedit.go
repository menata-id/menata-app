package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"menata.app/internal/aiassist"
	"menata.app/internal/builder"
	"menata.app/internal/domain"
	"menata.app/internal/installer"
	"menata.app/internal/rendering"
)

// listEditFromForm is what the View tab of a list the assistant's pattern cannot read asks for, read from the form into the same wish the assistant makes
// (aiassist.GeneratedListEdit) and resolved by the same rules: the condition (a Field, how it compares, the value), how many rows the list reads, how it is ordered, and
// the columns one header a line. A refusal is in words and names what the person typed. Nothing is written here.
func listEditFromForm(form url.Values, machine *domain.Machine, dataset string, labels, buttons []string, now listNow, ctx aiassist.ListEditContext) (installer.ListEdit, int, string) {
	var g aiassist.GeneratedListEdit
	switch op, field := form.Get("only_op"), strings.TrimSpace(form.Get("only_field")); {
	case op == "none":
		g.ClearOnly = true
	case field != "":
		g.Only = &aiassist.GeneratedCondition{Field: field, Op: op, Value: form.Get("only_value")}
	}
	if text := strings.TrimSpace(form.Get("limit")); text != "" {
		n, err := strconv.Atoi(text)
		if err != nil {
			n = 0 // not a number is refused with the same words as a number below one
		}
		g.Limit = &n
	}
	g.SortField, g.SortDirection = form.Get("sort"), form.Get("direction")
	if lines, present := form["columns"]; present {
		g.Columns = strings.Split(strings.Join(lines, "\n"), "\n")
		if g.Columns == nil {
			g.Columns = []string{}
		}
	}
	if words, present := form["see_all"]; present {
		if g.SeeAll = strings.TrimSpace(strings.Join(words, " ")); g.SeeAll == "" {
			g.RemoveSeeAll = true // the box is the link's words: emptied, the link goes (and nothing happens where there is none)
		}
	}
	if lines, present := form["row_actions"]; present {
		g.AddActions, g.RemoveActions = buttonChanges(strings.Split(strings.Join(lines, "\n"), "\n"), buttons)
	}
	g.PlaceOn = placeWish(form, now.place)
	g.ShowFigure = figureWish(form, now.figure)
	g.Controls = controlsWish(form, now, machine)
	e, refusal := aiassist.ResolveListEdit(g, machine, dataset, labels, ctx)
	switch {
	case refusal == nil:
		return e, 0, ""
	case refusal.Unplaceable:
		return e, http.StatusUnprocessableEntity, refusal.Message
	default:
		return e, http.StatusBadRequest, refusal.Message
	}
}

// placement is where a list is shown on another screen now: the screen's menu item id (empty when nowhere), how many rows it shows there, and the words of its link.
type placement struct {
	screen, words string
	rows          int
}

// figurePlacement is where a figure of the list is shown on another screen now: the screen's menu item id (empty when nowhere), what it is called there, and the Field it adds up
// (empty when it counts the records).
type figurePlacement struct{ screen, label, sum string }

// listNow is what the list is shown as on other screens now (the small Table and the figure) and what its own screen offers to narrow it by (the Field its chips filter by and the
// Fields its search box looks in).
type listNow struct {
	place  placement
	figure figurePlacement
	filter string
	search []string
}

// nowOf finds both, and the screens the Application has that draw a page.
func nowOf(ctx context.Context, appID, item, dataset string, machine *domain.Machine) (listNow, []aiassist.ScreenOption) {
	place, screens := placementOf(ctx, appID, item, dataset, machine)
	var fig figurePlacement
	for _, app := range rendering.CurrentWorkspace(ctx).Applications {
		if app.ID != appID {
			continue
		}
		for _, nav := range app.AllNavigation {
			if nav.Page == nil || nav.ID == item || fig.screen != "" {
				continue
			}
			own := installer.PlacedFigureID(dataset, nav.ID)
			words, ok := aiassist.FigureOf(nav.Page, own)
			if !ok {
				continue
			}
			fig = figurePlacement{screen: nav.ID, label: words}
			for _, d := range machine.Datasets {
				if d.ID == own && len(d.Measures) == 1 {
					fig.sum = d.Measures[0].Field
				}
			}
		}
	}
	filter, search := aiassist.ControlsOf(machine, dataset)
	return listNow{place: place, figure: fig, filter: filter, search: search}, screens
}

// figureWish reads the form's figure into the wish: nothing when no screen is chosen or the form is as it was drawn (the same screen, the same Field, words empty or as they are), else
// the screen, the words, the Field to add up, or the removal.
func figureWish(form url.Values, here figurePlacement) *aiassist.GeneratedFigure {
	screen := strings.TrimSpace(form.Get("figure_screen"))
	remove := slices.Contains([]string{"true", "on", "1"}, strings.ToLower(strings.TrimSpace(form.Get("figure_remove"))))
	if screen == "" && !remove {
		return nil
	}
	if screen == "" {
		screen = here.screen
	}
	label, sum := strings.TrimSpace(form.Get("figure_label")), strings.TrimSpace(form.Get("figure_sum"))
	if !remove && screen == here.screen && sum == here.sum && (label == "" || label == here.label) {
		return nil
	}
	return &aiassist.GeneratedFigure{Screen: screen, Label: label, Sum: sum, Remove: remove}
}

// placementOf is where the list that screen item of Application appID draws is shown on another screen of the Application, and the screens a place could be made on. A place
// is the Table over the list of its own (the list's Dataset, "_on_" and the screen), so it is found by that name on each screen's page.
func placementOf(ctx context.Context, appID, item, dataset string, machine *domain.Machine) (placement, []aiassist.ScreenOption) {
	var here placement
	var screens []aiassist.ScreenOption
	for _, app := range rendering.CurrentWorkspace(ctx).Applications {
		if app.ID != appID {
			continue
		}
		for _, nav := range app.AllNavigation {
			if nav.Page == nil {
				continue
			}
			screens = append(screens, aiassist.ScreenOption{ID: nav.ID, Label: nav.Label})
			own := installer.PlacedDatasetID(dataset, nav.ID)
			if here.screen != "" || !aiassist.ReadsDataset(nav.Page, own) {
				continue
			}
			here.screen = nav.ID
			here.words, _ = aiassist.SeeAllOf(nav.Page, own)
			for _, d := range machine.Datasets {
				if d.ID == own {
					here.rows = d.Limit
				}
			}
		}
	}
	return here, screens
}

// placeValues are what the form starts as for the place: the screen the list is shown on now, how many rows there, the words of its link.
func placeValues(ctx context.Context, appID, item, dataset string, machine *domain.Machine) [][2]string {
	now, _ := nowOf(ctx, appID, item, dataset, machine)
	here := now.place
	rows := ""
	if here.rows > 0 {
		rows = strconv.Itoa(here.rows)
	}
	return [][2]string{{"fld_place_screen", here.screen}, {"fld_place_rows", rows}, {"fld_place_words", here.words},
		{"fld_figure_screen", now.figure.screen}, {"fld_figure_label", now.figure.label}, {"fld_figure_sum", now.figure.sum},
		{"fld_filter_by", now.filter}, {"fld_search_in", strings.Join(fieldNames(machine, now.search), "\n")}}
}

// fieldNames are the names of the Fields with these ids, in that order.
func fieldNames(machine *domain.Machine, ids []string) []string {
	var out []string
	for _, id := range ids {
		for _, f := range machine.Fields {
			if f.ID == id {
				out = append(out, f.Name)
			}
		}
	}
	return out
}

// controlsWish reads the form's chips and search box into the wish: nothing when the form does not mention them or says what the list has now (the form as it was drawn changes
// nothing), else the chips' Field or their removal and the box's Fields or its removal, each only where it differs.
func controlsWish(form url.Values, now listNow, machine *domain.Machine) *aiassist.GeneratedControls {
	_, hasFilter := form["filter_by"]
	_, hasSearch := form["search_in"]
	if !hasFilter && !hasSearch {
		return nil
	}
	w := aiassist.GeneratedControls{}
	if filter := strings.TrimSpace(form.Get("filter_by")); hasFilter && filter != now.filter {
		w.FilterBy, w.RemoveFilter = filter, filter == ""
	}
	var lines []string
	for _, line := range strings.Split(strings.Join(form["search_in"], "\n"), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	if hasSearch && !slices.EqualFunc(lines, fieldNames(machine, now.search), strings.EqualFold) {
		w.SearchIn, w.RemoveSearch = lines, len(lines) == 0
	}
	if w.FilterBy == "" && !w.RemoveFilter && len(w.SearchIn) == 0 && !w.RemoveSearch {
		return nil
	}
	return &w
}

// placeWish reads the form's place into the wish: nothing when no screen is chosen or when what is chosen is what the list already has (the form as it was drawn changes nothing),
// else the screen, how many rows (empty is the default), the words of the link, or the removal.
func placeWish(form url.Values, here placement) *aiassist.GeneratedPlace {
	screen := strings.TrimSpace(form.Get("place_screen"))
	remove := slices.Contains([]string{"true", "on", "1"}, strings.ToLower(strings.TrimSpace(form.Get("place_remove"))))
	if screen == "" && !remove {
		return nil
	}
	if screen == "" {
		screen = here.screen
	}
	words := strings.TrimSpace(form.Get("place_words"))
	p := &aiassist.GeneratedPlace{Screen: screen, Words: words, Remove: remove}
	text := strings.TrimSpace(form.Get("place_rows"))
	rows := 5
	if text != "" {
		n, err := strconv.Atoi(text)
		if err != nil {
			n = 0 // not a number is refused with the same words as a number out of range
		}
		p.Rows, rows = &n, n
	}
	if !remove && screen == here.screen && rows == here.rows && (words == here.words || (words == "" && here.words == "See all")) {
		return nil
	}
	return p
}

// buttonChanges reads the box of the buttons on each row, one name a line, against the buttons the Table draws now: a name that is not drawn is to be added and a button whose name is
// no longer there is to be taken away. A name is compared as the person reads it (in any case); a name that comes twice is sent twice, so the same rules that refuse it in the
// assistant refuse it here.
func buttonChanges(lines, now []string) (add, remove []string) {
	has := func(set []string, name string) bool {
		return slices.ContainsFunc(set, func(s string) bool { return strings.EqualFold(strings.TrimSpace(s), name) })
	}
	var wanted []string
	for _, l := range lines {
		if name := strings.TrimSpace(l); name != "" {
			wanted = append(wanted, name)
		}
	}
	for _, name := range wanted {
		if !has(now, name) {
			add = append(add, name)
		}
	}
	for _, name := range now {
		if !has(wanted, name) {
			remove = append(remove, name)
		}
	}
	if len(wanted) != len(add)+(len(now)-len(remove)) {
		add = append(add, wanted...) // a name twice: let the reader refuse it in words
	}
	return add, remove
}

// ownList is the list a screen draws when it is one this editor changes as text: the Machine it is over, the Dataset it reads, the screen's name in the menu and its Table.
type ownList struct {
	machineID, dataset, label string
	table                     *domain.PageNode
	// cards says the screen draws the list as cards, which have no columns, no buttons on a row and no small Table to show elsewhere.
	cards bool
}

// ownListOf finds the list the screen "<item>" of Application appID draws, when it is one this editor changes in place. The reason it is not, said in words, is the second
// answer: the assistant's own lists have their own form, and a screen with no Table has nothing to change.
func ownListOf(ctx context.Context, appID, item string) (ownList, string) {
	for _, app := range rendering.CurrentWorkspace(ctx).Applications {
		if app.ID != appID {
			continue
		}
		for _, nav := range app.AllNavigation {
			if nav.ID != item {
				continue
			}
			if nav.Page == nil {
				return ownList{}, "this screen draws no list"
			}
			machines := machinesFor(ctx)
			if _, list := aiassist.ListOf(nav.ID, nav.Page, machines); list != nil {
				return ownList{}, "the assistant wrote this list and keeps it in its own form: change it in the View tab's list form, which is the one offered for it"
			}
			drawn := aiassist.DrawnListOf(nav.Page, machines)
			if drawn.Dataset == "" {
				if drawn.Many > 0 {
					return ownList{}, fmt.Sprintf("this screen draws %d lists of cards, so which one to change is not clear: use the code view", drawn.Many)
				}
				return ownList{}, "this screen draws no table or list of cards over a list of records"
			}
			return ownList{machineID: drawn.MachineID, dataset: drawn.Dataset, label: nav.Label, table: drawn.Node, cards: drawn.Cards}, ""
		}
	}
	return ownList{}, "this screen is not part of this Workspace"
}

// runEditListText is the View tab of a list that carries its own condition, or that the assistant's pattern cannot read for another reason: the record is
// "<app>/navigation/<item>", and the form says a condition, how many rows, the order and the columns. Like every builder form it stages: the edit is kept in the admin's
// draft, in words, and Publish writes the Workspace's own file in place (builder.Commit: reviewed, refused as stale when the files it would edit changed, snapshotted,
// load-verified, all or none). Everything it refuses is said in words and stages nothing.
func runEditListText(w http.ResponseWriter, req *http.Request, env actionEnv, record string) (string, bool) {
	ctx := req.Context()
	appID, rest, _ := strings.Cut(record, "/")
	item, ok := strings.CutPrefix(rest, "navigation/")
	if !ok || item == "" || strings.Contains(item, "/") || appID == "" {
		http.Error(w, "this part is not a screen of the menu", http.StatusBadRequest)
		return "", false
	}
	list, why := ownListOf(ctx, appID, item)
	machine := machinesFor(ctx)[list.machineID]
	if list.dataset == "" || machine == nil {
		http.Error(w, why, http.StatusNotFound)
		return "", false
	}
	labels := aiassist.ColumnLabels(list.table, machine)
	now, screens := nowOf(ctx, appID, item, list.dataset, machine)
	lctx := aiassist.ListEditContext{Screens: screens, ListItem: item, ListName: list.label, Cards: list.cards, Filter: now.filter, Search: now.search}
	edit, status, message := listEditFromForm(req.PostForm, machine, list.dataset, labels, aiassist.RowActionsOf(list.table, machine), now, lctx)
	if message != "" {
		http.Error(w, message, status)
		return "", false
	}
	manifest, _, err := workspaceInstallation(ctx, env.store, env.cfg)
	if err != nil {
		serverError(w, err)
		return "", false
	}
	// A wish the list already satisfies stages nothing, as a form nobody changed writes nothing.
	if plan, err := builder.ReviewListEdit(manifest, edit); err == nil && len(plan) == 0 {
		return "/builder/" + url.PathEscape(appID) + "?" + url.Values{"node": {record}, "tab": {"settings"}}.Encode(), true
	}
	op, err := builder.NewEditListText(manifest, item, edit, aiassist.DescribeListEdit(list.label, edit, machine, labels, lctx)+aiassist.AlsoReadByNote(existingStateFor(rendering.CurrentWorkspace(ctx)).OtherReadersOf(list.dataset, appID, item)))
	var rejected *installer.RejectedError
	if errors.As(err, &rejected) {
		http.Error(w, rejected.Error(), http.StatusUnprocessableEntity)
		return "", false
	} else if err != nil {
		serverError(w, err)
		return "", false
	}
	back := "/builder/" + url.PathEscape(appID) + "?" + url.Values{"node": {record}, "tab": {"settings"}}.Encode()
	return stageBuilderOps(w, req, env, appID, []builder.Op{op}, back)
}

// listEditPlan is the plan of a change that is one list edit: the edit in words, as one line. Empty when the edit cannot be read against what is installed (Validate says
// why).
func listEditPlan(change aiassist.GeneratedChange, existing aiassist.ExistingState) aiassist.Plan {
	r, err := aiassist.ResolveListEditChange(change, existing)
	if err != nil {
		return aiassist.Plan{}
	}
	return aiassist.Plan{Items: []aiassist.PlanItem{{Op: "change", What: r.Summary}}}
}

// writePublishedChange writes a conversation's change: a list edit through the builder (an edit_list_text operation, so the Workspace's lock, the staleness check and the
// all-or-none restore apply), anything else through aiassist.Write. It answers the new Application's id, "" for an update.
func writePublishedChange(manifestPath string, change aiassist.GeneratedChange, existing aiassist.ExistingState) (string, error) {
	if change.ListEdit == nil {
		return aiassist.Write(manifestPath, change, aiassist.FileMachineResolver{WorkspaceManifestPath: manifestPath})
	}
	r, err := aiassist.ResolveListEditChange(change, existing)
	if err != nil {
		return "", installer.Rejected(err)
	}
	op, err := builder.NewEditListText(manifestPath, r.Item, r.Edit, r.Summary)
	if err != nil {
		return "", err
	}
	version, err := builder.Version(manifestPath)
	if err != nil {
		return "", err
	}
	if err := builder.Commit(manifestPath, r.AppID, []builder.Op{op}, version, nil); errors.Is(err, builder.ErrStale) {
		return "", installer.Rejected(errors.New("the list changed while this was being published: ask again"))
	} else if err != nil {
		return "", err
	}
	return "", nil
}
