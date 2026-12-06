package aiassist

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"menata.app/internal/domain"
	"menata.app/internal/expression"
	"menata.app/internal/metadata"
)

// The assistant door for a list edit (T1b): one change of kind update_application that carries a list_edit and no application. The model names the list by its item, a Field
// or a column by the words a person sees, and the same rules read it as read the inspector's form (ResolveListEdit). These tests hold everything below the model: the
// reply's decoding, the schema it is asked for, Validate, and Preview. What the model really says to a person's words can only be seen by a person using it.

func listEditState() ExistingState {
	machine := &domain.Machine{ID: "mch_doc", Name: "Document", Fields: []domain.Field{
		{ID: "fld_title", Name: "Title", Type: domain.FieldTypeText}, {ID: "fld_stage", Name: "Stage", Type: domain.FieldTypeStatus}, {ID: "fld_note", Name: "Note", Type: domain.FieldTypeText},
	}, Datasets: []domain.Dataset{{ID: "ds_listing"}}}
	table := &domain.PageNode{Kind: "layout", Type: "stack", Children: []domain.PageNode{{
		Kind: "component", Type: string(domain.ComponentTable), Binding: &domain.PageBinding{Dataset: "ds_listing"},
		Columns: []domain.PageColumn{{Header: "Title", Field: "fld_title"}, {Header: "Stage", Field: "fld_stage"}, {Header: "Note", Field: "fld_note"}},
	}}}
	return ExistingState{
		MachineIDs: map[string]bool{"mch_doc": true}, ApplicationIDs: map[string]bool{"app_x": true}, NavIDs: map[string]bool{"nav_listing": true, "nav_plain": true},
		Applications: map[string]ExistingApplicationState{"app_x": {
			Name: "X", Machines: map[string]*domain.Machine{"mch_doc": machine}, MachineOrder: []string{"mch_doc"},
			Navigation: []ExistingNavItem{{ID: "nav_listing", Label: "Listing", Page: table}, {ID: "nav_plain", Label: "Plain"}},
		}},
	}
}

func listEditChange(edit GeneratedListEdit) GeneratedChange {
	return GeneratedChange{Kind: KindUpdateApplication, TargetAppID: "app_x", ListEdit: &edit}
}

// A reply that carries a list edit decodes as it is written, with no application, and a reply the schema could not represent still fails to decode.
func TestAReplyWithAListEditDecodes(t *testing.T) {
	raw := `{"message":"Only the ones about plans.","change":{"kind":"update_application","target_app_id":"app_x","list_edit":{"item":"nav_listing","only":{"field":"Title","op":"contains","value":"Plan"},"limit":20,"sort_field":"Title","sort_direction":"desc","columns":["Note","Title"]}}}`
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	var r Reply
	if err := dec.Decode(&r); err != nil {
		t.Fatal(err)
	}
	e := r.Change.ListEdit
	if r.Change.Application != nil || e == nil || e.Item != "nav_listing" || e.Only == nil || e.Only.Value != "Plan" || e.Limit == nil || *e.Limit != 20 || e.SortField != "Title" || !slices.Equal(e.Columns, []string{"Note", "Title"}) {
		t.Errorf("the list edit did not decode as written: %+v", r.Change)
	}
}

// The schema the model is asked for has the list edit, and no longer insists on an application, which a list edit does not carry.
func TestTheChangeSchemaOffersAListEditAndDoesNotRequireAnApplicationForIt(t *testing.T) {
	props := generatedChangeSchema.Properties
	edit, ok := props["list_edit"]
	if !ok {
		t.Fatal("the change schema has no list_edit")
	}
	for _, key := range []string{"item", "only", "clear_only", "limit", "sort_field", "sort_direction", "columns"} {
		if _, ok := edit.Properties[key]; !ok {
			t.Errorf("list_edit's schema lacks %q", key)
		}
	}
	if !slices.Contains(edit.Required, "item") {
		t.Error("a list edit must name its list")
	}
	if slices.Contains(generatedChangeSchema.Required, "application") {
		t.Error("the change schema still requires an application, which a list edit does not carry")
	}
}

