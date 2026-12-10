package builder

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"

	"menata.app/internal/aiassist"
	"menata.app/internal/installer"
	"menata.app/internal/metadata"
)

// Operation kinds. Each edits one key of the loader structs; capabilityOf names it.
const (
	OpRenameMachine      = "rename_machine"
	OpRenameField        = "rename_field"
	OpSetRequired        = "set_required"
	OpAddOption          = "add_option"
	OpRemoveOption       = "remove_option"
	OpRemoveField        = "remove_field"
	OpSetPermissionRoles = "set_permission_roles"
	OpAddField           = "add_field"
	OpSetDefault         = "set_default"
	OpAddPermission      = "add_permission"
	OpSetEditableBy      = "set_editable_by"
	OpSetShowWhen        = "set_show_when"
	OpRenameMenuItem     = "rename_menu_item"
	OpMoveMenuItem       = "move_menu_item"
	OpRemoveMenuItem     = "remove_menu_item"
	OpAddMenuItem        = "add_menu_item"
	OpSetMenuParent      = "set_menu_parent"
	OpSetMenuVisibleTo   = "set_menu_visible_to"
	OpSetMenuBadge       = "set_menu_badge"
	OpSetListColumns     = "set_list_columns"
	OpSetListSort        = "set_list_sort"
	OpSetListFilter      = "set_list_filter"
	OpSetListSearch      = "set_list_search"
	OpAddTransition      = "add_transition"
	OpSetListLayout      = "set_list_layout"
	OpSetRuleEnabled     = "set_rule_enabled"
	OpAddRule            = "add_rule"
	OpAddScheduledRule   = "add_scheduled_rule"
	// OpEditListText is a change to a list written as text in the Workspace's own file (installer.EditList): a condition of the person's own, how many rows, the order, the
	// Table's columns. It does not touch the model of the Application, so Apply passes it by; Review and Commit carry it out (textops.go).
	OpEditListText = "edit_list_text"
	// OpEditPageNode is a property of one component of a screen's `page:` set to a value, written as text in the Workspace's own file (installer.EditPageNode); like
	// OpEditListText it leaves the model as it is and Review and Commit carry it out (textops.go).
	OpEditPageNode = "edit_page_node"
	// OpMovePageNode, OpAddPageNode and OpRemovePageNode change the shape of a screen's `page:` -- a component moved one place among its siblings, one added at the end of
	// a layout, one taken out -- written as text like OpEditPageNode (installer.MovePageNode, AddPageNode, RemovePageNode).
	OpMovePageNode   = "move_page_node"
	OpAddPageNode    = "add_page_node"
	OpRemovePageNode = "remove_page_node"
	// OpAddPage is a new screen of the Application: a navigation item with a page that holds one placeholder, written after the last item of the Application's own file
	// (installer.AddPage). Its places are new ones, so it moves the address of nothing that was already there.
	OpAddPage = "add_page"
	// OpSetMenuGroup puts a menu item in a group (the submenu the top bar draws it in) or takes it out of one, one line of the Application's own file (installer.EditNavGroup).
	OpSetMenuGroup = "set_menu_group"
)

