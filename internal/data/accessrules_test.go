package data

import (
	"context"
	"slices"
	"strings"
	"testing"

	"menata.app/internal/domain"
)

// A notification is its recipient's, and an activity entry follows the record it is about: one about an unrestricted
// Machine is everybody's, one about a house only its people's.
func TestHistoryAndNotificationsFollowTheRecord(t *testing.T) {
	pool := storePool(t)
	const ws = "ws_history_access_test"
	sys := WithWorkspaceScope(context.Background(), ws)
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM records WHERE workspace_id = $1`, ws); err != nil {
			t.Error(err)
		}
	})
	store := NewStore(pool)
	add := func(machine string, values map[string]any) string {
		t.Helper()
		r, err := store.CreateRecord(sys, machine, values)
		if err != nil {
			t.Fatal(err)
		}
		return r.ID
	}
	house := &domain.Machine{ID: "mch_hist_house", Access: &domain.AccessRule{Read: []domain.AccessArm{{Person: "fld_owner"}}}}
	rules := AccessRules([]*domain.Machine{house, {ID: "mch_activity"}, {ID: "mch_notification"}, {ID: "mch_hist_open"}})
	mine := add(house.ID, map[string]any{"fld_owner": "usr_a"})
	theirs := add(house.ID, map[string]any{"fld_owner": "usr_b"})
	about := func(machine, record, what string) {
		add("mch_activity", map[string]any{"fld_machine_id": machine, "fld_record_id": record, "fld_summary": what})
	}
	about(house.ID, mine, "mine")
	about(house.ID, theirs, "theirs")
	about("mch_hist_open", "rec_x", "open")
	add("mch_notification", map[string]any{"fld_recipient": "usr_a", "fld_message": "to a"})
	add("mch_notification", map[string]any{"fld_recipient": "usr_b", "fld_message": "to b"})

	words := func(ctx context.Context, machine, field string) string {
		t.Helper()
		records, err := store.ListRecords(ctx, machine)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range records {
			out = append(out, r.Values[field].(string))
		}
		slices.Sort(out)
		return strings.Join(out, ", ")
	}
	as := func(v AccessViewer) context.Context { return WithAccess(sys, rules, func() AccessViewer { return v }) }
	for _, c := range []struct {
		who                    string
		ctx                    context.Context
		history, notifications string
	}{
		{"a", as(AccessViewer{UserID: "usr_a"}), "mine, open", "to a"},
		{"b", as(AccessViewer{UserID: "usr_b"}), "open, theirs", "to b"},
		{"nobody", as(AccessViewer{}), "open", ""},
		{"admin", as(AccessViewer{UserID: "usr_c", All: true}), "mine, open, theirs", "to a, to b"},
	} {
		if got := words(c.ctx, "mch_activity", "fld_summary"); got != c.history {
			t.Errorf("%s sees history %q, want %q", c.who, got, c.history)
		}
		if got := words(c.ctx, "mch_notification", "fld_message"); got != c.notifications {
			t.Errorf("%s sees notifications %q, want %q", c.who, got, c.notifications)
		}
	}
}
