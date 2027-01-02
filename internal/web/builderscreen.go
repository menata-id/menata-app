package web

import (
	"context"
	"menata.app/internal/pageprops"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"menata.app/internal/aiassist"
	"menata.app/internal/authorization"
	"menata.app/internal/composition"
	"menata.app/internal/config"
	"menata.app/internal/data"
	"menata.app/internal/domain"
	"menata.app/internal/execution"
	"menata.app/internal/installer"
	"menata.app/internal/rendering"
)

// The sections of the builder's tree, in the order the designs (U01-U04) draw them. A part's place is "<section>/<Machine>/<Field>": the
// Tree reads the title as a path, so a name that holds a slash is written with a different mark.
const (
	builderSectionData     = "Data & form"
	builderSectionViews    = "Views"
	builderSectionMenu     = "Menu"
	builderSectionWorkflow = "Workflow"
	builderSectionRules    = "Rules"
	builderSectionChecks   = "Needs checking"
)

// builderKindWord is what the tree and the inspector's heading call a kind of part, in the plain words of the design's tree (U03: "Vendor data", "Home page",
// "Pending component"): the person's word for it, not the runtime's. The kind itself (`fld_kind`) stays what the builder branches on.
func builderKindWord(kind string) string {
	switch kind {
	case "Machine":
		return "data"
	case "Field":
		return "field"
	case "Permission":
		return "access"
	case "Screen", "Declared page":
		return "page"
	case "List", "Own list":
		return "list"
	case "Layout":
		return "layout"
	case "Text":
		return "text"
	case "Component":
		return "component"
	case "Rule", "Fixed rule":
		return "" // a rule is a sentence and sits under "Rules": its kind in the row only wraps it
	case "Check":
		return "check"
	case "Menu":
		return "menu"
	case "Menu item":
		return "menu item"
	case "Section":
		return "section"
	case "Workflow":
		return "workflow"
	}
	return strings.ToLower(kind)
}

// A section of the tree is a part of its own: a heading a person can select, with a "+" beside it that opens the form which adds to the section. Its id
// is "<app>/sections/<key>".
const (
	builderSectionKeyData  = "data"
	builderSectionKeyViews = "views"
	builderSectionKeyMenu  = "menu"
)

// menuOrder is the menu's entries in the order it draws them: the items in no group first, then each group in the order its first item is declared, and in each the
// top-level items with the items under them.
func menuOrder(menu []domain.NavigationItem) []domain.NavigationItem {
	var groups []string
	for _, n := range menu {
		if n.Group != "" && !slices.Contains(groups, n.Group) {
			groups = append(groups, n.Group)
		}
	}
	var out []domain.NavigationItem
	for _, g := range append([]string{""}, groups...) {
		for _, top := range menu {
			if top.Parent != "" || top.Group != g {
				continue
			}
			out = append(out, top)
			for _, child := range menu {
				if child.Parent == top.ID {
					out = append(out, child)
				}
			}
		}
	}
	return out
}

// menuIsRead lists the menu's entries only while the menu is the part being read (its section, or the menu itself), as a Machine's Fields are listed only while it is: every
// screen is already a row of the tree under Views, and the tree stays one row to a screen until the menu's arrangement is wanted.
func menuIsRead(selected, appID string, menu []domain.NavigationItem) []domain.NavigationItem {
	if selected == appID+"/sections/"+builderSectionKeyMenu || selected == appID+"/navigation" {
		return menu
	}
	return nil
}

func menuLabel(menu []domain.NavigationItem, id string) string {
	for _, n := range menu {
		if n.ID == id {
			return n.Label
		}
	}
	return id
}

// menuEntryWords says, in a line, who is offered an entry and what it counts.
func menuEntryWords(e domain.NavigationItem) string {
	words := "everyone"
	if len(e.VisibleTo) > 0 {
		words = "only " + strings.Join(e.VisibleTo, ", ")
	}
	if e.Badge != "" {
		words += " · shows a count"
	}
	return words
}

// builderPlaceName is a name as one segment of a part's place: a slash would read as a folder.
func builderPlaceName(name string) string {
	name = strings.TrimSpace(strings.ReplaceAll(name, "/", "-"))
	if name == "" {
		return "(unnamed)"
	}
	return name
}

