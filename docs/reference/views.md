# Views and cards

Part of the [writing guide](../writing-guide.md).

## 6. Views: table or board

The default, with no `views:` block at all, is a flat table. Two ways to get a board instead:

**Fixed columns, grouped by a `status` field's own options:**

```yaml
views:
  - id: vw_bug_status_board
    name: By status
    type: board
    group_by: fld_status
```

**Dynamic, reorderable columns, grouped by a `relation` to another Machine** (the real shipped
shape — Task's board groups by its own List, and Lists are ordinary records someone can rename or
reorder, not a hardcoded enum):

```yaml
# mch_list -- an ordinary Machine, its own records ARE the board's columns
id: mch_list
name: List
fields:
  - id: fld_name
    name: Name
    type: text
    required: true
```

```yaml
# mch_bug -- boards by relation, not by status
views:
  - id: vw_bug_board
    name: Board
    type: board
    group_by: fld_list   # a `relation` field on this Machine, pointing at mch_list
```

A Machine declares its arrangements under `views:`, each with an `id` (`vw_...`, unique within the
Machine), a `name` (what a viewer reads when choosing between them) and a `type`. A screen selects
one with `?view=vw_bug_board`; leaving it off renders the first declared; an id the Machine does
not declare is a 404, not a silent fallback. A Machine declaring no `views:` at all renders one
plain table, exactly as before `views:` existed.

`type` must be one of `table`, `board` or `cards` (`internal/domain.KnownViewKinds`). `group_by` is
meaningful only on a `board`, must name a real field on the same Machine, and is *rejected* on any
other type rather than ignored — a declaration the runtime silently drops reads as though it were
working. `cards` requires its Machine to declare `card_fields` (§7.1), since a cards view over no
projection would render empty cards forever.

**What a `board` View draws.** Not the generic Machine page: a heading, a
"N cards · grouped by <Field name>" summary computed from the records and `group_by`, the View switcher,
a "New <machine name>" button, and one column per group with a count, a card per record and an "Add a
card" composer that pre-fills the column's group. A record with no group lands in an automatic "Other"
column. The heading is the `title:`/`label:` of the navigation item whose route is `/machines/<id>`, so
rename the screen in the Application's `navigation:`, not in Go. A card shows what `card_fields` declares:
`title`, a `date` pill and a `person` avatar (initials) — declare `{ field: fld_assignee, role: person }`
to get the avatar. A Machine that declares `type: table` beside the board gets the segmented Board/Table
switcher; the switcher's look changed for **every** Machine with more than one View.

**A board speaks of its records by the Machine's own name.** "3 tasks", "Add task", "Task title" and "Tasks with
no list land here." are the Machine's `name:` lower-cased with an s -- nothing is typed; a name that does not take an s says "entrys", so give the Machine
one that does. The column for records with no list is drawn as the board's leftover: dashed, on the page's ground, with no composer and no menu. Columns
are 162px wide, so seven fit a 1180px page. A board that is one screen of a **view group** makes a task started from "New task" or from a column's
composer belong to the project that is showing (the group's scope value is a hidden input / the form's starting value).

**A column menu and an "add list" tile are declared on the View, for a board whose columns are records of another Machine** (a List):

```yaml
views:
  - id: vw_task_board
    name: Board
    type: board
    group_by: fld_list                 # a relation: each column is one record of mch_list
    column_actions: [rename, move, delete]   # the "..." menu of a column; each is the List Machine's own generic record route
    add_column:                        # the dashed tile at the end of the board, for the place lists are made
      to: nav_board_settings           # a navigation item (never a route) of an Application that installs this Machine
      label: Add list
      note: Lists are shared by every project in this workspace.
```

