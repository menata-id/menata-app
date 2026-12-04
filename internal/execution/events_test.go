package execution

import (
	"context"
	"github.com/jackc/pgx/v5/pgxpool"
	"testing"
	"time"

	"menata.app/internal/data"
	"menata.app/internal/domain"
	"menata.app/internal/mail"
)

// spyMailer records every recipient it was asked to email, for asserting whether an email was
// sent at all -- sendNotification's own preference gate is otherwise invisible from outside.
type spyMailer struct {
	sent []string
}

func (m *spyMailer) Send(ctx context.Context, to, subject, body string) error {
	m.sent = append(m.sent, to)
	return nil
}

var _ mail.Mailer = (*spyMailer)(nil)

// flush delivers what the Workspace on ctx has queued through the spy, the way the outbox worker would (a notification is queued, not sent): the
// spy then holds exactly what reached the relay. It touches only that Workspace's rows, so tests of other packages running against the same
// database at the same time are not disturbed.
func (m *spyMailer) flush(t *testing.T, pool *pgxpool.Pool, ctx context.Context) {
	t.Helper()
	workspaceID, _ := data.WorkspaceScope(ctx)
	rows, err := pool.Query(context.Background(), `UPDATE outbox_emails SET status = 'sent', sent_at = now() WHERE workspace_id = $1 AND status = 'pending' RETURNING recipient, subject, body`, workspaceID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var to, subject, body string
		if err := rows.Scan(&to, &subject, &body); err != nil {
			t.Fatal(err)
		}
		if err := m.Send(ctx, to, subject, body); err != nil {
			t.Fatal(err)
		}
	}
}

// notificationTestMachine is a minimal stand-in for whichever Machine an Event fires on -- these
// tests exercise sendNotification/rollUpParentStatus directly (same package), not a full HTTP
// request, so they only need the one Field a Notify declaration actually reads.
func notificationTestMachine(id, recipientField string) *domain.Machine {
	return &domain.Machine{
		ID:     id,
		Fields: []domain.Field{{ID: recipientField, Name: "Recipient", Type: domain.FieldTypePerson, RelatedMachine: domain.UserMachineID}},
	}
}

// TestSendNotification_groupHeldStepIsANoop covers CAP-F24's own named gap (approval_step.yaml's
// evt_step_created_notify comment): a Group-held step's fld_assignee is empty, so there is no
// single recipient to notify -- skipped silently, not an error, and no mch_notification row.
func TestSendNotification_groupHeldStepIsANoop(t *testing.T) {
	pool := testPool(t)
	store := data.NewStore(pool)
	ctx := context.Background()

	ws, err := store.CreateWorkspace(ctx, "Notify Group Test", "notify-group-test-workspace")
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	cleanupTest(t, pool, ws.ID, "unused_notify_group_test@example.com")
	wsCtx := data.WithWorkspaceScope(ctx, ws.ID)

	machine := notificationTestMachine("mch_step_fixture", "fld_assignee")
	record := &data.Record{ID: "rec_fixture", Values: map[string]any{"fld_assignee": ""}}

	spy := &spyMailer{}
	sendNotification(wsCtx, store, nil, machine, record, domain.Notify{RecipientField: "fld_assignee", PreferenceKey: "assigned"}, "You have a new approval request")
	spy.flush(t, pool, wsCtx)

	notifications, err := store.ListRecords(wsCtx, "mch_notification")
	if err != nil {
		t.Fatalf("ListRecords(mch_notification): %v", err)
	}
	if len(notifications) != 0 {
		t.Errorf("sendNotification(no recipient) created %d mch_notification rows, want 0", len(notifications))
	}
	if len(spy.sent) != 0 {
		t.Errorf("sendNotification(no recipient) sent email to %v, want none", spy.sent)
	}
}

