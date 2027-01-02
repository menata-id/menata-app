# Records and fields

Part of the [writing guide](../writing-guide.md).

## 2. The manifest: a Workspace file plus one file per Application

A Workspace manifest (`metadata/workspaces/<slug>.yaml`) declares the **Workspace** — the Machines it owns and the navigation that belongs to no
single Application — and then names one file per Application:

```yaml
# Which Workspace this installs into, by slug. Not an id: the `ws_...` id is generated when a
# Workspace is created through the UI, so nobody can write it into a file by hand.
workspace: default

# This Workspace's own Machines. A path under <slug>/ is its own copy, made when an Application
# was installed into it; a path outside is one of the three runtime-level Machines every Workspace
# shares (the user Machine, the activity log, notifications).
machines:
  - default/component.yaml
  - default/bug.yaml
  - ../user.yaml

# Navigation belonging to no single Application.
navigation:
  - id: nav_home
    label: Home
    route: /home
    priority: 0

applications:
  - default/applications/bug-tracker.yaml
```

```yaml
# applications/bug-tracker.yaml
id: app_bug_tracker
name: Bug Tracker
description: Track and triage defects.
icon: bolt
color: amber

# Machines this Application claims, by id -- selected from the Workspace's own set above, never
# file paths. A Machine may be claimed by at most one Application; shared ones (the user Machine,
# an activity log) are claimed by none and stay Workspace-level.
machines:
  - mch_bug
  - mch_component

# The Machine whose record count this Application's card on Workspace Home reports.
summary_machine: mch_bug

# This Application's own role vocabulary. Optional -- declare none and the Application simply
# offers no role select. Roles caption the Members list and are what a Permission's `roles:` arm
# names (see section 8); a member holds them directly or through a Group, and either grants
# identically.
roles:
  - triager
  - reporter

navigation:
  - id: nav_bugs
    label: Bugs
    route: /machines/mch_bug
    priority: 1
    home_card: true
```

**Machines are Workspace-level, declared once *per Workspace*.** Several Applications inside one
Workspace genuinely share a Machine (the user Machine is every Application's identity), so
ownership per Application would load the same file twice and produce two Machine objects with one
id. An Application *selects* from its Workspace's set by id.

**Across Workspaces, the same name is free.** Installing an Application copies it into
`metadata/workspaces/<slug>/`, so name your Machines after your own business without checking what
anyone else called theirs -- two Workspaces may each hold an `mch_document` meaning entirely
different things, and either may edit its own copy without touching the other's. Inside one
Workspace an id is still unique, and the runtime tells same-named Machines apart by which
Application claims them (`domain.Machine.ApplicationID`), never by the id alone.

An Application's `id` matches `^app_[a-z][a-z0-9_]*$`. Each entry in `machines:` is a path to a
Machine file, and each entry in `applications:` a path to an Application file, both resolved
relative to the manifest's own directory — order in `machines:` doesn't affect behavior, but
keeping it alphabetical or grouped by Application area helps a human (or an agent) scanning the file. Order in `applications:` *is* the
order the launcher and Workspace Home list them in.

Two Application-level keys worth knowing before you need them: `show_nav: false` suppresses this
Application's persistent menu chrome without making any of its routes unreachable (they stay
reachable from the launcher and from in-page links), and `home_card: true` on **at most one**
navigation item names where this Application's Workspace Home card links to.

**This section described a single inline `application:` block earlier** — the shape that
existed before Applications became a list. Writing that older shape today fails at
startup with "at least one machine is required / at least one application is required", which
names neither key that actually moved; if you hit that error, this is why.

**Navigation is a real declared list, not free-form:** `id`/`label`/`route` are required
(`route` must start with `/`); `group` is an optional submenu label (a plain string, not a
machine id — items with no `group` render flat, e.g. Home); `priority` orders items within their
group; `badge` is optional and, if present, must be one of the runtime's own known live-count
badges (today, exactly one exists: `approval_inbox_pending` — declaring any other string fails
validation, since a badge nothing renders would silently show nothing). A nav item's `route` is
**not** cross-checked against real routes — most destinations are bespoke `internal/web` handlers,
not generated from a Machine, so a typo in `route` fails silently (a 404 at click time), not at
load time.

