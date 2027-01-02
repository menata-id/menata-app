# Script, what is built in, and what is not yet possible

Part of the [writing guide](../writing-guide.md).

### Script is the exception

A page, a Component or an author's YAML **never carries script**: you write `type: money` and `number_format:`, never a handler. What the
runtime itself scripts, and why, is listed in [client-scripts.md](../contributing/client-scripts.md). If a screen needs behaviour nothing there gives,
say so as a gap; do not work around it with a property that smuggles a handler in.

**What this means on a phone:** only a board card is dragged with a finger (hold it, then drag). A calendar card, a list row and a Tree
row are dragged with a mouse; use their own forms on a phone.

## What comes free vs. what's hardcoded today — the honest map

Every item on the left, any new Machine gets automatically, purely from YAML. Every item on the
right is real, working code in this app, but wired to specific Machine ids in Go — declaring
similar-looking metadata for a *different* Machine does not activate it.

> **Nine Theme token categories are declarable, and they are the first things in this app a Workspace can
> restyle from YAML.** A Workspace manifest may carry:
>
> ```yaml
> theme:
>   radius:
>     control: small    # inputs, buttons, menu rows, small boxes (default: small -> rounded-md)
>     surface: large    # panels, sections     (default: large  -> rounded-lg)
>     pill:    full     # badges, chips        (default: full   -> rounded-full; circles such as avatars stay round)
>   weight:
>     body:     normal  # text explicitly unemphasised  (table column headings and group headers)  (default: normal)
>     emphasis: medium  # headings, labels, values      (default: medium)
>   text:
>     display: huge     # a tile's headline number   (default: huge)
>     heading: large    # a screen's own title        (default: large)
>     subheading: medium  # one section's title inside a screen (default: medium)
>     body:    normal   # prose and row content      (default: normal)
>     meta:    small    # dates, counts, names       (default: small)
>     label:   tiny     # badge and pill text        (default: tiny)
>     eyebrow: micro    # the uppercase line above a title (default: micro)
>     caption: tiny     # the help line under a panel title or control (default: tiny)
>     item:    normal-plus  # one item's title in a list or on a card: an Application, a member, a document (default: normal-plus, 15px)
>   gap:
>     hair:        half   # the smallest step: tightly stacked lines, a name over its email (default: half)
>     micro:       one    # a title over its subtitle, a label beside its value (default: one)
>     xtight:      one-half  # an icon or dot with its label inside a compact component -- never between components (default: one-half)
>     tight:       two    # (default: two)
>     default:     three  # (default: three)
>     comfortable: four   # (default: four)
>     loose:       five   # (default: five)
>     region:      six    # the space between a screen's large regions -- a header from its content (default: six)
>   border:
>     surface: soft     # panels, sections, cards, table wrappers, popovers (default: soft)
>     control: defined  # an input's own box  (default: defined)
>     divider: faint    # row separators in lists and tables  (default: faint)
>   tone:
>     neutral: grey        # a badge with no particular meaning  (default: grey)
>     info:    blue        # informational                       (default: blue)
>     good:    green       # success / approved                  (default: green)
>     bad:     red         # failure / overdue                   (default: red)
>     warn:    amber       # needs attention                     (default: amber)
>     muted:   grey-faint  # de-emphasised                       (default: grey-faint)
>   ink:
>     strong:    darkest  # titles and the figures people scan for   (default: darkest)
>     body:      dark     # text people read or click  (default: dark; read by the secondary Button)
>     secondary: medium   # captions, descriptions, meta lines       (default: medium)
>     faint:     light    # hints, placeholders, decoration          (default: light)
>     accent:    blue     # links and accent text, hover included; a HUE: blue, indigo, violet, emerald,
>                         #   rose or cyan (default: blue). A grey role may not take a hue, nor accent a grey.
>                         #   Or a colour value, "#be123c" -- see below.
>   background:
>     raised: lightest    # cards, panels, the header and bottom bar   (default: lightest)
>     base:   lighter     # the page behind everything                (default: lighter)
>     sunken: light       # a board lane or recessed well             (default: light)
>   padding:
>     panel:           four      # the bordered panel                  (default: four)
>     section:         five      # a titled, stacked section           (default: five)
>     badge-x:         two-half  # a badge's side room                 (default: two-half)
>     badge-y:         one       # a badge's top and bottom room       (default: one)
>     badge-compact-x: two       # the compact badge, sides            (default: two)
>     badge-compact-y: half      # the compact badge, top and bottom   (default: half)
> ```
>
> `tone:` maps each semantic tone to a **palette**, and a palette is a background *and* text colour as one
> pair -- you cannot declare one without the other, so a badge never becomes unreadable. Palettes:
> `grey`, `grey-faint`, `blue`, `green`, `red`, `amber`. Like `gap:` it needs no role of its own, because the
> tone *is* the role.
>
> `ink:` is text colour: four roles, four shades (`darkest`, `dark`, `medium`, `light`). Keep `faint` for text
> that may be missed -- the default `light` shade is about 2.6:1 on white, below WCAG AA, so mapping real
> content to it makes that content hard to read. Only the runtime's shared components (a Metric, a static
> paragraph) follow `ink:`; text a screen draws by hand keeps its own colour.
>
> **An ink role may also take a colour value** instead of a shade -- your brand colour, written `"#rrggbb"` (quoted,
> because YAML reads `#` as a comment): `accent: "#be123c"`, `body: "#1f2937"`. Every role takes one except `faint`.
> The runtime checks contrast when it loads the Workspace, for shades and values alike, as soon as your `theme:` moves
> any `ink` or `background` role: text must read at **4.5:1** on the surfaces it sits on (`strong`, `body` and
> `accent` on `raised`, `base` and `sunken`; `secondary` on `raised` and `base`). A pair that does not is a load
> error naming the ratio, so pick a darker ink or a lighter background. So `secondary: light` is refused (2.6:1),
> and so is a darker `base: light` unless you also darken `secondary`. The
> accent's hover is the same colour, slightly darker. A value applies to the screens a Workspace renders; the sign-in
> pages, which belong to no Workspace, keep the default colours.
>
> `background:` is the colour of light surfaces: three roles, three shades (`lightest` is white, `lighter` and
> `light` step toward grey), or a quoted colour value (`base: "#fefcf8"`) for a tinted surface. A value is checked
> when the Workspace loads. It may tint a surface but not darken it past `light`, because the runtime draws colours of
> its own on surfaces (a field's white box, the green check, red and amber status text) and those are only guaranteed
> readable down to that shade. Your `ink:` colours must read at 4.5:1 on
> the surfaces they sit on. And the three surfaces must stay visibly apart: the page colour is also what a row turns
> when you hover it, and `sunken` is a lane or a selected row. Dark surfaces (the primary button, a menu) are not part of it. Like `ink:`, it
> reaches what the runtime's own components draw -- panels and sections, the header and page, a board lane --
> and not a card a screen draws by hand.
>
> **Dark mode.** When a person's device is set to dark, every screen draws its dark palette, sign-in pages included;
> there is nothing to declare. What your `theme:` does there depends on the kind of choice. A **hue** you picked
> carries over: `ink: {accent: violet}` keeps violet links in the dark (at a lighter step that reads on a dark
> surface), and `tone: {warn: red}` keeps red warnings. A **shade** or a **colour value** for `ink`, `background` or
> `border` applies to light mode only, because it was checked against light surfaces; in dark mode those roles take the
> dark palette. A brand accent written as `"#rrggbb"` is a value, so dark mode draws the default blue there.
>
> `padding:` is the room inside a surface, and **a role names a place, not a number of sides**: `panel` and
> `section` pad all four, a badge pads its two axes separately (`badge-x`, `badge-y`). Amounts, smallest
> first: `half`, `one`, `one-half`, `two`, `two-half`, `three`, `four`, `five` -- except that `panel` and `section`
> start at `two`, since nothing smaller exists on a surface. An amount off a role's ladder is a load error.
> `panel` and `section` are both `five` by default; they stay two roles,
> so declaring them apart is how a Workspace gives a panel less room than a section. Only the runtime's own panels, sections and badges follow
> `padding:` -- the ~400 other padding sites on hand-written screens do not.
>
> `gap:` is the one category shaped differently: it maps a **spacing step straight to an amount**, because a
> caller already says `tight` rather than a raw class — there is no role to invent. Amounts, smallest first:
> `half`, `one`, `one-half`, `two`, `three`, `four`, `five`, `six`.
>
> The eight text scales, smallest first: `micro` (10px), `tiny` (11), `small` (12), `normal` (14), `normal-plus` (15),
> `medium` (16), `large` (20), `huge` (24). `normal-plus` arrived with `item`; 13px was rejected as a step
> and stays out (the Design System records why).
>
> **`border.control` and `radius.control` move every field a signed-in person types into, and no field on a pre-auth screen.** Sign in, register, forgot/reset password, accept-invite and choose-workspace render before a Workspace exists on the request, so a `theme:` block cannot reach them -- they always draw the default theme (read from the router, so a screen moving behind the login gate would start following the theme). Account's name field, the invite-role select and the signature width box read the theme; four fields on the sign-in and register kit are the ones that cannot.
>
> **`border.surface` moves every large-radius bordered surface, and only those.** that is the 34 hand-written cards, asides, fieldsets, table wrappers and popovers as well as the primitives' own (`surfaceClasses`). It moves the eleven small boxes inside a surface (a selectable option, a list item, a card in a column) too, through `tileClasses`, which reads `radius.control` for the corner and `border.surface` for the edge -- so a Workspace that rounds its controls rounds its tiles with them, and a tile cannot yet differ from a control: that is the case that would earn a `tile` radius role. It also moves a button's outline -- the secondary Button, the button-shaped links and the view switch's track. It does **not** move a dashed empty state, a read-only email box, an image frame, or the four surfaces whose border changes with state (an overdue card, today's calendar column, an unread notification, the signature dialog) -- those keep slate-200 until a role exists for them. It **does** move the thirteen rules that bound a region (a card's header and footer rule, a table's head, the page's top bar and bottom nav), so a faint box and firm rules are not yet expressible: that is the case that would earn a `region` role.
>
> **There is no `border.danger`.** A danger zone's red edge (the Remove-from-workspace and Danger-zone panels) is a fixed `red-200`, as are the danger Button, the overdue approval card and the Deactivate button: five jobs, no key. Red belongs to the tone palettes, not to the `border.*` shade ladder; if a Workspace ever needs to recolour them, the capability is an edge on the `red` tone palette, which does not exist yet.
>
> **Every key in this block changes pixels now.** `weight.body` and `border.divider` did not earlier, when their readers were found to exist already (`weightClass`, `borderClass`) and every list row, table cell and reset-weight column heading was made to call them; neither needed a primitive. `radius.control` and `ink.body` started working, when the Button Component (007 §12.3) became their first reader, and `border.control` the same day, when every input began reading it through `fieldClasses`. **`border.control` does not move buttons**: a button's outline is slate-200 in the designs and `border.control` is slate-300, so reading it there would shift fourteen buttons. `conformance.TestEveryThemeRoleHasAReaderOrAReason` holds this list, which is empty: a key declared without a reader fails until it gets one.
>
> Every role, step and palette is a closed set: an unknown value is a **load error**, not a silent
> default, so a typo cannot ship as a missing style. Omitting the block, or any role in it, inherits the
> default — which is exactly what the app rendered before Theme existed, so adding the key changes nothing
> until you change a value. All nine token categories are declarable; shadow is deliberately not a tenth (six uses in total).

> **A screen's own layout is on neither side yet, and that is worth stating so nothing here is
> misread.** the Experience Plane has six of 007 §12.2's Layout primitives, three
> §12.3 Components with declared contracts, and UI IR (`ir.UINode`) with two consumers — so a screen's
> composition is now *data* rather than templ structure in those two places. **But no YAML declares a
> layout.** The tree is built in Go, which means this capability has moved from "hardcoded per screen"
> to "one generic vocabulary, still reached from Go" — a real step and not the left column. What the
> left column requires is §15.1's pipeline running from metadata, which is unbuilt. Forward pointer:
> 007 §12.4's normative rule (a View MUST NOT be the universal composition primitive) and
> `conformance.TestHandWrittenLayoutSitesOnlyShrink`, which carries the sites still hand-written (read the count out of the map; each remaining one is a floor with its reason).

| Generic (any Machine, metadata only) | Hardcoded to specific Machines (real Go code required for a new one) |
|---|---|
| CRUD screens + JSON API, table and board views | The `decide` Action itself — though its two cross-record rules (step ordering, Document status rollup) are now declared, not hardcoded, *which decisions are legal at all* moved left (`transitions:`), **which Machines it acts on** moved left (`workflow:`), and **which Fields it writes** moved left the same day (`actions:`, §12.6c — with the status move itself derived from the Transition that names the Action, so it is declared once rather than twice). What is still Go is the *Fields it reads*: the signed-PDF compositing filters steps by `fld_decision`, and composed screens project Fields by id |
| Relations, `person`, child collections, many-to-many | Document submission wizard |
| Constraints (`equals`/`not_equals` shape) | The signature-placement *screen* — its canvas, drag maths and layout are bespoke Go/JS. Its four Field bindings are not: since Stage D they come from `signature_placement:` (§12.6d), read and written alike |
| Events (field-change, record-creation, or schedule/time-passing → one Service), and the **signature shape** a Machine holds (`signature_placement:`/`signature_store:`, §12.6d) — where a box sits, which Field takes the captured image, where a reusable one is kept | The PDF compositing *itself* (`internal/action/composite.go` manipulates binary PDF bytes; 002 keeps that runtime-owned, and rewriting it as metadata is not a target). What is no longer here: *which* Fields it reads |
| Role-based Permission (`roles:` on any Permission, any Machine an Application claims — CAP-P01) and a **declared transition model** (`transitions:`, any Machine's own status Fields), both enforced by the generic routes with no per-Machine code | **A rule that reads a field on a *related* record.** Every Permission arm reads the record being acted on, or the actor — none reaches a parent. Two real cases are Go for exactly this reason: who may place a Document's signature boxes (`composition.MayPlaceSignature` — its *submitter*, read off the parent Document, or the step's own approver) and who may add Approval Steps to a Document. Forward-checkable pointer: `ROADMAP.md`'s deferral table, "Only a Document's own submitter may add Approval Steps to it" |
| Record-scoped `edit`/`delete` Permission (any Machine), and a **per-record User-or-Group actor gate** on any of them (CAP-F24) — declared on `decide`, `edit` and `delete` alike since 6c-3 | The Review Document screen — its Approve/Reject bar, signature canvas and placement panel are all `mch_approval_step`-shaped. What moved *left* with it: the generic record-detail page no longer special-cases deciding, and no longer runs a signature lookup for every Machine. (The Approval progress stepper UI itself moved left too — see the Declared Views row) |
| — | **Conditional required** — "this Field is required only when a sibling Field holds a given value". `Constraint` has one shape (block a transition while a *related Machine* has a matching record), which cannot condition on a sibling Field of the same record. The one real case is `mch_approval_step`: `fld_assignee` is required when `fld_approver_type` is User and meaningless when it is Group, so the Field is declared optional and `internal/web`'s `parseStepInputs` enforces the pairing. Upstream states the same rule as two conditional Constraints, so the shape is known — it is this runtime's Constraint that has to grow |
| SLA badges (`sla_field`) | **A Page's own primary action** — the Approval Inbox's "+ New Document" button, and the launcher's own "New application" link (it began in the Workspace menu, gone) into the AI Metadata Assistant (Flow 2 gap study). `navigation:` declares menu *destinations*; it cannot say "this screen has a call to action pointing at that screen", nor can it declare a Workspace-level action that exists whether zero or ten Applications are installed. `nav_new_approval` was deleted (instruction) precisely because declaring a submit form as a menu item was the wrong shape for it, which left the route and the label as literals in `approvalinbox.templ`/`documentsubmit.templ` and `appshell.templ`, and an entry each in `internal/conformance`'s `applicationSubScreens`. Forward-checkable pointer: 007 §12.3's `ActionBar` component, still unbuilt |
| Declared Views (`views:` — `table`/`board`/`cards`/`stepper`) | A View composing *other* Views, rather than one Machine's own records, has one real case built: `stepper` (`domain.ViewStepper`, upstream CAP-V20) renders a parent's own children as a sequential done/current/waiting progress indicator — `mch_approval_step`'s `vw_step_progress`, composed by `internal/rendering/detail.templ` via `domain.Machine.StepperView`, not selected by `?view=`. What's still hardcoded is the Review Document screen's own orchestration around it (Approve/Reject bar, signature canvas/placement) — see the row above |
| Counting/summing a Machine's own records (`datasets:`), and — — **which Field a composed screen shows in a row** (`card_fields:`, §7.1): My Tasks and the Calendar resolve title/status/date through Projection | Composed screens: Approval Inbox. What stays Go on the migrated screens is their *layout* — which measure lands in which column and how rows are bucketed (overdue/today/upcoming), a temporal predicate that `where:` cannot express. Board Settings reads a Label's name and colour through `mch_label`'s `title`/`color` card_fields and its three Datasets, so `projectionRatchet` is empty |
| Notifications (`send_notification`, in-app + email, `domain.Notify`) — a declared Event writes an `mch_notification` record and, if the recipient's own preference allows it, emails them | **A notification's own link target.** `internal/execution.notificationLinkFor` special-cases `mch_approval_step` → its `/review` route rather than the generic `/machines/{id}/records/{id}` detail page, which is explicitly "POC scaffolding no real approver should land on" (`detailBackLink`'s own reasoning). Every other Machine (`mch_document` today) gets the generic detail route. Forward-checkable pointer: a second notification-emitting Machine needing its own non-generic destination is the trigger to turn this into a declared Field rather than a per-Machine-id branch |
| Money figures: summed, bounded, computed, ordered (`type: money`) | **How a money figure is written**: the international convention, `,` between thousands and `.` before at most two decimals, no currency symbol (`domain.FormatFigure`; the choice, and the same `.` a number input reads). No Workspace or Field can declare another locale or a currency yet. Forward pointer: `ROADMAP.md`, domain capabilities |
| — | **The ⋯ menu's Share item** — a clipboard write of the page's own address, inline in `detail.templ`. A copy-to-clipboard gesture has no declarative form: it is 007 §12.3's `actions` slot, not built, the same class as the board's drag script. Listed per `CLAUDE.md`'s exception rule; revisit when `actions` lands |

**A Page's own layout is the next row to move.** Today a Page's
arrangement is Go: 33 of the 38 navigation items installed across Workspaces (nine distinct in the
library; measured) point at a bespoke route, which 007 §12.4 forbids normatively. What will move is the *arrangement* (Layout §12.2, Static Content §12.6, then bounded
Components §12.3) -- **not** styling, which stays Theme (006) and must not arrive through composition,
and not the eight identity/lifecycle screens, which 001 #9 keeps in the runtime.

**One measured gap this surfaced, worth writing here because a metadata author hits it directly:** a
navigation item may declare `title:` and `description:` as well as `label:`, and **18 of 38 declare
neither**. Where they are absent the screen's own subtitle is a literal in its `.templ` --
`activity.templ`'s "A cross-project feed of business events." is one -- and
`TestRenderingHasNoHardcodedPageHeading` cannot see it, because that gate matches a *declared* string
verbatim and there is nothing declared to match. So the page header is already almost entirely
derivable (heading from `label:`/`title:`, subtitle from
`description:`); what is missing is the declaration, not the mechanism. Declaring `description:` on a
nav item is the cheapest real step toward the row above.

**The right column is a capability snapshot, not a permanent exemption list.** Each entry existed
because metadata couldn't express it *when it was written* — `card_fields` (Projection) and
`Event.OnCreate` both started as a right-column entry and moved left once a real second case
justified generalizing them. Don't read a row here as "this will
always require code" — re-check it against those criteria before assuming it still does,
especially at a `ROADMAP.md` phase close (CLAUDE.md's "Deciding whether a literal is a
metadata-hardcoding violation").

If what you're building is a new data model with CRUD, relations, a board or table view, a
same-shape cross-record rule, a field-change side effect, and defaults — the left column is
genuinely enough, no engineer needed. If it needs a custom multi-step business action, a bespoke
composed page, or something Events/Permissions' one shape each can't express (§§8-10), that is
real feature work today, not a metadata exercise — say so plainly rather than guessing at YAML
that will fail validation or silently do nothing.

## What this can't do yet

Honest current limits, not a roadmap — some of these may change over time:

- **Three Actions, and the approval engine no longer names any Field.** `decide`, `edit`, `delete`.
  `decide` runs for whichever Machines an Application casts in the engine's
  `document` and `step` roles (`workflow:`, §12.1), under any names; writes whichever Fields that
  Machine declares (`actions:`, §12.6c); derives the ones it reads from declarations that already
  existed (the decide `transitions:` edges give the decision Field and the still-open value, the
  relation gives the parent, `sequencing:` gives the order, the Permission gives the actor); and,
  since `signature_placement:`/`signature_store:` (§12.6d), places and composites signatures through
  a declaration too. A Machine you bind therefore does **not** have to carry Document Approval's own
  vocabulary — `composition.TestBuildInbox_overAMachineThatNamesItsFieldsDifferently` and
  `web.TestDecideStep_writesTheFieldsTheMachineDeclares` are the assertions, not the claim.
  What is still Go is narrower and worth naming exactly: the **submit wizard** reads the *Document's*
  own Fields by id (`fld_title`, `fld_document_type`, `fld_file` in `internal/web/document.go`), because
  `continue-submit` shares the generic `edit` Action and has no Action of its own to declare effects on.
  The page thumbnail in `detail.templ` stopped naming a Field: it reads the compositing Event's
  `source_field`, the same declaration `/pdf-preview` renders. The approver row's three `name=` attributes are **no longer** among them: since
  `documentsubmit.templ` renders `rendering.StepFields`, resolved once in `readWizardOptions`
  from the same `action.DeclaredFields` the form's *read* side always used -- so the two ends of that
  form read one declaration instead of agreeing because both happened to type `fld_assignee`. See §8.

- **A Field cannot be hidden from a role.** `editable_by:` (§3.0b) limits who may change one Field;
  everyone who can open the record can still read it.
- **A role grants the same thing everywhere in its Application.** There is no scope depth
  ("their own records", "their unit and below") — a role either satisfies a Permission or does
  not, and narrowing *which records* is still `actor_field`'s job alone. Upstream carries the
  scope-depth shape as a proposed, unbuilt capability, so this is a known gap rather than an
  open design question.
- **A transition cannot carry a condition or a side effect.** `transitions:` declares which moves
  exist and which Action performs each (§8.1) — not "only when this other Field is set", not
  "and then notify". Those remain `constraints:` and `events:`, declared separately against the
  same Fields.
- **A schedule Event's `when` supports exactly one comparison** (`overdue`) — no `due_today`, no
  arbitrary offsets. See §10.
- **A schedule Event's recipient reads a Field on its own record only**, same as any
  `send_notification` Event (§10, `domain.Notify`'s own doc comment) — the SLA-breach reminder
  notifies a Document's submitter, not whichever step is currently pending, because reaching the
  latter needs cross-record resolution no case has forced yet.
- **An Event's wording supports at most one override**, not arbitrary per-value branching (§10).
- **Reads are whole-Machine.** There's no filtering, projection or pagination pushed to the
  database — a page fetches a Machine's full record set and reduces it in application code. This
  is fine well past ten thousand records in one Machine, and becomes a real cost somewhere between
  ten and fifty thousand.
- **A hand edit takes effect on a reload, not on save.** A Workspace is re-read when an Application is
  installed or published, when a snapshot is restored, and when a workspace admin presses Reload in
  Workspace Settings (`POST /reload-workspace`); the other Workspaces are not touched, and a manifest that
  does not load changes nothing live and names its file. A process restart re-reads everything.
- **A timezone is a fixed offset.** `timezone:` says hours from UTC, so a place with daylight saving needs the setting
  changed twice a year. It is set for a Workspace or an Application, not per record (a branch with its own time), and not
  detected from a person's browser. The date a Workspace was archived is shown in UTC.
- **Installing a template renames a colliding Machine or Application id; other collisions are refused.**
  Installing copies the template into the Workspace's own directory, and two Machines cannot share an id
  inside one Workspace, so `mch_document` becomes `mch_document_approval` when the Workspace already has
  one (a Workspace with no collision gets a byte-identical copy). A collision on a navigation id, a
  navigation route or a Dataset id is refused with its reason instead, because Go still names those. The
  same name in a **different** Workspace is always fine. `/install-application` is workspace-admin only,
  and the install is load-verified and rolled back if the result does not load.
- **No metadata versioning.** Removing a Field from a Machine's YAML doesn't migrate or warn about
  existing data already stored under that field's id — it's simply no longer read.
- **Constraints are intentionally limited.** Only `equals`/`not_equals` against a literal value,
  no boolean combinators, no cross-field arithmetic.
- **~~Every Workspace shares one manifest.~~ ~~The set of Machines and Applications is
  process-wide.~~** Both closed, and the pair is worth reading together because the first fix made
  the second one's absence visible.: one manifest per Workspace, keyed by slug, and a
  Workspace may run several Applications.: a Workspace's Machines are its *own* —
  installing an Application copies it into `metadata/workspaces/<slug>/` rather than pointing at a
  shared file, so two Workspaces may each hold an `mch_document` meaning different things and
  either may diverge without touching the other. Only `mch_user`, `mch_activity` and
  `mch_notification` stay shared. This bullet read "one Workspace runs one fixed Application" until, which stopped being true at when `applications:` became a list.

If you hit one of these and it matters for what you're building, the numbered concept docs explain
the reasoning behind the current shape and where each of these is headed.
