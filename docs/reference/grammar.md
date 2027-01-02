# The manifest and the complete grammar

Part of the [writing guide](../writing-guide.md).

## 12. The complete grammar surface

**A key that is not in these tables is refused at load.** A misspelled or retired one
(`view:` where `views:` is meant, `sla_filed:` for `sla_field:`) used to load without complaint and the
capability simply never appeared -- the one failure shape that looked exactly like success. Now it fails
with the key, the kind of document, and the line number. So these tables are the vocabulary, not a
summary of it: if you need a key that is not here, the runtime cannot read it, and adding it is Go work.

Sections 1–11 teach by example. This section is the index: **every key the parser accepts, and
every value a closed vocabulary allows.** Anything not listed here either fails validation at
startup or is silently ignored — there is no third outcome, and nothing is inferred from a key the
parser doesn't know.

Three properties are worth stating once, because they hold everywhere below: ids are regex-gated
by prefix; closed vocabularies are extended by Go code and a recompile, never by writing a new
value in YAML; and every cross-reference (`fld_*` naming a field, `mch_*` naming a Machine) is
resolved and checked at load time, not at first use.

### 12.1 `metadata/workspaces/<slug>.yaml` — one installation manifest per Workspace, and one file per Application

**`metadata/workspaces/<slug>.yaml` — a Workspace's installation manifest**

there is one per Workspace, named by slug, discovered by scanning the directory:
dropping a file in *installs* its Applications into that Workspace. `applications: []` is valid.
Creating a Workspace through the UI writes this file for you, with the three shared Machines and
`applications: []`; a Workspace missing one is given it on its first install or publish.

| Key | Value | Notes |
|---|---|---|
| `workspace` | slug string | Which Workspace this manifest installs into. A slug, not an id: the `ws_...` id is generated when the Workspace is created through the UI. The nested `workspace:` block this key replaced (carrying `id`/`name`/`machines`/`navigation`) stopped loading |
| `machines[]` | file paths | Load order; each file is one Machine, and this Workspace's own. A path under `<slug>/` is its own copy; a path outside is one of the three runtime-level Machines every Workspace shares |
| `navigation[]` | list of items | Destinations belonging to no single Application (Home, All Machines, Members, Groups) |
| `applications[]` | file paths | One file per Application; declaration order is launcher/Workspace Home order |
| `suggested_applications[]` | list of `{label, prompt}` | `label:` and `prompt:`, for Workspace Home's "Add an application" chips; both required. Display text and a conversation-starter prompt for `/new-application?idea=`, not an identifier anything else references — a Workspace with none declared simply shows no chips |
| `number_format` | `international` \| `indonesian` | How **every** screen of this Workspace writes a figure: the mark between thousands and the mark before the decimals. `international` is `1,234.50` and is what a manifest that says nothing uses; `indonesian` is `1.234,50`. One choice for the whole Workspace, not per Application or per Field: a figure reads the same wherever it is met. Applies to money in tables, totals, metrics, a record's page, a printed PDF, the money control of a form, and the figures a document reader proposes. An unknown name is refused when the manifest loads. A plain `number` Field is not affected (it is written as stored). Not writable by the AI assistant yet |
| `timezone` | hours from UTC: `"+7"`, `"-3"`, `"+5:30"` | Which date "today" is (filters, dates a transition or a default writes, calendars, numbering by year, scheduled rules) and how times read. Between -12 and +14; a fixed offset, so daylight saving is not followed. An Application's own `timezone` wins. Absent is UTC. Set on Workspace settings. Not written by the AI assistant |

**One Application file** (`applications/<name>.yaml`)

| Key | Value | Notes |
|---|---|---|
| `id` / `name` | `app_*` / string | |
| `description` / `icon` / `color` | string / closed set / closed set | The Application's card face on Workspace Home. `icon` ∈ `domain.KnownIcons` (see below); `color` ∈ `blue`, `emerald`, `amber`, `slate` (`domain.KnownApplicationColors`) |
| `summary_machine` | `mch_*` | Whose record count the card reports; must be a Machine this Application claims |
| `companion_of` | `app_*` | Library only: this template is installed *together with* the named one, never on its own. The library lists the named Application once; installing it puts both into the Workspace as two Applications. Use it when this Application's Machines relate to the other's (Instalments & Payments to Production Contracts), so it cannot load alone. A companion's own roles are its own; the person installing holds the same role there when it declares it, otherwise `member`. The AI assistant has no slot |
| `inactive` | `true` | Switches the Application off in this Workspace: it leaves the menu, the launcher and Home, every route it owns answers 404 (an admin too), and its Machines, records and files stay as they are. Written by the Workspace admin's deactivate/reactivate actions, which remove the key again; a snapshot restores it. Absent means active. A generated update never sets it. |
| `timezone` | hours from UTC | Overrides the Workspace's `timezone` for this Application's screens and records. A Machine two Applications share takes the Workspace's |
| `show_nav` | bool | Still accepted; changes nothing on screen |
| `machines[]` | `mch_*` ids | Selected from the Workspace's set, never file paths. At most one Application may claim a given Machine |
| `roles[]` | strings | This Application's own role vocabulary; optional. Used by `permissions:` (§12.6), `visible_to:` and the Members list |
| `navigation[]` | list of items | This Application's own menu |
| `view_groups[]` | list | Optional. Screens that are **arrangements of one Machine's records** and share one header -- see **View groups** below |
| `workflow` | `{engine, roles{}}` | Optional — which runtime workflow engine this Application runs on, and which of its own Machines plays each role in it. See below |

**Installing one of these instead of writing it**: `metadata/applications/*.yaml` is a
template library, and `/install-application` (workspace admins only) copies one into a Workspace. A
Machine id or Application id the Workspace already uses is **renamed** on the way in
(`mch_document` → `mch_document_approval`); a navigation id, a route or a Dataset id that collides is
**refused**, because Go still names those. With no collision the copy is byte-identical to the
template, so `diff`ing your Workspace's file against the library shows exactly what you have changed
since. Each copy carries a header saying where it came from and what was renamed — the comments below
that header still name the template's original ids.

**`workflow:` — binding a runtime engine to your own Machines**

```yaml
workflow:
  engine: document_approval
  roles:
    document: mch_document
    step: mch_approval_step
```

