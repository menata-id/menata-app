package rendering

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"menata.app/internal/aiassist"
	"menata.app/internal/domain"
)

// TestNewApplicationReviewPage_draftBadgeKeepsItsContentWidth pins the one site of the coloured-chip slice
// whose migration was structural. The hand-written pill carried `w-fit` because its parent is a flex column,
// where a child stretches to full width; `statusBadge` is a Component and takes no arbitrary classes
// (007 §12.3), so the badge sits in a one-child row, which sizes it to its content. The dev data has no draft,
// so the screen cannot be diffed and this is the only check.
func TestNewApplicationReviewPage_draftBadgeKeepsItsContentWidth(t *testing.T) {
	ctx := WithCurrentWorkspace(context.Background(), domain.Workspace{}, "Test Workspace", false)
	change := aiassist.GeneratedChange{Kind: aiassist.KindNewApplication, Application: &aiassist.GeneratedApplication{Name: "Acme"}}
	var buf bytes.Buffer
	if err := NewApplicationReviewPage(change, aiassist.Plan{}, GeneratedFilesView{}, AccessView{}, RequestReview{}, "s1", "Acme", Viewer{Initials: "AN"}, "").Render(ctx, &buf); err != nil {
		t.Fatalf("Render() error = %v", err)
	}
	html := resolveColourRoles(t, ctx, buf.String())
	i := strings.Index(html, ">Draft<")
	if i < 0 {
		t.Fatal("the review page did not draw its Draft badge")
	}
	before := html[:i]
	row := strings.LastIndex(before, `<div class="flex`)
	if row < 0 || strings.Contains(before[row:], "</div>") || strings.Contains(before[row:], "flex-col") {
		t.Errorf("the Draft badge is not the child of a flex row, so a flex-column parent would stretch it; context: %q", before[max(0, len(before)-200):])
	}
	if !strings.Contains(html[:i+10], "bg-amber-50 text-amber-800") {
		t.Error("the Draft badge does not draw the warn palette")
	}
}