// TestSendNotification_respectsEmailPreference is the preference gate's own proof: the in-app row
// is written unconditionally either way, and only the email is gated by the recipient's own
// notify_* column.
func TestSendNotification_respectsEmailPreference(t *testing.T) {
	pool := testPool(t)
	store := data.NewStore(pool)
	ctx := context.Background()
	const email = "notify_pref_test@example.com"

	ws, err := store.CreateWorkspace(ctx, "Notify Pref Test", "notify-pref-test-workspace")
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	cleanupTest(t, pool, ws.ID, email)
	wsCtx := data.WithWorkspaceScope(ctx, ws.ID)

	recipient, err := store.CreateRecord(wsCtx, domain.UserMachineID, map[string]any{"fld_name": "Notify Pref", "fld_email": email})
	if err != nil {
		t.Fatalf("CreateRecord(recipient): %v", err)
	}
	if err := store.CreateCredential(ctx, email, "Notify Pref", "hashed-value", true); err != nil {
		t.Fatalf("CreateCredential: %v", err)
	}
	if err := store.UpdateNotificationPreferences(ctx, email, true, false, true); err != nil {
		t.Fatalf("UpdateNotificationPreferences: %v", err)
	}

	machine := notificationTestMachine("mch_document_fixture", "fld_submitted_by")
	notify := domain.Notify{RecipientField: "fld_submitted_by", PreferenceKey: "decided"}

	// notify_decided = false: the in-app row still appears, no email goes out.
	record := &data.Record{ID: "rec_doc_1", Values: map[string]any{"fld_submitted_by": recipient.ID}}
	spy := &spyMailer{}
	sendNotification(wsCtx, store, nil, machine, record, notify, "Your document was rejected")
	spy.flush(t, pool, wsCtx)

	notifications, err := store.ListRecordsBy(wsCtx, "mch_notification", "fld_recipient", recipient.ID)
	if err != nil {
		t.Fatalf("ListRecordsBy(mch_notification): %v", err)
	}
	if len(notifications) != 1 {
		t.Fatalf("sendNotification(notify_decided=false) created %d mch_notification rows, want 1 (the in-app row is unconditional)", len(notifications))
	}
	if len(spy.sent) != 0 {
		t.Errorf("sendNotification(notify_decided=false) sent email to %v, want none", spy.sent)
	}

	// Flip the preference on: a second event, on a second record, now also sends the email.
	if err := store.UpdateNotificationPreferences(ctx, email, true, true, true); err != nil {
		t.Fatalf("UpdateNotificationPreferences: %v", err)
	}
	record2 := &data.Record{ID: "rec_doc_2", Values: map[string]any{"fld_submitted_by": recipient.ID}}
	sendNotification(wsCtx, store, nil, machine, record2, notify, "Your document was approved")
	spy.flush(t, pool, wsCtx)
	if len(spy.sent) != 1 || spy.sent[0] != email {
		t.Errorf("sendNotification(notify_decided=true) sent to %v, want exactly [%q]", spy.sent, email)
	}
}

// notificationMachineFixture carries the one declaration of metadata/notification.yaml these tests read:
// fld_read's `default: unread`. Kept to that Field (plus the three the write sets) because the assertion
// is about defaults reaching a runtime-composed write, not about the Machine's other rules.
func notificationMachineFixture() *domain.Machine {
	return &domain.Machine{
		ID: notificationMachineID,
		Fields: []domain.Field{
			{ID: "fld_recipient", Name: "Recipient", Type: domain.FieldTypePerson, RelatedMachine: domain.UserMachineID},
			{ID: "fld_message", Name: "Message", Type: domain.FieldTypeText},
			{ID: "fld_link", Name: "Link", Type: domain.FieldTypeText},
			{ID: "fld_read", Name: "Read", Type: domain.FieldTypeStatus, Options: []string{"unread", "read"}, Required: true, Default: "unread"},
		},
	}
}