// builderNodesProvider is the reader of the `builder_nodes` source: for every Application of the Workspace, its parts in the order the tree shows
// them. The id of a part is the Application's id and the part's metadata path, so one part of one Application is one record whichever Applications
// share a Machine; the address selects it with `?node=`. Nothing here is written: the builder's writes are `builder.Apply` through its own routes.
func builderNodesProvider(store *data.Store, cfg config.Config) composition.RuntimeProvider {
	return func(ctx context.Context, l *composition.Loader, viewer domain.Actor) ([]*data.Record, error) {
		// The inspector has three tabs: Settings, Ask AI and Code. Every other word, the Details, Edit, View, Try and Rules of an address from before,
		// opens Settings, so a redirect or a link kept anywhere still lands on the part's settings.
		selected, tab := l.SourceParam("builder_nodes", "node"), "Setup"
		switch l.SourceParam("builder_nodes", "tab") {
		case "code":
			tab = "Code"
		case "ask":
			tab = "Ask"
		}
		rec := l.SourceParam("builder_nodes", "rec")
		workspaceID, _ := data.WorkspaceScope(ctx)
		machines := machinesFor(ctx)
		var out []*data.Record
		// One read for every rule of every Application: the loop below visits each Application, and a
		// read inside it repeats once per Application (a Workspace's Machine ids are unique, so one
		// map serves them all).
		var every []string
		for _, app := range rendering.CurrentWorkspace(ctx).Applications {
			for _, id := range app.Machines {
				if machines[id] != nil {
					every = append(every, id)
				}
			}
		}
		var latest map[string]data.EventRun
		if len(every) > 0 {
			latest, _ = store.LatestEventRuns(ctx, every)
		}
		for _, app := range rendering.CurrentWorkspace(ctx).Applications {
			add := func(place, path, kind, detail string, own ...[2]string) {
				id := app.ID + "/" + path
				tab := tab
				if tab == "Setup" {
					tab = settingsOf(kind)
				}
				out = append(out, &data.Record{ID: id, MachineID: "mch_builder_node", WorkspaceID: workspaceID, Values: map[string]any{
					"fld_id": id, "fld_app": app.ID, "fld_title": place, "fld_about": builderKindWord(kind), "fld_note": detail + " · " + path, "fld_kind": kind, "fld_path": path,
					"fld_link": "/builder/" + url.PathEscape(app.ID) + "?" + url.Values{"node": {id}}.Encode(), "fld_tab": tab,
					"fld_code": codeOf(wantsCode(id, selected, tab), ctx, store, cfg, app.ID, path),
				}})
				for _, kv := range own {
					out[len(out)-1].Values[kv[0]] = kv[1]
				}
			}
			var owned []*domain.Machine
			for _, id := range app.Machines {
				if m := machines[id]; m != nil {
					owned = append(owned, m)
				}
			}
			section := func(key, name, detail string) {
				add(name, "sections/"+key, "Section", detail, [2]string{"fld_icon", "plus"})
				if key == builderSectionKeyData && tab == "Setup" {
					out[len(out)-1].Values["fld_tab"] = "SectionData" // nothing adds a Machine by hand yet: the pane says so and points at the AI
				}
				if key == builderSectionKeyViews && tab == "Setup" {
					out[len(out)-1].Values["fld_tab"] = "SectionViews" // a new page, with what a menu item may carry; a list of a Machine's records is the menu form beneath it
				}
			}
			section(builderSectionKeyData, builderSectionData, plural2(len(owned), "part"))
			for _, m := range owned {
				place := builderSectionData + "/" + builderPlaceName(m.Name)
				add(place, "machines/"+m.ID, "Machine", plural2(len(m.Fields), "field"), [2]string{"fld_list_machine", m.ID})
				if !machineIsRead(selected, app.ID, m.ID) {
					continue // the tree lists a Machine's Fields and Permissions while the Machine, or one of them, is the part being read (mockup U03 lists Machines only)
				}
				for _, f := range m.Fields {
					detail := string(f.Type)
					if f.Required {
						detail += ", required"
					}
					add(place+"/"+builderPlaceName(f.Name), "machines/"+m.ID+"/fields/"+f.ID, "Field", detail,
						[2]string{"fld_name", f.Name}, [2]string{"fld_required", strconv.FormatBool(f.Required)}, [2]string{"fld_options", choiceLines(m, f)}, [2]string{"fld_editable_by", strings.Join(f.EditableBy, "\n")}, [2]string{"fld_show_when", showWhenText(f.ShowWhen)})
				}
			}
			for _, m := range owned {
				if !machineIsRead(selected, app.ID, m.ID) {
					continue
				}
				for _, p := range m.Permissions {
					add(builderSectionData+"/"+builderPlaceName(m.Name)+"/Who may "+builderPlaceName(p.Action), "machines/"+m.ID+"/permissions/"+p.ID, "Permission",
						strings.Join(p.Roles, ", "), [2]string{"fld_roles", strings.Join(p.Roles, "\n")})
				}
			}
			section(builderSectionKeyViews, builderSectionViews, plural2(len(app.AllNavigation), "screen"))
			for i, item := range app.AllNavigation {
				kind := "Screen"
				if item.Page != nil {
					kind = "Declared page"
				}
				listMachine, list := aiassist.ListOf(item.ID, item.Page, machines)
				own := [][2]string{}
				if list != nil {
					kind = "List"
					if lm := machines[listMachine]; lm != nil {
						names := map[string]string{}
						for _, f := range lm.Fields {
							names[f.ID] = f.Name
						}
						own = listValues(lm.ID, names, list)
					}
				}
				if list == nil && item.Page != nil {
					if drawn := aiassist.DrawnListOf(item.Page, machines); drawn.Dataset != "" {
						ownMachine, ownDataset, table := drawn.MachineID, drawn.Dataset, drawn.Node
						kind = "Own list"
						seeAll, _ := aiassist.SeeAllOf(item.Page, ownDataset)
						own = append(own, [2]string{"fld_list_machine", ownMachine}, [2]string{"fld_columns", strings.Join(aiassist.ColumnLabels(table, machines[ownMachine]), "\n")}, [2]string{"fld_see_all", seeAll}, [2]string{"fld_row_actions", strings.Join(aiassist.RowActionsOf(table, machines[ownMachine]), "\n")})
						own = append(own, placeValues(ctx, app.ID, item.ID, ownDataset, machines[ownMachine])...)
					}
				}
				add(builderSectionViews+"/"+builderPlaceName(item.Label), "navigation/"+item.ID, kind, item.Route, append(own,
					[2]string{"fld_name", item.Label}, [2]string{"fld_position", strconv.Itoa(i + 1)}, [2]string{"fld_count", strconv.Itoa(len(app.AllNavigation))},
					[2]string{"fld_parent", item.Parent}, [2]string{"fld_group", item.Group}, [2]string{"fld_visible_to", strings.Join(item.VisibleTo, "\n")}, [2]string{"fld_badge", item.Badge})...)
				for _, part := range pageParts(item, selected) {
					// The Settings tab reads a part's properties from the card's `detail` role (the roles are a closed set); the Code tab reads the file from it.
					own := [][2]string{{"fld_node", part.Node}, {"fld_values", part.Values}}
					if tab != "Code" {
						own = append(own, [2]string{"fld_code", part.Props})
					}
					add(builderSectionViews+"/"+builderPlaceName(item.Label)+"/"+part.Place, part.Path, part.Kind, part.Detail, own...)
				}
			}
			if len(owned) > 0 {
				for _, m := range owned {
					for _, e := range m.Events {
						last := "never ran"
						if r, ok := latest[m.ID+"/"+e.ID]; ok {
							last = "last " + r.Outcome + " " + domain.LocalTime(r.RanAt, rendering.CurrentWorkspace(ctx).Zone).Format("2006-01-02 15:04")
						}
						state := "on"
						if e.Disabled {
							state = "off"
						}
						kind := "Rule"
						if !aiassist.EventDescribed(e) {
							kind = "Fixed rule" // carried through unchanged by the builder: it is shown and its runs are read, but it has no switch here yet
						}
						add(builderSectionRules+"/"+builderPlaceName(m.Name)+"/"+builderPlaceName(ruleWords(m, e)), "machines/"+m.ID+"/events/"+e.ID, kind, "what happens when something changes · "+state+" · "+last,
							[2]string{"fld_list_machine", m.ID}, [2]string{"fld_enabled", strconv.FormatBool(!e.Disabled)})
					}
				}
			}
			for i, c := range builderChecks(app, owned) {
				add(builderSectionChecks+"/"+builderPlaceName(c.Text), "checks/"+strconv.Itoa(i+1), "Check", c.Detail)
			}
			section(builderSectionKeyMenu, builderSectionMenu, plural2(len(app.Navigation), "entry"))
			add(builderSectionMenu+"/Application menu", "navigation", "Menu", strconv.Itoa(len(app.Navigation))+" entries in the menu")
			for _, m := range owned {
				if f := statusFieldOf(m); f != nil {
					add(builderSectionWorkflow+"/"+builderPlaceName(m.Name), "machines/"+m.ID+"/workflow", "Workflow", plural2(len(f.Options), "status")+" and the moves between them",
						[2]string{"fld_list_machine", m.ID})
				}
			}
		}
		// The Test tab of a rule: what the rule would do for the record the request names, in words. It reads the record and the people the rule would tell, and writes nothing.
		if tab == "Setup" && rec != "" {
			appID, rest, _ := strings.Cut(selected, "/")
			if p := strings.Split(rest, "/"); len(p) == 4 && p[0] == "machines" && p[2] == "events" {
				if m := machinesFor(ctx)[p[1]]; m != nil {
					for _, e := range m.Events {
						if e.ID != p[3] {
							continue
						}
						record, err := store.GetRecord(ctx, m.ID, rec)
						said := "That record is not one of this Machine's."
						if err == nil {
							said = strings.Join(execution.DryRun(ctx, store, machines, m, record, e, time.Now()), "\n")
						}
						for _, r := range out {
							if r.ID == selected {
								r.Values["fld_code"] = said
							}
						}
					}
				}
			}
			_ = appID
		}
		// A menu item's Edit tab likewise starts from the menu as the viewer's draft leaves it.
		if tab == "Setup" {
			appID, rest, _ := strings.Cut(selected, "/")
			if item, ok := strings.CutPrefix(rest, "navigation/"); ok && item != "" {
				if raw, err := store.ListAppDrafts(ctx, workspaceID, viewer.ID, "the menu item form"); err == nil && raw[appID] != nil {
					if app, err := stagedApplication(ctx, store, cfg, appID, viewer.ID); err == nil {
						for at, n := range app.Navigation {
							if n.ID != item {
								continue
							}
							for _, r := range out {
								if r.ID == selected {
									r.Values["fld_name"], r.Values["fld_position"], r.Values["fld_count"] = n.Label, strconv.Itoa(at+1), strconv.Itoa(len(app.Navigation))
									r.Values["fld_parent"], r.Values["fld_visible_to"], r.Values["fld_badge"] = n.Parent, strings.Join(n.VisibleTo, "\n"), n.Badge
									if n.List != nil {
										if sm := stagedMachine(app, n.MachineID); sm != nil {
											names := map[string]string{}
											for _, f := range sm.Fields {
												names[f.ID] = f.Name
											}
											for _, kv := range listValues(sm.ID, names, n.List) {
												r.Values[kv[0]] = kv[1]
											}
										}
									}
								}
							}
						}
					}
				}
			}
		}
		// The Edit tab starts from the Field as the viewer's draft leaves it, so a form shows what is staged and a change staged earlier can be undone.
		if tab == "Setup" {
			appID, rest, _ := strings.Cut(selected, "/")
			if p := strings.Split(rest, "/"); len(p) == 4 && p[0] == "machines" && p[2] == "fields" {
				if raw, err := store.ListAppDrafts(ctx, workspaceID, viewer.ID, "the field form"); err == nil && raw[appID] != nil {
					if app, err := stagedApplication(ctx, store, cfg, appID, viewer.ID); err == nil {
						if m := stagedMachine(app, p[1]); m != nil {
							for _, f := range m.Fields {
								if f.ID != p[3] {
									continue
								}
								for _, r := range out {
									if r.ID == selected {
										r.Values["fld_name"], r.Values["fld_required"] = f.Name, strconv.FormatBool(f.Required)
										r.Values["fld_options"], r.Values["fld_editable_by"] = stagedChoiceLines(m, f), strings.Join(f.EditableBy, "\n")
										r.Values["fld_show_when"] = ""
										if f.ShowWhen != nil {
											r.Values["fld_show_when"] = f.ShowWhen.Field + ":" + f.ShowWhen.Equals
										}
									}
								}
							}
						}
					}
				}
			}
		}
		return out, nil
	}
}

