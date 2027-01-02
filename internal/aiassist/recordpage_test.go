package aiassist

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"menata.app/internal/metadata"
)

// A request with a child machine (a checklist), as a model is asked to answer it: the parent's page is designed, the child is
// edited on it and needs none.
func recordPageChange() GeneratedChange {
	change := validLeaveRequestChange()
	change.Application.Machines[0].Fields = append(change.Application.Machines[0].Fields,
		GeneratedField{ID: "fld_requester", Name: "Requester", Type: "person"})
	change.Application.Machines[0].RecordPage = &GeneratedRecordPage{
		Title: "fld_title", Facts: []string{"fld_requester"},
		Lists: []GeneratedRecordList{{Machine: "mch_leave_note", Columns: []string{"fld_text"}}},
	}
	change.Application.Machines = append(change.Application.Machines, GeneratedMachine{
		ID: "mch_leave_note", Name: "Leave Note",
		Fields: []GeneratedField{
			{ID: "fld_request", Name: "Request", Type: "relation", RelatedMachine: "mch_leave_request", Required: true},
			{ID: "fld_text", Name: "Text", Type: "text", Required: true},
		},
		RecordPage: &GeneratedRecordPage{None: true},
	})
	return change
}

func TestCheckProposalAsksForTheRecordPage(t *testing.T) {
	change := recordPageChange()
	if err := CheckProposal(change, ExistingState{}); err != nil {
		t.Fatalf("a proposal that says what every record's page shows is refused: %v", err)
	}
	change.Application.Machines[1].RecordPage = nil
	err := CheckProposal(change, ExistingState{})
	if err == nil || !strings.Contains(err.Error(), "record_page") || !strings.Contains(err.Error(), "mch_leave_note") {
		t.Fatalf("a new machine without record_page passes: %v", err)
	}
	// What a writer or a stored change is checked with does not ask: proposals made before the question existed still write.
	if err := Validate(change, ExistingState{}); err != nil {
		t.Fatalf("Validate asks for record_page: %v", err)
	}
}

func TestValidateRefusesARecordPageThatNamesWhatIsNotThere(t *testing.T) {
	for name, page := range map[string]GeneratedRecordPage{
		"no title":                  {Facts: []string{"fld_requester"}},
		"unknown fact":              {Title: "fld_title", Facts: []string{"fld_nothing"}},
		"list with no way back":     {Title: "fld_title", Lists: []GeneratedRecordList{{Machine: "mch_leave_request", Columns: []string{"fld_title"}}}},
		"unknown column":            {Title: "fld_title", Lists: []GeneratedRecordList{{Machine: "mch_leave_note", Columns: []string{"fld_nothing"}}}},
		"none and a design at once": {None: true, Title: "fld_title"},
	} {
		change := recordPageChange()
		change.Application.Machines[0].RecordPage = &page
		if err := Validate(change, ExistingState{}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// The written metadata is judged by the real loader, which validates every page it holds.
func TestWriteRecordPages(t *testing.T) {
	dir := t.TempDir()
	workspaces := filepath.Join(dir, "workspaces")
	if err := os.MkdirAll(workspaces, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"user.yaml", "activity.yaml"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "metadata", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	manifest := filepath.Join(workspaces, "default.yaml")
	if err := os.WriteFile(manifest, []byte("workspace: default\nmachines:\n  - ../user.yaml\n  - ../activity.yaml\napplications: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Write(manifest, recordPageChange(), nil); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	loaded, err := metadata.LoadWorkspaces(workspaces)
	if err != nil {
		t.Fatalf("the loader refuses what was written: %v", err)
	}
	app, ok := loaded["default"].Workspace.ApplicationByID("app_leave_requests")
	if !ok {
		t.Fatal("the application is not installed")
	}
	pages := 0
	for _, n := range app.AllNavigation {
		if n.RecordOf != "" {
			pages++
			if n.RecordOf != "mch_leave_request" || n.Page == nil {
				t.Errorf("record page %q is of %q with page %v", n.ID, n.RecordOf, n.Page != nil)
			}
		}
	}
	if pages != 1 {
		t.Errorf("record pages = %d, want 1 (the child says none)", pages)
	}
	note, err := os.ReadFile(filepath.Join(workspaces, "default", "leave_note.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(note), "record_page: none") {
		t.Errorf("the child does not say it needs no page:\n%s", note)
	}
	// The model is not shown the record page as a menu entry it could rename or leave out.
	described := DescribeApplication("app_leave_requests", ExistingStateFrom(loaded["default"].Workspace).Applications["app_leave_requests"])
	if len(described.Navigation) != 1 {
		t.Errorf("the menu read back has %d entries, want 1: %+v", len(described.Navigation), described.Navigation)
	}
}

// An update keeps the record pages the menu holds and gives a Machine it adds its own.
func TestUpdateKeepsRecordPagesAndAddsThem(t *testing.T) {
	dir := t.TempDir()
	workspaces := filepath.Join(dir, "workspaces")
	if err := os.MkdirAll(workspaces, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"user.yaml", "activity.yaml"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "metadata", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	manifest := filepath.Join(workspaces, "default.yaml")
	if err := os.WriteFile(manifest, []byte("workspace: default\nmachines:\n  - ../user.yaml\n  - ../activity.yaml\napplications: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Write(manifest, recordPageChange(), nil); err != nil {
		t.Fatal(err)
	}
	state := func() (ExistingState, GeneratedApplication) {
		loaded, err := metadata.LoadWorkspaces(workspaces)
		if err != nil {
			t.Fatal(err)
		}
		s := ExistingStateFrom(loaded["default"].Workspace)
		return s, DescribeApplication("app_leave_requests", s.Applications["app_leave_requests"])
	}
	existing, desired := state()
	desired.Machines = append(desired.Machines, GeneratedMachine{
		ID: "mch_leave_type", Name: "Leave Type",
		Fields: []GeneratedField{{ID: "fld_name", Name: "Name", Type: "text", Required: true}},
	})
	change := GeneratedChange{Kind: KindUpdateApplication, TargetAppID: "app_leave_requests", Application: &desired}
	if err := CheckProposal(change, existing); err == nil || !strings.Contains(err.Error(), "mch_leave_type") {
		t.Fatalf("an added machine without record_page passes: %v", err)
	}
	desired.Machines[len(desired.Machines)-1].RecordPage = &GeneratedRecordPage{Title: "fld_name"}
	// The menu is reordered by a new entry, which rewrites the navigation list.
	desired.Navigation = append(desired.Navigation, GeneratedMenuItem{Label: "Types", MachineID: "mch_leave_type"})
	if err := CheckProposal(change, existing); err != nil {
		t.Fatal(err)
	}
	if _, err := Write(manifest, change, FileMachineResolver{WorkspaceManifestPath: manifest}); err != nil {
		t.Fatal(err)
	}
	loaded, err := metadata.LoadWorkspaces(workspaces)
	if err != nil {
		t.Fatal(err)
	}
	app, _ := loaded["default"].Workspace.ApplicationByID("app_leave_requests")
	of := map[string]int{}
	for _, n := range app.AllNavigation {
		if n.RecordOf != "" {
			of[n.RecordOf]++
		}
	}
	if of["mch_leave_request"] != 1 || of["mch_leave_type"] != 1 {
		t.Errorf("record pages after the update = %v, want one for each of the two machines that have a page", of)
	}
}