// TestRunCreateEvents_notificationCarriesItsDeclaredDefaults is K01 of the 2026-10-10 audit: a
// notification written by an Event must carry the Field defaults its Machine declares, exactly as one
// written through a create route does. Before the fix every Event-written notification lacked fld_read,
// so the unread count (fld_read == "unread") never counted it.
func TestRunCreateEvents_notificationCarriesItsDeclaredDefaults(t *testing.T) {
	pool := testPool(t)
	store := data.NewStore(pool)
	ctx := context.Background()

	ws, err := store.CreateWorkspace(ctx, "Notify Default Test", "notify-default-test-workspace")
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	cleanupTest(t, pool, ws.ID, "unused_notify_default_test@example.com")
	wsCtx := data.WithWorkspaceScope(ctx, ws.ID)

	recipient, err := store.CreateRecord(wsCtx, domain.UserMachineID, map[string]any{"fld_name": "Notify Default"})
	if err != nil {
		t.Fatalf("CreateRecord(recipient): %v", err)
	}
	machine := notificationTestMachine("mch_step_fixture", "fld_assignee")
	machine.Events = []domain.Event{{
		ID: "evt_created_notify", OnCreate: true,
		Then: domain.Service{Name: domain.ServiceSendNotification, Summary: "You have a new request",
			Notify: &domain.Notify{RecipientField: "fld_assignee", PreferenceKey: "assigned"}},
	}}
	machines := map[string]*domain.Machine{machine.ID: machine, notificationMachineID: notificationMachineFixture()}
	record := &data.Record{ID: "rec_created", Values: map[string]any{"fld_assignee": recipient.ID}}

	RunCreateEvents(wsCtx, Services{Store: store, Mailer: &spyMailer{}}, machines, machine, record, "")

	notifications, err := store.ListRecordsBy(wsCtx, notificationMachineID, "fld_recipient", recipient.ID)
	if err != nil {
		t.Fatalf("ListRecordsBy(mch_notification): %v", err)
	}
	if len(notifications) != 1 {
		t.Fatalf("RunCreateEvents wrote %d notifications, want 1", len(notifications))
	}
	if got := displayString(notifications[0].Values["fld_read"]); got != "unread" {
		t.Errorf("Event-written notification has fld_read %q, want the declared default \"unread\"", got)
	}
}

// TestSendNotification_respectsSLABreachPreference is the third preference column's own proof,
// the same shape as TestSendNotification_respectsEmailPreference above.
func TestSendNotification_respectsSLABreachPreference(t *testing.T) {
	pool := testPool(t)
	store := data.NewStore(pool)
	ctx := context.Background()
	const email = "notify_sla_pref_test@example.com"

	ws, err := store.CreateWorkspace(ctx, "Notify SLA Pref Test", "notify-sla-pref-test-workspace")
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	cleanupTest(t, pool, ws.ID, email)
	wsCtx := data.WithWorkspaceScope(ctx, ws.ID)

	recipient, err := store.CreateRecord(wsCtx, domain.UserMachineID, map[string]any{"fld_name": "Notify SLA Pref", "fld_email": email})
	if err != nil {
		t.Fatalf("CreateRecord(recipient): %v", err)
	}
	if err := store.CreateCredential(ctx, email, "Notify SLA Pref", "hashed-value", true); err != nil {
		t.Fatalf("CreateCredential: %v", err)
	}
	if err := store.UpdateNotificationPreferences(ctx, email, true, true, false); err != nil {
		t.Fatalf("UpdateNotificationPreferences: %v", err)
	}

	machine := notificationTestMachine("mch_document_fixture", "fld_submitted_by")
	notify := domain.Notify{RecipientField: "fld_submitted_by", PreferenceKey: "sla_breach"}
	record := &data.Record{ID: "rec_doc_sla_1", Values: map[string]any{"fld_submitted_by": recipient.ID}}
	spy := &spyMailer{}
	sendNotification(wsCtx, store, nil, machine, record, notify, "Your submitted document is overdue for approval")
	spy.flush(t, pool, wsCtx)

	notifications, err := store.ListRecordsBy(wsCtx, "mch_notification", "fld_recipient", recipient.ID)
	if err != nil {
		t.Fatalf("ListRecordsBy(mch_notification): %v", err)
	}
	if len(notifications) != 1 {
		t.Fatalf("sendNotification(notify_sla_breach=false) created %d mch_notification rows, want 1", len(notifications))
	}
	if len(spy.sent) != 0 {
		t.Errorf("sendNotification(notify_sla_breach=false) sent email to %v, want none", spy.sent)
	}
}

