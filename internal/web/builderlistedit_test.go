package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"menata.app/internal/builder"
	"menata.app/internal/data"
	"menata.app/internal/installer"
)

// A list that carries its own condition ("only the ones not Closed") is not one the assistant's pattern can rewrite, so its View tab is the text-edit form (T1b, the
// inspector door): a condition, how many rows it reads, how it is ordered, which columns it draws. A refusal says why in words and stages nothing; a wish the list already
// satisfies stages nothing either; a screen that draws no list says so. What a staged edit becomes on Publish is TestBuilderViewTabStagesAListEditAndPublishWritesIt's.
func TestBuilderViewTabEditsAListThatCarriesItsOwnCondition(t *testing.T) {
	s, app, dir := newOwnListSetup(t, "bviewtext", "            - { header: Title, field: fld_title, href: record }\n")
	node := app + "/navigation/nav_listing"
	machineFile := filepath.Join(dir, "document.yaml")
	read := func() string { b, _ := os.ReadFile(machineFile); return string(b) }
	bar := func() string { return s.getAs(t, "/builder/"+app).Body.String() }

	body := s.getAs(t, "/builder/"+app+"?tab=settings&node="+url.QueryEscape(node)).Body.String()
	for _, want := range []string{"/runtime-actions/edit_list_text?record=", `name="only_field"`, `name="only_op"`, `name="only_value"`, `name="limit"`, `name="sort"`, `name="direction"`, `name="columns"`, "Save list", "/runtime-actions/edit_menu_item?record="} {
		if !strings.Contains(body, want) {
			t.Errorf("the View tab of a list with its own condition is missing %q", want)
		}
	}
	if strings.Contains(body, "/runtime-actions/edit_list?") || strings.Contains(body, `name="version"`) {
		t.Error("the form offers the assistant's pattern, or still asks which version it was drawn from (a draft knows)")
	}
	save := func(form url.Values) *httptest.ResponseRecorder {
		return s.postTo(t, "/runtime-actions/edit_list_text?record="+url.QueryEscape(node), form)
	}

	before := read()
	for name, c := range map[string]struct {
		form url.Values
		code int
		say  string
	}{
		"a condition on no Field":   {url.Values{"only_field": {"fld_nowhere"}, "only_op": {"equals"}, "only_value": {"x"}}, http.StatusUnprocessableEntity, "write the field's id instead"},
		"a limit of nothing":        {url.Values{"limit": {"0"}}, http.StatusBadRequest, "at least one"},
		"a limit that is no number": {url.Values{"limit": {"many"}}, http.StatusBadRequest, "at least one"},
		"nothing asked":             {url.Values{}, http.StatusBadRequest, "nothing"},
		"a condition with no value": {url.Values{"only_field": {"fld_stage"}, "only_op": {"equals"}}, http.StatusBadRequest, "value"},
	} {
		rec := save(c.form)
		if rec.Code != c.code || !strings.Contains(rec.Body.String(), c.say) {
			t.Errorf("%s: %d %q, want %d naming %q", name, rec.Code, rec.Body.String(), c.code, c.say)
		}
	}
	other := s.postTo(t, "/runtime-actions/edit_list_text?record="+url.QueryEscape(app+"/navigation/nav_document_tracking"), url.Values{"limit": {"5"}})
	if other.Code != http.StatusNotFound || !strings.Contains(other.Body.String(), "draws no list") {
		t.Errorf("a screen that draws no list: %d %q, want 404 saying so", other.Code, other.Body.String())
	}
	if rec := save(url.Values{"limit": {"50"}}); rec.Code != http.StatusSeeOther || strings.Contains(bar(), "not published") {
		t.Errorf("a wish the list already satisfies (it reads 50 rows): %d, and it must stage nothing", rec.Code)
	}
	if read() != before || strings.Contains(bar(), "not published") {
		t.Error("a refused or empty wish wrote the file or was staged")
	}
	if rec := save(url.Values{"limit": {"20"}}); rec.Code != http.StatusSeeOther || !strings.Contains(bar(), "Draft · 1 change not published") || read() != before {
		t.Errorf("a wish that changes the list: %d; it is staged and writes nothing until Publish", rec.Code)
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
		"  - id: fld_due\n    name: Due\n    type: date\n"+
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
	body := s.getAs(t, "/builder/"+app+"?tab=settings&node="+url.QueryEscape(node)).Body.String()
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

// The View tab's list form stages its edit in the admin's draft like every other builder form, and Publish writes it (the mockup's "Diterapkan ke draf. Pengguna lain
// belum melihatnya sampai diterbitkan"): saving writes nothing, the draft bar says in words what the list would become, Discard drops it, a refused wish is not staged, and
// Publish writes the Workspace's own file in place, once, behind a snapshot. A draft goes stale when the files it would edit changed under it, even when the Application's
// model is the same (a hand edit of the list's Dataset does not change the model), and a draft that holds a model change and a list edit writes both.
func TestBuilderViewTabStagesAListEditAndPublishWritesIt(t *testing.T) {
	s, app, dir := newOwnListSetup(t, "blistdraft",
		"            - { header: Title, field: fld_title, href: record }\n            - { header: Stage, field: fld_stage }\n            - { header: Note, field: fld_note }\n")
	node := app + "/navigation/nav_listing"
	machineFile, appFile := filepath.Join(dir, "document.yaml"), filepath.Join(dir, "applications", "tracking.yaml")
	read := func(p string) string { b, _ := os.ReadFile(p); return string(b) }
	bothBefore := read(machineFile) + "\x00" + read(appFile)
	s.deps.Cfg.BackupDir = t.TempDir()
	s.handler = Routes(s.deps)
	snapshots := func() int {
		list, err := installer.ListSnapshots(s.manifestPath, s.deps.Cfg.BackupDir)
		if err != nil {
			t.Fatal(err)
		}
		return len(list)
	}
	bar := func() string { return s.getAs(t, "/builder/"+app).Body.String() }
	stage := func(form url.Values) *httptest.ResponseRecorder {
		return s.postTo(t, "/runtime-actions/edit_list_text?record="+url.QueryEscape(node), form)
	}
	publish := func() int { return s.postTo(t, "/runtime-actions/publish_draft?record="+app, url.Values{}).Code }
	discard := func() { s.postTo(t, "/runtime-actions/discard_draft?record="+app, url.Values{}) }
	wish := url.Values{"only_field": {"Title"}, "only_op": {"contains"}, "only_value": {"Plan"}, "limit": {"20"}, "columns": {"Note\nTitle"}}

	if rec := stage(wish); rec.Code != http.StatusSeeOther {
		t.Fatalf("staging the list edit: %d %s", rec.Code, rec.Body.String())
	}
	if now := read(machineFile) + "\x00" + read(appFile); now != bothBefore {
		t.Fatal("staging wrote a file")
	}
	b := bar()
	for _, want := range []string{"Draft · 1 change not published", "Listing", "Plan", "20"} {
		if !strings.Contains(b, want) {
			t.Errorf("the draft bar does not say what the list would become: missing %q\n%s", want, b)
		}
	}
	if rec := stage(url.Values{"only_field": {"fld_nowhere"}, "only_op": {"equals"}, "only_value": {"x"}}); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "write the field's id instead") {
		t.Errorf("a wish about no Field: %d %q", rec.Code, rec.Body.String())
	}
	if !strings.Contains(bar(), "Draft · 1 change not published") {
		t.Error("a refused wish was staged, or the draft was lost")
	}
	discard()
	if read(machineFile)+"\x00"+read(appFile) != bothBefore || strings.Contains(bar(), "not published") {
		t.Error("Discard wrote a file or left the bar")
	}

	// A hand edit of the Dataset's file does not change the Application's model, and the draft is stale all the same.
	stage(wish)
	writeTestFile(t, machineFile, read(machineFile)+"\n# a hand edit under the draft\n")
	handEdited := read(machineFile)
	if code := publish(); code != http.StatusConflict {
		t.Errorf("publishing over a hand edit of the file it would edit: %d, want 409", code)
	}
	if read(machineFile) != handEdited || snapshots() != 0 {
		t.Error("a stale publish wrote the file or took a snapshot")
	}
	discard()

	stage(wish)
	if code := publish(); code != http.StatusSeeOther {
		t.Fatalf("publishing the list edit: %d", code)
	}
	for _, want := range []string{"op: contains", "value: Plan", "limit: 20"} {
		if !strings.Contains(read(machineFile), want) {
			t.Errorf("the Dataset lacks %q after Publish:\n%s", want, read(machineFile))
		}
	}
	if app := read(appFile); strings.Index(app, "header: Note") > strings.Index(app, "header: Title") || strings.Contains(app, "header: Stage") {
		t.Errorf("the columns are not Note then Title with Stage gone:\n%s", app)
	}
	if strings.Contains(bar(), "not published") || snapshots() != 1 {
		t.Errorf("Publish left the bar (%v) or took %d snapshots, want 1", strings.Contains(bar(), "not published"), snapshots())
	}
	if page := s.getAs(t, "/pages/nav_listing"); page.Code != http.StatusOK {
		t.Errorf("the list the runtime draws after Publish: %d", page.Code)
	}

	// One draft holding a change of the model and an edit of the list writes both.
	s.postTo(t, "/runtime-actions/edit_field?record="+url.QueryEscape(app+"/machines/mch_document/fields/fld_title"), url.Values{"name": {"Headline"}})
	stage(url.Values{"limit": {"5"}})
	if !strings.Contains(bar(), "Draft · 2 changes not published") {
		t.Fatalf("the draft does not hold both changes:\n%s", bar())
	}
	if code := publish(); code != http.StatusSeeOther {
		t.Fatalf("publishing both: %d", code)
	}
	if !strings.Contains(read(machineFile), "Headline") || !strings.Contains(read(machineFile), "limit: 5") || snapshots() != 2 {
		t.Errorf("Publish did not write both (snapshots %d):\n%s", snapshots(), read(machineFile))
	}
}

// The form's box for the link to the whole list: its words, staged like everything else and written on Publish as the three lines after the Table; the box starts as the link's
// own words; saying the same words stages nothing; emptying it takes the link away; and where there is no link, an empty box asks for nothing.
func TestBuilderViewTabGivesAndTakesAwayTheLinkToTheWholeList(t *testing.T) {
	s, app, dir := newOwnListSetup(t, "blistseeall", "            - { header: Title, field: fld_title, href: record }\n")
	node := app + "/navigation/nav_listing"
	appFile := filepath.Join(dir, "applications", "tracking.yaml")
	read := func() string { b, _ := os.ReadFile(appFile); return string(b) }
	original := read()
	bar := func() string { return s.getAs(t, "/builder/"+app).Body.String() }
	view := func() string {
		return s.getAs(t, "/builder/"+app+"?tab=settings&node="+url.QueryEscape(node)).Body.String()
	}
	stage := func(form url.Values) *httptest.ResponseRecorder {
		return s.postTo(t, "/runtime-actions/edit_list_text?record="+url.QueryEscape(node), form)
	}
	publish := func() int { return s.postTo(t, "/runtime-actions/publish_draft?record="+app, url.Values{}).Code }

	if !strings.Contains(view(), `name="see_all"`) {
		t.Fatal("the form has no box for the link to the whole list")
	}
	if rec := stage(url.Values{"see_all": {""}}); rec.Code != http.StatusSeeOther || strings.Contains(bar(), "not published") {
		t.Errorf("an empty box where there is no link must ask for nothing: %d", rec.Code)
	}
	if rec := stage(url.Values{"see_all": {"All listings"}}); rec.Code != http.StatusSeeOther || !strings.Contains(bar(), "a link &#34;All listings&#34; to the whole list") && !strings.Contains(bar(), `a link "All listings" to the whole list`) {
		t.Fatalf("staging the link: %d\n%s", rec.Code, bar())
	}
	if read() != original {
		t.Fatal("staging wrote the file")
	}
	if code := publish(); code != http.StatusSeeOther {
		t.Fatalf("publishing: %d", code)
	}
	if got := read(); !strings.Contains(got, "list_of: ds_listing_list") || !strings.Contains(got, "text: All listings") {
		t.Errorf("the link is not on the page:\n%s", got)
	}
	if page := s.getAs(t, "/pages/nav_listing"); page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "All listings") {
		t.Errorf("the page does not show the link: %d", page.Code)
	}
	if !regexp.MustCompile(`name="see_all"[^>]*value="All listings"|value="All listings"[^>]*name="see_all"`).MatchString(view()) {
		t.Error("the box does not start as the link's own words")
	}
	if rec := stage(url.Values{"see_all": {"All listings"}}); rec.Code != http.StatusSeeOther || strings.Contains(bar(), "not published") {
		t.Errorf("the same words again must stage nothing: %d", rec.Code)
	}
	if rec := stage(url.Values{"see_all": {""}}); rec.Code != http.StatusSeeOther || !strings.Contains(bar(), "no link to the whole list") {
		t.Fatalf("emptying the box: %d\n%s", rec.Code, bar())
	}
	if code := publish(); code != http.StatusSeeOther {
		t.Fatalf("publishing the removal: %d", code)
	}
	if read() != original {
		t.Errorf("taking the link away did not give back the file:\n%s", read())
	}
}