`engine` is a closed set (`registry.KnownWorkflowEngines`) with one member today,
`document_approval`: the sequential/parallel multi-step approval engine in `internal/action`. Its
required roles are `document` (what is being approved) and `step` (one approval decision each). Both
are required — an engine cannot run against a partial cast — and each must name a Machine **this**
Application claims in its own `machines:` above. One Machine may hold only one role. Every one of
those is a load-time error.

What the binding buys you: the engine engages because you *declared* it, not because anything is
named a particular way. before that `internal/action` matched the literals
`app_document_approval` + `mch_document` / `mch_approval_step`, so an approval Application had to
carry those exact three ids or the engine silently never woke — the screens rendered and nothing
approved. With the binding, `app_persetujuan` over `mch_surat`/`mch_langkah` works identically
(`internal/conformance.TestWorkflowEngineEngagesUnderAnyApplicationAndMachineNames` is that exact
case).

The cast can be wider than the two required roles. `signature` (a person's own reusable signature
image), `flow_template` and `flow_template_step` (a saved default approval flow per document type) are
**optional**: cast them and the feature exists, leave them out and the engine runs without it — an
approver draws a one-time signature per decision, and no default flow is offered. `flow_template` and
`flow_template_step` are optional *together*; casting one without the other fails at load, since a
template with no steps stores nothing.

What the binding does **not** buy you: an Action now declares what it *writes*
(`actions:`, §12.6c below), so a bound Machine may name those Fields anything — but the engine still
*reads* several by id (`fld_decision` when it decides which steps are approved for the signed PDF,
`fld_sequence`, `fld_assignee`). So a Machine you bind should still carry that vocabulary for the
reading half to work. This is why the AI assistant is deliberately not told about `workflow:` yet: it
could produce an Application that binds correctly, writes correctly, and still shows nothing on the
screens that read those Fields.

One consequence worth knowing if you install two approval Applications in one Workspace: the submit
wizard's own routes (`/documents/new`, `POST /documents`) are named by no navigation item, so nothing
tells them which Application they belong to, and they answer 404 rather than guessing. Every screen
*inside* an Application resolves its own Machines correctly, and so does the Workspace-level chrome
(Home's pending count and the navigation badge sum across every approval Application installed).

There is no `application:` singular block and no `hidden_nav_groups:` any more — the first became
`applications:`, the second became per-Application `show_nav:`.

Navigation item keys:

| Key | Value | Notes |
|---|---|---|
| `id` | `nav_*` | Referenced from `.templ` via `routeByID("nav_xxx")` — that's how a page links to a sibling screen without retyping the route |
| `label` | string | What a **menu** says: the header strip and the mobile bottom bar. Short enough for a four-column bar |
| `title` | string | What the **screen** says about itself — its own `<h1>`. Optional; falls back to `label`. Render with `titleByID("nav_xxx")`, never retyped |
| `description` | string | The sentence under that heading. Optional; no subtitle renders when absent. Render with `descriptionByID("nav_xxx")` |
| `route` | path | Must have a real handler in `internal/web/router.go` (gated by `TestNavigationRoutesAreRegistered`) |
| `group` | string | Presentational label. First group declared stays inline; later ones collapse into a dropdown |
| `priority` | int | Orders the menu. The first four (`rendering.appMenuTabLimit`) are tabs on desktop; the rest collapse behind a "More" dropdown (hardcoded count -- no per-item overflow declaration exists yet, 007 §12.2). An Application with four or fewer items never shows it |
| `badge` | closed set, or a Dataset id | `approval_inbox_pending`, or `ds_x`: a Dataset of the Application's Machines that lists records (`select: records`); the menu shows how many it selects for the viewer now (`$current_user`, `$today` as on a page), nothing while there are none, and the count is asked of `/api/nav-badge/<nav id>`, which answers 404 for an Application or item the viewer is not offered. A Dataset that names no Machine of the Application, or that needs a `$parameters.x` no menu can supply, is a load error; the count ignores the Dataset's `limit` |
| `home_card` | bool | Marks the Workspace Home card's destination (`Application.HomeRoute`) |
| `icon` | closed set | Drawn on the mobile bottom bar. Same vocabulary as an Application's own `icon` — see below |
| `page` | node tree | Optional: declares the screen's **body**, so no Go renders it. The `route` must then be `/pages/<this id>`. See **`page:` — declaring a screen's body** below |
| `back_to` | navigation item id | Optional, on a `record_of` page only: the screen of the same Application a person lands on when they delete the record from its own page (a `write: delete` Button). Without it they land on the Machine's own list. A delete from any other screen stays on it |
| `record_of` | Machine id | Optional. Makes the page **one record's page**: it opens at `/pages/<id>/<record id>`, reads the record as `$parameters.id`, draws its own heading, is no menu entry, and every link to a record of that Machine (a Table's `href: record`) opens it. See **One record's page** below |
| `visible_to` | `[role]` | Optional. Roles of the Application that are offered the item and may open its address (and, for a list, its record pages); anyone else finds it missing from the menu and bottom bar and gets 403 at the **screen**: the item's address (with its `?tab=`), its record pages, and -- for an item whose route opens a Machine -- that Machine's own pages (a GET of `/machines/<id>/...`). It judges **screens, not data**: writes and the JSON twins are the Machine's Permissions' to judge, so a form on a page you may open still posts. `visible_to` hides **entries**: an address several items name is refused only to someone offered none of them (so add a second open entry for a screen and its restriction is void); a child (`parent:`) is offered only where its parent is. The menu and the route read this one declaration. A Workspace admin is not held back. A role the Application does not declare is a load error. Empty is everyone who may open the Application |
| `parent` | `nav_*` | Optional. Hangs the item under another item of the same Application, **one level only**: the menu draws it in its parent's own list (a chevron beside the parent opens it) and not in the row of tabs; on a phone a child is a row of the More sheet reading "Parent › Child"; the page a child opens marks its parent as where you are. The parent must be a top-level item (so no cycle, no third level) and not a settings hub or its member; the loader says which rule an item breaks |
| `width` | `full` | Optional, default the shell's centred 1180px column. `full` draws the screen the whole width of the window, the top bar with it; the Application Builder's own screen is the first to ask, so its tree, preview and inspector have room. A runtime page takes it beside `open_to:` |
| `in_menu` | bool | Optional, default `true`. `false` keeps the item out of the Application's menu while its route stays valid and `to:` still resolves it: a screen another screen opens, such as the "New contract" form behind a list's action |
| `view_group` | `view_groups[].id` | Optional. Makes the screen one arrangement of that group: it draws the group's header (title, summary, the Board / Table / Calendar switch, the scope control) **instead of its own heading**, and keeps the group's scope choice on its links to the group's other screens. Items of a group are listed in the switch in the order they are declared |
| `scope_of` | `view_groups[].id` of a group with a `scope:` | Optional, only on a `page:`. The screen is about one record of that scope without being an arrangement of it: it draws the record's name as its title with the Switch control, and neither counts nor the view switch. Every records Dataset it reads of a Machine that points at the scope Machine carries the scope comparison |
| `summary` | `counts` | Optional, only beside `view_group`. Words the group's header with its counts ("11 tasks · grouped by List · 2 complete") instead of the item's own `description`, for the arrangements that show every record |