**`label` is exactly as much metadata as `route`.** A page rendering its own nav item's title (a
`pageShell(...)` call, an `<h1>`, a card's link text) must read it via `rendering.labelByID(id)`
(`internal/rendering/machine.templ`), never retype the label string, the same discipline
`rendering.routeByID(id)` already holds `route` to (`menata-app/CLAUDE.md`'s "Where a
metadata-derived value belongs"). `internal/conformance.TestRenderingHasNoHardcodedApplicationLabel`
gates every `.templ` file for this — it found nine live violations the first time it ran (every
Page's own title, retyped on a line right next to an already-correct `routeByID` href), which is
the actual failure mode this convention exists to prevent: the two strings are the same
`navigation:` entry, and only one of them was being kept in sync.

**A generic Machine's own page is always reachable at `/machines/{id}`** even with no navigation
entry at all — navigation is a convenience menu, not what makes a Machine's CRUD screens exist.

**What that generic page draws.** The Machine's heading, then its **records** in the selected View, and
below them, for a Workspace admin only, the Machine id and the Fields schema table (plumbing a member does not need).
A `status` cell is a badge, toned from the Machine's `status_categories:` when it declares them (`start`/`active` info,
`attention` warn, `done` good, `stopped` bad) and neutral when it does not, so declaring categories improves every
generic list at no cost. It is still a fallback: an Application whose people work from a queue should declare a `page:`
(section 12.1a) and keep the Machine list as a secondary navigation item. Helpdesk, Accounting, Maintenance and Lending
in Workspace `default` are written that way.

**A create Form does not ask for a governed status that has a default.** If any `transitions:` edge names the
status Field and the Field declares `default:`, a new record starts at that default and leaves it only along the edges, so
the Form omits the select (a borrower cannot apply for a loan that is already `disbursed`). Without a `default:` the
select stays, since nothing else would give the record a status.

## 3. Field types

Each Field declares a `type:`. The full closed set the runtime understands
(`internal/domain.KnownFieldTypes`) — declaring anything else fails validation:

| Type | Use it for | Notes |
|---|---|---|
| `text` | Short free text | Single-line only |
| `long_text` | Free text that keeps its line breaks | A multi-line input; stored as a plain string. No rich text |
| `number` | A numeric value | |
| `boolean` | True/false | Declared and rendered (a checkbox), but no shipped Machine uses one yet |
| `date` | A calendar date | |
| `status` | A closed set of named states | Requires a non-empty `options:` list |
| `person` | "Assigned to a user" | See §4 — implicitly a relation to the built-in user Machine |
| `money` | A figure (an amount of money) | Stored as a plain decimal number, like `number`, and summed, bounded, computed and ordered the same way. **Written everywhere with two decimals and the Workspace's marks** (`number_format:` in its manifest, §12.1): `180,000,000.00` (international, the default) or `180.000.000,00` (`indonesian`). `currency: IDR` puts its symbol before the figure (`Rp 180,000,000.00`). In a form it is typed with those marks (the shell's script groups the thousands as you type -- see "Script is the exception" below) and is sent and stored as the plain decimal |
| `relation` | A reference to another Machine's record | Requires `machine:` naming the target |
| `file` | An uploaded file | The stored value is a storage key, not the raw file |

A full Bug Machine using several of these:

```yaml
id: mch_bug
name: Bug
fields:
  - id: fld_title
    name: Title
    type: text
    required: true
  - id: fld_status
    name: Status
    type: status
    required: true
    options: [todo, in_progress, done]
    default: todo
  - id: fld_severity
    name: Severity
    type: status
    required: true
    options: [low, medium, high]
    default: medium
  - id: fld_assignee
    name: Assignee
    type: person
  - id: fld_component
    name: Component
    type: relation
    machine: mch_component
  - id: fld_due_date
    name: Due Date
    type: date
```

Validation you'll actually hit while authoring: a `status` field with an empty `options:` list
fails to load; a `relation` field whose `machine:` isn't a valid-looking Machine id fails to load;
once the whole Application loads, a `relation`/`person` field whose target Machine doesn't
actually exist in the manifest's own `machines:` list also fails (a single Machine file can't check
this on its own — it's checked once every file is loaded).

### 3.0. A limit on a total: `ensure:`

A Machine may bound the total of a number Field over its own records, per group:

```yaml
ensure:
  - id: ens_no_negative_stock      # starts with ens_
    sum_of: fld_delta              # a number or money Field of this Machine, added up
    per: fld_item                  # records sharing this Field's value are totalled together
    at_least: 0                    # and/or at_most; zero is a real bound
    reason: Stok tidak boleh negatif.
```