// Op is one edit. Machine, Field and Permission are ids (a name is never an identity); Value is a new name or
// option; Flag is the new boolean; Roles the new role set.
type Op struct {
	Kind       string   `json:"kind"`
	Machine    string   `json:"machine,omitempty"`
	Field      string   `json:"field,omitempty"`
	Permission string   `json:"permission,omitempty"`
	Value      string   `json:"value,omitempty"`
	Flag       bool     `json:"flag,omitempty"`
	Roles      []string `json:"roles,omitempty"`
	// Type, Options and Action describe a new thing: add_field takes Field (its id), Value (its name), Type, Flag (required)
	// and Options; add_permission takes Permission (its id), Action and Roles.
	Type    string   `json:"type,omitempty"`
	Options []string `json:"options,omitempty"`
	Action  string   `json:"action,omitempty"`
	// Category, on add_option and add_field, is the colour-meaning (start, active, attention, done, stopped) the new option is drawn in; it is
	// written into the Machine's status_categories. add_field takes it for its Options through Categories (option -> category).
	Category string `json:"category,omitempty"`
	// Item is a menu item's id (the menu operations) and Position the place it takes among the items, 1 for the first; add_menu_item takes Machine (the
	// Machine its new item opens) and Value (its label).
	Item string `json:"item,omitempty"`
	// Watch, on set_show_when, is the status Field of the Machine whose value (Value) asks for the Field Field.
	Watch string `json:"watch,omitempty"`
	// Fields, on the list operations, are the Fields of the Machine a list shows as columns or searches in.
	Fields []string `json:"fields,omitempty"`
	// From and To, on add_transition, are the statuses a move goes between; Value is its name, Field the status Field it moves and Roles who may take it.
	From       string            `json:"from,omitempty"`
	To         string            `json:"to,omitempty"`
	Position   int               `json:"position,omitempty"`
	Categories map[string]string `json:"categories,omitempty"`
	// ListEdit is what edit_list_text carries.
	ListEdit *ListEditOp `json:"list_edit,omitempty"`
	// PageNode is what edit_page_node carries.
	PageNode *PageNodeOp `json:"page_node,omitempty"`
	// PageShape is what move_page_node, add_page_node and remove_page_node carry.
	PageShape *PageShapeOp `json:"page_shape,omitempty"`
	// PageAdd is what add_page carries.
	PageAdd *PageAddOp `json:"page_add,omitempty"`
	// MenuGroup is what set_menu_group carries.
	MenuGroup *MenuGroupOp `json:"menu_group,omitempty"`
}

// capabilityOf maps each operation to the registry.Capabilities entry of the key it writes.
var capabilityOf = map[string]string{
	OpRenameMachine:      "machineDoc.name",
	OpRenameField:        "fieldDoc.name",
	OpSetRequired:        "fieldDoc.required",
	OpAddOption:          "fieldDoc.options",
	OpRemoveOption:       "fieldDoc.options",
	OpRemoveField:        "machineDoc.fields",
	OpSetPermissionRoles: "permissionDoc.roles",
	OpAddField:           "machineDoc.fields",
	OpSetDefault:         "fieldDoc.default",
	OpAddPermission:      "machineDoc.permissions",
	OpSetEditableBy:      "fieldDoc.editable_by",
	OpSetShowWhen:        "fieldDoc.show_when",
	OpRenameMenuItem:     "navItemDoc.label",
	OpMoveMenuItem:       "navItemDoc.priority",
	OpRemoveMenuItem:     "navItemDoc.id",
	OpAddMenuItem:        "navItemDoc.route",
	OpSetMenuParent:      "navItemDoc.parent",
	OpSetMenuVisibleTo:   "navItemDoc.visible_to",
	OpSetMenuBadge:       "navItemDoc.badge",
	OpSetListColumns:     "navItemDoc.route",
	OpSetListSort:        "navItemDoc.route",
	OpSetListFilter:      "navItemDoc.route",
	OpSetListSearch:      "navItemDoc.route",
	OpAddTransition:      "machineDoc.transitions",
	OpSetListLayout:      "navItemDoc.route",
	OpSetRuleEnabled:     "eventDoc.enabled",
	OpAddRule:            "machineDoc.events",
	OpAddScheduledRule:   "eventDoc.schedule",
	OpEditListText:       "navItemDoc.route",
	OpEditPageNode:       "navItemDoc.page",
	OpMovePageNode:       "navItemDoc.page",
	OpAddPageNode:        "navItemDoc.page",
	OpRemovePageNode:     "navItemDoc.page",
	OpAddPage:            "navItemDoc.page",
	OpSetMenuGroup:       "navItemDoc.group",
}

