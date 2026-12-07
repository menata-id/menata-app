package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"menata.app/internal/aiassist"
	"menata.app/internal/data"
	"menata.app/internal/installer"
)

// The assistant's door for a list edit: a conversation whose proposed change is one list edit (update_application, no application) is reviewed in words with the files'
// diff, writes nothing until Publish, and Publish writes the Workspace's own file in place through the builder (its lock, a snapshot, all or none), once. The model's own
// answer is a stored reply here: what a real model says to a person's words is for a person to see, and every step after it is held by this test.
func TestAnAssistantListEditIsReviewedAndPublishedThroughTheBuilder(t *testing.T) {
	s, app, dir := newOwnListSetup(t, "blistai",
		"            - { header: Title, field: fld_title, href: record }\n            - { header: Stage, field: fld_stage }\n            - { header: Note, field: fld_note }\n")
	machineFile, appFile := filepath.Join(dir, "document.yaml"), filepath.Join(dir, "applications", "tracking.yaml")
	read := func(p string) string { b, _ := os.ReadFile(p); return string(b) }
	s.deps.Cfg.BackupDir = t.TempDir()
	s.handler = Routes(s.deps)
	snapshots := func() int {
		list, err := installer.ListSnapshots(s.manifestPath, s.deps.Cfg.BackupDir)
		if err != nil {
			t.Fatal(err)
		}
		return len(list)
	}

	limit := 20
	change := aiassist.GeneratedChange{Kind: aiassist.KindUpdateApplication, TargetAppID: app, ListEdit: &aiassist.GeneratedListEdit{
		Item: "nav_listing", Only: &aiassist.GeneratedCondition{Field: "Title", Op: "contains", Value: "Plan"}, Limit: &limit, Columns: []string{"Note", "Title"},
	}}
	content, err := json.Marshal(aiassist.Reply{Message: "Only the ones about plans, twenty rows, Note first.", Change: &change})
	if err != nil {
		t.Fatal(err)
	}
	ctx := data.WithWorkspaceScope(context.Background(), s.wsID)
	session, err := s.store.CreateAISession(ctx, s.wsID, s.actorID, aiassist.KindUpdateApplication)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.store.AppendAISessionTurn(ctx, session.ID, "model", string(content)); err != nil {
		t.Fatal(err)
	}
	if err := s.store.UpdateAISessionStatus(ctx, s.wsID, session.ID, data.AISessionStatusGenerated); err != nil {
		t.Fatal(err)
	}
	before := read(machineFile) + "\x00" + read(appFile)

	review := s.getAs(t, "/new-application/"+session.ID+"/review")
	body := review.Body.String()
	if review.Code != http.StatusOK {
		t.Fatalf("the review: %d %s", review.Code, body)
	}
	for _, want := range []string{"Update " + app, "list Listing", "Plan", "20", "document.yaml", "tracking.yaml"} {
		if !strings.Contains(body, want) {
			t.Errorf("the review does not show %q:\n%s", want, body)
		}
	}
	if read(machineFile)+"\x00"+read(appFile) != before || snapshots() != 0 {
		t.Fatal("reviewing wrote a file or took a snapshot")
	}

	if pub := s.postTo(t, "/new-application/"+session.ID+"/publish", url.Values{}); pub.Code != http.StatusSeeOther {
		t.Fatalf("publishing: %d %s", pub.Code, pub.Body.String())
	}
	for _, want := range []string{"op: contains", "value: Plan", "limit: 20"} {
		if !strings.Contains(read(machineFile), want) {
			t.Errorf("the Dataset lacks %q after Publish:\n%s", want, read(machineFile))
		}
	}
	if cols := read(appFile); strings.Index(cols, "header: Note") > strings.Index(cols, "header: Title") || strings.Contains(cols, "header: Stage") {
		t.Errorf("the columns are not Note then Title with Stage gone:\n%s", cols)
	}
	if snapshots() != 1 {
		t.Errorf("Publish took %d snapshots, want the one before it wrote", snapshots())
	}
	if page := s.getAs(t, "/pages/nav_listing"); page.Code != http.StatusOK {
		t.Errorf("the list the runtime draws after Publish: %d", page.Code)
	}
	after := read(machineFile) + "\x00" + read(appFile)
	if again := s.postTo(t, "/new-application/"+session.ID+"/publish", url.Values{}); again.Code != http.StatusSeeOther || read(machineFile)+"\x00"+read(appFile) != after || snapshots() != 1 {
		t.Errorf("a second Publish of the same conversation: %d, and it must write and snapshot nothing", again.Code)
	}
}