// Validate reads a list edit with the form's own rules and refuses, in words, what cannot be placed; and a list edit stands alone, as a change of the list and nothing else.
func TestValidateAListEdit(t *testing.T) {
	one := 1
	zero := 0
	if err := Validate(listEditChange(GeneratedListEdit{Item: "nav_listing", Only: &GeneratedCondition{Field: "Title", Op: "contains", Value: "Plan"}, Limit: &one, Columns: []string{"Note", "Title"}}), listEditState()); err != nil {
		t.Errorf("a good list edit: %v", err)
	}
	cases := map[string]struct {
		change GeneratedChange
		say    string
	}{
		"a list that is not in the application": {listEditChange(GeneratedListEdit{Item: "nav_gone", Limit: &one}), "nav_gone"},
		"a screen that draws no list":           {listEditChange(GeneratedListEdit{Item: "nav_plain", Limit: &one}), "draws no"},
		"a field the list lacks":                {listEditChange(GeneratedListEdit{Item: "nav_listing", Only: &GeneratedCondition{Field: "Colour", Op: "equals", Value: "blue"}}), "write the field's id instead"},
		"a column the list lacks":               {listEditChange(GeneratedListEdit{Item: "nav_listing", Columns: []string{"Title", "Nope"}}), "Title, Stage, Note"},
		"a limit of nothing":                    {listEditChange(GeneratedListEdit{Item: "nav_listing", Limit: &zero}), "at least one"},
		"nothing asked":                         {listEditChange(GeneratedListEdit{Item: "nav_listing"}), "nothing to change"},
		"an application that is not installed":  {GeneratedChange{Kind: KindUpdateApplication, TargetAppID: "app_nope", ListEdit: &GeneratedListEdit{Item: "nav_listing", Limit: &one}}, "app_nope"},
		"a list edit beside an application": {GeneratedChange{Kind: KindUpdateApplication, TargetAppID: "app_x", Application: &GeneratedApplication{ID: "app_x", Name: "X"},
			ListEdit: &GeneratedListEdit{Item: "nav_listing", Limit: &one}}, "on its own"},
		"a list edit in a new application": {GeneratedChange{Kind: KindNewApplication, ListEdit: &GeneratedListEdit{Item: "nav_listing", Limit: &one}}, "update"},
	}
	for name, c := range cases {
		err := Validate(c.change, listEditState())
		if err == nil || !strings.Contains(err.Error(), c.say) {
			t.Errorf("%s: err=%v, want it to say %q", name, err, c.say)
		}
	}
}

// Write does not carry a list edit out: a text edit is the builder's to write, behind the Workspace's lock and its staleness check, and a writer that did it here would be a
// door past both. It refuses, and says where the edit goes.
func TestWriteRefusesAListEditAndNamesTheBuilder(t *testing.T) {
	manifest := installedWasteApp(t)
	limit := 7
	change := GeneratedChange{Kind: KindUpdateApplication, TargetAppID: "app_pengelolaan_sampah", ListEdit: &GeneratedListEdit{Item: "nav_x", Limit: &limit}}
	before := fileTree(t, filepath.Dir(manifest))
	if _, err := Write(manifest, change, nil); err == nil || !strings.Contains(err.Error(), "builder") {
		t.Errorf("Write of a list edit: %v, want it refused and pointing at the builder", err)
	}
	if !slices.Equal(fileTree(t, filepath.Dir(manifest)), before) {
		t.Error("a refused write changed a file")
	}
}

func fileTree(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := os.ReadFile(p)
			out = append(out, p+"="+string(b))
		}
		return nil
	})
	return out
}

// The model is told of each list it may change -- its item, its name, its columns by the names a person sees, what it reads and shows now -- and taught the list edit: a
// change of kind update_application that carries a list_edit alone, one list at a time, naming a Field or a column as a person would.
func TestThePromptShowsEachListAndTeachesTheListEdit(t *testing.T) {
	prompt := SystemPromptFor([]InstalledApplication{{
		Current: GeneratedApplication{ID: "app_x", Name: "X"},
		Lists: []InstalledList{{Item: "nav_listing", Label: "Listing", Columns: []string{"Title", "Stage", "Note"},
			Now: "reads 50 rows; ordered by When it was added, newest first; only where Stage is not Closed"}},
	}}, nil)
	for _, want := range []string{"list_edit", "nav_listing", "Listing", "Title, Stage, Note", "only where Stage is not Closed", "one list", "opens the whole list"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the prompt lacks %q", want)
		}
	}
	if strings.Contains(SystemPromptFor(nil, nil), "nav_listing") {
		t.Error("a prompt with no installed application names a list")
	}
}