Every create and edit through the generic routes (the form route and the JSON route) is judged as the total it would leave:
an edit replaces the record's stored self, only the group the write touches is read, and a record naming no group is outside
every bound. `per` is a text, status, person or relation Field (never the summed one, never a date or a number), at least one
bound is required and `at_least` may not exceed `at_most`. A Machine the runtime writes itself or a workflow engine's screens
write is refused, since they would skip the check. A `constraints:` block relates two Machines; this is the one-Machine total
it cannot say. **Atomic:** the check and the write run in one transaction holding a lock on each group the write touches, so two simultaneous
writes to one group queue and the second reads what the first committed. The assistant writes new limits and cannot change or remove one.

### 3.0a. An edge that creates a schedule of records: `generates:`

```yaml
transitions:
  - id: trn_disburse
    name: Disburse
    field: fld_status
    from: approved
    to: disbursed
    action: edit
    roles: [loan officer]
    generates:
      machine: mch_installment     # the Machine whose records are created
      count_field: fld_months      # a number Field of THIS record: how many (a whole number, 1 to 120)
      link_field: fld_loan         # a relation Field of the new Machine pointing back at this record
      due_field: fld_due_date      # a date Field: the i-th row is due i x due_every_days from the day the edge is taken
      due_every_days: 30
      amount_field: fld_amount     # a number Field of the new Machine
      amount_from: fld_amount      # a number Field of THIS record, split evenly; the last row takes the rounding remainder
```

The edge writes the status move and, after it, the rows, each running its own create Events. The target Machine's create
Permission is not asked: the edge is the authority. Everything that could make the schedule unwritable refuses the *move*
before anything is written (a count that is not a whole number, an amount that is not a number, a row the target Machine would
refuse), and an edge never generates twice for one record (409). The loader checks both Machines: the link must be a relation
back to this one, the due Field a date, the amount a number, and the target may declare no other required Field without a
default (the runtime could not fill it). Only an `action: edit` edge may declare it. The assistant writes it too: on a new machine or added to
an installed one, never changed, and a rule naming another machine is checked against the machines of the change and the ones
already installed before anything is published. The move and its rows are one transaction: a row that cannot be written
takes the move down with it, and two writers cannot both find no schedule and write one. The rows' create Events run after the commit.

### 3.0b. An edge that waits until its lines add up: `balanced:`

```yaml
transitions:
  - id: trn_post_entry
    name: Post
    field: fld_status
    from: draft
    to: posted
    action: edit
    roles: [supervisor]
    balanced:
      of: mch_line            # the Machine whose records are totalled
      via: fld_entry          # a relation Field of that Machine pointing back at THIS record
      debit: fld_debit        # two different number Fields of that Machine
      credit: fld_credit
      reason: Debit and credit of this entry do not balance.
```

Before the status moves, the records of `of` that point at this record are read and their debit and credit totals must be
equal to the cent. Nothing to total (no lines, or only zeros) is refused too, since posting nothing is almost always a
mistake, and the refusal names both totals ("debit 500.00, credit 400.00"). A blank or non-number counts as zero. The check
sits with the other write guards, so the form, single-field and JSON routes all apply it, and only a write that takes this
edge reads anything. The loader checks the edge is an `action: edit` one, the target Machine is a Workspace Machine written
by the generic screens, `via` is a relation back to this Machine, and the two totals are different number Fields.
Pair it with `frozen_when:` on the lines (`via` the entry, `equals` the posted status) and a posted entry stays as it was
balanced. The assistant writes it too, checked the same way, never changed once written. The posting and any write to its lines
(add, change, remove) take the same lock inside a transaction, so a line added at that very moment waits for the
posting or is read by it. Stated limit: the lock is per entry and per process database, not a row lock on the lines themselves.

### 3.0c. Computed values: one closed expression

`compute:` takes either the flat `{op, fields}` (an operation over Fields of the record) or **one operation as the key**
with its operands as a list, nested as deep as the value needs:

