package conformance

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// machinesWithoutADesignedPage is what each installed Application still owes: how many of its Machines have no page declared
// for one record (`record_of:`) and do not say they need none (`record_page: none`). A person who follows a link to such a
// record is shown every Field of it, which nobody designed. Shrink-only: an Application not listed owes nothing.
var machinesWithoutADesignedPage = map[string]int{
	"app_accounting":           3,
	"app_design_request":       1,
	"app_document_approval":    6,
	"app_document_review":      1,
	"app_document_tracking":    1,
	"app_helpdesk":             1,
	"app_lending":              2,
	"app_maintenance":          1,
	"app_pengelolaan_sampah":   2,
	"app_petty_cash":           2,
	"app_production_contracts": 2,
	"app_project_management":   9,
	"app_warehouse":            1,
}

func TestEveryMachineHasADesignedRecordPageOrSaysItNeedsNone(t *testing.T) {
	workspaces, err := loadInstalledWorkspaces()
	if err != nil {
		t.Fatal(err)
	}
	owed, seen := map[string][]string{}, map[string]bool{}
	for slug, ws := range workspaces {
		// Only the tracked Workspaces: a developer's own are their data.
		if slug != "default" && !strings.HasPrefix(slug, "sample-") {
			continue
		}
		for _, app := range ws.Workspace.Applications {
			seen[app.ID] = true
			for _, m := range ws.Machines {
				if slices.Contains(app.Machines, m.ID) && m.RecordPage == "" && !m.NoRecordPage && !slices.Contains(owed[app.ID], m.ID) {
					owed[app.ID] = append(owed[app.ID], m.ID)
				}
			}
		}
	}
	for app := range seen {
		got, want := len(owed[app]), machinesWithoutADesignedPage[app]
		slices.Sort(owed[app])
		switch {
		case got > want:
			t.Errorf("%s: %d Machine(s) have no designed record page, recorded %d: %v. Declare a page with `record_of:`, or `record_page: none` for rows that are only edited inside another record's page", app, got, want, owed[app])
		case got < want:
			t.Errorf("%s: %d Machine(s) without a designed record page, down from %d -- lower the entry", app, got, want)
		}
	}
	for app := range machinesWithoutADesignedPage {
		if !seen[app] {
			t.Errorf("%s is listed but no tracked Workspace installs it", app)
		}
	}
	// A library Application nobody installs would not be looked at above.
	files, err := filepath.Glob(filepath.Join(repoRoot(), "metadata", "applications", "*.yaml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("library applications: %v %v", files, err)
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			ID string `yaml:"id"`
		}
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		if !seen[doc.ID] {
			t.Errorf("%s (%s) is installed in no tracked Workspace, so its record pages are not checked", doc.ID, filepath.Base(f))
		}
	}
}