// TestRollUpParentStatus_dispatchesParentEvents is the real behavioral fix Tahap 6 added:
// rollUpParentStatus's own write to the parent (mch_document's fld_status) also dispatches the
// parent Machine's own declared Events -- without this, evt_document_approved_notify/
// _rejected_notify would silently never fire.
func TestRollUpParentStatus_dispatchesParentEvents(t *testing.T) {
	pool := testPool(t)
	store := data.NewStore(pool)
	ctx := context.Background()
	const email = "notify_rollup_test@example.com"

	ws, err := store.CreateWorkspace(ctx, "Notify Rollup Test", "notify-rollup-test-workspace")
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	cleanupTest(t, pool, ws.ID, email)
	wsCtx := data.WithWorkspaceScope(ctx, ws.ID)

	submitter, err := store.CreateRecord(wsCtx, domain.UserMachineID, map[string]any{"fld_name": "Notify Rollup", "fld_email": email})
	if err != nil {
		t.Fatalf("CreateRecord(submitter): %v", err)
	}
	if err := store.CreateCredential(ctx, email, "Notify Rollup", "hashed-value", true); err != nil {
		t.Fatalf("CreateCredential: %v", err)
	}

	document, err := store.CreateRecord(wsCtx, "mch_document_fixture", map[string]any{
		"fld_submitted_by": submitter.ID,
		"fld_status":       "in_review",
	})
	if err != nil {
		t.Fatalf("CreateRecord(document): %v", err)
	}
	step, err := store.CreateRecord(wsCtx, "mch_step_fixture", map[string]any{
		"fld_document": document.ID,
		"fld_decision": "pending",
	})
	if err != nil {
		t.Fatalf("CreateRecord(step): %v", err)
	}

	documentMachine := &domain.Machine{
		ID: "mch_document_fixture",
		Fields: []domain.Field{
			{ID: "fld_submitted_by", Type: domain.FieldTypePerson, RelatedMachine: domain.UserMachineID},
			{ID: "fld_status", Type: domain.FieldTypeStatus, Options: []string{"in_review", "approved", "rejected"}},
		},
		Events: []domain.Event{{
			ID: "evt_document_approved_notify_fixture",
			On: "fld_status", WhenEquals: "approved",
			Then: domain.Service{Name: domain.ServiceSendNotification, Summary: "Your document was approved",
				Notify: &domain.Notify{RecipientField: "fld_submitted_by", PreferenceKey: "decided"}},
		}},
	}
	stepMachine := &domain.Machine{
		ID: "mch_step_fixture",
		Fields: []domain.Field{
			{ID: "fld_document", Type: domain.FieldTypeRelation, RelatedMachine: "mch_document_fixture"},
			{ID: "fld_decision", Type: domain.FieldTypeStatus, Options: []string{"pending", "approved", "rejected"}},
		},
	}
	machines := map[string]*domain.Machine{
		documentMachine.ID: documentMachine,
		stepMachine.ID:     stepMachine,
	}

	// rollUpParentStatus re-reads every sibling's *stored* value (store.ListRecordsBy), it does not
	// take the new decision from the record handed to it -- so, matching decideStep's own order of
	// operations, the step's decision is written to the DB first, then rollUpParentStatus is asked
	// to recompute from what is now actually stored.
	step, err = store.UpdateRecord(wsCtx, "mch_step_fixture", step.ID, map[string]any{
		"fld_document": document.ID,
		"fld_decision": "approved",
	})
	if err != nil {
		t.Fatalf("UpdateRecord(step, approved): %v", err)
	}

	rollup := domain.Rollup{
		ParentField: "fld_document", TargetField: "fld_status",
		AllValue: "approved", AllSet: "approved",
		AnyValue: "rejected", AnySet: "rejected",
		Default: "in_review",
	}
	spy := &spyMailer{}
	rollUpParentStatus(wsCtx, Services{Store: store, Mailer: spy}, machines, stepMachine, step, submitter.ID, "fld_decision", rollup)
	spy.flush(t, pool, wsCtx)

	updatedDocument, err := store.GetRecord(wsCtx, "mch_document_fixture", document.ID)
	if err != nil {
		t.Fatalf("GetRecord(document): %v", err)
	}
	if updatedDocument.Values["fld_status"] != "approved" {
		t.Fatalf("document fld_status = %v, want %q (the rollup itself must still work)", updatedDocument.Values["fld_status"], "approved")
	}

	notifications, err := store.ListRecordsBy(wsCtx, "mch_notification", "fld_recipient", submitter.ID)
	if err != nil {
		t.Fatalf("ListRecordsBy(mch_notification): %v", err)
	}
	if len(notifications) != 1 {
		t.Fatalf("rollUpParentStatus dispatched %d notifications for the submitter, want 1 -- the parent's own approved-notify Event never fired", len(notifications))
	}
	if notifications[0].Values["fld_message"] != "Your document was approved" {
		t.Errorf("notification message = %q, want %q", notifications[0].Values["fld_message"], "Your document was approved")
	}
	if len(spy.sent) != 1 || spy.sent[0] != email {
		t.Errorf("rollUpParentStatus's dispatched notification sent email to %v, want exactly [%q] (credential defaults notify_decided=true)", spy.sent, email)
	}
}