```yaml
  - { id: fld_net, name: Net, type: money, compute: { subtract: [fld_gross, fld_vat, fld_wht] } }
  - { id: fld_wht, name: WHT, type: money, compute: { round: [{ multiply: [fld_gross, 0.02] }, 0] } }
  # a tick (boolean) that switches 11% on: a boolean operand is 1 ticked, 0 not
  - { id: fld_vat, name: VAT, type: money, compute: { round: [{ multiply: [fld_gross, 0.11, fld_has_vat] }, 2] } }
  # on the contract, from the instalments pointing at it:
  - { id: fld_paid, name: Paid, type: money,
      compute: { sum_children: { machine: mch_contract_term, via: fld_contract, field: fld_gross,
                                 where: { field: fld_term_status, equals: Paid } } } }
  - { id: fld_outstanding, name: Outstanding, type: money, compute: { subtract: [fld_value, fld_paid] } }
  - { id: fld_terms, name: Instalments, type: number, compute: { count_children: { machine: mch_contract_term, via: fld_contract } } }
```

| Operation | Operands | Gives |
|---|---|---|
| `sum` | one or more figures (an empty one counts 0) | a figure |
| `subtract` | two or more: the first less the rest (the first must hold a value) | a figure |
| `multiply`, `min`, `max` | two or more figures | a figure |
| `divide` | exactly two; nothing when the second is 0 | a figure |
| `round` | a figure and, optionally, a literal number of decimals | a figure |
| `add_days`, `add_months` | a date and a figure | a date |
| `sum_children`, `count_children` | `{machine, via, field, where: {field, equals}}`: the records of `machine` whose relation `via` points here | a figure |
| `join` | `{with: " — ", of: [fld_party, fld_term_label]}`: text or status Fields (or `parent:`) written one after another, empty ones skipped | text (on a `text` Field) |
| `ratio` | exactly two figures, part then whole | text, "3/6", and nothing while the whole is 0 (on a `text` Field) |

A **boolean** Field is a figure in an expression, **1 when ticked and 0 when not** (a record that never stored it has no value, like any
operand), so a tick can switch a product on or off; a boolean cannot be locked (`locked_when:`), so a figure it scales is not frozen by a
status the way a typed one is. An operand is a Field id of the record, a number, `{parent: fld_contract.fld_value}` (a Field of the record a relation points
at, which must not be computed itself), or another operation. A computed value may read another computed value of the same
record (it is computed after it); two that read each other are refused, naming the ring. **An aggregate over children is
stored on the parent and recomputed in the same transaction as every write of a child** -- create, edit, delete, a rollup or a
scheduled `set_field` -- so a contract's paid figure never disagrees with its instalments. **When a formula changes, every
stored record is recomputed when the Workspace's metadata loads** (start, reload, publish; decision), and only a
record whose values change is written. `ensure:` may take its bound from the parent too: `at_most: {parent:
fld_contract.fld_value}` (through the relation it groups by, `per:`).

**An inherited Field** is `compute: {parent: fld_contract.fld_category}` and nothing else: the Field takes the
related record's value *as it is*, of whatever type, so it is declared as the Field it takes (the same `type:`, the same
`machine:` for a relation, the same `options:` for a status). It exists so a list of instalments or payment plans can show,
search and filter by what belongs to its contract -- the contract's party, number and category -- with the ordinary
`field:` column, `where:` and FilterSelect, no join:

```yaml
# mch_contract_term
- { id: fld_party,    name: Contracted party, type: text,     compute: { parent: fld_contract.fld_party_name } }
- { id: fld_category, name: Category, type: relation, machine: mch_category, compute: { parent: fld_contract.fld_category } }
# mch_payment_plan: through the instalment, which itself inherits -- two hops
- { id: fld_plan_category, name: Category, type: relation, machine: mch_category, compute: { parent: fld_term.fld_category } }
```

Nobody types it (a typed value is overwritten), it cannot be `required:` or carry a `default:`, and when the contract changes
its instalments follow and, through them, their payment plans (`execution.RecomputeChildren` goes down as well as up -- after a
person's edit, a rollup, a scheduled `set_field`, and a figure the runtime rewrote on a parent; only when a Field the children
read changed). The loader refuses a ring (A.x from B.y while B.y reads A.x) and an inherited Field through a relation to its own
Machine. **Stated limits:** an edit of an instalment and of its contract at the same moment can deadlock on each other's rows
(Postgres aborts one: that request answers 500 and can be repeated); a parent that is deleted leaves its children's inherited
values as they were; a parent edit with thousands of children does one read and one locked write per child that changes.