**Icon names** (`domain.KnownIcons`, drawn by `internal/rendering/icons.templ`). A name, never a
glyph or a path: metadata says *which* icon, the runtime says how it is drawn, so the whole set is
restyled in one file and every icon on a screen keeps the same stroke weight. An unknown name fails
at load.

| Declarable | |
|---|---|
| `check` `board` `inbox` `file-text` `check-square` | |
| `dashboard` `calendar` `timer` `bar-chart` `list` | |
| `bolt` `settings` `user-check` | |

`home`, `grid`, `more`, `chevron-right` and `chevron-down`/`switch` are drawn too, but they are the
runtime's own chrome (`appShell`) and no manifest names them. Adding an icon means adding a `case` to
`icons.templ` *and* a name to `KnownIcons` — `TestKnownIconsAreAllDrawn` fails if only one of
the two happens.

This replaced `icon: "▣"`, a single literal character. A character could never
carry a consistent stroke weight across a set, because it belongs to whichever font happened to
have that codepoint — which is why the convention's own declaration comment had always called
it a placeholder.

**View groups (`view_groups:`, designs).** A Board, a Table and a Calendar of the same tasks are three
screens, not three Views of one page: the Board is the Machine's `board` View, the others are `page:` blocks. What they share is a
**header**, and that is declared once on the Application and named by each screen's `view_group:`:

```yaml
view_groups:
  - id: vg_tasks
    machine: mch_task
    figures: { dataset: ds_task_group_figures, total: msr_all, complete: msr_completed }   # an aggregate Dataset of the Machine
    summary:
      total: { one: "{n} task", other: "{n} tasks" }
      complete: "{n} complete"
      grouped: "grouped by {field}"          # said only on the screen that is the Machine's board
    scope:                                    # optional: which one of a larger thing these records are of
      machine: mch_project
      field: fld_project                      # the group Machine's relation to it
      dataset: ds_projects_with_tasks         # a records Dataset of the scope Machine: the menu's choices
      parameter: project                      # ?project=<record id>
      switch: Switch project
      all: All projects                        # required, not drawn: there is no "all" choice
      chosen: "one of {n} projects in this workspace"
      chosen_one: "the only project in this workspace"   # optional: said for a count of one; absent, `chosen` serves one too
      overall: "{n} projects in this workspace"   # required, not drawn either
      overall_one: "{n} project in this workspace"       # optional, likewise ("1 projects" was the review's finding)
      more: "Showing the first {n} projects"   # optional: said under a menu cut at the Dataset's `limit:`
      new: New project                         # optional: the form that makes one more, for a viewer who may create the scope Machine
navigation:
  - { id: nav_board, route: /machines/mch_task, view_group: vg_tasks, summary: counts, ... }
  - { id: nav_task_table, view_group: vg_tasks, summary: counts, in_menu: false, page: ... }
```

**`scope.new:`** puts a "New project" form under the choices in the menu: every Field the scope Machine can be given, posted to
its own create route, which answers a form sent from another screen with a refresh, so the new project is then one of the choices. It is drawn only for a
viewer who may create the Machine, and a Workspace with **no project yet** shows it alone (otherwise nothing on these screens could make the
first). The designs draw only "Switch project"; making one was asked for by the owner. The same shape for a settings page is a **Popover over a
`Form`** (`component: Popover` with `density: regular`, its child `component: Form` with `fields:` and `binding: {dataset, write: create}`): Board settings
has "New list" and "New label" beside their headings, as design draws "+ New list" and "+ New label".

The header reads the runtime's own numbers -- the figures come from the aggregate Dataset (the whole set, so a list's `limit:` never
understates them), the project count from the scope's Dataset -- and no screen writes a count or a name. **A screen of a scoped group is always about one record of the scope.** With none chosen it draws the heading and the
choices (with `scope.new:`'s form) and no record at all; records that name no record of the scope are on none of the group's screens.
The choice is remembered in this browser, per viewer and Workspace and shared by every group over the same scope Machine: a page asked
for without the parameter is sent to the address that names the last choice, and an address that names another wins. With one chosen the
title is that record's name. A group with no `scope:` shows every record. **The scope is carried by declaration, not by luck**: every Dataset a
`page:` of the group reads over the group's Machine -- a records Dataset's `where:`, and **each counted Measure's `where:` of an aggregate one** -- and
the two Measures the summary counts, must carry
`{field: fld_project, op: equals, value: $parameters.project, optional: true}` **at the top level (`all:`), never inside `any:`** (there it would widen the
result: "done anywhere OR in this project", and the count would disagree with the rows); the loader refuses a group where one does not, so choosing
a project cannot change one screen and leave another unfiltered. The scope's own Dataset is read by the header with **no viewer and no request
parameter**, so the loader also refuses one that is `viewer_scoped`, filters on `$current_user`, `$week` or a non-optional `$parameters.*` (it would be a 500
on every screen of the group, found by the first request). A scope list cut at its Dataset's `limit:` is said to be cut (`scope.more`), is still counted
whole, and a project past the cut is a real choice, not a stale one. The Board reads the same declaration. A parameter naming no record of the
scope counts as no choice. Links between the group's screens (the switch, and a
`to:` link on a page, week links included) keep the choice; any other link does not. A Workspace with no project yet shows only the form that makes one. **The AI assistant has no slot for `view_groups`** (it writes no `page:` either; `UnwritableByTheAssistant`'s

A screen that is not an arrangement of the records, but is still about one of them, says `scope_of:` instead of `view_group:` (the notes of a house, the reading matter offered while it is built). It has the title and the Switch control of the group and keeps the choice with it. A Dataset of a Machine that points at the scope Machine is narrowed as above (`{field: fld_house, op: equals, value: $parameters.house, optional: true}`), and a create Form puts new records in the project with `values: { fld_house: $parameters.house }`. A Dataset of a Machine that does not point there is shown whole, and such a screen stays readable to someone who has no project yet.

A project made from the menu of any of these screens opens that screen on it.
`page` entry says so).