// settingsOf is what the Settings tab draws for a kind of part: the form that changes it, and where a part has a second thing to do (a list's menu entry,
// a rule's trial, a Machine's new rule) both, in the order a person reaches for them. A kind with nothing to change is read.
func settingsOf(kind string) string {
	switch kind {
	case "Machine":
		return "SettingsMachine" // a new Field, and a rule started from an example
	case "List":
		return "SettingsList" // its columns, order, chips and search, and its place in the menu
	case "Own list":
		return "SettingsOwnList" // a condition, how many rows and the order, written in the Workspace's own file, and its place in the menu
	case "Screen", "Declared page":
		return "MenuItem"
	case "Layout", "Text", "Component":
		return "SettingsNode" // the properties its kind may carry, with their choices (read from the capability; changing them is the next step)
	case "Menu", "Section":
		return "MenuAdd" // a section's "+" adds to it (the Data section overrides this: nothing adds a Machine by hand yet)
	case "Field":
		return "Edit"
	case "Permission":
		return "Access"
	case "Rule":
		return "SettingsRule" // switched on or off, and tried on a real record
	case "Fixed rule":
		return "RuleTest"
	case "Workflow":
		return "Flow"
	}
	return "Details"
}

// machineIsRead says whether the selected part ("<app>/machines/<machine>[/...]") is the Machine or one of its Fields or Permissions.
func machineIsRead(selected, appID, machineID string) bool {
	prefix := appID + "/machines/" + machineID
	return selected == prefix || strings.HasPrefix(selected, prefix+"/fields/") || strings.HasPrefix(selected, prefix+"/permissions/")
}