What it does not do, stated: a value that is not a number (an overflow, a rounding past 10 places) is no value; a figure
stored as text is read as a figure; a month added to the 31st lands on the month's last day, and a count of days or months
must be whole. A record whose computed value changes because a child or a parent changed is **written by the runtime**: its
`locked_when`, `frozen_when` and Events do not judge that write (as they do not judge a rollup). A child written while its
parent is being recomputed waits on the parent's row, so neither write undoes the other. Lowering a contract's value below
what its instalments already add up to is not refused (the bound is judged on a child's write). A Machine may not add up
its own records. Every load recomputes every stored record of a Machine with a computed Field, writing only the ones that
change. The assistant writes the flat shape only (`round`, `sum_children`, `count_children` and `parent:` are written by
hand); an update leaves a tree-shaped compute and a parent bound as they are written.

### 3.0d. A date from a date, and a Field an edge writes from the clock

`compute:` gained a second operation. `op: add_days` is a **date** Field computed as a date Field plus a number Field of days:

```yaml
  - id: fld_following_due
    name: Next due
    type: date
    compute: { op: add_days, fields: [fld_last_done, fld_frequency_days] }   # [a date field, a number field], in that order
```

It is derived on every generic write, empty until both operands hold a value, and never an input (like `sum`). And an edge of
`transitions:` may write Fields from the clock when it is taken:

```yaml
transitions:
  - { id: trn_complete, name: Complete, field: fld_status, from: scheduled, to: done, action: edit,
      roles: [technician], sets: { fld_last_done: today } }
```

`today` is the only source (a closed set); the target must be a `date` Field that is not computed or stamped, and only an edge
with `action: edit` may declare it. The write overrides whatever the form carried, and it happens only when the write takes that
edge, so an edit that leaves the status alone cannot rewrite the date. It runs before computed Fields are derived, which is why
the example above gives the next due date from today. The assistant writes both.

### 3.0e. A record frozen by its parent: `frozen_when:`

```yaml
frozen_when:
  via: fld_period        # a relation Field of this Machine: the record this one sits under
  field: fld_status      # a status Field of the Machine via points at
  equals: closed         # one of its options
```

While the record `via` points at holds that value, a record of this Machine is not edited, not deleted, and none is created
under it (HTTP 409). Moving a record into a frozen parent is an edit and is refused too, and so is moving one out of it (it is
frozen by where it sits now). A parent that no longer exists freezes nothing. It is checked by the generic create, update and
delete routes, so a Machine a workflow engine or the runtime writes itself is refused at load, and `equals` must be one of the
related status Field's own options (a value it can never hold would freeze nothing). The assistant adds it to a new Machine
and to an existing one without it, and never changes or removes one.

### 3.0f. What may change and what may be deleted: `locked_when`, `set_once`, `on_parent_delete`, `deletable_unless`

Some data should be easy to edit and delete row by row; some should rarely change, should not change, or must not be
deleted while something holds. Four declarations say which, and the write routes enforce them:

```yaml
fields:
  - { id: fld_contract_no, name: Contract no., type: text, set_once: true }        # never changes once it has a value
  - { id: fld_gross, name: Gross, type: money,
      locked_when: { field: fld_term_status, equals: Paid } }                      # stays as it was paid
  - { id: fld_contract, name: Contract, type: relation, machine: mch_contract,
      on_parent_delete: restrict }                                                 # the contract stays while this points at it
deletable_unless:
  - { field: fld_term_status, equals: Paid, reason: A paid instalment is the record of a payment. }
```

- `set_once` and `locked_when` (a status Field of the same Machine and one of its options) are judged against the record **as
  stored**: an update that changes the Field is refused (422) with the reason; one that sends it back unchanged is not. Every
  edit form shows a locked Field as text instead of an input. Not on a computed or stamped Field.
- `editable_by: [role, ...]` (the builder's "who may change") names the roles of the Machine's Application that may change
  the Field after it is written; for anyone else the update routes keep the stored value (a change is refused 422 with who may), the
  edit forms show it as text, a Workspace admin is not held back, and a Field that names no one stays open. It is judged against **who
  is asking**, which the other two are not. A role the Application does not declare is a load error; clearing it again through a
  proposal is refused (it would open what was held back). Not on a computed, stamped or numbered Field. Create is not judged: whoever
  may create sets the first value. An edge (`transitions:`) that `sets:` such a Field is a load error, since the edge would be
  refused for everyone without the role. What is written is always the stored spelling of an unchanged value.
- `on_parent_delete: restrict` (a relation Field only) refuses deleting the record it points at while any record points at
  it (409: "cannot be deleted while 3 Instalment record(s) point at it"). `cascade` and `clear` are not built and are refused.
- `deletable_unless` refuses deleting a record while its status Field holds the value, with the reason given.
- A locked Field a whole-record update leaves out **keeps its stored value**; a figure written another way ("54000.00" for
  54000) is no change. A boolean cannot be locked (an unticked box sends nothing).
- These are rules for what a **person** writes through the generic routes. What the runtime writes itself -- an Event's
  `set_field` or rollup, a workflow engine's own screens -- is not judged by them, as it is not judged by `required_when`.
- `optional: true` is refused inside an `any:` group that also holds a required comparison (a search would widen the list
  past it), and on a parameter the runtime sets as a scope (`application`, `id`, `week`). A Table column may not name a
  `file` Field (its value is a storage key).
- **A button is offered only where the route would take the write**: a page's Delete and Edit read the same rules (and
  `frozen_when:`) for the listed records, in one statement per related Machine, so a contract with instalments shows no
  Delete. The routes check again regardless.

### 3.1. Required only under a condition, and a date derived from a status

```yaml
  - id: fld_format
    name: Format
    type: status
    options: [poster, banner_2_1]
  - id: fld_reference_file
    name: Reference file
    type: file
    required_when: { field: fld_format, equals: banner_2_1 }   # refused on any write while this holds and the field is empty
  - id: fld_due
    name: Due date
    type: date
    default_from:                                              # on create, when left empty: today + days
      field: fld_priority
      days: { tinggi: 1, normal: 3, rendah: 7 }
```

`required_when` compares one **status** Field of the same Machine with one of its own options (a value it can never hold
would require nothing, so it is a load error), and cannot sit beside `required:`. `default_from` is for a `date` Field,
reads a status Field's value, and takes only non-negative day counts for options that exist; a value it has no entry for
derives nothing, and a date the submitter chose is kept. It does not combine with `default`, `compute` or `stamp`, and
both are refused on a Machine that a workflow engine's own screens write. The assistant writes both on a NEW field, and
cannot change them on an existing one.

## 4. Relations, `person`, and child collections

`relation` is a single-value reference to another Machine — `fld_component` above renders as a
dropdown of real Components and is validated to actually exist (you can't save a Bug pointing at
a Component that doesn't exist).

`person` is a relation to the built-in user Machine, handled specially by the parser
(`internal/metadata.Parse`): you never write `machine: mch_user` yourself — it's set
automatically the moment a field's `type` is `person`. Anywhere you want "assign this to
someone," use `type: person`, not a hand-wired `relation` to `mch_user`.

Any Machine that another Machine's `relation`/`person` field points at automatically gains a
**child collection** on its own detail page: a Component's detail view lists every Bug whose
`fld_component` points at it, with no extra declaration anywhere.

## 5. Many-to-many: a join Machine, not a new mechanism

There is no `type: multi_relation` or array-of-relations field. Many-to-many is a small,
ordinary Machine with two `relation` fields, one to each side — the real shipped example:

```yaml
id: mch_card_label
name: Card Label
fields:
  - id: fld_task
    name: Task
    type: relation
    machine: mch_task
  - id: fld_label
    name: Label
    type: relation
    machine: mch_label
```

Nothing else is needed. This join Machine shows up as a child collection on **both** `mch_task`'s
and `mch_label`'s own detail pages automatically, by the same rule as §4 — many-to-many is table
stakes composed from Relation and Child Collection, not a third primitive.

## 11. Field defaults

`default:` fills a field when a new record leaves it empty — create only, never re-applied on
update, and never overrides a value actually submitted:

```yaml
- id: fld_status
  type: status
  options: [todo, in_progress, done]
  default: todo
```

Always written as a YAML string, even for a `number` or `boolean` field (e.g. `default: "5"`,
`default: "true"`) — the loader coerces it to the field's real storage type. An invalid default
(not parseable as that type, or not one of a `status` field's own `options:`) fails at metadata
load time, not silently at runtime.

**A value known only when the record is made.** On a `date` field, `$today`, `$today+N` or `$today-N` is a day counted
from today, in the Workspace's or the Application's `timezone`. On a `person` field, `$current_user` is whoever is
signed in. The create form starts at it and the person may change it:

```yaml
- id: fld_date
  type: date
  required: true
  default: $today
- id: fld_due
  type: date
  default: $today+7
- id: fld_owner
  type: person
  default: $current_user
```

**When the person may not change it**, use `stamp:` in place of `default:`: `stamp: today` (a date field) or
`stamp: current_user` (a person field) is written by the runtime on create and is never asked
([grammar](grammar.md)).