`optional: true` on an **aggregate Measure's** `where:` is new with this (a count follows the same request parameter a list does); it is
valid over a non-reserved `$parameters.<name>` only.

### 12.1b `settings_hub` / `settings_hub_member` — an Application's Settings page

Mark one navigation item `settings_hub: true` and the runtime draws that Application's Settings page for it.
The route is `/settings/<the item's own id>`, which one generic handler serves the way `/pages/<id>` is served;
a route of that shape naming an item that is not a hub is a load-time-checked 404 (`TestNavigationRoutesAreRegistered`).

```yaml
- id: nav_tally_settings
  label: Settings
  title: Tally settings              # the page heading
  description: Applies to Tally only.
  route: /settings/nav_tally_settings
  icon: settings
  settings_hub: true
- id: nav_tally_units               # one row under "Configuration"
  label: Units
  description: What a count is measured in.
  route: /machines/mch_unit        # any real destination of this Application
  settings_hub_member: true
```

What the page draws is derived, never written into a template:

| section | present when | reads |
|---|---|---|
| Access (Members & roles for a Workspace admin, Permissions) | the Application declares `roles:` | `roles:`, the viewer's Workspace role; Members & roles links to `<hub route>/members` |
| Configuration | at least one `settings_hub_member` item | each item's `label`, `description`, `route`, in declaration order |
| About | always | the Application's name, description, machine and role counts |

**Members & roles** is the hub's own sub-address, `/settings/<hub id>/members`, not a navigation item: it lists
every Workspace member with this Application's role in a select (`roles:` is the vocabulary) and saves one row
at a time to `POST /settings/<hub id>/members/<user record id>`. It reads and writes the same `app_roles` row the
Workspace's Edit member screen does, so a role set in either place is the role shown in the other. A Workspace
admin only (403 otherwise); 404 for a hub whose Application declares no `roles:`. A member whose role comes
through a Group is annotated, and the select shows only the *direct* role. Nothing to write in YAML.

A member is a row; it needs no code. There is no Permissions item to declare: its page is the runtime's own
role matrix and is reached as `?section=permissions` on the hub. An Application with no `roles:` has no Access
section and no matrix. The page does not say when an Application was installed or from which template -- nothing
stores either. `TestSettingsHubNamesNoApplication` keeps the files that draw it free of any one Application's words.

### 12.2 A Machine file

| Key | Value | Notes |
|---|---|---|
| `id` | `mch_*` | Required, regex-gated |
| `name` | string | Required |
| `fields[]` | list | See 12.3 |
| `constraints[]` | list | See 12.4 |
| `blocks_member_removal[]` | list | See 12.4a |
| `events[]` | list | See 12.5 |
| `permissions[]` | list | See 12.6 |
| `view` | block | See 12.7. Omit it entirely and you get a table |

### 12.3 `fields[]`

| Key | Value | Notes |
|---|---|---|
| `id` | `fld_*` | Required, unique within the Machine |
| `name` | string | The label |
| `type` | one of 9 (12.8) | Unknown type fails the load |
| `required` | bool | |
| `options[]` | strings | **Required when `type: status`** |
| `machine` | `mch_*` | **Required when `type: relation`** |
| `default` | string | Always quoted, even for numbers/booleans. Create-only: the create form starts at it and the route fills it when left empty. For a `status` field it must be one of its own `options`. On a `date` field `$today`, `$today+7` or `$today-1` is a day counted from today; on a `person` field `$current_user` is whoever is signed in (a record a rule creates with nobody signed in leaves it empty). Any other `$` word on those two is refused |
| `compute` | `{op, fields[]}` | Makes a `number` field computed: never an input, recalculated on every save through the generic create/edit routes. `op` ∈ `domain.KnownComputeOps` (`sum`); `fields` are number fields of the same machine that are not computed themselves. Cannot be `required` or have a `default`. Refused at load on a machine a workflow engine casts, or on `mch_user`/`mch_activity`/`mch_notification`, because those are written by Go routes that do not compute |
| `numbering` | `{pattern, codes}` | A number the runtime assigns to a `text` Field when the record is created: `CTR/C/026`, `PP-0146`, `PO/2026/0087`. `pattern:` is literal text, `{fld_x}` (a text or status Field of the record: its value, or its `codes:` letters -- `{Cast: C, Crew: K, Item: I}`), `{year}` and exactly one `{seq:N}` last: the counter, N digits wide (1-9), one past the larger of the last number handed out and the highest still used **under the same text before it** -- so `CTR/{fld_contract_kind}/{seq:3}` counts each kind separately, and `PP-{seq:4}` counts every plan. Nobody types it: no form asks for it, a client's value is overwritten on create, an edit leaves it (a change is refused like `set_once`), and a copy gets its own. Two creates at once queue on the Field's lock and never write one number; a number is never handed out again: the counter (`number_counters`) only goes up, so deleting a record does not free its number. Not with `compute`/`stamp`/`default`; refused where Go writes the Machine itself. The loader refuses an unknown Field, a figure Field, a computed one, a missing counter, a counter that is not last |
| `show_when` | `{field, equals}` | Asks for the field only while another **status** field of the machine holds one of its options (a status a person chooses: not one that moves along `transitions:`): "the contract number, for a Contract". A form draws it hidden until then (the shell's listener shows it as the other field changes; see "Script is the exception"), and while it is not shown it is **not required** (so `required: true` means "required when shown") and a value is not judged; a value already stored is kept. One step, no chains; not beside `required_when`; not on a computed, stamped or numbered field |
| `editable_by` | `[role]` | Roles of the Machine's Application that may change the field once written; see 3.0b. Others see it as text and the update routes keep its value |
| `stamp` | `current_user`, `today` | Makes a field server-written: when a record is created through the generic create routes a `person` field is set to the acting user (`current_user`), or a `date` field to the day it was made in the Workspace's time zone (`today`), whatever the request said; it is never an input, and an edit cannot change it. Cannot have a `default` or be `compute`d. Refused at load on a machine a workflow engine casts, or on `mch_user`/`mch_activity`/`mch_notification`. `current_user` is needed by the `comment` card role, which is how a comment says who wrote it without trusting the client |

### 12.4 `constraints[]` — one shape

```yaml
constraints:
  - id: cst_*
    on: fld_*              # the field whose transition is gated
    when_equals: <value>   # gate only the transition to this value
    block_if:
      related_machine: mch_*
      related_field: fld_*     # the field on THAT machine pointing back here
      condition: { field: fld_*, op: equals|not_equals, value: <string> }
```

Reads as: *block setting `on` to `when_equals` while any related record matches `condition`.*

### 12.4a `blocks_member_removal[]` — the same shape, gating a person's removal instead of a field

```yaml
blocks_member_removal:
  - id: blk_*
    actor_field: fld_*         # a `person`-type field on THIS machine
    condition: { field: fld_*, op: equals|not_equals, value: <string> }
    reason: "..."               # required; shown to the admin attempting the deactivation
```

Reads as: *block deactivating `actor_field`'s person while any record of this Machine matches
`condition`* — `internal/composition.BlockingReasonsForMemberRemoval` sweeps every Machine
declaring this key before `submitDeactivateMember` (`internal/web/workspacemembers.go`) commits,
the general primitive behind the Flow 2 canvas re-audit's member-deactivation gap (see
`metadata/approval_step.yaml`'s own `blk_step_pending` for the real declaration — a person cannot be
deactivated while assigned a still-pending Approval Step). Declared once so far, but general by
construction, not by a second-real-case generalization (CLAUDE.md's own decomposition-criteria
rule, deliberately overridden here on instruction): any Machine with a `person`-type field can
declare its own block using the same `condition` vocabulary `constraints[]` already uses.

