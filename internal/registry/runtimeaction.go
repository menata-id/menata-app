package registry

import (
	"sort"

	"menata.app/internal/domain"
)

// RuntimeAction is one operation the runtime performs on its own state (its groups, members, installation) that is not a
// write of a Machine's record: create a group, remove one. A page of the runtime's own names it with
// `binding: {write: action, action: <id>}` on a Form or a Button, and the runtime's route performs it.
//
// It is a dispatch seam like `Services`: the closed set, what each action asks and who may do it live here; the executor
// that touches the database lives in `internal/web`, and `TestRuntimeActionsAndRunnersAgree` is the only thing binding
// the two. A page never says how an action is done, only which one, so what the action may do is bounded by this list
// and not by what an author writes.
type RuntimeAction struct {
	ID string
	// Inputs are what a Form for this action asks, in order. A Button action asks nothing.
	Inputs []ActionInput
	// Source, when set, makes the action about one record of that runtime source (registry.RuntimeSources): it is valid only
	// on a Button inside a Collection of that source's Machine, and acts on that record. Empty means the action is not about
	// a record (create one).
	Source string
	// Admin says only a Workspace admin may perform it. Every action is, today; the field is here so a member-level
	// action is a statement and not an absence.
	Admin bool
	// Member says any member of the Workspace may ask for it, and its runner decides whether this one may: the people of a
	// record are its manager's to change.
	Member bool
	Doc    string
}

// ActionInput is one thing a Form action asks of the person.
type ActionInput struct {
	Name     string
	Label    string
	Required bool
	// Kind says what the input is when it is more than a line of text. "members" is the Workspace's members as a set of
	// ticked choices, starting as the record's own (a Group's members); "app_roles" expands to one select per Application
	// that declares roles, each starting as the record's role there. Both are decided per request by the runtime, so the page
	// writes neither an option nor a name.
	Kind string
	// Field, with Kind ActionInputRecordText, is the field of the record whose text the input starts as (a file's content).
	Field string
	// Machine, Types, Multi, Extra and None describe a Kind ActionInputMachineFields / ActionInputChoice input: Machine is the field of the record holding the id
	// of the Machine whose Fields are offered; Types limits them to those field types (empty: any); Multi makes it a set of ticks; Extra are choices that come first
	// ("value<TAB>label", the whole list for ActionInputChoice); None, when set, is the words of an empty choice.
	Machine string
	Types   []string
	Multi   bool
	Extra   []string
	None    string
	// Count, with Kind ActionInputRecordPosition, is the field of the record holding how many places there are to choose from.
	Count string
}

