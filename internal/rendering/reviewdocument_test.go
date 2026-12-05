package rendering

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"menata.app/internal/data"
	"menata.app/internal/domain"
)

// renderDecisionBar renders reviewDecisionBar alone -- the piece Fase 6b moved off the generic
// record-detail page -- so the two halves of that move can be asserted independently of the whole
// page's chrome.
func renderDecisionBar(t *testing.T, v ReviewView) string {
	t.Helper()
	var buf bytes.Buffer
	// The decide form's target names the step Machine by the role its Application cast it in
	// (2026-09-28), so this render needs a Workspace on ctx the way a real request has one.
	ctx := approvalWorkspaceCtx(stepMachineBound(&domain.Machine{ID: "mch_approval_step", Name: "Approval Step"}))
	if err := reviewDecisionBar(v).Render(ctx, &buf); err != nil {
		t.Fatalf("Render() error = %v", err)
	}
	return buf.String()
}

// TestReviewDecisionBar_offersApproveRejectOnlyWhenCanDecide is one half of the Fase 6b move. The
// other half is TestRecordDetailView_noLongerCarriesTheDecisionBar below; together they say the
// bar exists in exactly one place, which is the whole point of giving board 10 its own screen
// rather than leaving two renderings of the same decision to diverge.
func TestReviewDecisionBar_offersApproveRejectOnlyWhenCanDecide(t *testing.T) {
	html := renderDecisionBar(t, ReviewView{StepID: "stp_1", Decision: "pending", CanDecide: true, HasSignature: true})
	if !strings.Contains(html, `value="approved"`) || !strings.Contains(html, `value="rejected"`) {
		t.Error("a viewer who may decide gets both buttons")
	}
	if !strings.Contains(html, "/machines/mch_approval_step/records/stp_1/decide") {
		t.Error("the form must post to this step's own decide route")
	}

	html = renderDecisionBar(t, ReviewView{StepID: "stp_1", Decision: "pending", CanDecide: false})
	if strings.Contains(html, `value="approved"`) {
		t.Error("a viewer who may not decide must not be offered Approve -- the server refuses it anyway, so offering it would only lie")
	}
	if !strings.Contains(html, "Awaiting") {
		t.Error("a pending step someone else holds says who it waits on, rather than rendering nothing")
	}

	// A decided step shows what was decided instead of offering it again.
	html = renderDecisionBar(t, ReviewView{StepID: "stp_1", Decision: "approved", CanDecide: false})
	if strings.Contains(html, `value="approved"`) || !strings.Contains(html, "approved") {
		t.Error("a decided step shows its decision, not the buttons")
	}
}

// The signature canvas appears only when the viewer has nothing on file. Both arms matter: with a
// saved signature Approve must submit directly, and without one it must open the dialog instead --
// the render-time half of a gate whose write-time half is decideStep's own applyApprovalSignature.
func TestReviewDecisionBar_opensTheSignatureModalOnlyWithoutOneOnFile(t *testing.T) {
	withSig := renderDecisionBar(t, ReviewView{StepID: "stp_1", Decision: "pending", CanDecide: true, HasSignature: true})
	if strings.Contains(withSig, "sig-approve-trigger") {
		t.Error("a viewer with a saved signature submits Approve directly")
	}

	withoutSig := renderDecisionBar(t, ReviewView{StepID: "stp_1", Decision: "pending", CanDecide: true, HasSignature: false})
	if !strings.Contains(withoutSig, "sig-approve-trigger") || !strings.Contains(withoutSig, "sig-modal-stp_1") {
		t.Error("a viewer with no signature on file must be sent to the canvas dialog first")
	}
}

// TestRecordDetailView_noLongerCarriesTheDecisionBar is the regression half of the move.
//
// Until Fase 6b an Approval Step's Approve/Reject bar lived on the *generic* record-detail page
// every Machine shares, which is what put detail.templ in internal/conformance's projection
// ratchet: it read fld_decision straight off the record. A later change that re-adds a decide
// control here would silently recreate two renderings of one decision and put that entry back, so
// this asserts the link is what an Approval Step's detail page offers now.
func TestRecordDetailView_noLongerCarriesTheDecisionBar(t *testing.T) {
	// The workflow binding, not the id: action.IsStep asks which engine this Machine's Application
	// declared and which role it gave this Machine (domain.Workflow, 2026-09-28), so a fixture
	// naming only mch_approval_step is any Workspace's Machine of that name, not an approval step.
	m := &domain.Machine{
		ID:             "mch_approval_step",
		ApplicationID:  "app_document_approval",
		WorkflowEngine: domain.WorkflowEngineDocumentApproval,
		WorkflowRole:   domain.WorkflowRoleStep,
		Name:           "Approval Step",
		Fields:         []domain.Field{{ID: "fld_sequence", Name: "Sequence", Type: domain.FieldTypeNumber}},
	}
	r := &data.Record{ID: "stp_1", Values: map[string]any{"fld_sequence": float64(1)}}

	var buf bytes.Buffer
	if err := RecordDetailView(m, r, nil, nil, nil, domain.Actor{ID: "usr_ana"}, nil, RecordExtras{}, time.Now()).Render(context.Background(), &buf); err != nil {
		t.Fatalf("Render() error = %v", err)
	}
	html := buf.String()
	if strings.Contains(html, `name="decision"`) {
		t.Error("the generic detail page must not render a decide control; board 10's own screen does")
	}
	if !strings.Contains(html, "/machines/mch_approval_step/records/stp_1/review") {
		t.Error("it must link to the review screen instead, so the page is not a dead end")
	}
}