// The conversation's prompt tells the model of each list it may change, read from what is installed: its menu item, its name, its columns by the names a person sees, and
// what it reads and shows now -- the person's own condition among it, the screen's own (chips, search) not.
func TestTheConversationPromptNamesTheInstalledLists(t *testing.T) {
	s, _, _ := newOwnListSetup(t, "blistprompt",
		"            - { header: Title, field: fld_title, href: record }\n            - { header: Stage, field: fld_stage }\n            - { header: Note, field: fld_note }\n")
	ws, ok := s.workspaces[s.slug]
	if !ok {
		t.Fatal("the test setup holds no loaded Workspace")
	}
	prompt := aiassist.SystemPromptFor(installedApplicationsFor(ws), nil)
	for _, want := range []string{"nav_listing", `"Listing"`, "columns Title, Stage, Note", "reads 50 rows", "only where Stage is not Closed", "list_edit"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the prompt lacks %q", want)
		}
	}
	if strings.Contains(prompt, "if_param") || strings.Contains(prompt, "only where Title contains $parameters") {
		t.Error("a condition the screen owns is described as the person's own")
	}
}

// The same Dataset read by a second screen is said so wherever the edit is shown: the draft bar of the form, and the assistant's review.
func TestAListEditSaysWhichOtherScreensReadItsDataset(t *testing.T) {
	s, app, dir := newOwnListSetup(t, "blistshared", "            - { header: Title, field: fld_title, href: record }\n")
	appFile := filepath.Join(dir, "applications", "tracking.yaml")
	live, _ := os.ReadFile(appFile)
	writeTestFile(t, appFile, string(live)+"  - id: nav_listing_copy\n    label: Listing copy\n    route: /pages/nav_listing_copy\n    icon: board\n    page:\n      layout: stack\n      gap: default\n      children:\n        - component: Table\n          label: Copy\n          empty: Nothing yet.\n          columns:\n            - { header: Title, field: fld_title, href: record }\n          binding: { dataset: ds_listing_list, rows: records }\n")
	s.reloadWorkspace(t)
	node := app + "/navigation/nav_listing"

	if rec := s.postTo(t, "/runtime-actions/edit_list_text?record="+url.QueryEscape(node), url.Values{"limit": {"20"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("staging: %d %s", rec.Code, rec.Body.String())
	}
	bar := s.getAs(t, "/builder/"+app).Body.String()
	for _, want := range []string{"also read by", "Listing copy"} {
		if !strings.Contains(bar, want) {
			t.Errorf("the draft bar does not say %q:\n%s", want, bar)
		}
	}
	s.postTo(t, "/runtime-actions/discard_draft?record="+app, url.Values{})

	limit := 15
	change := aiassist.GeneratedChange{Kind: aiassist.KindUpdateApplication, TargetAppID: app, ListEdit: &aiassist.GeneratedListEdit{Item: "nav_listing", Limit: &limit}}
	content, _ := json.Marshal(aiassist.Reply{Message: "Fifteen rows.", Change: &change})
	ctx := data.WithWorkspaceScope(context.Background(), s.wsID)
	session, err := s.store.CreateAISession(ctx, s.wsID, s.actorID, aiassist.KindUpdateApplication)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.store.AppendAISessionTurn(ctx, session.ID, "model", string(content))
	_ = s.store.UpdateAISessionStatus(ctx, s.wsID, session.ID, data.AISessionStatusGenerated)
	review := s.getAs(t, "/new-application/"+session.ID+"/review").Body.String()
	for _, want := range []string{"also read by", "Listing copy"} {
		if !strings.Contains(review, want) {
			t.Errorf("the review does not say %q", want)
		}
	}
}

// The assistant gives a list the link to its whole list: the review says so, and Publish writes the three lines.
func TestAnAssistantListEditMayGiveTheLinkToTheWholeList(t *testing.T) {
	s, app, dir := newOwnListSetup(t, "blistaisee", "            - { header: Title, field: fld_title, href: record }\n")
	appFile := filepath.Join(dir, "applications", "tracking.yaml")
	change := aiassist.GeneratedChange{Kind: aiassist.KindUpdateApplication, TargetAppID: app, ListEdit: &aiassist.GeneratedListEdit{Item: "nav_listing", SeeAll: "Everything"}}
	content, _ := json.Marshal(aiassist.Reply{Message: "A link to everything.", Change: &change})
	ctx := data.WithWorkspaceScope(context.Background(), s.wsID)
	session, err := s.store.CreateAISession(ctx, s.wsID, s.actorID, aiassist.KindUpdateApplication)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.store.AppendAISessionTurn(ctx, session.ID, "model", string(content))
	_ = s.store.UpdateAISessionStatus(ctx, s.wsID, session.ID, data.AISessionStatusGenerated)
	review := s.getAs(t, "/new-application/"+session.ID+"/review").Body.String()
	if !strings.Contains(review, "to the whole list") || !strings.Contains(review, "list_of: ds_listing_list") {
		t.Errorf("the review does not show the link and its lines:\n%s", review)
	}
	if pub := s.postTo(t, "/new-application/"+session.ID+"/publish", url.Values{}); pub.Code != http.StatusSeeOther {
		t.Fatalf("publishing: %d %s", pub.Code, pub.Body.String())
	}
	if b, _ := os.ReadFile(appFile); !strings.Contains(string(b), "text: Everything") {
		t.Errorf("the link is not on the page:\n%s", b)
	}
}

// The assistant may put a button on each row: the review says which, and for whom the Machine's own rule means it, with the lines it writes under the Table's children; Publish
// writes them through the builder, and the page records no role.
func TestAnAssistantListEditMayPutAButtonOnEachRow(t *testing.T) {
	s, app, dir := newOwnListSetup(t, "blistaibtn", "            - { header: Title, field: fld_title, href: record }\n")
	doc, _ := os.ReadFile(filepath.Join(dir, "document.yaml"))
	writeTestFile(t, filepath.Join(dir, "document.yaml"), string(doc)+"transitions:\n  - { id: trn_close, name: Close, field: fld_stage, from: Open, to: Closed, action: edit }\n")
	s.reloadWorkspace(t)
	appFile := filepath.Join(dir, "applications", "tracking.yaml")
	change := aiassist.GeneratedChange{Kind: aiassist.KindUpdateApplication, TargetAppID: app, ListEdit: &aiassist.GeneratedListEdit{Item: "nav_listing", AddActions: []string{"close"}}}
	content, _ := json.Marshal(aiassist.Reply{Message: "A Close button.", Change: &change})
	ctx := data.WithWorkspaceScope(context.Background(), s.wsID)
	session, err := s.store.CreateAISession(ctx, s.wsID, s.actorID, aiassist.KindUpdateApplication)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.store.AppendAISessionTurn(ctx, session.ID, "model", string(content))
	_ = s.store.UpdateAISessionStatus(ctx, s.wsID, session.ID, data.AISessionStatusGenerated)
	before, _ := os.ReadFile(appFile)
	review := s.getAs(t, "/new-application/"+session.ID+"/review").Body.String()
	for _, want := range []string{`a &#34;Close&#34; button on each row, for whoever may edit a`, "where Stage is Open", "transition: trn_close"} {
		if !strings.Contains(review, want) {
			t.Errorf("the review does not say %q:\n%s", want, review)
		}
	}
	if now, _ := os.ReadFile(appFile); string(now) != string(before) {
		t.Fatal("the review wrote the page")
	}
	if pub := s.postTo(t, "/new-application/"+session.ID+"/publish", url.Values{}); pub.Code != http.StatusSeeOther {
		t.Fatalf("publishing: %d %s", pub.Code, pub.Body.String())
	}
	b, _ := os.ReadFile(appFile)
	if !strings.Contains(string(b), "binding: { write: transition, transition: trn_close }") || strings.Contains(string(b), "roles:") {
		t.Errorf("the button is not on the page as the Machine's edge, or the page names a role:\n%s", b)
	}
}

// The assistant may show a list on another screen: the review says which screen and how many, and shows the Machine's new list and the screen's new Table and link; Publish writes them
// through the builder, and the screen draws the list.
func TestAnAssistantListEditMayShowTheListOnAnotherScreen(t *testing.T) {
	s, app, dir := newOwnListSetup(t, "blistaiplace", "            - { header: Title, field: fld_title, href: record }\n")
	appFile, machineFile := filepath.Join(dir, "applications", "tracking.yaml"), filepath.Join(dir, "document.yaml")
	live, _ := os.ReadFile(appFile)
	writeTestFile(t, appFile, string(live)+"  - id: nav_summary\n    label: Summary\n    title: Summary\n    route: /pages/nav_summary\n    icon: board\n    page:\n      layout: stack\n      gap: default\n      children:\n        - static: caption\n          text: Welcome.\n")
	s.reloadWorkspace(t)
	rows := 2
	change := aiassist.GeneratedChange{Kind: aiassist.KindUpdateApplication, TargetAppID: app, ListEdit: &aiassist.GeneratedListEdit{Item: "nav_listing", PlaceOn: &aiassist.GeneratedPlace{Screen: "summary", Rows: &rows}}}
	content, _ := json.Marshal(aiassist.Reply{Message: "The two newest on Summary.", Change: &change})
	ctx := data.WithWorkspaceScope(context.Background(), s.wsID)
	session, err := s.store.CreateAISession(ctx, s.wsID, s.actorID, aiassist.KindUpdateApplication)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.store.AppendAISessionTurn(ctx, session.ID, "model", string(content))
	_ = s.store.UpdateAISessionStatus(ctx, s.wsID, session.ID, data.AISessionStatusGenerated)
	before, _ := os.ReadFile(appFile)
	review := s.getAs(t, "/new-application/"+session.ID+"/review").Body.String()
	for _, want := range []string{"shown on Summary: its newest 2 records", "ds_listing_list_on_nav_summary"} {
		if !strings.Contains(review, want) {
			t.Errorf("the review does not say %q:\n%s", want, review)
		}
	}
	if now, _ := os.ReadFile(appFile); string(now) != string(before) {
		t.Fatal("the review wrote the page")
	}
	if pub := s.postTo(t, "/new-application/"+session.ID+"/publish", url.Values{}); pub.Code != http.StatusSeeOther {
		t.Fatalf("publishing: %d %s", pub.Code, pub.Body.String())
	}
	if b, _ := os.ReadFile(machineFile); !strings.Contains(string(b), "id: ds_listing_list_on_nav_summary") {
		t.Errorf("the Machine's file lacks the list of its own:\n%s", b)
	}
	if page := s.getAs(t, "/pages/nav_summary"); page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "See all") {
		t.Errorf("the screen does not draw the Table and its link: %d", page.Code)
	}
}

// The assistant may show a figure of a list on another screen: the review says it in words and shows the Dataset and the Metric it writes; Publish writes them through the builder, and
// the screen draws the number of the records that meet the list's own condition.
func TestAnAssistantListEditMayShowAFigureOnAnotherScreen(t *testing.T) {
	s, app, dir := newOwnListSetup(t, "blistaifig", "            - { header: Title, field: fld_title, href: record }\n")
	appFile := filepath.Join(dir, "applications", "tracking.yaml")
	live, _ := os.ReadFile(appFile)
	writeTestFile(t, appFile, string(live)+"  - id: nav_summary\n    label: Summary\n    title: Summary\n    route: /pages/nav_summary\n    icon: board\n    page:\n      layout: stack\n      gap: default\n      children:\n        - static: caption\n          text: Welcome.\n")
	s.reloadWorkspace(t)
	change := aiassist.GeneratedChange{Kind: aiassist.KindUpdateApplication, TargetAppID: app, ListEdit: &aiassist.GeneratedListEdit{Item: "nav_listing", ShowFigure: &aiassist.GeneratedFigure{Screen: "summary", Label: "Not closed"}}}
	content, _ := json.Marshal(aiassist.Reply{Message: "How many are not closed, on Summary.", Change: &change})
	ctx := data.WithWorkspaceScope(context.Background(), s.wsID)
	session, err := s.store.CreateAISession(ctx, s.wsID, s.actorID, aiassist.KindUpdateApplication)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.store.AppendAISessionTurn(ctx, session.ID, "model", string(content))
	_ = s.store.UpdateAISessionStatus(ctx, s.wsID, session.ID, data.AISessionStatusGenerated)
	before, _ := os.ReadFile(appFile)
	review := s.getAs(t, "/new-application/"+session.ID+"/review").Body.String()
	for _, want := range []string{"a figure shown on Summary: how many records it holds", "ds_listing_list_figure_on_nav_summary", "component: Metric"} {
		if !strings.Contains(review, want) {
			t.Errorf("the review does not say %q:\n%s", want, review)
		}
	}
	if now, _ := os.ReadFile(appFile); string(now) != string(before) {
		t.Fatal("the review wrote the page")
	}
	if pub := s.postTo(t, "/new-application/"+session.ID+"/publish", url.Values{}); pub.Code != http.StatusSeeOther {
		t.Fatalf("publishing: %d %s", pub.Code, pub.Body.String())
	}
	for _, stage := range []string{"Open", "Closed", "Closed"} {
		rec, err := s.store.CreateRecord(ctx, "mch_document", map[string]any{"fld_title": "AiFig-" + stage, "fld_stage": stage})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.store.DeleteRecord(ctx, "mch_document", rec.ID) })
	}
	if page := s.getAs(t, "/pages/nav_summary"); !regexp.MustCompile(`>\s*1\s*</div><div[^>]*>Not closed<`).MatchString(page.Body.String()) {
		t.Errorf("the screen does not draw 1 (the two Closed are not counted): %d", page.Code)
	}
}