// Capability is the catalogue id of the key an operation of this kind edits, or "" for an unknown kind.
func Capability(kind string) string { return capabilityOf[kind] }

// Kinds lists the operation kinds in declaration order.
func Kinds() []string {
	out := make([]string, 0, len(capabilityOf))
	for k := range capabilityOf {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// Apply returns the Application as it should be once ops are applied to current, in order. It edits a copy.
// An id that names nothing is an error; whether the result is allowed is PlanUpdate's question, not this one's.
func Apply(current aiassist.GeneratedApplication, ops []Op) (aiassist.GeneratedApplication, error) {
	app := clone(current)
	for i, op := range ops {
		if err := apply(&app, op); err != nil {
			return aiassist.GeneratedApplication{}, fmt.Errorf("operation %d (%s): %w", i+1, op.Kind, err)
		}
	}
	return app, nil
}

func apply(app *aiassist.GeneratedApplication, op Op) error {
	switch op.Kind {
	case OpEditListText, OpEditPageNode, OpMovePageNode, OpAddPageNode, OpRemovePageNode, OpAddPage, OpSetMenuGroup:
		return nil // a text edit leaves the model as it is; Review and Commit carry it out against the files
	case OpRenameMenuItem, OpMoveMenuItem, OpRemoveMenuItem, OpSetMenuParent, OpSetMenuVisibleTo, OpSetMenuBadge, OpSetListColumns, OpSetListSort, OpSetListFilter, OpSetListSearch, OpSetListLayout:
		i := slices.IndexFunc(app.Navigation, func(n aiassist.GeneratedMenuItem) bool { return n.ID == op.Item })
		if i < 0 {
			return fmt.Errorf("menu item %q is not in application %s", op.Item, app.ID)
		}
		switch op.Kind {
		case OpRenameMenuItem:
			app.Navigation[i].Label = op.Value
		case OpRemoveMenuItem:
			app.Navigation = slices.Delete(app.Navigation, i, i+1)
		case OpSetMenuParent:
			app.Navigation[i].Parent = op.Value
		case OpSetMenuVisibleTo:
			app.Navigation[i].VisibleTo = slices.Clone(op.Roles)
		case OpSetMenuBadge:
			app.Navigation[i].Badge = op.Value
		case OpSetListColumns, OpSetListSort, OpSetListFilter, OpSetListSearch, OpSetListLayout:
			// Only a list the assistant wrote (read back as one) has these; everything else is a screen the model cannot name.
			if app.Navigation[i].List == nil {
				return fmt.Errorf("menu item %q is not a list this editor can change", op.Item)
			}
			list := *app.Navigation[i].List
			list.Columns, list.SearchFields = slices.Clone(list.Columns), slices.Clone(list.SearchFields)
			switch op.Kind {
			case OpSetListColumns:
				if len(op.Fields) == 0 {
					return fmt.Errorf("a list needs at least one column")
				}
				list.Columns = slices.Clone(op.Fields)
			case OpSetListSort:
				list.SortField, list.Direction = op.Field, op.Value
			case OpSetListFilter:
				list.FilterField = op.Field
			case OpSetListSearch:
				list.SearchFields = slices.Clone(op.Fields)
			case OpSetListLayout:
				// Value is the density, Field the Field the rows are grouped by, Watch the role whose tone each row takes; empty is none.
				list.Density, list.GroupBy, list.RowTone = op.Value, op.Field, op.Watch
			}
			app.Navigation[i].List = &list
		case OpMoveMenuItem:
			if op.Position < 1 || op.Position > len(app.Navigation) {
				return fmt.Errorf("position %d is not among the %d menu items", op.Position, len(app.Navigation))
			}
			item := app.Navigation[i]
			app.Navigation = slices.Delete(app.Navigation, i, i+1)
			app.Navigation = slices.Insert(app.Navigation, op.Position-1, item)
		}
		return nil
	case OpAddMenuItem:
		if machineByID(app, op.Machine) == nil {
			return fmt.Errorf("machine %q is not in application %s", op.Machine, app.ID)
		}
		app.Navigation = append(app.Navigation, aiassist.GeneratedMenuItem{Label: op.Value, MachineID: op.Machine})
		return nil
	}
	m := machineByID(app, op.Machine)
	if m == nil {
		return fmt.Errorf("machine %q is not in application %s", op.Machine, app.ID)
	}
	switch op.Kind {
	case OpRenameMachine:
		m.Name = op.Value
	case OpSetPermissionRoles:
		for i := range m.Permissions {
			if m.Permissions[i].ID == op.Permission {
				m.Permissions[i].Roles = slices.Clone(op.Roles)
				return nil
			}
		}
		return fmt.Errorf("permission %q is not on machine %s", op.Permission, m.ID)
	case OpAddPermission:
		if slices.ContainsFunc(m.Permissions, func(x aiassist.GeneratedPermission) bool { return x.ID == op.Permission }) {
			return fmt.Errorf("permission %q already exists on machine %s", op.Permission, m.ID)
		}
		m.Permissions = append(m.Permissions, aiassist.GeneratedPermission{ID: op.Permission, Action: op.Action, Roles: slices.Clone(op.Roles)})
	case OpAddRule, OpAddScheduledRule:
		events, err := RuleFromExample(m, op)
		if err != nil {
			return err
		}
		// The two kinds are one thing said two ways: a rule that runs on a write, and one that runs on the passage of time.
		if scheduled := op.Item == RuleExampleRemind || op.Item == RuleExampleClose; scheduled != (op.Kind == OpAddScheduledRule) {
			return fmt.Errorf("%s is not %s", op.Item, map[bool]string{true: "a rule on a write", false: "a rule on a schedule"}[op.Kind == OpAddRule])
		}
		m.Events = append(m.Events, events...)
		return nil
	case OpSetRuleEnabled:
		for i := range m.Events {
			if m.Events[i].ID == op.Item {
				m.Events[i].Disabled = !op.Flag
				return nil
			}
		}
		return fmt.Errorf("rule %q is not one this editor can switch on machine %s", op.Item, m.ID)
	case OpAddTransition:
		for _, f := range m.Fields {
			if f.ID == op.Field && f.Type == "status" {
				id := "trn_" + slugOf(op.Value)
				for n := 2; slices.ContainsFunc(m.Transitions, func(t aiassist.GeneratedTransition) bool { return t.ID == id }); n++ {
					id = "trn_" + slugOf(op.Value) + "_" + strconv.Itoa(n)
				}
				m.Transitions = append(m.Transitions, aiassist.GeneratedTransition{ID: id, Name: op.Value, Field: op.Field, From: op.From, To: op.To, Roles: slices.Clone(op.Roles)})
				return nil
			}
		}
		return fmt.Errorf("%q is not a status field of machine %s", op.Field, m.ID)
	case OpAddField:
		if slices.ContainsFunc(m.Fields, func(f aiassist.GeneratedField) bool { return f.ID == op.Field }) {
			return fmt.Errorf("field %q already exists on machine %s", op.Field, m.ID)
		}
		m.Fields = append(m.Fields, aiassist.GeneratedField{ID: op.Field, Name: op.Value, Type: op.Type, Required: op.Flag, Options: slices.Clone(op.Options)})
		nf := &m.Fields[len(m.Fields)-1]
		for _, o := range nf.Options {
			if c := op.Categories[o]; c != "" {
				if err := categorise(m, nf, o, c); err != nil {
					return err
				}
			}
		}
	case OpRemoveField:
		i := slices.IndexFunc(m.Fields, func(f aiassist.GeneratedField) bool { return f.ID == op.Field })
		if i < 0 {
			return fmt.Errorf("field %q is not on machine %s", op.Field, m.ID)
		}
		m.Fields = slices.Delete(m.Fields, i, i+1)
	case OpRenameField, OpSetRequired, OpSetDefault, OpAddOption, OpRemoveOption, OpSetEditableBy, OpSetShowWhen:
		i := slices.IndexFunc(m.Fields, func(f aiassist.GeneratedField) bool { return f.ID == op.Field })
		if i < 0 {
			return fmt.Errorf("field %q is not on machine %s", op.Field, m.ID)
		}
		f := &m.Fields[i]
		switch op.Kind {
		case OpRenameField:
			f.Name = op.Value
		case OpSetRequired:
			f.Required = op.Flag
		case OpSetDefault:
			f.Default = op.Value
		case OpSetEditableBy:
			f.EditableBy = slices.Clone(op.Roles)
		case OpSetShowWhen:
			// Watch is the status Field watched and Value the option that shows this one; an empty Watch clears it.
			f.ShowWhen = nil
			if op.Watch != "" {
				f.ShowWhen = &aiassist.GeneratedShowWhen{Field: op.Watch, Equals: op.Value}
			}
		case OpAddOption:
			if slices.ContainsFunc(f.Options, func(o string) bool { return strings.EqualFold(o, op.Value) }) {
				return fmt.Errorf("option %q already exists on %s (an option is the same whatever its case)", op.Value, f.ID)
			}
			f.Options = append(f.Options, op.Value)
			if op.Category != "" {
				if err := categorise(m, f, op.Value, op.Category); err != nil {
					return err
				}
			}
		case OpRemoveOption:
			j := slices.Index(f.Options, op.Value)
			if j < 0 {
				return fmt.Errorf("option %q is not on %s", op.Value, f.ID)
			}
			f.Options = slices.Delete(f.Options, j, j+1)
			// The colour goes with the choice, so a choice added and removed in one draft leaves nothing behind (an installed one is refused by the plan).
			if sc := m.StatusCategories; sc != nil && sc.Field == f.ID {
				sc.Values = slices.DeleteFunc(sc.Values, func(v aiassist.GeneratedStatusCategory) bool { return v.Option == op.Value })
			}
		}
	default:
		return fmt.Errorf("unknown operation kind %q", op.Kind)
	}
	return nil
}

// categorise gives an option of a status Field the category it is drawn in, in the Machine's status_categories. A Machine tracks one status that way
// (the one its status_categories names, or the first it is given), so a second status cannot be coloured here.
func categorise(m *aiassist.GeneratedMachine, f *aiassist.GeneratedField, option, category string) error {
	if f.Type != "status" {
		return fmt.Errorf("%s is not a status, so its options have no colour", f.ID)
	}
	if m.StatusCategories == nil {
		m.StatusCategories = &aiassist.GeneratedStatusCategories{Field: f.ID}
	}
	if m.StatusCategories.Field != f.ID {
		return fmt.Errorf("machine %s colours the options of %s, not of %s", m.ID, m.StatusCategories.Field, f.ID)
	}
	m.StatusCategories.Values = append(m.StatusCategories.Values, aiassist.GeneratedStatusCategory{Option: option, Category: category})
	return nil
}

func machineByID(app *aiassist.GeneratedApplication, id string) *aiassist.GeneratedMachine {
	for i := range app.Machines {
		if app.Machines[i].ID == id {
			return &app.Machines[i]
		}
	}
	return nil
}

// clone copies the parts Apply edits so the caller's value is never touched.
func clone(a aiassist.GeneratedApplication) aiassist.GeneratedApplication {
	a.Navigation = slices.Clone(a.Navigation)
	a.Machines = slices.Clone(a.Machines)
	for i := range a.Machines {
		m := &a.Machines[i]
		m.Fields = slices.Clone(m.Fields)
		for j := range m.Fields {
			m.Fields[j].Options = slices.Clone(m.Fields[j].Options)
		}
		m.Permissions = slices.Clone(m.Permissions)
		m.Transitions = slices.Clone(m.Transitions)
		m.Events = slices.Clone(m.Events)
		if sc := m.StatusCategories; sc != nil {
			m.StatusCategories = &aiassist.GeneratedStatusCategories{Field: sc.Field, Values: slices.Clone(sc.Values)}
		}
	}
	return a
}

// Plan is what a list of operations would do, before anything is written.
type Plan struct {
	// Change is the whole desired state the operations produce, in the shape the writer takes.
	Change aiassist.GeneratedChange
	// Plan is PlanUpdate's account: what is added, changed, removed (waiting on the owner) or refused.
	Plan aiassist.Plan
	// Files is the writer's own output diffed with the live files (the Code tab).
	Files []aiassist.FileChange
	// Version names the installation the plan was made against (Version); Commit refuses a plan whose version is no longer the live one.
	Version string
}

// Review applies ops to the installed Application and returns the plan and the diff. It writes nothing. A refused
// plan returns the Plan with an installer.RejectedError; a refusal is a finding for the person, not a fault.
func Review(workspaceManifestPath, appID string, ops []Op) (Plan, error) {
	model, text := splitOps(ops)
	if len(text) == 0 {
		return reviewModel(workspaceManifestPath, appID, model)
	}
	return reviewWithTextEdits(workspaceManifestPath, appID, model, text)
}

// reviewModel is Review for operations that all change the model.
func reviewModel(workspaceManifestPath, appID string, ops []Op) (Plan, error) {
	loaded, err := metadata.LoadApplication(workspaceManifestPath)
	if err != nil {
		return Plan{}, fmt.Errorf("load workspace: %w", err)
	}
	state := aiassist.ExistingStateFrom(loaded.Workspace)
	cur, ok := state.Applications[appID]
	if !ok {
		return Plan{}, installer.Rejected(fmt.Errorf("application %q is not installed in this workspace", appID))
	}
	current := aiassist.DescribeApplication(appID, cur)
	version, err := Version(workspaceManifestPath)
	if err != nil {
		return Plan{}, err
	}
	desired, err := Apply(current, ops)
	if err != nil {
		return Plan{}, installer.Rejected(err)
	}
	out := Plan{
		Version: version,
		Change:  aiassist.GeneratedChange{Kind: aiassist.KindUpdateApplication, TargetAppID: appID, Application: &desired},
		Plan:    aiassist.PlanUpdate(current, desired),
	}
	if err := aiassist.Validate(out.Change, state); err != nil {
		return out, installer.Rejected(err)
	}
	if out.Files, err = aiassist.Preview(workspaceManifestPath, out.Change); err != nil {
		return out, err
	}
	return out, nil
}

// ErrStale is a plan made against an installation that has since changed (another admin saved, or the assistant published).
// The person sees the plan again against what is there now; the edit is not applied blind.
var ErrStale = errors.New("the application changed since this plan was made; review it again")

// lock serialises Commit per Workspace manifest, so the version check and the write are one step within the process.
var lock sync.Map

// Commit writes the plan Review made for the same ops, if the installation is still the one it was made against
// (version) and every removal the plan asks for is among confirmed. It is the single write path: aiassist.Write, the
// same writer a published conversation uses, which load-verifies and rolls back. Snapshot and reload belong to the caller.
func Commit(workspaceManifestPath, appID string, ops []Op, version string, confirmed []string) error {
	mu, _ := lock.LoadOrStore(workspaceManifestPath, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	defer mu.(*sync.Mutex).Unlock()

	live, err := Version(workspaceManifestPath)
	if err != nil {
		return err
	}
	if live != version {
		return ErrStale
	}
	plan, err := Review(workspaceManifestPath, appID, ops)
	if err != nil {
		return err
	}
	if open := plan.Plan.Unconfirmed(confirmed); len(open) > 0 && hasModelOps(ops) {
		return installer.Rejected(fmt.Errorf("this update removes something the owner has not confirmed: %s", strings.Join(open, ", ")))
	}
	_, text := splitOps(ops)
	if len(text) == 0 {
		plan.Change.ConfirmedRemovals = confirmed
		_, err = aiassist.Write(workspaceManifestPath, plan.Change, aiassist.FileMachineResolver{WorkspaceManifestPath: workspaceManifestPath})
		return err
	}
	return commitWithTextEdits(workspaceManifestPath, plan, ops, confirmed)
}

// Staged is the Application as installed with ops applied and nothing else -- no validation, no write -- so a form can start from, and be compared with,
// what the admin's draft already says rather than what is installed.
func Staged(workspaceManifestPath, appID string, ops []Op) (aiassist.GeneratedApplication, error) {
	loaded, err := metadata.LoadApplication(workspaceManifestPath)
	if err != nil {
		return aiassist.GeneratedApplication{}, fmt.Errorf("load workspace: %w", err)
	}
	cur, ok := aiassist.ExistingStateFrom(loaded.Workspace).Applications[appID]
	if !ok {
		return aiassist.GeneratedApplication{}, installer.Rejected(fmt.Errorf("application %q is not installed in this workspace", appID))
	}
	desired, err := Apply(aiassist.DescribeApplication(appID, cur), ops)
	if err != nil {
		return aiassist.GeneratedApplication{}, installer.Rejected(err)
	}
	return desired, nil
}

// AppVersion names the state of one Application as the builder edits it: a hash of its description (its Machines, Fields, options, permissions, menu), not of the
// Workspace's files, so a draft is stale when *its Application* changed under it and not whenever anything in the Workspace was published.
func AppVersion(workspaceManifestPath, appID string) (string, error) {
	loaded, err := metadata.LoadApplication(workspaceManifestPath)
	if err != nil {
		return "", fmt.Errorf("load workspace: %w", err)
	}
	cur, ok := aiassist.ExistingStateFrom(loaded.Workspace).Applications[appID]
	if !ok {
		return "", installer.Rejected(fmt.Errorf("application %q is not installed in this workspace", appID))
	}
	raw, err := json.Marshal(aiassist.DescribeApplication(appID, cur))
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

// slugOf is a name in lower case with its words joined by "_", for an id made from it.
func slugOf(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "_"):
			b.WriteByte('_')
		}
	}
	if out := strings.Trim(b.String(), "_"); out != "" {
		return out
	}
	return "move"
}

// The ready-made rules a person can start from and then edit: tell the person a record is assigned to, forward a record to a role when it reaches a status, remind the person in a field when
// a date has passed, and close a record by itself when a date has passed. Each is written in the rule grammar a conversation uses, so what is made is an ordinary rule.
const (
	RuleExampleAssigned = "assigned"
	RuleExampleForward  = "forward"
	RuleExampleRemind   = "remind"
	RuleExampleClose    = "close"
)

// RuleExamples lists them, in the order a form offers them.
var RuleExamples = []string{RuleExampleAssigned, RuleExampleForward, RuleExampleRemind, RuleExampleClose}

// RuleFromExample builds the rule(s) of an example for a Machine: op.Item names the example, op.Field the Field it watches (a person, a status or a date, by the example), op.Watch the
// second Field it needs, op.Value a status option, op.Roles[0] a role. Ids are made from the example and kept unique among the Machine's rules.
func RuleFromExample(m *aiassist.GeneratedMachine, op Op) ([]aiassist.GeneratedEvent, error) {
	field := func(id string) *aiassist.GeneratedField {
		for i := range m.Fields {
			if m.Fields[i].ID == id {
				return &m.Fields[i]
			}
		}
		return nil
	}
	need := func(id, typ, what string) (*aiassist.GeneratedField, error) {
		f := field(id)
		if f == nil || f.Type != typ {
			return nil, fmt.Errorf("%s needs a %s field of %s, and %q is not one", what, typ, m.Name, id)
		}
		return f, nil
	}
	title := ""
	for _, cf := range m.CardFields {
		if cf.Role == "title" {
			title = "{" + cf.Field + "} "
		}
	}
	id := func(suffix string) string {
		base := "evt_" + slugOf(m.ID[len("mch_"):]) + "_" + suffix
		out := base
		for n := 2; slices.ContainsFunc(m.Events, func(e aiassist.GeneratedEvent) bool { return e.ID == out }) || slices.Contains(m.HiddenEvents, out); n++ {
			out = base + "_" + strconv.Itoa(n)
		}
		return out
	}
	switch op.Item {
	case RuleExampleAssigned:
		f, err := need(op.Field, "person", "telling the person a record is assigned to")
		if err != nil {
			return nil, err
		}
		return []aiassist.GeneratedEvent{{ID: id("assigned"), On: f.ID, Service: aiassist.EventServiceSendNotification, RecipientField: f.ID, PreferenceKey: "assigned",
			Summary: title + "was assigned to you"}}, nil
	case RuleExampleForward:
		f, err := need(op.Field, "status", "forwarding a record when it reaches a status")
		if err != nil {
			return nil, err
		}
		if !slices.Contains(f.Options, op.Value) {
			return nil, fmt.Errorf("%q is not one of the statuses of %s", op.Value, f.Name)
		}
		if len(op.Roles) == 0 {
			return nil, fmt.Errorf("forwarding a record needs the role it is forwarded to")
		}
		return []aiassist.GeneratedEvent{{ID: id("forward"), On: f.ID, WhenEquals: op.Value, Service: aiassist.EventServiceSendNotification, RecipientRole: op.Roles[0], PreferenceKey: "assigned",
			Summary: title + "is now " + op.Value}}, nil
	case RuleExampleRemind, RuleExampleClose:
		date, err := need(op.Field, "date", "a rule that waits for a date to pass")
		if err != nil {
			return nil, err
		}
		status, err := need(op.Watch, "status", "a rule that stops once a record is in its last status")
		if err != nil {
			return nil, err
		}
		if !slices.Contains(status.Options, op.Value) {
			return nil, fmt.Errorf("%q is not one of the statuses of %s", op.Value, status.Name)
		}
		schedule := &aiassist.GeneratedSchedule{DateField: date.ID, When: "overdue", GuardField: status.ID, GuardNotEquals: op.Value}
		if op.Item == RuleExampleClose {
			// The runtime tells a rule on a schedule has already run for a record by the entry a log_activity rule with the same schedule writes, so the close rule has one beside it.
			return []aiassist.GeneratedEvent{
				{ID: id("close_log"), Schedule: schedule, Service: aiassist.EventServiceLogActivity, Summary: "Closed: " + title + date.Name + " has passed"},
				{ID: id("close"), Schedule: schedule, Service: aiassist.EventServiceSetField, SetField: status.ID, SetValue: op.Value,
					Summary: title + "was closed because " + date.Name + " passed"},
			}, nil
		}
		person := ""
		for _, f := range m.Fields {
			if f.Type == "person" {
				person = f.ID
				break
			}
		}
		if person == "" {
			return nil, fmt.Errorf("a reminder tells the person in a person field, and %s has none", m.Name)
		}
		return []aiassist.GeneratedEvent{
			{ID: id("remind_log"), Schedule: schedule, Service: aiassist.EventServiceLogActivity, Summary: "Reminder: " + title + date.Name + " has passed"},
			{ID: id("remind"), Schedule: schedule, Service: aiassist.EventServiceSendNotification, RecipientField: person, PreferenceKey: "sla_breach", Summary: title + date.Name + " has passed"},
		}, nil
	}
	return nil, fmt.Errorf("%q is not one of the examples (%s)", op.Item, strings.Join(RuleExamples, ", "))
}
