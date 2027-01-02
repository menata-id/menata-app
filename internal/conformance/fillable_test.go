package conformance

import (
	"slices"
	"testing"

	"menata.app/internal/domain"
)

// Every required Field has a way to get its value on a new record: the create form asks for it, or the runtime writes it
// (computed, stamped, numbered, or a governed status starting at its default). A Machine that breaks this loads, looks
// right, and refuses every save.
func TestEveryRequiredFieldCanBeFilledOnCreate(t *testing.T) {
	wss, err := loadInstalledWorkspaces()
	if err != nil {
		t.Fatalf("load workspaces: %v", err)
	}
	required := 0
	for _, slug := range sortedKeys(wss) {
		for _, m := range wss[slug].Workspace.Machines {
			var files []string
			for _, f := range m.Fields {
				if f.Type == domain.FieldTypeFile {
					files = append(files, f.ID)
				}
			}
			inputs, _ := m.CreateFormInputs(files...)
			for _, f := range m.Fields {
				if !f.Required || f.Compute != nil || f.Stamp != "" || f.Numbering != nil ||
					(f.Type == domain.FieldTypeStatus && f.Default != nil && m.GovernsTransitions(f.ID)) {
					continue
				}
				required++
				if !slices.ContainsFunc(inputs, func(in domain.FormInput) bool { return in.FieldID == f.ID }) {
					t.Errorf("%s: %s requires %s, which no create form asks and the runtime does not write", slug, m.ID, f.ID)
				}
			}
		}
	}
	if required == 0 {
		t.Fatal("no installed Machine has a required Field -- this gate is measuring nothing")
	}
}