// TestUpdateReview_aRemovalThatNeedsConfirmationCarriesOneCheckboxForThePublishForm: the publish handler answers
// 422 for a removal whose key is not posted as `confirm_remove`, so without this box a Field removal could not be
// published from the UI. The box sits in the plan and belongs to the form in the aside, by id; a removal that needs
// no confirmation, and an add, draw none.
func TestUpdateReview_aRemovalThatNeedsConfirmationCarriesOneCheckboxForThePublishForm(t *testing.T) {
	ctx := WithCurrentWorkspace(context.Background(), domain.Workspace{}, "Test Workspace", false)
	change := aiassist.GeneratedChange{Kind: aiassist.KindUpdateApplication, TargetAppID: "app_x"}
	key := aiassist.RemovalKey("mch_a", "fld_b")
	plan := aiassist.Plan{Items: []aiassist.PlanItem{
		{Op: "add", What: "Field Added"},
		{Op: "remove", What: "Field Gone", Confirm: key},
		{Op: "remove", What: "Option Gone"},
	}}
	var buf bytes.Buffer
	if err := NewApplicationReviewPage(change, plan, GeneratedFilesView{}, AccessView{}, RequestReview{}, "s1", "Acme", Viewer{Initials: "AN"}, "").Render(ctx, &buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	if got := strings.Count(html, `name="confirm_remove"`); got != 1 {
		t.Fatalf("%d confirm_remove checkboxes, want exactly 1 (only the removal that asks)", got)
	}
	if !strings.Contains(html, `value="`+key+`"`) {
		t.Errorf("the checkbox does not carry the plan item's confirmation key %q", key)
	}
	if !strings.Contains(html, `form="`+publishFormID+`"`) || !strings.Contains(html, `<form id="`+publishFormID+`"`) {
		t.Error("the checkbox is not bound to the publish form by id, so it would never be submitted")
	}
}

// TestGeneratedFilesPanel_showsTheWritersDiffOrItsRefusalAndNothingWhenThereIsNoPreview: the panel under a proposal
// is the YAML the writer would put on disk. Added lines are drawn as additions, a change the writer refused shows
// its reason instead of an empty panel, and a process with no preview (no metadata directory) draws no heading at all.
func TestGeneratedFilesPanel_showsTheWritersDiffOrItsRefusalAndNothingWhenThereIsNoPreview(t *testing.T) {
	ctx := WithCurrentWorkspace(context.Background(), domain.Workspace{}, "Test Workspace", false)
	change := aiassist.GeneratedChange{Kind: aiassist.KindNewApplication}
	render := func(v GeneratedFilesView) string {
		var buf bytes.Buffer
		if err := NewApplicationReviewPage(change, aiassist.Plan{}, v, AccessView{}, RequestReview{}, "s1", "Acme", Viewer{Initials: "AN"}, "").Render(ctx, &buf); err != nil {
			t.Fatal(err)
		}
		return resolveColourRoles(t, ctx, buf.String())
	}

	files := render(GeneratedFilesView{Files: []FileDiffView{{Path: "acme/leave.yaml", Changed: true, Diff: "+id: mch_leave\n-id: old\n"}}})
	// Diff lines read the good and bad tones since decision CP6 (they were green-50/800 and red-50/800).
	for _, want := range []string{"The files this would write", "acme/leave.yaml", "bg-emerald-50 px-3 text-emerald-700", "bg-red-50 px-3 text-red-700"} {
		if !strings.Contains(files, want) {
			t.Errorf("the panel is missing %q", want)
		}
	}

	refused := render(GeneratedFilesView{Reason: "machine mch_x is already installed <b>"})
	if !strings.Contains(refused, "could not be previewed") || !strings.Contains(refused, "mch_x is already installed &lt;b&gt;") {
		t.Errorf("a refused change must show its reason, escaped; got no such text")
	}

	if none := render(GeneratedFilesView{}); strings.Contains(none, "The files this would write") {
		t.Error("with no preview the page must not draw an empty files panel")
	}
}

// The review of a new Application with roles asks who else can open it with the Form controls every screen shares: a select of the three
// choices, the role they get, and the members to tick; an Application with no roles is asked nothing, and an update never is.
func TestReviewAsksWhoCanOpenANewApplicationWithRoles(t *testing.T) {
	ctx := WithCurrentWorkspace(context.Background(), domain.Workspace{}, "Test Workspace", false)
	render := func(change aiassist.GeneratedChange, access AccessView) string {
		var buf bytes.Buffer
		if err := NewApplicationReviewPage(change, aiassist.Plan{}, GeneratedFilesView{}, access, RequestReview{}, "s1", "Acme", Viewer{Initials: "AN"}, "").Render(ctx, &buf); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}
	fresh := aiassist.GeneratedChange{Kind: aiassist.KindNewApplication, Application: &aiassist.GeneratedApplication{Name: "Laporan", Roles: []string{"staf", "lihat"}, PublisherRole: "staf"}}
	access := AccessView{Roles: []string{"staf", "lihat"}, DefaultRole: "lihat", People: []AccessPerson{{ID: "usr_1", Label: "Bea"}, {ID: "usr_2", Label: "Cai"}}}

	body := render(fresh, access)
	for _, want := range []string{`name="access"`, `value="only_me"`, `value="some"`, `value="everyone"`, `name="people_role"`, `name="people"`, `value="usr_1"`, `Bea`, `Cai`} {
		if !strings.Contains(body, want) {
			t.Errorf("the review lacks %q", want)
		}
	}
	if !strings.Contains(body, `<option value="lihat" selected>`) {
		t.Error("the role the others start with is not preselected")
	}
	if strings.Contains(render(fresh, AccessView{}), `name="access"`) {
		t.Error("the question is asked of an Application that declares no roles")
	}
	update := aiassist.GeneratedChange{Kind: aiassist.KindUpdateApplication, TargetAppID: "app_x", Application: fresh.Application}
	if strings.Contains(render(update, access), `name="access"`) {
		t.Error("an update asks who can open it")
	}
}

// What Menata cannot build yet is said on both steps, from the same list, and nothing is drawn when the list is empty.
func TestUnsupportedBlockIsOnTheConversationAndTheReview(t *testing.T) {
	ctx := WithCurrentWorkspace(context.Background(), domain.Workspace{}, "Test Workspace", false)
	var conv, review bytes.Buffer
	view := ConversationView{SessionID: "s1", Unsupported: []string{"Half-day leave", "Quota refilled each 1 January"}}
	if err := NewApplicationPage(view, "Acme", Viewer{Initials: "AN"}, "").Render(ctx, &conv); err != nil {
		t.Fatal(err)
	}
	change := aiassist.GeneratedChange{Kind: aiassist.KindNewApplication, Application: &aiassist.GeneratedApplication{Name: "Laporan"}}
	if err := NewApplicationReviewPage(change, aiassist.Plan{}, GeneratedFilesView{}, AccessView{}, RequestReview{Unsupported: view.Unsupported}, "s1", "Acme", Viewer{Initials: "AN"}, "").Render(ctx, &review); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"conversation": conv.String(), "review": review.String()} {
		for _, want := range []string{"What it can&#39;t do yet", "Half-day leave", "Quota refilled each 1 January"} {
			if !strings.Contains(body, want) {
				t.Errorf("the %s lacks %q", name, want)
			}
		}
	}
	var none bytes.Buffer
	if err := NewApplicationPage(ConversationView{SessionID: "s1"}, "Acme", Viewer{Initials: "AN"}, "").Render(ctx, &none); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(none.String(), "What it can&#39;t do yet") {
		t.Error("the block is drawn with nothing to say")
	}
}

