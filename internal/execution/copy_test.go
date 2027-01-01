package execution

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"menata.app/internal/data"
	"menata.app/internal/domain"
)

// A template too large to copy inside one request copies nothing and is remembered as a failed run that says so, not as a
// checklist silently cut short.
func TestCopyRecordsRefusesATemplateOverItsLimit(t *testing.T) {
	pool := testPool(t)
	store := data.NewStore(pool)
	ctx := context.Background()
	ws, err := store.CreateWorkspace(ctx, "Copy Limit", "copy-limit-workspace")
	if err != nil {
		t.Fatal(err)
	}
	cleanupTest(t, pool, ws.ID, "unused_copy_limit@example.com")
	wsCtx := data.WithWorkspaceScope(ctx, ws.ID)

	text := domain.Field{ID: "fld_text", Type: domain.FieldTypeText}
	guide := domain.Field{ID: "fld_guide", Type: domain.FieldTypeText}
	into := &domain.Machine{ID: "mch_limit_step", Fields: []domain.Field{text, {ID: "fld_work", Type: domain.FieldTypeText}}}
	work := &domain.Machine{ID: "mch_limit_work", Fields: []domain.Field{guide}, Events: []domain.Event{{ID: "evt_copy", OnCreate: true,
		Then: domain.Service{Name: domain.ServiceCopyRecords, Copy: &domain.CopyRecords{From: "mch_limit_template", Where: "fld_guide", Equals: "fld_guide",
			Into: into.ID, Via: "fld_work", Fields: map[string]string{"fld_text": "fld_text"}}}}}}
	machines := map[string]*domain.Machine{into.ID: into, work.ID: work}
	template := func(name string, rows int) {
		for i := range rows {
			if _, err := store.CreateRecord(wsCtx, "mch_limit_template", map[string]any{"fld_guide": name, "fld_text": fmt.Sprint(i)}); err != nil {
				t.Fatal(err)
			}
		}
	}
	template("fits", copyRowsLimit)
	template("too-many", copyRowsLimit+1)

	for _, c := range []struct {
		guide, outcome string
		copied         int
	}{{"fits", data.EventRanOutcome, copyRowsLimit}, {"too-many", data.EventFailedOutcome, 0}} {
		rec := &data.Record{ID: "rec_" + c.guide, Values: map[string]any{"fld_guide": c.guide}}
		RunCreateEvents(wsCtx, Services{Store: store}, machines, work, rec, "u")
		got, err := store.ListRecordsBy(wsCtx, into.ID, "fld_work", rec.ID)
		if err != nil || len(got) != c.copied {
			t.Errorf("%s: %d rows copied, want %d (%v)", c.guide, len(got), c.copied, err)
		}
		runs, err := store.RecentEventRuns(wsCtx, work.ID, "evt_copy", 1)
		if err != nil || len(runs) != 1 || runs[0].Outcome != c.outcome {
			t.Fatalf("%s: run %+v %v, want %s", c.guide, runs, err, c.outcome)
		}
		if c.copied == 0 && !strings.Contains(runs[0].Detail, "more than") {
			t.Errorf("%s: the run does not say why: %q", c.guide, runs[0].Detail)
		}
	}
}
