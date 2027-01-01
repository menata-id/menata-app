package web

import (
	"slices"
	"testing"

	"menata.app/internal/metadata"
)

// The house case is the tracked copy of a real application: every Machine of it is either given a designed page or says
// that it needs none.
func TestHouseCaseOwesNoRecordPage(t *testing.T) {
	_, manifest, _ := stageCase(t, "testdata/cases/house_project")
	app, err := metadata.LoadApplication(manifest)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range app.Machines {
		claimed := slices.ContainsFunc(app.Workspace.Applications[0].Machines, func(id string) bool { return id == m.ID })
		if claimed && m.RecordPage == "" && !m.NoRecordPage {
			t.Errorf("%s has neither a record page nor record_page: none", m.ID)
		}
	}
}
