# Actions, permissions and rules

Part of the [writing guide](../writing-guide.md).

## 8. Actions and Permissions — read this before you assume something works

This is the section most likely to trip up an agent generating metadata for a new business
process, because CRUD's genuine flexibility makes it tempting to assume behavior is equally
open-ended. It is not, and the runtime's own source says so explicitly.

**The runtime realizes exactly four Actions: `decide`, `create`, `edit` and `delete`.**
`internal/domain.KnownActions` is a closed map holding those four and nothing else. Declaring a
Permission with any other `action:` value fails metadata validation outright ("action %q is not an
action this runtime realizes"). There is no way to declare a brand-new Action — "Submit,"
"Publish," "Cancel," anything — purely in YAML. Doing that requires real Go code: a new entry in
`internal/domain.KnownActions`, a new handler, and whatever business logic that Action performs.
This is the one place "no per-model code required" (the very first line of this guide) does not
hold.

Of those four, **only `decide` is bound to specific Machines**; `create`, `edit` and `delete`
gate the generic create/update/delete routes and work on any Machine (see "What a Permission
*can* do today" below). This paragraph read "exactly one Action" earlier — wrong since
`edit`/`delete` were generalized, and contradicted three paragraphs further down in
this same section. `create` was added later the same day: it had been left out because a
record-scoped rule needs a record and creation has none, which stopped being the whole story once
a Permission could gate on a role, and had meanwhile left creation as the one write path in this
runtime with no authorization check of any kind on any Machine.

**And `decide` itself is hardcoded to one specific pair of Machines**, by explicit design, not
oversight — `internal/action/decide.go`'s own comment: *"This is hardcoded to
mch_document/mch_approval_step's own field ids, not a generic [mechanism]."* The
`POST /machines/{machineID}/records/{id}/decide` route exists for any Machine id path-wise, but
the handler does nothing for any Machine other than Document Approval's own Approval Step.
Declaring `permissions: - action: decide` on your own new Machine does not give it an approval
workflow — it declares a Permission the runtime cannot actually invoke for that Machine.

**Naming your own Machine `mch_approval_step` does not borrow that engine either**, and since
it does not break anything by trying: the handler asks `action.IsStep`, which checks
which *Application* claims the Machine (`domain.Machine.ApplicationID`) as well as its id, so
another Workspace's own Machine of the same name is simply not Document Approval's. It used to
compare the bare id, which was sound only while ids were unique across the whole process — see
CLAUDE.md's "One manifest per Workspace" and
`internal/conformance.TestNoBareMachineIDIdentityChecks`.

**What a Permission *can* do today:** gate `decide` (still one real Machine pair only), or gate
`edit`/`delete` on the generic update/delete routes — **for any Machine, not just
`mch_approval_step`** (generalized, once `edit`/`delete` proved they needed the exact
same record-scoped shape `decide` already had) — record-scoped to a `person`/`relation` field on
that same record:

```yaml
permissions:
  - id: prm_decide_own_step   # mch_approval_step only -- decide is still hardcoded to it, see above
    action: decide
    actor_field: fld_assignee
  - id: prm_edit_own_step     # any Machine: only the record's own fld_assignee may edit/delete it
    action: edit
    actor_field: fld_assignee
  - id: prm_delete_own_step
    action: delete
    actor_field: fld_assignee
```

`actor_field` must name a field on the same Machine that is itself a reference (`person` or
`relation`) — a Permission whose actor can never be resolved would silently protect nothing.
`edit`/`delete` are enforced both server-side (`allowsRecordEdit`/`deleteAllowed`,
`internal/web/record.go`, and the JSON `/api` twins) and client-side (Edit/Delete buttons hide
themselves when `authorization.AllowsAction` would refuse them, the same way `decide`'s own
Approve/Reject buttons already did) — declaring the Permission is enough; no handler code is
needed for a new Machine the way `decide` still requires.

**A Permission can also gate on an Application role** (`roles:`, added). The acting
person must hold at least one of the named roles in the Application that claims this Machine:

```yaml
permissions:
  - id: prm_decide_own_step
    action: decide
    roles: [approver, submitter]   # hold EITHER role...
    actor_field: fld_assignee      # ...AND be the person this record names
```

Three rules worth knowing before you write one:

- **Roles within one Permission are alternatives; Permissions on one Action are requirements.**
  The example above passes for someone holding `approver` *or* `submitter`. Splitting them into
  two Permissions would mean holding *both*, which is almost never what you want.
- **The words come from that Application's own `roles:` vocabulary** (§2), not a Workspace-wide
  one. A role the claiming Application does not declare fails the load — it could never be held,
  so the Permission would deny everyone while reading like a grant. So does a `roles:` on a
  Machine no Application claims (`mch_user`, `mch_activity`): there is no vocabulary to resolve
  it against.
- **A role held through a Group counts identically to a direct one.** What is checked is the
  member's *effective* roles — their direct assignment plus every role any Group they belong to
  holds there — so granting a role to a Group grants it to everyone in it, with no Document
  touched.

`roles:` alone, with no `actor_field`, is a valid Permission: "anyone holding this role may, on
any record." What is *not* valid is a Permission that names no arm at all — it would gate on
nothing.

**`create` is the one Action where `actor_field` reads differently, and deliberately so.** At
creation there is no stored record, so what gets checked is what the request is *submitting* —
which makes `actor_field` mean "the value you submit for this field must be you":

```yaml
permissions:
  - id: prm_create_own_signature
    action: create
    actor_field: fld_owner      # you may only create a signature that names YOU as its owner
```

That is a rule about the record you may write, not one you may reach, and it is what stops a
record being created in somebody else's name. Before it existed, any member could create a
signature record naming anyone as owner — and `fld_owner` is what selects whose signature gets
composited onto an approved PDF.

**`parent_actor` is the arm that reads a record this one points at**. "Only this Document's submitter
may add a step to it" is a rule about the *parent*, declared on the child:

```yaml
permissions:
  - id: prm_create_step
    action: create
    roles: [approver, submitter]
    parent_actor:
      via: fld_document            # a relation field of THIS Machine; its value is the parent's id
      field: fld_submitted_by      # a person field on the Machine `via` points at
```

The acting person must be the value of `field` on that parent, in addition to every other arm of the same
Permission (it is a requirement like `roles` and `actor_field`, never an alternative to them). At `create` the
parent id is read from what the request submits. Both names are checked at load: `via` must be a relation of
this Machine and `field` a `person` Field of its target. It can only *restrict* — a screen that has not been
taught to read the parent (a hand-written button, a `.templ`) refuses rather than allows, so a missing
button is the symptom of a call site not resolving parents, not of a rule failing open. The generic
create, edit and delete routes resolve parents; the approval engine's own `decide`/`revise` do not yet.

**A Permission can also require a *Workspace* role**, which is a different namespace from an
Application's `roles:`:

```yaml
permissions:
  - id: prm_edit_user_is_admin
    action: edit
    workspace_role: admin       # administering the Workspace, not a role any Application declares
```

`admin` is the only value (`member` would be a rule every member passes and every admin fails).
It is a separate key rather than a word inside `roles:` because the two namespaces genuinely
overlap: an Application may declare `admin` in its own vocabulary — the retired member-role-detail designs.
html` shows exactly that for HR — and a single list would make `roles: [admin, approver]` read as
one alternation across two different meanings.

**Holding `admin` is not a bypass.** It satisfies a Permission that *asks* for it and changes
nothing about any Permission that does not. This is a decision, held by
`internal/conformance.TestWorkspaceAdminIsNotAPermissionBypass` because it is invisible in the
code — there is no bypass branch to read, so nothing would otherwise mark its absence as
deliberate. An administrator who can approve a document they are not an approver of is the audit
hole an approval flow exists to close.

**What every Machine gets for free regardless, with no Permission declared at all:** any
authenticated member of the Workspace can create, edit, and delete its records through the
generic routes — declaring no Permission means unrestricted, not "nobody can." There is still no
per-Field permission (see "What this can't do yet" below), and record creation has no Permission
of its own yet (there is no existing record to match an `actor_field` against at that point).

## 8.0. `append_only`: a Machine whose records are never changed

```yaml
append_only: true
```

A Machine-level key, not a Permission: every update and delete refuses, for everyone, including a
Workspace admin. Records can still be created — that is what the runtime itself does for an audit
trail.

It is a Machine property rather than a Permission because a Permission answers "which actor may",
and here the answer is that there is no such actor. Saying it as a Permission would mean naming a
role nobody can hold, which is a rule that reads as a grant and denies everyone — a shape this
runtime refuses at load elsewhere. Declaring `append_only` alongside an `edit` or `delete`
Permission is therefore a load-time error: one of the two can never fire.

`mch_activity` is the whole of it today. Earlier it declared nothing, which in this
runtime means unrestricted — so any member could edit the summary of an approval they did not
make, or delete the row recording it, through the ordinary CRUD screens.

## 8.1. Transitions: which moves of a status Field exist, and who performs them

A `status` Field lists its legal *values* (§3). `transitions:` lists the legal *moves* between
them, and which Action is allowed to make each one:

```yaml
transitions:
  - id: trn_step_approve
    name: Approve            # what this move is called in the business -- required
    field: fld_decision      # a status Field on this Machine
    from: pending            # both must be options that Field declares
    to: approved
    action: decide           # one of decide/edit/delete, or omitted (see below)
```

**A board grouped by such a Field offers only the moves declared.** Out of where a card is, for this viewer: the card's "Move to"
list shows every other value disabled, and while the card is dragged (or lifted with the keyboard) each list it cannot go to is
greyed, dashed and says "Can't move here". A completion circle whose move is not declared is off on a board
card, and not drawn on a Table or a Calendar. The route refuses the same moves whatever the screen shows.

**Opt-in, per Field.** A status Field that no transition mentions still moves freely — declaring
the state model of one Field does not freeze the others. But once a Field *is* mentioned, every
move of it must be declared, or the write is refused (`422`).

**Omitting `action:` means "the runtime performs this itself."** That is not the same as leaving
the edge out. `mch_document`'s `fld_status` is derived — an Event rolls it up from the Document's
own Approval Steps — so all six of its edges declare no action, which is what refuses a person
setting the status by hand through the ordinary edit form while leaving the rollup free to write
it. Leaving those edges undeclared instead would make the rollup's own result look like an
undeclared move.

**Naming a different Action than the route performing the write refuses it.** `action: decide`
above is why an Approval Step's decision cannot be changed through the generic edit form: the
edit route realizes `edit`, and this edge is reserved for `decide`. Before transitions existed
this was one hand-written Go rule naming this exact Machine and Field.

**Who may take an edge: `roles:` and `actor_field:`.** An edge performed by `edit` may say who takes it,
using the same two arms a Permission has:

```yaml
transitions:
  - { id: trn_approve, name: Setujui, field: fld_status, from: diajukan, to: disetujui, action: edit,
      roles: [manajer], actor_field: fld_manager }
  - { id: trn_cancel, name: Batalkan, field: fld_status, from: diajukan, to: dibatalkan, action: edit,
      actor_field: fld_employee }
```

`roles:` are Application roles, any one of which suffices and each of which the Application must declare.
`actor_field:` is a person Field of this Machine: only the person the record names in it may take the edge (a record
whose field is empty can be taken by no one on that edge). Both together must both hold. A Permission on `edit` still
decides who may edit the record at all; the edge's arms narrow that for one move, so a manager can edit a leave
request without being able to cancel it. The key is refused on an edge whose `action:` is not `edit`, because only the
generic update route enforces it. A page's `transition` Button is drawn only for a viewer who passes it, and the
assistant can write both keys on a new status move (it cannot change them on an existing move).

**Nothing may leave a value with no outgoing edge.** The two edges above both start at `pending`
and none leaves `approved` or `rejected`, so a decision is final — and the Review screen reads
the same declaration to decide whether to draw the Approve/Reject bar at all, rather than
comparing against the literal `pending`.

The **Authorization Matrix** (`/authorization-matrix`, Workspace admins) draws every one of these
declarations in two sections — what the Workspace decides, then one block per Application — so
"what may this role do here" is a page rather than a walk through every Machine's `permissions:`
block. It renders the
same declarations the server enforces and has no permission model of its own. **Read it after
writing a `permissions:` block**: an action nobody governs and an action everybody is granted look
identical in a YAML file and are labelled differently there.

## 8.2. Declaring `roles:` also closes the Application

An Application that declares a `roles:` vocabulary (§2) is **gated on holding one of them**:
someone with no role there cannot open a single one of its screens, reading included. An
Application that declares none stays fully open, because requiring a role nobody can hold would
deny everyone.

That is not a separate key — it falls out of the vocabulary existing
(`internal/web.requireApplicationAccess`). It is worth knowing before you add `roles:` to an
Application that did not have them: the moment you do, every existing member without an assigned
role loses access to it.

It is coarse on purpose. There is no `read` Action in this runtime, so what can be said is "in or
out of this Application", never "may see Documents but not Approval Steps". The finer shape
(upstream's per-role `can_read`) is in `ROADMAP.md`, unbuilt.

## 9. Constraints: simple cross-record rules

A Constraint blocks a field transition while a related record matches a condition. The entire
comparison vocabulary is `equals` / `not_equals` against a literal value
(`internal/expression.KnownOps`) — deliberately small, not a general expression language, and
there is no `and`/`or` combinator. Real shipped example: don't let a Project become `done` while
it still has open Tasks.

```yaml
constraints:
  - id: cst_component_archived_no_open_bugs
    on: fld_status
    when_equals: archived
    block_if:
      related_machine: mch_bug
      related_field: fld_component
      condition:
        field: fld_status
        op: not_equals
        value: done
```

Read as: when `fld_status` is being set to `archived`, block the write if any `mch_bug` record
whose `fld_component` points back at this record has a `fld_status` that is `not_equals` `done`.

Validated at two levels: within one file (`on` names a real field; if that field is `status`
typed, `when_equals` must be one of its own declared `options:`), and once the whole Application
is loaded (`block_if.related_machine` must be a real Machine; `block_if.related_field` must be a
field on *that* Machine, and it must itself be a `relation` pointing back at *this* Machine — a
condition can only identify related records through a real reverse link, never a guess).

## 10. Events: declarative post-write triggers

An Event fires a runtime Service after a field's value changes on a successful update —
`006-runtime-model.md`'s Behavioral Model chain, `Event → Action → Permission/Constraint →
Service/Data operation → State change`, realized for the first time (until then this
shape only existed as hand-written Go, repeated at every call site that needed it). Real shipped
example, `metadata/task.yaml` — log an Activity row whenever a Task's own status changes:

```yaml
events:
  - id: evt_task_status_changed
    on: fld_status
    then:
      service: log_activity
      summary: "\"{fld_title}\" moved from {old} to {new}"
      summary_override_when: done
      summary_override: "\"{fld_title}\" completed"
```

Read as: whenever `fld_status`'s new value differs from its old one, run `log_activity` with
`summary` filled in — unless the new value equals `summary_override_when`, in which case
`summary_override` is used instead. `{old}`/`{new}` are the triggering field's own before/after
values; any other `{field_id}` in braces is that field's current (post-write) value. This
placeholder substitution is deliberately not a general templating language — the same minimalism
`internal/expression`'s `equals`/`not_equals` vocabulary already established for Constraint.

A placeholder for a `relation` Field reads as the related record's own title — its Machine's
`card_fields:` `title` role — not its id, so `on: fld_list` with `moved from {old} to {new}` logs
"moved from Backlog to Pre-production" (`mch_task`'s `evt_task_list_changed`). A record that no longer
resolves, or a Machine with no `title` role, falls back to the stored id; an unset relation reads "no value".

Two things this is *not*: leaving `when_equals` off (the field above doesn't set one) means "any
change fires it" — unlike Constraint, where `when_equals` is required, because a Constraint gates
one specific transition while an Event merely observes one. And `summary_override`/
`summary_override_when` support **at most one** override, not arbitrary per-value branching —
if your wording needs more than "a default, and one exception," that's not expressible here yet.

The Services are a closed set (`internal/registry.Services`: `log_activity`, `send_notification`,
`rollup_parent_status`, `composite_signed_document`, `set_field`, `copy_records`) — the same discipline `action:` uses for
Permission.
There is no way to declare a new Service purely in YAML, the same limit §8 already describes for
Action.

An event is stamped with the Application that claims its Machine (`fld_application_id` on
`mch_activity`), so a feed can declare
`where: { field: fld_application_id, op: equals, value: $parameters.application }` and show only the
Application the request is in. A Machine no Application claims logs without one, and such an event
appears in no feed.

**A second, mutually exclusive Event shape fires on record creation instead of a field change** —
`on_create: true` in place of `on:`/`when_equals:`. Real shipped example, `metadata/task.yaml`:

```yaml
events:
  - id: evt_task_created
    on_create: true
    then:
      service: log_activity
      summary: "\"{fld_title}\" created"
```

Fires once, unconditionally, the moment the record exists — there's no prior value to compare
against, so `when_equals` is rejected on an `on_create` Event (and `on`/`on_create` are mutually
exclusive: declaring both fails validation). `{old}`/`{new}` are meaningless here too; only
`{field_id}` placeholders make sense in an `on_create` Event's own `summary`. This generalized
what used to be `internal/web`'s own hardcoded `logRecordCreated` (a `switch machine.ID` over
`mch_document`/`mch_task`/`mch_project`) — three real cases already living as one Go switch
statement before this shape existed, not a speculative addition.

A third shape fires on the passage of time rather than a write — `schedule:` in place of
`on`/`on_create`, evaluated periodically (`internal/execution.RunScheduledEvents`, on a ticker,
not inside a request) against every record of the declaring Machine:

```yaml
events:
  - id: evt_document_overdue_notify
    schedule:
      date_field: fld_due_date
      when: overdue
      guard_field: fld_status
      guard_equals: in_review
    then:
      service: send_notification
      recipient_field: fld_submitted_by
      preference_key: sla_breach
      summary: "Your submitted document is overdue for approval"
```

`date_field` must be a real `date` Field; `when` is closed vocabulary (only `overdue` exists
today); `guard_field`/`guard_equals` are optional but must be set together, and generalize
`on`/`when_equals`'s own field-equality shape rather than inventing a second one — "overdue AND
still in_review" is declarative, not a special case for one Machine. This closed the shape's own
long-standing note that it was "the one deferred shape, waiting on their own second real case"
(the SLA-breach reminder, replacing `internal/composition`'s own read-triggered
`logSLABreaches`).

**A second guard, `unless:`.** `schedule: { ..., unless: { field: fld_x, equals: v } }` skips the
record while Field `fld_x` holds `v`. Point it at an inherited Field (`compute: {parent: fld_via.fld_y}`) and it is a
condition on the record's parent: an instalment is flagged overdue unless its contract is cancelled
(`mch_contract_term`: `fld_contract_status` inherits the contract's status; the three overdue Events say
`unless: {field: fld_contract_status, equals: Cancelled}`). `field` must be a Field of the Machine and `equals` one of
its options. It has no assistant slot yet: the assistant writes `guard_field` guards only.

**The other polarity, and writing a Field on a schedule.** `guard_not_equals` is the guard
turned round ("overdue and NOT resolved"); declare one of `guard_equals`/`guard_not_equals`. The
`set_field` Service writes one option into a status Field of the record when a schedule fires —
escalation:

```yaml
  - id: evt_ticket_overdue_log            # the scheduler fires once per record; this line is its marker
    schedule: { date_field: fld_due, when: overdue, guard_field: fld_status, guard_not_equals: resolved }
    then: { service: log_activity, summary: "Ticket past its SLA: {fld_title}" }
  - id: evt_ticket_escalate
    schedule: { date_field: fld_due, when: overdue, guard_field: fld_status, guard_not_equals: resolved }
    then: { service: set_field, target_field: fld_priority, value: urgent }
```

`set_field` is valid only on a `schedule:` Event (on a write it would re-enter that write's own events),
its `target_field` must be a status Field and `value` one of its options. A record already holding the
value is left alone; a move the Machine's `transitions:` refuse is skipped (the runtime performs it, so
it needs an edge declared with no `action:`). After the write, the record's field-change Events run, so a
notification declared on that Field fires as for a person's edit. Keep `{fld_*}` placeholders in the
marker's summary to Fields `set_field` does not write, or the marker changes and the Event fires again.

**A new record that starts with rows from a template (`copy_records`).** "An activity started from a guide begins with the
guide's steps":

```yaml
events:
  - id: evt_activity_from_guide
    on_create: true
    then:
      service: copy_records
      copy:
        from: mch_guide_step      # the template rows
        where: fld_guide          # those whose fld_guide ...
        equals: fld_guide         # ... is the new record's fld_guide
        into: mch_step            # become rows of this Machine
        via: fld_activity         # pointing at the new record
        fields: { fld_text: fld_text, fld_when: fld_when }   # into's Field: from's Field
```

Only `on_create`. The rows are written together or not at all, just after the record itself, and are the record's own from
then on: editing the template later leaves them. A new record with an empty `equals` Field gets none. Checked when it loads:
both matching relations point at the same Machine, `via` points back, each copied pair is of one type (and the same options),
and every required Field of `into` is filled. The runtime writes the rows itself: the rules a form is judged by are not
applied to them. A template of more than 200 rows is not copied at all, and the rule's run history says so. It has no assistant
slot yet.
