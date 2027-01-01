package data

import (
	"context"
	"errors"
	"sort"
	"strings"
	"testing"
)

// TestRecordAccessCoversEveryRead asks the same questions of every record statement as someone who may see a house and someone who
// may not: a list, a count, a lookup and a write must agree. The note inherits the house's rule, the step the note's.
func TestRecordAccessCoversEveryRead(t *testing.T) {
	pool := storePool(t)
	sys := WithWorkspaceScope(context.Background(), "ws_access_test")
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM records WHERE workspace_id = 'ws_access_test'`); err != nil {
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
	mine := add("mch_acc_house", map[string]any{"fld_name": "mine", "fld_team": "grp_a"})
	theirs := add("mch_acc_house", map[string]any{"fld_name": "theirs", "fld_owner": "usr_b"})
	myNote := add("mch_acc_note", map[string]any{"fld_house": mine})
	theirNote := add("mch_acc_note", map[string]any{"fld_house": theirs})
	orphan := add("mch_acc_note", map[string]any{"fld_house": ""})
	myStep := add("mch_acc_step", map[string]any{"fld_note": myNote})
	theirStep := add("mch_acc_step", map[string]any{"fld_note": theirNote})

	rules := map[string]AccessRule{
		"mch_acc_house": {GroupFields: []string{"fld_team"}, PersonFields: []string{"fld_owner"}, Roles: []string{"supervisor"}, Application: "app_x"},
		"mch_acc_note":  {ParentField: "fld_house", ParentMachine: "mch_acc_house"},
		"mch_acc_step":  {ParentField: "fld_note", ParentMachine: "mch_acc_note"},
	}
	as := func(v AccessViewer) context.Context { return WithAccess(sys, rules, func() AccessViewer { return v }) }

	ids := func(records []*Record, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range records {
			out = append(out, r.ID)
		}
		sort.Strings(out)
		return strings.Join(out, " ")
	}
	set := func(in ...string) string { sort.Strings(in); return strings.Join(in, " ") }
	all := []string{mine, theirs, myNote, theirNote, orphan, myStep, theirStep}

	for name, c := range map[string]struct {
		ctx                  context.Context
		houses, notes, steps string
	}{
		"group member":     {as(AccessViewer{UserID: "usr_a", Groups: []string{"grp_a"}}), set(mine), set(myNote), set(myStep)},
		"owner":            {as(AccessViewer{UserID: "usr_b"}), set(theirs), set(theirNote), set(theirStep)},
		"outsider":         {as(AccessViewer{UserID: "usr_c", Groups: []string{"grp_other"}}), "", "", ""},
		"nobody":           {as(AccessViewer{}), "", "", ""},
		"role":             {as(AccessViewer{UserID: "usr_c", Roles: map[string][]string{"app_x": {"supervisor"}}}), set(mine, theirs), set(myNote, theirNote, orphan), set(myStep, theirStep)},
		"role elsewhere":   {as(AccessViewer{UserID: "usr_c", Roles: map[string][]string{"app_y": {"supervisor"}}}), "", "", ""},
		"workspace admin":  {as(AccessViewer{All: true}), set(mine, theirs), set(myNote, theirNote, orphan), set(myStep, theirStep)},
		"the system's own": {sys, set(mine, theirs), set(myNote, theirNote, orphan), set(myStep, theirStep)},
	} {
		counts, err := store.CountRecordsByMachine(c.ctx, []string{"mch_acc_house", "mch_acc_note", "mch_acc_step"})
		if err != nil {
			t.Fatal(err)
		}
		for machine, want := range map[string]string{"mch_acc_house": c.houses, "mch_acc_note": c.notes, "mch_acc_step": c.steps} {
			n := len(strings.Fields(want))
			if got := ids(store.ListRecords(c.ctx, machine)); got != want {
				t.Errorf("%s: ListRecords %s = %q, want %q", name, machine, got, want)
			}
			selected, _, err := store.ListRecordsSelect(c.ctx, machine, "ds", nil, nil, 50)
			if got := ids(selected, err); got != want {
				t.Errorf("%s: ListRecordsSelect %s = %q, want %q", name, machine, got, want)
			}
			if got := ids(store.ListRecordsByIDs(c.ctx, machine, all)); got != want {
				t.Errorf("%s: ListRecordsByIDs %s = %q, want %q", name, machine, got, want)
			}
			for how, got := range map[string]func() (int, error){
				"CountRecords":       func() (int, error) { return store.CountRecords(c.ctx, machine) },
				"CountRecordsSelect": func() (int, error) { return store.CountRecordsSelect(c.ctx, machine, "ds", nil) },
			} {
				if have, err := got(); err != nil || have != n {
					t.Errorf("%s: %s %s = %d (%v), want %d", name, how, machine, have, err, n)
				}
			}
			if counts[machine] != n {
				t.Errorf("%s: CountRecordsByMachine %s = %d, want %d", name, machine, counts[machine], n)
			}
		}
		for house, note := range map[string]string{mine: myNote, theirs: theirNote} {
			want := ""
			if strings.Contains(c.notes, note) {
				want = note
			}
			if got := ids(store.ListRecordsBy(c.ctx, "mch_acc_note", "fld_house", house)); got != want {
				t.Errorf("%s: ListRecordsBy = %q, want %q", name, got, want)
			}
			if got := ids(store.ListRecordsByAny(c.ctx, "mch_acc_note", "ds", "fld_house", []string{house})); got != want {
				t.Errorf("%s: ListRecordsByAny = %q, want %q", name, got, want)
			}
			_, err := store.GetRecord(c.ctx, "mch_acc_note", note)
			if (err == nil) != (want != "") {
				t.Errorf("%s: GetRecord = %v, visible %v", name, err, want != "")
			}
		}
	}

	outsider := as(AccessViewer{UserID: "usr_c"})
	if _, err := store.UpdateRecord(outsider, "mch_acc_note", theirNote, map[string]any{"fld_house": theirs, "fld_body": "x"}); !errors.Is(err, ErrRecordNotFound) {
		t.Errorf("an outsider's update = %v, want not found", err)
	}
	if err := store.DeleteRecord(outsider, "mch_acc_note", theirNote); err != nil {
		t.Fatal(err)
	}
	if r, err := store.GetRecord(sys, "mch_acc_note", theirNote); err != nil || r.Values["fld_body"] != nil {
		t.Errorf("an outsider changed or removed a record: %v %v", r, err)
	}
}

// TestAsSystemReadsEverything: what the runtime computes and guards counts every record, whoever is acting.
func TestAsSystemReadsEverything(t *testing.T) {
	rules := map[string]AccessRule{"mch_acc_house": {GroupFields: []string{"fld_team"}}}
	ctx := WithAccess(context.Background(), rules, func() AccessViewer { return AccessViewer{UserID: "usr_c"} })
	var args []any
	if got := accessCondition(ctx, "mch_acc_house", "ws", &args); got != "FALSE" {
		t.Errorf("viewer in no group: %q, want FALSE", got)
	}
	if got := accessCondition(AsSystem(ctx), "mch_acc_house", "ws", &args); got != "" {
		t.Errorf("as system: %q, want no condition", got)
	}
}
