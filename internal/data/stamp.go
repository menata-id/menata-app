package data

import (
	"time"

	"menata.app/internal/domain"
)

// ApplyStamps sets every stamped Field (domain.Field.Stamp) on a record about to be created, overwriting
// whatever was submitted for it: a client does not get to name who a record is by, or on which day it was made.
// With no acting user a `current_user` Field is left empty rather than invented.
//
// Create only. An edit never re-stamps -- the author of a comment does not become whoever last touched it --
// so the edit routes carry the stored value forward instead (internal/web.carryForwardFixedFields).
func ApplyStamps(m *domain.Machine, values map[string]any, actorID string) {
	for _, f := range m.Fields {
		switch f.Stamp {
		case domain.FieldStampToday:
			values[f.ID] = m.LocalTime(time.Now()).Format("2006-01-02")
		case domain.FieldStampCurrentUser:
			if actorID == "" {
				delete(values, f.ID)
				continue
			}
			values[f.ID] = actorID
		}
	}
}
