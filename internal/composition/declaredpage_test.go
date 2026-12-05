package composition

import (
	"context"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"menata.app/internal/data"
	"menata.app/internal/domain"
	"menata.app/internal/expression"
	"menata.app/internal/ir"
	"menata.app/internal/rendering"
)

// testToday is the fixed clock every page in this file is composed at.
var testToday = time.Date(2026, 10, 10, 9, 0, 0, 0, time.UTC)

// declaredPageLoader seeds `counts` records per status into a throwaway Machine, so a Binding has something
// to count. Statuses absent from `counts` get no record at all, which is the case row ordering has to handle.
func declaredPageLoader(t *testing.T, suffix string, counts map[string]int) (*Loader, context.Context) {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL to run the declared-page integration tests")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	machineID := "mch_declared_page_" + suffix
	store := data.NewStore(pool)
	ctx := data.WithWorkspaceScope(context.Background(), "ws_declared_page_test")
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM records WHERE machine_id = $1`, machineID); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})
	for status, n := range counts {
		for range n {
			if _, err := store.CreateRecord(ctx, machineID, map[string]any{"fld_status": status}); err != nil {
				t.Fatalf("seed: %v", err)
			}
		}
	}
	m := &domain.Machine{
		ID:     machineID,
		Fields: []domain.Field{{ID: "fld_status", Type: domain.FieldTypeStatus, Options: []string{"draft", "in_review", "approved", "rejected"}}},
		Datasets: []domain.Dataset{{
			ID: "ds_by_status", Source: machineID, Dimension: "fld_status",
			Measures: []domain.Measure{{ID: "msr_total", Aggregate: domain.AggregateCount}},
		}},
	}
	return NewLoader(store, map[string]*domain.Machine{machineID: m}), ctx
}

func boundMetricGrid(n int) domain.PageNode {
	root := domain.PageNode{Kind: "layout", Type: "grid", Props: map[string]string{"gap": "default"}}
	for range n {
		root.Children = append(root.Children, domain.PageNode{
			Kind: "component", Type: "Metric",
			Binding: &domain.PageBinding{Dataset: "ds_by_status", Measure: "msr_total", Rows: domain.PageRowsDimension},
		})
	}
	return root
}

func declaredRowsOf(tree ir.UINode) (out [][2]string) {
	for _, c := range tree.Children {
		out = append(out, [2]string{c.Props["label"], c.Props["value"]})
	}
	return out
}

// Declared option order, a declared option with no record as an explicit 0, and a value no option names last.
func TestDeclaredPage_rowsFollowOptionOrderAndKeepEmptyOptions(t *testing.T) {
	l, ctx := declaredPageLoader(t, "order", map[string]int{"approved": 2, "draft": 1, "legacy": 3})
	tree, err := DeclaredPage(ctx, l, domain.Actor{}, nil, testToday, nil, boundMetricGrid(1))
	if err != nil {
		t.Fatalf("DeclaredPage: %v", err)
	}
	want := [][2]string{{"draft", "1"}, {"in_review", "0"}, {"approved", "2"}, {"rejected", "0"}, {"legacy", "3"}}
	if got := declaredRowsOf(tree); !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %v, want %v", got, want)
	}
}

// A Collection bound to an option Dimension's rows gets every Measure per row -- including a declared option no
// record holds, as 0 -- so its template's `measure:<id>` resolves on every row, not only on a reference Dimension.
func TestDeclaredPage_anOptionDimensionCollectionReadsEveryMeasurePerRow(t *testing.T) {
	l, ctx := declaredPageLoader(t, "dimlist", map[string]int{"approved": 2, "draft": 1})
	root := domain.PageNode{Kind: "layout", Type: "stack", Children: []domain.PageNode{{
		Kind: "component", Type: string(domain.ComponentCollection), Props: map[string]string{"gap": "tight"},
		Binding: &domain.PageBinding{Dataset: "ds_by_status", Rows: domain.PageRowsDimension},
		Children: []domain.PageNode{{Kind: "component", Type: string(domain.ComponentProgress), From: map[string]string{
			"label": domain.PageRowLabelRole, "value": domain.PageMeasureRole("msr_total"), "max": domain.PageMeasureRole("msr_total"),
		}}},
	}}}
	tree, err := DeclaredPage(ctx, l, domain.Actor{}, nil, testToday, nil, root)
	if err != nil {
		t.Fatalf("DeclaredPage: %v", err)
	}
	var got [][2]string
	for _, c := range tree.Children[0].Children {
		got = append(got, [2]string{c.Props["label"], c.Props["value"]})
	}
	want := [][2]string{{"draft", "1"}, {"in_review", "0"}, {"approved", "2"}, {"rejected", "0"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %v, want %v", got, want)
	}
}

// A map ranges differently every run (007 §4.6), so one call passing proves little: 40 fresh loaders.
func TestDeclaredPage_rowOrderIsDeterministic(t *testing.T) {
	l, ctx := declaredPageLoader(t, "determinism", map[string]int{"zeta": 1, "alpha": 1, "mid": 1, "approved": 1})
	first, err := DeclaredPage(ctx, l, domain.Actor{}, nil, testToday, nil, boundMetricGrid(1))
	if err != nil {
		t.Fatal(err)
	}
	for i := range 40 {
		l2 := NewLoader(l.store, l.machines)
		again, err := DeclaredPage(ctx, l2, domain.Actor{}, nil, testToday, nil, boundMetricGrid(1))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(declaredRowsOf(first), declaredRowsOf(again)) {
			t.Fatalf("render %d differs: %v vs %v", i, declaredRowsOf(first), declaredRowsOf(again))
		}
	}
}

// Cost is the number of distinct Datasets, never the number of nodes: ten bound nodes over one Dataset are one
// read, and an unbound tree is none.
func TestDeclaredPage_queryCostIsFlatInNodeCount(t *testing.T) {
	l1, ctx1 := declaredPageLoader(t, "cost1", map[string]int{"draft": 1})
	if _, err := DeclaredPage(ctx1, l1, domain.Actor{}, nil, testToday, nil, boundMetricGrid(1)); err != nil {
		t.Fatal(err)
	}
	l10, ctx10 := declaredPageLoader(t, "cost10", map[string]int{"draft": 1})
	if _, err := DeclaredPage(ctx10, l10, domain.Actor{}, nil, testToday, nil, boundMetricGrid(10)); err != nil {
		t.Fatal(err)
	}
	if l1.Reads() != 1 || l10.Reads() != 1 {
		t.Errorf("reads = %d for one bound node and %d for ten; want 1 and 1", l1.Reads(), l10.Reads())
	}
	lNone, ctxNone := declaredPageLoader(t, "cost0", nil)
	static := domain.PageNode{Kind: "layout", Type: "stack", Children: []domain.PageNode{{Kind: "static", Type: "paragraph", Props: map[string]string{"text": "x"}}}}
	if _, err := DeclaredPage(ctxNone, lNone, domain.Actor{}, nil, testToday, nil, static); err != nil {
		t.Fatal(err)
	}
	if lNone.Reads() != 0 {
		t.Errorf("an unbound page read %d times; want 0", lNone.Reads())
	}
}

// recordListLoader seeds one record per title into a throwaway Machine that projects `title` and `status`, and
// declares a `select: records` Dataset over it ordered by title with the given limit.
func recordListLoader(t *testing.T, suffix string, titles []string, limit int) (*Loader, context.Context) {
	t.Helper()
	l, ctx := declaredPageLoader(t, suffix, nil)
	machineID := "mch_declared_page_" + suffix
	for _, title := range titles {
		if _, err := l.store.CreateRecord(ctx, machineID, map[string]any{"fld_title": title, "fld_status": "draft"}); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	m := &domain.Machine{
		ID: machineID,
		Fields: []domain.Field{
			{ID: "fld_title", Name: "Title", Type: domain.FieldTypeText},
			{ID: "fld_status", Name: "Status", Type: domain.FieldTypeStatus, Options: []string{"draft", "approved"}},
		},
		CardFields: []domain.CardField{
			{Field: "fld_title", Role: domain.CardFieldRoleTitle},
			{Field: "fld_status", Role: domain.CardFieldRoleStatus},
		},
		Datasets: []domain.Dataset{{
			ID: "ds_recent", Source: machineID, Select: domain.SelectRecords, Limit: limit,
			Sort: []domain.SortKey{{Field: "fld_title"}},
		}},
	}
	return NewLoader(l.store, map[string]*domain.Machine{machineID: m}), ctx
}

func recordList() domain.PageNode {
	return domain.PageNode{Kind: "layout", Type: "stack", Children: []domain.PageNode{{
		Kind: "component", Type: "Collection", Props: map[string]string{"gap": "tight"},
		Binding: &domain.PageBinding{Dataset: "ds_recent", Rows: domain.PageRowsRecords},
		Children: []domain.PageNode{{Kind: "layout", Type: "row", Children: []domain.PageNode{
			{Kind: "static", Type: "paragraph", From: map[string]string{"text": "title"}},
			{Kind: "component", Type: "StatusBadge", Props: map[string]string{"tone": "info"}, From: map[string]string{"label": "status"}},
		}}},
	}}}
}

func itemTexts(tree ir.UINode) (out []string) {
	for _, item := range tree.Children[0].Children {
		out = append(out, item.Children[0].Props["text"]+"/"+item.Children[1].Props["label"])
	}
	return out
}

// Items follow the Dataset's own `sort:` (applied by the database), carry the Machine's Projection and not a
// Field id, and the limit bounds the list.
func TestDeclaredPage_recordsFollowTheDatasetSortAndLimit(t *testing.T) {
	l, ctx := recordListLoader(t, "reclist", []string{"charlie", "alpha", "bravo", "delta"}, 3)
	tree, err := DeclaredPage(ctx, l, domain.Actor{}, nil, testToday, nil, recordList())
	if err != nil {
		t.Fatalf("DeclaredPage: %v", err)
	}
	want := []string{"alpha/draft", "bravo/draft", "charlie/draft"}
	if got := itemTexts(tree); !reflect.DeepEqual(got, want) {
		t.Errorf("items = %v, want %v", got, want)
	}
}

// 007 §20: the page reads the Dataset once however many records it holds, and once however many nodes name it.
func TestDeclaredPage_recordsQueryCostIsFlatInRecordCount(t *testing.T) {
	few, ctxFew := recordListLoader(t, "reccost1", []string{"a"}, 50)
	if _, err := DeclaredPage(ctxFew, few, domain.Actor{}, nil, testToday, nil, recordList()); err != nil {
		t.Fatal(err)
	}
	titles := make([]string, 30)
	for i := range titles {
		titles[i] = string(rune('a'+i%26)) + string(rune('a'+i/26))
	}
	many, ctxMany := recordListLoader(t, "reccost30", titles, 50)
	if _, err := DeclaredPage(ctxMany, many, domain.Actor{}, nil, testToday, nil, recordList()); err != nil {
		t.Fatal(err)
	}
	if few.Reads() != many.Reads() || many.Reads() != 1 {
		t.Errorf("reads = %d for one record and %d for thirty; want 1 and 1", few.Reads(), many.Reads())
	}
}

// A role the Machine does not project is a fault of the declaration surfaced by Lower, not a blank cell.
func TestDeclaredPage_recordsRefuseARoleTheMachineDoesNotProject(t *testing.T) {
	l, ctx := recordListLoader(t, "recrole", []string{"a"}, 5)
	page := recordList()
	page.Children[0].Children[0].Children[0].From = map[string]string{"text": "money"}
	if _, err := DeclaredPage(ctx, l, domain.Actor{}, nil, testToday, nil, page); err == nil {
		t.Fatal("DeclaredPage accepted a from: role the Machine does not project")
	}
}

// A per-viewer Dataset fails closed for a page that cannot say who is viewing, rather than listing everyone's.
func TestDeclaredPage_recordsOnAPerViewerDatasetNeedTheViewer(t *testing.T) {
	l, ctx := recordListLoader(t, "recviewer", []string{"a", "b"}, 5)
	ds := &l.machines["mch_declared_page_recviewer"].Datasets[0]
	ds.Where = &expression.Predicate{All: []expression.Comparison{{Field: "fld_title", Op: expression.OpEquals, Value: expression.SentinelCurrentUser}}}
	if _, err := DeclaredPage(ctx, l, domain.Actor{}, nil, testToday, nil, recordList()); err == nil {
		t.Fatal("a $current_user Dataset answered for an unknown viewer")
	}
	tree, err := DeclaredPage(ctx, NewLoader(l.store, l.machines), domain.Actor{ID: "a"}, nil, testToday, nil, recordList())
	if err != nil {
		t.Fatal(err)
	}
	if got := itemTexts(tree); !reflect.DeepEqual(got, []string{"a/draft"}) {
		t.Errorf("items = %v, want only the viewer's", got)
	}
}

// A page that claims its list is complete is told by the Data Plane whether the Dataset's own `limit:` bit,
// through the real loader and a real database: four records under a limit of three is cut, under five is not.
func TestDeclaredPage_completeNamesTheDatasetsBoundOnlyWhenItBit(t *testing.T) {
	for name, c := range map[string]struct {
		limit    int
		complete string
		want     string
	}{
		"cut and claimed":     {3, "true", "3"},
		"not cut and claimed": {5, "true", ""},
		"cut, no claim":       {3, "", ""},
	} {
		l, ctx := recordListLoader(t, "complete"+strings.ReplaceAll(name, " ", ""), []string{"charlie", "alpha", "bravo", "delta"}, c.limit)
		page := recordList()
		if c.complete != "" {
			page.Children[0].Props["complete"] = c.complete
		}
		tree, err := DeclaredPage(ctx, l, domain.Actor{}, nil, testToday, nil, page)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := tree.Children[0].Props["truncated"]; got != c.want {
			t.Errorf("%s: truncated = %q, want %q", name, got, c.want)
		}
	}
}

// A Dataset filtering on `$parameters.<name>` takes the value from the request's query, fails closed without
// it (no records AND no read -- an absent value is an ordinary request, not a fault, and not "everything"),
// and compares the supplied value as data: a value that is not a status lists nothing.
func TestDeclaredPage_recordsFilterOnARequestParameterAndFailClosedWithout(t *testing.T) {
	l, ctx := recordListLoader(t, "recparam", []string{"alpha", "bravo"}, 5)
	if _, err := l.store.CreateRecord(ctx, "mch_declared_page_recparam", map[string]any{"fld_title": "charlie", "fld_status": "approved"}); err != nil {
		t.Fatal(err)
	}
	ds := &l.machines["mch_declared_page_recparam"].Datasets[0]
	ds.Where = &expression.Predicate{All: []expression.Comparison{{Field: "fld_status", Op: expression.OpEquals, Value: expression.SentinelParameterPrefix + "status"}}}

	for name, c := range map[string]struct {
		params map[string]string
		want   []string
		reads  int
	}{
		"sent":            {map[string]string{"status": "approved"}, []string{"charlie/approved"}, 1},
		"sent, no match":  {map[string]string{"status": "x' OR '1'='1"}, nil, 1},
		"absent":          {nil, nil, 0},
		"empty":           {map[string]string{"status": ""}, nil, 0},
		"other name only": {map[string]string{"state": "approved"}, nil, 0},
	} {
		fresh := NewLoader(l.store, l.machines)
		tree, err := DeclaredPage(ctx, fresh, domain.Actor{}, c.params, testToday, nil, recordList())
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := itemTexts(tree); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: items = %v, want %v", name, got, c.want)
		}
		if fresh.Reads() != c.reads {
			t.Errorf("%s: reads = %d, want %d", name, fresh.Reads(), c.reads)
		}
	}
}

// An `update` Form's permission is answered per record, from the record already in hand: a Permission naming an
// actor Field lets the owner of one record edit it and not the next, and an append-only Machine is offered no form
// at all. The route and the starting values are the record's own.
func TestRecordEditFormIsPerRecordAndRefusesAppendOnly(t *testing.T) {
	m := &domain.Machine{
		ID: "mch_note",
		Fields: []domain.Field{
			{ID: "fld_title", Type: domain.FieldTypeText, Required: true},
			{ID: "fld_owner", Type: domain.FieldTypePerson},
		},
		Permissions: []domain.Permission{{ID: "perm_edit", Action: domain.ActionEdit, ActorField: "fld_owner"}},
	}
	mine := &data.Record{ID: "rec_mine", Values: map[string]any{"fld_title": "Mine", "fld_owner": "usr_me"}}
	theirs := &data.Record{ID: "rec_theirs", Values: map[string]any{"fld_title": "Theirs", "fld_owner": "usr_other"}}
	viewer := domain.Actor{ID: "usr_me"}

	a, b := recordEditForm(m, mine, viewer), recordEditForm(m, theirs, viewer)
	if !a.Permitted || b.Permitted {
		t.Errorf("Permitted = %v / %v, want true for the viewer's own record and false for another's", a.Permitted, b.Permitted)
	}
	if a.Route != "/machines/mch_note/records/rec_mine" || a.Method != domain.FormMethodPatch {
		t.Errorf("route/method = %q %q", a.Route, a.Method)
	}
	if len(a.Inputs) == 0 || a.Inputs[0].Default != "Mine" {
		t.Errorf("inputs do not start as the record's own values: %+v", a.Inputs)
	}

	m.AppendOnly = true
	if recordEditForm(m, mine, viewer).Permitted {
		t.Error("an append-only Machine was offered an edit form")
	}
}

// A `delete` Button's permission is answered per record from the record in hand, by the delete route's own two
// checks: the Machine's `delete` Permission against the record's values and `action.CanDelete`'s business-state
// rule. An append-only Machine is offered none. The route is the record's own generic one.
func TestRecordDeleteActionIsPerRecordAndRefusesAppendOnly(t *testing.T) {
	m := &domain.Machine{
		ID:          "mch_note",
		Fields:      []domain.Field{{ID: "fld_title", Type: domain.FieldTypeText}, {ID: "fld_owner", Type: domain.FieldTypePerson}},
		Permissions: []domain.Permission{{ID: "perm_delete", Action: domain.ActionDelete, ActorField: "fld_owner"}},
	}
	mine := &data.Record{ID: "rec_mine", Values: map[string]any{"fld_owner": "usr_me"}}
	theirs := &data.Record{ID: "rec_theirs", Values: map[string]any{"fld_owner": "usr_other"}}
	viewer := domain.Actor{ID: "usr_me"}

	a, b := recordDeleteAction(m, mine, viewer), recordDeleteAction(m, theirs, viewer)
	if !a.Permitted || b.Permitted {
		t.Errorf("Permitted = %v / %v, want true for the viewer's own record and false for another's", a.Permitted, b.Permitted)
	}
	if a.Route != "/machines/mch_note/records/rec_mine" {
		t.Errorf("route = %q", a.Route)
	}
	m.AppendOnly = true
	if recordDeleteAction(m, mine, viewer).Permitted {
		t.Error("an append-only Machine was offered a delete")
	}
}

// A `move` Button is offered per record: never on the end the list has nothing past, only to a viewer who may edit
// *that* record, and never for an append-only Machine.
func TestRecordMoveIsPerRecordAndRefusesAppendOnly(t *testing.T) {
	m := &domain.Machine{
		ID:          "mch_note",
		Fields:      []domain.Field{{ID: "fld_title", Type: domain.FieldTypeText}, {ID: "fld_owner", Type: domain.FieldTypePerson}},
		Permissions: []domain.Permission{{ID: "perm_edit", Action: domain.ActionEdit, ActorField: "fld_owner"}},
	}
	mine := &data.Record{ID: "rec_mine", Values: map[string]any{"fld_owner": "usr_me"}}
	theirs := &data.Record{ID: "rec_theirs", Values: map[string]any{"fld_owner": "usr_other"}}
	viewer := domain.Actor{ID: "usr_me"}

	a := recordMove(m, mine, viewer, true, true)
	if !a.Up || !a.Down || a.Route != "/machines/mch_note/records/rec_mine" {
		t.Errorf("own record in the middle: %+v", a)
	}
	if b := recordMove(m, theirs, viewer, true, true); b.Up || b.Down {
		t.Errorf("another's record was offered a move: %+v", b)
	}
	if c := recordMove(m, mine, viewer, false, true); c.Up || !c.Down {
		t.Errorf("first record: %+v, want no Up", c)
	}
	if d := recordMove(m, mine, viewer, true, false); !d.Up || d.Down {
		t.Errorf("last record: %+v, want no Down", d)
	}
	m.AppendOnly = true
	if e := recordMove(m, mine, viewer, true, true); e.Up || e.Down {
		t.Errorf("an append-only Machine was offered a move: %+v", e)
	}
}

func totalMetric(measure, label, tone string) domain.PageNode {
	props := map[string]string{"label": label}
	if tone != "" {
		props["tone"] = tone
	}
	return domain.PageNode{Kind: "component", Type: "Metric", Props: props,
		Binding: &domain.PageBinding{Dataset: "ds_by_status", Measure: measure, Rows: domain.PageRowsTotal}}
}

// A total is the Measure over every record, filtered by the Measure's own conjunction; a zero draws no tone.
func TestDeclaredPage_totalsFollowTheMeasureAndDropToneOnZero(t *testing.T) {
	l, ctx := declaredPageLoader(t, "totals", map[string]int{"draft": 2, "in_review": 1, "approved": 3})
	m := l.machines["mch_declared_page_totals"]
	m.Datasets[0].Measures = append(m.Datasets[0].Measures,
		domain.Measure{ID: "msr_open", Aggregate: domain.AggregateCount, Where: &expression.Predicate{All: []expression.Comparison{
			{Field: "fld_status", Op: expression.OpNotEquals, Value: "approved"},
			{Field: "fld_status", Op: expression.OpNotEquals, Value: "rejected"},
		}}},
		domain.Measure{ID: "msr_rejected", Aggregate: domain.AggregateCount, Where: &expression.Predicate{All: []expression.Comparison{
			{Field: "fld_status", Op: expression.OpEquals, Value: "rejected"},
		}}})
	root := domain.PageNode{Kind: "layout", Type: "grid", Props: map[string]string{"gap": "default"}, Children: []domain.PageNode{
		totalMetric("msr_total", "All", ""),
		totalMetric("msr_open", "Open", "warn"),
		totalMetric("msr_rejected", "Rejected", "bad"),
	}}
	tree, err := DeclaredPage(ctx, l, domain.Actor{}, nil, testToday, nil, root)
	if err != nil {
		t.Fatalf("DeclaredPage: %v", err)
	}
	type fig struct{ label, value, tone string }
	var got []fig
	for _, c := range tree.Children {
		got = append(got, fig{c.Props["label"], c.Props["value"], c.Props["tone"]})
	}
	want := []fig{{"All", "6", ""}, {"Open", "3", "warn"}, {"Rejected", "0", ""}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("figures = %v, want %v", got, want)
	}
}

// `$today` in a Measure is the request's injected date: the same records answer differently on a different day.
func TestDeclaredPage_aTotalResolvesTodayFromTheInjectedClock(t *testing.T) {
	l, ctx := declaredPageLoader(t, "totals_today", map[string]int{"draft": 1})
	m := l.machines["mch_declared_page_totals_today"]
	m.Fields = append(m.Fields, domain.Field{ID: "fld_due", Type: domain.FieldTypeDate})
	m.Datasets[0].Measures = append(m.Datasets[0].Measures, domain.Measure{ID: "msr_past", Aggregate: domain.AggregateCount,
		Where: &expression.Predicate{All: []expression.Comparison{{Field: "fld_due", Op: expression.OpLessThan, Value: expression.SentinelToday}}}})
	store := l.store
	if _, err := store.CreateRecord(ctx, m.ID, map[string]any{"fld_status": "draft", "fld_due": "2026-10-05"}); err != nil {
		t.Fatal(err)
	}
	root := domain.PageNode{Kind: "layout", Type: "grid", Props: map[string]string{"gap": "default"}, Children: []domain.PageNode{totalMetric("msr_past", "Past", "")}}
	value := func(now time.Time) string {
		tree, err := DeclaredPage(ctx, NewLoader(l.store, l.machines), domain.Actor{}, nil, now, nil, root)
		if err != nil {
			t.Fatal(err)
		}
		return tree.Children[0].Props["value"]
	}
	if got := value(testToday); got != "1" {
		t.Errorf("on %s the past-due count = %s, want 1", testToday.Format("2006-01-02"), got)
	}
	if got := value(time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)); got != "0" {
		t.Errorf("a week earlier the past-due count = %s, want 0", got)
	}
}

// A `transition` Button is offered per record: only toward an option of the status Field, never toward the value the
// record already holds, never where the Machine's declared edges refuse the move, only to a viewer who may edit
// *that* record, and never for an append-only Machine. The Field is the Machine's `status` role and `$done` is its
// `completion:`, so the page names neither.
func TestRecordTransitionIsPerRecordAndFollowsTheStateModel(t *testing.T) {
	m := &domain.Machine{
		ID: "mch_note",
		Fields: []domain.Field{
			{ID: "fld_title", Type: domain.FieldTypeText},
			{ID: "fld_owner", Type: domain.FieldTypePerson},
			{ID: "fld_status", Type: domain.FieldTypeStatus, Options: []string{"todo", "doing", "done"}, Default: "todo"},
		},
		CardFields:  []domain.CardField{{Field: "fld_status", Role: domain.CardFieldRoleStatus}},
		Completion:  &domain.Completion{Field: "fld_status", Done: "done"},
		Permissions: []domain.Permission{{ID: "perm_edit", Action: domain.ActionEdit, ActorField: "fld_owner"}},
		Transitions: []domain.Transition{
			{ID: "t1", Field: "fld_status", From: "todo", To: "doing", Action: domain.ActionEdit},
			{ID: "t2", Field: "fld_status", From: "doing", To: "done", Action: domain.ActionEdit},
		},
	}
	todo := &data.Record{ID: "rec_a", Values: map[string]any{"fld_owner": "usr_me", "fld_status": "todo"}}
	doing := &data.Record{ID: "rec_b", Values: map[string]any{"fld_owner": "usr_me", "fld_status": "doing"}}
	theirs := &data.Record{ID: "rec_c", Values: map[string]any{"fld_owner": "usr_other", "fld_status": "todo"}}
	viewer := domain.Actor{ID: "usr_me"}

	a := recordTransition(m, todo, viewer)
	if a.Route != "/machines/mch_note/records/rec_a" || a.Field != "fld_status" || a.Done != "done" || a.Reopen != "todo" {
		t.Errorf("answer = %+v", a)
	}
	check := func(label string, tr interface{ Allows(string) (bool, bool) }, target string, wantAllowed, wantKnown bool) {
	}
	_ = check
	cases := []struct {
		name           string
		rec            *data.Record
		target         string
		allowed, known bool
	}{
		{"declared edge", todo, "doing", true, true},
		{"the value it already holds", todo, "todo", false, true},
		{"an edge the state model does not declare", todo, "done", false, true},
		{"the next edge", doing, "done", true, true},
		{"not an option", todo, "blocked", false, false},
		{"another's record", theirs, "doing", false, true},
	}
	for _, tc := range cases {
		got, known := recordTransition(m, tc.rec, viewer).Allows(tc.target)
		if got != tc.allowed || known != tc.known {
			t.Errorf("%s: Allows(%q) = %v, %v; want %v, %v", tc.name, tc.target, got, known, tc.allowed, tc.known)
		}
	}
	m.AppendOnly = true
	if got, _ := recordTransition(m, doing, viewer).Allows("done"); got {
		t.Error("an append-only Machine was offered a transition")
	}
}

// A step limited to a role or to the person the record names is offered only to a viewer who passes it, so a button
// is not drawn for a move the patch route would answer 403.
func TestRecordTransitionOffersOnlyTheStepsTheViewerMayTake(t *testing.T) {
	m := &domain.Machine{
		ID: "mch_leave", ApplicationID: "app_leave",
		Fields: []domain.Field{
			{ID: "fld_manager", Type: domain.FieldTypePerson},
			{ID: "fld_status", Type: domain.FieldTypeStatus, Options: []string{"open", "approved"}, Default: "open"},
		},
		CardFields: []domain.CardField{{Field: "fld_status", Role: domain.CardFieldRoleStatus}},
		Transitions: []domain.Transition{
			{ID: "t1", Field: "fld_status", From: "open", To: "approved", Action: domain.ActionEdit, Roles: []string{"manajer"}, ActorField: "fld_manager"},
		},
	}
	rec := &data.Record{ID: "rec_a", Values: map[string]any{"fld_manager": "usr_sari", "fld_status": "open"}}
	for name, tc := range map[string]struct {
		viewer domain.Actor
		want   bool
	}{
		"the named manager":         {domain.Actor{ID: "usr_sari", Roles: map[string][]string{"app_leave": {"manajer"}}}, true},
		"another manager":           {domain.Actor{ID: "usr_budi", Roles: map[string][]string{"app_leave": {"manajer"}}}, false},
		"the named person, no role": {domain.Actor{ID: "usr_sari", Roles: map[string][]string{"app_leave": {"karyawan"}}}, false},
	} {
		if got, _ := recordTransition(m, rec, tc.viewer).Allows("approved"); got != tc.want {
			t.Errorf("%s: Allows = %v, want %v", name, got, tc.want)
		}
	}
}

// referenceDimensionLoader seeds two Projects and Tasks pointing at them, one pointing at a Project that no longer
// exists and one pointing at none, so a Dimension over the relation Field has every case to name.
func referenceDimensionLoader(t *testing.T) (*Loader, context.Context, map[string]string) {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL to run the declared-page integration tests")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	store := data.NewStore(pool)
	ctx := data.WithWorkspaceScope(context.Background(), "ws_declared_page_test")
	const projectID, taskID = "mch_dp_ref_project", "mch_dp_ref_task"
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM records WHERE machine_id = ANY($1)`, []string{projectID, taskID}); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})
	ids := map[string]string{}
	for _, name := range []string{"Zebra launch", "Alpha launch"} {
		rec, err := store.CreateRecord(ctx, projectID, map[string]any{"fld_name": name})
		if err != nil {
			t.Fatal(err)
		}
		ids[name] = rec.ID
	}
	for ref, n := range map[string]int{ids["Zebra launch"]: 1, ids["Alpha launch"]: 2, "rec_deleted_long_ago": 4} {
		for range n {
			if _, err := store.CreateRecord(ctx, taskID, map[string]any{"fld_project": ref}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := store.CreateRecord(ctx, taskID, map[string]any{}); err != nil {
		t.Fatal(err)
	}
	project := &domain.Machine{ID: projectID, Fields: []domain.Field{{ID: "fld_name", Type: domain.FieldTypeText}}}
	task := &domain.Machine{
		ID:     taskID,
		Fields: []domain.Field{{ID: "fld_project", Type: domain.FieldTypeRelation, RelatedMachine: projectID}},
		Datasets: []domain.Dataset{{
			ID: "ds_by_project", Source: taskID, Dimension: "fld_project",
			Measures: []domain.Measure{{ID: "msr_total", Aggregate: domain.AggregateCount}},
		}},
	}
	return NewLoader(store, map[string]*domain.Machine{projectID: project, taskID: task}), ctx, ids
}

// A Dimension over a reference Field names each row by the related record's title, in title order, keeps the id
// for a link, and leaves out a value naming nothing and an unset one -- never an opaque id as a label.
func TestDeclaredPage_aReferenceDimensionIsNamedByTheRelatedRecordsTitle(t *testing.T) {
	l, ctx, ids := referenceDimensionLoader(t)
	b := domain.PageBinding{Dataset: "ds_by_project", Measure: "msr_total", Rows: domain.PageRowsDimension}
	for i := range 20 {
		rows, err := bindingRows(ctx, NewLoader(l.store, l.machines), testToday, b)
		if err != nil {
			t.Fatal(err)
		}
		want := []ir.Row{
			// Numbers (the bare figures a fraction's bar reads) and Attrs (the related record's own Fields, a Table's
			// `row:<field>` columns) ride along since 2026-10-18.
			{Label: "Alpha launch", Key: ids["Alpha launch"], Value: "2", Measures: map[string]string{"msr_total": "2"}, Numbers: map[string]string{"msr_total": "2"}, Attrs: map[string]string{"fld_name": "Alpha launch"}},
			{Label: "Zebra launch", Key: ids["Zebra launch"], Value: "1", Measures: map[string]string{"msr_total": "1"}, Numbers: map[string]string{"msr_total": "1"}, Attrs: map[string]string{"fld_name": "Zebra launch"}},
		}
		if !reflect.DeepEqual(rows, want) {
			t.Fatalf("run %d: rows = %v, want %v", i, rows, want)
		}
	}
}

// TestFillDerivedDateUsesTheRequestsClockAndTheMachinesCompletion: the same date is bad while open and good once
// the record is complete, at a `now` the test chooses; no date leaves both roles empty, and a Machine with no
// `date` role gets neither key.
func TestFillDerivedDateUsesTheRequestsClockAndTheMachinesCompletion(t *testing.T) {
	m := &domain.Machine{
		ID:         "mch_x",
		Fields:     []domain.Field{{ID: "fld_due"}, {ID: "fld_status"}},
		CardFields: []domain.CardField{{Field: "fld_due", Role: domain.CardFieldRoleDate}},
		Completion: &domain.Completion{Field: "fld_status", Done: "done"},
	}
	now := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	fill := func(m *domain.Machine, vals map[string]any) map[string]string {
		item := map[string]string{}
		fillDerivedDate(item, m, &data.Record{Values: vals}, now)
		return item
	}
	open := fill(m, map[string]any{"fld_due": "2026-10-01", "fld_status": "todo"})
	if open[domain.PageDateLabelRole] != "01 Oct" || open[domain.PageDateToneRole] != string(domain.ToneBad) {
		t.Errorf("open and past: %v", open)
	}
	done := fill(m, map[string]any{"fld_due": "2026-10-01", "fld_status": "done"})
	if done[domain.PageDateToneRole] != string(domain.ToneGood) {
		t.Errorf("complete and past: %v", done)
	}
	if none := fill(m, map[string]any{"fld_status": "todo"}); none[domain.PageDateLabelRole] != "" || none[domain.PageDateToneRole] != "" {
		t.Errorf("no date must leave both empty: %v", none)
	}
	if k := fill(&domain.Machine{ID: "mch_y"}, nil); len(k) != 0 {
		t.Errorf("a Machine with no date role gets no derived keys: %v", k)
	}
}

func TestFillDerivedGroupNamesTheListOrTheOption(t *testing.T) {
	ref := &domain.Machine{
		ID:     "mch_x",
		Fields: []domain.Field{{ID: "fld_list", Type: domain.FieldTypeRelation, RelatedMachine: "mch_list"}},
		Views:  []domain.View{{ID: "vw", Type: domain.ViewBoard, GroupBy: "fld_list"}},
	}
	rels := rendering.RelationOptions{"mch_list": {{ID: "l1", Label: "Doing"}, {ID: "l2", Label: ""}}}
	fill := func(m *domain.Machine, vals map[string]any) map[string]string {
		item := map[string]string{}
		fillDerivedGroup(item, m, &data.Record{Values: vals}, rels)
		return item
	}
	if got := fill(ref, map[string]any{"fld_list": "l1"})[domain.PageGroupLabelRole]; got != "Doing" {
		t.Errorf("a reference group is named by the related record's title, got %q", got)
	}
	if got := fill(ref, map[string]any{"fld_list": "l2"})[domain.PageGroupLabelRole]; got != "" {
		t.Errorf("a deleted list must not leak its id, got %q", got)
	}
	if got := fill(ref, nil)[domain.PageGroupLabelRole]; got != "" {
		t.Errorf("a record in no list has no group, got %q", got)
	}
	opt := &domain.Machine{
		ID:     "mch_y",
		Fields: []domain.Field{{ID: "fld_s", Type: domain.FieldTypeStatus}},
		Views:  []domain.View{{ID: "vw", Type: domain.ViewBoard, GroupBy: "fld_s"}},
	}
	if got := fill(opt, map[string]any{"fld_s": "todo"})[domain.PageGroupLabelRole]; got != "todo" {
		t.Errorf("an option group is the option itself, got %q", got)
	}
	if k := fill(&domain.Machine{ID: "mch_z"}, nil); len(k) != 0 {
		t.Errorf("a Machine whose View groups by nothing gets no derived key: %v", k)
	}
}

func weekDataset(lo, hi string) (domain.Dataset, *domain.Machine) {
	src := &domain.Machine{ID: "mch_t", CardFields: []domain.CardField{{Field: "fld_due", Role: domain.CardFieldRoleDate}}}
	return domain.Dataset{ID: "ds_w", Source: "mch_t", Where: &expression.Predicate{All: []expression.Comparison{
		{Field: "fld_due", Op: expression.OpGreaterOrEqual, Value: lo},
		{Field: "fld_due", Op: expression.OpLessOrEqual, Value: hi},
	}}}, src
}

// A stored value that is no day of the window ("2026-10-14x" passes a lexical bound) is a record the page cannot place: it
// is keyed to no bucket -- "" -- and the page says so, instead of failing for everyone who opens the calendar.
func TestDateBucketsKeyAStrayDateToNoBucket(t *testing.T) {
	ds, src := weekDataset("$week", "$week+6")
	rec := func(due any) *data.Record { return &data.Record{Values: map[string]any{"fld_due": due}} }
	_, keys, err := dateBuckets(ds, src, []*data.Record{rec("2026-10-14x"), rec("2026-10-14"), rec(nil), rec("2026-11-01"), rec(20261014)},
		expression.Context{Today: "2026-10-14", Parameters: map[string]string{}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(keys, []string{"", "2026-10-14", "", "", ""}) {
		t.Errorf("keys = %q, want only the real day keyed", keys)
	}
}

// The days a grouped list draws are the Dataset's own window, read back the way the database reads it: Monday to
// Sunday for `$week`..`$week+6`, a written range for literals, in order, each exactly once, and the label is the
// day's short name.
func TestDateBucketsAreTheDatasetsOwnWindow(t *testing.T) {
	ds, src := weekDataset("$week", "$week+6")
	rec := func(due string) *data.Record { return &data.Record{Values: map[string]any{"fld_due": due}} }
	b, keys, err := dateBuckets(ds, src, []*data.Record{rec("2026-10-12"), rec("2026-10-18")},
		expression.Context{Today: "2026-10-14", Parameters: map[string]string{}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != 7 || b[0].Key != "2026-10-12" || b[0].Label != "Mon 12 Oct" || b[6].Key != "2026-10-18" || b[6].Label != "Sun 18 Oct" {
		t.Fatalf("buckets = %+v", b)
	}
	if !reflect.DeepEqual(keys, []string{"2026-10-12", "2026-10-18"}) {
		t.Errorf("keys = %v", keys)
	}
	// next week, through the parameter the page's link sends
	b, _, err = dateBuckets(ds, src, nil, expression.Context{Today: "2026-10-14", Parameters: map[string]string{"week": "1"}}, false)
	if err != nil || b[0].Key != "2026-10-19" {
		t.Errorf("?week=1 starts at %+v (%v), want 2026-10-19", b, err)
	}
	ds, src = weekDataset("2026-02-27", "2026-03-02") // across a month end, not a leap year
	b, _, err = dateBuckets(ds, src, nil, expression.Context{}, false)
	if err != nil || len(b) != 4 || b[1].Key != "2026-02-28" || b[2].Key != "2026-03-01" {
		t.Errorf("a literal window over a month end = %+v (%v)", b, err)
	}
}

func TestDateBucketsRefuseAWindowThatIsNotARangeOfDays(t *testing.T) {
	for name, c := range map[string]struct{ lo, hi, want string }{
		"inverted":                  {"2026-10-18", "2026-10-12", "not a range"},
		"longer than a group draws": {"2026-01-01", "2026-12-31", "exceeds"},
		"a bound that is no date":   {"soon", "2026-10-12", "not a date"},
		"a parameter not sent":      {"$parameters.from", "2026-10-12", "resolves to nothing"},
	} {
		ds, src := weekDataset(c.lo, c.hi)
		_, _, err := dateBuckets(ds, src, nil, expression.Context{Parameters: map[string]string{}}, false)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want an error mentioning %q, got %v", name, c.want, err)
		}
	}
	ds, src := weekDataset("2026-10-12", "2026-10-12")
	if b, _, err := dateBuckets(ds, src, nil, expression.Context{}, false); err != nil || len(b) != 1 {
		t.Errorf("a one-day window = %+v (%v), want one bucket", b, err)
	}
}

// The most days a group draws is a limit on the span, counted inclusively: sixty-two days are drawn and sixty-three
// are refused, and a window missing either bound is no range at all.
func TestDateBucketsCapIsInclusiveAndNeedsBothBounds(t *testing.T) {
	ds, src := weekDataset("2026-01-01", "2026-03-03") // 31 + 28 + 3 = 62 days
	if b, _, err := dateBuckets(ds, src, nil, expression.Context{}, false); err != nil || len(b) != domain.PageGroupMaxBuckets {
		t.Errorf("62 days = %d buckets (%v), want all drawn", len(b), err)
	}
	ds, src = weekDataset("2026-01-01", "2026-03-04")
	if _, _, err := dateBuckets(ds, src, nil, expression.Context{}, false); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Errorf("63 days: want a refusal, got %v", err)
	}
	for name, keep := range map[string]func([]expression.Comparison) []expression.Comparison{
		"no upper bound": func(c []expression.Comparison) []expression.Comparison { return c[:1] },
		"no lower bound": func(c []expression.Comparison) []expression.Comparison { return c[1:] },
	} {
		ds, src = weekDataset("2026-10-12", "2026-10-18")
		ds.Where.All = keep(ds.Where.All)
		if _, _, err := dateBuckets(ds, src, nil, expression.Context{}, false); err == nil || !strings.Contains(err.Error(), "not a range") {
			t.Errorf("%s: want a refusal that it is no range, got %v", name, err)
		}
	}
}

// Bounds on a Field other than the date role are that Field's own and do not move the window.
func TestDateBucketsReadOnlyTheDateRolesBounds(t *testing.T) {
	ds, src := weekDataset("2026-10-12", "2026-10-18")
	ds.Where.All = append(ds.Where.All,
		expression.Comparison{Field: "fld_other", Op: expression.OpGreaterOrEqual, Value: "2026-01-01"},
		expression.Comparison{Field: "fld_other", Op: expression.OpLessOrEqual, Value: "2026-01-02"})
	b, _, err := dateBuckets(ds, src, nil, expression.Context{}, false)
	if err != nil || len(b) != 7 || b[0].Key != "2026-10-12" {
		t.Errorf("buckets = %+v (%v), want the date role's own week", b, err)
	}
}

// The day the request is on is the one bucket marked current; a request with no date, or a window that does not
// reach it, marks none.
func TestDateBucketsMarkTheRequestsOwnDay(t *testing.T) {
	for name, tc := range map[string]struct {
		today string
		want  []bool
	}{
		"inside":  {"2026-10-14", []bool{false, false, true, false, false, false, false}},
		"no date": {"", make([]bool, 7)},
		"outside": {"2026-11-01", make([]bool, 7)},
	} {
		ds, src := weekDataset("2026-10-12", "2026-10-18")
		b, _, err := dateBuckets(ds, src, nil, expression.Context{Today: tc.today}, false)
		if err != nil {
			t.Fatal(err)
		}
		for i, bk := range b {
			if bk.Current != tc.want[i] {
				t.Errorf("%s: bucket %s current = %v, want %v", name, bk.Key, bk.Current, tc.want[i])
			}
		}
	}
}

// A step moves the request's own offset, never the default's: from week 3 a "next" link is week 4, and a link back
// to this week is the plain route (""), not ?week=0. The clamp is the one `$week` reads.
func TestWeekStepMovesTheRequestsOwnOffsetAndClampsWhereTheDatasetDoes(t *testing.T) {
	for name, c := range map[string]struct {
		params map[string]string
		by     int
		want   string
	}{
		"forward from this week":       {nil, 1, "1"},
		"back from this week":          {nil, -1, "-1"},
		"on from a later week":         {map[string]string{"week": "3"}, 1, "4"},
		"back onto this week is plain": {map[string]string{"week": "1"}, -1, ""},
		"a junk offset is this week":   {map[string]string{"week": "abc"}, 1, "1"},
		"the upper bound holds":        {map[string]string{"week": "520"}, 1, "520"},
		"the lower bound holds":        {map[string]string{"week": "-520"}, -1, "-520"},
	} {
		if got := windowStep("week", c.params, c.by); got != c.want {
			t.Errorf("%s: weekStep = %q, want %q", name, got, c.want)
		}
	}
}

// `window:` says the Dataset's own window in words, through the reader the day buckets use, so the words and the
// days drawn cannot disagree; an unreadable window is an error and not blank words.
func TestWindowWordsAreTheDatasetsOwnWindow(t *testing.T) {
	ds, src := weekDataset("$week", "$week+6")
	for week, want := range map[string]string{"0": "12 – 18 Oct 2026", "1": "19 – 25 Oct 2026", "-3": "21 – 27 Sep 2026"} {
		got, err := windowWords(ds, src, expression.Context{Today: "2026-10-14", Parameters: map[string]string{"week": week}})
		if err != nil || got != want {
			t.Errorf("?week=%s: windowWords = %q (%v), want %q", week, got, err, want)
		}
	}
	if _, err := windowWords(ds, src, expression.Context{}); err == nil {
		t.Error("a window with no date to resolve against answered words instead of an error")
	}
}

// TestAStatusWithNoValueStillHasANeutralTone (found by the route sweep on the purchase-order page): a record whose status Field
// holds nothing yet (a PO whose contract had none) has no tone to speak of, but a template reading `tone:` must still find the
// key -- it was missing, and the whole page answered 500 for want of it.
func TestAStatusWithNoValueStillHasANeutralTone(t *testing.T) {
	m := &domain.Machine{ID: "mch_x", Fields: []domain.Field{{ID: "fld_s", Type: domain.FieldTypeStatus, Options: []string{"A", "B"}}}}
	item := map[string]string{}
	fillFieldColumns(item, m, &data.Record{Values: map[string]any{}}, nil, []string{"fld_s"}, nil, domain.NumberFormatInternational)
	if got := item[domain.PageFieldToneRole("fld_s")]; got != string(domain.ToneNeutral) {
		t.Errorf("tone of an empty status = %q, want neutral", got)
	}
	fillFieldColumns(item, m, &data.Record{Values: map[string]any{"fld_s": "B"}}, nil, []string{"fld_s"}, nil, domain.NumberFormatInternational)
	if _, ok := item[domain.PageFieldToneRole("fld_s")]; !ok {
		t.Error("a status with a value lost its tone key")
	}
}

// TestFillDerivedPersonIsEmptyForNobody: the Avatar's initials come from the person the record names, and a record naming nobody holds
// the empty string -- which leaves the node undrawn, where "?" would say someone is assigned.
func TestFillDerivedPersonIsEmptyForNobody(t *testing.T) {
	for name, tc := range map[string]struct{ person, want string }{
		"two words": {"Budi Santoso", "BS"},
		"one word":  {"Budi", "B"},
		"lower":     {"dedi wahyu", "DW"},
		"nobody":    {"", ""},
		"blank":     {"   ", ""},
	} {
		item := map[string]string{string(domain.CardFieldRolePerson): tc.person}
		fillDerivedPerson(item)
		if got, present := item[domain.PagePersonInitialsRole]; got != tc.want || !present {
			t.Errorf("%s: initials = %q (present %v), want %q present", name, got, present, tc.want)
		}
	}
}

// A bucket says its name in parts -- the weekday, the date, the bare day number -- so a heading can set them apart.
func TestDateBucketsNameTheirPartsForAHeading(t *testing.T) {
	ds, src := weekDataset("2026-10-05", "2026-10-11")
	b, _, err := dateBuckets(ds, src, nil, expression.Context{}, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := b[0]; got.Day != "Mon" || got.Date != "05 Oct" || got.Number != "5" || got.Label != "Mon 05 Oct" {
		t.Errorf("first bucket = %+v, want Mon / 05 Oct / 5 / Mon 05 Oct", got)
	}
	if got := b[6]; got.Number != "11" || got.Day != "Sun" {
		t.Errorf("last bucket = %+v", got)
	}
}

// `fill: weeks` widens a window to whole Monday-to-Sunday weeks: October 2026 starts on a Thursday and ends on a Saturday, so the grid begins
// the Monday before and ends the Sunday after, and exactly the days added are outside the window. A window that is already whole weeks gains
// nothing, and a window inside one week gains the rest of it.
func TestDateBucketsFillWholeWeeksAndMarkTheDaysAdded(t *testing.T) {
	for name, tc := range map[string]struct {
		lo, hi, first, last string
		days, outside       int
	}{
		"a month":         {"2026-10-01", "2026-10-31", "2026-09-28", "2026-11-01", 35, 4},
		"whole weeks":     {"2026-10-05", "2026-10-18", "2026-10-05", "2026-10-18", 14, 0},
		"inside one week": {"2026-10-07", "2026-10-08", "2026-10-05", "2026-10-11", 7, 5},
		"a leap February": {"2028-02-01", "2028-02-29", "2028-01-31", "2028-03-05", 35, 6},
	} {
		ds, src := weekDataset(tc.lo, tc.hi)
		b, _, err := dateBuckets(ds, src, nil, expression.Context{}, true)
		if err != nil {
			t.Fatal(err)
		}
		out := 0
		for _, bk := range b {
			if bk.Outside {
				out++
			}
		}
		if len(b) != tc.days || b[0].Key != tc.first || b[len(b)-1].Key != tc.last || out != tc.outside {
			t.Errorf("%s: %d days %s..%s with %d outside, want %d days %s..%s with %d outside", name, len(b), b[0].Key, b[len(b)-1].Key, out, tc.days, tc.first, tc.last, tc.outside)
		}
		if len(b)%7 != 0 || b[0].Key != tc.first {
			t.Errorf("%s: a grid of whole weeks has a multiple of seven days", name)
		}
	}
	// Without fill the window is exactly its own days, none outside.
	ds, src := weekDataset("2026-10-01", "2026-10-31")
	b, _, _ := dateBuckets(ds, src, nil, expression.Context{}, false)
	if len(b) != 31 || b[0].Outside {
		t.Errorf("unfilled October = %d days, first outside=%v", len(b), b[0].Outside)
	}
}

// A sort naming the related record's column becomes a correlated subquery scoped to the same Workspace: the lists of a board in the board's
// order, whatever their ids are. The fragment is built from validated identifiers only.
func TestSortKeysForOrdersByTheRelatedRecordsColumn(t *testing.T) {
	m := &domain.Machine{ID: "mch_task", Fields: []domain.Field{{ID: "fld_list", Type: domain.FieldTypeRelation, RelatedMachine: "mch_list"}}}
	keys, err := sortKeysFor(m, []domain.SortKey{{Field: "fld_list", By: "sort_order"}, {Field: "sort_order"}})
	if err != nil {
		t.Fatal(err)
	}
	col := keys[0].Column
	for _, want := range []string{"SELECT", "sort_order", "records", "data->>'fld_list'", "workspace_id"} {
		if !strings.Contains(col, want) {
			t.Errorf("column %q lacks %q", col, want)
		}
	}
	if keys[1].Column != "sort_order" {
		t.Errorf("a plain sort changed: %q", keys[1].Column)
	}
	if _, err := sortKeysFor(m, []domain.SortKey{{Field: "fld_list", By: "data->>'x'"}}); err == nil {
		t.Error("a `by:` that is not a record column was built into SQL")
	}
}

// A card is offered for moving only to someone who may edit that record: a Permission naming an actor Field lets the owner of one record move it and
// not the next, an append-only Machine moves nothing, and a record a parent freezes is not moved.
func TestDragPermittedIsPerRecordAndRefusesWhatTheRouteWouldRefuse(t *testing.T) {
	m := &domain.Machine{
		ID:          "mch_note",
		Fields:      []domain.Field{{ID: "fld_owner", Type: domain.FieldTypePerson}},
		Permissions: []domain.Permission{{ID: "perm_edit", Action: domain.ActionEdit, ActorField: "fld_owner"}},
	}
	mine := &data.Record{ID: "rec_mine", Values: map[string]any{"fld_owner": "usr_me"}}
	theirs := &data.Record{ID: "rec_theirs", Values: map[string]any{"fld_owner": "usr_other"}}
	viewer := domain.Actor{ID: "usr_me"}
	if !dragPermitted(m, mine, viewer, false) {
		t.Error("the owner of a record may move it")
	}
	if dragPermitted(m, theirs, viewer, false) {
		t.Error("a viewer who may not edit another's record is offered to move it")
	}
	if dragPermitted(m, mine, viewer, true) {
		t.Error("a record its parent freezes is offered to move")
	}
	m.AppendOnly = true
	if dragPermitted(m, mine, viewer, false) {
		t.Error("an append-only Machine's record is offered to move")
	}
}

// A `create` Permission that names an actor Field is judged by the create route on the values it is about to write -- after the
// defaults and the stamps. The page's form must be offered on the same footing: on 2026-10-26 Example Studio's "Add Task" opened an
// empty dialog, because the courtesy check ran against no record, so `actor_field: fld_task_owner` could never hold -- though the
// Owner is stamped with the viewer and the route accepts the write.
func TestCreateFormIsOfferedWhenTheStampedActorFieldWillBeTheViewer(t *testing.T) {
	m := &domain.Machine{
		ID: "mch_task",
		Fields: []domain.Field{
			{ID: "fld_title", Type: domain.FieldTypeText, Required: true},
			{ID: "fld_owner", Type: domain.FieldTypePerson, Required: true, Stamp: domain.FieldStampCurrentUser},
		},
		Permissions: []domain.Permission{{ID: "perm_create", Action: domain.ActionCreate, ActorField: "fld_owner"}},
	}
	if !createPermitted(m, domain.Actor{ID: "usr_me"}) {
		t.Error("the owner is stamped with the viewer, so the viewer may create: the form is hidden")
	}
	if createPermitted(m, domain.Actor{}) {
		t.Error("an unidentified viewer is offered a create form")
	}
	m.Fields[1].Stamp = ""
	if createPermitted(m, domain.Actor{ID: "usr_me"}) {
		t.Error("with no stamp the owner is whoever the form names, so nothing says it is the viewer: fail closed")
	}
}