### 12.5 `events[]` — three mutually exclusive shapes

```yaml
events:
  - id: evt_*
    on: fld_*              # shape A: field-change
    when_equals: <value>   #   optional; omit = any change to that field
    then: { service: log_activity, summary: "...", summary_override_when: <value>, summary_override: "..." }

  - id: evt_*
    on_create: true        # shape B: record creation. Never combined with `on`
    then: { service: log_activity, summary: "..." }

  - id: evt_*
    schedule:                # shape C: the passage of time, not a write. Never combined with on/on_create
      date_field: fld_*        # a real date Field
      when: overdue             # closed vocabulary; only value today
      guard_field: fld_*          # optional, must be set together with guard_equals or guard_not_equals
      guard_equals: <value>       # or guard_not_equals: <value>, never both
      unless: { field: fld_*, equals: <option> }   # optional second guard: skipped while the Field holds the option
    then: { service: send_notification, recipient_field: fld_*, preference_key: <value>, summary: "..." }
```

`summary` placeholders: `{old}`, `{new}`, and any `fld_*` id in braces. Not a templating language —
that is the whole list. At most one override. `{old}`/`{new}` are meaningless on `on_create` or
`schedule` (no prior value to compare against); only `{field_id}` placeholders make sense there.
`schedule:` is evaluated periodically (`internal/execution.RunScheduledEvents`, on a ticker, never
inside a request) against every record of the declaring Machine — see `metadata/document.yaml`'s
own `evt_document_overdue_notify` (§10).

**A rule can be switched off (`enabled: false`)** without deleting it: no write, creation or passing of time fires it until the key is removed or set true. **Each run is remembered** (`event_runs`): when, on which record, and whether it *ran* (and what it did: "told 2 people"), was *quiet* (it ran but had nobody to tell, and says why) or *failed* -- which is how a rule that is silent is told from one that is broken. The builder's Rules part of the tree shows the runs, switches the rule, tries it on a real record in words (nothing sent, nothing written) and starts one from four examples (tell the person a record is assigned to; forward a record to a role at a status; remind the person when a date has passed; close a record by itself when a date has passed).

**The third Service, `send_notification`** (`domain.Notify`) — writes an in-app `mch_notification`
record and, if the recipient's own preference allows it, an email. Usable from any of the three
Event shapes above, not just `schedule:`:

```yaml
then:
  service: send_notification
  recipient_field: fld_*        # a Field on THIS record — no cross-record resolution
  preference_key: assigned      # one of KnownNotificationPreferenceKeys (12.8)
  summary: "..."
```

**Telling a role or a Group.** Name exactly one recipient: `recipient_field` (the person a person Field
holds), `recipient_role` (everyone who holds that role of the Application that claims the Machine), or
`recipient_group_field` (every member of the Group a `group` Field of the record holds):

```yaml
then: { service: send_notification, recipient_role: koordinator desain, preference_key: assigned, summary: "Request baru: {fld_title}" }
```

