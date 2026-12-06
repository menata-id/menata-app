package web

import (
	"context"
	"errors"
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
func listEditFromForm(form url.Values, machine *domain.Machine, dataset string, labels, buttons []string) (installer.ListEdit, int, string) {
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
	e, refusal := aiassist.ResolveListEdit(g, machine, dataset, labels)
	switch {
	case refusal == nil:
		return e, 0, ""
	case refusal.Unplaceable:
		return e, http.StatusUnprocessableEntity, refusal.Message
	default:
		return e, http.StatusBadRequest, refusal.Message
	}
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
			machineID, dataset, table := aiassist.TableListOf(nav.Page, machines)
			if dataset == "" {
				return ownList{}, "this screen draws no table over a list of records"
			}
			return ownList{machineID: machineID, dataset: dataset, label: nav.Label, table: table}, ""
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
	edit, status, message := listEditFromForm(req.PostForm, machine, list.dataset, labels, aiassist.RowActionsOf(list.table, machine))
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
		return "/builder/" + url.PathEscape(appID) + "?" + url.Values{"node": {record}, "tab": {"view"}}.Encode(), true
	}
	op, err := builder.NewEditListText(manifest, item, edit, aiassist.DescribeListEdit(list.label, edit, machine, labels)+aiassist.AlsoReadByNote(existingStateFor(rendering.CurrentWorkspace(ctx)).OtherReadersOf(list.dataset, appID, item)))
	var rejected *installer.RejectedError
	if errors.As(err, &rejected) {
		http.Error(w, rejected.Error(), http.StatusUnprocessableEntity)
		return "", false
	} else if err != nil {
		serverError(w, err)
		return "", false
	}
	back := "/builder/" + url.PathEscape(appID) + "?" + url.Values{"node": {record}, "tab": {"view"}}.Encode()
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