// A condition in the form is read against its Field like the assistant's: a date against today, a status against its own options in whatever case, "is empty" with no value, and
// what a Field cannot take is refused at the form in words that say what it takes. What it stages says the condition in words.
func TestBuilderViewTabReadsAConditionAgainstItsField(t *testing.T) {
	s, app, dir := newOwnListSetup(t, "blistdyn", "            - { header: Title, field: fld_title, href: record }\n")
	node := app + "/navigation/nav_listing"
	machineFile := filepath.Join(dir, "document.yaml")
	read := func() string { b, _ := os.ReadFile(machineFile); return string(b) }
	bar := func() string { return s.getAs(t, "/builder/"+app).Body.String() }
	stage := func(form url.Values) *httptest.ResponseRecorder {
		return s.postTo(t, "/runtime-actions/edit_list_text?record="+url.QueryEscape(node), form)
	}
	publish := func() int { return s.postTo(t, "/runtime-actions/publish_draft?record="+app, url.Values{}).Code }
	for _, want := range []string{`value="is_empty"`, `value="lt"`, `value="gte"`} {
		if !strings.Contains(s.getAs(t, "/builder/"+app+"?tab=settings&node="+url.QueryEscape(node)).Body.String(), want) {
			t.Errorf("the form does not offer the comparison %s", want)
		}
	}
	for name, c := range map[string]struct {
		form url.Values
		say  string
	}{
		"a date in words":           {url.Values{"only_field": {"Due"}, "only_op": {"lt"}, "only_value": {"tomorrow"}}, "today"},
		"an option the Field lacks": {url.Values{"only_field": {"Stage"}, "only_op": {"equals"}, "only_value": {"pending"}}, "Open, Closed"},
		"order on text":             {url.Values{"only_field": {"Title"}, "only_op": {"lt"}, "only_value": {"m"}}, "dates and numbers"},
	} {
		if rec := stage(c.form); rec.Code < 400 || !strings.Contains(rec.Body.String(), c.say) {
			t.Errorf("%s: %d %q, want a refusal that says %q", name, rec.Code, rec.Body.String(), c.say)
		}
	}
	if strings.Contains(bar(), "not published") {
		t.Fatal("a refused condition was staged")
	}
	if rec := stage(url.Values{"only_field": {"Due"}, "only_op": {"lte"}, "only_value": {"today + 3"}}); rec.Code != http.StatusSeeOther || !strings.Contains(bar(), "Due is on or before today + 3 days") {
		t.Fatalf("staging a date condition: %d\n%s", rec.Code, bar())
	}
	if code := publish(); code != http.StatusSeeOther {
		t.Fatalf("publishing: %d", code)
	}
	if got := read(); !strings.Contains(got, "op: lte") || !strings.Contains(got, "$today+3") || strings.Contains(got, "today + 3") {
		t.Errorf("the condition is not written as the loader reads it:\n%s", got)
	}
	if rec := stage(url.Values{"only_field": {"Due"}, "only_op": {"is_empty"}}); rec.Code != http.StatusSeeOther || !strings.Contains(bar(), "Due is empty") {
		t.Fatalf("staging is empty: %d\n%s", rec.Code, bar())
	}
	if rec := publish(); rec != http.StatusSeeOther || !strings.Contains(read(), "op: is_empty") || strings.Contains(read(), "$today+3") {
		t.Errorf("an empty-date condition replaces the one before it: %d\n%s", rec, read())
	}
	if rec := stage(url.Values{"only_field": {"Stage"}, "only_op": {"equals"}, "only_value": {"closed"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("an option in another case: %d", rec.Code)
	}
	if publish() != http.StatusSeeOther || !strings.Contains(read(), "value: Closed") {
		t.Errorf("the option is not written as the Field spells it:\n%s", read())
	}
	if page := s.getAs(t, "/pages/nav_listing"); page.Code != http.StatusOK {
		t.Errorf("the list the runtime draws after the edits: %d", page.Code)
	}
}

// The View tab of a list that carries its own condition also says which buttons each row draws, one name a line: an edge of the Machine by its name, or Delete. The box
// shows the buttons the Table has, a name added puts the button under the Table's children, a line taken away takes its button away, and what the list may not have is refused
// in words that name the buttons it may. Who is shown a button is the Machine's rule for the edge, and the page records no role.
func TestBuilderViewTabPutsButtonsOnEachRowOfAListThatCarriesItsOwnCondition(t *testing.T) {
	s, app, dir := newOwnListSetup(t, "bviewbuttons",
		"            - { header: Title, field: fld_title, href: record }\n            - { header: Stage, field: fld_stage }\n")
	doc, _ := os.ReadFile(filepath.Join(dir, "document.yaml"))
	writeTestFile(t, filepath.Join(dir, "document.yaml"), string(doc)+"transitions:\n  - { id: trn_close, name: Close, field: fld_stage, from: Open, to: Closed, action: edit }\n")
	s.reloadWorkspace(t)
	node := app + "/navigation/nav_listing"
	appFile := filepath.Join(dir, "applications", "tracking.yaml")
	version, err := builder.Version(s.manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	body := s.getAs(t, "/builder/"+app+"?tab=settings&node="+url.QueryEscape(node)).Body.String()
	if !strings.Contains(body, `name="row_actions"`) {
		t.Errorf("the form does not offer the buttons on each row:\n%s", body)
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
		"a button the list may not have": {url.Values{"version": {version}, "row_actions": {"Archive"}}, http.StatusUnprocessableEntity, "Close, Delete"},
		"the box as it was drawn":        {url.Values{"version": {version}, "row_actions": {""}}, http.StatusBadRequest, "nothing to change"},
		"a name twice":                   {url.Values{"version": {version}, "row_actions": {"Close\nclose"}}, http.StatusBadRequest, "twice"},
	} {
		if rec := save(c.form); rec.Code != c.code || !strings.Contains(rec.Body.String(), c.say) {
			t.Errorf("%s: %d %q, want %d naming %q", name, rec.Code, rec.Body.String(), c.code, c.say)
		}
	}
	if after, _ := os.ReadFile(appFile); string(after) != string(before) {
		t.Error("a refused save wrote the file")
	}
	if rec := save(url.Values{"version": {version}, "row_actions": {"close\nDelete"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("saving the buttons: %d %s", rec.Code, rec.Body.String())
	}
	written, _ := os.ReadFile(appFile)
	for _, want := range []string{"binding: { write: transition, transition: trn_close }", "binding: { write: delete }"} {
		if !strings.Contains(string(written), want) {
			t.Errorf("the page lacks %q:\n%s", want, written)
		}
	}
	if !regexp.MustCompile(`confirm: Delete this [a-z ]+\?`).Match(written) {
		t.Errorf("Delete does not ask before it deletes:\n%s", written)
	}
	if strings.Contains(string(written), "roles:") {
		t.Error("the page records a role of its own for a button")
	}
	version2, _ := builder.Version(s.manifestPath)
	body = s.getAs(t, "/builder/"+app+"?tab=settings&node="+url.QueryEscape(node)).Body.String()
	if !regexp.MustCompile(`>\s*Close\nDelete\s*</textarea>`).MatchString(body) {
		t.Errorf("the box does not show the buttons the Table has now:\n%s", body)
	}
	if rec := save(url.Values{"version": {version2}, "row_actions": {"Close"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("taking Delete away: %d %s", rec.Code, rec.Body.String())
	}
	left, _ := os.ReadFile(appFile)
	if strings.Contains(string(left), "write: delete") || !strings.Contains(string(left), "transition: trn_close") {
		t.Errorf("taking a line away did not take only its button away:\n%s", left)
	}
}

// A button staged from the View tab is kept in the draft and written by Publish only: the draft bar says what it would be and for whom (the edge's own rule), Discard leaves
// the files as they were, and Publish writes the button.
func TestAButtonOnEachRowIsStagedAndPublishWritesIt(t *testing.T) {
	s, app, dir := newOwnListSetup(t, "bbtndraft", "            - { header: Title, field: fld_title, href: record }\n")
	doc, _ := os.ReadFile(filepath.Join(dir, "document.yaml"))
	writeTestFile(t, filepath.Join(dir, "document.yaml"), string(doc)+"transitions:\n  - { id: trn_close, name: Close, field: fld_stage, from: Open, to: Closed, action: edit }\n")
	s.reloadWorkspace(t)
	node := app + "/navigation/nav_listing"
	appFile := filepath.Join(dir, "applications", "tracking.yaml")
	before, _ := os.ReadFile(appFile)
	s.deps.Cfg.BackupDir = t.TempDir()
	s.handler = Routes(s.deps)
	if rec := s.postTo(t, "/runtime-actions/edit_list_text?record="+url.QueryEscape(node), url.Values{"row_actions": {"Close"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("staging the button: %d %s", rec.Code, rec.Body.String())
	}
	if now, _ := os.ReadFile(appFile); string(now) != string(before) {
		t.Fatal("staging wrote the page")
	}
	bar := s.getAs(t, "/builder/"+app).Body.String()
	for _, want := range []string{"Draft · 1 change not published", "Close", "where Stage is Open"} {
		if !strings.Contains(bar, want) {
			t.Errorf("the draft bar does not say %q:\n%s", want, bar)
		}
	}
	s.postTo(t, "/runtime-actions/discard_draft?record="+app, url.Values{})
	if now, _ := os.ReadFile(appFile); string(now) != string(before) {
		t.Fatal("Discard wrote the page")
	}
	s.postTo(t, "/runtime-actions/edit_list_text?record="+url.QueryEscape(node), url.Values{"row_actions": {"Close"}})
	if code := s.postTo(t, "/runtime-actions/publish_draft?record="+app, url.Values{}).Code; code != http.StatusSeeOther {
		t.Fatalf("publishing: %d", code)
	}
	if b, _ := os.ReadFile(appFile); !strings.Contains(string(b), "transition: trn_close") {
		t.Errorf("Publish did not write the button:\n%s", b)
	}
}

// A button the builder put on each row is drawn as the Machine's rule says and not as the page's author wished: the same Table, with one record that is Open and one that is
// Closed, offers Close on the Open one to someone the edge is open to, offers it to no one when the edge names a role this viewer does not hold, and never on the Waiting record (the edge leaves Open only),
// whatever the roles. The page itself records no role.
func TestAButtonOnARowIsDrawnOnlyWhereTheEdgeAllowsTheViewer(t *testing.T) {
	s, app, dir := newOwnListSetup(t, "bbtnrender", "            - { header: Title, field: fld_title, href: record }\n            - { header: Stage, field: fld_stage }\n")
	machineFile, appFile := filepath.Join(dir, "document.yaml"), filepath.Join(dir, "applications", "tracking.yaml")
	raw, _ := os.ReadFile(machineFile)
	doc := []byte(strings.Replace(string(raw), "options: [Open, Closed]", "options: [Open, Waiting, Closed]", 1))
	edge := func(roles string) {
		t.Helper()
		writeTestFile(t, machineFile, string(doc)+"transitions:\n  - { id: trn_close, name: Close, field: fld_stage, from: Open, to: Closed, action: edit"+roles+" }\n")
		s.reloadWorkspace(t)
	}
	edge("")
	live, _ := os.ReadFile(appFile)
	if !strings.Contains(string(live), "roles:") {
		writeTestFile(t, appFile, strings.Replace(string(live), "machines:\n", "roles:\n  - closer\n  - reader\nmachines:\n", 1))
	}
	// The viewer holds one role of the Application, and it is not the one the edge will name.
	if err := s.store.SetMemberAppRole(context.Background(), s.wsID, s.actorID, app, "reader"); err != nil {
		t.Fatal(err)
	}
	s.reloadWorkspace(t)
	node := app + "/navigation/nav_listing"
	if rec := s.postBuilder(t, "/runtime-actions/edit_list_text?record="+url.QueryEscape(node), url.Values{"row_actions": {"Close"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("putting the button on each row: %d %s", rec.Code, rec.Body.String())
	}
	ctx := data.WithWorkspaceScope(context.Background(), s.wsID)
	mk := func(title, stage string) {
		t.Helper()
		rec, err := s.store.CreateRecord(ctx, "mch_document", map[string]any{"fld_title": title, "fld_stage": stage})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.store.DeleteRecord(ctx, "mch_document", rec.ID) })
	}
	mk("Probe-open", "Open")
	mk("Probe-waiting", "Waiting")
	closeButtons := func() (open, closed bool) {
		body := s.getAs(t, "/pages/nav_listing").Body.String()
		// A row's cells and its buttons sit between its title and the next row's: read each row's slice of the page.
		i, j := strings.Index(body, "Probe-open"), strings.Index(body, "Probe-waiting")
		if i < 0 || j < 0 {
			t.Fatalf("the two records are not both listed:\n%s", body)
		}
		first, second := body[min(i, j):max(i, j)], body[max(i, j):]
		hasClose := func(row string) bool {
			return strings.Contains(row, ">Close<") || strings.Contains(row, ">\nClose\n") || strings.Contains(row, "Close</button>")
		}
		if i < j {
			return hasClose(first), hasClose(second)
		}
		return hasClose(second), hasClose(first)
	}
	if open, closed := closeButtons(); !open || closed {
		t.Errorf("an edge anyone who may edit can take: Close on the Open row = %v, on the Waiting row = %v, want true and false", open, closed)
	}
	edge(", roles: [closer]")
	if open, closed := closeButtons(); open || closed {
		t.Errorf("an edge for a role this viewer does not hold: Close on the Open row = %v, on the Waiting row = %v, want neither", open, closed)
	}
	if b, _ := os.ReadFile(appFile); strings.Contains(string(b), "closer") && strings.Contains(string(b), "transition: trn_close") && strings.Count(string(b), "closer") > 1 {
		t.Error("the page records the role")
	}
}

// A list is shown on another screen from the View tab: the form offers the Application's other screens, a wish is staged in the draft in words and writes nothing, Publish makes the
// list of its own and the small Table with its link, the screen then draws the newest records, the form shows where the list is shown and as drawn changes nothing, and taking it
// off gives back both files byte for byte.
func TestBuilderViewTabShowsAListOnAnotherScreen(t *testing.T) {
	s, app, dir := newOwnListSetup(t, "bviewplace", "            - { header: Title, field: fld_title, href: record }\n            - { header: Stage, field: fld_stage }\n")
	appFile, machineFile := filepath.Join(dir, "applications", "tracking.yaml"), filepath.Join(dir, "document.yaml")
	live, _ := os.ReadFile(appFile)
	writeTestFile(t, appFile, string(live)+"  - id: nav_summary\n    label: Summary\n    title: Summary\n    route: /pages/nav_summary\n    icon: board\n    page:\n      layout: stack\n      gap: default\n      children:\n        - static: caption\n          text: Welcome.\n")
	s.reloadWorkspace(t)
	read := func(p string) string { b, _ := os.ReadFile(p); return string(b) }
	appBefore, machineBefore := read(appFile), read(machineFile)
	s.deps.Cfg.BackupDir = t.TempDir()
	s.handler = Routes(s.deps)
	node := app + "/navigation/nav_listing"
	form := func() string {
		return s.getAs(t, "/builder/"+app+"?tab=settings&node="+url.QueryEscape(node)).Body.String()
	}
	stage := func(v url.Values) *httptest.ResponseRecorder {
		return s.postTo(t, "/runtime-actions/edit_list_text?record="+url.QueryEscape(node), v)
	}
	body := form()
	if !strings.Contains(body, `name="place_screen"`) || !strings.Contains(body, `value="nav_summary"`) {
		t.Errorf("the form does not offer the screen the list may be shown on:\n%s", body)
	}
	if regexp.MustCompile(`name="place_screen"[\s\S]{0,600}value="nav_listing"`).MatchString(body) {
		t.Error("the form offers the list's own screen")
	}
	for name, c := range map[string]struct {
		v    url.Values
		code int
		say  string
	}{
		"too many rows":           {url.Values{"place_screen": {"nav_summary"}, "place_rows": {"99"}}, http.StatusBadRequest, "between 1 and 50"},
		"rows that are no number": {url.Values{"place_screen": {"nav_summary"}, "place_rows": {"many"}}, http.StatusBadRequest, "between 1 and 50"},
		"with another change":     {url.Values{"place_screen": {"nav_summary"}, "limit": {"10"}}, http.StatusBadRequest, "alone"},
	} {
		if rec := stage(c.v); rec.Code != c.code || !strings.Contains(rec.Body.String(), c.say) {
			t.Errorf("%s: %d %q, want %d naming %q", name, rec.Code, rec.Body.String(), c.code, c.say)
		}
	}
	if read(appFile) != appBefore || read(machineFile) != machineBefore {
		t.Fatal("a refused wish wrote a file")
	}
	if rec := stage(url.Values{"place_screen": {"nav_summary"}, "place_rows": {"3"}, "place_words": {"Everything"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("staging the place: %d %s", rec.Code, rec.Body.String())
	}
	if read(appFile) != appBefore || read(machineFile) != machineBefore {
		t.Fatal("staging wrote a file")
	}
	if bar := s.getAs(t, "/builder/"+app).Body.String(); !strings.Contains(bar, "Draft · 1 change not published") || !strings.Contains(bar, "shown on Summary: its newest 3 records") {
		t.Errorf("the draft bar does not say what the place would be:\n%s", bar)
	}
	if code := s.postTo(t, "/runtime-actions/publish_draft?record="+app, url.Values{}).Code; code != http.StatusSeeOther {
		t.Fatalf("publishing the place: %d", code)
	}
	if got := read(machineFile); !strings.Contains(got, "- id: ds_listing_list_on_nav_summary") || !strings.Contains(got, "limit: 3") {
		t.Errorf("the list of its own is not in the Machine's file:\n%s", got)
	}
	if got := read(appFile); !strings.Contains(got, "binding: { dataset: ds_listing_list_on_nav_summary, rows: records }") || !strings.Contains(got, "text: Everything") {
		t.Errorf("the screen lacks the Table and its link:\n%s", got)
	}
	ctx := data.WithWorkspaceScope(context.Background(), s.wsID)
	for _, title := range []string{"Placed-one", "Placed-two"} {
		rec, err := s.store.CreateRecord(ctx, "mch_document", map[string]any{"fld_title": title, "fld_stage": "Open"})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.store.DeleteRecord(ctx, "mch_document", rec.ID) })
	}
	if page := s.getAs(t, "/pages/nav_summary"); page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Placed-two") || !strings.Contains(page.Body.String(), "Everything") {
		t.Errorf("the screen does not draw the newest records and the link: %d\n%s", page.Code, page.Body.String())
	}
	body = form()
	if !regexp.MustCompile(`(?s)name="place_screen".*?<option[^>]*value="nav_summary"[^>]*selected`).MatchString(body) || !strings.Contains(body, `value="3"`) || !strings.Contains(body, `value="Everything"`) {
		t.Errorf("the form does not show where the list is shown, how many and the link:\n%s", body)
	}
	if rec := stage(url.Values{"place_screen": {"nav_summary"}, "place_rows": {"3"}, "place_words": {"Everything"}}); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "nothing to change") {
		t.Errorf("the form as it was drawn: %d %q", rec.Code, rec.Body.String())
	}
	if rec := stage(url.Values{"place_remove": {"true"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("staging taking it off: %d %s", rec.Code, rec.Body.String())
	}
	if code := s.postTo(t, "/runtime-actions/publish_draft?record="+app, url.Values{}).Code; code != http.StatusSeeOther {
		t.Fatalf("publishing taking it off: %d", code)
	}
	if read(appFile) != appBefore || read(machineFile) != machineBefore {
		t.Error("taking the place off did not give back both files")
	}
}

// A place made with the defaults (five rows, "See all") is the place the form shows with those words filled in, and asking for the defaults again, with the boxes empty or filled, is
// no change.
func TestAPlaceMadeWithTheDefaultsIsNotChangedByAskingForThemAgain(t *testing.T) {
	s, app, dir := newOwnListSetup(t, "bplacedef", "            - { header: Title, field: fld_title, href: record }\n")
	appFile := filepath.Join(dir, "applications", "tracking.yaml")
	live, _ := os.ReadFile(appFile)
	writeTestFile(t, appFile, string(live)+"  - id: nav_summary\n    label: Summary\n    title: Summary\n    route: /pages/nav_summary\n    icon: board\n    page:\n      layout: stack\n      gap: default\n      children:\n        - static: caption\n          text: Welcome.\n")
	s.reloadWorkspace(t)
	node := app + "/navigation/nav_listing"
	save := func(v url.Values) *httptest.ResponseRecorder {
		return s.postBuilder(t, "/runtime-actions/edit_list_text?record="+url.QueryEscape(node), v)
	}
	if rec := save(url.Values{"place_screen": {"nav_summary"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("placing with the defaults: %d %s", rec.Code, rec.Body.String())
	}
	for name, v := range map[string]url.Values{
		"the boxes empty":      {"place_screen": {"nav_summary"}, "place_rows": {""}, "place_words": {""}},
		"the defaults written": {"place_screen": {"nav_summary"}, "place_rows": {"5"}, "place_words": {"See all"}},
	} {
		if rec := save(v); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "nothing to change") {
			t.Errorf("%s: %d %q, want no change", name, rec.Code, rec.Body.String())
		}
	}
}

// A figure of a list is shown on another screen from the View tab as a number: the form offers the Application's other screens and the Fields it could add up, a wish is kept in the
// draft in words and writes nothing, Publish makes the figure's own Dataset and the Metric, the screen draws how many records the list holds -- counted by the list's own condition,
// not every record -- the form shows where the figure is and as drawn changes nothing, and taking it off gives back both files byte for byte.
func TestBuilderViewTabShowsAFigureOfAListOnAnotherScreen(t *testing.T) {
	s, app, dir := newOwnListSetup(t, "bviewfigure", "            - { header: Title, field: fld_title, href: record }\n            - { header: Stage, field: fld_stage }\n")
	appFile, machineFile := filepath.Join(dir, "applications", "tracking.yaml"), filepath.Join(dir, "document.yaml")
	live, _ := os.ReadFile(appFile)
	writeTestFile(t, appFile, string(live)+"  - id: nav_summary\n    label: Summary\n    title: Summary\n    route: /pages/nav_summary\n    icon: board\n    page:\n      layout: stack\n      gap: default\n      children:\n        - static: caption\n          text: Welcome.\n")
	s.reloadWorkspace(t)
	read := func(p string) string { b, _ := os.ReadFile(p); return string(b) }
	appBefore, machineBefore := read(appFile), read(machineFile)
	s.deps.Cfg.BackupDir = t.TempDir()
	s.handler = Routes(s.deps)
	node := app + "/navigation/nav_listing"
	form := func() string {
		return s.getAs(t, "/builder/"+app+"?tab=settings&node="+url.QueryEscape(node)).Body.String()
	}
	stage := func(v url.Values) *httptest.ResponseRecorder {
		return s.postTo(t, "/runtime-actions/edit_list_text?record="+url.QueryEscape(node), v)
	}
	if body := form(); !strings.Contains(body, `name="figure_screen"`) || !strings.Contains(body, `name="figure_sum"`) || !strings.Contains(body, `value="nav_summary"`) {
		t.Errorf("the form does not offer the figure:\n%s", body)
	}
	for name, c := range map[string]struct {
		v    url.Values
		code int
		say  string
	}{
		"text cannot be added up":    {url.Values{"figure_screen": {"nav_summary"}, "figure_sum": {"fld_title"}}, http.StatusBadRequest, "cannot be added up"},
		"a screen that is not there": {url.Values{"figure_screen": {"nav_nowhere"}}, http.StatusUnprocessableEntity, "nav_nowhere"},
		"with a place":               {url.Values{"figure_screen": {"nav_summary"}, "place_screen": {"nav_summary"}}, http.StatusBadRequest, "alone"},
	} {
		if rec := stage(c.v); rec.Code != c.code || !strings.Contains(rec.Body.String(), c.say) {
			t.Errorf("%s: %d %q, want %d naming %q", name, rec.Code, rec.Body.String(), c.code, c.say)
		}
	}
	if read(appFile) != appBefore || read(machineFile) != machineBefore {
		t.Fatal("a refused wish wrote a file")
	}
	if rec := stage(url.Values{"figure_screen": {"nav_summary"}, "figure_label": {"Still open"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("staging the figure: %d %s", rec.Code, rec.Body.String())
	}
	if read(appFile) != appBefore || read(machineFile) != machineBefore {
		t.Fatal("staging wrote a file")
	}
	if bar := s.getAs(t, "/builder/"+app).Body.String(); !strings.Contains(bar, "Draft · 1 change not published") || !strings.Contains(bar, `a figure shown on Summary: how many records it holds, called &#34;Still open&#34;`) {
		t.Errorf("the draft bar does not say what the figure would be:\n%s", bar)
	}
	if code := s.postTo(t, "/runtime-actions/publish_draft?record="+app, url.Values{}).Code; code != http.StatusSeeOther {
		t.Fatalf("publishing the figure: %d", code)
	}
	if got := read(machineFile); !strings.Contains(got, "- id: ds_listing_list_figure_on_nav_summary") || !strings.Contains(got, "aggregate: count") || !strings.Contains(got, "value: Closed") {
		t.Errorf("the figure's Dataset is not in the Machine's file, with the list's own condition:\n%s", got)
	}
	ctx := data.WithWorkspaceScope(context.Background(), s.wsID)
	for _, stage := range []string{"Open", "Open", "Closed"} {
		rec, err := s.store.CreateRecord(ctx, "mch_document", map[string]any{"fld_title": "Fig-" + stage, "fld_stage": stage})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.store.DeleteRecord(ctx, "mch_document", rec.ID) })
	}
	page := s.getAs(t, "/pages/nav_summary")
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Still open") || !regexp.MustCompile(`>\s*2\s*</div><div[^>]*>Still open<`).MatchString(page.Body.String()) {
		t.Errorf("the screen does not draw the figure as 2 (the Closed one is not counted): %d\n%s", page.Code, page.Body.String())
	}
	body := form()
	if !regexp.MustCompile(`(?s)name="figure_screen".*?<option[^>]*value="nav_summary"[^>]*selected`).MatchString(body) || !strings.Contains(body, `value="Still open"`) {
		t.Errorf("the form does not show where the figure is and what it is called:\n%s", body)
	}
	if rec := stage(url.Values{"figure_screen": {"nav_summary"}, "figure_label": {"Still open"}}); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "nothing to change") {
		t.Errorf("the form as it was drawn: %d %q", rec.Code, rec.Body.String())
	}
	if rec := stage(url.Values{"figure_remove": {"true"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("staging taking it off: %d %s", rec.Code, rec.Body.String())
	}
	if code := s.postTo(t, "/runtime-actions/publish_draft?record="+app, url.Values{}).Code; code != http.StatusSeeOther {
		t.Fatalf("publishing taking it off: %d", code)
	}
	if read(appFile) != appBefore || read(machineFile) != machineBefore {
		t.Error("taking the figure off did not give back both files")
	}
}

// A figure may add a number Field up instead of counting: the total of the records the list's own condition keeps, shown with the Field as the form starts it, unchanged when the form
// is saved as drawn, and refused in words when asked to be another kind (a count) on the same screen.
func TestAFigureThatAddsAFieldUpIsShownKeptAndNotChangedIntoACount(t *testing.T) {
	s, app, dir := newOwnListSetup(t, "bfigsum", "            - { header: Title, field: fld_title, href: record }\n")
	appFile, machineFile := filepath.Join(dir, "applications", "tracking.yaml"), filepath.Join(dir, "document.yaml")
	doc, _ := os.ReadFile(machineFile)
	writeTestFile(t, machineFile, strings.Replace(string(doc), "card_fields:", "  - id: fld_amount\n    name: Amount\n    type: number\ncard_fields:", 1))
	live, _ := os.ReadFile(appFile)
	writeTestFile(t, appFile, string(live)+"  - id: nav_summary\n    label: Summary\n    title: Summary\n    route: /pages/nav_summary\n    icon: board\n    page:\n      layout: stack\n      gap: default\n      children:\n        - static: caption\n          text: Welcome.\n")
	s.reloadWorkspace(t)
	node := app + "/navigation/nav_listing"
	save := func(v url.Values) *httptest.ResponseRecorder {
		return s.postBuilder(t, "/runtime-actions/edit_list_text?record="+url.QueryEscape(node), v)
	}
	if body := s.getAs(t, "/builder/"+app+"?tab=settings&node="+url.QueryEscape(node)).Body.String(); !strings.Contains(body, `value="fld_amount"`) || regexp.MustCompile(`name="figure_sum"[\s\S]{0,900}value="fld_title"`).MatchString(body) {
		t.Errorf("the form does not offer exactly the number Fields to add up:\n%s", body)
	}
	if rec := save(url.Values{"figure_screen": {"nav_summary"}, "figure_label": {"Total"}, "figure_sum": {"fld_amount"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("making the total: %d %s", rec.Code, rec.Body.String())
	}
	ctx := data.WithWorkspaceScope(context.Background(), s.wsID)
	for title, c := range map[string][2]any{"Sum-a": {"Open", 10}, "Sum-b": {"Open", 5}, "Sum-c": {"Closed", 100}} {
		rec, err := s.store.CreateRecord(ctx, "mch_document", map[string]any{"fld_title": title, "fld_stage": c[0], "fld_amount": c[1]})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.store.DeleteRecord(ctx, "mch_document", rec.ID) })
	}
	if page := s.getAs(t, "/pages/nav_summary"); !regexp.MustCompile(`>\s*15\s*</div><div[^>]*>Total<`).MatchString(page.Body.String()) {
		t.Errorf("the screen does not draw 15, the total of the Open records:\n%d", page.Code)
	}
	if body := s.getAs(t, "/builder/"+app+"?tab=settings&node="+url.QueryEscape(node)).Body.String(); !regexp.MustCompile(`name="figure_sum"[\s\S]{0,900}<option[^>]*value="fld_amount"[^>]*selected`).MatchString(body) {
		t.Errorf("the form does not start the figure as adding Amount up:\n%s", body)
	}
	if rec := save(url.Values{"figure_screen": {"nav_summary"}, "figure_label": {"Total"}, "figure_sum": {"fld_amount"}}); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "nothing to change") {
		t.Errorf("the form as it was drawn: %d %q", rec.Code, rec.Body.String())
	}
	if rec := save(url.Values{"figure_screen": {"nav_summary"}, "figure_sum": {""}}); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "make it again") {
		t.Errorf("asking the total to be a count: %d %q", rec.Code, rec.Body.String())
	}
}

// A screen that draws its list as cards (a Collection) has the same View tab as one that draws a Table: the link to the whole list and the condition are staged and published as
// text, and what a Table has and cards do not is refused in words. The form sends its columns box whatever the list, and an empty one asks for nothing.
func TestBuilderViewTabChangesAListDrawnAsCards(t *testing.T) {
	s, app, dir := newOwnListSetup(t, "bviewcards", "            - { header: Title, field: fld_title, href: record }\n")
	appFile := filepath.Join(dir, "applications", "tracking.yaml")
	live, _ := os.ReadFile(appFile)
	cards := strings.Replace(string(live), "        - component: Table\n          label: Listing\n          empty: Nothing yet.\n          framed: true\n          columns:\n            - { header: Title, field: fld_title, href: record }\n          binding: { dataset: ds_listing_list, rows: records }\n",
		"        - component: Collection\n          gap: tight\n          divided: true\n          empty: Nothing yet.\n          binding: { dataset: ds_listing_list, rows: records }\n          children:\n            - layout: row\n              gap: default\n              children:\n                - static: link\n                  from: { text: title, href: record }\n", 1)
	if cards == string(live) {
		t.Fatal("the fixture did not become cards")
	}
	writeTestFile(t, appFile, cards)
	s.reloadWorkspace(t)
	s.deps.Cfg.BackupDir = t.TempDir()
	s.handler = Routes(s.deps)
	node := app + "/navigation/nav_listing"
	read := func(p string) string { b, _ := os.ReadFile(p); return string(b) }
	before := read(appFile)
	if body := s.getAs(t, "/builder/"+app+"?tab=settings&node="+url.QueryEscape(node)).Body.String(); !strings.Contains(body, `name="see_all"`) {
		t.Fatalf("the View tab does not offer the list of cards its form:\n%s", body)
	}
	stage := func(v url.Values) *httptest.ResponseRecorder {
		return s.postTo(t, "/runtime-actions/edit_list_text?record="+url.QueryEscape(node), v)
	}
	for name, c := range map[string]struct {
		v    url.Values
		code int
		say  string
	}{
		"a column":      {url.Values{"columns": {"Title"}}, http.StatusBadRequest, "cards"},
		"a small Table": {url.Values{"place_screen": {"nav_listing"}}, http.StatusBadRequest, ""},
	} {
		if rec := stage(c.v); rec.Code != c.code || !strings.Contains(rec.Body.String(), c.say) {
			t.Errorf("%s: %d %q, want %d naming %q", name, rec.Code, rec.Body.String(), c.code, c.say)
		}
	}
	if read(appFile) != before {
		t.Fatal("a refused wish wrote a file")
	}
	if rec := stage(url.Values{"columns": {""}, "row_actions": {""}, "see_all": {"All listing"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("staging the link with the boxes the form always sends: %d %s", rec.Code, rec.Body.String())
	}
	if read(appFile) != before {
		t.Fatal("staging wrote a file")
	}
	if code := s.postTo(t, "/runtime-actions/publish_draft?record="+app, url.Values{}).Code; code != http.StatusSeeOther {
		t.Fatalf("publishing the link: %d", code)
	}
	if got := read(appFile); !strings.Contains(got, "static: link\n          list_of: ds_listing_list\n          text: All listing\n") {
		t.Errorf("the link is not written after the cards:\n%s", got)
	}
}

// A list is given filter chips and a search box from the View tab: the form offers them, refuses what cannot be (a text Field for chips, a status for the box, more than the one change),
// stages nothing until Publish, and then the screen really narrows -- the search finds one of two, a chip filters by its value, and the Closed record the list's own condition leaves out
// stays out. Saved as drawn it changes nothing, and taking them away gives back both files.
func TestBuilderViewTabGivesAListFilterChipsAndASearchBox(t *testing.T) {
	s, app, dir := newOwnListSetup(t, "bviewcontrols", "            - { header: Title, field: fld_title, href: record }\n            - { header: Stage, field: fld_stage }\n")
	appFile, machineFile := filepath.Join(dir, "applications", "tracking.yaml"), filepath.Join(dir, "document.yaml")
	read := func(p string) string { b, _ := os.ReadFile(p); return string(b) }
	appBefore, machineBefore := read(appFile), read(machineFile)
	s.deps.Cfg.BackupDir = t.TempDir()
	s.handler = Routes(s.deps)
	node := app + "/navigation/nav_listing"
	stage := func(v url.Values) *httptest.ResponseRecorder {
		return s.postTo(t, "/runtime-actions/edit_list_text?record="+url.QueryEscape(node), v)
	}
	form := func() string {
		return s.getAs(t, "/builder/"+app+"?tab=settings&node="+url.QueryEscape(node)).Body.String()
	}
	if body := form(); !strings.Contains(body, `name="filter_by"`) || !strings.Contains(body, `name="search_in"`) || !strings.Contains(body, `value="fld_stage"`) || regexp.MustCompile(`name="filter_by"[\s\S]{0,700}value="fld_title"`).MatchString(body) {
		t.Errorf("the form does not offer the controls, with a status Field for the chips and not a text one:\n%s", body)
	}
	for name, c := range map[string]struct {
		v    url.Values
		code int
		say  string
	}{
		"chips by a text Field": {url.Values{"filter_by": {"fld_title"}}, http.StatusBadRequest, "status Field"},
		"a box over a status":   {url.Values{"search_in": {"Stage"}}, http.StatusBadRequest, "text Fields"},
		"with a limit":          {url.Values{"filter_by": {"fld_stage"}, "limit": {"5"}}, http.StatusBadRequest, "alone"},
		"a Field not there":     {url.Values{"search_in": {"Nowhere"}}, http.StatusUnprocessableEntity, "no Field"},
	} {
		if rec := stage(c.v); rec.Code != c.code || !strings.Contains(rec.Body.String(), c.say) {
			t.Errorf("%s: %d %q, want %d naming %q", name, rec.Code, rec.Body.String(), c.code, c.say)
		}
	}
	if read(appFile) != appBefore || read(machineFile) != machineBefore {
		t.Fatal("a refused wish wrote a file")
	}
	if rec := stage(url.Values{"filter_by": {"fld_stage"}, "search_in": {"Title"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("staging the controls: %d %s", rec.Code, rec.Body.String())
	}
	if read(appFile) != appBefore || read(machineFile) != machineBefore {
		t.Fatal("staging wrote a file")
	}
	if bar := s.getAs(t, "/builder/"+app).Body.String(); !strings.Contains(bar, "Draft · 1 change not published") || !strings.Contains(bar, "above it: filter chips by Stage and a search box over Title") {
		t.Errorf("the draft bar does not say what the controls would be:\n%s", bar)
	}
	if code := s.postTo(t, "/runtime-actions/publish_draft?record="+app, url.Values{}).Code; code != http.StatusSeeOther {
		t.Fatalf("publishing the controls: %d", code)
	}
	ctx := data.WithWorkspaceScope(context.Background(), s.wsID)
	for _, c := range [][2]string{{"Alpha", "Open"}, {"Beta", "Open"}, {"Gamma", "Closed"}} {
		rec, err := s.store.CreateRecord(ctx, "mch_document", map[string]any{"fld_title": c[0], "fld_stage": c[1]})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.store.DeleteRecord(ctx, "mch_document", rec.ID) })
	}
	page := func(query string) string { return s.getAs(t, "/pages/nav_listing"+query).Body.String() }
	all := page("")
	if !strings.Contains(all, "Alpha") || !strings.Contains(all, "Beta") || strings.Contains(all, "Gamma") || !strings.Contains(all, `name="q"`) {
		t.Errorf("the screen does not show the two open records with a search box:\n%s", all)
	}
	if found := page("?q=alp"); !strings.Contains(found, "Alpha") || strings.Contains(found, "Beta") {
		t.Errorf("searching alp does not find Alpha alone:\n%s", found)
	}
	if chip := page("?filter=Open"); !strings.Contains(chip, "Alpha") || !strings.Contains(chip, "Beta") || strings.Contains(chip, "Gamma") {
		t.Errorf("the Open chip does not keep the two open records (and the Closed one stays out):\n%s", chip)
	}
	if body := form(); !regexp.MustCompile(`name="filter_by"[\s\S]{0,900}value="fld_stage"[^>]*selected`).MatchString(body) || !regexp.MustCompile(`>\s*Title\s*</textarea>`).MatchString(body) {
		t.Errorf("the form does not show the controls the list has:\n%s", body)
	}
	if rec := stage(url.Values{"filter_by": {"fld_stage"}, "search_in": {"Title"}}); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "nothing to change") {
		t.Errorf("the form as it was drawn: %d %q", rec.Code, rec.Body.String())
	}
	// The form always sends the controls it drew: another change saved with them as they were is that change alone.
	if rec := stage(url.Values{"filter_by": {"fld_stage"}, "search_in": {"Title"}, "limit": {"9"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("a number of rows saved with the controls as drawn: %d %s", rec.Code, rec.Body.String())
	}
	s.postTo(t, "/runtime-actions/discard_draft?record="+app, url.Values{})
	if rec := stage(url.Values{"filter_by": {""}, "search_in": {""}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("staging taking them away: %d %s", rec.Code, rec.Body.String())
	}
	if code := s.postTo(t, "/runtime-actions/publish_draft?record="+app, url.Values{}).Code; code != http.StatusSeeOther {
		t.Fatalf("publishing taking them away: %d", code)
	}
	if read(appFile) != appBefore || read(machineFile) != machineBefore {
		t.Error("taking the controls away did not give back both files")
	}
}