A role holder is anyone who has it directly or through a Group, counted once; a deactivated member and a member of another
Workspace are not told. The role must be one the Application declares in `roles:` (a load error otherwise, as for a
Permission's), and a Group Field must be of type `group`. Each person's own preference still decides whether the email follows;
the in-app notice is always written. To tell two different audiences, write two Events. The assistant writes all three
recipient shapes.

**The other Service, `rollup_parent_status`** — a child's own field change decides its parent's
status. Declared on the child, because that is where the relation to the parent already is:

```yaml
events:
  - id: evt_*
    on: fld_decision                  # the field whose change triggers it, read on every sibling
    then:
      service: rollup_parent_status
      parent_field: fld_document      # a relation/person field on THIS machine
      target_field: fld_status        # a field on the PARENT machine
      any: { value: rejected, set: rejected }   # one child holding it decides immediately
      all: { value: approved, set: approved }   # only when every child holds it
      default: in_review              # everything else, including no children yet (optional)
```

`default` is optional. Without it, a change neither `any` nor `all` decides leaves the parent's Field as it is. Use that when
something else also writes the Field: a payment plan that is only submitted must not undo the Overdue a schedule put on its
instalment, so that rollup declares only `any: { value: Paid, set: Paid }`.

**The fourth Service, `composite_signed_document`** (`domain.Composite`) — burns every
approved step's signature image, plus the approval-status banner, onto the parent document's PDF and
stores the result. Declared on the child for the same reason a rollup is, and it reuses the same two
keys:

```yaml
events:
  - id: evt_*
    on: fld_decision
    when_equals: approved
    then:
      service: composite_signed_document
      parent_field: fld_document      # a relation/person field on THIS machine
      source_field: fld_file          # a file field on the PARENT — the original, composited onto
      target_field: fld_signed_file   # a file field on the PARENT — where the result goes
```

Source and target must both be `file` Fields on the parent, and must differ: compositing always starts
from the original, so writing the result back over it would make each run composite onto the previous
output. It recomposites from scratch on every approval, which is why firing on each one is correct
rather than merely tolerable.

What this declares is *which records and Fields*, never how. The PDF work itself is runtime-owned
(002). It used to add an unstated requirement — a step's signature image and placement were read by
their own ids, so a Machine pointed at this Service still had to name its Fields the way the template
library does. Since §12.6d's `signature_placement:` that requirement is a declaration, and the Service
reads whatever the step Machine says.

Priority is part of the rule: `any` is checked first, so a single rejection decides the parent
without waiting for the remaining children. Declaring only one of `any`/`all` is fine; declaring
neither leaves the parent permanently at `default`, which fails validation. `set` and `default`
must be options of the *parent's* `target_field`, and `any.value`/`all.value` options of `on`.

### 12.6 `permissions[]` — two arms, combinable

```yaml
permissions:
  - id: prm_*
    action: decide|create|edit|delete   # closed set
    roles: [role, role]                 # any ONE of this Application's declared roles
    workspace_role: admin               # the Workspace namespace; admin is the only value
    actor_field: fld_*                  # a person/relation field on this Machine
    actor_type_field: fld_*             # these three: the record says whether a person or a group acts
    actor_user_field: fld_*             # used when actor_type_field holds User
    actor_group_field: fld_*            # used when it holds Group; anything else falls back to actor_field
```

Reads as: *someone holding one of `roles`, and the Workspace role if one is named, who is also
the person named in `actor_field` on this record, may perform `action` on it.* Every arm is
optional; **all of them may not be** — a Permission gating on nothing fails the load rather than
silently protecting nothing. On `action: create` the values checked are the ones being submitted,
so `actor_field` there reads "the record must name you" (§8). A Machine declaring no
permission for an action leaves it open to any authenticated member.

`roles` names words from the vocabulary of the Application that claims this Machine (§2); a word
that Application does not declare, or a `roles:` on a Machine no Application claims, fails the
load. What is matched is the member's *effective* roles — direct assignment ∪ every role any
Group they belong to holds there.

Several Permissions on one action are **requirements** (all must pass); several roles within one
Permission are **alternatives** (hold any one).

### 12.6a `access:` — who may see a record

```yaml
# on the Machine that is the unit of separation (a house, a project, a branch)
access:
  read:                        # any one is enough
    - { group: fld_team }      # a `group` Field: members of that Workspace Group
    - { person: fld_owner }    # a `person` Field
    - { app_role: lead }       # holders of this Application role see every record

# on a Machine that belongs to it
access: { from: fld_house }    # a relation Field: seen by whoever sees that record
```

Without `access:`, every record is seen by everyone who may open the Application. With it, a person who is not let in gets the
record from nowhere that reads records: lists, boards, tables, counts, the record's page, the JSON API, a relation picker, and an
update or delete of it (not found). A **Workspace admin sees everything**. `from:` may follow several steps (a check line → its
activity → its house); the Machine pointed at must declare `access:` too, and a record whose `from:` Field is empty is seen only by
an admin.

An uploaded file follows the record that holds it: its address answers 404 to whoever may not read that record.

The history follows the record too: an activity entry is seen by whoever sees the record it is about, and nobody is sent a
notification about a record they may not see, even when they hold the role it goes to. A notification is its recipient's alone.
Both are written by the runtime only.

Not yet covered, so do not rely on `access:` for this: creating a record that points nowhere. Writing follows reading: there is no separate rule for who may write.

### 12.6b `transitions[]` — a status Field's declared state model

```yaml
transitions:
  - id: trn_*
    name: Approve          # required -- the business name, no screen can derive it
    field: fld_*           # a status field on this Machine
    from: pending          # both must be options that field declares, and differ
    to: approved
    action: decide|edit|delete   # omit for a move the runtime performs itself
```

Machine-level keys not shown above that belong to the same question: `append_only: true` (§8.0).

Opt-in per Field: a status Field no transition names still moves freely. Once one names it, any
move that is not a declared edge — or is declared for a different `action:` than the route
performing the write — is refused with `422`. Declaring the same `field`/`from`/`to` twice fails
the load, since which action governed it would depend on declaration order.

### 12.6c `actions[]` — what a named Action writes

```yaml
actions:
  - action: decide
    writes:
      - field: fld_decided_by_name
        from: actor_name
```

| Key | Value | Notes |
|---|---|---|
| `action` | one of `decide`, `create`, `edit`, `delete`, `revise` | At most one entry per Action per Machine |
| `writes[].field` | `fld_*` | Must be a Field this Machine declares |
| `writes[].from` | `submitted` \| `actor` \| `actor_name` | The value the request carried, the acting identity's record id, or their display name **as it stands now** (a snapshot — `fld_decided_by_name` is printed onto a signed PDF) |
| `writes[].value` | string | A literal instead of a source. Mutually exclusive with `from`; validated against the Field's own `options:` |

**The status move is not declared here.** A `transitions:` edge naming this Action already says which
Field it moves and to what, and the runtime reads it from there — so an Action that moves a status
needs no `writes:` entry for it, and the route accepts exactly the values those edges name. Declare a
literal `value:` only for a Field whose state model deliberately declares no person-performed edge
(`mch_document`'s `fld_status`, derived from its Approval Steps).

There is no `now` source. Nothing in this repo writes a Field from the clock yet; the day a Machine
declares such a Field is the day it earns one.

### 12.6d `signature_placement` / `signature_store` — where a signature lives

Two optional blocks per Machine, added (Stage D). They are what let an approval
Application cast *any* Machine in the engine's `step` and `signature` roles (§12.1 `workflow:`) and
still have its signatures composited: before them, the five Field ids below were strings inside
`internal/action`, so a Machine whose Fields were named anything else placed no boxes and stamped
nothing, silently.

On the Machine cast in the `step` role:

```yaml
signature_placement:
  image_field: fld_signature_image   # file: the one-time image captured at Approve time
  page_field:  fld_signature_page    # number: 1-based page; no page means no placement at all
  x_field:     fld_signature_x       # number: the box's centre, % of the page, origin top-left
  y_field:     fld_signature_y       # number: Y grows down
  width_field: fld_signature_width   # number: % of page width; height comes from the image
```

On the Machine cast in the optional `signature` role — a person's own reusable image:

```yaml
signature_store:
  owner_field: fld_owner   # person: whose signature this is
  image_field: fld_image   # file
```

Each entry is optional and each named Field must exist on the *declaring* Machine with the right
type; the loader refuses a name that does not, or a coordinate Field that is not a `number`. An
omitted entry means "this Machine declares no such Field", and every reader handles that explicitly
rather than falling back to the template library's own names — a Machine declaring no
`signature_placement:` has no placement to read and nowhere to capture into, which is the honest
answer rather than a Machine that appears to work against the wrong Fields.

**These blocks are inert without a role.** Declaring them on a Machine no Application casts is legal
and does nothing, the same way `sequencing:` on a Machine outside any engine simply orders its own
records. What makes them run is the Application's `workflow:` binding.

### 12.6e `flow_template` / `flow_template_step` — a remembered approval flow

Two optional blocks per Machine, added (Stage E2), for the pair an approval Application
casts in its `flow_template` and `flow_template_step` roles (§12.1). They are what lets a saved
default flow work over Machines named anything: before them `internal/web` named all eight Field ids
itself, so the roles resolved and the writes went to Fields the Machine might not have.

```yaml
# on the Machine cast in the `flow_template` role
flow_template:
  key_field: fld_document_type   # one saved flow per distinct value of this Field
  mode_field: fld_mode           # the approval mode the saved flow remembers

# on the Machine cast in `flow_template_step`
flow_template_step:
  template_field: fld_template          # relation back to the flow this row belongs to
  order_field: fld_sequence             # number; lower runs first
  actor_field: fld_assignee             # person
  actor_type_field: fld_approver_type   # which kind of actor this row chose
  actor_group_field: fld_approver_group # group
```

Each named Field must exist on the *declaring* Machine, and the order, actor and group entries must be
`number`, `person` and `group`; `template_field` must be a reference. The key, mode, name and
actor-kind entries only have to exist — a Machine may legitimately spell those as text or as a closed
status set. An omitted entry means "this Machine declares no such Field", and a Machine cast in the
role while declaring *no* shape is **refused** when a flow is saved rather than guessed at.

**Why this is declared when a live step's equivalent is derived.** `sequencing:` says which Field
orders an Approval Step's siblings and the `decide` Permission says which holds its actor — so for a
live step the answer already exists and is read, never restated (§12.6a, §12.6). A template row has
neither block, correctly: nothing decides a template. Deriving from them was tried and returns *every
id empty*, which would write the rows under `""`. Six keys that look like a duplicate of the live
step's are two different Machines each answering for itself.

### 12.6f `sequencing` — records acted on in order

One optional block per Machine. Declaring it means a record is locked while a sibling earlier in
the order is still open — but only when the parent record's mode says so:

```yaml
sequencing:
  parent_field: fld_document      # a relation/person field on THIS machine; siblings share it
  mode_field: fld_mode            # on the PARENT machine
  sequential_value: sequential    # the one mode value that turns ordering on
  order_field: fld_sequence       # a number field; lower acts first
  state_field: fld_decision       # where a sibling's progress is read
  open_value: pending             # a sibling holding this, earlier in order, is what locks
```

Ordering is opt-in: a Machine with no `sequencing:` block never locks anything. A record whose
parent's `mode_field` holds any other value isn't locked either, which is how the same two Machines
serve both a sequential and a parallel process without a second declaration.

### 12.7 `views[]`, plus the two Machine-level keys that are *not* per-View

`views[]` — zero or more arrangements of this Machine's own records, each addressable by id
(`?view=vw_...`). No block at all means one implicit table.

| Key | Value | Notes |
|---|---|---|
| `id` | `vw_*` | Required, unique within the Machine |
| `name` | text | Required, and deliberately **not** derived from `type` — the viewer reads it |
| `type` | `table` \| `board` \| `cards` | Closed set (`domain.KnownViewKinds`). `cards` requires `card_fields` below |
| `group_by` | `fld_*` | **Required when `type: board`**, rejected on any other type |

`sla_field` and `card_fields[]` are **Machine-level, beside `fields:` — not inside a View**. They
describe how this Machine's records look *wherever* they appear, and the record detail page selects
no View at all, so putting them on one arrangement would have forced an arbitrary choice:

| Key | Value | Notes |
|---|---|---|
| `sla_field` | `fld_*` | Must be a `date` field. Renders as OVERDUE / "N days left" |
| `card_tags` | `{machine, via, tag}` | `machine` an installed join Machine; `via` a reference on it pointing back at this Machine; `tag` a reference on it naming the tag. The tag Machine needs `card_fields` with `title` and (for colour) `color` roles. Read by a board card's chips | Also drawn as chips under a record's own heading on its detail page. A Workspace that carries `mch_activity` and its `ds_record_activity` Dataset also gets a **History** section there (events naming this Machine and record, newest first, at most 50) — nothing to declare per Machine
| `record_page` | `none` | Optional. Says a record of this Machine is never opened on a page of its own: its rows are added and edited inside another record's page or on a list screen. Without it, and without an Application's `record_of:` page for the Machine, a person who follows a link to a record is shown every Field of it, which nobody designed. A Machine with a record page cannot also say `none` |
| `plural` | text, a word or two on one line (at most 40 characters) | What a board says of several of this Machine's records: `plural: tasks` -> "3 tasks", "Its 3 tasks move to Other". **Declared, never guessed** (an `s` makes "categorys"); a Machine that declares none is spoken of as "items". Singular is the Machine's name, lower-cased |
| `completion` | `{field: fld_*, done: <option>}` | `field` must be a `status` field and `done` one of its options. Read by a board card's date pill (`composition.IsComplete`). A Machine that is a *child* of another (a relation to it) and declares this plus a `title` card field is drawn on the parent's detail page as a **checklist** — "2 of 4", a completion circle per item, an add-item input — rather than a table (`mch_checklist_item`); declare nothing else |
| `status_categories` | `{field: fld_*, values: {<option>: start\|active\|attention\|done\|stopped}}` | `field` must be a `status` field; each key one of its options; each value one of the five categories. Every state a `transitions:` edge on that Field starts or ends in must be categorised, and where `completion:` is declared on the same Field its `done` option is the one marked `done`. Every status badge takes its tone from it (the list, a page's Table, the record's own page); the process map will read it too. Categories are business words, not colours |
| `card_fields[]` | `{field: fld_*, role: title\|person\|money\|status\|date\|color\|file\|comment\|container}` | Projection (007 §7.6). Consumed by any `cards` View (`mch_document`'s `vw_document_cards`), and by `internal/composition` for any composed screen that renders a record outside a View — My Tasks, the Calendar week and the Dashboard's Project rows all read their title/status/date from here, which is what took them out of `internal/conformance`'s projection ratchet |

**There is no singular `view:` block any more.** It was one anonymous arrangement per Machine until; a second arrangement of the same records could not be expressed at all. If you write
`view:` today, nothing validates it and nothing reads it — the loader accepts the file and the
Machine simply has no declared View (see "What this can't do yet": unknown keys are ignored, not
rejected).

### 12.7a `datasets[]` — named numbers over this Machine's records

| Key | Value | Notes |
|---|---|---|
| `id` | `ds_*` | Required, unique within the Machine |
| `dimension` | `fld_*` | Optional grouping axis. Omit it for a grand total with no breakdown |
| `measures[].id` | `msr_*` | Required, unique within the dataset |
| `measures[].aggregate` | `count` \| `sum` | `count` counts records; `sum` adds up a number field |
| `measures[].field` | `fld_*` | **Required for `sum`** (which number field), and **must be absent for `count`** |
| `measures[].where` | `{field, op, value}` | Optional filter, the same comparison shape `constraints[].block_if.condition` uses |

A Dataset says what numbers exist, not how a screen draws them. Everything it names must be a
field of its own Machine — a Dataset spanning two Machines isn't expressible today.

You don't write a `source:`: a Dataset lives inside the Machine file whose records it counts, so
the runtime fills that in (007 §7.2's `source.machine`, derived rather than declared, since
repeating the id here would be duplicated metadata). That's also why a dataset `id` must be
unique across the whole application, not just within its file — screens name a Dataset and
nothing else, and the runtime knows which Machine's records that means.

```yaml
# "how many Tasks does each assignee have, and how many are still open?"
datasets:
  - id: ds_task_by_assignee
    dimension: fld_assignee
    measures:
      - id: msr_total
        aggregate: count
      - id: msr_active
        aggregate: count
        where: {field: fld_status, op: not_equals, value: done}
```

A screen still decides which measure it displays where (that binding is Go), but the counting,
grouping and filtering are metadata: changing `where.value` above changes the figure a screen
shows for it with no code edit.

### 12.8 Closed vocabularies — the complete list of values you may write

| Vocabulary | Values | Extended by |
|---|---|---|
| Field types | `text` `long_text` `number` `boolean` `date` `status` `person` `money` `relation` `file` | `domain.KnownFieldTypes` |
| Layouts | `table` `board` | `domain.KnownLayouts` |
| Card field roles | `title` `person` `money` `status` `date` `color` `file` `comment` `container` | `domain.KnownCardFieldRoles` |
| Aggregates | `count` `sum` | `domain.KnownAggregates` |
| Actions | `decide` `edit` `delete` | `domain.KnownActions` |
| Services | `log_activity` `rollup_parent_status` `send_notification` | `registry.Services` |
| Schedule triggers | `overdue` | `domain.KnownScheduleWhens` |
| Notification preference keys | `assigned` `decided` `sla_breach` | `domain.KnownNotificationPreferenceKeys` |
| Comparison operators | `equals` `not_equals` `is_empty` `lt` `lte` `gt` `gte` `contains` | `expression.KnownOps` |
| Navigation badges | `approval_inbox_pending` | `domain.KnownNavigationBadges` |

Every one of these is a deliberate static seam (007 §14). Writing a value outside the set fails the
load with a named error — it never degrades to "do nothing quietly".

### 12.9 Concept → metadata → code index

The same constructs, mapped to the concept doc that defines them and the code that realizes them.
Useful when you need to know whether something is *specified but unbuilt* (common) or *built but
undocumented* (rare).

| Construct | Concept | Realized by |
|---|---|---|
| Machine | 006 §Machine | `domain.Machine`, `metadata.Parse`/`Validate`, `data.Store`, `rendering/machine.templ` |
| Field + types | 006 §Field | `domain.KnownFieldTypes`, `data.ValidateRecord`, `rendering.fieldInput` |
| Field default | 001 #5 (Convention over Configuration) | `domain.Field.Default`, `data.ApplyDefaults` |
| Relation | 006 §Relation, 007 §7.5 | `domain.Field.RelatedMachine`, `data.ValidateRelations` |
| Child collection | 006 §Relation (reverse) | `domain.FindChildCollections` — derived, not declared |
| Constraint | 006 §Constraint | `domain.Constraint`, `behavior.CheckConstraints` |
| Expression (`op`) | 007 §9 | `internal/expression` — two operators so far |
| Event | 006 §Event, Behavioral Model | `domain.Event`, `behavior.MatchedEvents`/`MatchedCreateEvents`, `web.runEvents`/`runCreateEvents` |
| Service | 006 §Service | `registry.Services`, `web.logActivity` |
| Permission | 006 §Permission, 005 §Security Ordering | `domain.Permission`, `authorization.AllowsAction` |
| Action | 006 §Action | `domain.KnownActions` + `internal/action` — **Go code, not declarable** (§8) |
| Sequencing (ordered activation) | 006 §Constraint (adjacent), CAP-A07 | `domain.Sequencing`, `behavior.CanAct`, `metadata.validateSequencing` |
| View / Layout | 006 §Layout/§View, 007 §12.2 | `domain.View`, `internal/experience`, `composition.loadBoardColumns` |
| SLA badge | 006 §Field + Experience | `experience.EvaluateSLA` |
| Projection (`card_fields`) | 007 §7.6 | `domain.CardField`, `composition.ProjectCardFields`, `rendering.projectedFieldValue` |
| Dataset / Dimension / Measure | 007 §7.2-§7.4 | `domain.Dataset`, `domain.Measure`, `domain.KnownAggregates`, `composition.Aggregate` — `count`/`sum` only |
| Navigation | 006 §Navigation, 004 | `domain.Navigation`, `experience/navigation.go`, `rendering.pageShell` |
| Workspace / Application | 006 §Organizational Model | `domain.Workspace`, `domain.Application`, `metadata.LoadApplication` |

If a concept from 006/007 isn't in this table — Query, Binding, Slot, Component contract, Theme,
API, Workflow/Process — it has **no metadata expression today**. That's
the accurate answer to "can I declare this?", and the next section explains which of those gaps are
deliberate.