// stagedChoiceLines is choiceLines for a Field as the draft leaves it.
func stagedChoiceLines(m *aiassist.GeneratedMachine, f aiassist.GeneratedField) string {
	lines := make([]string, len(f.Options))
	for i, o := range f.Options {
		lines[i] = o
		if m.StatusCategories != nil && m.StatusCategories.Field == f.ID {
			for _, v := range m.StatusCategories.Values {
				if v.Option == o {
					lines[i] += " | " + v.Category
				}
			}
		}
	}
	return strings.Join(lines, "\n")
}

// statusFieldOf is the Machine's status Field, nil when it has none.
func statusFieldOf(m *domain.Machine) *domain.Field {
	for i := range m.Fields {
		if m.Fields[i].Type == domain.FieldTypeStatus {
			return &m.Fields[i]
		}
	}
	return nil
}

// builderMode turns on the builder preview for a request that asks for it (`?builder=1`) and comes from a Workspace admin: the page is then drawn as
// always, with each part that is one piece of the Application's metadata naming itself (rendering.NodePathAttr) and its clicks reported to the frame.
// For anyone else the parameter is ignored, so a member who adds it to a link sees the ordinary page. It reads the membership the request already
// resolved (`membershipFor`), so it costs no query.
func builderMode(store *data.Store, cfg config.Config) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if req.Method == http.MethodGet && req.URL.Query().Get("builder") == "1" {
				userID, _ := authorization.CurrentUserID(req, cfg.SessionKeys())
				workspaceID, _ := data.WorkspaceScope(req.Context())
				m, err := membershipFor(req.Context(), store, workspaceID, userID)
				// The same admission as requireWorkspaceAdmin: an admin's membership, or the configured admin identity that has none.
				if err == nil && ((m != nil && m.WorkspaceRole == "admin") || (m == nil && userID != "" && userID == cfg.AdminUserID)) {
					ctx := rendering.WithBuilderMode(req.Context())
					if as := req.URL.Query().Get("as"); as != "" {
						// Previewed as a role the Application declares, and only one: any other name holds no role there, which fails closed.
						if app, ok := rendering.CurrentApplication(ctx); ok && slices.Contains(app.Roles, as) {
							ctx = rendering.WithPreviewRole(ctx, as)
						} else {
							ctx = rendering.WithPreviewRole(ctx, rendering.PreviewNoRole)
						}
					}
					req = req.WithContext(ctx)
				}
			}
			next.ServeHTTP(w, req)
		})
	}
}

