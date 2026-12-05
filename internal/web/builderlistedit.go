package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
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
func tableListOf(n *domain.PageNode, machines map[string]*domain.Machine) (machineID, dataset string) {
	if n.Kind == "component" && n.Type == string(domain.ComponentTable) && n.Binding != nil && n.Binding.Dataset != "" {
		for id, m := range machines {
			for _, d := range m.Datasets {
				if d.ID == n.Binding.Dataset {
					return id, d.ID
				}
			}
		}
	}
	for i := range n.Children {
		if machineID, dataset = tableListOf(&n.Children[i], machines); dataset != "" {
			return machineID, dataset
		}
	}
	return "", ""
}

// listEditFromForm is what the View tab of a list the assistant's pattern cannot read asks for, read from the form: the condition (a Field, how it compares, the value), how many
// rows the list reads, and how it is ordered. A refusal is in words and names what the person typed. Nothing is written here.
func listEditFromForm(form url.Values, machine *domain.Machine, dataset string) (installer.ListEdit, int, string) {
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
	if e.Where == nil && e.Limit == nil && e.Sort == nil {
		return e, http.StatusBadRequest, "there is nothing to change: ask for a condition, a number of rows or an order"
	}
	return e, 0, ""
}

// ownListOf finds the list the screen "<item>" of Application appID draws, when it is one this editor changes in place. The reason it is not, said in words, is the second
// answer: the assistant's own lists have their own form, and a screen with no Table has nothing to change.
func ownListOf(ctx context.Context, appID, item string) (machineID, dataset, why string) {
	for _, app := range rendering.CurrentWorkspace(ctx).Applications {
		if app.ID != appID {
			continue
		}
		for _, nav := range app.AllNavigation {
			if nav.ID != item {
				continue
			}
			if nav.Page == nil {
				return "", "", "this screen draws no list"
			}
			machines := machinesFor(ctx)
			if _, list := aiassist.ListOf(nav.ID, nav.Page, machines); list != nil {
				return "", "", "the assistant wrote this list and keeps it in its own form: change it in the View tab's list form, which is the one offered for it"
			}
			if machineID, dataset = tableListOf(nav.Page, machines); dataset == "" {
				return "", "", "this screen draws no table over a list of records"
			}
			return machineID, dataset, ""
		}
	}
	return "", "", "this screen is not part of this Workspace"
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
	machineID, dataset, why := ownListOf(ctx, appID, item)
	machine := machinesFor(ctx)[machineID]
	if dataset == "" || machine == nil {
		http.Error(w, why, http.StatusNotFound)
		return "", false
	}
	edit, status, message := listEditFromForm(req.PostForm, machine, dataset)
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