// The assistant gives a list a search box and chips: the review says so in words and shows the files' diff, nothing is written until Publish, and then the screen searches.
func TestAnAssistantListEditMayGiveAListControls(t *testing.T) {
	s, app, dir := newOwnListSetup(t, "blistaictl", "            - { header: Title, field: fld_title, href: record }\n")
	appFile := filepath.Join(dir, "applications", "tracking.yaml")
	change := aiassist.GeneratedChange{Kind: aiassist.KindUpdateApplication, TargetAppID: app, ListEdit: &aiassist.GeneratedListEdit{Item: "nav_listing", Controls: &aiassist.GeneratedControls{FilterBy: "Stage", SearchIn: []string{"Title"}}}}
	content, _ := json.Marshal(aiassist.Reply{Message: "Chips by Stage and a search by title.", Change: &change})
	ctx := data.WithWorkspaceScope(context.Background(), s.wsID)
	session, err := s.store.CreateAISession(ctx, s.wsID, s.actorID, aiassist.KindUpdateApplication)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.store.AppendAISessionTurn(ctx, session.ID, "model", string(content))
	_ = s.store.UpdateAISessionStatus(ctx, s.wsID, session.ID, data.AISessionStatusGenerated)
	before, _ := os.ReadFile(appFile)
	review := s.getAs(t, "/new-application/"+session.ID+"/review").Body.String()
	for _, want := range []string{"filter chips by Stage", "a search box over Title", "ds_listing_list_filter", "component: SearchBox"} {
		if !strings.Contains(review, want) {
			t.Errorf("the review does not say %q:\n%s", want, review)
		}
	}
	if now, _ := os.ReadFile(appFile); string(now) != string(before) {
		t.Fatal("the review wrote the page")
	}
	if pub := s.postTo(t, "/new-application/"+session.ID+"/publish", url.Values{}); pub.Code != http.StatusSeeOther {
		t.Fatalf("publishing: %d %s", pub.Code, pub.Body.String())
	}
	for _, title := range []string{"AiCtl-Alpha", "AiCtl-Beta"} {
		rec, err := s.store.CreateRecord(ctx, "mch_document", map[string]any{"fld_title": title, "fld_stage": "Open"})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.store.DeleteRecord(ctx, "mch_document", rec.ID) })
	}
	if page := s.getAs(t, "/pages/nav_listing?q=ctl-alp").Body.String(); !strings.Contains(page, "AiCtl-Alpha") || strings.Contains(page, "AiCtl-Beta") {
		t.Errorf("the screen does not search:\n%s", page)
	}
}