// codeOf is the text of the metadata file that declares a part, for the Code tab of the one part the request selected: the Application's file for its
// screens and menu, the Machine's own file for a Machine, a Field or a workflow. "" when the tab is not Code or the file cannot be found (the tab then
// says so); only the selected part's file is read.
func codeOf(wanted bool, ctx context.Context, store *data.Store, cfg config.Config, appID, path string) string {
	if !wanted || cfg.MetadataPath == "" {
		return ""
	}
	manifest, _, err := workspaceInstallation(ctx, store, cfg)
	if err != nil {
		return ""
	}
	var rel string
	if machineID, ok := strings.CutPrefix(path, "machines/"); ok {
		machineID, _, _ = strings.Cut(machineID, "/")
		rel, err = aiassist.FileMachineResolver{WorkspaceManifestPath: manifest}.MachineFile(machineID)
	} else {
		rel, err = installer.ApplicationFileOf(manifest, appID)
	}
	if err != nil {
		return ""
	}
	text, err := os.ReadFile(filepath.Join(filepath.Dir(manifest), rel))
	if err != nil {
		return ""
	}
	return string(text)
}

// wantsCode says whether a part's file is read: only the one part the request selected, and only on the Code tab, so a tree of hundreds of parts reads at
// most one file.
func wantsCode(id, selected, tab string) bool {
	return selected != "" && id == selected && tab == "Code"
}

// builderMenuProvider is the reader of the `builder_menu` source: while the menu is the part read, the menu's arrangement (design, "Susunan menu") as one list in the
// order the menu draws it -- a heading for each group ("— kelompok —"), each item under its group and its parent. An item says who is offered it, where a drag of it is posted
// (`move`) and that a drop on it means "next to this item" (`onto`); a heading takes a drop that puts the item in the group. An item is a way to the screen that holds its own
// settings, which is where its link goes.
func builderMenuProvider(store *data.Store, cfg config.Config) composition.RuntimeProvider {
	return func(ctx context.Context, l *composition.Loader, viewer domain.Actor) ([]*data.Record, error) {
		workspaceID, _ := data.WorkspaceScope(ctx)
		selected := l.SourceParam("builder_menu", "node")
		var out []*data.Record
		for _, app := range rendering.CurrentWorkspace(ctx).Applications {
			link := func(node string) string {
				return "/builder/" + url.PathEscape(app.ID) + "?" + url.Values{"node": {node}}.Encode()
			}
			add := func(place, id, note, to, move, onto string) {
				out = append(out, &data.Record{ID: app.ID + "/" + id, MachineID: "mch_builder_menu", WorkspaceID: workspaceID, Values: map[string]any{
					"fld_id": app.ID + "/" + id, "fld_app": app.ID, "fld_title": place, "fld_note": note, "fld_link": link(to), "fld_move": move, "fld_onto": onto,
				}})
			}
			var headed []string
			var menu []domain.NavigationItem
			bar := map[string]bool{} // the first three items of the menu are the bar at the bottom of a phone; a nested item and the rest are in its More list
			if len(menuIsRead(selected, app.ID, app.Navigation)) > 0 {
				seen, groups, err := seenMenu(ctx, store, cfg, app.ID, viewer.ID)
				if err != nil {
					return nil, err
				}
				for _, n := range seen {
					menu = append(menu, domain.NavigationItem{ID: n.ID, Label: n.Label, Parent: n.Parent, Group: groups[n.ID], VisibleTo: n.VisibleTo, Badge: n.Badge})
				}
				for _, n := range menu {
					if n.Parent == "" && len(bar) < 3 {
						bar[n.ID] = true
					}
				}
			}
			for _, e := range menuOrder(menu) {
				if e.Group != "" && !slices.Contains(headed, e.Group) {
					headed = append(headed, e.Group)
					add(builderPlaceName(e.Group), "menu/group/"+e.Group, "", app.ID+"/sections/"+builderSectionKeyMenu, "", "group:"+e.Group)
				}
				place := ""
				if e.Group != "" {
					place += builderPlaceName(e.Group) + "/"
				}
				if e.Parent != "" {
					place += builderPlaceName(menuLabel(app.Navigation, e.Parent)) + "/"
				}
				place += builderPlaceName(e.Label)
				phone := "in More on a phone"
				if bar[e.ID] {
					phone = "bottom bar on a phone"
				}
				add(place, "menu/"+e.ID, menuEntryWords(e)+" · "+phone, app.ID+"/navigation/"+e.ID,
					"/runtime-actions/move_menu_item?"+url.Values{"record": {app.ID + "/navigation/" + e.ID}}.Encode(), "item:"+e.ID)
			}
		}
		return out, nil
	}
}

// builderRolesProvider is the reader of the `builder_roles` source: for every Application, the ways the builder's preview can be looked at -- as the
// admin who is building it (no role), then as someone who holds each role the Application declares. Each says whether it is the one the request chose
// (`?as=`) and carries the builder's own address with that choice and the part and tab already chosen kept, so changing the viewer never loses your place.
func builderRolesProvider() composition.RuntimeProvider {
	return func(ctx context.Context, l *composition.Loader, _ domain.Actor) ([]*data.Record, error) {
		workspaceID, _ := data.WorkspaceScope(ctx)
		node, tab, chosen, try := l.SourceParam("builder_roles", "node"), l.SourceParam("builder_roles", "tab"), l.SourceParam("builder_roles", "as"), l.SourceParam("builder_roles", "try")
		var out []*data.Record
		for _, app := range rendering.CurrentWorkspace(ctx).Applications {
			add := func(role, title string) {
				q := url.Values{}
				for k, v := range map[string]string{"node": node, "tab": tab, "as": role, "try": try} {
					if v != "" {
						q.Set(k, v)
					}
				}
				state := "Other"
				if role == chosen {
					state = "Current"
				}
				id := app.ID + "/" + role
				out = append(out, &data.Record{ID: id, MachineID: "mch_builder_role", WorkspaceID: workspaceID, Values: map[string]any{
					"fld_id": id, "fld_app": app.ID, "fld_title": title, "fld_state": state,
					"fld_link": "/builder/" + url.PathEscape(app.ID) + "?" + q.Encode(),
				}})
			}
			add("", "As the builder")
			for _, role := range app.Roles {
				add(role, "As "+role)
			}
		}
		return out, nil
	}
}