// scheduleTestMachine is mch_document_fixture, extended with fld_due_date/fld_status and the two
// schedule Events RunScheduledEvents needs to exercise -- the same shape mch_document declares in
// metadata/document.yaml, kept as a fixture so these tests don't depend on that file's content.
func scheduleTestMachine(id string) *domain.Machine {
	return &domain.Machine{
		ID: id,
		Fields: []domain.Field{
			{ID: "fld_title", Type: domain.FieldTypeText},
			{ID: "fld_due_date", Type: domain.FieldTypeDate},
			{ID: "fld_status", Type: domain.FieldTypeStatus, Options: []string{"draft", "in_review", "approved", "rejected"}},
			{ID: "fld_submitted_by", Type: domain.FieldTypePerson, RelatedMachine: domain.UserMachineID},
		},
		Events: []domain.Event{
			{
				ID:       "evt_test_overdue_log",
				Schedule: &domain.Schedule{DateField: "fld_due_date", When: domain.ScheduleWhenOverdue, GuardField: "fld_status", GuardEquals: "in_review"},
				Then:     domain.Service{Name: domain.ServiceLogActivity, Summary: "SLA breached: \"{fld_title}\" (due {fld_due_date})"},
			},
			{
				ID:       "evt_test_overdue_notify",
				Schedule: &domain.Schedule{DateField: "fld_due_date", When: domain.ScheduleWhenOverdue, GuardField: "fld_status", GuardEquals: "in_review"},
				Then: domain.Service{Name: domain.ServiceSendNotification,
					Notify: &domain.Notify{RecipientField: "fld_submitted_by", PreferenceKey: "sla_breach"}},
			},
		},
	}
}

