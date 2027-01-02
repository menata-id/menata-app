# Screens: record pages, forms and buttons

Part of the [writing guide](../writing-guide.md).

In this file:

- [One record's page](#one-records-page)
- [Printing and PDF](#printing-and-pdf)
- [A form filled from a document](#a-form-filled-from-a-document)
- [Links into another Application, and what a form asks](#links-into-another-application-and-what-a-form-asks)
- [Page actions and filters](#page-actions-and-filters)
- [Collections: tags, numbering, reordering](#collections-tags-numbering-reordering)
- [Forms that write](#forms-that-write)
- [Buttons that write](#buttons-that-write)
- [Showing a part only sometimes](#showing-a-part-only-sometimes)
- [Pages the runtime owns](#pages-the-runtime-owns)
- [Showing a part only to some viewers](#showing-a-part-only-to-some-viewers)
- [Values derived from a record](#values-derived-from-a-record)
- [Counting related records, and truncation](#counting-related-records-and-truncation)
- [How a list looks](#how-a-list-looks)

### 12.1a (continued): record pages, forms and buttons
#### One record's page

**Every Machine answers for its record page.** Give it a page (`record_of:`), or write `record_page: none` in the Machine's
file when its rows are only edited inside another record's page. The runtime's own page of a record (every Field, at
`/machines/<machine>/records/<id>`) is for Workspace admins: anyone else who opens that address is taken to the designed
page, or, for a row that says `none`, to the designed page of the record it belongs to. Where neither exists, it is still shown.

**One record's page (`record_of:`).** A navigation item with `record_of: mch_contract` and a `page:`
is a contract's own page. The record is `$parameters.id`, which a Dataset selects with the record's own id,
and its children by their relation:

```yaml
- id: ds_contract_one
  select: records
  where: { field: id, op: equals, value: $parameters.id }   # `id` is the record's own id; equals only
  limit: 1
- id: ds_contract_terms
  select: records
  where: { field: fld_contract, op: equals, value: $parameters.id }
  limit: 100
```

A Collection over the first draws the record; inside its item template:

- `from: {text: "field:fld_x"}` reads **any Field by id** (as a Table's `field:` column does), `tone:fld_x` a status
  Field's tone and `steps:fld_x` its steps;
- **`component: Stepper`** with `from: {steps: "steps:fld_status"}` draws the lifecycle (Draft — Active — Closed): steps
  passed done, the current one marked, a `stopped` option shown only when the record is there;
- a Button with `binding: {write: transition, transition: trn_contract_activate}` **takes that declared edge** on its own
  Field, drawn only where the record stands at the edge's `from` and the viewer's roles allow it; its label defaults to the
  edge's name;
- **A move that cannot be taken back asks first.** `confirm: Cancel this contract? A cancelled contract cannot be reopened.` on a transition Button is the sentence a person reads before the request is sent. It is for an edge nothing leads out of (Cancelled, Closed); one that its opposite undoes (Activate) asks nothing, and the loader's gate refuses a question there. Name such an edge for what it does -- **Cancel contract**, never **Cancel**, which a dialog's own Cancel (dismiss) would be mistaken for (a contract was cancelled that way).
- a **Form** with `binding: {write: transition, transition: trn_plan_settle}` takes the edge **with what it asks**: the
  Fields its `to` makes required (`required_when:`), a `file` among them as a file input, in one submit (K02d: proof, then
  Paid);
- a `static: link` with **`pass: {contract: "record:id"}`** carries the record to another page's request
  (`?contract=<id>`): "+ Add instalment".

**Why an edge is not offered.** A Constraint may say **`reason:`** -- "A contract cannot be closed
while any instalment is not yet Paid." -- and a record template reads it as the derived role **`blocked:trn_contract_close`**:
the reason while a Constraint holds that edge back for this record (it stands at the edge's `from`, the viewer's roles allow
it), and nothing otherwise, so a `Callout` reading it (`from: {text: "blocked:trn_contract_close"}`) is drawn only while there is
something to say. The loader refuses a `blocked:` role naming a transition the Machine does not declare, or one no Constraint
holds back with a `reason:`.

An edge is offered only where the route would take it: the record stands at its `from`, the viewer's roles allow it,
and no declared Constraint refuses it ("Close" is not drawn while an instalment is unpaid). An edge whose target makes a
Field required is a **Form**'s, never a Button's (refused at load), and the Form does not ask again for what the record
already holds (a proof uploaded with the plan). The record id in `where: {field: id}` comes from a request parameter only.

**Master and detail on one page.** A list whose row action is a link back to *its own page* with
`pass: {selected: "record:id"}`, and a Collection under it over a Dataset `where: {field: id, op: equals, value:
$parameters.selected}` (`limit: 1`): the list alone shows no detail, and picking a row opens that record's panel below -- its
fields and its edge Form ("Mark as paid", the proof uploaded in the same submit) -- while a pick that is no record opens
nothing. No new key: the pattern is the row action, `pass:` and the request-parameter Dataset.

**A record's history on its page.** A record page also sets `$parameters.machine` and `$parameters.record` to its own record
(never from the query string), so a records `Collection` over `ds_record_activity` lists what happened to it. What is listed
is what the Machine's `log_activity` events wrote.

**How far along a record is.** A text Field computed as `ratio:` of two `count_children:` ("3/6"), given the card role
`progress`, is drawn on the record's board card, and a page shows it as any Field.

**A record page's own values (`$parameters.record.<field>`).** On a `record_of:` page the runtime sets the record's
scalar Fields as request parameters named `record.<field id>` (a file or group Field is left out), and a `select: records` Dataset
reads them like any parameter: `where: {field: fld_contract, op: equals, value: $parameters.record.fld_contract}` is "the records of
this PO's contract" -- the instalments a purchase order lists. The runtime owns the `record.` names: a query string never supplies one
(it is dropped), and no search box, chip or `pass:` may name one. A Field the record holds no value for sets none, so the list is empty.

**A Field of the first related record (`related: rel_x.fld_y`).** Beside `related: rel_x` (the first record's name and status), a
Table column may name one Field of it, shown as words: `{header: Planned, related: "rel_po_term_plans.fld_plan_date"}` -- the planned
date of the payment plan an instalment has, empty where it has none. The Relation is the Dataset's; the Field is the related
Machine's and is not a file, group or reference.

#### Printing and PDF

**Print (`write: print`).** `{component: Button, label: Print, variant: secondary, binding: {write: print}}` opens the browser's print
dialog for the page. It names no Dataset and sends nothing. What is printed is the page: the header, the application menu and every
button are left off the paper (`@media print` in `static/css/input.css`), so a page "shaped for printing" -- a purchase order -- is its
content. A status Field with no value yet has a neutral `tone:`, so a template reading it is drawn. A link drawn as a button (a row's Edit,
"Copy") is a control too and stays off the paper.

**A page as a PDF file (`write: pdf`).** `{component: Button, label: Download PDF, variant: secondary, binding: {write: pdf}}`
downloads the page it is on as a PDF: the runtime draws the same page again for the same viewer -- the same address with `/pdf`
added (`/pages/<nav>/pdf`, `/pages/<nav>/<id>/pdf`), the same query string, so a filtered list prints filtered -- and prints it with a
headless browser (`internal/pdf.Printer`), with the same `@media print` rules as the Print button and an A4 `@page`. Who may open the
page is who may download it; a refusal of the page (403, 404) is the refusal of its PDF. The file is named after the page's first
`<h1>` ("PO/2026/0087" becomes `PO-2026-0087.pdf`), else `page.pdf`. It names no Dataset and takes no `confirm`/`action`. **A host
with no browser draws no button and answers 404 on the route**: set `PDF_BROWSER` to chrome-headless-shell or Chromium, or have one on
`PATH` (`chrome-headless-shell`, `chromium`, `chromium-browser`, `google-chrome`); a path that does not exist is logged at start-up.
Two prints run at a time, each limited to 30 seconds. This is any page's output, not the purchase order's: the second render target
007 §12 and the audit's B5 call for, fed by the page the viewer already has.

**A printed document: `layout: sheet` (a contract's Time Card).** A page whose root is `{layout: sheet, children: [...]}` is
drawn as a sheet of A4 paper: white, fixed black ink, a form's own small type, none of it a Theme role (a document is printed, so a
Workspace's colours and dark mode do not reach it). It takes no property. What goes inside is the usual vocabulary, which the sheet
dresses as a form: a `Table` gets ruled cells and a dark header row, a `static: caption` beside its value (a `layout: row` with
`tracks: field fill`) is the small bold label of a field on paper, a `static: divider` is a ruled line, and a `layout: panel` takes
**`frame:`** -- `box` (a ruled box: the attachment area, the signatures), `well` (the same on a pale fill: a group of blanks such as
Payment information) or `plate` (a box whose first child is a dark title band and whose others sit centred under it: the TIMECARD
number plate). A box inside a box is a blank to fill (dashed); a closing caption in a box is the italic note that names it. `frame:`
means nothing outside a sheet. The application's chrome, the page's own heading and every button stay off the paper (`@media print`),
and the sheet takes the whole A4 page. Print it with the ordinary `write: print` / `write: pdf` Buttons; they sit in the sheet and
leave the paper. **Not yet:** a Table column cannot name its width, a money column keeps its Field's `currency:` symbol and two
decimals, and there is no image node for a scanned card. An installed example: `nav_timecard` of Production Contracts.

#### A form filled from a document

**A form filled from a document (`extract:`).** A create Form can be filled from a PDF or an image that an AI
reads, a person checks, and only then is anything written. It is the same declaration whatever the document is -- a contract, an
invoice, a receipt -- because the questions come from the Fields of the Machine:

```yaml
- component: Form
  submit: Save contract
  binding: { dataset: ds_contracts, write: create }
  extract:
    file: fld_doc                 # the file Field the document is kept in once saved
    read: Read document           # the words on the button that sends the document
    review: needs review          # the words beside a value the reader inferred or could not fit
    instruction: A production contract between a film house and a cast member...   # what the document is (optional)
    fields: [fld_party_name, fld_contract_kind, fld_category, fld_value, fld_start_date]
    rows:                         # child records the document holds several of
      - label: Instalments
        machine: mch_contract_term
        via: fld_contract         # the relation Field of the rows that points at the record being created
        fields: [fld_term_label, fld_due_date, fld_gross, fld_wht]
```

What happens: the page draws a small reader (a file control and the `read:` button) above the form. Sending a document posts it to
`/pages/<nav>/extract`, the reader (Gemini, `GEMINI_API_KEY`) answers a value per listed Field with **where it read it** ("p. 3 ·
art. 5(1)") and whether it **inferred** rather than quoted, and the page opens again with `?proposal=<id>`: the ordinary form, each
control started with the proposed value, the page it was read from under it, the `review:` words beside an inferred or unfit value,
and the proposed rows as one Table of controls per kind -- a heading, one header row (`#`, each Field, `Keep`), a row each with its source under the control, and a total row that adds up the number columns from what was proposed (a tick in `Keep` = kept). A required control the reader left empty carries a `required: fill in` flag beside its label, and every required control is marked `*`. **Nothing is written until Save**, which posts to
`/pages/<nav>/extract/save` and writes the record and every kept row in **one transaction**, each through the Machine's own create
rules (Permissions, validation, numbering, constraints), then runs their on_create Events. A row the Machine refuses refuses the whole
save. The document saved is the one the proposal was read from, never one the request names. A proposal belongs to the person who
asked, on the page that asked, and is saved once.

How a value is held to its control (`domain.Fit`): a number is a number (a reader that wrote "180,000,000" is read as 180000000),
a date is a date (read as `2026-11-02`), a choice is one of the Field's options -- or, for a relation, the label of one of the
related records -- and what does not fit is left empty and flagged, never put in a control that would refuse it. Proposable
Fields are text, long text, number, money, date, status and relation; not person, file, group or boolean. The loader refuses a
`file:` that is not a file Field, a Field the form does not ask for, a `via` that does not point back at the Machine being created, and
a required Field of the rows that the declaration leaves out (a row that could never be saved). One Form per page declares it, on an
Application's page. No `GEMINI_API_KEY` means no reader is drawn and the form stays the ordinary one. Every reading writes an
`AI-EXTRACT` line and a `document_extractions` row, the ledger a usage quota would count; no cap exists yet.
A due date that a document gives only as a period can be asked for as the period's last day, in the `instruction:` (it comes back marked for review); "14 days after signing" is not worked out. A document that yields no value at all (not the kind the form is for) is refused with a message and makes no proposal (log `AI-EXTRACT-EMPTY`). A document reads for a few seconds (3-4 s for seven pages measured against the real model).
**What leaves the host:** the document, the Fields' names and types, the instruction, and -- for a relation Field -- the labels of
the related records (up to 150 of them; a longer list is not sent, and the answer is matched to a record by its label afterwards).
A Workspace may send 60 documents an hour (`MAX_READINGS_PER_HOUR`; a failed attempt counts); the next is refused with 429.

#### Links into another Application, and what a form asks

**A link into another Application (`in:, the "Create payment plan").** `{static: link, to: nav_new_plan,
in: app_instalments_payments, text: Create payment plan}` points at a screen of *another* Application of the same Workspace.
Applications install and remove on their own, so the link is drawn only while that Application is installed here and this viewer
may open it -- otherwise it is simply not there, never a 403. The loader refuses `in:` naming the page's own Application, and,
when the other Application is installed, a screen it does not have or a record page (which needs a record's id). An Application installed under a **renamed id** (the installer renames a colliding Application id) is not found by an `in:`
written for the original id: the link is not drawn, silently -- write the id the Workspace holds. Everything else
about a link (`text:`, `variant:`) is as for an own link; `pass:`/`step:`/`list_of:` do not go with it.

A create Form may take **`values: {fld_contract: $parameters.contract}`**: a Field the request names starts as that value
and is drawn as its words in a hidden input, not offered again. **`then: record`** (a create Form only) opens the record it made
(its record page when it has one). **`starts: {fld_party_name: $parameters.fld_party_name}`** begins a Field with
the request's value but leaves it a control the person may change; with a link's **`pass:`** reading the record's stored value
(**`value:fld_x`**: a relation's record id, a money Field's bare number -- where `field:` is the words a person reads) it is
**Copy**:

A relation fixed this way also narrows the other choices: a select of a Machine that has one relation to the same Machine offers
only that record's own (a note about one house offers that house's activities).

```yaml
- static: link                    # on the contract's page
  to: nav_new_contract
  text: Copy
  pass: { fld_party_name: "value:fld_party_name", fld_category: "value:fld_category", fld_value: "value:fld_value" }
```

```yaml
# nav_new_contract's Form
starts: { fld_party_name: $parameters.fld_party_name, fld_category: $parameters.fld_category, fld_value: $parameters.fld_value }
```

**Which controls a create Form asks for: `fields:`.** Without it a Form asks for every Field its Machine allows a form to
ask for -- not a computed, stamped, numbered, file or group Field, not a governed status that has a default, and **not a Field a
transition writes when it is taken** (`sets:`: an approval date, a payment date -- the runtime's, never typed). A **required**
Field is asked even when a transition also writes it, since a new record has taken no transition yet. `fields: [fld_term,
fld_plan_amount, fld_plan_date]` on the Form narrows that to the named controls, **in that order**. The loader refuses a Field the
form would not ask for anyway, one listed twice, a required Field with no default that the list leaves out (no form could be
submitted), a `values:`/`starts:` naming a Field that is not listed, and an `extract:` proposing one. An ordinary Form that says
nothing is unchanged.

**The same key narrows an edit Form** (`write: update` inside a records template): `fields: [fld_party_name, fld_value]` is
what a person may edit there, in that order. An edit form already leaves out computed, stamped, numbered, file
and governed-status Fields, and a person, relation or group Field unless `fields:` names it; `fields:` also leaves out one a *rollup* writes (a contract's payment status, which the
instalments keep) or one a person should not touch. A Field it leaves out needs no default -- the record holds its value. The loader refuses
an unknown Field and one listed twice. Example Studio's two "Edit contract" forms say it.

A Field is fixed (`values:`) or started (`starts:`), not both. A file Field is read through **`file:fld_doc`** (its name with its
size, "ctr-c-026.pdf · 1.4 MB") and **`filehref:fld_doc`** (the address that serves it), the only roles of a file Field:
`{static: link, from: {text: "file:fld_doc", href: "filehref:fld_doc"}}` draws the Document of design, and nothing when
the record holds no file.
**`{static: picture, from: {src: "filehref:fld_photo", text: "file:fld_photo"}}`** shows the file itself: a PNG or JPEG as
the picture, which opens at full size, and any other file as a link named after it; a record with no file draws nothing, and
the address is never typed. A **create Form** asks for a file when `fields:` names it (`fields: [fld_body, fld_photo]`).
`carries` and `multipart` are lowered and never written. A record page answers 404 for an id that is not a record of its Machine in this Workspace, and the
Application's roles gate it as they gate the list. A status Field may declare **`categories:`** (the same five as
`status_categories:`) when it is not the Machine's lifecycle Field, so a second status (a contract's payment) has tones too.

#### Page actions and filters

**`component: ActionBar`** is a page's primary actions, named as a group. Put it at the root of the page and it
is drawn in the header row, opposite the heading; its links may take `variant: primary` (or `secondary`) to look like a
button while staying a link:

```yaml
- component: ActionBar
  label: Contract actions          # the group's accessible name: required
  children:
    - static: link
      to: nav_new_contract         # a navigation item, usually one with in_menu: false
      text: + New contract
      variant: primary
```

**`component: FilterChips`** and **`component: FilterSelect`** are a list's filters: chips that count what
each would list ("All 9 · Cast 3 · Crew 3"), and a drop-down for a Dimension with too many values to be chips ("All
categories"). Both are bound to an aggregate Dataset's Dimension, so a choice exists for what the data holds and its count
is the database's; both set one query parameter, which the list's Dataset reads with `optional: true` (above):

```yaml
- layout: row
  gap: tight
  children:
    - component: FilterChips
      label: Contract type            # the group's accessible name: required
      query: kind                     # the parameter each chip sets
      all: All                        # the chip that clears it, counting every record
      binding: { dataset: ds_contracts_by_kind, measure: msr_contracts_by_kind, rows: dimension }
    - component: FilterChips          # a second row of one chip: a subset of a Dimension, in your order
      label: Payment
      query: payment
      options: Overdue=Overdue
      binding: { dataset: ds_contracts_by_payment, measure: msr_contracts_by_payment, rows: dimension }
    - component: SearchBox
      label: Search contracts
      query: q
      placeholder: Search name or number
    - component: FilterSelect
      label: Category
      query: category
      all: All categories             # required: a filter you cannot clear is a trap
      binding: { dataset: ds_contracts_by_category, measure: msr_contracts_by_category, rows: dimension }
```

**Every filter keeps the others**: a chip's link, the drop-down's form and the search box carry the request's other
parameters, so choosing "Crew" keeps the words in the search box and a search keeps the chip. A relation Dimension is
named by the related records' titles and sends the id. `chips`, `choices`, `selected` and `keep` are produced from the
binding and the request and are never written.

**`component: SegmentedControl`** is a short row of mutually exclusive choices of the page itself, the selected one
marked. `label` names the group for assistive technology, `query` is the query parameter the choice travels in,
`options` lists `value=Label` pairs (two or more, values unique, no spaces or URL punctuation in a value). **Which one is
showing is the request's, never written**: the choice the request carried under `query` is the selected one (the first
option when it carried none, or something that is no option), and the request's other parameters stay in every link, so choosing
Month leaves the project and the window as they were. A choice is a link to the page's own route with `?query=value`, so you
never type a route. **`stable`**: the Calendar declares one. It is the navigation shape only; a choice held in the page and
switched by script (the Builder design's `radiogroup`) needs `actions` and is not covered.

```yaml
- component: SegmentedControl
  label: Range
  query: range
  options: |-
    week=Week
    month=Month
```

#### Collections: tags, numbering, reordering

**A Tag taken from each record.** As the one template child of a `Collection` bound with
`rows: records`, a Tag takes both inputs from the Machine's `card_fields`: `from: {label: title, color: color}`.
The `color` role is a `status` Field whose options are the palette, so it is the one role a Tag's `color:` may
come from -- `from: {color: title}` is a load error (a title is not a palette entry), and `from: {label: color}`
loads, since `label` accepts any text. The page names no Field and no colour. A record whose stored colour is
not in the palette (data written before the Field was a `status`) still draws, in the neutral slate chip.

```yaml
- component: Collection
  gap: tight
  empty: No labels yet.
  binding: {dataset: ds_board_labels, rows: records}
  children:
    - component: Tag
      from: {label: title, color: color}
```

**A numbered list.** A `Collection` takes `ordered: true` (or `false`; anything else is a
load error). It draws an `<ol>` and a position number before each item -- `1`, `2`, `3` -- counted by the
renderer in the order the Dataset lists its records, so the page writes no number and the numbers can never
disagree with the order. Use it when position is the content, as with a board's columns; a plain list stays a
`<ul>`. The number is hidden from assistive technology because `<ol>` already announces each item's position.

```yaml
- component: Collection
  gap: tight
  ordered: true
  empty: No lists yet.
  binding: {dataset: ds_board_lists, rows: records}
  children:
    - static: link
      from: {text: title, href: record}
```

**A list the viewer reorders.** An ordered, divided Collection may say `reorder: true`: the position numbers become
small badges and each row the viewer may edit gets a grip before them. Dragging the grip onto another row -- or Up and Down
while the grip has focus -- moves that record to the place of the row it was dropped on, through the record's generic move route
(`POST .../move?to=<place>`, the same route `write: move` buttons use with `?direction=`), and the page that comes back is the
proof it saved. The list **is** the Machine's own order, so its Dataset may declare no `where:` and no `sort:` (a gate checks
installed pages), the Collection must be `ordered: true` and `divided: true`, and its item template must draw exactly one node.
`reorder` is consumed by lowering, which writes the per-row routes (`move_routes`, never written by a page). Board Settings' Lists
use it; the grip's script is on the "Script is the exception" list.

#### Forms that write

**A form that creates a record.** A `Form` with
`binding: {dataset: <id>, write: create}` asks for one new record of the Machine that Dataset reads, and submits it
through the runtime's own generic create route (`POST /machines/<id>/records`) -- the same route a Machine's list
page uses, so defaults, computed Fields, stamps, the `create` Permission, validation and `on_create` events all run
exactly as there. The page names **neither the route nor a single Field**: the controls are the Machine's own
askable Fields (text, long text, number, date, checkbox, select with its declared options), in declared order, each
with its label and a `required` mark taken from the Field.

```yaml
- component: Form
  submit: Add label            # the button's words; required
  binding:
    dataset: ds_board_labels   # must be installed in this Workspace; the Machine it reads is the one written
    write: create
```

Things a Form refuses, at load: `write:` with `rows:`/`measure:`, a Dataset that is not installed, `children:` (the
fields are derived, never written), a typed `action:` or `component: Input`, and a Machine whose **required** Field
is one a form cannot ask yet (a reference to another Machine, a group). An *optional* Field of that kind is simply
left out. **Who sees it:** a viewer without the Machine's `create` Permission gets no Form at all (nothing is hidden
by CSS), and the route still refuses a forged post. **When a post is refused** (validation 422, permission 403) the
shell's shared error notice says so and the form keeps what was typed; a success refreshes the page, so the new
record appears in the list beside it. A group Field cannot be asked.
**Installing copies**, so add the Form to your Workspace's own copy of the Application.

**The whole record (`href: details`).** `href: record` opens the page the Application declares for that record (`record_of:`),
so a link on that page itself would lead back to it. `from: {href: details}` opens the runtime's own page instead: every Field,
files, and the history. Where a record has a designed page, this link is drawn for Workspace admins only.

**A form that edits the record beside it.** Inside the item template of a records `Collection`,
a `Form` with `binding: {write: update}` and **no dataset** edits *that item's* record: it starts as the record's
own values and PATCHes the runtime's generic route (`PATCH /machines/<id>/records/<rid>`), so the state model, write
guards, `edit` Permission and events run exactly as on the record's own page. The page names neither the route nor a
Field; the controls are the Machine's own editable Fields, in declared order.

```yaml
- component: Collection
  binding: {dataset: ds_board_lists, rows: records}
  children:
    - layout: stack
      children:
        - static: link
          from: {text: title, href: record}
        - component: Form
          submit: Rename
          binding: {write: update}     # no dataset: the record is the Collection's current one
```

Refused at load: `update` outside a records Collection's item template (there is no record to edit), `update` with a
`dataset:` (it would be a second Collection, a join), and a Machine with nothing an edit form can ask for. **What an
edit form leaves out, and why:** computed, stamped, numbered and file Fields, and a **status that `transitions:`
names** (it moves only along those edges, through the Action that names one). A **boolean** is asked as a switch, which
answers whether ticked or not. A **person, relation or group** Field is asked only when `fields:` names it, as a select of
the members, records or Groups; a value the viewer cannot see stays selected as "(current)", so saving does not clear it.
A status **no** Transition names is an ordinary choice and is asked for as a select of its
options -- a Label's colour is the worked example. The route changes only the Fields the request names. **Who sees it** is decided per record
(`edit` Permission evaluated against that record's values; an append-only Machine is never offered one), the route
still enforces.

#### Buttons that write

**A button that deletes the record beside it.** In the same place, a `Button` with
`binding: {write: delete}` and a written `confirm:` sends `DELETE /machines/<id>/records/<rid>` for *that item's*
record, after the browser has asked the `confirm` sentence. State what will happen in it: a delete with no
consequence named is a load error.

```yaml
        - component: Button
          label: Delete
          variant: secondary
          confirm: Delete this list? This cannot be undone.
          binding: {write: delete}     # no dataset, like update
```

Refused at load: `delete` outside a records Collection's item template, `delete` with a `dataset:`, a Machine that
is append-only, no `confirm`, and a typed `action`, `method`, `name` or `value` (the route and the verb are the
runtime's). **Who sees it** is decided per record (the Machine's `delete` Permission against that record's values,
plus the business-state rule the generic route applies -- an approved Document, a decided step -- so a record that
route would refuse gets no button); the route still enforces, and a refusal shows through the shell's error notice.
A successful delete refreshes the page, so the list is re-read without the record. It is the same route the record's own
page uses, so whatever deleting does to related records happens here too; word `confirm` for that.

**A button that moves the record beside it.** A `Button` with `binding: {write: move}` and
`direction: up` or `direction: down` sends `POST /machines/<id>/records/<rid>/move?direction=<d>` for *that item's*
record. The route finds the neighbour itself, so the page names a direction and nothing else; it asks nothing (a
move is undone by its opposite), so `confirm` is refused.

```yaml
        - component: Button
          label: Move up
          variant: secondary
          direction: up
          binding: {write: move}       # no dataset, like update and delete
```

Refused at load: `move` outside a records Collection's item template, with a `dataset:`, over an append-only
Machine, a `direction` that is not `up`/`down`, a typed `action`, `method`, `name`, `value` or `confirm`, and **a
Collection whose Dataset declares a `where:` or a `sort:`** -- a move changes the Machine's own order
(`sort_order`), and a filtered or re-sorted list shows a neighbour the move would not step over. **Who sees it** is
per record (the `edit` Permission against that record's values), and **there is no Up on the first record and no
Down on the last** -- a button that cannot do anything is not drawn (when `limit:` truncates the list, the last
shown record keeps Down). A successful move refreshes the page; whatever else reads the Machine's order (a board's
columns) follows.

**A button that moves the record's status.** A `Button` with `binding: {write: transition}` and
`becomes: <target>` sends `PATCH /machines/<id>/records/<rid>` for *that item's* record, writing the Machine's
**status Field** (its `card_fields` entry with role `status`) with `<target>`. `becomes` is an option of that Field,
or `$done` / `$reopen`, which read the Machine's own `completion:` (the finished value, and the Field's default or
first option), so the page names neither a Field nor a literal status. The route is the generic edit route, so its
Permission, `transitions:` edges and events are the only rule; a successful move refreshes the page. It asks nothing,
so `confirm` is refused.

```yaml
        - component: Button
          label: Mark done
          variant: secondary
          becomes: $done
          binding: {write: transition}   # no dataset, like update, delete and move
```

A list repeats one label per row, so a screen reader listing the buttons would hear "Mark done" once per task. Add
`from: {describes: title}` (any projected role) and the button's accessible name becomes `Mark done: <the task's
title>` (`aria-label`). It is the only property a transition Button may take from its record, and
`conformance.TestEveryInstalledButtonIsADeclaredRecordWrite` requires it of every installed one. (`delete` and `move`
Buttons do not take it yet; the renderer would draw it, the lowering has not been opened for them.)

```yaml
        - component: Button
          label: Mark done
          variant: secondary
          becomes: $done
          from: {describes: title}
          binding: {write: transition}
```

Refused at load: `transition` outside a records Collection's item template, with a `dataset:`, over an append-only
Machine, over a Machine with no `status` role over a Field that has options, a `becomes` that is not an option, a
`$done`/`$reopen` over a Machine with no `completion:`, and a typed `action`, `method`, `name`, `value` or `confirm`.
**Who sees it** is per record: a button is drawn only where the move is a change the viewer may make -- not toward
the value the record already holds, not where the Machine's declared edges refuse it, not where the viewer's `edit`
Permission does not reach that record. (A Machine with no `transitions:` edges would offer "Reopen" on every status
but the reopen value; say when a node is visible with `when:`, next.)

#### Showing a part only sometimes

**A node that is drawn only for some records.** Any node inside a records Collection's item template
may carry `when: {role: <card_fields role>, is: <value>}` or `is_not: <value>` -- exactly one of the two. The node, and
everything under it, is drawn for the records the test holds for and not for the others. The operand is a literal or
`$done` / `$reopen`, the same two words a transition's `becomes:` takes, read from the Machine's `completion:`.

```yaml
        - component: Button
          label: Reopen
          becomes: $reopen
          when: {role: status, is: $done}     # only on finished tasks
          binding: {write: transition}
```

Refused at load: `when:` anywhere but inside a records Collection's item template, a role the Machine does not project, a
literal that is not an option of the role's Field (when it has options), `$done`/`$reopen` over a Machine with no
`completion:` or over a role other than the completion Field, and both `is` and `is_not` or neither. **What it is not:** one
role and one comparison -- no `and`/`or`, no comparing two roles. It hides a node; it is not a permission --
a Button's own rule (Permission, `transitions:`) still decides whether it is drawn for that viewer.

#### Pages the runtime owns

**A page the runtime owns.** The screens in `domain.RuntimeScreens` (Home, Members, Groups, Notifications...) exist in every Workspace and belong to the runtime, so no manifest lists them. A screen can still have its body declared: a file in `internal/metadata/runtimepages/<nav id>.yaml` names the screen and gives `open_to:` and `page:` (nothing else: its route, label and heading are the screen's, declared once in Go). It is written exactly like any other page, and a Workspace gets it when it declares every Dataset the page binds (the shared notification Machine brings `ds_my_notifications`; a manifest without it has no such page and the route is 404). You do not write one for an Application. Three things it uses that any page may:

- **`from: {href: link}`** on a link in a records template takes the destination from the Machine's `card_fields` role `link` (a text Field holding a route). The runtime hands over only a route inside the app; anything else (`https://...`, `//host`) makes the link plain words.
- **`from: {text: "created:label"}`** is when the record was created, for any Machine.
- **`binding: {dataset: ds_x, write: transition, all: true}`** on a `Button` with `becomes: <option>` moves every record of the Dataset the viewer may move, outside any template. It is drawn only while something would move, and the route applies the same rules as moving each record alone.

**A runtime page may also perform the runtime's own operations and draw its settings navigation.** Three more things only the runtime's own pages use, or that exist for them:

- **`binding: {write: action, action: create_group}`** on a `Form` (it asks what the action asks) or on a `Button` inside a Collection over a runtime source's Machine (`action: delete_group`, with a `confirm:` sentence). Nothing else about the request is written; the closed set of actions is `registry.RuntimeActions`. A Workspace's or an Application's page that names one is a load error.
- **`component: NavList`** with `section: workspace_settings` and `variant: sidebar|page`: the grouped list of the settings screens, one marked as where the viewer is. You write neither the rows nor the label: they come from the runtime screens that declare themselves part of the section. Put the sidebar in `layout: split` with `side: start` and `aside: compact` (220px from `sm` up, not drawn on a phone).
- **`component: Tree`** with `label`, `query`, optional `empty`, `binding: {dataset: ..., rows: records}` and one item template: the records listed under the folders their `title` names (`applications/doc.yaml` sits in `applications`), each folder folding on its own and open to begin with. `query` names the request parameter whose value is the selected record's id (`?path=...`), and that row is marked; the item template reads `from: {text: "title:leaf"}` for the last segment. You write no depth and no selection (lowering derives the outline). **Moving rows:** a record that holds the card roles `move` (a text Field with the in-app route a drag of the row is posted to; a value outside the app is cut to empty, like `link`) and `onto` (a text Field naming what a drop on the row means, such as `item:<id>` or `group:<name>`) makes the row draggable and a place to drop; the drop posts `onto` and `place` (`before`, `after`, `into`) to the picked-up row's route, whose runner decides (the Application Builder's menu arrangement is the one reader). Sort the Dataset by the field the title comes from so a folder's rows come together.
- **`component: Frame`** with `label`, `src` (a path on this host) and `query`: another page of this host in an `<iframe>`, for a screen that shows the thing it is about. Used by the builder, whose preview is asked for in builder mode (`?builder=1`, admins only) so each part of the page names itself with `data-node-path` and a click reports the part to the frame's page (the builder preview's click report and the Frame's listener are the fourth and fifth named script exceptions).
- **`anchor: <word>`** on a `layout: stack` or `section` makes it the target of a `#fragment` link (drawn as one wrapping element holding the id); the word is lowercase letters, digits and hyphens, starting with a letter.
- **`component: SearchBox`** with `label`, `query` (the key; `q` for the members and invitations) and `placeholder`: a GET form that sends its words back to the page; the runtime source the page reads narrows from the key, and the box keeps the words the request carried. It never narrows by itself. With `to: <navigation item id>` it sends its words to that screen instead (a typed `action` is refused), and `submit: <label>` adds a button (a box with a button takes the width that is left; a box alone keeps its fixed width): Home's "Describe the application you need" box is one, sending `idea` to the new-application screen.
- **`from: {text: subtitle}`, `from: {text: detail}` and `from: {text: summary}`**: two plain lines and a longer sentence a Machine's `card_fields` may give a record under its title.

**A runtime page for one record.** A runtime screen that is one record's page names its `RecordSource` in `domain.RuntimeScreens` and is served at a route carrying the record's id; the page reads it as `$parameters.id` in a Dataset (`where: { field: fld_id, op: equals, value: $parameters.id }, limit: 1`), and an id the source does not hold is a 404. Put the whole body in a `Collection` with `block: true` (each item one full-width column, not a run of inline parts), and a record action (`delete_group`) or a record Form (`set_group_members`, `set_group_roles`) inside it is about that record. An action's input of kind `members` or `app_roles` is a checklist or a role select per Application that the runtime fills for that record; the page writes neither. An input of kind `record_line` or `record_flag` is a line of text or a tick that starts as one field of the record holds (`Field:`), so the builder's Edit form (`edit_field`) starts as the Field it edits; `record_lines` is the same as a box of lines, one thing per line (a Field's choices). Inputs of kind `field_type` (a select of the types a person can add), `lines` (an empty box of lines) and `flag` (an unticked box) are for a Form that makes something new (`add_field`); `part_roles` is the roles the Application of a builder part declares, ticked as the part now holds them (`set_permission_roles`).

#### Showing a part only to some viewers

**A node drawn only for some viewers.** A node anywhere on a page, not only inside a template, may carry
`when: {viewer: workspace_role, is: admin}` (or `is: member`): it, and everything under it, is drawn for a viewer whose
Workspace role is that one. Three rules, all checked at load. It takes `is:` and **never `is_not:`**: a viewer the runtime
cannot place (no membership row) holds no role, so a negation would show them what only a role should see; the condition
fails closed. The only fact a page may ask is `workspace_role`, and the only values are `admin` and `member`: an Application
role is not offered (a Workspace page has none to ask). And a node it hides is **not lowered at all**, so a Dataset it binds is
never read for a viewer who would not see it. It is the same kind of condition as `when: {parameter: week, ...}` -- a statement
about the request -- and, like it, it is not a permission: it decides what is drawn, not what a viewer may open or write (a Workspace page's `open_to:` decides who opens it).
Used by the Helpdesk's All tickets page, which links to the Workspace overview for admins only.

```yaml
        - static: link
          to: nav_workspace_overview
          when: { viewer: workspace_role, is: admin }
```

**A node drawn only while the Workspace holds no Application.** A node anywhere on a page may carry
`when: {workspace: applications, is: none}` (or `is_not: none`, or `is: some`): it, and everything under it, is drawn only while the Workspace
holds -- or lacks -- an Application that is switched on. The one fact is `applications` and the values are `none` and `some`; a Workspace whose every Application
is `inactive: true` has, to whoever looks, none. Unlike the viewer's, this fact is always answerable, so `is_not:` is allowed. Like the others it decides what is drawn,
not what may be opened, and a node it hides is not lowered, so the Datasets it binds are not read. Workspace Home uses it to be a welcome while the Workspace is empty
(for an admin the box, the library and what happens next; for a member one sentence) and the list of Applications once there is one.

```yaml
- layout: stack
  when: { workspace: applications, is: none }
  children:
    - static: subheading
      text: This workspace has no applications yet.
```

An Application's page may link (`to:`) to its own menu and to the Workspace's own pages, never into another Application.

#### Values derived from a record

**One node per tag of the record (`each: tags`).** Inside a records Collection's item template,
a node may carry `each: tags` and is then drawn once for every tag the current record owns -- the Machine's
`card_tags:` (the join Machine's Labels) -- or not at all when it has none. The node takes `from:` as usual, but the
roles are the **tag's**, not the record's: `title` (the Label's name) and `color`.

```yaml
- component: Collection
  binding: {dataset: ds_my_tasks_overdue, rows: records}
  children:
    - layout: row
      gap: tight
      children:
        - component: Tag
          each: tags
          from: {label: title, color: color}
```

Refused at load: `each:` outside a records template, a value other than `tags`, a Machine with no `card_tags:`, a
`from:` role other than `title`/`color`; refused at lowering: an `each:` node with no `from:` (it would repeat
identically), one that also carries `binding:`, and one inside another `each:`. A node under `each:` holds no write of its own, so a
Button there cannot act on the parent record. The tags of every listed record are read in two statements, however many records.

**A date pill from the record's date.** Inside a records Collection's item template, a `StatusBadge`
may read two **derived** roles, `"date:label"` and `"date:tone"`, instead of projecting a Field: the short date ("2 Jan",
with the year when it is not this year's) and the tone the runtime works out from it -- `bad` once an open record is past due,
`good` once the record is finished (the Machine's `completion:`), `neutral` otherwise. The page writes none of that rule.

```yaml
- component: StatusBadge
  from:
    label: "date:label"
    tone: "date:tone"
```

The Machine must declare a `date` role in `card_fields:` (a load error otherwise), and the colon-quoted names are reserved
-- they are never `card_fields` roles. **A record with no date draws no pill:** these two roles are the only ones whose
empty value leaves the node out; an empty `title` or `container` still draws its empty string. The day the rule is judged
on is the request's, not the renderer's clock (007 §4.6). Not built: a pill for a different Field than the `date` role,
and any wording such as "3 days left" (the pill shows the date only).

**The list a record sits in (`"group:label"`).** The third derived role is the name of the group the
record falls under in its Machine's *default View* (`views:`, first entry, `group_by:`): the title of the record a
relation points at (the List a Task is in), or the stored option itself when the Field is not a reference. It is read the
same way as the date roles, and like them a record with no group leaves the node undrawn.

```yaml
- component: StatusBadge
  tone: neutral          # written, because a badge requires one and a group has no tone of its own
  from:
    label: "group:label"
```

Refused at load when the Machine's default View groups by nothing. The titles are read in one statement per related
Machine, however many records are listed.

**A count with plural text.** A `static` node inside a records Collection's item template
may take `count:` instead of `text:`: the number of children a Relation (007 §7.5) found for *that record*,
with the author's own words around it.

```yaml
# metadata/label.yaml -- the Dataset declares the Relation; the page only names it
datasets:
  - id: ds_labels_with_cards
    select: records
    limit: 200
    relations:
      - {id: rel_label_cards, machine: mch_card_label, via: fld_label}
```

```yaml
# the page
- component: Collection
  binding: {dataset: ds_labels_with_cards, rows: records}
  children:
    - static: caption
      count:
        of: rel_label_cards          # a Relation of the Dataset the Collection is bound to
        one: used on {n} card        # optional; serves exactly 1
        other: used on {n} cards     # required; serves 0 and every number above 1; must carry {n}
```

The page writes the words and never the number, so `text:` (written or `from:`) beside `count:` is a load error,
as is `count:` outside a records template, on a non-`static` node, or with an `of:` the bound Dataset does not
declare. `{n}` is the one substitution; there is no expression and no arithmetic (007 §9.2). Two wordings are
what English and Indonesian need -- a language with more plural categories is a capability no one has asked for.
**Cost:** the Relation is a lookup (one bounded query for the children of every listed record), and it loads the
child rows to count them; that strategy is invisible to metadata and may become a `COUNT ... GROUP BY` later.
**Installing copies**, so the Dataset and its Relation must be in your Workspace's own Machine copy.

#### Counting related records, and truncation

**A Relation can count only some children: `where:`.** A Relation may carry the same
one-level `all:` / `any:` conjunction a records Dataset does, over the **child** Machine's Fields, so "open cards"
is a count beside "all cards" and a parent with none still has a row (a Dimension over the children cannot list it):

```yaml
# metadata/project.yaml
datasets:
  - id: ds_projects_with_tasks
    select: records
    limit: 200
    relations:
      - {id: rel_project_tasks, machine: mch_task, via: fld_project}
      - id: rel_project_open_tasks
        machine: mch_task
        via: fld_project
        where: {field: fld_status, op: not_equals, value: $done}
```

Two context values resolve: `$done` (the child Machine's own `completion:` value -- never type the status) and
`$today` (the request's date, in the `timezone` that applies). Anything else (`$current_user`, `$parameters.*`) is a load error, because a Relation is
read once per page with no viewer to answer it. A field the child lacks, an option it does not declare, or `$done` on a
child with no `completion:` is a load error too. Relations over the same child Machine and `via:` share one read.
`$today` resolves only on a declared `page:` (the one reader that supplies the request's date); a Dataset also read by
the approval engine's or My Tasks' own screens must not use it in a Relation `where:` -- those callers pass no date, and
the read fails with an error rather than keeping the wrong children.
**Installing copies**: the Dataset lives in the *parent's* Machine file, so every Workspace that installed the page needs it there.

**A truncation notice, only when you claim it.** A Dataset's `limit:` is a safety cap in
one Dataset and a window in another, and nothing on the Dataset says which -- so the runtime never guesses. A
records `Collection` over a Dataset whose `limit:` is only a cap may say so itself:

```yaml
- component: Collection
  complete: true            # "this list shows every record its Dataset matches"
  binding: {dataset: ds_board_labels, rows: records}
```

`complete: true` is **your claim**, not a measurement. When the claim holds and the Dataset's bound actually cut
the list, the Collection draws a notice after it ("showing the first 200") and the number is the Dataset's own
`limit:`; when nothing was cut, nothing is drawn. Never write `complete: true` over a window (`ds_recent_documents`'
`limit: 5` is "the latest five" -- a notice there would say the list is incomplete when it is exactly what was
asked for); `internal/conformance`'s `windowDatasets` names the Datasets known to be windows and
`TestNoPageClaimsCompletenessOverAWindow` refuses the combination. `complete:` takes `true` or `false`, is a load
error on any node but a Collection bound with `rows: records`, and `truncated:` is not a key you can write -- it
is what the runtime puts on the lowered tree when the claim and the cut both hold. **Installing copies**, so the
Dataset's `limit:` in your Workspace's own Machine copy is the number the notice shows.

#### How a list looks

**One surface, rows ruled between.** A `Collection` takes `divided: true` (or `false`; anything else
is a load error). Instead of one loose tile per item it draws **one** bordered surface whose items are separated by
a thin rule -- the look of a settings list. It combines with `ordered: true` (the position number sits in the row's
first column) and takes its colours from the Theme (`border.surface`, `border.divider`), so a page names no class.

```yaml
- component: Collection
  ordered: true
  divided: true
  binding: {dataset: ds_board_lists, rows: records}
```

**Roomier rows.** A divided `Collection` takes `density: roomy` (or `regular`, the default; it needs `divided: true`): the row's
padding is 20px by 14px instead of 16px by 12px, for a list whose rows carry an icon tile and two lines -- Workspace Home's Applications. The
designs' Applications and Members lists share the 20px sides; the word is the one `layout: panel` and `Popover` already use.

**A run of chips.** A `Collection` takes `inline: true`: its items sit side by side and wrap, one inline part each, instead of
stacking -- a row of suggestions. It is not also `ordered`, `divided` or `block` (a load error). With `variant: chip` on a `static: link` each
item is the same bordered pill a filter chip is, so a suggestion and a filter are one look:

```yaml
- component: Collection
  gap: tight
  inline: true
  binding: {dataset: ds_runtime_application_suggestions, rows: records}
  children:
    - static: link
      variant: chip
      from: {text: title, href: link}
```

**What it is not.** It does not migrate an existing screen: a bespoke Go screen stays bespoke until its
own route is replaced, and the screens declared this way are new ones. Writes (`Form`,
`Button` with `write:`), request-parameter filters (`$parameters`) and ordered comparisons (`$today`) are
declared in the sections that follow, each on its own terms. **Installing copies**, so a Dataset a `page:` binds must exist in the Machine your
Workspace's own copy declares; the loader refuses the Workspace otherwise.