// choiceLines is a Field's choices as the Edit tab's box shows them, one a line, each followed by "| category" when the Machine colours it.
func choiceLines(m *domain.Machine, f domain.Field) string {
	lines := make([]string, len(f.Options))
	for i, o := range f.Options {
		lines[i] = o
		if m.StatusCategories != nil && m.StatusCategories.Field == f.ID {
			if c, ok := m.StatusCategories.Values[o]; ok {
				lines[i] += " | " + string(c)
			}
		}
	}
	return strings.Join(lines, "\n")
}

// builderCheck is one thing about an Application that loads and runs but is worth a look (the designs' "1 hal perlu dicek"): not a fault -- a fault does
// not load -- but a thing declared and doing nothing. Detail is what to do about it, in a line.
type builderCheck struct{ Text, Detail string }

// builderChecks lists what is worth a look in an Application, in a stable order: a status choice the Machine does not give a colour to, and a role that
// no permission, transition or event of the Application names (so holding it changes nothing). Each is derived from the metadata alone, so the list is
// never a second record of anything.
func builderChecks(app domain.Application, owned []*domain.Machine) []builderCheck {
	var out []builderCheck
	for _, m := range owned {
		sf := statusFieldOf(m)
		if sf == nil || m.StatusCategories == nil || m.StatusCategories.Field != sf.ID {
			continue
		}
		var plain []string
		for _, o := range sf.Options {
			if _, ok := m.StatusCategories.Values[o]; !ok {
				plain = append(plain, o)
			}
		}
		if len(plain) > 0 {
			out = append(out, builderCheck{Text: builderPlaceName(m.Name) + ": no colour for " + strings.Join(plain, ", "),
				Detail: "These choices of " + sf.Name + " are drawn plain while the others carry a colour; write them as `Choice | done` in the field's Edit tab when they are added."})
		}
	}
	named := map[string]bool{}
	for _, m := range owned {
		for _, p := range m.Permissions {
			for _, r := range p.Roles {
				named[r] = true
			}
		}
		for _, t := range m.Transitions {
			for _, r := range t.Roles {
				named[r] = true
			}
		}
		for _, e := range m.Events {
			if e.Then.Notify != nil {
				named[e.Then.Notify.RecipientRole] = true
			}
		}
		for _, f := range m.Fields {
			for _, r := range f.EditableBy {
				named[r] = true
			}
		}
	}
	for _, r := range app.Roles {
		if !named[r] {
			out = append(out, builderCheck{Text: "Role " + r + " is named by nothing", Detail: "No permission, transition, event or field of this application names the role " + r + ", so holding it changes nothing."})
		}
	}
	return out
}

// showWhenText is a Field's `show_when:` as the Edit tab's picker holds it, "<field>:<option>", empty for a Field asked always.
func showWhenText(c *domain.FieldCondition) string {
	if c == nil {
		return ""
	}
	return c.Field + ":" + c.Equals
}

// listValues are what the View tab's form starts from for a list: the Machine it lists, its columns by their Field names (one a line, in order), how it is ordered, the status
// its chips count by and the text Fields its search looks in.
func listValues(machineID string, names map[string]string, l *aiassist.GeneratedList) [][2]string {
	var cols []string
	for _, id := range l.Columns {
		cols = append(cols, names[id])
	}
	dir := l.Direction
	if dir == "" {
		dir = "desc"
	}
	sort := l.SortField
	if sort == "" {
		sort = "created_at"
	}
	density := l.Density
	if density == "" {
		density = "regular"
	}
	return [][2]string{{"fld_list_machine", machineID}, {"fld_columns", strings.Join(cols, "\n")}, {"fld_sort", sort}, {"fld_direction", dir}, {"fld_filter", l.FilterField}, {"fld_search", strings.Join(l.SearchFields, "\n")},
		{"fld_density", density}, {"fld_group_by", l.GroupBy}, {"fld_row_tone", l.RowTone}}
}