// The two dynamic input kinds an action may ask.
const (
	ActionInputMembers  = "members"
	ActionInputAppRoles = "app_roles"
	// ActionInputWorkspaceRole is a select of the Workspace's two roles, starting as the member's own.
	ActionInputWorkspaceRole = "workspace_role"
	// ActionInputMemberAppRole is one select of the roles of the Application a member-in-an-Application record belongs to,
	// starting as the role that member holds there directly. The record id says both (`<hub id>:<user record id>`).
	ActionInputMemberAppRole = "member_app_role"
	// ActionInputWorkspaceTimezone and ActionInputApplicationTimezone are a select of hours from UTC, starting as what is
	// declared now; left empty the key is removed.
	ActionInputWorkspaceTimezone   = "workspace_timezone"
	ActionInputApplicationTimezone = "application_timezone"
	// ActionInputTemplateRoles is one select of the roles a library template declares, starting as its first, so the admin who
	// installs an Application holds a role in it at once (without one they would be locked out of what they just installed).
	// A template that declares none asks nothing.
	ActionInputTemplateRoles = "template_roles"
	// ActionInputRecordText is a code box that starts as the text one field of the record holds (a file's content), so a Form can
	// edit what a source provides without the page naming the field's value.
	ActionInputRecordText = "record_text"
	// ActionInputRecordLine is a line of text that starts as what one field of the record holds (a Field's name); ActionInputRecordFlag is a
	// tick that starts as that field's "true". Both read `Field` of the record, so a Form edits what a source provides without the page naming a value.
	ActionInputRecordLine = "record_line"
	ActionInputRecordFlag = "record_flag"
	// ActionInputRecordLines is a box of lines, one thing per line, that starts as the lines one field of the record holds (a Field's options).
	ActionInputRecordLines = "record_lines"
	// ActionInputFieldType is a select of the types of Field a person can add by choosing one (domain.AddableFieldTypes); ActionInputLines is an empty box of
	// lines and ActionInputFlag an unticked box, for a Form that makes something new rather than editing a record's own values.
	ActionInputFieldType = "field_type"
	ActionInputLines     = "lines"
	ActionInputFlag      = "flag"
	// ActionInputPartRoles is the roles the Application of a builder part declares as ticked choices, starting as the roles the part's `fld_roles` holds.
	ActionInputPartRoles = "part_roles"
	// ActionInputRecordPosition is a select of the places 1..N an item can take, starting as the record's own place (`Field`), N read from `fld_count`.
	// ActionInputAppMachine is a select of the Machines of the Application the record belongs to, named as they are.
	ActionInputRecordPosition = "record_position"
	ActionInputAppMachine     = "app_machine"
	// ActionInputMachineConditions is a select of "always" and one entry per option of each status Field of the record's Machine ("Kind is Contract"), the
	// value written "<field>=<option>"; it starts as the record's `Field`. It is how a Field says it is asked only while another holds a value.
	ActionInputMachineConditions = "machine_conditions"
	// ActionInputMenuParents is a select of "no parent" and the top-level items of the record's Application (not the record itself, and none at all when other
	// items hang under it), starting as the record's `Field`. ActionInputAppDatasets is a select of "no count" and the Datasets of the Application's Machines
	// that list records, starting as the record's `Field`.
	ActionInputMenuParents = "menu_parents"
	// ActionInputMachineFields is a select (or a set of ticks) over the Fields of a Machine named by the record; ActionInputChoice is a select over a fixed list. Both start
	// as the record's `Field`.
	ActionInputMachineFields = "machine_fields"
	// ActionInputRecentRecords is a select of the newest records (up to twenty) of the Machine the record names (`Machine`), each by its title.
	ActionInputRecentRecords = "recent_records"
	ActionInputChoice        = "choice"
	// ActionInputWorkflowStatuses is a select of "the new status named above" and the statuses of the lifecycle of the Machine the record names (`Machine`).
	ActionInputWorkflowStatuses = "workflow_statuses"
	ActionInputAppDatasets      = "app_datasets"
	// ActionInputAppScreens is a select of "not on another screen" and the screens of the record's Application that draw a page (not the record's own screen), starting as the
	// record's `Field`: the screen's menu item id is what it holds.
	ActionInputAppScreens = "app_screens"
	// ActionInputPartProperties expands to one control per property the record's component may carry (internal/pageprops): a choice where the capability closes the
	// vocabulary, a choice of true and false for a switch, words for the rest, each starting as the component declares it. `Machine` is the record's field holding
	// "<kind>/<type>" of the component and `Field` the one holding its values, a line "name=value" for a property it sets and "name~" for one it reads from data.
	ActionInputPartProperties = "part_properties"
	// ActionInputPartAdditions is one select of what may be added inside the record's component (pageprops.Addable), each option "<kind>/<type>" with its name; `Machine` is
	// the record's field holding the component's "<kind>/<type>". A component that holds nothing offers one option that says so.
	ActionInputPartAdditions = "part_additions"
)