// The review of a new Application opens with its screens, names what each holds, folds the rest rather than dropping it, and offers the three
// answers to who can open it as radios with "only me" chosen. An update keeps its plan and shows no screens.
func TestReviewOpensWithTheScreensItBuilt(t *testing.T) {
	ctx := WithCurrentWorkspace(context.Background(), domain.Workspace{}, "Test Workspace", false)
	render := func(change aiassist.GeneratedChange) string {
		var buf bytes.Buffer
		access := AccessView{Roles: []string{"staf", "lihat"}, DefaultRole: "lihat"}
		if err := NewApplicationReviewPage(change, aiassist.Plan{}, GeneratedFilesView{}, access, RequestReview{}, "s1", "Acme", Viewer{Initials: "AN"}, "").Render(ctx, &buf); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}
	fresh := aiassist.GeneratedChange{Kind: aiassist.KindNewApplication, Application: &aiassist.GeneratedApplication{
		Name: "Laporan", Roles: []string{"staf", "lihat"}, PublisherRole: "staf",
		Navigation: []aiassist.GeneratedMenuItem{{Label: "Catat sampah", MachineID: "mch_sampah"}},
		Machines:   []aiassist.GeneratedMachine{{ID: "mch_sampah", Name: "Sampah", Fields: []aiassist.GeneratedField{{ID: "fld_a", Name: "Berat"}, {ID: "fld_b", Name: "Tanggal"}}}},
	}}
	body := render(fresh)
	screens, folded := strings.Index(body, "Screens it built"), strings.Index(body, "More about what was built")
	if screens < 0 || folded < 0 || screens > folded {
		t.Fatalf("screens at %d, folded details at %d -- the screens must come first", screens, folded)
	}
	for _, want := range []string{"Catat sampah", "Sampah: Berat, Tanggal", `type="radio" name="access" value="only_me" checked`, `value="some"`, `value="everyone"`, "Take back"} {
		if !strings.Contains(body, want) {
			t.Errorf("the review lacks %q", want)
		}
	}
	if strings.Contains(body, `value="some" checked`) || strings.Contains(body, `value="everyone" checked`) {
		t.Error("something other than 'only me' is chosen by default")
	}
	update := aiassist.GeneratedChange{Kind: aiassist.KindUpdateApplication, TargetAppID: "app_x", Application: fresh.Application}
	if strings.Contains(render(update), "Screens it built") {
		t.Error("an update lists screens")
	}
}

// The review says of each thing asked for whether it was built, and never "Built" for parts that are not there.
func TestReviewSaysWhatOfTheRequestWasBuilt(t *testing.T) {
	var buf bytes.Buffer
	request := RequestReview{Items: []aiassist.CheckedRequirement{
		{Requirement: aiassist.Requirement{Asked: "a daily date", Status: aiassist.RequirementBuilt}, PartsFound: true},
		{Requirement: aiassist.Requirement{Asked: "a streak", Status: aiassist.RequirementBuilt}},
		{Requirement: aiassist.Requirement{Asked: "holidays", Status: aiassist.RequirementMissing}},
	}}
	change := aiassist.GeneratedChange{Kind: aiassist.KindNewApplication, Application: &aiassist.GeneratedApplication{Name: "Health"}}
	ctx := context.Background()
	if err := NewApplicationReviewPage(change, aiassist.Plan{}, GeneratedFilesView{}, AccessView{}, request, "s1", "Acme", Viewer{Initials: "AN"}, "").Render(ctx, &buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{"What you asked for", "a daily date", "Built", "Not confirmed", "Not built", "checked only that the parts"} {
		if !strings.Contains(html, want) {
			t.Errorf("review does not say %q", want)
		}
	}
	if n := strings.Count(html, ">Built<") + strings.Count(html, " Built "); n > 1 {
		t.Errorf("%d items say Built, want 1", n)
	}
}
