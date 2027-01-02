package domain

import "testing"

func TestEditFormInputsStartAsTheRecordAndLeaveOutWhatPatchCannotDo(t *testing.T) {
	m := &Machine{ID: "mch_x", Fields: []Field{
		{ID: "fld_name", Name: "Name", Type: FieldTypeText, Required: true},
		{ID: "fld_points", Name: "Points", Type: FieldTypeNumber},
		{ID: "fld_done", Name: "Done", Type: FieldTypeBoolean},
		{ID: "fld_status", Name: "Status", Type: FieldTypeStatus, Options: []string{"a", "b"}},
		{ID: "fld_color", Name: "Color", Type: FieldTypeStatus, Options: []string{"blue", "rose"}},
		{ID: "fld_file", Name: "File", Type: FieldTypeFile},
		{ID: "fld_by", Name: "By", Type: FieldTypeText, Stamp: "actor"},
	}, Transitions: []Transition{{Field: "fld_status", From: "a", To: "b"}}}
	got := m.EditFormInputs(map[string]any{"fld_name": "alpha", "fld_points": 3.5, "fld_done": true, "fld_status": "a", "fld_color": "rose"}, Actor{WorkspaceRole: WorkspaceRoleAdmin})
	if len(got) != 4 || got[0].FieldID != "fld_name" || got[1].FieldID != "fld_points" || got[2].FieldID != "fld_done" || got[3].FieldID != "fld_color" {
		t.Fatalf("inputs = %+v, want name, points, done and color (a boolean is a switch that always answers, a governed status moves along its edges, a file and a stamp are not typed; a status no Transition names is a plain choice)", got)
	}
	if d := got[2]; d.Kind != InputSwitch || d.Default != "true" {
		t.Errorf("a boolean must be a switch starting at the record's value: %+v", d)
	}
	if c := got[3]; c.Kind != InputSelect || c.Default != "rose" || len(c.Options) != 2 {
		t.Errorf("an ungoverned status must be a select of its options starting at the record's value: %+v", c)
	}
	if got[0].Default != "alpha" || !got[0].Required || got[1].Default != "3.5" {
		t.Errorf("a control must start as the record's value: %+v", got)
	}
	if blank := m.EditFormInputs(nil, Actor{WorkspaceRole: WorkspaceRoleAdmin}); blank[0].Default != "" {
		t.Errorf("no record, no starting value: %+v", blank)
	}
}

func TestCreateFormInputsLeaveAGovernedStatusAtItsDefault(t *testing.T) {
	m := &Machine{ID: "mch_loan", Fields: []Field{
		{ID: "fld_purpose", Name: "Purpose", Type: FieldTypeText, Required: true},
		{ID: "fld_status", Name: "Status", Type: FieldTypeStatus, Options: []string{"applied", "disbursed"}, Default: "applied"},
		{ID: "fld_stage", Name: "Stage", Type: FieldTypeStatus, Options: []string{"x", "y"}},
		{ID: "fld_color", Name: "Color", Type: FieldTypeStatus, Options: []string{"blue", "rose"}, Default: "blue"},
	}, Transitions: []Transition{
		{Field: "fld_status", From: "applied", To: "disbursed"},
		{Field: "fld_stage", From: "x", To: "y"},
	}}
	got, _ := m.CreateFormInputs()
	var ids []string
	for _, in := range got {
		ids = append(ids, in.FieldID)
	}
	if len(ids) != 3 || ids[0] != "fld_purpose" || ids[1] != "fld_stage" || ids[2] != "fld_color" {
		t.Fatalf("inputs = %v, want purpose, stage and color: a governed status with a default starts there and moves only "+
			"along its edges; one with no default still needs a value; an ungoverned status is a plain choice", ids)
	}
}

// A Field an edge writes when it is taken (`sets:`: an approval date) is the runtime's, so the create form does not ask for it;
// and `fields:` picks the controls and their order.
func TestCreateFormInputsLeaveOutWhatATransitionSetsAndSelectInputsPicksAndOrders(t *testing.T) {
	m := &Machine{ID: "mch_plan", Fields: []Field{
		{ID: "fld_amount", Name: "Amount", Type: FieldTypeMoney, Required: true},
		{ID: "fld_date", Name: "Date", Type: FieldTypeDate, Required: true},
		{ID: "fld_approved_on", Name: "Approved on", Type: FieldTypeDate},
		{ID: "fld_status", Name: "Status", Type: FieldTypeStatus, Options: []string{"a", "b"}},
	}, Transitions: []Transition{{Field: "fld_status", From: "a", To: "b", Sets: map[string]string{"fld_approved_on": "today"}}}}
	got, _ := m.CreateFormInputs()
	for _, in := range got {
		if in.FieldID == "fld_approved_on" {
			t.Errorf("the form asks for a Field a transition writes: %+v", got)
		}
	}
	if !m.SetByTransition("fld_approved_on") || m.SetByTransition("fld_date") {
		t.Error("SetByTransition does not say which Field an edge writes")
	}
	picked := SelectInputs(got, []string{"fld_date", "fld_amount"})
	if len(picked) != 2 || picked[0].FieldID != "fld_date" || picked[1].FieldID != "fld_amount" {
		t.Errorf("SelectInputs = %+v, want date then amount", picked)
	}
	if all := SelectInputs(got, nil); len(all) != len(got) {
		t.Errorf("no fields: must leave every control, got %d of %d", len(all), len(got))
	}
}

// A required Field with no other source is asked even when an edge also writes it: a new record does not take the edge,
// so leaving it out made a form nobody could submit.
func TestCreateFormInputsAskARequiredFieldATransitionAlsoSets(t *testing.T) {
	m := &Machine{ID: "mch_declaration", Fields: []Field{
		{ID: "fld_date", Name: "Date", Type: FieldTypeDate, Required: true},
		{ID: "fld_status", Name: "Status", Type: FieldTypeStatus, Options: []string{"draft", "sent"}},
	}, Transitions: []Transition{{Field: "fld_status", From: "draft", To: "sent", Sets: map[string]string{"fld_date": "today"}}}}
	got, _ := m.CreateFormInputs()
	if len(SelectInputs(got, []string{"fld_date"})) != 1 {
		t.Errorf("the form does not ask for the required date: %+v", got)
	}
}

// A person, relation or group Field is asked by an update form only when it is named.
func TestEditFormInputsAskAReferenceOnlyWhenNamed(t *testing.T) {
	m := &Machine{ID: "mch_x", Fields: []Field{
		{ID: "fld_name", Name: "Name", Type: FieldTypeText},
		{ID: "fld_worker", Name: "Worker", Type: FieldTypePerson, RelatedMachine: UserMachineID},
		{ID: "fld_team", Name: "Team", Type: FieldTypeGroup},
	}}
	admin, values := Actor{WorkspaceRole: WorkspaceRoleAdmin}, map[string]any{"fld_worker": "rec_1", "fld_team": "grp_1"}
	if got := m.EditFormInputs(values, admin); len(got) != 1 {
		t.Fatalf("unnamed references were asked: %+v", got)
	}
	got := m.EditFormInputs(values, admin, "fld_worker", "fld_team")
	if len(got) != 3 {
		t.Fatalf("inputs = %+v, want name, worker and team", got)
	}
	if w := got[1]; w.Kind != InputSelect || w.Reference != UserMachineID || w.Default != "rec_1" {
		t.Errorf("worker = %+v", w)
	}
	if g := got[2]; g.Kind != InputSelect || g.Reference != GroupReference || g.Default != "grp_1" {
		t.Errorf("team = %+v", g)
	}
}
