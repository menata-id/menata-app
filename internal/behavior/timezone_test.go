package behavior

import (
	"testing"
	"time"

	"menata.app/internal/domain"
)

// An edge that dates a record writes the day it is where the Machine's timezone says it is.
func TestATransitionsTodayIsTheMachinesDay(t *testing.T) {
	zone, _ := domain.ParseTimezone("+7")
	m := &domain.Machine{ID: "mch_a", Zone: zone, Fields: []domain.Field{
		{ID: "fld_status", Type: domain.FieldTypeStatus}, {ID: "fld_on", Type: domain.FieldTypeDate},
	}, Transitions: []domain.Transition{{Field: "fld_status", From: "a", To: "b", Sets: map[string]string{"fld_on": "today"}}}}
	next := map[string]any{"fld_status": "b"}
	ApplyTransitionSets(m, map[string]any{"fld_status": "a"}, next, time.Date(2027, 1, 1, 23, 0, 0, 0, time.UTC))
	if next["fld_on"] != "2027-01-02" {
		t.Errorf("fld_on = %v, want 2027-01-02", next["fld_on"])
	}
}