// builderStepsProvider is the reader of the `builder_steps` source: for the workflow part the request selects (`machines/<machine>/workflow` of an Application of this
// Workspace), one record per status of the Machine's lifecycle -- its meaning, how many records stand in it, the edges that leave it and who may take each, and what is
// wrong with it. The workflow is composition.ResolveProcess's reading of `transitions:` and `status_categories:`; nothing here is stored. Counts are one cheap statement per
// status, asked only for the selected workflow.
func builderStepsProvider(store *data.Store) composition.RuntimeProvider {
	return func(ctx context.Context, l *composition.Loader, _ domain.Actor) ([]*data.Record, error) {
		selected, try, as := l.SourceParam("builder_steps", "node"), l.SourceParam("builder_steps", "try"), l.SourceParam("builder_steps", "as")
		appID, rest, _ := strings.Cut(selected, "/")
		parts := strings.Split(rest, "/")
		if len(parts) != 3 || parts[0] != "machines" || parts[2] != "workflow" {
			return nil, nil
		}
		owned := false
		for _, app := range rendering.CurrentWorkspace(ctx).Applications {
			owned = owned || (app.ID == appID && slices.Contains(app.Machines, parts[1]))
		}
		m := machinesFor(ctx)[parts[1]]
		if !owned || m == nil {
			return nil, nil
		}
		counts := map[string]int{}
		if field := m.StatusField(); field != "" {
			for _, f := range m.Fields {
				if f.ID != field {
					continue
				}
				for _, o := range f.Options {
					n, err := store.CountRecordsSelect(ctx, m.ID, "workflow:"+o, []data.FieldPredicate{{Field: field, Value: o}})
					if err != nil {
						return nil, err
					}
					counts[o] = n
				}
			}
		}
		g, ok := composition.ResolveProcess(m, counts)
		if !ok {
			return nil, nil
		}
		edge := map[string]composition.ProcessEdge{}
		for _, e := range g.Edges {
			edge[e.ID] = e
		}
		workspaceID, _ := data.WorkspaceScope(ctx)
		var out []*data.Record
		for _, n := range g.Nodes {
			var leaves []string
			for _, id := range n.Out {
				e := edge[id]
				line := e.Name + " → " + e.To
				if len(e.Roles) > 0 {
					line += " · " + strings.Join(e.Roles, ", ")
				}
				if e.ActorField != "" {
					line += " · the person in " + e.ActorField
				}
				leaves = append(leaves, line)
			}
			var issues []string
			for _, i := range g.Issues {
				if i.Status == n.Status {
					issues = append(issues, i.Words)
				}
			}
			category := "Unmarked"
			if n.Category != "" {
				category = strings.ToUpper(n.Category[:1]) + n.Category[1:]
			}
			// Trying the flow writes nothing: standing at `try` as the role `as`, a status is "you are here", or one a move you may take leads to.
			words := plural2(n.Count, "record")
			switch {
			case try != "" && n.Status == try:
				words += " · you are here"
			case try != "":
				for _, e := range g.Edges {
					if e.From == try && e.To == n.Status && edgeTakenBy(e, as) {
						words += " · " + e.Name + " gets you here"
						break
					}
				}
			}
			q := url.Values{"node": {selected}, "try": {n.Status}}
			if as != "" {
				q.Set("as", as)
			}
			out = append(out, &data.Record{ID: selected + "#" + n.Status, MachineID: "mch_builder_step", WorkspaceID: workspaceID, Values: map[string]any{
				"fld_id": selected + "#" + n.Status, "fld_node": selected, "fld_title": n.Status, "fld_category": category,
				"fld_count": words, "fld_edges": strings.Join(leaves, "\n"), "fld_issue": strings.Join(issues, "\n"),
				"fld_link": "/builder/" + url.PathEscape(appID) + "?" + q.Encode(),
			}})
		}
		return out, nil
	}
}

// edgeTakenBy says whether someone holding the Application role `as` could take a move: a move that names no roles is anyone's, one that names some is theirs who hold one,
// and with no role chosen (the builder looking) every move can be taken. A move the runtime writes itself is no one's; one performed by another Action than `edit` keeps its rule in that Action's Permission, which a trial does not read, so it is offered. A move that names a person Field of the record is takeable by the person in it, which a trial has no
// record to know, so it is offered.
func edgeTakenBy(e composition.ProcessEdge, as string) bool {
	if e.Action == "" {
		return false // an edge the runtime itself writes ("System") is taken by no one
	}
	return as == "" || len(e.Roles) == 0 || slices.Contains(e.Roles, as)
}

// ruleWords says a rule in a line a person would: when it runs and what it does.
func ruleWords(m *domain.Machine, e domain.Event) string {
	name := func(id string) string {
		for _, f := range m.Fields {
			if f.ID == id {
				return f.Name
			}
		}
		return id
	}
	var when string
	switch {
	case e.Schedule != nil:
		when = name(e.Schedule.DateField) + " is " + e.Schedule.When
	case e.OnCreate:
		when = "a record is created"
	case e.WhenEquals != "":
		when = name(e.On) + " becomes " + e.WhenEquals
	default:
		when = name(e.On) + " changes"
	}
	var then string
	switch e.Then.Name {
	case domain.ServiceSendNotification:
		then = "tell someone"
		if n := e.Then.Notify; n != nil {
			switch {
			case n.RecipientRole != "":
				then = "tell everyone who is " + n.RecipientRole
			case n.RecipientGroupField != "":
				then = "tell the group in " + name(n.RecipientGroupField)
			default:
				then = "tell the person in " + name(n.RecipientField)
			}
		}
	case domain.ServiceLogActivity:
		then = "write an activity entry"
	case domain.ServiceSetField:
		then = "set a field"
		if e.Then.Set != nil {
			then = "set " + name(e.Then.Set.TargetField) + " to " + e.Then.Set.Value
		}
	case domain.ServiceRollupParentStatus:
		then = "update the parent's status"
	default:
		then = e.Then.Name
	}
	return "When " + when + ": " + then
}

