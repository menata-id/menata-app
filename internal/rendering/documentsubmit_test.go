package rendering

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"menata.app/internal/domain"
)

// submitNavFixture returns a ctx carrying the navigation this page resolves its links through.
// It used to set package state (ConfigureWorkspace) and restore it in a Cleanup; since 2026-09-22
// the installed Workspace is per-request, so a fixture hands back a ctx instead of mutating a
// global -- which also means these tests no longer have to be careful about running in parallel.
func submitNavFixture(t *testing.T) context.Context {
	t.Helper()
	return WithCurrentWorkspace(context.Background(), domain.Workspace{Navigation: []domain.NavigationItem{
		{ID: "nav_home", Label: "Home", Route: "/home"},
		{ID: "nav_approval_inbox", Label: "Approval Inbox", Route: "/approval-inbox"},
		{ID: "nav_new_approval", Label: "New Approval", Route: "/documents/new"},
	}}, "Test Workspace", false)
}

// modeField and documentTypeField are the two mch_document Fields the wizard renders options from.
// Both carry values that are NOT the ones the old hardcoded template used, which is the point: if
// the page ever goes back to retyping "Sequential"/"Parallel" the assertions below stop matching.
func modeField() domain.Field {
	return domain.Field{ID: "fld_mode", Name: "Approval mode", Type: domain.FieldTypeStatus,
		Options: []string{"berurutan", "serentak"}}
}

func documentTypeField() domain.Field {
	return domain.Field{ID: "fld_document_type", Name: "Document Type", Type: domain.FieldTypeStatus,
		Options: []string{"Kontrak", "Tagihan"}}
}

// stepFieldsForTest are the three form input names one approver row writes under. They are
// deliberately NOT mch_approval_step's own ids, for exactly the reason modeField()'s options are not
// the ones the old hardcoded template used: until 2026-09-29 these three attributes were
// action.FieldStep* constants, so a test asserting the real ids passed whether the page read the
// declaration or retyped it. Renamed ids make the assertions below fail if it ever retypes them again.
func stepFieldsForTest() StepFields {
	return StepFields{ApproverType: "fld_kind", Assignee: "fld_petugas", ApproverGroup: "fld_regu"}
}

func renderSubmitPage(t *testing.T) string {
	t.Helper()
	ctx := submitNavFixture(t)
	approvers := RelationOptions{domain.UserMachineID: {{ID: "usr_rina", Label: "Rina Nur"}}}
	groups := GroupOptions{{ID: "grp_legal", Label: "Legal Group"}}

	var buf bytes.Buffer
	c := DocumentSubmitPage(documentTypeField(), modeField(), approvers, groups, stepFieldsForTest(), "Example Studio", Viewer{Initials: "AP"}, "", DraftPrefill{})
	if err := c.Render(ctx, &buf); err != nil {
		t.Fatalf("Render() error = %v", err)
	}
	return buf.String()
}

// The wizard's option lists must come from the Fields it is handed, not from words typed into the
// template. fld_mode was the last place that was untrue -- two hardcoded radios sitting below a
// select that already read metadata -- so this fixture deliberately declares options no template
// would ever guess.
func TestDocumentSubmitPage_optionsComeFromMetadata(t *testing.T) {
	html := renderSubmitPage(t)
	for _, want := range []string{`value="berurutan"`, `value="serentak"`, `value="Kontrak"`, `value="Tagihan"`} {
		if !strings.Contains(html, want) {
			t.Errorf("rendered wizard is missing %s -- an option list was retyped instead of read from its Field", want)
		}
	}
	for _, unwanted := range []string{`value="sequential"`, `value="parallel"`} {
		if strings.Contains(html, unwanted) {
			t.Errorf("rendered wizard still contains the hardcoded %s", unwanted)
		}
	}
}

// Board 08's User/Group toggle is what makes CAP-F24 reachable by a person. Both pickers are in
// the markup at once and the group one starts hidden; the type select swaps them.
func TestDocumentSubmitPage_offersBothApproverKinds(t *testing.T) {
	html := renderSubmitPage(t)
	for _, want := range []string{
		`name="fld_kind"`, `value="User"`, `value="Group"`,
		`name="fld_petugas"`, "Rina Nur",
		`name="fld_regu"`, "grp_legal", "Legal Group",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("rendered approver row is missing %q", want)
		}
	}
	if !strings.Contains(html, "approver-group hidden") {
		t.Error("the group picker must start hidden, so a row defaults to the User arm")
	}
}

// The type picker must be a <select>. A radio pair would submit nothing for an untouched row, and
// because row order IS fld_sequence, a missing element shifts every later row's approver onto the
// wrong step. This asserts the shape rather than the styling, because the styling is not what
// makes it correct.
func TestApproverRow_typePickerAlwaysSubmitsAValue(t *testing.T) {
	var buf bytes.Buffer
	if err := ApproverRow(nil, nil, stepFieldsForTest(), StepPrefill{}).Render(context.Background(), &buf); err != nil {
		t.Fatalf("Render() error = %v", err)
	}
	html := buf.String()
	if strings.Contains(html, `type="radio" name="fld_kind"`) {
		t.Error("the approver-type input must not be a radio group: an unchecked radio submits nothing, which desynchronizes the parallel row slices")
	}
	if !strings.Contains(html, `<select`) || !strings.Contains(html, `name="fld_kind"`) {
		t.Error("the approver-type input must be a select, so every row submits exactly one value")
	}
	// The step number is a CSS counter, not a Go-passed index: rows are reordered client-side.
	if !strings.Contains(html, "counter-increment:approver-step") {
		t.Error("the row number must be a CSS counter -- a number passed from Go goes stale on the first reorder")
	}
}

// The Group arm reads fieldClasses like its User twin (rencana 0.2e, 2026-10-12): it was the one `<select>` in
// the row still carrying the field recipe as a literal, so a Workspace's `theme.border.control` moved the User
// picker and left the Group picker on slate-300. The class arrives from a Go function, which the static field
// ratchet cannot see, so it is pinned here under a moved theme.
func TestApproverRow_groupPickerFollowsTheThemeLikeItsTwin(t *testing.T) {
	th := domain.Theme{
		Radius: map[domain.RadiusRole]domain.RadiusStep{domain.RadiusControl: domain.RadiusStepLarge},
		Border: map[domain.BorderRole]domain.BorderShade{domain.BorderControl: domain.BorderSoft},
	}
	ctx := WithCurrentWorkspace(context.Background(), domain.Workspace{Theme: th}, "WS", false)
	user, group := resolveColourRoles(t, ctx, approverUserClass(ctx, false)), resolveColourRoles(t, ctx, approverGroupClass(ctx, false))
	if strings.TrimPrefix(user, "approver-user") != strings.TrimPrefix(group, "approver-group") {
		t.Errorf("the two approver pickers must share one recipe:\n user  %q\n group %q", user, group)
	}
	if strings.Contains(group, "border-slate-300") || strings.Contains(group, "rounded-md") {
		t.Errorf("a declared theme must move the Group picker too: %q", group)
	}
}
