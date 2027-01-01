package composition

import (
	"testing"

	"menata.app/internal/domain"
)

// A value that is not among the options stays one, so saving a form does not clear what the viewer cannot see.
func TestOfferChoicesKeepsTheCurrentValue(t *testing.T) {
	inputs := []domain.FormInput{{FieldID: "fld_a", Reference: "mch_x", Default: "rec_gone"}, {FieldID: "fld_b", Reference: "mch_x", Default: "rec_1"}}
	shared := []domain.FormChoice{{Value: "rec_1", Label: "One"}}
	offerChoices(inputs, map[string][]domain.FormChoice{"fld_a": shared, "fld_b": shared})
	if got := inputs[0].Choices; len(got) != 2 || got[1].Value != "rec_gone" {
		t.Errorf("the current value was dropped: %+v", got)
	}
	if got := inputs[1].Choices; len(got) != 1 {
		t.Errorf("one record's current value leaked into another's options: %+v", got)
	}
}