`rename` writes the List's label Field (the `edit` Permission), `move` moves it one place earlier or later in its Machine's order -- which *is* the order of
the columns -- (`edit`; the first column has no "Move left", the last no "Move right"), `delete` removes it after a question that says what becomes of what is in the list ("Delete this list? Its 3 tasks move to Other. This cannot be undone."; where
the board's relation declares `on_parent_delete: restrict`: "It can only be deleted while no tasks are in it."). Each is offered only where the List Machine's own
Permissions let the viewer -- resolved the way the routes resolve them, parents included -- and the menu asks the record routes to answer with a refresh
(`X-Answer-With-Refresh`, put on the menu by `hx-headers`); every other caller keeps the empty answer its own `hx-target` acts on. A refusal's reason is the
shell's one notice. A name of only spaces is refused by the Data Plane like an empty one (a required text), and a long one wraps in its column.
The loader refuses `column_actions`/`add_column` on a board whose `group_by` is not a relation, an action it does not know, and an `add_column.to` that is not
a navigation item of the Application. **The AI assistant has no slot for either key** (`registry.Capabilities` says why: a generated board groups by a status
Field's options, which are not records).

**A calendar of weeks and months.** The window is `$week`..`$week+6` or, new, `$month`..`$month_end` (the first and last
day of the month `?month=N` selects, N whole months from the one holding today; no offsets, a month's length is not a number of days); `?range=week|month`
chooses the grain and a request that sends neither, or nonsense, is the week. A page tests it with `when: {parameter: range, is: month}` (also `week` and
`month` as whole numbers), steps it with `step: {parameter: month, by: 1}` and, so a step or a "This month" link stays a month, `set: {range: month}` on the
link (the one parameter a link sets, from a closed set). `component: SegmentedControl` with `query: range` is the Week | Month switch (its state is the
request's; the other parameters, the project among them, stay in each link). A grouped Collection takes `binding: {group: date, fill: weeks}` to draw
whole Monday-to-Sunday weeks around the window (the added days are quiet, show their date alone -- they were not asked what is due -- take no drop, and are not drawn on a phone) and `moves: true` to make each card the viewer may
edit draggable to another day -- a drop, or Space then the arrows then Space on its title, writes the record's own date Field through the generic patch
route (a named script exception, below; after a keyboard move the page reloads and the moved card has focus again). A date Field holds a day, `YYYY-MM-DD`: the Data Plane refuses any other value on a create, an update or a drag (an update judges only a date it *changes*: a record that already holds a value from before the rule can still have its other Fields edited, and the date cleared or corrected), and a record whose stored date is no day of the window (a value from before that check) is left out of the days and counted in one notice under the grid, which also says when the Dataset's `limit:` cut the window and from which day cards may be missing. Its heading template reads `bucket:label`, or the parts `bucket:day` ("Mon"), `bucket:date` ("05 Oct"),
`bucket:number` ("5"). A `static: link` may be `variant: quiet` (the secondary ink, picked for a finished record with `when:`), `variant: plain` (the strong ink, the accent only on hover -- what a list of records is read for, a Table's first column or a calendar card's title; a column of blue links reads as a column of actions), `variant: chip` (the bordered pill of a filter chip, for suggestions that each start something; best inside a Collection with `inline: true`), `icon:` with no `variant:` (the mark -- `settings` today, plus the two chevrons -- before the link's words, as the gear of "Workspace settings"; with a button variant the mark still replaces the words), `variant: row` (`plain`'s ink, and the link's hit area is the whole row around it -- the nearest positioned ancestor, which a divided Collection's item is -- so a list of things that each open is one target a row and what else the row holds is not a second one; Workspace Home's Applications), a `layout: row` may declare `tracks:` (one word for each child, in order -- `fill` takes what is left and may shrink, `fit` is as wide as what it holds, `field` is a fixed column for one short labelled value, `badge` a fixed column whose content sits at its end; the two fixed ones are fixed from `sm` up; on a phone declare `wrap: nowrap` -- the row stays one line and the badge keeps its own width; `columns` takes `tracks:` too, so a name and its `field` set in `columns` sit side by side from `sm` up and stack on a phone, the role under the name -- so the rows of a list share their columns; a child a `when:` hides still holds its column, so the next one does not slide left, and a count that is not the children's is a load error) and `mark: chevron` (the disclosure chevron after its last child: the row opens something), and may be `wrap: nowrap` (its children stay on one line, so a circle keeps its place beside a title that wraps within its own column -- the calendar card), a `layout: panel` may be `density: compact` (the small 10px-by-8px card a calendar day and a board column hold, the meta size for its words; the board's own card reads the same recipe) or, as a button, carry
`icon: chevron-left|chevron-right` in place of its words (the words stay its accessible name). The properties lowering alone produces -- a section's
`outside`, `dropField`, `dropValue` and a stack's `move` -- are never written.

**Moving a card from the keyboard:** Space on a focused card lifts it, the arrow keys choose the list and the place, Space drops it and
Esc puts it back; the board's status line says where it is going. It ends in the very PATCH a drop sends, so there is one contract. It is part of the board's
drag script in `machine.templ` (see "Script is the exception").
**A mouse drag is drawn as PM01b shows it:** the card under the pointer is a tilted copy with a shadow (the browser draws a picture of the
element, so the script hands it a copy that has both), the place it came from collapses to a dashed "moving…" gap, the list it is over shows its count going
up ("4 → 5"), is ringed, and gets the green bar where the card will land, and the board's status line says "Moving “…” from A to B, as the first card.
Release to drop, Esc cancels." -- the same line the keyboard move writes. Nothing is moved in the page until the PATCH answers.

**With a finger, hold then drag.** A card held still for a third of a second lifts; a finger that moves sooner is scrolling. Near the left or right
edge the board scrolls under the card, near the top or bottom the page does. The lists, the ring, the bar and the count are drawn as for a mouse, but the
status line is not: a line appearing above the board would move the lists from under the finger. A card let go where it was lifted writes nothing.

**Moving a card needs nothing declared.** Anyone who may edit a record can drag its card to another column or
place in the same one, or use the pencil's *Move to list* / *Position*; both write the `group_by` Field and the
card's order (`sort_order`). Nothing can be moved into the automatic "Other" column — it has no value to write.
The same move is offered as a **Move…** panel in the ⋯ menu of the record's own page, with nothing more to declare:
any Machine that has a `board` View gets it, and it writes through that View. That page also draws a breadcrumb
(the Machine's heading, linking to the board, then the card's list) from the same View.

The menu's **Copy…** is just as undeclared: any Machine with a `title` card role, a `create` Permission the actor
passes, and that is neither `append_only` nor cast in a workflow role gets it. It names the copy (default
"<title> (copy)"), writes it through the same create pipeline as `POST /machines/{id}/records` (defaults, computed
Fields, stamps, the Permission, validation, `on_create` events) and opens it. Computed, stamped and `file` Fields are
not carried over, and neither are child records (checklist, comments, attachments).

Write the `name` yourself; don't expect the type to supply it. `table`/`cards` is the runtime
engine's own vocabulary, and a string the user reads is the Application author's to write — the
same separation `name:` already has on a Machine and on a Field.

## 7. SLA badges

A `date` field can be flagged for SLA rendering — it then shows as `OVERDUE` or "N day(s) left"
instead of a plain date, anywhere that field is displayed:

```yaml
sla_field: fld_due_date
```

`sla_field` must name a real field on the same Machine, and that field must be `type: date` —
validated the same way as `group_by`. This is fully generic: any Machine can declare it, not just
the one that happens to ship with it today.

Note where it sits: at the top level of the Machine, **not** inside a View. It describes how this
Machine's records look *wherever* they appear, and the record detail page selects no View at all —
putting it on one arrangement would have forced an arbitrary pick. The same reasoning applies to
`card_fields` below.

## 7.05. Completion — which status value means "finished"

```yaml
completion: { field: fld_status, done: done }
```

`field` must be a `status` Field of this Machine and `done` one of its `options:` — both checked at
load. Nothing else in a Machine says which status is terminal (the last option is a convention, and
a Machine may list `archived` after `done`), so a screen that wants to draw a record as finished reads
this. Today that is a board card's date pill (grey ahead, red once past, green with a check when
finished — a finished card is never overdue) and its **completion circle**: hovering a card shows a
circle that writes `done` into `field`, and on a finished card writes it back to the Field's `default:`
(its first option when it declares none), so give the Field a `default` that means "not started". The
circle and the quick-edit pencil appear only for someone the Machine's `edit` Permission allows. Optional: a Machine that declares none simply has no
finished records. Like `sla_field`, it sits at the top level of the Machine, not inside a View.

## 7.06. Card tags — the chips on a board card

```yaml
# on mch_task
card_tags: { machine: mch_card_label, via: fld_task, tag: fld_label }
```

`machine` is the join Machine (one record per task–label pairing), `via` the reference Field on it that
points back at this Machine, and `tag` the reference Field that names the label. All three are checked at
load, across Machines, so a `via` that does not point back or a tag Machine with no name fails to start
instead of drawing a board with no chips.

What a chip looks like is declared **on the tag Machine**, once, in its own `card_fields`:

```yaml
# on mch_label
card_fields:
  - { field: fld_name, role: title }
  - { field: fld_color, role: color }
```

A `color` Field must be a `status` Field whose `options:` are all in the closed palette
(`blue, purple, amber, slate, emerald, cyan, rose`) — you choose a name, never a colour value, so a label
reads the same on every board. Only a `board` View draws chips; the optional block costs nothing when absent.

## 7.1. Card fields — what a record shows when it renders as a card

```yaml
card_fields:
  - { field: fld_document_type, role: status }
  - { field: fld_status, role: status }
  - { field: fld_due_date, role: date }
```

Each entry names one of this Machine's own Fields plus the semantic **role** it renders as —
`title`, `person`, `money`, `status`, `date`, `color`, `file`, `comment` or `container` (`internal/domain.KnownCardFieldRoles`; `container` on a `relation` Field naming the record this one sits inside, a Task's Project, drawn by that record's own title; `color` only on a tag Machine, see 7.06; `file` on a `file` Field of a child Machine, which draws it as an attachments list; `comment` on a `long_text` Field of a child Machine that also has a `stamp: current_user` person Field, which draws the Machine as the record's "Comments and activity" feed — copy `metadata/comment.yaml`). The
renderer picks markup by role, not by the Field's storage type, so the same declaration works
whether the underlying Field is plain text or a relation.

This is what a `type: cards` View renders, and what `internal/composition.ProjectCardFields`
resolves for a composed card. Changing a row here changes what every card shows with no Go touched
— which is the whole point, and the reason a cards View is refused on a Machine that declares none.