// TestRunScheduledEvents_detectsAndDedupesOverdueDocument covers the two behaviors that matter
// most: a newly-overdue, still-in_review Document gets exactly one Activity row and one
// notification on the first tick, and a second tick (the record unchanged) creates neither again
// -- the idempotency this function replaces internal/composition's own (retired) logSLABreaches
// for.
func TestRunScheduledEvents_detectsAndDedupesOverdueDocument(t *testing.T) {
	pool := testPool(t)
	store := data.NewStore(pool)
	ctx := context.Background()
	const email = "schedule_dedupe_test@example.com"

	ws, err := store.CreateWorkspace(ctx, "Schedule Dedupe Test", "schedule-dedupe-test-workspace")
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	cleanupTest(t, pool, ws.ID, email)
	wsCtx := data.WithWorkspaceScope(ctx, ws.ID)

	submitter, err := store.CreateRecord(wsCtx, domain.UserMachineID, map[string]any{"fld_name": "Schedule Dedupe", "fld_email": email})
	if err != nil {
		t.Fatalf("CreateRecord(submitter): %v", err)
	}
	if err := store.CreateCredential(ctx, email, "Schedule Dedupe", "hashed-value", true); err != nil {
		t.Fatalf("CreateCredential: %v", err)
	}

	machine := scheduleTestMachine("mch_schedule_fixture")
	document, err := store.CreateRecord(wsCtx, machine.ID, map[string]any{
		"fld_title":        "Contract",
		"fld_due_date":     "2026-09-01",
		"fld_status":       "in_review",
		"fld_submitted_by": submitter.ID,
	})
	if err != nil {
		t.Fatalf("CreateRecord(document): %v", err)
	}

	now := time.Date(2026, 9, 27, 0, 0, 0, 0, time.UTC)
	spy := &spyMailer{}
	if err := RunScheduledEvents(wsCtx, store, spy, []*domain.Machine{machine}, now); err != nil {
		t.Fatalf("RunScheduledEvents (first tick): %v", err)
	}
	spy.flush(t, pool, wsCtx)

	activities, err := store.ListRecordsBy(wsCtx, "mch_activity", "fld_record_id", document.ID)
	if err != nil {
		t.Fatalf("ListRecordsBy(mch_activity): %v", err)
	}
	if len(activities) != 1 {
		t.Fatalf("after first tick, got %d Activity rows, want 1", len(activities))
	}
	notifications, err := store.ListRecordsBy(wsCtx, "mch_notification", "fld_recipient", submitter.ID)
	if err != nil {
		t.Fatalf("ListRecordsBy(mch_notification): %v", err)
	}
	if len(notifications) != 1 {
		t.Fatalf("after first tick, got %d notifications, want 1", len(notifications))
	}
	if len(spy.sent) != 1 || spy.sent[0] != email {
		t.Errorf("after first tick, sent email to %v, want exactly [%q]", spy.sent, email)
	}

	// Second tick, same record, unchanged: no new Activity row, no new notification.
	if err := RunScheduledEvents(wsCtx, store, spy, []*domain.Machine{machine}, now); err != nil {
		t.Fatalf("RunScheduledEvents (second tick): %v", err)
	}
	spy.flush(t, pool, wsCtx)
	activities, err = store.ListRecordsBy(wsCtx, "mch_activity", "fld_record_id", document.ID)
	if err != nil {
		t.Fatalf("ListRecordsBy(mch_activity) after second tick: %v", err)
	}
	if len(activities) != 1 {
		t.Errorf("after second tick, got %d Activity rows, want still 1 (deduped)", len(activities))
	}
	notifications, err = store.ListRecordsBy(wsCtx, "mch_notification", "fld_recipient", submitter.ID)
	if err != nil {
		t.Fatalf("ListRecordsBy(mch_notification) after second tick: %v", err)
	}
	if len(notifications) != 1 {
		t.Errorf("after second tick, got %d notifications, want still 1 (deduped)", len(notifications))
	}
}

// TestRunScheduledEvents_skipsNotOverdueAndDecided covers the two guard conditions together: a
// Document not yet due, and one already decided (fld_status no longer in_review), neither produces
// an Activity row or a notification.
func TestRunScheduledEvents_skipsNotOverdueAndDecided(t *testing.T) {
	pool := testPool(t)
	store := data.NewStore(pool)
	ctx := context.Background()
	const email = "schedule_skip_test@example.com"

	ws, err := store.CreateWorkspace(ctx, "Schedule Skip Test", "schedule-skip-test-workspace")
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	cleanupTest(t, pool, ws.ID, email)
	wsCtx := data.WithWorkspaceScope(ctx, ws.ID)

	submitter, err := store.CreateRecord(wsCtx, domain.UserMachineID, map[string]any{"fld_name": "Schedule Skip", "fld_email": email})
	if err != nil {
		t.Fatalf("CreateRecord(submitter): %v", err)
	}
	if err := store.CreateCredential(ctx, email, "Schedule Skip", "hashed-value", true); err != nil {
		t.Fatalf("CreateCredential: %v", err)
	}

	machine := scheduleTestMachine("mch_schedule_skip_fixture")
	notYetDue, err := store.CreateRecord(wsCtx, machine.ID, map[string]any{
		"fld_title": "Not due yet", "fld_due_date": "2026-09-30", "fld_status": "in_review", "fld_submitted_by": submitter.ID,
	})
	if err != nil {
		t.Fatalf("CreateRecord(notYetDue): %v", err)
	}
	alreadyApproved, err := store.CreateRecord(wsCtx, machine.ID, map[string]any{
		"fld_title": "Already approved", "fld_due_date": "2026-09-01", "fld_status": "approved", "fld_submitted_by": submitter.ID,
	})
	if err != nil {
		t.Fatalf("CreateRecord(alreadyApproved): %v", err)
	}

	now := time.Date(2026, 9, 27, 0, 0, 0, 0, time.UTC)
	spy := &spyMailer{}
	if err := RunScheduledEvents(wsCtx, store, spy, []*domain.Machine{machine}, now); err != nil {
		t.Fatalf("RunScheduledEvents: %v", err)
	}
	spy.flush(t, pool, wsCtx)

	for _, rec := range []*data.Record{notYetDue, alreadyApproved} {
		activities, err := store.ListRecordsBy(wsCtx, "mch_activity", "fld_record_id", rec.ID)
		if err != nil {
			t.Fatalf("ListRecordsBy(mch_activity) for %s: %v", rec.ID, err)
		}
		if len(activities) != 0 {
			t.Errorf("record %s (%v) got %d Activity rows, want 0", rec.ID, rec.Values["fld_title"], len(activities))
		}
	}
	if len(spy.sent) != 0 {
		t.Errorf("sent email to %v, want none", spy.sent)
	}
}

