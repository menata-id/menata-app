package execution

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"menata.app/internal/action"
	"menata.app/internal/behavior"
	"menata.app/internal/data"
	"menata.app/internal/domain"
	"menata.app/internal/mail"
	"menata.app/internal/storage"
)

// displayString renders a stored field value as text -- a duplicate of composition.DisplayString,
// on purpose: internal/execution cannot import internal/composition (composition builds the
// Experience tree on top of this package's own physical-execution primitives, so the dependency
// only ever runs the other way -- see this package's own boundary rule and composition's "physical
// execution belongs to internal/data and internal/execution"), and threading a formatter through
// every call site here for one function would be a worse trade than the lines below. The same call
// rendering.personInitials already makes about composition.Initials.
func displayString(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// activityMachineID and notificationMachineID name the two shared runtime Machines this package writes
// itself (domain.Machine.IsUnbound... lists the same pair); they are names, never identity checks.
const (
	activityMachineID     = "mch_activity"
	notificationMachineID = "mch_notification"
)

// createDeclared writes a record the runtime composes itself, after filling in the Field defaults its
// Machine declares -- the step every create route in internal/web takes (data.ApplyDefaults) and these
// writes skipped. That skip was a live defect: notification.yaml declares
// `fld_read: default: unread`, the unread count reads `fld_read == "unread"`, and every notification an
// Event wrote carried no fld_read at all, so none was ever counted unread. machines may lack the Machine
// (a caller with no Workspace set, or a fixture); the write still happens, undefaulted, as before.
func createDeclared(ctx context.Context, store *data.Store, machines map[string]*domain.Machine, machineID string, values map[string]any) (*data.Record, error) {
	if m := machines[machineID]; m != nil {
		data.ApplyDefaults(m, values, "")
	}
	return store.CreateRecord(ctx, machineID, values)
}

// logActivity appends one mch_activity record -- a duplicate of internal/web's own logActivity,
// kept in both places rather than shared for the same reason displayString is: internal/web's
// copy is called from many places that have nothing to do with Event dispatch (a document being
// saved as a draft, a step being decided), while this one exists purely to be RunEvents/
// RunCreateEvents/RunScheduledEvents' own ServiceLogActivity arm. Best-effort: a logging failure
// must not fail the real operation it's describing, only get logged itself.
func logActivity(ctx context.Context, store *data.Store, machines map[string]*domain.Machine, machineID, applicationID, recordID, actorID, summary string) {
	values := map[string]any{
		"fld_machine_id": machineID,
		"fld_record_id":  recordID,
		"fld_summary":    summary,
	}
	if actorID != "" {
		values["fld_actor"] = actorID
	}
	if applicationID != "" {
		values["fld_application_id"] = applicationID
	}
	if _, err := createDeclared(ctx, store, machines, activityMachineID, values); err != nil {
		fail(ctx, "failed to log activity (%s %s): %v", machineID, recordID, err)
	}
}

// sendNotification is ServiceSendNotification's own I/O half (Flow 2 gap study Tahap 6): write an
// mch_notification record unconditionally, then email its recipient too if their own preference
// allows it. Best-effort throughout, the same posture logActivity/rollUpParentStatus already take
// -- a failure here must never fail the write (or, for a schedule-triggered call, the tick) it's
// describing.
//
// recipientID comes from notify.RecipientField on the record the Event fired on (domain.Notify's
// own doc comment: no cross-record resolution built yet). Empty is a normal outcome, not an error
// -- a Group-held Approval Step (CAP-F24) has no single person to notify, named and skipped here
// rather than solved.
func sendNotification(ctx context.Context, store *data.Store, machines map[string]*domain.Machine, machine *domain.Machine, record *data.Record, notify domain.Notify, message string) {
	recipients := notificationRecipients(ctx, store, machine, record, notify)
	if len(recipients) == 0 {
		nothingToDo(ctx, "nobody to tell: %s", noRecipientWords(notify))
		return
	}
	for _, recipientID := range recipients {
		// A notification carries the record's words and a link to it: nobody is told of a record they may not see.
		if !maySee(ctx, store, machines, machine, record.ID, recipientID) {
			continue
		}
		notifyOne(ctx, store, machines, machine, record, notify, message, recipientID)
	}
	did(ctx, "told %d %s", len(recipients), map[bool]string{true: "person", false: "people"}[len(recipients) == 1])
}

// notificationRecipients answers who an Event tells: the person a Field names, everyone holding a role, or the members
// of the Group a Field holds. An empty answer is a normal outcome, not an error. A read failure is logged and tells
// no one, the same best-effort posture the rest of this file has: a notification never fails the write it describes.
func noRecipientWords(n domain.Notify) string {
	switch {
	case n.RecipientRole != "":
		return "no one holds the role " + n.RecipientRole
	case n.RecipientGroupField != "":
		return "the group field " + n.RecipientGroupField + " is empty or the group has no active member"
	}
	return "the field " + n.RecipientField + " is empty on this record"
}

func notificationRecipients(ctx context.Context, store *data.Store, machine *domain.Machine, record *data.Record, notify domain.Notify) []string {
	switch {
	case notify.RecipientRole != "":
		workspaceID, _ := data.WorkspaceScope(ctx)
		ids, err := store.UsersHoldingAppRole(ctx, workspaceID, machine.ApplicationID, notify.RecipientRole)
		if err != nil {
			fail(ctx, "notify %s: listing holders of role %q: %v", notify.PreferenceKey, notify.RecipientRole, err)
		}
		return ids
	case notify.RecipientGroupField != "":
		workspaceID, _ := data.WorkspaceScope(ctx)
		groupID := fmt.Sprint(record.Values[notify.RecipientGroupField])
		if groupID == "" || groupID == "<nil>" {
			return nil
		}
		ids, err := store.ActiveGroupMemberIDs(ctx, workspaceID, groupID)
		if err != nil {
			fail(ctx, "notify %s: listing members of group %s: %v", notify.PreferenceKey, groupID, err)
		}
		return ids
	}
	recipientID := fmt.Sprint(record.Values[notify.RecipientField])
	if recipientID == "" || recipientID == "<nil>" {
		return nil
	}
	return []string{recipientID}
}

// notifyOne writes one person's in-app notification and, when their own preference allows it, sends the email.
func notifyOne(ctx context.Context, store *data.Store, machines map[string]*domain.Machine, machine *domain.Machine, record *data.Record, notify domain.Notify, message, recipientID string) {
	values := map[string]any{
		"fld_recipient": recipientID,
		"fld_message":   message,
		"fld_link":      notificationLinkFor(machine, record.ID),
	}
	if _, err := createDeclared(ctx, store, machines, notificationMachineID, values); err != nil {
		fail(ctx, "failed to create notification for %s: %v", recipientID, err)
	}

	recipient, err := store.GetRecord(ctx, domain.UserMachineID, recipientID)
	if err != nil {
		fail(ctx, "notify %s: reading recipient %s: %v", notify.PreferenceKey, recipientID, err)
		return
	}
	email := fmt.Sprint(recipient.Values["fld_email"])
	if email == "" || email == "<nil>" {
		return
	}
	cred, err := store.GetCredential(ctx, email)
	if err != nil {
		fail(ctx, "notify %s: reading credential for %s: %v", notify.PreferenceKey, email, err)
		return
	}
	wantsEmail := true
	switch notify.PreferenceKey {
	case "assigned":
		wantsEmail = cred.NotifyAssigned
	case "decided":
		wantsEmail = cred.NotifyDecided
	case "sla_breach":
		wantsEmail = cred.NotifySLABreach
	}
	if !wantsEmail {
		return
	}
	// Queued, not sent: delivery is the outbox worker's (internal/outbox), so a relay that is down, slow or rate-limiting, or a restart, cannot
	// lose this email. A queue failure is the only thing that can fail here.
	if _, err := store.EnqueueEmail(ctx, email, "Menata App", message, ""); err != nil {
		fail(ctx, "notify %s: queueing email to %s: %v", notify.PreferenceKey, email, err)
	}
}

// notificationLinkFor is a named hardcoding exception (writing-guide.md): a notification's real
// destination is not always the generic record detail page. mch_approval_step's own generic page
// is explicitly "POC scaffolding no real approver should land on" (detail.templ's detailBackLink,
// same reasoning) -- its real screen is /review. Forward pointer: a second notification-emitting
// Machine pair needing a non-generic destination is the trigger to generalize this into a declared
// Field rather than a per-Machine-id branch.
func notificationLinkFor(machine *domain.Machine, recordID string) string {
	if action.IsStep(machine) {
		return fmt.Sprintf("/machines/%s/records/%s/review", machine.ID, recordID)
	}
	return fmt.Sprintf("/machines/%s/records/%s", machine.ID, recordID)
}

// Services is what a declared Service may draw on to do its work: the record store, the mailer, and
// (since Stage C) the file store a composited document is read from and written to.
//
// A struct rather than three more positional parameters, and it is the compositing Service that earned
// it: RunEvents/RunCreateEvents have seven call sites plus one internal recursion, so every new
// capability a Service needs would otherwise be a seven-file change to add an argument nothing else
// reads. Named for what it is -- the same posture web.Deps takes for handlers, one level down.
//
// Files may be nil for a caller that dispatches no Service needing it; the compositing Service says so
// and skips rather than panicking, the same best-effort posture every Service here already has.
type Services struct {
	Store  *data.Store
	Mailer mail.Mailer
	Files  *storage.Store
}

// serviceInput is everything any Service executor may need, so one table can serve all three dispatch
// paths (create, field-change, schedule) instead of three switches that drifted independently.
//
// **Two summary fields rather than one, and that is a real per-caller difference, not redundancy.**
// RunScheduledEvents hands log_activity its dedup *marker* while handing send_notification the rendered
// summary -- so the summary differs per Service within one call, which a single field cannot express. A
// version that unified them would silently change the schedule path's dedup key, which is the one thing
// idempotency there rests on.
type serviceInput struct {
	svc       Services
	machines  map[string]*domain.Machine
	machine   *domain.Machine
	record    *data.Record
	actorID   string
	event     domain.Event
	oldValues map[string]any
	// summary is the rendered message for Services that send one; activitySummary is what log_activity
	// writes, which is the same text except on the schedule path.
	summary         string
	activitySummary string
}

// serviceExecutors is the execution half of the Service seam (internal/registry holds the names and their
// load-time contracts; see registry.Service for why one package cannot hold both).
//
// Keyed by the same domain.Service* constants the registry is, and
// conformance.TestServiceRegistryAndExecutorsAgree asserts the two sets match -- which is what makes this
// one seam rather than two lists. before that there was no table at all: three `switch e.Then.Name`
// statements, each covering the subset its path happened to need, with nothing checking that a new
// Service reached all of them.
//
// **Which paths a Service may legitimately appear on is still the Event's own business, not this table's.**
// A schedule Event declaring composite_signed_document would find an executor here and do nothing useful;
// what makes that impossible is metadata validation, and this table deliberately does not re-litigate it.
// Assigned in init rather than as a var initializer, and the reason is a real property of the seam
// rather than a Go quirk to route around: **rollup_parent_status re-enters the dispatcher.** It calls
// RunEvents for the *parent* Machine so the parent's own declared Events fire (Tahap 6), so the
// dependency runs serviceExecutors -> rollUpParentStatus -> RunEvents -> runService -> serviceExecutors.
// Go refuses that as an initialization cycle for a var expression; init bodies are exempt, and the
// recursion itself is correct and intended.
var serviceExecutors map[string]func(ctx context.Context, in serviceInput)

func init() {
	serviceExecutors = map[string]func(ctx context.Context, in serviceInput){
		domain.ServiceLogActivity: func(ctx context.Context, in serviceInput) {
			logActivity(ctx, in.svc.Store, in.machines, in.machine.ID, in.machine.ApplicationID, in.record.ID, in.actorID, in.activitySummary)
			did(ctx, "wrote an activity entry")
		},
		domain.ServiceSendNotification: func(ctx context.Context, in serviceInput) {
			sendNotification(ctx, in.svc.Store, in.machines, in.machine, in.record, *in.event.Then.Notify, in.summary)
		},
		domain.ServiceRollupParentStatus: func(ctx context.Context, in serviceInput) {
			rollUpParentStatus(ctx, in.svc, in.machines, in.machine, in.record, in.actorID, in.event.On, *in.event.Then.Rollup)
		},
		domain.ServiceSetField: func(ctx context.Context, in serviceInput) {
			setField(ctx, in.svc, in.machines, in.machine, in.record, in.actorID, *in.event.Then.Set)
		},
		domain.ServiceCopyRecords: func(ctx context.Context, in serviceInput) {
			copyRecords(ctx, in, *in.event.Then.Copy)
		},
		domain.ServiceCompositeSignedDocument: func(ctx context.Context, in serviceInput) {
			compositeSignedDocument(ctx, in.svc, in.machines, in.machine, in.record, *in.event.Then.Composite, in.event.WhenEquals)
		},
	}
}

// runService dispatches one matched Event. An unknown name is a no-op rather than a panic: metadata
// validation refuses it at load (registry.ValidateService), so reaching here with one means the loader was
// bypassed -- and a write is not the place to crash over it.
func runService(ctx context.Context, in serviceInput) {
	if run, ok := serviceExecutors[in.event.Then.Name]; ok {
		ctx, rec := withRecorder(ctx)
		run(ctx, in)
		remember(ctx, in, rec)
	}
}

// RunCreateEvents is RunEvents' own counterpart for the create path: every domain.Event a Machine
// declares OnCreate (behavior.MatchedCreateEvents) fires once, unconditionally, for the record
// just created -- generalizing what used to be a hardcoded per-Machine switch (logRecordCreated) into the same declarative mechanism RunEvents already
// established for field-change Events. renderEventSummary is reused as-is with oldValues nil: a
// creation Event's own summary template only ever uses {field_id} placeholders, never
// {old}/{new}, so nil resolves harmlessly.
func RunCreateEvents(ctx context.Context, svc Services, machines map[string]*domain.Machine, machine *domain.Machine, record *data.Record, actorID string) {
	ctx = data.AsSystem(ctx)
	for _, e := range behavior.MatchedCreateEvents(machine) {
		summary := renderEventSummary(e, machine, nil, record.Values)
		runService(ctx, serviceInput{
			svc: svc, machines: machines, machine: machine, record: record, actorID: actorID, event: e,
			summary: summary, activitySummary: summary,
		})
	}
}

// RunEvents performs the I/O half of every domain.Event MatchedEvents returns for this write, with
// the same best-effort posture logActivity already has (a failure is logged, never allowed to
// fail the write it's describing). oldValuesOK is the caller's own eventOldValues second return --
// false means its fetch failed, so no Event can be evaluated correctly and none should fire.
//
// machines is threaded through only so rollUpParentStatus can look up the *parent's* own Machine
// (to dispatch its declared Events, Tahap 6) -- every other Service here still only ever touches
// the one machine/record this call already names.
func RunEvents(ctx context.Context, svc Services, machines map[string]*domain.Machine, machine *domain.Machine, record *data.Record, actorID string, oldValues map[string]any, oldValuesOK bool) {
	ctx = data.AsSystem(ctx)
	if !oldValuesOK {
		return
	}
	for _, e := range behavior.MatchedEvents(machine, oldValues, record.Values) {
		summary := renderEventSummaryWith(e, machine, oldValues, record.Values, relationTitles(ctx, svc.Store, machines))
		runService(ctx, serviceInput{
			svc: svc, machines: machines, machine: machine, record: record, actorID: actorID, event: e,
			oldValues: oldValues, summary: summary, activitySummary: summary,
		})
	}
}

// RunScheduledEvents is the schedule shape's own dispatcher (domain.Event's third trigger shape),
// called from a ticker (cmd/server/main.go) rather than from a write -- the caller is expected to
// call it once per Workspace, with ctx already carrying that Workspace's scope
// (data.WithWorkspaceScope), since store.ListRecords reads whatever Workspace ctx names.
//
// Idempotency is one check per record, not per declared schedule Event: it looks for an existing
// mch_activity row already carrying this exact rendered summary for (machine, record) -- the same
// marker-prefix convention internal/composition's own (now-retired) logSLABreaches used, and this
// is correct as long as every schedule Event a Machine declares shares one condition, which is
// true of mch_document's two today. A second, differently-conditioned schedule Event on the same
// Machine would need its own marker text to stay distinguishable, not a new mechanism.
func RunScheduledEvents(ctx context.Context, store *data.Store, mailer mail.Mailer, machines []*domain.Machine, now time.Time) error {
	byID := make(map[string]*domain.Machine, len(machines))
	for _, m := range machines {
		byID[m.ID] = m
	}
	for _, machine := range machines {
		hasSchedule := false
		for _, e := range machine.Events {
			if e.Schedule != nil {
				hasSchedule = true
				break
			}
		}
		if !hasSchedule {
			continue
		}

		records, err := store.ListRecords(ctx, machine.ID)
		if err != nil {
			return fmt.Errorf("scheduled events: listing %s: %w", machine.ID, err)
		}
		activities, err := store.ListRecordsBy(ctx, "mch_activity", "fld_machine_id", machine.ID)
		if err != nil {
			return fmt.Errorf("scheduled events: listing activity for %s: %w", machine.ID, err)
		}

		for _, record := range records {
			matched := behavior.MatchedScheduleEvents(machine, record, machine.LocalTime(now))
			if len(matched) == 0 {
				continue
			}
			marker, hasMarker := scheduleMarker(matched, machine, record)
			if !hasMarker {
				log.Printf("scheduled events: %s %s: no log_activity-shaped schedule event declared to dedupe against, skipping", machine.ID, record.ID)
				continue
			}
			if activityExists(activities, record.ID, marker) {
				continue
			}
			for _, e := range matched {
				// activitySummary is the *marker*, not the rendered summary: it is this path's dedup
				// key (see scheduleMarker), and the two differ here and nowhere else.
				runService(ctx, serviceInput{
					svc: Services{Store: store, Mailer: mailer}, machines: byID, machine: machine, record: record, event: e,
					summary: renderEventSummary(e, machine, nil, record.Values), activitySummary: marker,
				})
			}
		}
	}
	return nil
}

// scheduleMarker is RunScheduledEvents' own dedup key: the rendered summary of whichever matched
// Event uses ServiceLogActivity, since that is the one Activity row the check below can actually
// look for. hasMarker is false when a Machine declares schedule Events with the same condition but
// none of them logs an Activity -- a metadata authoring gap this function refuses to guess past
// (silently notifying on every tick would be worse than not notifying at all).
func scheduleMarker(matched []domain.Event, machine *domain.Machine, record *data.Record) (marker string, hasMarker bool) {
	for _, e := range matched {
		if e.Then.Name == domain.ServiceLogActivity {
			return renderEventSummary(e, machine, nil, record.Values), true
		}
	}
	return "", false
}

// activityExists reports whether an mch_activity row for recordID already carries marker as its
// summary -- generalizing the exact idempotency check internal/composition's own (now-retired)
// logSLABreaches used, so a schedule Event fires at most once per record.
func activityExists(activities []*data.Record, recordID, marker string) bool {
	for _, a := range activities {
		if fmt.Sprint(a.Values["fld_record_id"]) == recordID && displayString(a.Values["fld_summary"]) == marker {
			return true
		}
	}
	return false
}

// rollUpParentStatus is ServiceRollupParentStatus's own I/O half: read every sibling of the record
// just written, let behavior.RollupValue decide from their values, and write the result onto the
// parent. The decision is pure and lives in internal/behavior; only the read and the write are
// here, the same split svc_log_activity already follows. watchField is the Event's own on: --
// the Field whose change triggered this, and whose value every sibling is then read for.
//
// Siblings are re-read rather than derived from the record in hand, so the rollup is always
// computed from what is actually stored -- the same reasoning the hardcoded recomputeDocumentStatus
// this replaced already used.
func rollUpParentStatus(ctx context.Context, svc Services, machines map[string]*domain.Machine, machine *domain.Machine, record *data.Record, actorID, watchField string, r domain.Rollup) {
	store, mailer := svc.Store, svc.Mailer
	_ = mailer
	parentID := fmt.Sprint(record.Values[r.ParentField])
	if parentID == "" {
		nothingToDo(ctx, "this record has no parent in %s", r.ParentField)
		return
	}
	parentField, ok := machine.FieldByID(r.ParentField)
	if !ok {
		return
	}

	siblings, err := store.ListRecordsBy(ctx, machine.ID, r.ParentField, parentID)
	if err != nil {
		fail(ctx, "rollup %s: listing children of %s: %v", r.TargetField, parentID, err)
		return
	}
	watched := make([]string, 0, len(siblings))
	for _, s := range siblings {
		watched = append(watched, fmt.Sprint(s.Values[watchField]))
	}

	value, decided := behavior.RollupValue(r, watched)
	if !decided {
		nothingToDo(ctx, "no arm of the rollup fired, so the parent keeps its %s", r.TargetField)
		return // no arm fired and no default is declared: the parent keeps what it holds
	}
	parent, err := store.GetRecord(ctx, parentField.RelatedMachine, parentID)
	if err != nil {
		fail(ctx, "rollup %s: reading parent %s: %v", r.TargetField, parentID, err)
		return
	}
	oldParentValues := make(map[string]any, len(parent.Values))
	for k, v := range parent.Values {
		oldParentValues[k] = v
	}
	parent.Values[r.TargetField] = value
	if _, err := store.UpdateRecord(ctx, parentField.RelatedMachine, parentID, parent.Values); err != nil {
		fail(ctx, "rollup %s: writing parent %s: %v", r.TargetField, parentID, err)
		return
	}
	did(ctx, "moved the parent's %s to %s", r.TargetField, value)
	// A rolled-up status can change what a grandparent adds up (an instalment marked Paid is in its contract's paid).
	if parentMachine, ok := machines[parentField.RelatedMachine]; ok {
		if err := RecomputeParents(ctx, store, machines, parentMachine, oldParentValues, parent.Values); err != nil {
			fail(ctx, "rollup %s: recomputing above %s: %v", r.TargetField, parentID, err)
		}
		// ...and what reads this parent through `parent:` follows it, as it does a person's edit.
		if err := RecomputeChildren(ctx, store, machines, parentMachine, parentID, oldParentValues, parent.Values); err != nil {
			fail(ctx, "rollup %s: recomputing below %s: %v", r.TargetField, parentID, err)
		}
	}
	if parentMachine, ok := machines[parentField.RelatedMachine]; ok {
		RunEvents(ctx, svc, machines, parentMachine, parent, actorID, oldParentValues, true)
	}
}

// renderEventSummary fills a Service's own message template -- {old}, {new}, and any Field id in
// braces are its only placeholders, deliberately not a general templating language (the same
// minimalism expression.Comparison already established for Constraint's own condition
// vocabulary). SummaryOverride is used instead of Summary when the Event's own Field just became
// SummaryOverrideWhen.
func renderEventSummary(e domain.Event, m *domain.Machine, oldValues, newValues map[string]any) string {
	return renderEventSummaryWith(e, m, oldValues, newValues, func(_ domain.Field, v any) string { return displayString(v) })
}

// renderEventSummaryWith is renderEventSummary with the way a Field's value becomes text injected, so a
// dispatcher that can read the store may name a related record instead of printing its id.
func renderEventSummaryWith(e domain.Event, m *domain.Machine, oldValues, newValues map[string]any, display func(domain.Field, any) string) string {
	tmpl := e.Then.Summary
	if e.Then.SummaryOverrideWhen != "" && fmt.Sprint(newValues[e.On]) == e.Then.SummaryOverrideWhen {
		tmpl = e.Then.SummaryOverride
	}
	on, _ := m.FieldByID(e.On)
	tmpl = strings.NewReplacer("{old}", display(on, oldValues[e.On]), "{new}", display(on, newValues[e.On])).Replace(tmpl)
	for _, f := range m.Fields {
		tmpl = strings.ReplaceAll(tmpl, "{"+f.ID+"}", display(f, newValues[f.ID]))
	}
	return tmpl
}

// relationTitles returns the display function RunEvents renders summaries with: a `relation` Field's value
// becomes the related record's `title` (its Machine's own `card_fields:`), so "moved from lst_x to lst_y"
// reads "moved from Backlog to Pre-production". Anything it cannot resolve -- another Field type, a Machine
// not in this Workspace, one declaring no title, a record since deleted -- falls back to the stored value,
// which is what the summary printed before; an unset relation reads "no value" rather than leaving a gap.
//
// One read per relation placeholder, and only when an Event actually fires.
func relationTitles(ctx context.Context, store *data.Store, machines map[string]*domain.Machine) func(domain.Field, any) string {
	return func(f domain.Field, v any) string {
		raw := displayString(v)
		if f.Type != domain.FieldTypeRelation {
			return raw
		}
		if raw == "" {
			return "no value"
		}
		related := machines[f.RelatedMachine]
		if related == nil || store == nil {
			return raw
		}
		titleField := related.CardFieldFor(domain.CardFieldRoleTitle)
		if titleField == "" {
			return raw
		}
		rec, err := store.GetRecord(ctx, related.ID, raw)
		if err != nil || rec == nil {
			return raw
		}
		if title := displayString(rec.Values[titleField]); title != "" {
			return title
		}
		return raw
	}
}

// setField is ServiceSetField's I/O half: write one declared value into the record a schedule Event fired on, then
// run that record's field-change Events, so a notification or activity declared on the Field fires as it would for a
// person's write. A value already held is not a write. A move the Machine's state model refuses is skipped and logged:
// the runtime performs it, so it must be an edge declared with no action (behavior.CheckTransitions with "").
func setField(ctx context.Context, svc Services, machines map[string]*domain.Machine, machine *domain.Machine, record *data.Record, actorID string, s domain.SetField) {
	if fmt.Sprint(record.Values[s.TargetField]) == s.Value {
		nothingToDo(ctx, "%s already holds %s", s.TargetField, s.Value)
		return
	}
	next := make(map[string]any, len(record.Values))
	for k, v := range record.Values {
		next[k] = v
	}
	next[s.TargetField] = s.Value
	if err := behavior.CheckTransitions(machine, "", record.Values, next); err != nil {
		fail(ctx, "set_field %s %s: %v", machine.ID, record.ID, err)
		return
	}
	updated, err := svc.Store.UpdateRecord(ctx, machine.ID, record.ID, next)
	if err != nil {
		fail(ctx, "set_field %s %s: %v", machine.ID, record.ID, err)
		return
	}
	if err := RecomputeParents(ctx, svc.Store, machines, machine, record.Values, next); err != nil {
		fail(ctx, "set_field %s %s: recomputing above: %v", machine.ID, record.ID, err)
	}
	if err := RecomputeChildren(ctx, svc.Store, machines, machine, record.ID, record.Values, next); err != nil {
		fail(ctx, "set_field %s %s: recomputing below: %v", machine.ID, record.ID, err)
	}
	did(ctx, "set %s to %s", s.TargetField, s.Value)
	RunEvents(ctx, svc, machines, machine, updated, actorID, record.Values, true)
}