// builderRunsProvider is the reader of the `builder_runs` source: for the rule the request selects (`machines/<machine>/events/<event>` of an Application of this Workspace), its last
// runs, newest first. It is what tells a rule that is quiet from one that is broken: a run says whether the rule ran, had nobody or nothing to act on, or failed, and why.
func builderRunsProvider(store *data.Store) composition.RuntimeProvider {
	return func(ctx context.Context, l *composition.Loader, _ domain.Actor) ([]*data.Record, error) {
		selected := l.SourceParam("builder_runs", "node")
		appID, rest, _ := strings.Cut(selected, "/")
		parts := strings.Split(rest, "/")
		if len(parts) != 4 || parts[0] != "machines" || parts[2] != "events" {
			return nil, nil
		}
		owned := false
		for _, app := range rendering.CurrentWorkspace(ctx).Applications {
			owned = owned || (app.ID == appID && slices.Contains(app.Machines, parts[1]))
		}
		if !owned {
			return nil, nil
		}
		runs, err := store.RecentEventRuns(ctx, parts[1], parts[3], 30)
		if err != nil {
			return nil, err
		}
		workspaceID, _ := data.WorkspaceScope(ctx)
		var out []*data.Record
		for i, r := range runs {
			outcome := strings.ToUpper(r.Outcome[:1]) + r.Outcome[1:]
			id := selected + "#" + strconv.Itoa(i)
			out = append(out, &data.Record{ID: id, MachineID: "mch_builder_run", WorkspaceID: workspaceID, Values: map[string]any{
				"fld_id": id, "fld_node": selected, "fld_title": domain.LocalTime(r.RanAt, rendering.CurrentWorkspace(ctx).Zone).Format("2006-01-02 15:04"), "fld_outcome": outcome, "fld_record": "record " + r.RecordID, "fld_detail": r.Detail,
			}})
		}
		return out, nil
	}
}

// pagePart is one component of a declared page as the builder's tree lists it.
type pagePart struct {
	// Path is the part's address, the one the preview names it by (`navigation/<item>/page.children[1]`).
	Path string
	// Place is where the tree shows it under its screen: the names of the parts it sits in, then its own.
	Place string
	// Kind is Layout, Text or Component, and Detail what it is: its type and, for words, the words.
	Kind, Detail string
	// Props is the node's properties as pageProps words them.
	Props string
	// Node is "<kind>/<type>" and Values the properties it declares ("name=value", "name~" for one read from data): what the Settings form is made from.
	Node, Values string
}

// pageParts lists the components of item's `page:` -- the root first, then each part in document order -- while that screen, or one of its parts,
// is the one being read. Any other selection lists none: a Workspace's tree stays one row per screen until a screen is opened, however many
// components its pages hold.
func pageParts(item domain.NavigationItem, selected string) []pagePart {
	_, rest, _ := strings.Cut(selected, "/")
	if item.Page == nil || (rest != "navigation/"+item.ID && !strings.HasPrefix(rest, "navigation/"+item.ID+"/")) {
		return nil
	}
	var out []pagePart
	var walk func(n domain.PageNode, path, place string)
	walk = func(n domain.PageNode, path, place string) {
		kind := "Component"
		switch n.Kind {
		case "layout":
			kind = "Layout"
		case "static":
			kind = "Text"
		}
		detail := n.Type
		if text := n.Props["text"]; text != "" {
			detail += ": " + text
		}
		out = append(out, pagePart{Path: path, Place: place, Kind: kind, Detail: detail, Props: pageProps(n), Node: n.Kind + "/" + n.Type, Values: pageValues(n)})
		for i, c := range n.Children {
			name := strconv.Itoa(i+1) + " " + c.Type
			walk(c, path+".children["+strconv.Itoa(i)+"]", place+"/"+builderPlaceName(name))
		}
	}
	walk(*item.Page, "navigation/"+item.ID+"/page", "Page")
	return out
}

// pageProps words a node's properties for the Settings tab, one per line: what the node's kind may carry (internal/pageprops), the value it has here
// ("(not set)" when it takes the default, "from the record: role" when the page reads it from data), and for a closed vocabulary its choices.
func pageProps(n domain.PageNode) string {
	var lines []string
	for _, s := range pageprops.For(n.Kind, n.Type) {
		value := "(not set)"
		if v := n.Props[s.Name]; v != "" {
			value = v
		} else if v := n.From[s.Name]; v != "" {
			value = "from the record: " + v
		}
		line := s.Name + " = " + value
		switch s.Control {
		case pageprops.Choice:
			line += "   [" + strings.Join(s.Choices, " | ") + "]"
		case pageprops.Toggle:
			line += "   [true]"
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// pageValues is what a node declares for each property its kind may carry: a line "name=value" for one it sets, "name~" for one it reads from data.
func pageValues(n domain.PageNode) string {
	var lines []string
	for _, s := range pageprops.For(n.Kind, n.Type) {
		if n.From[s.Name] != "" {
			lines = append(lines, s.Name+"~")
		} else if v := n.Props[s.Name]; v != "" {
			lines = append(lines, s.Name+"="+v)
		}
	}
	return strings.Join(lines, "\n")
}

// pageNodeAddress reads "navigation/<item>/page.children[1].children[0]" into the item and the child indexes from the page's root.
var pageNodeAddress = regexp.MustCompile(`^navigation/([^/]+)/page((?:\.children\[\d+\])*)$`)

func parsePageNodeAddress(rest string) (nav string, path []int, ok bool) {
	m := pageNodeAddress.FindStringSubmatch(rest)
	if m == nil {
		return "", nil, false
	}
	for _, step := range regexp.MustCompile(`\d+`).FindAllString(m[2], -1) {
		i, _ := strconv.Atoi(step)
		path = append(path, i)
	}
	return m[1], path, true
}

// pageNodeAt is the node of page at those child indexes, nil when there is none.
func pageNodeAt(page domain.PageNode, path []int) *domain.PageNode {
	n := &page
	for _, i := range path {
		if i < 0 || i >= len(n.Children) {
			return nil
		}
		n = &n.Children[i]
	}
	return n
}