// RuntimeActions is the closed set a binding's `action:` may name.
var RuntimeActions = map[string]RuntimeAction{
	"create_group": {ID: "create_group", Inputs: []ActionInput{{Name: "name", Label: "Group name", Required: true}}, Admin: true, Doc: "adds a Group to the Workspace"},
	"delete_group": {ID: "delete_group", Source: "groups", Admin: true, Doc: "removes a Group and what it granted"},
	"invite_member": {ID: "invite_member", Admin: true, Inputs: []ActionInput{{Name: "email", Label: "Email", Required: true}, {Name: "roles", Label: "Application roles", Kind: ActionInputAppRoles}},
		Doc: "records an invitation with the roles it will become and emails its link; the invitee states their own name when they accept"},
	"revoke_invite": {ID: "revoke_invite", Source: "invites", Admin: true, Doc: "withdraws an invitation nobody has accepted; its emailed link stops working"},
	"set_workspace_timezone": {ID: "set_workspace_timezone", Admin: true, Inputs: []ActionInput{{Name: "timezone", Label: "Hours from UTC", Kind: ActionInputWorkspaceTimezone}},
		Doc: "writes the Workspace's `timezone:` (removed when left empty) and reloads it; saved first and load-verified"},
	"set_application_timezone": {ID: "set_application_timezone", Source: "workspace_applications", Admin: true, Inputs: []ActionInput{{Name: "timezone", Label: "Hours from UTC", Kind: ActionInputApplicationTimezone}},
		Doc: "writes one Application's `timezone:`, which wins over the Workspace's (removed when left empty), and reloads"},
	"set_member_access": {ID: "set_member_access", Source: "members", Admin: true, Inputs: []ActionInput{
		{Name: "workspace_role", Label: "Workspace role", Required: true, Kind: ActionInputWorkspaceRole}, {Name: "roles", Label: "Application access", Kind: ActionInputAppRoles}},
		Doc: "sets a member's Workspace role and their direct role in each Application, from that Application's own declared roles"},
	"deactivate_member":      {ID: "deactivate_member", Source: "members", Admin: true, Doc: "gates a member out of this Workspace; refused while an approval would be left undecidable"},
	"reactivate_member":      {ID: "reactivate_member", Source: "members", Admin: true, Doc: "lets a deactivated member open this Workspace again"},
	"deactivate_application": {ID: "deactivate_application", Source: "workspace_applications", Admin: true, Doc: "switches an Application off in this Workspace (`inactive: true` in its file): it leaves the menu and Home and every route it owns answers 404, while its Machines and records stay; saved first, load-verified, and reversible by reactivate_application"},
	"reactivate_application": {ID: "reactivate_application", Source: "workspace_applications", Admin: true, Doc: "switches an Application back on: removes `inactive: true` from its file, and it reappears in the menu and Home with its data as it was"},
	"undo_publish":           {ID: "undo_publish", Source: "workspace_applications", Admin: true, Doc: "takes back an Application the assistant published within the last ten minutes: its files, its Machines' files and its roles go, saved first, and the proposal is open for review again; refused once anyone has added a record to it (switch it off instead)"},
	"reload_workspace":       {ID: "reload_workspace", Admin: true, Doc: "re-reads this Workspace's files from disk; a file that does not load changes nothing live"},
	"restore_snapshot":       {ID: "restore_snapshot", Source: "snapshots", Admin: true, Doc: "puts the Workspace's installation back to a saved one and reloads it; saved first itself, so pressing it by mistake is undone"},
	"archive_workspace":      {ID: "archive_workspace", Admin: true, Doc: "makes the Workspace read-only and hides it from its members until an admin restores it"},
	"set_member_app_role": {ID: "set_member_app_role", Source: "application_members", Admin: true, Inputs: []ActionInput{{Name: "role", Label: "Role", Kind: ActionInputMemberAppRole}},
		Doc: "sets one member's direct role in one Application and nothing else: not their Workspace role, not their roles elsewhere"},
	"install_application": {ID: "install_application", Source: "templates", Admin: true, Inputs: []ActionInput{{Name: "role", Label: "Your role here", Kind: ActionInputTemplateRoles}},
		Doc: "installs a library template into this Workspace as that Workspace's own copy, reloads it, and grants the installer the role they chose"},
	"review_file": {ID: "review_file", Source: "workspace_files", Admin: true, Inputs: []ActionInput{{Name: "yaml", Label: "New content", Required: true, Kind: ActionInputRecordText, Field: "fld_yaml"}},
		Doc: "keeps the pasted content as the viewer's own draft of that file and shows what the loader says about it; writes nothing to the Workspace"},
	"apply_file":         {ID: "apply_file", Source: "file_reviews", Admin: true, Doc: "replaces the file with the viewer's draft of it (validated on a staged copy, snapshotted first, load-verified), then reloads the Workspace"},
	"discard_file_draft": {ID: "discard_file_draft", Source: "workspace_files", Admin: true, Doc: "drops the viewer's draft of a file"},
	"set_group_members": {ID: "set_group_members", Source: "groups", Admin: true, Inputs: []ActionInput{{Name: "member", Label: "Tick who belongs to this group", Kind: ActionInputMembers}},
		Doc: "replaces a Group's membership with exactly the members ticked"},
	"remove_team_member": {ID: "remove_team_member", Source: "record_team_members", Member: true,
		Doc: "takes one person out of a record's team; only the record's manager or an admin may"},
	"invite_team_member": {ID: "invite_team_member", Source: "record_team_invite", Member: true, Inputs: []ActionInput{{Name: "email", Label: "Email", Required: true}},
		Doc: "invites an address to a record's team; it joins only when its owner confirms; only the record's manager or an admin may"},
	"resend_team_invite": {ID: "resend_team_invite", Source: "record_team_members", Member: true,
		Doc: "sends a waiting invitation to a record's team again"},
	"cancel_team_invite": {ID: "cancel_team_invite", Source: "record_team_members", Member: true,
		Doc: "withdraws a waiting invitation to a record's team"},
	"edit_field": {ID: "edit_field", Source: "builder_nodes", Admin: true, Inputs: []ActionInput{
		{Name: "name", Label: "Name", Required: true, Kind: ActionInputRecordLine, Field: "fld_name"},
		{Name: "required", Label: "Must be filled in", Kind: ActionInputRecordFlag, Field: "fld_required"},
		{Name: "show_when", Label: "Ask for it", Kind: ActionInputMachineConditions, Field: "fld_show_when"},
		{Name: "editable_by", Label: "Who may change it (none ticked: anyone who may edit the record)", Kind: ActionInputPartRoles, Field: "fld_editable_by"},
		{Name: "options", Label: "Choices, one per line; after a bar the colour a status choice is drawn in (start, active, attention, done, stopped)", Kind: ActionInputRecordLines, Field: "fld_options"}},
		Doc: "changes the name of a Field, whether it is required and, for a Field that offers choices, which choices (added and removed as the same operations a conversation uses), as the same builder operations the assistant's changes use (reviewed against the installation's version, snapshotted, load-verified); about a part of the builder tree that is a Field"},
	"add_field": {ID: "add_field", Source: "builder_nodes", Admin: true, Inputs: []ActionInput{
		{Name: "name", Label: "Name", Required: true},
		{Name: "type", Label: "Type", Required: true, Kind: ActionInputFieldType},
		{Name: "options", Label: "Choices, one per line (for a status); after a bar its colour: start, active, attention, done or stopped", Kind: ActionInputLines},
		{Name: "required", Label: "Must be filled in", Kind: ActionInputFlag}},
		Doc: "adds a Field to the Machine the builder part names, as the add_field operation a conversation uses (its id is made from the name, the form, the lists and the boards offer it at once); about a part of the builder tree that is a Machine"},
	"set_permission_roles": {ID: "set_permission_roles", Source: "builder_nodes", Admin: true, Inputs: []ActionInput{
		{Name: "roles", Label: "Who may do this", Required: true, Kind: ActionInputPartRoles, Field: "fld_roles"}},
		Doc: "sets which of the Application's roles may do what one Permission of a Machine governs, as the set_permission_roles operation a conversation uses; at least one role stays, since a Permission with none would open the action to everyone; about a part of the builder tree that is a Permission"},
	"ask_assistant_about": {ID: "ask_assistant_about", Source: "builder_nodes", Admin: true, Inputs: []ActionInput{{Name: "wish", Label: "What should change?", Required: true}},
		Doc: "opens the assistant's conversation with what the person wants written about one part of the builder tree, naming the part (its kind, its place and its path -- structure only, never a record's contents); writes nothing, the assistant proposes and the person reviews before anything is applied"},
	"publish_draft": {ID: "publish_draft", Source: "builder_drafts", Admin: true, Doc: "writes the changes the viewer staged in the Application Builder for one Application together, through the builder's one write path (snapshot first, load-verified, the Workspace reloaded), and drops the draft; if the plan refuses them now, nothing is written and the draft stays"},
	"discard_draft": {ID: "discard_draft", Source: "builder_drafts", Admin: true, Doc: "drops the changes the viewer staged in the Application Builder for one Application; nothing was written"},
	"edit_menu_item": {ID: "edit_menu_item", Source: "builder_nodes", Admin: true, Inputs: []ActionInput{
		{Name: "label", Label: "Name in the menu", Required: true, Kind: ActionInputRecordLine, Field: "fld_name"},
		{Name: "position", Label: "Place in the menu", Kind: ActionInputRecordPosition, Field: "fld_position", Count: "fld_count"},
		{Name: "parent", Label: "Under", Kind: ActionInputMenuParents, Field: "fld_parent"},
		{Name: "group", Label: "Group in the menu (the submenu it is drawn in; empty: none)", Kind: ActionInputRecordLine, Field: "fld_group"},
		{Name: "visible_to", Label: "Offered to (none ticked: everyone who may open the application; once set it cannot be emptied again)", Kind: ActionInputPartRoles, Field: "fld_visible_to"},
		{Name: "badge", Label: "Shows a count of", Kind: ActionInputAppDatasets, Field: "fld_badge"},
		{Name: "remove", Label: "Take it out of the menu (the screen's records stay; only an item that opens a Machine can be taken out)", Kind: ActionInputFlag}},
		Doc: "renames a menu item, moves it to another place, puts it under a parent or in a group, or takes it out, as the rename_menu_item, move_menu_item, remove_menu_item and set_menu_parent operations a conversation uses and the set_menu_group operation only the builder has; about a part of the builder tree that is a screen the menu lists"},
	"edit_page_node": {ID: "edit_page_node", Source: "builder_nodes", Admin: true, Inputs: []ActionInput{
		{Name: "properties", Label: "Properties", Kind: ActionInputPartProperties, Machine: "fld_node", Field: "fld_values"}},
		Doc: "sets the properties of one component of a screen's page: block -- a choice where the capability closes the vocabulary, words where it does not -- as the edit_page_node operations of the builder's draft; written on Publish in the Workspace's own file, where the component is, and nothing else in the file changes; about a part of the builder tree that is a component of a declared page"},
	"move_page_node": {ID: "move_page_node", Source: "builder_nodes", Admin: true, Inputs: []ActionInput{
		{Name: "direction", Label: "Move", Required: true, Kind: ActionInputChoice, Field: "fld_nobody", Extra: []string{"up\tUp one place", "down\tDown one place"}}},
		Doc: "moves one component of a screen's page: block one place up or down among its siblings, as a move_page_node operation of the builder's draft; written on Publish in the Workspace's own file, the component's lines moving with its comment; about a part of the builder tree that is a component of a declared page"},
	"add_page_node": {ID: "add_page_node", Source: "builder_nodes", Admin: true, Inputs: []ActionInput{
		{Name: "add", Label: "Add inside this component", Required: true, Kind: ActionInputPartAdditions, Machine: "fld_node"}},
		Doc: "adds one component at the end of a layout of a screen's page: block, chosen from what the runtime's vocabulary says a layout may hold and can load on its own, as an add_page_node operation of the builder's draft; written on Publish in the Workspace's own file; about a part of the builder tree that is a layout of a declared page"},
	"remove_page_node": {ID: "remove_page_node", Source: "builder_nodes", Admin: true, Inputs: []ActionInput{
		{Name: "confirm", Label: "Yes, take this component out of the page", Required: true, Kind: ActionInputFlag}},
		Doc: "takes one component out of a screen's page: block, with every line it is written in, as a remove_page_node operation of the builder's draft; written on Publish; a place never loses its last component; about a part of the builder tree that is a component of a declared page"},
	"add_menu_item": {ID: "add_menu_item", Source: "builder_nodes", Admin: true, Inputs: []ActionInput{
		{Name: "label", Label: "Name in the menu", Required: true},
		{Name: "machine", Label: "Opens the records of", Required: true, Kind: ActionInputAppMachine}},
		Doc: "adds a menu item opening a Machine of the Application, as the add_menu_item operation a conversation uses; about the menu part of the builder tree"},
	"move_menu_item": {ID: "move_menu_item", Source: "builder_nodes", Admin: true, Inputs: []ActionInput{
		{Name: "onto", Label: "What it is dropped on (item:<id> or group:<name>)"},
		{Name: "place", Label: "Before, after or into that item"}},
		Doc: "a menu item dropped in the menu's arrangement: before, after or into another item, or at the end of a group; stages the same place, parent and group changes the item's own form does, written on Publish"},
	"add_page": {ID: "add_page", Source: "builder_nodes", Admin: true, Inputs: []ActionInput{
		{Name: "label", Label: "Name (shown in the menu)", Required: true},
		{Name: "title", Label: "Heading, when it is not the name"},
		{Name: "description", Label: "One sentence under the heading"},
		{Name: "icon", Label: "Icon", Kind: ActionInputChoice, Field: "fld_parent", Extra: pageIcons()},
		{Name: "roles", Label: "Who is offered it (none ticked: everyone)", Kind: ActionInputPartRoles, Field: "fld_roles"},
		{Name: "out_of_menu", Label: "Leave it out of the menu", Kind: ActionInputFlag}},
		Doc: "adds a screen to the Application: a navigation item with the keys the loader reads for one (name, heading, description, icon, who is offered it, in the menu or not) and a page holding one placeholder paragraph, as an add_page operation of the builder's draft; written on Publish after the Application's last menu item; about the Views section of the builder tree"},
	"edit_list": {ID: "edit_list", Source: "builder_nodes", Admin: true, Inputs: []ActionInput{
		{Name: "columns", Label: "Columns, one field name per line, in order", Required: true, Kind: ActionInputRecordLines, Field: "fld_columns"},
		{Name: "sort", Label: "Ordered by", Kind: ActionInputMachineFields, Field: "fld_sort", Machine: "fld_list_machine", Extra: []string{"created_at\tWhen it was added", "updated_at\tWhen it last changed"}},
		{Name: "direction", Label: "Order", Kind: ActionInputChoice, Field: "fld_direction", Extra: []string{"desc\tNewest or largest first", "asc\tOldest or smallest first"}},
		{Name: "filter", Label: "Chips that filter and count by", Kind: ActionInputMachineFields, Field: "fld_filter", Machine: "fld_list_machine", Types: []string{"status"}, None: "No chips"},
		{Name: "search", Label: "Search looks in", Kind: ActionInputMachineFields, Field: "fld_search", Machine: "fld_list_machine", Types: []string{"text", "long_text"}, Multi: true},
		{Name: "density", Label: "Rows", Kind: ActionInputChoice, Field: "fld_density", Extra: []string{"regular\tRegular", "compact\tClose together", "roomy\tRoomy"}},
		{Name: "group_by", Label: "Fold into groups by", Kind: ActionInputMachineFields, Field: "fld_group_by", Machine: "fld_list_machine", None: "No groups"},
		{Name: "row_tone", Label: "Colour a row by", Kind: ActionInputChoice, Field: "fld_row_tone", Extra: []string{"\tNo colour", "date:tone\tIts date (late is red)", "status:tone\tIts status"}}},
		Doc: "changes what a list the assistant wrote shows -- its columns and their order, how it is ordered, the status its chips count by and the text fields its search looks in -- as the set_list_* operations a conversation uses (the page and its Datasets are written again from the list); about a part of the builder tree that is such a list"},
	"edit_list_text": {ID: "edit_list_text", Source: "builder_nodes", Admin: true, Inputs: []ActionInput{
		{Name: "only_field", Label: "Only the ones whose", Kind: ActionInputMachineFields, Field: "fld_nobody", Machine: "fld_list_machine", None: "No change to the condition"},
		{Name: "only_op", Label: "Is", Kind: ActionInputChoice, Field: "fld_nobody", Extra: []string{"equals\tis", "not_equals\tis not", "contains\tcontains (text)", "is_empty\tis empty (no value)", "lt\tis before / less than", "lte\tis on or before / at most", "gt\tis after / more than", "gte\tis on or after / at least", "none\tNo condition of my own (take mine away)"}},
		{Name: "only_value", Label: "This value (me for a person; today, today + 3 or a date for a date; done or an option for a status; a number)"},
		{Name: "limit", Label: "How many rows it reads (empty: as it is)"},
		{Name: "sort", Label: "Ordered by", Kind: ActionInputMachineFields, Field: "fld_nobody", Machine: "fld_list_machine", Extra: []string{"created_at\tWhen it was added", "updated_at\tWhen it last changed"}, None: "Keep the order"},
		{Name: "direction", Label: "Order", Kind: ActionInputChoice, Field: "fld_nobody", Extra: []string{"asc\tOldest or smallest first", "desc\tNewest or largest first"}},
		{Name: "columns", Label: "Columns, one header a line, in order (a line taken away takes its column away)", Kind: ActionInputRecordLines, Field: "fld_columns"},
		{Name: "see_all", Label: "Link under the list that opens the whole list: its words (empty takes it away)", Kind: ActionInputRecordLine, Field: "fld_see_all"},
		{Name: "place_screen", Label: "Also show it on another screen of this application (a small table of its newest records)", Kind: ActionInputAppScreens, Field: "fld_place_screen"},
		{Name: "place_rows", Label: "How many of the newest records there (empty: 5)", Kind: ActionInputRecordLine, Field: "fld_place_rows"},
		{Name: "place_words", Label: "Link under it to the whole list: its words (empty: See all)", Kind: ActionInputRecordLine, Field: "fld_place_words"},
		{Name: "place_remove", Label: "Take it off that screen again", Kind: ActionInputRecordFlag, Field: "fld_place_remove"},
		{Name: "figure_screen", Label: "Also show a number from it on another screen of this application", Kind: ActionInputAppScreens, Field: "fld_figure_screen"},
		{Name: "figure_label", Label: "What the number is called there (empty: the list's name)", Kind: ActionInputRecordLine, Field: "fld_figure_label"},
		{Name: "figure_sum", Label: "The number is", Kind: ActionInputMachineFields, Field: "fld_figure_sum", Machine: "fld_list_machine", Types: []string{"number", "money"}, None: "How many records there are"},
		{Name: "figure_remove", Label: "Take the number off that screen again", Kind: ActionInputRecordFlag, Field: "fld_figure_remove"},
		{Name: "filter_by", Label: "Filter chips above the list, by", Kind: ActionInputMachineFields, Field: "fld_filter_by", Machine: "fld_list_machine", Types: []string{"status"}, None: "No filter chips"},
		{Name: "search_in", Label: "Search box above the list, over these Fields, one name a line (empty: no search box)", Kind: ActionInputRecordLines, Field: "fld_search_in"},
		{Name: "row_actions", Label: "Buttons on each row, one name a line: an edge of the workflow by its name, or Delete (a line taken away takes its button away; who sees one is the workflow's own rule)", Kind: ActionInputRecordLines, Field: "fld_row_actions"}},
		Doc: "stages a change to a list's own condition, how many rows it reads, its order and which columns it draws in which order, as the text-edit operation (installer.EditList) the builder's draft keeps and Publish writes in place -- reviewed, refused as stale when the files it edits changed, snapshotted, load-verified, all or none; about a part of the builder tree that is a screen with a table the assistant's own list form cannot read"},
	"edit_workflow": {ID: "edit_workflow", Source: "builder_nodes", Admin: true, Inputs: []ActionInput{
		{Name: "status", Label: "A new status (leave empty for none)"},
		{Name: "meaning", Label: "What the new status means", Kind: ActionInputChoice, Field: "fld_meaning", Extra: []string{"active\tIn progress", "attention\tNeeds someone's attention", "start\tWhere a record begins", "done\tFinished", "stopped\tStopped without finishing"}},
		{Name: "step", Label: "A new move between statuses (leave empty for none)"},
		{Name: "from", Label: "From", Kind: ActionInputWorkflowStatuses, Machine: "fld_list_machine"},
		{Name: "to", Label: "To", Kind: ActionInputWorkflowStatuses, Machine: "fld_list_machine"},
		{Name: "roles", Label: "Who may take it (none ticked: anyone who may edit the record)", Kind: ActionInputPartRoles, Field: "fld_nobody"}},
		Doc: "adds a status to a Machine's lifecycle (with what it means) and/or a move between two statuses (with who may take it), as the add_option and add_transition operations a conversation uses; a move or a status already there cannot be changed or taken away, which is the policy of an update; about the Workflow part of the builder tree"},
	"edit_rule": {ID: "edit_rule", Source: "builder_nodes", Admin: true, Inputs: []ActionInput{
		{Name: "enabled", Label: "Switched on", Kind: ActionInputRecordFlag, Field: "fld_enabled"}},
		Doc: "switches a rule (an Event of a Machine) on or off without deleting it, as the set_rule_enabled operation a conversation uses; a switched-off rule does not run until it is switched on again; about a part of the builder tree that is a rule"},
	"try_rule": {ID: "try_rule", Source: "builder_nodes", Admin: true, Inputs: []ActionInput{
		{Name: "record", Label: "Try it on", Required: true, Kind: ActionInputRecentRecords, Machine: "fld_list_machine"}},
		Doc: "asks what a rule would do for one real record, in words, and does none of it -- no mail is sent and nothing is written; it opens the rule with the answer; about a part of the builder tree that is a rule"},
	"add_rule": {ID: "add_rule", Source: "builder_nodes", Admin: true, Inputs: []ActionInput{
		{Name: "example", Label: "Start from", Required: true, Kind: ActionInputChoice, Field: "fld_example", Extra: []string{"assigned\tTell the person a record is assigned to", "forward\tForward a record to a role when it reaches a status", "remind\tRemind the person when a date has passed", "close\tClose a record by itself when a date has passed"}},
		{Name: "watch", Label: "The person field (assigned), the status (forward) or the date (remind, close)", Required: true, Kind: ActionInputMachineFields, Field: "fld_example", Machine: "fld_list_machine"},
		{Name: "other", Label: "Remind and close: the status the record is in when it is finished", Kind: ActionInputMachineFields, Field: "fld_example", Machine: "fld_list_machine", Types: []string{"status"}, None: "Not needed"},
		{Name: "value", Label: "Forward: the status that triggers it. Remind and close: the last status (written as it is)"},
		{Name: "role", Label: "Forward: the role it goes to", Kind: ActionInputPartRoles, Field: "fld_nobody"}},
		Doc: "adds a rule made from an example the person can edit afterwards -- tell the person a record is assigned to, forward a record to a role when it reaches a status, remind the person when a date has passed, close a record by itself when a date has passed -- as the add_rule operation a conversation's own rule grammar expresses; about a Machine part of the builder tree"},
	"set_group_roles": {ID: "set_group_roles", Source: "groups", Admin: true, Inputs: []ActionInput{{Name: "roles", Label: "Application roles", Kind: ActionInputAppRoles}},
		Doc: "sets the role a Group grants in each Application, from that Application's own declared roles"},
}

// RuntimeActionIDs lists the set, sorted, for messages.
func RuntimeActionIDs() []string {
	ids := make([]string, 0, len(RuntimeActions))
	for id := range RuntimeActions {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// pageIcons are the icons a new screen may wear, "value<TAB>label" with an empty first choice, read from the set the runtime draws (domain.DeclarableIcons).
func pageIcons() []string {
	names := make([]string, 0, len(domain.DeclarableIcons))
	for n := range domain.DeclarableIcons {
		names = append(names, n)
	}
	sort.Strings(names)
	out := []string{domain.InputChoiceSep + "No icon"}
	for _, n := range names {
		out = append(out, n+domain.InputChoiceSep+n)
	}
	return out
}
