package execution

import (
	"context"
	"fmt"
	"time"

	"menata.app/internal/data"
	"menata.app/internal/domain"
)

// copyRowsLimit is the most rows one rule copies. They are written one by one inside the request that created the record, so a
// larger template would hold that request; it is refused whole, since a list cut short looks like the complete one.
const copyRowsLimit = 200

// copyRecords writes a new record's starting rows from its template (domain.CopyRecords): all of them or none, then the new
// record's totals once. Best-effort like every Service: the record itself is already written, so a failure is logged.
func copyRecords(ctx context.Context, in serviceInput, c domain.CopyRecords) {
	key := displayString(in.record.Values[c.Equals])
	into := in.machines[c.Into]
	if key == "" || into == nil {
		return
	}
	copied := 0
	err := in.svc.Store.InTx(ctx, func(ctx context.Context) error {
		rows, err := in.svc.Store.ListRecordsBy(ctx, c.From, c.Where, key)
		if err != nil {
			return err
		}
		if len(rows) > copyRowsLimit {
			return fmt.Errorf("the template has %d rows, more than the %d a rule copies", len(rows), copyRowsLimit)
		}
		var last map[string]any
		for _, row := range rows {
			values := map[string]any{c.Via: in.record.ID}
			for to, from := range c.Fields {
				if v, ok := row.Values[from]; ok && v != nil && v != "" {
					values[to] = v
				}
			}
			data.ApplyDefaults(into, values, in.actorID)
			if err := AssignNumbers(ctx, in.svc.Store, into, values, time.Now()); err != nil {
				return err
			}
			ApplyComputed(ctx, in.svc.Store, into, "", values)
			if _, err := in.svc.Store.CreateRecord(ctx, into.ID, values); err != nil {
				return err
			}
			last, copied = values, copied+1
		}
		if last == nil {
			return nil
		}
		return RecomputeParents(ctx, in.svc.Store, in.machines, into, last)
	})
	if err != nil {
		fail(ctx, "copy_records for %s %s: %v", in.machine.ID, in.record.ID, err)
		return
	}
	if copied > 0 {
		did(ctx, "copied the template's rows")
	}
}