// TestRunEvents_relationChangeNamesTheRelatedRecordsByTitle pins what evt_task_list_changed relies on: a
// `relation` Field's {old}/{new} read as the related record's own title, not its id -- and fall back to the
// stored value when that cannot be resolved, rather than leaving a hole in the history.
func TestRunEvents_relationChangeNamesTheRelatedRecordsByTitle(t *testing.T) {
	pool := testPool(t)
	store := data.NewStore(pool)
	ctx := context.Background()

	ws, err := store.CreateWorkspace(ctx, "Relation Title Test", "relation-title-test-workspace")
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	cleanupTest(t, pool, ws.ID, "unused_relation_title_test@example.com")
	wsCtx := data.WithWorkspaceScope(ctx, ws.ID)

	backlog, err := store.CreateRecord(wsCtx, "mch_list_fixture", map[string]any{"fld_name": "Backlog"})
	if err != nil {
		t.Fatalf("CreateRecord(list): %v", err)
	}
	doing, err := store.CreateRecord(wsCtx, "mch_list_fixture", map[string]any{"fld_name": "Pre-production"})
	if err != nil {
		t.Fatalf("CreateRecord(list): %v", err)
	}

	listMachine := &domain.Machine{
		ID:         "mch_list_fixture",
		Fields:     []domain.Field{{ID: "fld_name", Type: domain.FieldTypeText}},
		CardFields: []domain.CardField{{Field: "fld_name", Role: domain.CardFieldRoleTitle}},
	}
	taskMachine := &domain.Machine{
		ID: "mch_task_fixture",
		Fields: []domain.Field{
			{ID: "fld_title", Type: domain.FieldTypeText},
			{ID: "fld_list", Type: domain.FieldTypeRelation, RelatedMachine: "mch_list_fixture"},
		},
		Events: []domain.Event{{
			ID: "evt_list_changed_fixture", On: "fld_list",
			Then: domain.Service{Name: domain.ServiceLogActivity, Summary: `"{fld_title}" moved from {old} to {new}`},
		}},
	}
	machines := map[string]*domain.Machine{listMachine.ID: listMachine, taskMachine.ID: taskMachine}

	move := func(from, to any) string {
		t.Helper()
		RunEvents(wsCtx, Services{Store: store}, machines, taskMachine,
			&data.Record{ID: "tsk_1", Values: map[string]any{"fld_title": "Lock schedule", "fld_list": to}},
			"", map[string]any{"fld_title": "Lock schedule", "fld_list": from}, true)
		rows, err := store.ListRecords(wsCtx, "mch_activity")
		if err != nil {
			t.Fatalf("ListRecords(mch_activity): %v", err)
		}
		if len(rows) == 0 {
			t.Fatal("the move logged nothing")
		}
		last := rows[len(rows)-1]
		for _, r := range rows {
			if r.CreatedAt.After(last.CreatedAt) {
				last = r
			}
		}
		return displayString(last.Values["fld_summary"])
	}

	if got, want := move(backlog.ID, doing.ID), `"Lock schedule" moved from Backlog to Pre-production`; got != want {
		t.Errorf("summary = %q, want %q", got, want)
	}
	if got, want := move("", doing.ID), `"Lock schedule" moved from no value to Pre-production`; got != want {
		t.Errorf("an unset old list: summary = %q, want %q", got, want)
	}
	if got, want := move(backlog.ID, "lst_deleted"), `"Lock schedule" moved from Backlog to lst_deleted`; got != want {
		t.Errorf("a list that no longer resolves: summary = %q, want %q", got, want)
	}
}
