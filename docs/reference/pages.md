# Screens: layout, data and lists

Part of the [writing guide](../writing-guide.md).

In this file:

- [Nodes and layouts](#nodes-and-layouts)
- [A Workspace's own pages](#a-workspaces-own-pages)
- [Components and their status](#components-and-their-status)
- [Binding data: metrics and figures](#binding-data-metrics-and-figures)
- [Searching and filtering](#searching-and-filtering)
- [Lists of records](#lists-of-records)
- [Links](#links)
- [Components](#components)
- [Tables](#tables)
- [People of one record](#people-of-one-record)

### 12.1a `page:` — declaring a screen's body

A navigation item may carry a `page:` block. The runtime then renders `/pages/<nav id>` with one generic
handler: **no Go function, no `.templ`, no per-screen route** (007 §12.4, §15.1). The header (`<h1>`,
subtitle; no eyebrow -- the application bar already names the Application) is **not written in `page:`**; it comes from the item's own `title:`/`description:`
(`label:` when there is no title), so a heading is never stated twice (001 #8).

#### Nodes and layouts

A node is a mapping with **exactly one** of three discriminators, whose value is the type:

| Key | Value | Meaning |
|---|---|---|
| `layout:` | `columns`, `grid`, `panel`, `row`, `section`, `sheet`, `split`, `stack` | Arranges `children:`; a property's value must be one of its closed set (an unknown `columns: 9` or `gap: huge` is a load error, not a silent default). Properties: `columns` `align`, `gap`, `tracks`; `grid` `columns`, `gap`, `mobile`; `panel` `density`, `frame`; `row` `align`, `gap`, `justify`, `mark`, `tracks`, `wrap`; `section` `anchor`, `current`, `dropField`, `dropValue`, `gap`, `outside`; `sheet` none; `split` `aside`, `gap`, `side`; `stack` `anchor`, `gap`, `move` |
| `static:` | `eyebrow`, `heading`, `paragraph`, `subheading`, `overline`, `panel-heading`, `caption`, `message`, `note`, `code`, `divider`, `picture` | Text that is the same for everyone (`code` keeps its line breaks and spacing: a verdict or a file's content). Property: `text`. Each kind is a text role the Theme can restyle (`theme.text.*`), so a section title is `subheading`, not a `heading` made smaller. The tenth, `link`, takes `to: <navigation item id>` instead of text-and-route: see the next paragraph. `divider` is a thin rule that sets one region off from the next: it has **no text and no properties** (words on it are a load error), only a `when:` if the region it separates is not drawn for everyone |
| `component:` | a registered Component (`Metric`, `StatusBadge`, `Avatar`, `Button`, `Tag`, `Callout`, `EmptyState`, ...) | Drawn from its contract; properties are that Component's declared inputs |

`columns` puts different content side by side from the small breakpoint up and stacks it on a phone (`align`: `start`, `center` or `end`, the cross axis); `section` is a bordered surface that stacks its children with a `gap`. A `StatusBadge` may carry `size: compact` for a dense row. The Layout row above is checked against `ir.PermittedProps` by `conformance.TestGuideLayoutTableIsTheAllowedPropsList`, so it cannot fall behind the list that decides what loads. Worked example: `nav_dashboard`' two open-card groups, a `columns` of two `section`s.

#### A Workspace's own pages

**A Workspace's own pages.** A page does not have to belong to an Application. The Workspace manifest's own
`navigation:` takes items with a `page:` exactly as an Application's does: the route is still `/pages/<id>`, the heading
still comes from `title:`/`description:`, and the bindings may read any Dataset of the Workspace, so one page can put
figures from three Applications side by side (`default.yaml`'s Overview). Two things differ. A `to:` link on it resolves
against the whole Workspace (its own pages, the runtime's screens and every installed Application's menu), where an
Application's page resolves against its own menu. And **who opens it is the item's `open_to:`**: absent, or
`admin`, is Workspace admins only, as before; `member` admits any member of the Workspace. **The shell no longer offers a Workspace page:** the Workspace's name is a link to Home and the menu it used to open is gone, so a Workspace page is reached by a `to:` link from another page or by its route; nothing lists it. A person with no membership in the Workspace is refused either way (403, the answer a
Workspace screen gives), and so is an unknown page id for anyone who is not an admin. No Application role gates a Workspace page,
so `open_to: member` is the author's statement that what the page reads is for every member: bind it to a Dataset that is the
viewer's own (`viewer_scoped: true`, as `default.yaml`'s My work does) or to figures you are content for every member to see; to limit
who may read a record, declare `access:` on its Machine. `open_to:` is valid only on a Workspace page, never on an Application's item, and takes
`admin` or `member` and nothing else. A node's `when: {viewer: ...}` (below) decides what a viewer sees inside a page they
may open; `open_to:` decides who may open it. The loader checks
a Workspace page by the same rules as an Application's, so a dataset nobody declares, a link to a missing item or a route that
is not `/pages/<id>` is a load error.

```yaml
# metadata/workspaces/<slug>.yaml
navigation:
  - id: nav_workspace_overview
    label: Overview
    route: /pages/nav_workspace_overview
    icon: dashboard
    page:
      layout: stack
      children:
        - component: Metric
          label: Open tickets
          binding: { dataset: ds_helpdesk_figures, measure: msr_open, rows: total }
```

`children:` is a list of nodes. The root must be a `layout:`. Any key a node's type does not declare is a
**load error**, not an ignored typo (`ir.Validate`, 007 §15.3), and the same sweep refuses a cycle, a tree
deeper than `ir.MaxDepth`, and a Component input its own validator rejects.

#### Components and their status

**How far to rely on a Component (its Status).** Every registered Component carries one, and it is a measurement, not a
mood. **`stable`**: an installed Workspace's `page:` depends on the contract, either by declaring the Component or because
lowering emits it for one that does, so changing an input would break a manifest that exists. **`experimental`**: no
installed manifest depends on it yet, so its contract may still change; the first page to use it is the moment that stops
being free, and the Status is promoted then. **`deprecated`**: a successor exists, named in the last column. Nothing
refuses an `experimental` or a `deprecated` Component today: it loads and renders, and the Status tells you what you are
building on. `conformance.TestWritingGuideShowsEachComponentsStatus` holds this table to the registry and
`TestComponentStatusMatchesInstalledUse` holds the words to the installed manifests, so neither can go stale quietly.

| Component | Status | What that rests on |
|---|---|---|
| `Button` | stable | Declared by installed pages (Board Settings, Calendar, My Tasks) |
| `Collection` | stable | Declared by six installed pages (Board Settings, Calendar, Dashboard, My Tasks, both document lists) |
| `Field` | stable | Never written: every `Form` lowers to one around each control, so changing it changes every installed Form |
| `Form` | stable | Declared by an installed page (Board Settings) |
| `Input` | stable | Never written: emitted by a `Form`'s lowering, one per control, so it is `Form`'s contract; `label` names a control that sits under a column header (a hidden label) |
| `Metric` | stable | Declared by installed pages (Dashboard, Documents by status) |
| `Progress` | stable | Declared by an installed page (Dashboard) |
| `StatusBadge` | stable | Declared by five installed pages (Calendar, Dashboard, both document lists, My Tasks) |
| `Tag` | stable | Declared by installed pages (Board Settings, Calendar, My Tasks) |
| `Avatar` | stable | Declared by installed pages (Project Management's Table: the assignee, `from: {initials: "person:initials", label: person}`) |
| `Callout` | stable | Declared by the runtime's own page for the template library (a template that cannot be installed here, and why) |
| `Diff` | stable | Declared by the runtime's own page for replacing a Workspace file (what applying the reviewed draft would change) |
| `Disclosure` | stable | Declared by the runtime's own page for Groups ("+ New group"); Members still draws it in Go ("+ Invite member") |
| `SegmentedControl` | stable | The Calendar of the Project Management Application declares one (Week \| Month); the record list's view switch draws it in Go |
| `Table` | stable | Declared by an installed page (Helpdesk's All tickets in Workspace `default`) |
| `NavList` | stable | Declared by the runtime's own page for Groups, installed in every Workspace |
| `Frame` | stable | Declared by the runtime's own builder page (the Application as it runs, beside its parts) |
| `Tree` | stable | Declared by the runtime's own Workspace files page (the files under their folders, the one being edited marked) |
| `SearchBox` | stable | Declared by the runtime's own page for Members, installed in every Workspace |
| `Stepper` | stable | Declared by installed pages (Example Studio's contract and payment plan pages) |
| `Toggle` | stable | Declared by installed pages (Project Management's Table: the completion circle) |
| `IconTile` | stable | Declared by the runtime's own page for Workspace Home (an Application's face at the head of its row); the application menu, the More sheet and the launcher draw it from Go |
| `ActionBar` | stable | Declared by installed pages (Example Studio's Contracts: "+ New contract") |
| `FilterChips` | stable | Declared by installed pages (Example Studio's Contracts, Instalments and Payment plans) |
| `FilterSelect` | stable | Declared by installed pages (Example Studio's Contracts, Instalments and Payment plans) |
| `Popover` | stable | `trigger: pill` is its words in a small outlined pill with a chevron after them (the shared header's "Switch project"); `trigger: link` is its words as a small accent link with no outline, for an action that belongs to a section or a row ("+ New list", a row's "Rename"); `trigger: quiet` is a three-dot mark with no outline, for the menu of a thing that is already a surface (a board column's "List actions"; it names the menu with `title:`). Declared by installed pages (Example Studio's Contracts: a row's Edit opens the contract's form in place); the record page's "..." menu and the board header's "New <machine>" form draw it in Go. **The panel is `position: fixed`** so the scrolling box of a table (a row's Edit) cannot cut it; it sits where it would have been, under the trigger and flush with the side `align:` names, and below `sm` (a phone) it gets offsets of its own: a gutter in from each side, above the bottom bar, scrolling inside when it is tall. It does not follow the trigger if the page is scrolled while it is open. **Two shapes by `density`:** `compact` (a menu of actions) is a small panel under its trigger; `regular` (a form to fill in: an Edit, a "New ...") is a **dialog** -- a centred card with the page dimmed behind it from `sm` up, a sheet above the bottom bar on a phone, a title and a close mark on top, a scrolling body, and the Form's own **Cancel and submit pinned under it** so they are always in sight. It closes only on purpose (Cancel, the close mark, Escape) and never by a tap outside it, which would throw a half-filled form away. **Only one is open at a time:** opening a Popover closes the others, except the menu it was opened from; you declare nothing for it, and it needs a current browser (Chrome 120 / Safari 17.2, no fallback) |
| `EmptyState` | stable | A layout's `empty:` lowers to it (My Tasks in two Workspaces); the Approval Inbox and Groups screens draw it in Go, and a `Collection`'s `empty:` stays a plain message |

#### Binding data: metrics and figures

**`binding:` — the only way a number gets into a page.** A `component: Metric` may carry
`binding: {dataset: ds_x, measure: msr_y, rows: dimension}`. It then stands for **one Metric per value of
that Dataset's Dimension**: `label` is the value, `value` is the Measure. Rules, all checked at load:

- the Dataset must be an **aggregate** one (no `select: records`) that some Machine in the Workspace
  declares, with that Measure and a `dimension:`;
- `label` and `value` may not also be written on the node — a typed figure beside a bound one is the
  number the author typed, which is what `binding:` exists to avoid;
- rows follow the Dimension's declared option order, then any unseen values sorted; a declared option with
  no record shows an explicit `0`;
- when the Dimension is a **reference Field** (a `relation` to another Machine, or a `person`), the stored value is
  an id, so each tile is named by the related record's title -- a Project's name, a member's display name -- and
  ordered by that title; a value naming no record that exists, and a record with the Dimension unset, get no tile
  rather than an id as a label. A link (`to:`/`param:`) still carries the stored id, which is what the destination
  compares. Worked example: `ds_open_by_assignee` on `nav_dashboard`;
- there is no expression and no path (007 §9.2): a Dataset, a Measure and a mode;
- a bound Metric may **link each of its rows** with `to: <navigation item id>` and `param: <name>` together:
  every tile becomes `<route>?<name>=<the row's own value>`, the value escaped as data. The destination must be
  a page of the same Application that binds a Dataset filtering on `$parameters.<name>` -- checked at load,
  because a link carrying `?status=` to a page that reads no such parameter would draw, work, and filter
  nothing. `href` is never written (a route is declared once); `to:`/`param:` on any other node is a load error.
  Worked example: `nav_documents_by_status`'s tiles open `nav_documents_in_status`.

Only `Metric` (`rows: dimension` or `rows: total`) and `Collection` (`rows: records` or `rows: dimension`) are
bindable (`domain.BindableComponents`). Cost: one query per distinct Dataset, however many nodes bind it.

**A Collection over a Dimension's values.** When each value needs more than one figure -- a bar of
open cards out of everything assigned -- bind a `Collection` with `{dataset: ds_x, rows: dimension}` and **no
measure**. Its one child is cloned per value, and `from:` reads the row: `row:label` is the value's display (an
option, or a related record's title for a reference Dimension), and `measure:<id>` is any Measure the Dataset
declares (a mistyped id is a load error). A row is a group of records, not a record, so the template may hold no
binding, `count:`, `each:`, `when:` or `from: {href: record}`. `Progress` (a label, a `value`, a `max`) draws a
bar with the two numbers in words beside it. Worked example, `nav_dashboard`'s "Open cards per person":

```yaml
- id: ds_open_by_assignee          # metadata/task.yaml
  dimension: fld_assignee
  measures:
    - { id: msr_open, aggregate: count, where: { field: fld_status, op: not_equals, value: $done } }
    - { id: msr_all, aggregate: count }

- component: Collection            # the page
  gap: tight
  divided: true
  empty: No cards are assigned yet.
  binding: { dataset: ds_open_by_assignee, rows: dimension }
  children:
    - component: Progress
      from: { label: "row:label", value: "measure:msr_open", max: "measure:msr_all" }
```

**`rows: total` — one figure over the whole Dataset.** A `component: Metric` bound
`{dataset: ds_x, measure: msr_y, rows: total}` is a single Metric holding that Measure's figure, for an
aggregate Dataset. It reads the Measure's whole-Dataset total, which a Dimension does not change, so the Dataset
needs none (`ds_task_figures` has none). There is no
Dimension value to name the figure, so **the node writes its own `label:`** (a load error if it does not, and
`value:` is still never written), and it takes no `to:`/`param:` (there are no rows to link). `tone:` is a signal
and is drawn only while the figure is not `0` -- "Overdue: 0" is not a problem, so it is not red. Worked example,
four figures of the Task Machine (`nav_dashboard`):

```yaml
# metadata/task.yaml -- the Measures
- id: ds_task_figures
  measures:
    - { id: msr_all, aggregate: count }
    - { id: msr_open, aggregate: count, where: { field: fld_status, op: not_equals, value: $done } }
    - id: msr_overdue
      aggregate: count
      where:
        all:
          - { field: fld_status, op: not_equals, value: $done }
          - { field: fld_due_date, op: lt, value: $today }

# the Application -- the page
- component: Metric
  label: Overdue
  tone: bad
  binding: { dataset: ds_task_figures, measure: msr_overdue, rows: total }
```

**Two derived figures: `count_distinct` and `percentage`.** `aggregate: count_distinct` with a
`field:` counts the distinct non-empty values that Field holds (how many Projects the cards sit in). `aggregate:
percentage` with `numerator:` and `denominator:` names two other Measures of the same Dataset -- neither itself a
percentage -- and is the first as a whole percentage of the second, rounded down, and `0` when the denominator is
`0`; it takes no `field:` and no `where:` of its own. A total Metric can word its hint around one of them with
`hint_figure: {of: <measure>, one: ..., other: ...}` -- `{n}` is the figure, `one` is optional, and a written
`hint:` beside it is a load error:

```yaml
- { id: msr_projects, aggregate: count_distinct, field: fld_project }
- { id: msr_completed_share, aggregate: percentage, numerator: msr_completed, denominator: msr_all }

- component: Metric
  label: All cards
  hint_figure: { of: msr_projects, one: "In {n} project", other: "In {n} projects" }
  binding: { dataset: ds_task_figures, measure: msr_all, rows: total }
```

A Measure's `where:` takes the same one-level `all:` conjunction a records Dataset does, and two sentinels:
`$today` (the request's date in the Application's `timezone`, against a date Field; `$today+7` / `$today-30` are whole days from it, so "the next
week" is `gte $today` and `lte $today+7` rather than a date typed into the file) and **`$done`** -- whatever the Machine's own `completion:`
block names as finished, so "finished" is declared once, there, and never retyped as `done` or `closed`. `$done`
is accepted only as `equals`/`not_equals` against the completion Field itself, and a Machine with no `completion:`
refuses it at load. `$current_user` and `$parameters.<name>` are refused in a Measure: an aggregate has no viewer
and no request, so they would be compared as literal text and count nothing.

**`any:` and `is_empty` — "one of these", and "has no value".** A `where:` (a records Dataset's or a
Measure's) may carry an `any:` list beside `all:`: the record is listed when **every** `all:` comparison holds **and**,
when `any:` is declared, **at least one** `any:` comparison does. It is one OR-group and not a boolean tree -- there is
no nesting, no `not`, and `any:` alone is valid. `op: is_empty` holds when the Field was never set or holds nothing, and
takes **no** `value:` (one is a load error). It is the only way to say "undated" or "unassigned": `equals` with an
empty value cannot, because an absent Field is not the empty string. An ordered operator (`lt`, `gt`, ...) is false for
an empty Field, so "overdue" needs no `is_empty` guard, and "later" -- undated, or due past the window -- is
`any: [{field: fld_due_date, op: is_empty}, {field: fld_due_date, op: gt, value: $today+7}]` beside the `all:` that
names whose and whether open (the four `ds_my_tasks_*` Datasets in `task.yaml`).

#### Searching and filtering

**`contains` and `optional: true` — a list people search and filter.** `op: contains` holds when a text Field
holds the words, ignoring case (`casey` finds "Casey Example"); it is for `text`/`long_text` Fields, and a `%` or `_` in the
words is matched as itself, never as a pattern. A comparison on a records Dataset whose value is a `$parameters.<name>` may
say **`optional: true`**: when the request does not send the parameter, or sends it empty, the comparison is left out --
so the "All" chip and an empty search box list everything. Without `optional`, an absent parameter still lists nothing
(fail closed). The usual shape is one optional `equals` per filter and one `any:` of optional `contains` for the search:

```yaml
- id: ds_contracts
  select: records
  where:
    all:
      - { field: fld_contract_kind, op: equals, value: $parameters.kind, optional: true }
      - { field: fld_category, op: equals, value: $parameters.category, optional: true }
    any:
      - { field: fld_contract_no, op: contains, value: $parameters.q, optional: true }
      - { field: fld_party_name, op: contains, value: $parameters.q, optional: true }
  limit: 100
```

`optional` on a Measure, or on a value that is not a `$parameters.<name>`, is a load error.

**A condition of your own on a list.** A `where:` entry with neither `optional:` nor `if_param:` is yours, not the screen's (the screen's are the filter chips' and the search box's). The builder's View tab edits a list that carries one: the condition, `limit:`, `sort:` and the Table's `columns:` (kept, dropped or moved with everything the column carries, such as `align:` and a `cell:` template). Like every builder change it waits in the draft until Publish, and Publish edits the file in place: every other line of the file and every comment stays as written, and the file must still load or nothing is written. If the file is changed by hand between the form and Publish, Publish refuses the draft rather than write over it. While a list carries a condition of your own the assistant does not rewrite it (it answers that it is not a list it can change), so its rewrite cannot drop your condition; take your condition away (the form's "No condition of my own") and the assistant reads the list again. Entries with `optional:` or `if_param:` are kept as they stand. The same form (and the assistant) gives a list the page's own "see all" link: a `static: link` with `list_of:` the list's Dataset and its words, written as three lines right after the Table, and taken away again without leaving a trace. A link of your own that is not right after the Table is left as it is and the edit says so. The same form (and the assistant) puts a button on each row of the Table: one for an edge of the Machine, which runs it, or Delete, which asks first, written under the Table's `children:` and taken away again the same way. A list may also be shown on another screen of its Application, as a small Table of its newest records with a link to the whole list: it is given a list of its own (the same Machine, the list's own conditions, newest first, five long unless you say otherwise), so what the first screen reads does not change and the place can be changed on its own. A list may also give a figure to another screen: how many records it holds, or the total of a number Field, as a Metric over a list of its own that keeps the list's conditions (a figure has no viewer, so a list that asks who is looking cannot give one). You name the buttons, not who sees them: who is shown a button, and on which records, is what the Machine says for that edge (its `roles:`, the status it leaves from, and whether the viewer may edit), the rule the route enforces, so a button never offers a move the route would refuse. An edge that asks for a Field first is a form, not a button, and is written by hand. A condition is said as a person would and read against its Field: `me` for a person Field (`$current_user`), `today`, `today + 3` or a date for a date Field (`$today+3`), one of a status Field's options or `done` (`$done`, where the Machine declares `completion:`), a number for a number; `is empty` takes no value; before, after, at least and at most are for dates and numbers and `contains` is for text. A Dataset belongs to its Machine, so every screen of the Workspace that names it reads the same list: changing it changes them all, and the builder's draft bar and review say which others read it (a screen of another Application, or the Workspace's own overview). The assistant makes the same change: ask it in the list's Ask AI tab ("only the ones not Closed, twenty rows, Note first"); it proposes one list at a time, the review shows the files' diff, and Publish writes it the way the form's Publish does. **A list drawn as cards.** A screen whose list is a `Collection` (and no Table) is edited the same way where the edit does not need columns: the condition, `limit:`, `sort:`, the link to the whole list and a figure of it on another screen. Columns, the buttons on a row and the small Table on another screen are refused in words that say the list is cards, and a screen with two lists of cards is not guessed at (the code view changes it). A Table keeps its place as the list wherever a screen draws both over one Dataset. **Filter chips and a search box on a list.** The View tab, the assistant (`controls`: `filter_by`, `search_in`) and the code give a list, Table or cards, a row of chips over one status Field and a search box over up to four text Fields, right before it. They are written as the assistant's own lists write them: an `optional: true` comparison over `$parameters.filter` (`equals`, in `all:`) and `$parameters.q` (`contains`, in `any:`) on the list's Dataset, a Dataset `<list>_filter` that counts by the Field under the list's own conditions and the scope the screen gives it (a view group's), and a `layout: row` of `FilterChips` and `SearchBox`. What is asked is the state wanted: what a wish leaves out stays, and taking both away gives back the files byte for byte. Refused in words: a list or screen that already has a filter or search of its own over those parameters, a search beside the list's own any-of condition (it would widen), a list about the viewer, a condition that needs a value from the record's page, and a condition written as one bare `where:` (use the code view).

#### Lists of records

**`rows: records` — a list of a Machine's records.** A `component: Collection` may carry
`binding: {dataset: ds_x, rows: records}` and **exactly one child**, the item template. The template is cloned once
per record, in the Dataset's own `sort:` order, and a node inside it fills a property from the record with
`from: {property: role}`, where `role` is a Projection role (`title`, `status`, `person`, `money`, `date`, `container`) the
Machine declares in `card_fields:` -- so the page names no Field, and what a list shows of a record is what its
Machine already said about its shape. Rules, all checked at load:

- the Dataset must be `select: records` (so it already carries the `limit:` 007 §7.9 requires -- **the limit is
  the list's meaning, "the latest five", and no truncation notice is drawn unless the page writes `complete: true`**), and may filter on `$current_user`
  and on `$parameters.<name>`. **A list of the viewer's own records declares it: `viewer_scoped: true` on the Dataset**
, and the loader then refuses the Dataset unless `where:` carries a top-level `equals $current_user` on a
  person field -- so deleting the predicate stops being silent. It says what the list shows; it does not hide the
  records elsewhere (the Machine's own page lists them all, and a read permission per role does not exist yet).
  A page's request parameters are its **query string**, and a page declares none of
  them: the names are whatever its bound Datasets' `where:` reads (`value: $parameters.status` is
  `/pages/<id>?status=...`). A request that sends no such value lists **nothing and reads nothing** (007 §9.2,
  fail closed -- an absent value is an ordinary request, not "everyone"), so write `empty:` words that serve both
  that and a value matching nothing; the value is compared as data;
- a `where:` may also order a **number or date** Field with `lt`/`lte`/`gt`/`gte`, and `value: $today` is the request's
  date (`YYYY-MM-DD`, from the clock the handler reads, in the `timezone` that applies, and injected, never read by the evaluator). `$today` is valid
  only against a `date` Field and only in a records Dataset's `where:` -- a `Measure.Where` refuses every
  `$`-value. A record with no value for the Field, or an empty one, satisfies none of the four; a number Field
  compares as a number ("10" is above "9"). **`$week`** is the Monday of the week the request's `?week=N` selects
  (N whole weeks from this one; absent or not a whole number means this week, and N is clamped to 520), and `$week+6`
  is that week's Sunday -- so "the week in view" is `gte $week` and `lte $week+6`, with no date typed into the file.
  Like `$today` it is a date and only a date, and it is valid only in a records Dataset's `where:` (a Measure or a
  Relation has no request parameters and refuses it). The parameter name `week` is the runtime's own
  (`expression.WeekParameter`), the one request parameter a *Dataset* reads by a name the runtime chose rather than
  an author. Example, "past due": `fld_due_date lt $today` beside
  `fld_status equals in_review`, which `nav_documents_by_status` draws under a "Past due" subheading;
- `from:` is valid only inside a records-bound Collection's template, a property cannot be both written and
  `from:`, and a records binding does not nest inside a template;
- a role whose Field is a **reference** to another Machine is refused: resolving it reads the whole related
  Machine (007 §20), which a list would repeat per page view. Ask for a role backed by a plain Field. **Two
  references are resolved. A `container` Field** (a `relation` Field declared `{ field: fld_project, role: container }`)
  draws the related record's own title -- its Machine's `title` role, or its first Field when it declares none --
  read for only the records the list shows, in one statement by id (`composition.Loader.RelatedLabels`), so it does
  not grow with the Workspace; a record that no longer exists draws nothing, never its id. `from: {text: container}`
  on a `static` node is the whole declaration (`nav_my_tasks` captions each Task with its Project). **The other is a
  `person` Field** (the one that points at `mch_user`). A page draws the member's display
  name (their email until they set one), through the same per-request member list the runtime's own screens use
  -- one query however many records the list shows -- and draws **nothing** for someone who is no longer a member,
  never their user id. `{ field: fld_submitted_by, role: person }` in `card_fields:` and `from: {text: person}` on
  a `static` node is the whole declaration. Adding the role also gives that Machine's generic cards an avatar for it;
- a role the Machine does not declare is a load error, not a blank cell.

A records-bound Collection may also carry `empty: <words>`: what the page says when the Dataset lists no
records (the words are drawn as a `message`, **in place of** the list, and never beside a non-empty one). The
Component only decides *when*; the words are the page's. Without `empty:` an empty list draws nothing, as
before. `empty:` is a load error anywhere but a Collection bound with `rows: records` -- an unbound Collection
or a `rows: dimension` Metric cannot produce nothing. There is no *automatic* truncation notice, on purpose: a
Dataset's `limit:` is a safety cap in one Dataset and a window ("the latest five") in another, nothing declares
which, and a "showing the first N" line over a window is false. A page that knows its list is a cap opts in with
`complete: true` (below).

**A section that is hidden when it is empty, with a heading and a count.** A records-bound
Collection may carry `heading: <words>` (drawn as a panel heading, then a small badge with the number of rows
under it) and `hint: <words>` (a note after the count; a `hint:` without a `heading:` is a load error). Add
`hide_empty: true` and a Collection whose Dataset lists nothing is **not drawn at all** -- no heading over an empty
list. `hide_empty:` and `empty:` answer the same question in opposite ways, so writing both is a load error, and
`hide_empty:` (like `empty:`) is valid only on a Collection bound with `rows: records`; its value is `true` or
`false`. Because a page whose every section is hidden would be a layout with nothing in it, **a layout may carry
`empty: <words>`**: drawn as a `message` only when every one of its children was left out, and never beside
real content. A layout with no children cannot carry it. The count is the rows drawn; a list cut at its Dataset's
`limit:` says so through `complete: true`, not here. A layout whose children are **all** `hide_empty` Collections must write `empty:` (a load error otherwise -- load lowers with one placeholder record, where nothing is empty, so the bare case would first fail on a viewer's quiet day). `hide_empty` and the count read the rows the Dataset returned; a `when:` that hides every item of a non-empty list still leaves the heading with its count. The worked page is `nav_my_tasks` (Overdue / Next 7 days /
Later / Completed) in Project Management.

**A list grouped by day.** A records Collection whose binding adds `group: date`
draws one **section per day** of the Dataset's own window -- a `Mon 05 Oct` heading, then that day's records --
and draws a day with nothing in it too, with the Collection's `empty:` words. The sections are siblings in
the parent, so the layout around the Collection is yours (`layout: grid` with `columns: 7` and `mobile: 1` is a week;
a `stack` is an agenda). The Collection holds **exactly two children**: the heading template (read
`from: {text: "bucket:label"}`, the day's name -- a role of that template alone, never of a record) and the item
template cloned for each record. Three things are checked at load and refused with their reason: the Machine
declares a `date` role in `card_fields:`; and the Dataset closes its window on that Field with an `all:` holding
exactly one `gte` and one `lte` (`$week`/`$week+6` is a week; the days drawn are *read from* these two, so the page
cannot draw days its records are not selected from). The length of the window is checked **per request**, since
`$week` and a `$parameters.x` bound only have a value then: more than 62 days is an error, and so is a bound that
resolves to no date. A bound that names a parameter the request did not send draws the list empty, with the
Collection's `empty:` words, as an ungrouped list does. `complete:` and `hide_empty:` are refused -- an empty day is drawn on
purpose, and a window is complete by construction, so **when the Dataset's `limit:` cut it short the page says so by
itself**, once, above the first day. The heading template may not carry a record link, `count:`, `each:` or `when:`. Worked page: `nav_calendar` in Project Management.
The section holding the request's own date (today, from the same `$today` the Dataset resolves) is set apart without anything being written: it is announced as `aria-current="date"` and takes the `info` tone's fill instead of the raised background, so a `theme: tones:` declaration moves it. A page cannot write `current:` itself -- it cannot know which day it is read on.

**Week links.** Three keys let a page step through weeks without a route of its own, all for the one parameter the runtime names -- `week`, the `?week=N` that `$week` reads (a closed set of one):

```yaml
- static: link
  to: nav_calendar
  text: Next week
  step: {parameter: week, by: 1}      # the request's own week plus one, never the default's
- static: caption
  window: ds_tasks_due_week            # the words for that Dataset's window: "12 - 18 Oct 2026"
- static: link
  to: nav_calendar
  text: This week
  when: {parameter: week, is_not: "0"} # drawn only away from this week
```

`step:` is valid only on a `static: link` that has `to:`, and `by:` is a whole number other than zero. The link's address is the destination's route plus `?week=<offset>`, and a step that lands on this week links to the **plain route**, not to `?week=0`. It is checked at load that the destination page binds a Dataset reading `$week` -- a link moving a parameter nothing reads would draw and change nothing. `window:` takes a Dataset id and writes the text itself (so `text:`/`from:` beside it are refused): the Dataset must close a `date` window the way `group: date` requires, and the words are read from the same two bounds the day sections are drawn from, so the two cannot disagree. `when: {parameter: week, is: N}` / `is_not: N` is the first **request-scoped** condition: it needs no record and is valid on any node except inside a dimension row's or a day heading's template (which stand for a group, and refuse every `when:`), `N` is compared as a whole number of weeks, and `role:` and `parameter:` together are refused. A node it would hide is still validated at load.

#### Links

**`static: link` — a link to one of the Application's own screens.** Write `to:` with a navigation item id and
nothing else:

```yaml
- static: link
  to: nav_approval_inbox
```

The route is read from that item's `route:` and the words default to its `label:`, so renaming either in
`navigation:` moves every page that links to it. Rules, all load errors:

- `to:` is required on a `link` and valid on nothing else;
- `href:` is not a property a page may write -- a route is declared once, in `navigation:` (001 #3, #8);
- the id must be an item in **the same Application's** `navigation:`, including one in a hidden group (the list
  is read before `hidden_nav_groups` filtering, as `rendering.routeByID` reads it);
- `text:` may be written when the link should say something other than the item's label.

**A link to a record — `from: {href: record}`.** Inside the item template of a records-bound `Collection`, a
link takes its words from a Projection role and its address from the one reserved word `record`:

```yaml
- static: link
  from:
    text: title
    href: record
```

`record` is the runtime's own route to that record (`/machines/<Machine>/records/<id>`, the full detail page),
so the page types no route and no Machine id. It is a reserved word and **not** a `card_fields` role: a role says
what a Machine declares about its records, and every Machine would otherwise have to declare a "link" to be
listed on a page. Rules, all load errors:

- `href` may be taken from `record` only, never from a Projection role, so a page cannot turn a text Field into
  an address;
- `record` is valid for nothing but a link's `href` (not as `text:`, not on another node);
- a link has one destination: `to:`, `list_of:` or `from: {href: record}`, never two of them and never a typed `href:`;
- a record link has no menu label to default its text to, so `text` must come from a role (or be written).

**A link to a Machine's list — `list_of:`.** A Machine no navigation item points at still has the runtime's own list
page (`/machines/<id>`, where its records are listed and created). Name it by a Dataset that reads the Machine:

```yaml
- static: link
  list_of: ds_recent_documents
  text: All documents
```

The Dataset is the declared handle on the Machine, so the page types no route and no Machine id. Rules, all load
errors: the Dataset must exist in **this Workspace**; `text:` is required (the Machine has no menu label to default
to, which is why this form exists beside `to:`); `list_of:` is valid on a `link` and nothing else, never beside `to:`
or `from: {href: record}`, and never with a typed `href:`.

A link is an address, not a grant: the page lists only the records its Dataset selects (`$current_user` fails
closed), and following the link still goes through that route's own authorization. Not available: a link to a
record's sub-screen (`/review`, `/edit`), which would need a second reserved word and a case that asks for it.

```yaml
- component: Collection
  gap: tight
  binding: {dataset: ds_recent_documents, rows: records}
  empty: No documents yet.
  children:
    - layout: row
      children:
        - static: paragraph
          from: {text: title}
        - component: StatusBadge
          tone: info
          from: {label: status}
```

```yaml
- id: nav_documents_by_status
  label: By Status
  title: Documents by status
  description: How many documents sit in each status.
  route: /pages/nav_documents_by_status
  page:
    layout: stack
    gap: default
    children:
      - layout: grid
        gap: default
        mobile: 2
        columns: 4
        children:
          - component: Metric
            binding: {dataset: ds_document_by_status, measure: msr_total, rows: dimension}
```

#### Components

**`component: Tag`** draws a name as a pill with a colour dot: `label` is required, `color` is
optional and, when written, must be one of the palette (`blue`, `purple`, `amber`, `slate`, `emerald`, `cyan`,
`rose`). A colour outside it is a load error; there is no hex value and no class. The dot is decoration, so the
label is always what names the tag. It takes written text, or -- inside a records-bound `Collection` -- a
record's own label and colour (below); the boards, calendar and record detail keep drawing theirs from their
Machines.

```yaml
- component: Tag
  label: Urgent
  color: amber
```

**`component: Callout`** draws one message in a box tinted by its tone: `text` and `tone` are both
required, and `tone` is one of `info`, `good`, `bad`, `warn`. `neutral` and `muted` are label tones, not message
tones, so they are load errors. The tone also decides the live-region role: `bad` is `role="alert"`, and the other
three are `role="status"`. A page never chooses the role, and never writes a class or a title. The fill, ink, corner
and size follow the Workspace's `theme:` (`tone`, `radius.control`, `text.body`). The account screens use it in Go.
No installed page declares one yet, because no declared screen shows a message today.

```yaml
- component: Callout
  text: Nothing waits for your review today.
  tone: info
```

**`component: EmptyState`** draws what a list says when it holds nothing: one message in a dashed box. `text`
is its only input, it is required, and a blank one is a load error (a dashed box with no words says nothing). A page never
writes a class, an icon, a title or an action. The corner, edge, fill, size and ink follow the Workspace's `theme:`
(`radius.surface`, `border.control`, `background.raised`, `text.body`, `ink.secondary`). The Approval Inbox and Groups
screens use it in Go. **It is `stable` since decision E-1: a layout's `empty:` (what a page says when
everything it holds was hidden, My Tasks) lowers to this card**, because that is a whole region of the page. **A `Collection`'s
`empty:` is not what draws it** (E-2, rule: no): it stays a plain `static: message`, since Calendar uses `empty: "—"` as a per-day-cell
marker where a card would be wrong. A page cannot show an EmptyState *only when a list is empty*: it draws whenever it is
declared, and `when:` tests a record's own role or the request's `week` parameter, never whether a Dataset lists anything.
Declare a `component: EmptyState` yourself only for a message that is always true of the page.

```yaml
- component: EmptyState
  text: Reports build overnight, so there is nothing to show before the first run.
```

**`component: Disclosure`** is a panel that opens on a click to show what is under its `summary`. `summary` is
required and a blank one is a load error; the `body` slot holds the children, which may be any node (a `Form`, text, a
list). It is a native `<details>`, so it opens and closes with no script and no request, and a page writes no `open`,
`class`, `id` or `hx-*`. The surface, the summary's size, weight and ink follow the Workspace's `theme:`. **It is
`experimental`**: Groups and Members draw it in Go ("+ New group", "+ Invite member"), and no installed page declares one.
It declares `toggle`, the first Component action that is not a write; popovers and menus (native `popovertarget`, no script) are the next candidate, and modal dialogs (which need `showModal()`
script) wait on a declaration for that; none is covered.

```yaml
- component: Disclosure
  summary: + New label
  children:
    - component: Form
      # ... a bound Form, as under "Form" above
```

**`component: IconTile`** is one icon on an Application's tint, in a small square: the face of an Application in a list. `icon` is a
name of the closed icon set (the same names a navigation item's `icon:` takes, plus the chrome's: `sparkle`, `settings`, ...) and is
required; `color` is `blue`, `emerald`, `amber` or `slate` (slate when left out); `size` is required and one of `compact` (24px, in a
menu row), `inline` (32px, a card in the launcher), `sheet` (36px) and `lead` (40px, a list row that is the screen's subject); `state:
draft` draws the dashed outline of something nobody has published and `state: assistant` the assistant's own pale-indigo tile (a tile in a state takes no `color`). It is decoration and carries no name: draw the Application's name
beside it. A bad name is a load error, and so is any property that is not one of those four. Both `icon` and `color` may be read from a
record with `from: {icon: icon, color: tint}` (the `icon` and `tint` card roles, which a runtime Machine such as Workspace Home's
`mch_home_application` fills from the Application's own `icon:` and `color:`).

```yaml
- component: IconTile
  size: lead
  from: { icon: icon, color: tint }
```

**`component: Avatar`** is a person's initials in a circle. All four inputs are required: `initials` (one to three letters you
write, never derived), `label` (the person's name or email, which becomes the `aria-label` and the hover `title`, because two
letters are not a name), `size` (`inline` beside other content in a row, `lead` to head a detail screen, `compact` in the footer
of a dense card) and `presence` (`present`, or `pending` for someone who has only been invited, drawn with a dashed ring). A blank
label is a load error, and so is any property that is not one of the four. The circle's fill, ink and size follow the Workspace's
`theme:`. **It is `experimental`**: the members, assignee and app-shell screens draw it in Go, and no installed page declares one.

```yaml
- component: Avatar
  initials: AP
  label: Ana Putri
  size: inline
  presence: present
```

**`component: Popover`** is a floating panel that opens under a trigger and holds a short form or a short list of actions.
`label` is the trigger's words and is required; a trigger that is a glyph ("…") needs a `title`, its accessible name. Three closed
inputs choose what the hand-drawn ones differed in: `trigger` (`secondary`, an outlined button, or `filled`, the strong ink as a fill),
`align` (`start` opens toward the right from the trigger's left edge, `end` toward the left from its right edge) and `density`
(`compact` for a menu of rows, `regular` for a form). The `body` slot holds the children. It is the browser's own `popover` (compact) or
modal `<dialog>` (regular): it opens and closes with no request, and a page writes no `open`, `class` or `hx-*`. **`experimental`**: the record page's menu and the
board header's "New" form draw it in Go, and no installed page declares one. It is not the app shell's menus, a card that expands in place,
or a modal dialog.

A `density: compact` Popover is a menu: a tap outside, Escape or the phone's Back closes it. A `density: regular` one is a
dialog: the rest of the page is dimmed and cannot be used, and only Cancel, the close mark, Escape or Back close it. On a phone
both are a sheet at the bottom of the screen.

```yaml
- component: Popover
  label: Actions
  trigger: secondary
  align: start
  density: compact
  children:
    - static: message
      text: Nothing to do here yet.
```

#### Tables

**`component: Table`** is a records table: a header row from the columns you declare and one row per record.

```yaml
- component: Table
  label: All tickets          # the table's accessible name: required
  empty: No tickets yet.      # said in place of a header over nothing
  columns:
    - { header: Ticket, from: title, href: record }   # the cell links to the record's own page
    - { header: Status, from: status }                # a status role is drawn as a badge
    - { header: Due, from: date, align: end }         # align: start (default) or end
  binding: { dataset: ds_tickets, rows: records }
```

Each column shows exactly one of two things. `from:` is a role the bound Dataset's Machine projects with `card_fields:` (`title`,
`status`, `date`, `person`, ...) or a derived role (`created:label`, `date:label`, `group:label`); the loader refuses a role the
Machine does not declare or cannot derive, the way it does for a Collection's item. **`field:` names one Field of the
Machine by id**, so a list shows as many columns as the screen needs (a contract's number, party, category and value side by side):

```yaml
  columns:
    - { header: Contract no., field: fld_contract_no, href: record }
    - { header: Category, field: fld_category }           # a relation: the related record's label, never its id
    - { header: Contract value, field: fld_value, align: end }   # money grouped: 180,000,000
    - { header: Payment, field: fld_payment_status }       # a status: a badge toned from status_categories
```

**A Table that reads like the designs.**

```yaml
- component: Table                       # a Dimension's rows: one per category
  label: Contracts by category
  columns:
    - { header: Category, from: "row:label", total_label: Total }
    - { header: Kind, from: "row:fld_cat_kind" }                    # a Field of the category record itself
    - { header: Instalments, from: "measure:msr_terms_paid", of: msr_terms, total: sum }
    - { header: Contract value, from: "measure:msr_value", align: end, total: sum }
  binding: { dataset: ds_contracts_by_category, rows: dimension }
- component: Table                       # records, with a total row
  label: Contracts
  columns:
    - { header: Contract no., field: fld_contract_no, href: record, total: count, total_label: contracts }
    - { header: Instalments, field: fld_terms_paid, of: fld_terms }       # "1/3" with a bar
    - { header: Payment plan, related: rel_term_plans }                    # the first plan: its name and status
```

- **`rows: dimension`** on a Table: columns read `row:label`, `measure:<id>`, and (for a Dimension over a relation)
  `row:<field>`, a Field of the related record.
- **`of:`** draws a fraction with a bar ("1/3"): beside `field:` it names the Field it is over, beside `from: measure:<a>` the
  Measure `b`.
- **`total: sum`** or **`total: count`** puts a column in the total row, **added up from the rows shown** -- so a search or a
  chip narrows the total with the list, and a Dimension's total is its rows'. `sum` writes the figure as the cells do ("Rp",
  grouping); beside `of:` it adds both ("9/36"). `total_label:` words it (alone, it is a label: "Total"). A list its
  Dataset's bound cut has no total row.
- **`related: rel_x`** shows the first record a Dataset's Relation found for the row (named by its title, else its first
  Field of its own words, never an id) and its status in its tone.
- **`cell:`** makes a column's cell a **template drawn once per record**, the way a Collection's item is,
  instead of one value the column names. Anything a record template may hold goes in it -- a Tag per label with `each: tags`, an
  Avatar, a StatusBadge toned by a derived role, the completion `Toggle` -- under the same grammar (`from:`, `each:`, `when:`), so
  there is no second vocabulary for cells. A column shows exactly one of `from:`, `field:`, `related:` or `cell:`.
  **`empty:`** (beside `cell:`) is what the cell says when its template draws nothing for a record (no label, no date, nobody
  assigned: "—", "no list"); several nodes (three labels) lie in a row. **`hide_header: true`** keeps the header's words for a screen
  reader and draws none of them (the circle's column). Not on a Dimension's rows.

  ```yaml
  - component: Table                       # a Task Table: circle, title, list, labels, due date, assignee
    label: Tasks
    framed: true
    binding: { dataset: ds_task_table, rows: records }
    columns:
      - header: Complete
        hide_header: true
        cell: { component: Toggle, from: { describes: title }, binding: { write: transition } }
      - { header: Task, from: title, href: record }
      - header: Label
        empty: "—"
        cell: { component: Tag, each: tags, from: { label: title, color: color } }
      - header: Due
        empty: "—"
        cell: { component: StatusBadge, from: { label: "date:label", tone: "date:tone" } }
      - header: Assignee
        empty: "—"
        cell: { component: Avatar, size: compact, presence: present, from: { initials: "person:initials", label: person } }
  ```

- **`component: Toggle`** is a record's completion circle: a ring while open, a filled check once finished, `aria-pressed` for the
  state. It takes only `from: {describes: <role>}` (the record's name, its accessible name) and `binding: {write: transition}`;
  which Field it writes and the value are the Machine's `completion:`, written the *other* way from where the record stands, so one
  declaration serves both directions. It is not drawn for a record or a viewer the move is not allowed on, and needs a Machine that
  declares `completion:` **whose Field is the Machine's `status` Field** (the circle reads its state from one and writes the other, so
  two Fields are refused at load). A record with no name is announced as "Mark complete" rather than with an empty pair of marks.
  A checklist row and a board card draw the same circle. **The AI assistant has no slot for a Table's `cell:`, `empty:`,
  `hide_header:` or the Toggle** -- its `page:` is a fixed set of shapes (`UnwritableByTheAssistant`'s `page` entry names that), so
  these are written by hand until the assistant grows page vocabulary.
- **`person:initials`** is a derived role (beside `date:label`, `group:label`): the initials of the record's `person`, empty when
  nobody is named, and a node that reads an empty derived role is not drawn -- so an unassigned task draws no circle of "?".
- **A paragraph may take a tone**: `static: paragraph` with `from: {text: "date:label", tone: "date:tone"}` is the date's words in
  that tone's ink with no badge around them (the Table's Due: an open task past its day in red, a finished one in green). A tone that
  is none of the known ones is the neutral ink, as a badge's is.
- **A Dataset may sort by the related record's column**: `sort: [{field: fld_list, by: sort_order}]` orders the tasks by their
  List's own position, which no id order can say (the Table lists in the board's order); `field:` must be a reference Field and `by:` one of the
  record columns a plain sort may name (`sort_order`, `created_at`, `updated_at`). Add `{field: fld_list, by: created_at}` after it so lists
  with the same position keep the order they were made in, as the board's columns do. A record whose reference names nothing -- or names a record of another Workspace -- sorts last, ascending or descending (`NULLS LAST`). **Every declared `sort:` ends on the record's id**, so rows that tie on every key come back in one order and a `limit:` cuts in the same place each time.
- **`under: fld_x`** beside `field:` draws a second line in the cell, smaller: another Field of the same record
  (`{header: Instalment, field: fld_term_title, under: fld_contract_ref}` -- the "Dimas Prayoga — Week 2" over
  "CTR/K/031"). Nothing in it leaves the cell as it was. **`from: "row:number"`** shows the row's place, 1 first (the
  "#").
- A row action may read a Field by id in `when:` -- `when: {role: "field:fld_plans", is: "0"}` draws "Create plan" only
  where an instalment has none.
- **Money and days:** a `money` Field may declare **`currency: IDR`** ("Rp 180,000,000"; also USD, EUR, GBP, SGD, MYR, AUD,
  JPY), and every date reads "02 Nov 2026". The derived role **`date:relative`** says the date against today ("12 days late",
  "today", "in 5 days").
- **Chips over named views:** a FilterChips bound with `rows: total` lists `options:` (`overdue=Overdue` lines) and counts
  each with `counts: {all: msr_unpaid, overdue: msr_overdue}`; the list's Dataset says what each view selects with
  **`if_param: view=overdue`** on a comparison (applied only when the request's `view` is `overdue`). A conditional comparison
sits in `all:`, compares a literal or a `$today` day, and never the viewer, a request parameter or the record's id (each would
turn a scope off when the view is not chosen); it does not count as a `viewer_scoped:` scope. A Measure that counts a view is
written beside it by hand: keep the two the same.

**A Table's `children:` are its row actions**: a template drawn once per record in a last, unnamed column --
an Edit (`Popover` holding a `Form` with `binding: {write: update}`), a Delete (`Button` with `binding: {write: delete}`),
a transition -- each drawn only where that record's own rules let this viewer, exactly as inside a Collection's item:

```yaml
  children:
    - component: Popover
      label: Edit
      title: Edit contract
      trigger: secondary
      align: end
      density: regular
      children:
        - component: Form
          submit: Save
          binding: { write: update }
    - component: Button
      label: Delete
      variant: danger
      confirm: Delete this contract?
      binding: { write: delete }
```

The cell is the Field's value as the record's own page shows it. A relation or person Field is resolved for the listed records only,
in one statement per related Machine. A Field the Machine does not have, and a `group` Field, are refused at load. **A status cell,
by role or by Field, takes the tone `status_categories:` gives its option** (neutral without), the same tone the generic list and the
record's own page draw; `from: {label: status, tone: "status:tone"}` gives a Collection's `StatusBadge` that tone too. `href: record` is the only address a
cell may take and makes it a link to the record's own page. There are up to twelve columns. The cells are produced for you, so a Table's cells are produced from its columns
(its `children:` are its row actions, below), and `headers` and `aligns` are never written. A Table is bound with `rows: records`,
or with `rows: dimension` for one row per group (`row:label`, `measure:<id>`). It reads `limit:` as a
window and claims nothing about completeness -- unless it says **`complete: true`** (as a Collection may): then a list
the bound cut says so under its rows, with the count it was cut from ("Showing the first 100 of 340"), which costs one count only
when the bound bit. **`framed: true`** draws the table on a surface, the bordered card the designs put a list in. **`density: compact|regular|roomy`** sets how close the rows sit; **`group_by: fld_x`** folds the rows into groups by the Field's value, in the order values first appear, each group a fold open to begin with and headed by its name and how many rows it holds (the Dataset's Machine must project the Field, as for a column); **`row_tone: date:tone|status:tone`** gives each row the wash of the tone its record already has (a task whose day has passed is red) -- a rule of colour is the Machine's own meaning, not a second one on the page, so the Machine needs the card_fields role it is derived from. The page never writes `groups` or `rowtones`; lowering does. **`stable`**: the
Helpdesk's All tickets page declares one.

#### People of one record

**People of one record (`membership:`).** A Machine whose records have people of their own (a house, a project) names the
Field that holds their Group and the Field that holds who manages them:

```yaml
membership: { group: fld_team, manager: fld_owner }
access:
  read:
    - { group: fld_team }
    - { person: fld_owner }
```

When a record is made, the manager is whoever the form named, else the creator, and a Group named after the record is made
holding that person. A Group the form names is kept only when the creator belongs to it or is a Workspace admin. Such a team
is offered in group pickers only to its own members and to admins. `group:` names a `group` Field that is not required,
`manager:` a `person` Field. It does not by itself restrict who sees the record: that is `access:`.

On an existing record only an admin changes the group Field, and only the current manager or an admin changes the manager.
A screen of a view group whose scope is such a Machine shows **Members** beside the record's name: the manager and the
team, for whoever may see the record. The manager and admins may remove a person from a team the runtime made; the people
of any other Group are changed in the Workspace's Groups.

On the same screen the manager or an admin adds a person by email, to a team the runtime made. Nobody is added directly:
the address gets an invitation naming the record, and its owner joins on confirming with their password, whether or not
they already have an account or are in the Workspace. Until then they are listed as **Invited**, to the manager only, who
may resend or cancel. An existing member keeps their roles. When the owning Application declares `roles:`,
`membership:` also names the one a newcomer is given (`role: member`). An account an admin deactivated is not let back in
this way. It has no assistant slot yet.

The team also decides **who may be named** on that record and on the records its `access: {from}` chain reaches it from: a
`person` Field takes only its manager or a team member. A picker offers the people the viewer shares some record with, and
the write is judged against the one record's team, so a name outside it is refused. A value already stored is kept, also
after that person has left. An admin may name anyone.