// TestReviewDocumentPage_rendersEndToEnd is a smoke test for the whole board, not one panel: it
// catches a zero SignaturePage, an empty Steps slice or a missing nav fixture panicking at render time,
// which the per-component tests above cannot. It asserts the elements a reviewer actually needs to
// see rather than exact markup, so restyling the board does not break it.
func TestReviewDocumentPage_rendersEndToEnd(t *testing.T) {
	ctx := WithCurrentWorkspace(context.Background(), domain.Workspace{Navigation: []domain.NavigationItem{
		{ID: "nav_home", Label: "Home", Route: "/home"},
		{ID: "nav_approval_inbox", Label: "Approval Inbox", Route: "/approval-inbox"},
	}}, "Test Workspace", false)

	v := ReviewView{
		StepID: "stp_2", DocumentID: "doc_1",
		Reference: "DOC-0091", Title: "Vendor Contract Q3", DocumentType: "Kontrak",
		Status: "in_review", SubmittedBy: "Budi Santoso", SubmittedAt: "6 Sep 2026",
		FileName: "vendor-contract-q3.pdf", FileHref: "/uploads/k__vendor-contract-q3.pdf",
		PDFPages: 6,
		Steps: []StepApprover{
			{Name: "Rina Nur", Initials: "RN", State: "done", Label: "Finance Review", Decided: "10:42"},
			{Name: "Ana Putri", Initials: "AP", State: "current", Label: "Legal Review", IsYou: true},
			{Name: "Maya Puspita", Initials: "MP", State: "waiting", Label: "Director"},
		},
		StepLabel: "Legal Review", Decision: "pending",
		SLALabel: "OVERDUE", SLAOverdue: true, CanDecide: true, HasSignature: true,
		SignaturePage:        6,
		SignaturePreviewHref: "/machines/mch_document/records/doc_1/pdf-preview?page=6",
		SignatureBoxes: []ReviewSignatureBox{
			{Index: 1, Label: "Rina Nur", Kind: "signed", ImageHref: "/uploads/mch_approval_step/fld_signature_image/k__sig.png", X: 20, Y: 84, Width: 20},
			{Index: 2, Label: "Ana Putri (You)", Kind: "yours", X: 50, Y: 84, Width: 20},
			{Index: 3, Label: "Maya Puspita", Kind: "waiting", X: 80, Y: 84, Width: 20},
		},
		SignatureSignedCount: 1, SignatureStepCount: 3,
		AllPositionsHref: "/machines/mch_document/records/doc_1/signature-placement?page=6",
	}

	var buf bytes.Buffer
	if err := ReviewDocumentPage(v, "Example Studio", Viewer{Initials: "AP"}, "").Render(ctx, &buf); err != nil {
		t.Fatalf("Render() error = %v", err)
	}
	html := buf.String()
	for _, want := range []string{
		"DOC-0091", "Vendor Contract Q3", "Budi Santoso", // who and what
		"Finance Review", "Legal Review", "Director", // step names, not assignee names
		"Rina Nur · Approved · 10:42",                   // the sub-line carries the person
		">You<",                                         // the viewer's own row is badged
		"vendor-contract-q3.pdf", "6 pages", "download", // the file card
		"pdf-preview?page=6",             // the signature panel draws the real page
		"1 of 3 signed",                  // the panel's own signed-count badge
		"Ana Putri (You)",                // the viewer's own box is labelled
		"See all positions",              // the link to board 09's own full list
		"fld_signature_image/k__sig.png", // a signed box with an image renders the actual capture
		"OVERDUE", `value="approved"`,    // the footer
		"/approval-inbox", // back to the inbox, via routeByID
	} {
		if !strings.Contains(html, want) {
			t.Errorf("rendered page is missing %q", want)
		}
	}

	// No step has placed a marker at all: the panel renders the prompt instead of an <img> with an
	// empty src.
	v.SignaturePage = 0
	v.SignatureBoxes = nil
	buf.Reset()
	if err := ReviewDocumentPage(v, "Example Studio", Viewer{Initials: "AP"}, "").Render(ctx, &buf); err != nil {
		t.Fatalf("Render() with no signature page error = %v", err)
	}
	if !strings.Contains(buf.String(), "No signature position has been placed") {
		t.Error("a reviewer must be told nobody has placed one yet, not shown an empty preview")
	}
}

// A signed marker with no captured image draws a check mark whose stroke is the marker's own ink (mark-good, emerald-600),
// not a hex of another green (gap plan K-09, 2026-10-15: the audit found stroke="#16a34a", which no colour gate reads).
func TestReviewSignatureBox_signedCheckMarkDrawsInMarkGood(t *testing.T) {
	var buf bytes.Buffer
	if err := reviewSignatureBox(ReviewSignatureBox{Index: 1, Label: "Rina Nur", Kind: "signed", X: 20, Y: 84, Width: 20}).Render(context.Background(), &buf); err != nil {
		t.Fatalf("Render() error = %v", err)
	}
	got := buf.String()
	if !strings.Contains(got, `class="text-emerald-600"`) || !strings.Contains(got, `stroke="currentColor"`) || strings.Contains(got, "#16a34a") {
		t.Errorf("the check mark is not drawn in mark-good through currentColor: %s", got)
	}
}
