# Capabilities

What this runtime can actually do right now — one reference, kept current as capability lands.
This is a different job from the other planning doc, on purpose:

- **`ROADMAP.md`** — what's shipped, in progress, and planned next, at a feature level.
- **This document** — what exists, right now, in technical detail, regardless of when it landed.

Update this alongside the change that affects it — this file only ever describes the current
state, never a changelog of how it got there.

## How to read a row

- **Built** means implemented and held by a test named in the row. It does not say that an application uses it, or that the
  architecture is complete: [claim status](claim-status.md) says how far each claim is.
- A row is not deleted quietly. A capability that is withdrawn says so, and why.
- Keep a row to one or two sentences. Detail belongs in the test's comment or the writing guide.

---

## Field Types

| Type | Meaning | Status | Proven by |
|---|---|---|---|
| `text` | Free-text string | Built | `mch_task.fld_title`, most Machines |
| `long_text` | Free text that keeps its line breaks (a textarea; drawn with `whitespace-pre-wrap`) | Built | `mch_task.fld_description` (design's Description); `rendering.TestFieldInput_LongTextIsATextareaPrefilledWithItsValue` |
| `number` | Numeric value | Built | `mch_task.fld_priority`, `fld_sequence` |
| `boolean` | True/false | Declared, not yet exercised | `internal/rendering` renders it (checkbox); no current Machine declares one |
| `date` | Calendar date; the value is a day `YYYY-MM-DD`, refused by `data.ValidateRecord` on any write otherwise | Built | `mch_task.fld_due_date`; `data.TestValidateRecord_dateField` |
| `status` | Enum, closed `options:` list | Built | `mch_task.fld_status`, `mch_document.fld_mode` |
| `person` | Implicit relation to `mch_user` — `machine:` is never written by hand, `internal/metadata.Parse` sets it automatically | Built | `mch_task.fld_assignee`, `mch_project.fld_owner` |
| `money` | A figure stored as a number and shown in the international convention (`180,000,000.5`, `domain.FormatFigure`) | Built | `FieldType.IsNumeric`, `.`, `writing-guide.md` |
| `relation` | Single-value reference to another Machine (`machine:` required) | Built | `mch_task.fld_project`, `fld_list` |
| `group` | A Workspace Group id — reference *sugar* over the platform `workspace_groups` table, the same posture `person` takes over `mch_user`, except that a Group **is not a Machine** and so this carries no `machine:` at all (declaring one is rejected, not ignored) | Built | `domain.TestFieldTypeGroup_isNotAReference` |
| `file` | Local-disk upload; value is a storage key, original filename embedded in it; content sniffed and script-capable uploads rejected before `storage.Save` (security audit, H2) | Built | `mch_document.fld_file`, `mch_attachment.fld_file`; `internal/web/record_test.go`'s `TestHandleFileUploads_rejectsScriptCapableContent`/`TestHandleFileUploads_allowsRealPDF` prove the content check |

Field types are a closed set (`domain.KnownFieldTypes`), extended deliberately.

`text` is a single line; there is no rich-text type.

---

## Composition primitives

A declared Service is one of `rollup_parent_status`, `send_notification`, `composite_signed_document`, `set_field`,
`copy_records` or `log_activity`.

| Primitive | What it does | Status | Proven by |
|---|---|---|---|
| Machine | The primary realization unit; a business capability | Built | 9 Machines currently declared (below) |
| Relation | Single-value reference field, validated for shape (`internal/data.ValidateRecord`) and existence (`internal/data.ValidateRelations`) | Built | `mch_task.fld_project` |
| Many-to-many | A join Machine with two Relation fields — not a new field type or storage shape | Built | `mch_card_label` (`fld_task` + `fld_label`) |
| Child Collection | Reverse-relation display: every record of another Machine whose field points at this one, shown on the detail page | Built | `internal/domain.FindChildCollections`; a Project's detail page shows its own Tasks |
| Constraint | Blocks a field transition while a related Machine has a matching record | Built (one shape) | `mch_project`'s `cst_project_done_no_open_tasks` |
| Member removal block (`blocks_member_removal:`) | Blocks deactivating a person out of the Workspace while a record on this Machine names them (an `actor_field`, `person`-type) and matches a condition -- a platform action, not a Field transition, which is why this is not a second Constraint shape | Built (first real case) | `domain.MemberRemovalBlock`, `expression.Comparison`, `Constraint.BlockIf.Condition` |
| Event | Declarative trigger, three mutually exclusive shapes: a Field's value changing (optionally to one target value), a record being created (`on_create: true`), or the passage of time (`schedule:`, evaluated periodically against every record rather than on a write) — runs a closed, runtime-owned Service either way | Built (three shapes) | `domain.Event`, `domain.Schedule`, `domain.Service` |
| Computed field (`compute:`) | A number, date or text Field derived on every save and never typed: arithmetic, totals and counts over child records, `join:` for text, or `{parent: ...}` to inherit a related record's value. Chains are followed, and stored records are recalculated when a formula changes. | Built (`sum` and the expression) | `TestGenericWriteRoutes_fillAComputedTotal` |
| Generated schedule (`generates:` on a transition) | A transition that creates N dated records of another Machine, each with an even share of an amount. The move is refused if the schedule cannot be written, and it never generates twice. | Built | `metadata/workspaces/default/` |
| Balanced edge (`balanced:` on a transition) | An `edit` edge that moves only when the debit and credit totals of the records pointing at this one are equal to the cent (`domain.BalanceRule`, `behavior.CheckBalance` pure, `internal/web.isBalanced` in `passesWriteGuards`, `metadata.validateBalanced`). Nothing to total is refused. Built from the case corpus; the assistant writes it (slot added) | Built | `internal/web/testdata/cases/accounting/` |
| Date arithmetic and clock writes (`compute: {op: add_days}`, `sets:` on a transition) | A date Field computed as a date plus a number of days (`domain.ComputeAddDays`, `FieldCompute.Evaluate`), and an edge that writes a date Field from the clock when taken (`domain.Transition.Sets`, `behavior.ApplyTransitionSets`, applied by the generic update routes before computed Fields). Loader rules in `metadata.validateCompute`/`validateTransitionActor`; the assistant writes both. Built from the case corpus; Workspace `default` uses them in Maintenance | Built | `metadata/workspaces/default/` |
| One record's page (`record_of:`) | A menu item that is one record's designed page (`/pages/<nav>/<id>`). It draws Fields, steps and history, takes declared transitions, edits and creates related records, prints, downloads as PDF, and can fill a create form from a document an AI reads and a person checks. | Built (Example Studio step 2) | `PageBinding.EditAsks`, `$parameters.machine` |
| Shared header over a Machine's arrangements (`view_groups:` + a navigation item's `view_group:`/`summary:`, or `scope_of:` for a page about one record of the scope) | Screens that are arrangements of the same records (Board, Table, Calendar) share one header with a summary and a switch. A scope, such as a project, means each screen is about one record of it, chosen in the address and remembered per viewer. | Built | `internal/metadata/viewgroup.go`, `internal/composition/viewgroup.go`, `internal/rendering/viewheader.templ`; `metadata.TestAViewGroupIsRefusedForEachWayItCouldBeDishonest`, case `project_tasks` (the header, the chooser on each arrangement, a project narrowing the Table and the Board, a stale project), `web.TestAScopeChoiceIsRememberedPerViewer` |
| Companion Applications (`companion_of:`) | Two Applications whose Machines relate install together or not at all. | Built | `internal/installer/template.go`, `plan.go`, `install.go`; `installer.TestCompanion_*` |
| Application switch (`inactive: true`) | A switched-off Application answers 404 everywhere and leaves the menus; its data stays. Workspace admins switch it in settings, and can undo a fresh, unused publish by the assistant. | Built | `web.TestApplicationSwitchActions`, `installer.TestSetApplicationInactive_*` |
| Edit and delete rules (`set_once`, `locked_when`, `on_parent_delete: restrict`, `deletable_unless`) | A Field set once or locked while a status holds, a parent that cannot be deleted while referenced, and states that cannot be deleted; buttons follow the same rules the routes enforce. `editable_by:` limits who may change a Field. | Built (Example Studio step 1.12) | `domain.Machine.LockedField`/`DeleteRefusal`/`RestrictingChildren`, `web.keepsLockedFields`/`deleteAllowed`; the production-contracts scenario steps `a-contract-with-instalments-cannot-be-deleted` .. `a-contract-with-no-instalments-can-be-deleted`, every rule mutation-proved |
| Frozen record (`frozen_when:`) | A record is read-only while the record it points at holds a status, such as a voucher of a closed period. | Built | `metadata/workspaces/default/` |
| Aggregate bound (`ensure:`) | A limit on the total of a number Field over one Machine's own records per group ("stock may not go below zero per item", "vouchers may not exceed the fund per period"): `domain.AggregateBound`, `behavior.CheckBounds` (pure), `internal/web.withinBounds` on every generic create and update, `metadata.validateBound`. The assistant writes new ones (`GeneratedEnsure`). Built from the case corpus; Workspace `default` uses it in Warehouse | Built | `metadata/workspaces/default/` |
| Conditional and derived fields (`required_when:`, `default_from:`) | A Field required only while a status holds one option, and a date that starts from a number of days chosen by a status. | Built | `metadata/workspaces/default/` |
| Numbered field (`numbering:`) | A `text` Field the runtime numbers when the record is created: `{pattern: "CTR/{fld_contract_kind}/{seq:3}", codes: {Cast: C, Crew: K}}` -- literal text, a Field's value or code, `{year}`, one counter last, per prefix. Never typed, never edited, never copied; concurrent creates queue on a lock | Built | `execution.TestAssignNumbersGivesConcurrentCreatesDistinctNumbers`, `data.TestStore_HighestNumber...`, `data.TestStore_NextNumberIsNeverHandedOutAgain` |
| Which controls a create Form asks for (`fields:`) | A create Form lists which controls it asks for, and in what order. The loader refuses a list that leaves a required Field without a value. | Built | `domain.TestCreateFormInputsLeaveOutWhatATransitionSets...`, `metadata.TestAFormsFieldsAreOnesItAsksFor...` |
| A transition that cannot be taken back asks first | A transition `Button` takes `confirm:` -- the author's sentence, shown before the request is sent -- for an edge nothing leads out of (Cancelled, Closed); the conformance gate refuses a question on an edge its opposite undoes, and the Example Studio contract's moves are named **Cancel contract** and **Close** so a dialog's Cancel cannot be mistaken for them | Built | `ir.lowerTransitionButton`/`lowerEdgeButton`, `registry.buttonRequestIssues`, `rendering.requestButton` (`hx-confirm` on a patch); `ir.TestLower_aTransitionButtonMayAsk...`, `registry.TestValidateButtonAPatchMayAsk`, `conformance.TestEveryInstalledButtonIsADeclaredRecordWrite` (mutation: a question on Activate fails it), the production-contracts scenario `cancelling-a-contract-asks-first-and-is-not-called-cancel` |
| The top bar and the page share one column | The shell's top bar (its launcher/breadcrumb row and its application-menu row) and `<main>` all take `pageColumnClasses` (centred, at most 1180px, `px-4 sm:px-6`); the bar's background and rule still run edge to edge. On a wide screen the bar's content no longer stands far out to the sides of a centred page | Built | `rendering.pageColumnClasses`, `appShell`, `applicationMenuRow`; `rendering.TestTopBarAndPageShareOneColumn` (measured in Chromium at 1900, 1280 and 390: the bar's menu row and `<main>` have identical left and right edges) |
| Timezone (`timezone:`) | A Workspace or an Application says how many hours from UTC it is, on Workspace settings; "today", dates the runtime writes and times shown follow it. Fixed offsets, no daylight saving. | Built | `domain.TestTimezoneIsHoursAheadOrBehindUTC`, `metadata.TestTimezoneOfAnApplicationWinsOverTheWorkspaces`, `conformance.TestClockReadingsThatReachADateUseTheTimezone` |
| Money in the Workspace's marks (`number_format:`) | Each Workspace chooses how money is written (1,234.50 or 1.234,50); screens, forms, PDFs and document reading all follow it, with two decimals. | Built | `domain.TestMoneyIsWrittenAndRead...`, `metadata.TestLoadApplication_numberFormat`, `rendering.TestMoneyControlCarriesTheWorkspacesMarks` |
| A form says what is missing (required controls) | A required control's label ends in `*`; one a document reader left empty carries `required: fill in` beside it; a form the browser holds back for an empty required control shows the shared notice and scrolls to it (`htmx:validation:halted` in the shell) | Built | `ir.formField`, `composition.proposed`, `appshell.templ`; `rendering.TestShellSaysWhyAFormWasHeld...`, `composition.TestProposedFlagsARequiredControlLeftEmpty` |
| Proposed child rows as one Table (`extract:` `rows:`) | A document's proposed instalments are drawn as one `Table` of controls: a header row, a cell per control (its source and flag under it), a `Keep` tick, a total of the number columns. `Input` takes an optional `label` (a hidden label for a control under a column header) | Built | `ir.rowsTable`/`rowCell`/`controlNode`, `rendering.formInput`; `ir.TestLower_aFormThatReadsADocument...`, `rendering.TestFormInputUnderAColumnHeaderCarriesAHiddenLabel`, the production-contracts scenario `the-form-opens-filled-from-it`. **Not built:** a Net column (compute is not evaluated in a form) and "Add instalment" inside the proposal |
| Housekeeping of uploads and readings | A write the guards refuse leaves no uploaded file (a per-request ledger, removed on a 4xx/5xx); a document reading nobody saved is deleted with its file after 24 hours (hourly sweep); a number the runtime handed out is never handed out again (`number_counters`) | Built | `web.discardRefusedUploads`/`noteUpload`, `data.Store.ExpireExtractions` + `cmd/server.sweepExtractions`, `data.Store.NextNumber`; `web.TestDiscardRefusedUploads...`, `web.TestRouterMountsTheUploadLedger`, `data.TestStore_ExpireExtractions`, `data.TestStore_NextNumberIsNeverHandedOutAgain`. **Not built:** a test of the sweep's file removal (no database test in `cmd/server`) |
| Stamped field (`stamp:`) | A Field whose value the runtime writes when the record is created, never entered: the acting user on a `person` Field (`stamp: current_user`), the day on a `date` Field (`stamp: today`) | Built | `data.TestApplyStamps`, `web.TestTaskDetailCommentsStampTheActingUserAsAuthor`, `web.TestCarryForwardStoredKeepsAStampedFieldsStoredValue`, case `daily_report` |
| Dataset + Dimension + Measure | A named semantic data definition over one Machine's records (007 §7.2): an optional `dimension` to group by (§7.3), and one or more `measures` that count records, sum a number Field, count a Field's distinct values, or derive a percentage of two other Measures (§7.4), each optionally filtered by a `where` predicate | Built (`count`/`sum`, and `count_distinct` and the derived `percentage`) | `TestEveryCastRoleProvidesItsEngineDatasets`, `TestDeclaredPageFilesEachTaskInItsOwnBucket`, `TestStore_ListRecordsSelectGroupsAlternativesAndFindsEmpty` |
| Sort by the related record's column (`sort: [{field: fld_list, by: sort_order}]`) | A list can be ordered by a column of the record it points at, such as tasks by their list's position. | Built | `domain.SortKey.By`; `composition.TestSortKeysForOrdersByTheRelatedRecordsColumn`, `metadata.TestValidate_sortByTheRelatedRecordsColumn`, the project-tasks scenario `the-table-lists-in-the-boards-order` |
| Parent status rollup | A parent's status follows its children: one value held by any child, or another held by all of them, decides it. | Built | `internal/web`, `internal/action.DocumentStatus`, `domain.Rollup` |
| Notification (in-app + email) | An event sends an in-app notification, and email if the recipient allows it, to a person Field, everyone holding a role, or a group. | Built | `domain.Notify`, `registry.Services`, `internal/execution.sendNotification` |
| Ordered activation | A Machine declares that its records are acted on in order: one is locked while a sibling earlier in the order is still open, and only when the parent record's own mode says ordering applies | Built | `internal/conformance.TestApprovalStepDeclaresSequencing` |
| Action | A named business operation beyond a plain field write, with cross-record side effects -- and, one that **declares what it writes** (`actions:`) | Built (two shapes; effects declared, side effects still Go) | `internal/conformance.TestDocumentStatusIsDerivedNotSettable`, `internal/web.TestDecideStep_writesTheFieldsTheMachineDeclares`, `TestDocumentApprovalFieldCouplingOnlyShrinks` |
| Saved approval flow shape (`flow_template:` / `flow_template_step:`) | Two Machine-level blocks naming the Fields of a remembered approval flow: the Field a flow is keyed by plus the mode it recalls, and a row's template link, order, label, actor, actor kind and Group. Validated against the declaring Machine's own Fields and types | Built | `web.TestApprovalFlowTemplate_overMachinesThatNameTheirFieldsDifferently`, `TestDocumentApprovalFieldCouplingOnlyShrinks` |
| Signature shape (`signature_placement:` / `signature_store:`) | Two Machine-level blocks naming which Fields hold a signature and where it sits: an Approval Step's own image plus its page/x/y/width, and a signature store's owner/image. Validated against the declaring Machine's own Fields and their types (`file` for images, `number` for coordinates) | Built (Stage D) | `action.TestStampFor_overAMachineThatNamesItsPlacementDifferently`, `composition.TestBuildPlacement_overAMachineThatNamesItsPlacementDifferently`, `web.TestDecideStep_writesTheFieldsTheMachineDeclares` |
| Workflow binding (`workflow:`) | An Application declares which runtime workflow engine it runs on and which of its own Machines plays each role in it, in place of the engine matching ids -- and every handler, composition and Page then asks for a Machine **by role** rather than by id | Built | `internal/conformance.TestWorkflowEngineEngagesUnderAnyApplicationAndMachineNames`, `TestUnboundMachinesAreNotTheEngines`, `TestClosedRegistryMembersAreActivatedByMetadata` |
| Permission | Record-scoped authorization on an Action: the acting identity must be the value of a declared `actor_field` | Built (governs `decide`/`edit`/`delete`) | `mch_approval_step`'s `prm_decide_own_step`/`prm_edit_own_step`/`prm_delete_own_step`, `authorization.AllowsAction` |
| Dynamic actor gate | A **record** chooses, at write time, which kind of actor gates it: one named person or a whole Workspace Group's membership. Three keys on a Permission (`actor_type_field`/`actor_user_field`/`actor_group_field`) beside the existing `actor_field` | Built (CAP-F24) | `domain.DynamicActorGate`, `authorization.allowsOne`, `domain.Actor` |
| Parent actor gate (`parent_actor:`) | A Permission requires the acting identity to be the value of a `person` Field on the record a relation Field points at -- "only this Document's submitter may add a step to it" declared on the step | Built | `authorization.TestAllowsActionWithParents*`, `web.TestAddingAStepIsRefusedToAnyoneButTheDocumentsSubmitter` |
| Per-Workspace reload and snapshots | A Workspace admin reloads one Workspace's files without a restart; a file that does not load changes nothing. A snapshot is taken before an install or publish, and can be restored. | Built | `cmd/server.TestReloadWorkspace`, `installer.TestSnapshotWorkspace*`, `installer.TestRestoreSnapshot_*` |
| Dry-run validation and preview of metadata changes | A changed file is validated on a copy of the Workspace and shown as a diff before it is applied. A failed apply is rolled back. | Built (server side, the screen for a pasted file, and the files panel on the assistant's review page) | `installer.TestValidateFiles_*`, `installer.TestStageWorkspace_*`, `installer.TestApplyFiles_*` |
| Transition | One declared edge of a Machine's own state model: a named move of a status Field from one declared option to another, and which Action performs it (`""` for one the runtime performs itself) | Built | `domain.Transition`, `behavior.CheckTransitions`, `metadata.validateTransition` |
| Ordered Lists | A Machine's records used as a board's real, renameable, reorderable columns (replaces a fixed status enum) | Built | `mch_list`, grouping `mch_task`'s board |
| Sort order | Explicit per-Machine ordering (`sort_order` column), assigned at create time | Built | Every Machine — `internal/data.Store.CreateRecord` |
| Card tags (`card_tags:`) + the `color` card role | Tag chips on a board card, through a join Machine; the tag Machine declares its name and its colour from a closed palette. | Built | `mch_task` → `mch_card_label` → `mch_label`; `rendering.tagChip`/`tagClasses`. `mch_label.fld_color` was free text before this and is a `status` now |
| Record detail extras (`composition.Loader.RecordExtras`, `rendering.RecordExtras`) | A record's page shows its tag chips and its history, newest first. | Built (design, partial) | `rendering.TestRecordDetail_CopyPanel*`, `web.TestCopyRecordMakesANewRecordFromTheSource`, `rendering.TestRecordDetail_ActionsMenu*` |
| Completion (`completion:`) | Which status value means finished. Cards use it for the date pill and the completion circle. | Built | `mch_task`'s `fld_status`/`done`; `composition.IsComplete`, `experience.ResolveCardDate`. The Dashboard's `taskStatusDone` literal (`composition/pages.go`, P3) has **not** migrated to it yet |
| Status categories (`status_categories:`) | Each option of a status is start, active, attention, done or stopped; badges take their colour from it. | Built | `GeneratedMachine.StatusCategories` |
| Work queue (AI input `queue:` on a new menu entry, `aiassist.GeneratedQueue`) | The AI assistant's recipe for a work queue: counts, sections by due date or status, a create form and move buttons, written as ordinary `datasets:` and `page:`. | Built | `internal/aiassist/queue.go`, `TestQueue_*`, `TestQueueCorpus_helpdeskMaintenanceAndLendingComeOutAsQueuePages` (Helpdesk, Maintenance, Lending all load, lower and carry the queue page). A new item only: giving an existing entry a queue is refused. Free-form page YAML is not an assistant input |
| SLA badge | A machine-level `sla_field` date Field rendered as OVERDUE / "N day(s) left" instead of a plain date | Built | `mch_document`'s `fld_due_date`, `internal/experience.EvaluateSLA` |
| Activity log | Append-only event record, written as a plain Machine (not a new DataSource kind), on a triggering write | Built | `mch_activity`, `internal/web`'s `logActivity` — Document submission/decision, Task/Project creation, SLA breach (`internal/composition`), and Task status moves via the declared `evt_task_status_changed` Event above |
| Field default value | A Field's declared `default:` fills in a value a create leaves empty (absent, nil, or `""`) — create-only, never re-applied on update. A date may default to `$today[±n]`, a person to `$current_user` | Built | `mch_task.fld_status: default: todo`; `domain.Field.Default`, `data.ApplyDefaults`, called from every create path -- including, the notification and activity rows a declared Event writes (`execution.createDeclared`; `TestRunCreateEvents_notificationCarriesItsDeclaredDefaults`). Before that, Event-written notifications carried no `fld_read` and were never counted unread |
| Install a template into a Workspace (`internal/installer`) | A ready-made Application in the library is copied into a Workspace's own directory, with any id that Workspace already uses renamed on the way in | Built | `internal/web.TestInstallApplication_endToEndOverACollision`, `installer.TestPlanInstall_refusesASecondInstallOfTheSameApplication` |
| Application plurality | A Workspace declares several Applications, each in its own file, selecting Machines by id from the Workspace's own set and carrying its own navigation | Built | `internal/conformance.TestInstalledApplicationsAreCopiesNotSharedFiles` |
| Current-Application resolution | Which Application a request is in, resolved per request from the route | Built | `web.currentApplication`, `rendering.CurrentApplication(ctx)`, `/machines/{machineID}/...` |
| `show_nav` | An Application declares whether it renders persistent menu chrome | Built | `metadata/applications/document-approval.yaml`, `nav-metadata.js`, `applicationDoc.ShowNav` |
| `title:` / `description:` on a navigation item | A screen's own `<h1>` and the sentence under it, declared beside the menu `label:` that names it | Built | `TestRenderingHasNoHardcodedPageHeading` |
| `icon:` | An Application or a NavigationItem names an icon from a closed set (`domain.KnownIcons`), drawn by the runtime as inline stroke SVG | Built | `metadata/applications/*.yaml`, `rendering.icon` |
| `SettingsHub` / `SettingsHubMember` | A navigation item marks itself as an Application's Settings landing page, or a member reached from it, rather than from the main menu — both excluded from `appshell.templ`'s tab strip/bottom bar. **The page is drawn generically**: route `/settings/<hub id>`, one handler (`web.showApplicationSettings`), Access present iff `roles:` is non-empty, Configuration one row per member item, About from the Application's own name/description/counts | Built (generic) | `TestSettingsHubNamesNoApplication`, `TestNavigationRoutesAreRegistered` |
| Application roles | An Application declares its own role vocabulary (`roles:`), and a member holds one role per Application | Built | `metadata/applications/document-approval.yaml`, `project-management.yaml`, `domain.Application.Roles` |
| Groups | A named set of Workspace members that holds Application roles of its own — assign once, then manage membership | Built | `migrations/009_workspace_groups.sql`, `data.Group`, `internal/web/groups.go` |
| Workspace scoping | `records.workspace_id`, carried on `context.Context` (not a `Store` struct field, which was tried and reverted for leaking data across a per-request scope) and enforced on every read/write; a tampered `workspace_id` is rejected | Built | `data.WithWorkspaceScope`, `migrations/004_workspaces.sql` |
| Declared page (`page:` on a navigation item) | A menu item declares its screen's body as a tree of `layout:`, `static:` and `component:` nodes. Lists, figures, links, filters, grouping and calendars bind to declared Datasets; see the [writing guide](../reference/pages.md). | Built (read-side Binding only; record lists and `link`) | `TestDeclaredPageRendersItsBindingAsRows`, `TestDeclaredPageQueryCostIsFlatInRecordCount`, `TestDeclaredPageListsRecordsFromTheMachinesProjection` |
| Every Machine answers for its record page | A Machine has a designed page for one record (`record_of:` on an Application's navigation item) or says `record_page: none`. What an Application still owes may only shrink. The all-Fields page is an admin's: a member who opens it is taken to the designed page, and it is served to them only where none exists | Built | `TestEveryMachineHasADesignedRecordPageOrSaysItNeedsNone` |
| People of one record (`membership:`) | A record has a manager and a team of its own. The team is managed on a Members screen, people are invited by email, and only they can be named on the record. | Built | `TestFoundTeam`, `TestRecordTeamIsTheOwnersToTrim`, case `house_project` |
| Workspace page (`page:` on an item of the Workspace manifest's own `navigation:`) | A page that belongs to the Workspace instead of an Application, open to admins or to every member. | Built | `metadata/workspaces/default.yaml` |
| Runtime page (`metadata/runtimepages/<nav id>.yaml`, embedded) | The runtime's own screens declared as `page:` files and served at their own routes. | Built | `internal/metadata/runtimepages/` |
| Runtime action (`binding: {write: action, action: <name>}` on a `Form` or a `Button`) | A Form or Button on a runtime page that performs one operation from a closed list (groups, invitations, members, applications, reload, restore, archive). | Built | `internal/metadata/runtimepages/nav_workspace_groups.yaml` |
| Workspace Home | Home is a runtime page: the Applications the viewer can open; admins also see drafts and ways to add an application. | Built | `internal/metadata/runtimepages/nav_home.yaml` |
| Workspace files | Workspace admins view, check and replace the Workspace's files in the browser, with the loader's verdict and a diff before anything is applied. | Built | `internal/metadata/runtimepages/nav_workspace_files.yaml` |
| Install Application (template library) | Ready-made templates, each saying what it brings, what will change and why it cannot be installed here, if it cannot. | Built | `internal/metadata/runtimepages/nav_install_application.yaml` |
| Application members (`/settings/<hub>/members`) | One members page for every Application: who has access, and each person's role. | Built | `internal/metadata/runtimepages/nav_application_members.yaml` |
| Workspace settings hub | Workspace settings: the settings sections, reload and snapshots, and archiving the Workspace. | Built | `internal/metadata/runtimepages/nav_workspace_settings.yaml` |
| Application Builder shell, read only | `/builder/{app}` (admins): a tree of the Application's parts, a live preview of the application and an inspector with Settings, Ask AI and Code. Changes are staged as a draft, then published or discarded. | Built (first slice) | `nav_builder.yaml`, `web.builderNodesProvider`, `pageprops.Addable` |
| Member's own screen (access, deactivate, effective access) | One member's page: their Workspace role and role per Application, deactivate and reactivate, and what they can do once their groups are counted. | Built | `internal/metadata/runtimepages/nav_workspace_member.yaml` |
| Members (list, invite, revoke, search) | Invite, revoke, search and list members and pending invitations. | Built | `internal/metadata/runtimepages/nav_workspace_members.yaml` |
| Group's own screen (members, roles, delete) | One group's page: its members, its role per Application, and delete. | Built | `internal/metadata/runtimepages/nav_workspace_group.yaml` |
| Dynamic action inputs and `multiselect` | A runtime page's Form can offer a member checklist or one role select per Application, decided per request. | Built (runtime Forms) | `internal/composition/declaredpage.go` |
| Collection `block` | Built. Each item is one full-width column instead of a run of inline parts that wrap: what a record's whole screen needs, and a row that spreads its parts to both edges. Not combined with `ordered` | Built | `internal/metadata/runtimepages/nav_workspace_group.yaml` |
| Card roles `subtitle` and `detail` | Built. The second and third lines a record says under its title (a count, a role, an address): plain text of any Field, drawn by a page with `from: {text: subtitle}`. First consumer: a Group's member count and grants | Built | `internal/metadata/runtimemachines/mch_group.yaml` |
| Groups (list, create) | Built as a runtime page: `/workspace-groups` is `internal/metadata/runtimepages/nav_workspace_groups.yaml` (a `split` with `aside: compact`, a `NavList` sidebar, a Disclosure holding a `create_group` Form, a Collection over `ds_runtime_groups`) | Built | `internal/metadata/runtimepages/nav_workspace_groups.yaml` |
| Runtime Machine (`runtime: <source>` on a Machine, `internal/metadata/runtimemachines/*.yaml`, embedded) | Read-only rows the runtime provides (groups, members, invitations, templates, snapshots and so on) that only the runtime's own pages may list. | Built | `internal/metadata/runtimemachines/mch_group.yaml` |
| Record `link` role and `created:label` (`card_fields` role `link`; derived `from: {text: "created:label"}`) | A card can link to an address held in a text Field, accepted only when it is a safe path of this site, and show when a record was created. | Built | `mch_notification` (`metadata/notification.yaml`) |
| Bulk transition (`binding: {dataset, write: transition, all: true}` on a `Button`, with `becomes:`) | A "mark all" Button moves every record of a list that the viewer may move; a record that refuses stays as it was. | Built | `internal/metadata/runtimepages/nav_notifications.yaml` |
| Viewer condition (`when: {viewer: workspace_role, is: admin|member}` on any page node) | A part of a page is drawn only for admins or members. It is not a permission. | Built | `metadata/workspaces/default/applications/helpdesk.yaml` |
| Workspace condition (`when: {workspace: applications, is: none|some}`, or `is_not:`, on any page node) | A part of a page is drawn only when the Workspace holds, or does not hold, an Application, as Home's welcome does. | Built | `ir.TestLowerWorkspaceCondition*` |

---

## Experience / Rendering

| Capability | Status | Proven by |
|---|---|---|
| Declared Views: a Machine names several arrangements of its own records, each addressable by `?view=vw_...` | Built | `mch_document` declares `vw_document_table` + `vw_document_cards`; an undeclared id 404s (`internal/web.resolveView`) rather than silently rendering another arrangement. A query parameter, deliberately not a route: a View decides what renders inside the page, never which shell |
| View type `table` (flat list + inline create/edit/delete) | Built, default | Every Machine that declares no `views:` at all |
| View type `board`, grouped by a status field's Options | Built | (superseded on Task by the relation-based case below, but still the default board behavior for any View that groups by a status field) |
| View type `board`, grouped by a relation field (ordered Lists) | Built | `mch_task`'s `vw_task_board` groups by `fld_list` |
| View type `cards` — every record rendered through its Machine's own `card_fields` | Built | `mch_document`'s `vw_document_cards`. Projection's first consumer whose output varies per record; changing a `card_fields` row changes what the cards show with no Go touched |
| Record detail page (`GET /machines/{id}/records/{id}`) | Built | One route, three renderings depending on requester — direct nav / HTMX-detail-context / HTMX-row-context |
| File download with original filename (`GET /uploads/*`) | Built | `Content-Disposition` names the real filename, not the storage key |
| Dashboard (declared `page:`) | Built (declared, K15 Dashboard D4) | `GET /pages/nav_dashboard`, `composition.DashboardData`, `rendering.DashboardPage` |
| My Tasks (personal work queue: Overdue / Next 7 days / Later / Completed, each row a title link + project + date pill + list pill + tag chips + a Mark done / Reopen button) | Built as a declared page | `TestPerViewerDatasetsScopeByIdentity` |
| Work-queue pages for the sample Applications: Helpdesk, Accounting, Maintenance and Lending each declare a work-queue page in metadata alone. Not built: a create form over reference or group Fields, and grouped sums. | Built | `metadata/workspaces/default/applications/{helpdesk,accounting,maintenance,lending}.yaml` |
| Generic Machine page: Records first in the selected View; the Machine id and Fields schema table below them for a Workspace admin only; a status cell is a badge toned from `status_categories:` (neutral without) | Built | `rendering.MachineBody`, `showMachineSchema`, `domain.Machine.StatusTone`; `machinescreen_test.go` |
| One status tone everywhere: `domain.Machine.StatusTone` is the one reader of `status_categories:` for drawing: the generic list's cell, a declared Table's status cell (by role or by Field), the derived role `status:tone` a Collection's StatusBadge may read, and the record's own page (whose status is now a badge, not plain text) | Built (Example Studio step 1.1) | `TestStatusToneFollowsDeclaredCategories`, `ir.TestTableCellsTakeTheToneTheDataPlaneResolved`, the production-contracts scenario `contract-list-columns`/`contract-detail-status-badge` |
| Board Settings (Lists/Labels overview, links to their own Machine pages) | Built (declared `page:`) | `GET /pages/nav_board_settings`, `composition.BoardSettings` |
| Calendar (a `page:` with week stepping; no month view in this sample) | Built | `GET /pages/nav_calendar` (`GET /calendar` was removed) |
| Approval Inbox (one-screen worklist, SLA filter chips, plus "My Documents" and "Assigned to me") | Built, hardcoded to one Machine pair | `GET /approval-inbox`, `rendering.ApprovalInboxPage`, `composition/approval.go` |
| Approve/Reject action bar | Built, hardcoded to one Machine | `mch_approval_step`'s own detail page only; Approve is gated on a signature being on file (below) |
| Signature capture on Approve (draw on a canvas the first time, optionally remember it) | Built, hardcoded to one Machine pair | `detail.templ`, `internal/web/approval.go`, `internal/web/signing.go` |
| Approval progress stepper (done / current / waiting, replacing the generic child-collection table on a Document's detail page) | Built, declared `stepper` View | `domain.ViewStepper`, `domain.Machine.StepperView`, `internal/rendering/approvalstepper.templ` |
| PDF page-to-image rendering | Built | `internal/pdf.PageCount`/`RenderPagePNG`, pure-Go (`richardwilkes/pdfview`); served by `GET .../pdf-preview` |
| Signature-coordinate placement (drag a marker over a rendered PDF page) | Built, hardcoded to one Machine | `GET .../signature-placement`, `rendering.SignaturePlacementPage` |
| Document submission wizard (Document + its own Approval Steps created together, dynamic flat approver picker) | Built, hardcoded to one Machine pair | `GET /documents/new`, `POST /documents`; add is htmx, reorder/remove are `approvers.js` and which picker a row shows is CSS (no server-meaningful state until the whole form submits) |
| PDF signature compositing (burn each approved step's signature image onto the Document at its declared page/x/y/width) | Built, hardcoded to one Machine triple | `action.CompositeSignatures`, `internal/web/signing.go` |
| Approval-status banner (full-width, top of page 1, black Courier text on a translucent light-purple band, growing one line per approval) | Built, hardcoded to one Machine pair | `action.ApprovalStatusBanner`, `internal/action/banner.go`, `action.CompositeStatusBanner` |
| Request checklist at review | With every proposed change the assistant lists what was asked and marks each built, partial or missing, naming the parts that do it. The review shows the list; "Built" is said only when those parts exist (not that they behave as asked). A partial or missing one is recorded as a capability gap even when the assistant names none | Built | `aiassist.TestRequirementsAreCheckedAgainstTheChange`, `aiassist.TestAnUnbuiltRequirementIsAGap`, `rendering.TestReviewSaysWhatOfTheRequestWasBuilt` |
| Trial before an assistant publish | On Publish the proposal is loaded in a throwaway copy, one record of each of its Machines is saved the way its create form saves one and each of its screens is opened as each role, in a transaction that is rolled back. A failure publishes nothing and goes back to the assistant; an update is not blamed for what already fails. No rule runs and nothing is sent. Not run for a draft of the Application Builder | Built | `web.TestATrialFindsWhatCannotBeSaved` |
| AI Metadata Assistant — a conversation, backed by the Gemini API, that proposes a brand-new Application or a purely-additive change to one already installed: Built (composable-only, additive-only) | `web.TestGeneratedStatusFilterIsDrawnAndFiltersByTheTile`, `web.TestGeneratedListsShowEachViewerTheirOwnRecords`, `web.TestGeneratedBoardIsDrawnByTheRuntime` | Describe an application in conversation; the assistant drafts it, shows its screens and what it cannot build yet, asks who may open it, and publishes. Every Machine it adds comes with a designed page for one record (title, steps and their buttons, edit form, chosen facts, child lists with an add button, history), or says its records are edited on their parent's page. A recent publication can be taken back. |
| Apps Builder edit operations | The builder's list of named operations (rename, required, default, options, Fields, Permissions) goes through the assistant's one write path: nothing is written by a plan, and removing what holds records is refused. |  |

Every screen above composes in `internal/composition` and renders from `internal/web`: a handler
resolves what the request carries, asks composition for the page's content, and renders it. The
joins, rollups and SLA bucketing behind these pages are ordinary unit-tested functions, not
handler bodies.

### Shared rendering components

The reusable pieces the screens are assembled from, all in `internal/rendering`.

**When a row belongs here (and when it doesn't):** A shape is written inline in
its one Page first; it earns a row here only once a second, genuinely different Page needs the
identical shape and a markup-diff proves nothing is lost in generalizing it — premature promotion
has its own cost, so staying page-internal is the correct default, not a gap, until that's proven.

**Kind** says what a row is: a **registered Component** (`registry.Components`, a §13 contract a `page:` can
declare), a **layout primitive / static node** (007 §12.2/§12.6, also declarable), a **class reader** (a Theme role
mapped to classes), a **shell**, a **shared fragment** (reused templ, not declarable), or **page-internal** (one
screen, cataloged on purpose). **YAML** says whether a `page:` can name it. Added, with
three rows that are not components moved to the table below.

**Status of a registered Component** (`experimental`, `stable`, `deprecated`) is on its contract and is shown, one row each, in
`writing-guide.md` §12.1a's status table, not here: this table says what a row *is*, that one says how far to rely on it.
`conformance.TestEveryRegisteredComponentIsInCapabilities` requires every registered Component to appear in a row whose
Kind is `registered Component`.

| Component | Kind | YAML | What it renders | Where |
|---|---|---|---|---|
| `activityFeedListRow` / `sectionHeaderRow` | shared fragment | no | A composed page's event feed rows and section title. | `appshell.templ`; My Tasks, and the record detail page's History |
| `pendingApprovalCard` | page-internal | no | A pending-approval card of the Approval Inbox, with its SLA, approval progress and approver list. | `approvalinbox.templ`; Approval Inbox's worklist only — page-internal, not yet reused elsewhere |
| `foldedRest` / `longText` | shared fragment | no | Folds a long list or text behind a `<details>`, without script. | `controls.templ`, `detail.templ`; tested by `fold_test.go` |
| `filterChip` | page-internal | no | A query-param filter chip with its own count (no JS) | `approvalinbox.templ` |
| `approvalStepper` | shared fragment | no | A Document's own steps as done / current / waiting | `approvalstepper.templ` |
| `pdfThumbnail` | shared fragment | no | A Document's own PDF, page 1, as a small linked preview image | `detail.templ`; the Document detail page (reuses the `.../pdf-preview` route, no new route) |
| `detailBackLink` | shared fragment | no | A record detail page's own "← back" link: `routeByID("nav_approval_inbox")` for a Document/Approval Step (-- their generic Machine page is POC scaffolding, not a real destination), the generic Machine page for every other Machine | `detail.templ`; `RecordDetailPage` |
| `reviewSignaturePanel` | page-internal | no | Where each approver signs, drawn over the real document page, with how many have signed. | `reviewdocument.templ`; board 10's right column. Replaced `signatureConfirmation`, which stated the coordinates in prose because the Document detail page's inline placement block shows *every* step's marker and is pinned to page 1 -- neither of which answers "where does mine go" |
| `signatureModal` | page-internal | no | The dialog in which an approver without a saved signature draws one while approving. | `reviewdocument.templ` (moved from `detail.templ` in with its markup unchanged); `reviewDecisionBar`, shown only when `HasSignature` is false |
| `reviewDecisionBar` / `reviewProgress` / `reviewDocumentCard` / `reviewStepMarker` | page-internal | no | Board 10's own panels: SLA + Approve/Reject, the Approval Progress list, and the file card with View PDF / Download. Page-internal and marked so on purpose (Q1: one caller) -- `reviewProgress` is deliberately *not* `approvalStepper`, which still serves the Document detail page in `pageStyles`; they share the composed `[]StepApprover` and not the markup, because Preflight ties chrome to content | `reviewdocument.templ`; `ReviewDocumentPage` |
| `stackLayout` / `rowLayout` / `columnsLayout` / `gridLayout` / `splitLayout` / `panelLayout` / `sectionLayout` / `staticText` / `staticLink` / `pageHeader` | layout primitive / static node | yes (`layout:`, `static:`); `pageHeader` no | The layout primitives (`stack`, `panel`, `grid`, `split`, `row`, `columns`, `section`) and the static content kinds (headings, paragraph, link, message, note and others). Each takes only closed, named values, never a class or arbitrary property. | `conformance.TestLayoutRenderersHaveNoPerScreenBranch`, `TestLayoutVocabularyIsRenderedAndUsed`, `TestLayoutClassesStayInRendering` |
| `sheetLayout` (`layout: sheet`, `layout: panel` `frame:`) | layout primitive | yes | A printed A4 document: fixed black ink whatever the theme, ruled tables and boxed panels; `write: pdf` saves it. No image primitive yet. | `internal/rendering/layout.templ` (`sheetLayout`), `static/css/input.css`; the Time Card of `production-contracts.yaml` |
| `truncationNotice` | part of a registered Component (`Collection`) | via `complete: true` | Says that a list was cut at its limit, and at which number; drawn only on lists that claim to be complete. | `machine.templ`, `approvalinbox.templ`, `Loader.SelectDataset` |
| `statusBadge` / `slaBadge` / `avatar` | registered Component | yes (`StatusBadge`, `Avatar`) | A pill with a tone from a closed set (status, SLA) and a person's initials. Each caller maps its own words to a tone. | `domain.ComponentContract`/`registry.Components`/`BadgeSize`; `machine.templ`; `conformance.TestComponentRegistryAndRenderersAgree`, `TestRegisteredComponentsStayBounded`, `TestRenderingDoesNotReadTheClock` |
| `avatar` | registered Component | yes | A person's initials in a circle, with a required accessible name; a dashed edge means invited but not yet a member. | `domain.ComponentAvatar`/`AvatarSize`/`AvatarPresence`; `machine.templ`; `registry.TestAvatarContractRequiresAnAccessibleName`, `TestBothComponentsShareOneValidatorShape`, `rendering.TestAvatar_rendersEachCallSiteCombination` (three sites verified against a worktree baseline -- identical class *sets*, reordered, plus the added name; the `pending` variant has no outstanding invitation to render, so it is pinned by test instead) |
| `iconTile` | registered Component | yes | One icon on an Application's colour, in four sizes, with draft and assistant states. It is decoration; the name is drawn beside it. | `layout.templ` (`iconTile`, `iconTileSizeClasses`); `registry.iconTileContract`; any `page:` via `component: IconTile` |
| `dataTable` | shared fragment (§12.3 `Table`, unregistered) | no | The one HTML table: a required accessible name, column headers and rows supplied by the caller. | `table.templ`; `domain/table.go`; `conformance.TestNoHandWrittenTable` (zero floor), `rendering.TestDataTable_*` |
| `button` / `requestButton` | registered Component | yes | A button with a label and one of three variants, optionally posting a name and value, deleting, moving or changing status. | `controls.templ` (`button`, `requestButton`); any `page:` via `component: Button` |
| `tagChip` | registered Component | yes | A tag chip: a label and an optional colour from a closed palette. | `machine.templ`; board card, calendar, record detail, My Tasks, any `page:` via `component: Tag` |
| `progressRow` | registered Component | yes | A labelled bar for a value out of a maximum, with the numbers always written in words. | `progress.templ`; any `page:` via `component: Progress` (`approvalProgress` is a hand-written sibling, not a use) |
| `callout` | registered Component | yes | One message in a tinted box; the tone decides whether it is announced as an alert or a status. | `account.templ`, `deleteaccount.templ`; any `page:` via `component: Callout` |
| `diffView` | registered Component | yes | The difference between the current file and a proposed one, coloured by line. | `diff.templ`; any `page:` via `component: Diff` |
| `emptyState` | registered Component | yes | What a list says when it holds nothing; the text is required. | `emptystate.templ`; `approvalinbox.templ`, `groups.templ`; any `page:` via `component: EmptyState` |
| `disclosure` | registered Component | yes | A panel that opens to show a short form, as a native `<details>`. | `disclosure.templ`; `groups.templ`, `workspacemembers.templ`; any `page:` via `component: Disclosure` |
| `segmentedControl` | registered Component | yes | A row of mutually exclusive views of the same page, as links. | `segmentedcontrol.templ`; `machine.templ` (`viewSwitcher`); any `page:` via `component: SegmentedControl` |
| `popover` | registered Component | yes | A floating menu or dialog under a trigger, native and without script. | `rendering.TestPopover_*`, `TestForm_drawsCancelAndPinsItsRowOnlyInsideADialog`, `TestEveryInlineScriptIsAListedException` |
| `table` | registered Component | yes | A records table: columns are Fields, roles or record templates; row actions appear only where the viewer may act; grouped figures with totals. | `table.templ`; `ir/table.go`; any `page:` via `component: Table` |
| `filterChips` | registered Component | yes | Filter chips over one query parameter, each with the number of records it lists. | `filter.templ`; `ir/filter.go`; the production-contracts scenario `chips-count-and-all-lists-everything`, `a-chip-narrows-and-keeps-the-search`, `the-overdue-chip` |
| `filterSelect` | registered Component | yes | The same filter as a drop-down, for many values. | `filter.templ`; `ir/filter.go`; the production-contracts scenario `the-category-drop-down` |
| `actionBar` | registered Component | yes | A page's primary actions, placed in the header opposite the title. | `declaredscreen.templ`; `controls.templ` `linkButton` |
| `toggle` | registered Component | yes | A record's completion circle: one button that marks it finished or reopens it. | `controls.templ` (`toggle`, `completionCircle`); `internal/ir.lowerToggle`; `project_tasks` |
| `stepper` | registered Component | yes | **`Stepper`**: a record's place in its lifecycle (design: Draft — Active — Closed), an ordered list whose current step carries `aria-current="step"`. Its steps are derived from a status Field's options and categories (`steps:fld_x`, `composition.statusSteps`): passed done, current, the rest to come, a `stopped` option only when the record is there. `stable`: Example Studio's contract and plan pages | `stepper.templ`; `composition.TestStatusStepsMarkWhatIsPassedAndLeaveOutTheWayOut` |
| `navList` | registered Component | no (a runtime page names it) | The settings sidebar or hub, derived from the screens that declare a settings section. | `navlist.templ`; `ir.lowerNavList`; `composition.navigationSection` |
| `tree` | registered Component | no (a runtime page names it) | A list of records under folders taken from their titles, with the chosen row marked; rows may be dragged to rearrange a menu. | `tree.templ`; `ir.lowerTree`; `composition.titleLeaf` |
| `frame` | registered Component | no (a runtime page names it) | Another page of this site inside the page, used by the builder's preview, where a click selects the part. | `frame.templ`; `buildermode.go`; `appshell.templ` (`builderPreviewScript`) |
| `searchField` | registered Component | no (a runtime page names it) | A search box that sends its words back to the page under a query key. | `navlist.templ`; `ir.lowerSearchBox` |
| `form` / `formInput` | registered Component | `Form` yes; `Input` is emitted by lowering, never written | The write side of a page: a Form creates or edits a record through the same routes and rules as the lists, and Buttons delete, move or change its status. A viewer without permission gets no Form. | `domain.ComponentForm`/`ComponentFormInput`; `registry.validateForm`/`validateFormInput`; `ir.TestLower_formBecomesAFieldPerInputWithEverythingTheMachineDecided`; `web.TestDeclaredPageFormCreatesARecordThroughTheGenericRoute`; `metadata.TestWriteBindingIssues`; `metadata.TestUpdateBindingIssues`; `web.TestDeclaredPageRenameFormPatchesTheRecordItSitsBesideAndStartsAsItsName`; `conformance.TestEveryAcceptedNodeTypeHasAWalkerArm` |
| `metric` / `collection` / `field` / `uiNode` / `headerTree` | registered Component + UI IR walker | `Metric`, `Collection`, `Field` yes; `uiNode`/`headerTree` no | The intermediate tree a page is lowered into and validated as, with the Metric, Collection and Field components it draws. | `internal/ir`; `ir.TestValidateRejectsAllFiveMandatoryFaults`; `conformance.TestEveryAcceptedNodeTypeHasAWalkerArm`; byte-identical across all 12 affected screens (8 header, 4 tiles) |
| `domain.Theme` / `radiusClass` / `weightClass` / `textClass` / `layoutGap` / `borderClass` / `toneClass` / `inkClass` / `backgroundClass` | class reader (Theme) | via `theme:` in a Workspace manifest | The Theme: radius, type size, weight, colour and other tokens a Workspace can override in its manifest, including dark mode. An unknown role is a load error. | `internal/domain/theme.go`; `internal/domain/colour.go`; `internal/metadata.resolveTheme` (validates both closed sets); `installer.WorkspaceManifestCheckDoc` (the mirror this key broke within minutes — third instance) |
| `reviewStatusPill` | page-internal | no | A document's status as a coloured pill. | `reviewdocument.templ`; `ReviewDocumentPage`'s own header, and `approvalinbox.templ`'s `assignedTable` |
| `settingsRow` / `settingsPlaceholderRow` | shared fragment | no | A settings row: a linked section, or one marked "Not built yet". | `appsettings.templ`; `ApplicationSettingsPage` (its own lists are `settingsLists`/`settingsSection`/`settingsListRow` -- the divided-surface twin of this row, board M06a -- and `settingsSidebar` on desktop, all from a `SettingsHubView`; `settingsRow` stays the Workspace Settings sidebar's row) and `WorkspaceSettingsPage` |
| `roleMatrixApp` | page-internal | no | An Application's card of who can do what, per Machine. | `rolematrix.templ`; `appsettings.templ`'s `ApplicationSettingsPage` (one Application, reused as its content pane on desktop and its detail view on mobile) |
| `signaturePlacementBlock` | shared fragment | no | The drag/place/width Component itself (document, steps, relations, page, totalPages -- a bounded contract, 007 §12.3), factored out of `SignaturePlacementPage` so a second Page could compose it too --, promoted here now that a second, genuinely different Page needs the identical shape, per this table's own promotion criterion | `signatureplacement.templ`; `SignaturePlacementPage` and `detail.templ`'s `RecordDetailView` (Document's own detail page, gated by `DocumentSignaturePlacement != nil`, fail-open on a PDF read error) |
| `boardScreen` / `boardLayout` / `boardCard` / `cardComposer` / `newCardPopover` / `boardSummary` / `machineHeading` | shared fragment | no | A board view: columns by a status or reference Field, cards with tags, date and avatar, quick edit, completion, and moving cards by drag, touch or menu. Not built: moving to another board, copy, watch, archive. | `machine.templ`; `internal/rendering.TestBoardScreen_*`, `internal/web.TestBoardComposerCreatesACardInItsColumn`, `TestBoardCardPatchChangesOnlyWhatItNames`, `TestBoardCardMoveWritesListAndPosition`, `TestBoardScreen_moveOffersEveryRealListAndNeverOther`; the same move from a Task's own page: `internal/web.TestTaskDetailMovePanelMovesTheCardThroughTheBoardView`, `composition.TestRecordExtras_Move*`, `rendering.TestRecordDetail_MovePanel*` |
| `fieldInput` | shared fragment | no | One Field's input control, chosen by its type. | `controls.templ` (moved there, beside the vocabulary it renders with); `RecordEditRow`, `createFormRow`, and `detail.templ`'s `RecordDetailEdit` |
| `fileLink` | shared fragment | no | A `file` Field's stored value rendered as a download link | `controls.templ`; `RecordRow`, and `detail.templ`'s `RecordDetailView` |
| `csrfHiddenInput` | shared fragment | no | The CSRF double-submit hidden `<input>` every state-changing form carries | `machine.templ`; every pre-auth form (`login.templ`, `register.templ`, `forgotpassword.templ`, `resetpassword.templ`, `resendverification.templ`, `chooseworkspace.templ`), `workspacemembers.templ`, and `machine.templ`'s own generic create/edit rows |
| `appShell` / `appLauncher` / `launcherAppCard` / `headMeta` | shell | no | The page frame: application launcher, breadcrumb and account menu. | `appshell.templ`; every `appShell`-based screen |
| `applicationMenuRow` / `applicationBottomBar` / `moreSheet` | shell | no | An Application's own menu: a row under the header on desktop, a bottom bar with "More" on a phone. | `appshell.templ`; every `appShell`-based screen with a current Application |
| `sheetPanel` | shell | no | The shape the shell's menus share: a bottom sheet on a phone, a dropdown on desktop. | `appshell.templ`; `moreSheet`, `accountMenu`, `appLauncher` |
| `icon` | shared fragment | no | The named icons, drawn inline in the text's colour. An unknown name draws nothing and is refused at load. | `icons.templ`; the bottom bar, `moreSheet`, `launcherAppCard` and Workspace Home's Application tiles |
| `authPasswordToggle` | shared fragment (pre-auth) | no | Shows or hides a password. | `authshell.templ`; both password inputs -- `authPasswordField` (registration, set-password/accept-invite) and `login.templ`'s own sign-in field |
| `authShell` / `authCard` / `authError` / `authFooterNote` / `authField` / `authPasswordField` / `authSubmit` | shell (pre-auth) | no | The pre-auth page kit: `pageShell`'s counterpart for screens with no Workspace or Application chosen yet, so nothing to project a navigation from — a centered brand lockup over one white card, plus the labelled control, primary button and footer-note shapes those forms repeat | `authshell.templ`, `static/css/app.css` |

### Architecture notes kept beside the inventory

| Topic | What it is | Where |
|---|---|---|
| Cross-document precedence map (`composable-runtime-architecture-map.md`) | Which document wins when two overlap, and the rules for adding a composable capability. | `composable-runtime-architecture-map.md`; `conformance.TestConceptDocsCiteDocumentsThatExist` |
| Capability lifecycle governance (`capability-lifecycle.md`) | The admission test, the definition of done, quality gates and the proposal template for a new capability. | `capability-lifecycle.md`; cited by 001, 002, 003, 007; `conformance.TestConceptDocsCiteDocumentsThatExist` |
| Field types carry what they are (`domain.FieldTypeSpec`) | Each field type's label and needs, declared once and used by the assistant's description of the types. | `domain.FieldTypeSpec`/`FieldTypeLabels`, `aiassist.fieldTypeSentence`; `aiassist.TestComposableSurfaceRendersEveryFieldType` |

### Styling

- Every page uses one stylesheet, `static/css/app.css`, built from `static/css/input.css` and committed, so building the
  server needs neither Node nor Tailwind.
- Class names are written literally in `.templ` files; Tailwind does not see a name assembled at run time or written in a
  `.go` file.
- Stylesheets and scripts carry a content hash in their address and are cached for a year; the service worker proxies
  nothing it does not need to.
- Controls, surfaces, tiles and dividers each read one class reader in `controls.templ` or `layout.templ`, which follow the
  Theme. Tests under `internal/conformance` hold the few hand-written exceptions.
- Sign-in and registration screens use larger controls on purpose.

### Menus

- A Workspace's menu is the Applications in it, plus the way to other Workspaces; it is not declared.
- Routes and labels of the runtime's own screens live in `domain.RuntimeScreens`.
- An Application declares its own menu; `visible_to:` limits an entry to some roles.
- `show_nav` is still accepted and changes nothing.

Not built: comments on a task, joining, watching or archiving a card, moving a card to another board, a month view with
drag to reschedule in the sample calendar, and reordering inside Board Settings.

---

## Authorization

| Capability | Status | Notes |
|---|---|---|
| Session-cookie auth, gating every route except `/health`, `/login`, `/register`, `/verify-email`, `/resend-verification`, `/forgot-password`, `/reset-password`, `/choose-workspace`, `/choose-workspace/restore` | Built | `internal/authorization`, HMAC-signed cookie; `requireAuth` group in `internal/web.Routes` |
| Archived-Workspace read-only gate | Built | Every write in an archived Workspace is refused, except signing out, switching, creating and restoring a Workspace. |
| Identity owns name, email and credential | Built | A person's name belongs to their account and only they change it; a signed approval keeps the name as it was when signed. |
| Real identity resolution (session names an actual `mch_user` record) | Built | Per user; `requireAuth`'s Workspace fallback for a non-user subject is `DefaultWorkspaceID` |
| Per-user login (distinct bcrypt-hashed passwords per person) | Built | `internal/auth`; registration (`POST /register`), blocking email verification, real per-user credential storage |
| Self-service password reset | Built | `GET`/`POST /forgot-password`, `GET`/`POST /reset-password` — `internal/web/passwordreset.go` |
| Workspace membership + invite, gated to Workspace admins | Built | `GET /workspace-members`, `POST /workspace-members/invite`, `GET`/`POST /workspace-members/{id}/edit` — `requireWorkspaceAdmin` |
| Application-level access (a role is required to enter at all) | Built | An Application that declares roles can be entered only by someone holding one of them. |
| Record access (`access:` on a Machine) | Built (records, the files they hold, their history and who is notified of them) | `access: { read: [group \| person \| app_role] }` or `access: { from: <relation> }` — `domain.AccessRule`, checked at load (`metadata.validateAccess`), applied as part of every record statement's `WHERE` in `internal/data` (`access.go`), so lists, counts, Datasets, lookups by id, updates and deletes agree; a Workspace admin sees everything. `data.TestRecordAccessCoversEveryRead`, `conformance.TestEveryRecordStatementAppliesAccess`, `data.TestHistoryAndNotificationsFollowTheRecord` |
| Workspace-role Action permission (declared) | Built | A Permission can require the Workspace role `admin`. Being an admin satisfies that requirement and bypasses nothing else. |
| `create` as a governed Action | Built | Creating a record is checked like other actions. |
| Append-only Machine | Built | `append_only: true` refuses every change and delete of a Machine's records, for everyone. |
| Role-based Action permission (declared) | Built (CAP-P01) | `roles:` on a Permission requires one of those Application roles, held directly or through a group. The loader refuses a role nobody declares. |
| Declared transition model | Built | `transitions:` declares which status moves exist and who performs them; any other move is refused. |
| Record-scoped Action permission (declared) | Built (one shape, three Actions) | `permissions:` with `actor_field:` allows an action only to the person that Field names; buttons are hidden wherever the route would refuse. |
| `POST .../decide` assignee check | Built | `mch_approval_step`'s `prm_decide_own_step`; independent of, and evaluated before, the sequencing rule (`CanDecide`, `422`) |
| Machine-level / CRUD permission | Built (record-scoped, declared per Machine) | Create, edit and delete are checked against the declared Permissions. A Machine that declares none is open to members who can open its Application. |
| Record-scoped *visibility* applied in the data plan | Not built | `/approval-inbox` fetches a whole Machine and filter by identity in Go — the shape 007 §20 names as the anti-pattern |
| Login rate-limiting | Built | `internal/web/ratelimit.go`, in-memory sliding window (10 attempts / 5 min), keyed by client address + attempted email; enforced on `POST /login`. Same shape also guards `POST /register` and `POST /forgot-password` (address-keyed) |

---

## Outbound email

| Capability | Status | Proven by |
|---|---|---|
| Pluggable Mailer (SMTP, with implicit-TLS/port-465 and STARTTLS support) | Built | `internal/mail.Mailer`; falls back to logging the message instead of sending when SMTP isn't configured, so registration/reset flows still work in dev without a real mail server |
| Email verification on registration | Built, blocking | `POST /register` sends a verification email; the account cannot sign in until `GET /verify-email` is completed |
| Self-service password reset email | Built | `POST /forgot-password` sends a reset link, consumed by `GET`/`POST /reset-password` |

---

## Machines currently defined

| Machine | Purpose | Fields | Constraints / Actions |
|---|---|---|---|
| `mch_user` | A person's participation in *this* Workspace | weekly capacity | Changing the member directory takes the Workspace role `admin`. Name, email and password belong to the account, not to this Machine. |
| `mch_project` | Project tracking | name, status, owner | `cst_project_done_no_open_tasks` |
| `mch_list` | Board columns | name | — |
| `mch_label` | Label catalog | name, color | — |
| `mch_category` | Master data contracts are grouped by (Production Contracts) | name, kind, contracts (counted) | Only an admin deletes one |
| `mch_contract` | A contract with cast, crew or a vendor | party, category, value, status, paid, terms | Edit/delete rules, numbered contract number, closing needs every instalment paid |
| `mch_contract_term` | One instalment of a contract | contract, due date, gross, status | Rolls its payment status up to its contract |
| `mch_payment_plan` | A plan that pays an instalment, with approval and proof | instalment, party, category, status | Rolls up to its instalment |
| `mch_po` | A printable purchase order generated from a vendor contract | contract, party, item, value | — |
| `mch_task` | Task tracking, board layout | title, status, assignee, due date, priority, project, list | Board layout |
| `mch_card_label` | Task↔Label join | task, label | — |
| `mch_attachment` | Task attachments | task, file | — |
| `mch_comment` | Task comments | task, body, author (stamped) | — |
| `mch_checklist_item` | Task checklist item | task, item, status | — |
| `mch_document` | Document approval workflow | title, document type, file, mode, status, due date, signed file | Aggregate status driven by its steps; `sla_field`; `fld_signed_file` written by the signature-compositing Action; `fld_document_type` |
| `mch_approval_step` | An approval step in a document workflow | document, sequence, assignee, approver type, approver group, decision, signature page/x/y/width, signature image | The `decide` action with sequencing; a signature captured at approval when none is saved. A step's approver is a person or a group. |
| `mch_activity` | Cross-machine event log | machine id, record id, summary, actor | Written by `logActivity`, never by a user form; **`append_only: true`** — never changed or removed once written, by anyone |
| `mch_notification` | A per-recipient in-app notification | recipient, message, link, read | `prm_edit_own_notification`/`prm_delete_own_notification`, both `actor_field: fld_recipient` — mirrors `prm_edit_own_step`'s exact shape. Written only by `domain.ServiceSendNotification`, never by a user form; shared/unclaimed by any one Application, like `mch_user`/`mch_activity` |
| `mch_signature` | Approver's own reusable signature image | owner, image | Only approvers keep a signature, and only their own. |
| `mch_approval_flow_template` | A saved default approval flow for one Document Type (CAP-V28, ROADMAP.md) | document type, mode | Shared by approvers and submitters: at most one saved flow per document type. |
| `mch_approval_flow_template_step` | One saved step of an Approval Flow Template (CAP-V28) | template, sequence, approver type, assignee, approver group | The rows of a saved flow, with the parent's permissions; they are replaced as a whole on save. |

---

## Metadata validation


**Unknown keys are refused** (`internal/metadata.decodeStrict`, gated by
`internal/conformance.TestMetadataDecodesStrictly`).

---

### Applications are installed per Workspace

`metadata/workspaces/<slug>.yaml` is one Workspace's installation manifest: the Workspace it is for
(named by **slug**, because the `ws_...` id is generated when a Workspace is created through the UI
and is not something a person can write down), the Machines that exist there, and the Applications
installed. The directory is scanned rather than indexed, so **installing is dropping a file in**
and uninstalling is deleting it. `applications: []` is valid — and is exactly what a Workspace
looks like the moment it is created.

It replaced a single process-wide `metadata/app.yaml`, loaded once at startup and handed to every
request. That arrangement meant a `workspaces` row scoped *records and membership* but not the
Applications, so every Workspace rendered the same ones. The owner found it the honest way: created
"Example Studio", opened its Home, and saw two Applications nobody had installed in it.

Which Workspace a request is in is therefore now a per-request fact, resolved by
`internal/web.currentWorkspace` (session → `workspaces` row → slug → manifest) and carried on ctx
(`rendering.WithCurrentWorkspace`). A Workspace with no manifest resolves to the zero Workspace,
which is a real answer rather than an error **for reading only**. It has no slug, so nothing may
write through it: publish and install take the slug from the `workspaces` row and the installation
from disk (`internal/web.workspaceInstallation`). Creating a Workspace writes its empty manifest
(`installer.EnsureWorkspaceManifest`); until then nothing did, every manifest was
hand-written, and the first publish into a UI-created Workspace aimed at `metadata/workspaces/.yaml`.
A Workspace created before that heals on its first write. **The package-level `workspace` variable is gone**,
along with `ConfigureWorkspace` and its own admission that it was "not safe to call concurrently
with a request in flight"; `routeByID`/`labelByID` take `ctx` for the same reason.

Each Workspace loads its own set of Machines, and a request resolves them from its Workspace.

---

## Navigation / Routes

| Route | Purpose |
|---|---|
| `GET /health` | Liveness check, no auth: the process is alive; touches nothing |
| `GET /ready` | Readiness check, no auth: 200 when the database answers and the process has not begun stopping, 503 (`not ready`, no cause in the body; the cause is logged as `READY-FAIL`) otherwise. Turns 503 on SIGTERM before the server stops accepting |
| `GET /login`, `POST /login` | Sign in (rate-limited, 10/5min, by address+email) |
| `GET /register`, `POST /register` | Self-service registration (rate-limited, 10/5min, by address) |
| `GET /verify-email` | Consume an email-verification link, blocking until confirmed |
| `GET /resend-verification`, `POST /resend-verification` | Re-send the verification email |
| `GET /forgot-password`, `POST /forgot-password` | Request a password-reset email (rate-limited, 10/5min, by address) |
| `GET /reset-password`, `POST /reset-password` | Consume a password-reset link and set a new password |
| `GET /choose-workspace`, `POST /choose-workspace` | Pick which Workspace to enter, for an identity with more than one |
| `GET /create-workspace`, `POST /create-workspace` | /switch-workspace's own "Add workspace" affordance (the old design): create a new Workspace and become its Admin, without a new credential. Gated to an identity that is already Admin of at least one Workspace |
| `POST /logout` | Sign out |
| `GET /` | Machine list (landing page) |
| `GET /home` | Workspace Home landing page |
| `POST /builder/{app}/plan` | Apps Builder: review a JSON list of edit operations on an installed Application of this Workspace -- plan, refusals, the writer's diff and a `version`, nothing written. Workspace admin only |
| `POST /builder/{app}/apply` | Apps Builder: write a reviewed plan (`ops`, `version`, `confirm` = the removals ticked); 409 if the installation changed since, 422 if a removal is unticked or the policy refuses. Workspace admin only |
| `GET /pages/nav_dashboard` | Declared Dashboard: Task figures, Tasks by project, Open cards per person, Recent activity |
| `GET /pages/nav_calendar` | The Calendar as a declared page; optional `?week=N` offset from the current week |
| `GET /approval-inbox` | Approval Inbox: one-screen worklist + detail, steps awaiting the current identity, SLA filter chips (`?filter=`), My Documents |
| `GET /api/approval-inbox/pending-count` | JSON count for the nav's pending-count badge |
| `GET /machines/{id}` | A Machine's own page (table or board) |
| `POST /machines/{id}/records` | Create a record |
| `GET /machines/{id}/records/{id}` | Record detail page (or a fragment, for HTMX) |
| `GET .../edit`, `PUT .../{id}`, `DELETE .../{id}` | Edit / update / delete a record |
| `PATCH .../{id}` | Changes only the Fields named (board cards, completion, moving a card), with the same rules as a full update. |
| `POST .../{id}/decide` | Approve/Reject an Approval Step |
| `GET /documents/new`, `POST /documents` | Document submission wizard: create a Document and its own Approval Steps together |
| `GET /documents/new/approver-row` | The wizard's "+ Add approver" HTMX fragment — one more approver row, populated with real `mch_user` options |
| `GET`/`POST /machines/mch_document/records/{id}/continue-submit` | "Continue" on My Documents' own Drafts section: the submit wizard reopened on an existing Draft, prefilled from its stored values, posting an `UpdateRecord` + fresh Approval Steps instead of `submitDocumentWizard`'s `CreateRecord` — a dedicated route rather than teaching `/documents` a second mode, since the two write genuinely different things (an existing record's id vs. none) |
| `POST /machines/mch_document/records/{id}/revise` | Returns a rejected document to draft and removes its approval steps. |
| `GET`/`PUT /machines/mch_document/records/{id}/signature-placement` | Where signatures go on a document; open to the submitter and to the step's approver. |
| `GET /machines/mch_document/records/{id}/pdf-preview` | One page of the Document's PDF, rasterized to PNG |
| `GET /workspace-settings` | The Workspace settings hub (admins). |
| `GET /workspace-members`, `POST /workspace-members/invite`, `POST /workspace-members/revoke-invite`, `GET`/`POST /workspace-members/{id}/edit`, `POST /workspace-members/{id}/deactivate`, `POST /workspace-members/{id}/reactivate` | Members and invitations (admins). An invitation is not a membership until accepted; a member can be deactivated and reactivated. |
| `GET /workspace-groups`, `POST /workspace-groups`, `GET /workspace-groups/{id}`, `POST /workspace-groups/{id}/members`, `POST /workspace-groups/{id}/roles`, `POST /workspace-groups/{id}/delete` | Groups administration, same `requireWorkspaceAdmin` gate. |
| `GET /uploads/*` | Download an uploaded file. Refused where its record is: no role in the Application (403), Application switched off (404). |
| `GET /api/machines`, `GET /api/machines/{id}/records`, `POST /api/machines/{id}/records`, `PUT /api/machines/{id}/records/{id}`, `DELETE /api/machines/{id}/records/{id}` | JSON API — full CRUD parity with the HTML routes, including update and delete |

All routes except `/health`, `/ready` through `/choose-workspace` above sit inside the `requireAuth` group.
`/workspace-members*` and `/workspace-groups*` additionally require `requireWorkspaceAdmin`.
A request whose membership cannot be found is refused.

Every route above is registered in `internal/web.Routes` and served by a handler in that package;
`cmd/server` builds the dependencies and mounts it. A per-handler size budget in
`internal/conformance` keeps a handler from quietly becoming a screen's worth of logic again.

Navigation itself **is** metadata: each installed Application's own `navigation:` list drives
`appShell`'s own Application menu row and mobile bottom bar (`domain.NavigationItem`,
`rendering.defaultAppMenu`) — adding or moving a link is a metadata edit, not a code edit. This
extends to a page's own in-content links to its sibling screens, not just the topbar: any Machine-
independent screen (Approval Inbox's "+ New Approval", the Document wizard's "← Approval Inbox") looks its target up by navigation item id via
`rendering.routeByID`, never a literal route string — `internal/conformance`'s
`TestRenderingHasNoHardcodedApplicationRoute`/`TestHandlersHaveNoHardcodedApplicationRoute` hold
every `.templ` and every `internal/web` handler (router.go's own registrations excepted) to that.
`routeByID` reads `domain.Application.AllNavigation` (the full declared list, before
`hidden_nav_groups` filtering) rather than the topbar's own filtered `Navigation`, so a link stays
resolvable even for an item whose group is currently hidden from the topbar. Its label-side
counterpart, `rendering.labelByID`, holds the same discipline for a page's own title/`<h1>`/card
text (`TestRenderingHasNoHardcodedApplicationLabel`/`TestHandlersHaveNoHardcodedApplicationLabel`)
— the label gate alone found violations across nine `.templ` files the first time it ran (three
more had already been found and fixed by hand while designing it), almost all a Page's own
page title retyping its nav item's `label:` right next to an already-correct
`routeByID` href.

---

## Diagnostics and self-enforcement

Mechanisms that observe or constrain the runtime rather than serve a screen. They are capabilities
like any other — and the two that prevent regression are the ones most easily forgotten.

| Capability | Status | Proven by |
|---|---|---|
| Per-request read diagnostics | Built | `TestQueryDiagnosticsRunsBeforeAuth`, `TestPoolInstallsQueryTracer` |
| Request ID and a 500 that names it | Built | `TestRequestIDIsMintedAndEchoed`, `TestAPanickingHandlerAnswers500WithItsRequestID`, `TestARepeatedPanicIsStillDedupedAfterRecovery` |
| Hourly cap on the AI assistant, per person and per Workspace | Built | `TestAssistantTurnsAreRefusedBeforeTheModelIsAskedOnceTheUserCapIsHit`, `TestAWorkspaceCapStopsEveryoneInThatWorkspaceAndNobodyElse`, `TestStore_CountAssistantTurns` |
| Session key rotation and a key the server will start with | Built | `authorization.TestRotatedKeyStillVerifiesWhatItSigned`, `TestNewValuesAreSignedWithTheFirstKey`, `TestAnEmptyKeyNeverVerifies` |
| Outbox: queued email, delivered at least once | Built, slices 1-3 (/05; every email, a bounded SMTP session) | `conformance.TestOnlyTheOutboxWorkerSendsMail`, `outbox.TestAnEmailQueuedWhileTheRelayIsDownArrivesAfterItReturns`, `data.TestEnqueueEmailJoinsTheCallersTransaction` |
| Paid routes are paced, and provider calls are retried once | Built | `TestEveryPaidRouteIsPaced`, `TestOutboundHTTPGoesThroughTheOutboundClient` |
| Graceful shutdown | Built | `TestShutdownLetsARequestInFlightFinish`, `TestServeReportsAListenerFailure`, `TestSchedulerStopsWhenTheContextEnds` |
| Inference is explainable, per Workspace cast | Built, Go-level **and on a screen** -- `/inference`, workspace-admin only | `internal/conformance.TestInstalledCastsExplainWithoutDefects`, `TestEveryDerivationIsOwedBySomeRole`, `TestEveryDerivationAccessorIsExplainedOrExcused` |
| Response compression (static assets only) | Built | `middleware.Compress`, `/css/*`, `/vendor/*` |
| Import-boundary conformance | Built | `internal/conformance` encodes each package's `doc.go` contract as a test: the Domain Plane imports nothing physical, the Experience Plane reaches no database, `internal/db` carries no metadata semantics. `TestEveryPackageHasARule` fails for any new package under `internal/` or `cmd/` that declares no boundary |
| Handler size budget | Built | A measured per-handler line limit in `internal/conformance`, so a handler cannot quietly become a screen's worth of logic again |
| Volume threshold harness | Built | `make threshold` (`internal/composition/threshold_test.go`) measures whole-Machine read cost at increasing record counts — the measured trigger for pagination/projection work |
| Navigation route existence, cross-checked | Built | `internal/conformance.TestAppManifestLoads`, `TestNavigationRoutesAreRegistered` |
| Every page's links stay metadata-driven, not hand-typed | Built | `internal/conformance.TestRenderingHasNoHardcodedApplicationRoute`, `TestHandlersHaveNoHardcodedApplicationRoute` |
| Every page's own title/text stays metadata-driven, not hand-typed | Built | `internal/conformance.TestRenderingHasNoHardcodedApplicationLabel`, `TestHandlersHaveNoHardcodedApplicationLabel` |
| Projection adoption, ratcheted | Built | `internal/conformance.TestRenderingUsesProjectionNotRawValues` |
| `capabilities.md`'s own inventory tables stay honest | Built | `internal/conformance.TestCapabilitiesMachinesTableMatchesMetadata` / `...ComponentsTableMatchesTempl`: the "Machines currently defined" table is cross-checked against `metadata/*.yaml` (both directions — undocumented and stale entries both fail), and every "Shared rendering components" row names a real `templ` function in `internal/rendering/*.templ` |
| A new capability must arrive with its metadata seam | Built | `internal/conformance.TestClosedRegistryMembersAreAcceptedByTheLoader` |
| One Application's coupling only shrinks, ratcheted | Built | `internal/conformance.TestDocumentApprovalCouplingOnlyShrinks` |
| Every write route refuses an anonymous or un-CSRFed request, and public writes are a closed set | Built | `internal/web.TestPostRoutesRefuseUnauthenticatedAndUnCSRFed` |
| Per-record GET routes are exercised, not just the parameterless ones | Built | `internal/web.TestPerRecordGetRoutes`, `TestNoGetRouteRepeatsAReadOrLeavesOneUnnamed` |
| A test fixture may not describe a Machine the loader would refuse | Built | `TestMachineFixturesPassProductionValidation` |
| A test fixture may not declare less than the Machine it mirrors | Built | `TestFixturesMirrorTheRealMachines` |
| Write routes' *stored* consequences, not just their refusals | Built | `internal/web/writeroutes_test.go`, `writeroutes2_test.go`, `switch-workspace/restore` |
| Machine identity is asked of the Application, not the id | Built | `internal/conformance.TestNoBareMachineIDIdentityChecks` |

---

## Known architectural limits

Current-state facts, the same job as the rest of this file — not a plan. Each one is a place where
a stated obligation in 001-007 is not met today.

| Limit | What that means concretely |
|---|---|
| Some ids cannot be renamed on install (001 §7) | A Machine or Application id that is already in use is renamed on install. A navigation id, route or Dataset id that collides is refused, so a Workspace cannot hold two copies of one Application. |
| What the engine *reads* is derived where a declaration exists, and hardcoded where none does (006 §Action, 007 §4.1, §11.3) | The approval engine reads most Fields from what the Machine declares (transitions, sequencing, permissions); no Machine or Field id of the sample is required. |
| Not every inference is explained (001 §6) | Inferences made when a manifest loads (person targets, child lists, default views) are explained on `/inference`; some rendering defaults are not yet. |
| No metadata versioning or change classification (004, 005) | No version key anywhere; deleting a Field from a `*.yaml` silently orphans that field's data inside every record's JSONB, with no migration decision |
| Most reads are whole-Machine reads (007 §4.4, §20, §21.1, §28) | Filtering, sorting and limits exist for declared Datasets; many screens still load every record of a Machine and reduce them in Go. A test holds the count, which may only fall. |
| Metadata is not reloaded by itself (005 §Hot Reload) | A change made on disk takes effect when a Workspace admin chooses Reload from disk, or on restart |
| The Workspace's own menu is not role-filtered (006 §Navigation, 007 §20) | An Application's menu is (`visible_to:`, and the route refuses the same people); the Workspace's own pages are guarded by their routes |
| Write-side Binding has no primitive (007 §11.3) | A page cannot declare an arbitrary form over Fields outside one record write; a few screens keep their own forms. |
| Account deletion anonymizes, it does not erase | Deleting an account anonymizes it: login, name, roles and signatures go, while records and signed documents stay, attributed to "Deleted user". There is no privacy policy or terms page yet. |
| Security page has no session list or 2FA (Account menu port) | `/account-security` ships change-password and "sign out of other devices" only. `internal/authorization`'s session model is one signed cookie plus a generation counter per `mch_user` record — no per-device/browser/location tracking exists to back a real session list, and no 2FA primitive exists either; both stay marked "(planned)" rather than fabricated |