// What the model is told a list shows leaves out the screen's own conditions (its chips and its search box) and keeps the person's own, with the same words the review uses.
func TestDescribeListNowLeavesOutTheScreensOwnConditions(t *testing.T) {
	machine := &domain.Machine{Fields: []domain.Field{{ID: "fld_t", Name: "Title"}, {ID: "fld_s", Name: "Stage"}}, Datasets: []domain.Dataset{{
		ID: "ds_x", Limit: 30, Sort: []domain.SortKey{{Field: "fld_t", Direction: "desc"}},
		Where: &expression.Predicate{
			All: []expression.Comparison{
				{Field: "fld_s", Op: "equals", Value: "$parameters.stage", Optional: true},
				{Field: "fld_s", Op: "not_equals", Value: "Closed"},
				{Field: "fld_s", Op: "equals", Value: "Late", IfParam: "view=late"},
			},
			Any: []expression.Comparison{{Field: "fld_t", Op: "contains", Value: "$parameters.q", Optional: true}},
		},
	}}}
	got := describeListNow(machine, "ds_x")
	want := "reads 30 rows; ordered by Title, newest or largest first; only where Stage is not Closed"
	if got != want {
		t.Errorf("describeListNow = %q, want %q", got, want)
	}
	if describeListNow(machine, "ds_missing") != "" {
		t.Error("a Dataset the Machine lacks is described")
	}
}

// A Dataset is read by every screen of the Workspace that names it, so editing the list on one screen changes the others: the screens of other Applications and the
// Workspace's own pages. The edit's words say so, and so does what the model is told about the list, so a person is not surprised by a screen they did not ask about.
func sharedListState() ExistingState {
	state := listEditState()
	over := func(ds string) *domain.PageNode {
		return &domain.PageNode{Kind: "layout", Type: "stack", Children: []domain.PageNode{
			{Kind: "component", Type: string(domain.ComponentMetric), Binding: &domain.PageBinding{Dataset: "ds_figures", Measure: "msr_x", Rows: "total"}},
			{Kind: "component", Type: string(domain.ComponentTable), Binding: &domain.PageBinding{Dataset: ds}, Columns: []domain.PageColumn{{Header: "Title", Field: "fld_title"}}},
		}}
	}
	app := state.Applications["app_x"]
	app.Navigation = append(app.Navigation, ExistingNavItem{ID: "nav_copy", Label: "Copy", Page: over("ds_listing")})
	state.Applications["app_x"] = app
	state.Applications["app_y"] = ExistingApplicationState{Name: "Other app", Navigation: []ExistingNavItem{{ID: "nav_elsewhere", Label: "Elsewhere", Page: over("ds_listing")}, {ID: "nav_unrelated", Label: "Unrelated", Page: over("ds_other")}}}
	state.WorkspaceNavigation = []ExistingNavItem{{ID: "nav_overview", Label: "Workspace overview", Page: over("ds_listing")}}
	return state
}

func TestAListEditNamesTheOtherScreensThatReadItsDataset(t *testing.T) {
	one := 1
	change := listEditChange(GeneratedListEdit{Item: "nav_listing", Limit: &one})
	r, err := ResolveListEditChange(change, sharedListState())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"also read by", "Copy", "Other app", "Elsewhere", "Workspace overview"} {
		if !strings.Contains(r.Summary, want) {
			t.Errorf("the summary does not say %q: %s", want, r.Summary)
		}
	}
	if strings.Contains(r.Summary, "Unrelated") || strings.Contains(r.Summary, "also read by Listing") {
		t.Errorf("the summary names a screen that does not read this Dataset, or the screen itself: %s", r.Summary)
	}
	if len(r.AlsoReadBy) != 3 {
		t.Errorf("AlsoReadBy = %v, want the three other screens", r.AlsoReadBy)
	}
	alone, err := ResolveListEditChange(change, listEditState())
	if err != nil || strings.Contains(alone.Summary, "also read by") || len(alone.AlsoReadBy) != 0 {
		t.Errorf("a Dataset only its own screen reads is called shared: %v %q", err, alone.Summary)
	}
	lists := InstalledListsOf(sharedListState(), "app_x")
	if len(lists) == 0 || !strings.Contains(lists[0].Now, "also read by") || !strings.Contains(lists[0].Now, "Workspace overview") {
		t.Errorf("the model is not told the list is shared: %+v", lists)
	}
}

