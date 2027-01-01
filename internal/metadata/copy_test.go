package metadata

import (
	"strings"
	"testing"

	"menata.app/internal/domain"
)

// A copy_records rule that could not write its rows is refused when it loads.
func TestCopyTargetsAreHeldToTheirMachines(t *testing.T) {
	rel := func(id, to string) domain.Field {
		return domain.Field{ID: id, Type: domain.FieldTypeRelation, RelatedMachine: to}
	}
	text := func(id string, required bool) domain.Field {
		return domain.Field{ID: id, Type: domain.FieldTypeText, Required: required}
	}
	run := func(c domain.CopyRecords, into ...domain.Field) error {
		return validateCopyTargets([]*domain.Machine{
			{ID: "mch_work", Fields: []domain.Field{rel("fld_guide", "mch_guide")}, Events: []domain.Event{{ID: "evt", OnCreate: true,
				Then: domain.Service{Name: domain.ServiceCopyRecords, Copy: &c}}}},
			{ID: "mch_row", Fields: []domain.Field{rel("fld_guide", "mch_guide"), text("fld_text", true)}},
			{ID: "mch_step", Fields: into},
		})
	}
	good := domain.CopyRecords{From: "mch_row", Where: "fld_guide", Equals: "fld_guide", Into: "mch_step", Via: "fld_work",
		Fields: map[string]string{"fld_text": "fld_text"}}
	fields := []domain.Field{rel("fld_work", "mch_work"), text("fld_text", true)}
	if err := run(good, fields...); err != nil {
		t.Fatalf("a good rule was refused: %v", err)
	}
	for name, c := range map[string]struct {
		change func(*domain.CopyRecords)
		into   []domain.Field
		want   string
	}{
		"unknown machine":  {func(c *domain.CopyRecords) { c.From = "mch_nope" }, fields, "must both be machines"},
		"wrong match":      {func(c *domain.CopyRecords) { c.Where = "fld_text" }, fields, "as equals is"},
		"via not back":     {func(c *domain.CopyRecords) { c.Via = "fld_text" }, fields, "to this machine"},
		"unknown field":    {func(c *domain.CopyRecords) { c.Fields = map[string]string{"fld_text": "fld_x"} }, fields, "not a field"},
		"required unfiled": {func(*domain.CopyRecords) {}, append(fields, text("fld_more", true)), "does not fill"},
	} {
		r := good
		c.change(&r)
		if err := run(r, c.into...); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", name, err, c.want)
		}
	}
}
