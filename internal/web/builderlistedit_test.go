package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"menata.app/internal/builder"
	"menata.app/internal/installer"
)

// A list that carries its own condition ("only the ones not Closed") is not one the assistant's pattern can rewrite, so its View tab is the text-edit form (T1b, the
// inspector door): a condition, how many rows it reads, how it is ordered. The form carries the version of the installation it was drawn from, so a save made after
// anyone else wrote is refused as stale and nothing is written. A refusal says why in words. A save writes the Workspace's own file in place and the screen the runtime
// draws still loads. (audits/2026-12-05-t1b-desain-operasi-sunting-daftar.md, §4 step 4.)
func TestBuilderViewTabEditsAListThatCarriesItsOwnCondition(t *testing.T) {
	s, app, dir := newOwnListSetup(t, "bviewtext", "            - { header: Title, field: fld_title, href: record }\n")
	node := app + "/navigation/nav_listing"
	machineFile := filepath.Join(dir, "document.yaml")
	s.deps.Cfg.BackupDir = t.TempDir()
	s.handler = Routes(s.deps)
	snapshots := func() int {
		list, err := installer.ListSnapshots(s.manifestPath, s.deps.Cfg.BackupDir)
		if err != nil {
			t.Fatal(err)
		}
		return len(list)
	}

	version, err := builder.Version(s.manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	body := s.getAs(t, "/builder/"+app+"?tab=view&node="+url.QueryEscape(node)).Body.String()
	for _, want := range []string{"/runtime-actions/edit_list_text?record=", `name="only_field"`, `name="only_op"`, `name="only_value"`, `name="limit"`, `name="sort"`, `name="direction"`, `name="version"`, version, "Save list"} {
		if !strings.Contains(body, want) {
			t.Errorf("the View tab of a list with its own condition is missing %q", want)
		}
	}
	if strings.Contains(body, "/runtime-actions/edit_list?") {
		t.Error("a list the assistant's pattern cannot rewrite is offered that pattern's form")
	}
	save := func(form url.Values) *httptest.ResponseRecorder {
		return s.postBuilder(t, "/runtime-actions/edit_list_text?record="+url.QueryEscape(node), form)
	}

	before, _ := os.ReadFile(machineFile)
	for name, c := range map[string]struct {
		form url.Values
		code int
		say  string
	}{
		"a stale version":           {url.Values{"version": {"stale"}, "only_field": {"fld_stage"}, "only_op": {"equals"}, "only_value": {"Open"}}, http.StatusConflict, "changed"},
		"a condition on no Field":   {url.Values{"version": {version}, "only_field": {"fld_nowhere"}, "only_op": {"equals"}, "only_value": {"x"}}, http.StatusUnprocessableEntity, "write the field's id instead"},
		"a limit of nothing":        {url.Values{"version": {version}, "limit": {"0"}}, http.StatusBadRequest, "at least one"},
		"nothing asked":             {url.Values{"version": {version}}, http.StatusBadRequest, "nothing"},
		"no version":                {url.Values{"limit": {"3"}}, http.StatusBadRequest, "version"},
		"a condition with no value": {url.Values{"version": {version}, "only_field": {"fld_stage"}, "only_op": {"equals"}}, http.StatusBadRequest, "value"},
	} {
		rec := save(c.form)
		if rec.Code != c.code || !strings.Contains(rec.Body.String(), c.say) {
			t.Errorf("%s: %d %q, want %d naming %q", name, rec.Code, rec.Body.String(), c.code, c.say)
		}
	}
	if after, _ := os.ReadFile(machineFile); string(after) != string(before) {
		t.Error("a refused save wrote the file")
	}
	if n := snapshots(); n != 0 {
		t.Errorf("a refused save left %d snapshots", n)
	}

	rec := save(url.Values{"version": {version}, "only_field": {"Title"}, "only_op": {"contains"}, "only_value": {"Plan"}, "limit": {"20"}, "sort": {"fld_title"}, "direction": {"asc"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("saving the list: %d %s", rec.Code, rec.Body.String())
	}
	written, _ := os.ReadFile(machineFile)
	for _, want := range []string{"op: contains", "value: Plan", "limit: 20", "field: fld_title"} {
		if !strings.Contains(string(written), want) {
			t.Errorf("the Dataset lacks %q after the save:\n%s", want, written)
		}
	}
	if strings.Contains(string(written), "value: Closed") {
		t.Errorf("the old condition stayed beside the new:\n%s", written)
	}
	if n := snapshots(); n != 1 {
		t.Errorf("a save left %d snapshots, want the one taken before it wrote", n)
	}
	again, err := builder.Version(s.manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if rec := save(url.Values{"version": {again}, "limit": {"20"}}); rec.Code != http.StatusSeeOther || snapshots() != 1 {
		t.Errorf("a save that asks for what the list already reads: %d, %d snapshots; it should change nothing and take none", rec.Code, snapshots())
	}
	if page := s.getAs(t, "/pages/nav_listing"); page.Code != http.StatusOK {
		t.Errorf("the list the runtime draws after the save: %d", page.Code)
	}
	other := s.postBuilder(t, "/runtime-actions/edit_list_text?record="+url.QueryEscape(app+"/navigation/nav_document_tracking"), url.Values{"version": {again}, "limit": {"5"}})
	if other.Code != http.StatusNotFound || !strings.Contains(other.Body.String(), "draws no list") {
		t.Errorf("a screen that draws no list: %d %q, want 404 saying so", other.Code, other.Body.String())
	}
	if rec := save(url.Values{"version": {version}, "limit": {"5"}}); rec.Code != http.StatusConflict {
		t.Errorf("a save on the version from before the last write: %d, want %d", rec.Code, http.StatusConflict)
	}
}

// newOwnListSetup installs a Workspace whose screen "nav_listing" draws a Table with the given column lines over a Dataset that carries its own condition, so the
// assistant's pattern cannot read it. The Machine has the Fields Title, Note and Stage.
func newOwnListSetup(t *testing.T, name, columnLines string) (s *installTestSetup, app, dir string) {
	t.Helper()
	s = newInstallTestSetup(t, name)
	app = "app_document_tracking"
	dir = filepath.Join(filepath.Dir(s.manifestPath), s.slug)
	doc, _ := os.ReadFile(filepath.Join(dir, "document.yaml"))
	writeTestFile(t, filepath.Join(dir, "document.yaml"), string(doc)+
		"  - id: fld_note\n    name: Note\n    type: text\n"+
		"  - id: fld_stage\n    name: Stage\n    type: status\n    options: [Open, Closed]\n"+
		"card_fields:\n  - { field: fld_title, role: title }\ndatasets:\n  - id: ds_listing_list\n    select: records\n"+
		"    where:\n      all:\n        - { field: fld_stage, op: not_equals, value: Closed }\n"+
		"    sort: [{ field: created_at, direction: desc }]\n    limit: 50\n")
	appFile := filepath.Join(dir, "applications", "tracking.yaml")
	live, _ := os.ReadFile(appFile)
	writeTestFile(t, appFile, string(live)+"  - id: nav_listing\n    label: Listing\n    route: /pages/nav_listing\n    icon: board\n    page:\n      layout: stack\n      gap: default\n      children:\n        - component: Table\n          label: Listing\n          empty: Nothing yet.\n          framed: true\n          columns:\n"+columnLines+"          binding: { dataset: ds_listing_list, rows: records }\n")
	s.reloadWorkspace(t)
	return s, app, dir
}

// The columns of a list that carries its own condition are edited as the text of the page's Table: one header a line, in the order drawn. Taking a line away takes the
// column away, moving a line moves the column with all it carries, and a header that is no column of the list is refused in words with the ones it has. A form that
// does not mention the columns leaves them as they are.
func TestBuilderViewTabKeepsAndOrdersTheColumnsOfAListThatCarriesItsOwnCondition(t *testing.T) {
	s, app, dir := newOwnListSetup(t, "bviewcols",
		"            - { header: Title, field: fld_title, href: record }\n            - { header: Stage, field: fld_stage, align: end }\n            - { header: Note, field: fld_note }\n")
	node := app + "/navigation/nav_listing"
	appFile := filepath.Join(dir, "applications", "tracking.yaml")
	version, err := builder.Version(s.manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	body := s.getAs(t, "/builder/"+app+"?tab=view&node="+url.QueryEscape(node)).Body.String()
	if !strings.Contains(body, `name="columns"`) || !regexp.MustCompile(`>\s*Title\nStage\nNote\s*</textarea>`).MatchString(body) {
		t.Errorf("the form does not offer the columns as they are drawn, one header a line:\n%s", body)
	}
	save := func(form url.Values) *httptest.ResponseRecorder {
		return s.postBuilder(t, "/runtime-actions/edit_list_text?record="+url.QueryEscape(node), form)
	}
	before, _ := os.ReadFile(appFile)
	for name, c := range map[string]struct {
		form url.Values
		code int
		say  string
	}{
		"a header that is no column": {url.Values{"version": {version}, "columns": {"Title\nNowhere"}}, http.StatusUnprocessableEntity, "Title, Stage, Note"},
		"no column at all":           {url.Values{"version": {version}, "columns": {"  \n"}}, http.StatusBadRequest, "at least one column"},
		"a column named twice":       {url.Values{"version": {version}, "columns": {"Title\nTitle"}}, http.StatusBadRequest, "twice"},
		"the form as it was drawn":   {url.Values{"version": {version}, "columns": {"Title\nStage\nNote"}}, http.StatusBadRequest, "nothing to change"},
	} {
		if rec := save(c.form); rec.Code != c.code || !strings.Contains(rec.Body.String(), c.say) {
			t.Errorf("%s: %d %q, want %d naming %q", name, rec.Code, rec.Body.String(), c.code, c.say)
		}
	}
	if after, _ := os.ReadFile(appFile); string(after) != string(before) {
		t.Error("a refused save wrote the file")
	}
	if rec := save(url.Values{"version": {version}, "columns": {"Note\nTitle"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("saving the columns: %d %s", rec.Code, rec.Body.String())
	}
	written, _ := os.ReadFile(appFile)
	note, title := strings.Index(string(written), "header: Note"), strings.Index(string(written), "header: Title")
	if note < 0 || title < 0 || note > title || strings.Contains(string(written), "header: Stage") || strings.Contains(string(written), "align: end") {
		t.Errorf("the columns are not Note then Title with Stage gone:\n%s", written)
	}
	if page := s.getAs(t, "/pages/nav_listing"); page.Code != http.StatusOK {
		t.Errorf("the list the runtime draws after the save: %d", page.Code)
	}
	again, _ := builder.Version(s.manifestPath)
	untouched, _ := os.ReadFile(appFile)
	if rec := save(url.Values{"version": {again}, "limit": {"9"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("a save that does not mention the columns: %d %s", rec.Code, rec.Body.String())
	}
	if after, _ := os.ReadFile(appFile); string(after) != string(untouched) {
		t.Error("a save that did not mention the columns changed them")
	}
}