// The case the owner met (2026-12-05): the Helpdesk's All tickets list reads the Dataset the Workspace overview's table reads, in the worked-example Workspace. Editing one is
// said to change the other.
func TestEditingTheHelpdeskTicketsListNamesTheWorkspacesOverview(t *testing.T) {
	loaded, err := metadata.LoadApplication("../../metadata/workspaces/default.yaml")
	if err != nil {
		t.Fatal(err)
	}
	status := "resolved"
	r, err := ResolveListEditChange(GeneratedChange{Kind: KindUpdateApplication, TargetAppID: "app_helpdesk", ListEdit: &GeneratedListEdit{
		Item: "nav_helpdesk_table", Only: &GeneratedCondition{Field: "Status", Op: "not_equals", Value: status}}}, ExistingStateFrom(loaded.Workspace))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.Summary, "also read by") || !strings.Contains(r.Summary, "Workspace › Overview") {
		t.Errorf("the edit does not say the Workspace's Overview reads this Dataset too: %s", r.Summary)
	}
}

// The link under a list that opens its whole list is one more thing a wish may ask for, in the same words for the form and the assistant: its words, or taking it away, never
// both; it counts as something asked for; and it is said in the edit's own sentence.
func TestAWishMayAskForTheLinkToTheWholeList(t *testing.T) {
	machine := &domain.Machine{Name: "Doc", Fields: []domain.Field{{ID: "fld_t", Name: "Title"}}}
	labels := []string{"Title"}
	got, refusal := ResolveListEdit(GeneratedListEdit{SeeAll: " See all notes "}, machine, "ds_x", labels)
	if refusal != nil || got.SeeAll == nil || got.SeeAll.Text != "See all notes" || got.SeeAll.Remove {
		t.Errorf("a link with words: %+v %v", got.SeeAll, refusal)
	}
	if s := DescribeListEdit("Notes", got, machine, labels); !strings.Contains(s, `a link "See all notes" to the whole list`) {
		t.Errorf("the edit does not say the link: %s", s)
	}
	got, refusal = ResolveListEdit(GeneratedListEdit{RemoveSeeAll: true}, machine, "ds_x", labels)
	if refusal != nil || got.SeeAll == nil || !got.SeeAll.Remove {
		t.Errorf("taking the link away: %+v %v", got.SeeAll, refusal)
	}
	if s := DescribeListEdit("Notes", got, machine, labels); !strings.Contains(s, "no link to the whole list") {
		t.Errorf("the edit does not say the link goes: %s", s)
	}
	for name, g := range map[string]GeneratedListEdit{
		"words and removal":   {SeeAll: "x", RemoveSeeAll: true},
		"words over a line":   {SeeAll: "one\ntwo"},
		"words that are long": {SeeAll: strings.Repeat("a", 81)},
	} {
		if _, refusal := ResolveListEdit(g, machine, "ds_x", labels); refusal == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestTheSchemaOffersTheLinkToTheWholeList(t *testing.T) {
	edit := generatedChangeSchema.Properties["list_edit"]
	for _, key := range []string{"see_all", "remove_see_all"} {
		if _, ok := edit.Properties[key]; !ok {
			t.Errorf("list_edit's schema lacks %q", key)
		}
	}
	if !slices.Contains(edit.PropertyOrdering, "see_all") || !slices.Contains(edit.PropertyOrdering, "remove_see_all") {
		t.Errorf("the property order omits the link: %v", edit.PropertyOrdering)
	}
}

// What the model is told about a list includes the link it has, so "see all" is asked for as a change and not offered twice.
func TestTheModelIsToldOfTheLinkAListAlreadyHas(t *testing.T) {
	state := listEditState()
	app := state.Applications["app_x"]
	for i, nav := range app.Navigation {
		if nav.ID == "nav_listing" {
			page := *nav.Page
			page.Children = append(append([]domain.PageNode{}, page.Children...), domain.PageNode{Kind: "static", Type: "link", ListOf: "ds_listing", Props: map[string]string{"text": "See all"}})
			app.Navigation[i].Page = &page
		}
	}
	state.Applications["app_x"] = app
	lists := InstalledListsOf(state, "app_x")
	if len(lists) == 0 || !strings.Contains(lists[0].Now, `with a link "See all" to the whole list`) {
		t.Errorf("the list's link is not in what the model is told: %+v", lists)
	}
	if words, ok := SeeAllOf(app.Navigation[0].Page, "ds_listing"); !ok || words != "See all" {
		t.Errorf("SeeAllOf = %q %v", words, ok)
	}
	if _, ok := SeeAllOf(app.Navigation[0].Page, "ds_other"); ok {
		t.Error("a link of another Dataset is taken for this one's")
	}
}

// listEditStateWithEdges is listEditState over a Document that has a Finish edge for agents (and no other), and a Table that already carries a Delete button of its own.
func listEditStateWithEdges() ExistingState {
	state := listEditState()
	app := state.Applications["app_x"]
	machine := app.Machines["mch_doc"]
	machine.Transitions = []domain.Transition{{ID: "trn_finish", Name: "Finish", Field: "fld_stage", From: "Open", To: "Done", Action: domain.ActionEdit, Roles: []string{"agent"}}}
	page := *app.Navigation[0].Page
	table := page.Children[0]
	table.Children = []domain.PageNode{{Kind: "component", Type: string(domain.ComponentButton), Binding: &domain.PageBinding{Write: domain.PageWriteDelete}}}
	page.Children = []domain.PageNode{table}
	app.Navigation[0].Page = &page
	state.Applications["app_x"] = app
	return state
}

// A reply that adds and takes away row buttons decodes as it is written; a model that spells the keys otherwise still fails to decode, so a guess is never taken for a wish.
func TestAReplyMayAskForButtonsOnEachRow(t *testing.T) {
	raw := `{"message":"A Finish button, and no Delete.","change":{"kind":"update_application","target_app_id":"app_x","list_edit":{"item":"nav_listing","add_actions":["Finish"],"remove_actions":["Delete"]}}}`
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	var r Reply
	if err := dec.Decode(&r); err != nil {
		t.Fatal(err)
	}
	if e := r.Change.ListEdit; e == nil || !slices.Equal(e.AddActions, []string{"Finish"}) || !slices.Equal(e.RemoveActions, []string{"Delete"}) {
		t.Errorf("the buttons did not decode as written: %+v", r.Change.ListEdit)
	}
	if err := Validate(*r.Change, listEditStateWithEdges()); err != nil {
		t.Errorf("a good wish for buttons: %v", err)
	}
	for name, edit := range map[string]GeneratedListEdit{
		"a button the list may not have": {Item: "nav_listing", AddActions: []string{"Archive"}},
		"one named both ways":            {Item: "nav_listing", AddActions: []string{"Finish"}, RemoveActions: []string{"finish"}},
	} {
		if err := Validate(listEditChange(edit), listEditStateWithEdges()); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if err := Validate(listEditChange(GeneratedListEdit{Item: "nav_listing", AddActions: []string{"Archive"}}), listEditStateWithEdges()); err == nil || !strings.Contains(err.Error(), "Finish, Delete") {
		t.Errorf("the refusal does not say which buttons the list may have: %v", err)
	}
}

func TestTheSchemaOffersButtonsOnEachRow(t *testing.T) {
	edit := generatedChangeSchema.Properties["list_edit"]
	for _, key := range []string{"add_actions", "remove_actions"} {
		if p, ok := edit.Properties[key]; !ok || p.Type != "ARRAY" {
			t.Errorf("list_edit's schema lacks %q as a list of names", key)
		}
		if !slices.Contains(edit.PropertyOrdering, key) {
			t.Errorf("the property order omits %q: %v", key, edit.PropertyOrdering)
		}
	}
}

// The model is told which buttons a list draws now and which it may have, by the names it is to write, and its prompt teaches that who is shown a button is the machine's rule,
// never a role of its own to promise.
func TestTheModelIsToldTheButtonsOfAList(t *testing.T) {
	lists := InstalledListsOf(listEditStateWithEdges(), "app_x")
	if len(lists) == 0 || !slices.Equal(lists[0].Buttons, []string{"Delete"}) || !slices.Equal(lists[0].ButtonNames, []string{"Finish", "Delete"}) {
		t.Fatalf("what the model is told of the buttons: %+v", lists)
	}
	prompt := SystemPromptFor([]InstalledApplication{{Current: GeneratedApplication{ID: "app_x", Name: "X"}, Lists: lists}}, nil)
	for _, want := range []string{"row buttons now: Delete; it may have: Finish, Delete", "add_actions", "remove_actions", "never promise a button to a role"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the prompt lacks %q", want)
		}
	}
	none := listEditState()
	if lists := InstalledListsOf(none, "app_x"); len(lists) == 0 || !slices.Equal(lists[0].ButtonNames, []string{"Delete"}) || len(lists[0].Buttons) != 0 {
		t.Errorf("a list with no button is told it has none and may have Delete: %+v", lists)
	}
}
