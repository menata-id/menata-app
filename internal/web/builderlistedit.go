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

// tableListOf is the Machine and Dataset of the first Table a page draws, "" when it draws none or its Dataset is on no Machine of machines. It is how the builder
// finds the list a screen shows when the assistant's pattern cannot read it (aiassist.ListOf says nil): the text-edit pattern needs the Dataset, not the model.
func tableListOf(n *domain.PageNode, machines map[string]*domain.Machine) (machineID, dataset string, table *domain.PageNode) {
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
		if machineID, dataset, table = tableListOf(&n.Children[i], machines); dataset != "" {
			return machineID, dataset, table
		}
	}
	return "", "", nil
}

// columnLabels names the columns of a Table the way the form lists them, one a line: the column's header, else its Field's name, else "Column N"; a name that comes twice
// gets its place after it ("Title (2)"). The form is drawn and read with the same names, so a line always points at one column.
func columnLabels(table *domain.PageNode, machine *domain.Machine) []string {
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

// columnsFromForm reads the form's columns box against the Table's own: the positions to keep, in their new order, nil when the box is not in the form or already
// says the columns as they are. A refusal says which line it is and which columns the list has.
func columnsFromForm(form url.Values, labels []string) (keep []int, status int, message string) {
	lines, present := form["columns"]
	if !present {
		return nil, 0, ""
	}
	for _, line := range strings.Split(strings.Join(lines, "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		at := slices.Index(labels, line)
		switch {
		case at < 0:
			return nil, http.StatusUnprocessableEntity, fmt.Sprintf("%q is not a column of this list; its columns are: %s", line, strings.Join(labels, ", "))
		case slices.Contains(keep, at):
			return nil, http.StatusBadRequest, fmt.Sprintf("%q is named twice: a column is drawn once", line)
		}
		keep = append(keep, at)
	}
	if len(keep) == 0 {
		return nil, http.StatusBadRequest, "a list needs at least one column"
	}
	if len(keep) == len(labels) && slices.IsSorted(keep) {
		return nil, 0, ""
	}
	return keep, 0, ""
}

// listEditFromForm is what the View tab of a list the assistant's pattern cannot read asks for, read from the form: the condition (a Field, how it compares, the value), how many
// rows the list reads, and how it is ordered. A refusal is in words and names what the person typed. Nothing is written here.
func listEditFromForm(form url.Values, machine *domain.Machine, dataset string, labels []string) (installer.ListEdit, int, string) {
	e := installer.ListEdit{Dataset: dataset}
	fieldOf := func(name string, extra ...string) (string, bool) {
		name = strings.TrimSpace(name)
		for _, x := range extra {
			if name == x {
				return x, true
			}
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
	notAField := func(name string) string {
		return fmt.Sprintf("%q is not a field of %s, or more than one field has that name -- write the field's id instead", name, machine.Name)
	}
	switch op, field := form.Get("only_op"), strings.TrimSpace(form.Get("only_field")); {
	case op == "none":
		e.Where = &installer.WhereEdit{} // take the person's own condition away; the screen's own stay
	case field != "":
		id, ok := fieldOf(field)
		if !ok {
			return e, http.StatusUnprocessableEntity, notAField(field)
		}
		value := strings.TrimSpace(form.Get("only_value"))
		if op == "" || value == "" {
			return e, http.StatusBadRequest, "a condition needs how it compares and the value to compare with"
		}
		e.Where = &installer.WhereEdit{All: []installer.Condition{{Field: id, Op: op, Value: value}}}
	}
	if text := strings.TrimSpace(form.Get("limit")); text != "" {
		n, err := strconv.Atoi(text)
		if err != nil || n < 1 {
			return e, http.StatusBadRequest, "a list reads at least one record: write a whole number, 1 or more"
		}
		e.Limit = &n
	}
	if name := strings.TrimSpace(form.Get("sort")); name != "" {
		id, ok := fieldOf(name, "created_at", "updated_at")
		if !ok {
			return e, http.StatusUnprocessableEntity, notAField(name)
		}
		direction := form.Get("direction")
		if direction != "asc" && direction != "desc" {
			direction = "asc"
		}
		e.Sort = []installer.SortKey{{Field: id, Direction: direction}}
	}
	keep, status, message := columnsFromForm(form, labels)
	if message != "" {
		return e, status, message
	}
	e.Columns = keep
	if e.Where == nil && e.Limit == nil && e.Sort == nil && e.Columns == nil {
		return e, http.StatusBadRequest, "there is nothing to change: ask for a condition, a number of rows, an order or other columns"
	}
	return e, 0, ""
}

// ownListOf finds the list the screen "<item>" of Application appID draws, when it is one this editor changes in place. The reason it is not, said in words, is the second
// answer: the assistant's own lists have their own form, and a screen with no Table has nothing to change.
func ownListOf(ctx context.Context, appID, item string) (machineID, dataset string, table *domain.PageNode, why string) {
	for _, app := range rendering.CurrentWorkspace(ctx).Applications {
		if app.ID != appID {
			continue
		}
		for _, nav := range app.AllNavigation {
			if nav.ID != item {
				continue
			}
			if nav.Page == nil {
				return "", "", nil, "this screen draws no list"
			}
			machines := machinesFor(ctx)
			if _, list := aiassist.ListOf(nav.ID, nav.Page, machines); list != nil {
				return "", "", nil, "the assistant wrote this list and keeps it in its own form: change it in the View tab's list form, which is the one offered for it"
			}
			if machineID, dataset, table = tableListOf(nav.Page, machines); dataset == "" {
				return "", "", nil, "this screen draws no table over a list of records"
			}
			return machineID, dataset, table, ""
		}
	}
	return "", "", nil, "this screen is not part of this Workspace"
}

// runEditListText is the View tab of a list that carries its own condition, or that the assistant's pattern cannot read for another reason: the record is
// "<app>/navigation/<item>", and the form says a condition, how many rows and the order. It is the text-edit pattern (installer.EditList) behind builder's one fence:
// reviewed, refused when the installation is no longer the version the form was drawn from, snapshotted, written under the Workspace's lock, load-verified, and the
// Workspace reloaded. Everything it refuses is said in words and writes nothing.
func runEditListText(w http.ResponseWriter, req *http.Request, env actionEnv, record string) (string, bool) {
	ctx := req.Context()
	appID, rest, _ := strings.Cut(record, "/")
	item, ok := strings.CutPrefix(rest, "navigation/")
	if !ok || item == "" || strings.Contains(item, "/") || appID == "" {
		http.Error(w, "this part is not a screen of the menu", http.StatusBadRequest)
		return "", false
	}
	if env.reload == nil {
		serverError(w, errors.New("builder: this process has no reload hook configured"))
		return "", false
	}
	machineID, dataset, table, why := ownListOf(ctx, appID, item)
	machine := machinesFor(ctx)[machineID]
	if dataset == "" || machine == nil {
		http.Error(w, why, http.StatusNotFound)
		return "", false
	}
	edit, status, message := listEditFromForm(req.PostForm, machine, dataset, columnLabels(table, machine))
	if message != "" {
		http.Error(w, message, status)
		return "", false
	}
	version := req.PostForm.Get("version")
	if version == "" {
		http.Error(w, "this form does not say which version of the installation it was drawn from: open the part again", http.StatusBadRequest)
		return "", false
	}
	manifest, _, err := workspaceInstallation(ctx, env.store, env.cfg)
	if err != nil {
		serverError(w, err)
		return "", false
	}
	back := "/builder/" + url.PathEscape(appID) + "?" + url.Values{"node": {record}, "tab": {"view"}}.Encode()
	var rejected *installer.RejectedError
	plan, err := builder.ReviewListEdit(manifest, edit)
	switch {
	case errors.As(err, &rejected):
		http.Error(w, rejected.Error(), http.StatusUnprocessableEntity)
		return "", false
	case err != nil:
		serverError(w, err)
		return "", false
	case len(plan) == 0:
		return back, true // the list already reads as asked
	}
	// A version already out of date is refused before a snapshot is taken: a refusal leaves nothing behind. CommitListEdit asks again under the lock.
	if live, err := builder.Version(manifest); err == nil && live != version {
		http.Error(w, "the installation changed since this form was drawn: open the part again and make the change again", http.StatusConflict)
		return "", false
	}
	snapshotBeforeWrite(env.cfg, manifest)
	_, err = builder.CommitListEdit(manifest, edit, version)
	switch {
	case errors.Is(err, builder.ErrStale):
		http.Error(w, "the installation changed since this form was drawn: open the part again and make the change again", http.StatusConflict)
		return "", false
	case errors.As(err, &rejected):
		http.Error(w, rejected.Error(), http.StatusUnprocessableEntity)
		return "", false
	case err != nil:
		serverError(w, err)
		return "", false
	}
	if err := reloadCurrentWorkspace(ctx, env.store, env.reload); err != nil {
		serverError(w, fmt.Errorf("builder: written, but the live reload failed -- a restart will pick it up: %w", err))
		return "", false
	}
	return back, true
}
