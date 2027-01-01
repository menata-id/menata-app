package rendering

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/a-h/templ"

	"menata.app/internal/domain"
	"menata.app/internal/ir"
)

func renderPopover(t *testing.T, ctx context.Context, label, title string, tr domain.PopoverTrigger, al domain.PopoverAlign, d domain.PopoverDensity, body string) string {
	t.Helper()
	var buf bytes.Buffer
	inner := templ.ComponentFunc(func(_ context.Context, w io.Writer) error { _, err := w.Write([]byte(body)); return err })
	if err := popover(label, title, tr, al, d).Render(templ.WithChildren(ctx, inner), &buf); err != nil {
		t.Fatalf("Render() error = %v", err)
	}
	return buf.String()
}

// A menu is a native popover under its trigger and a form is a modal dialog opened by `command`: the browser closes each,
// so neither carries a script hook of ours.
func TestPopover_isThePlatformsMenuAndDialog(t *testing.T) {
	menu := renderPopover(t, context.Background(), "⋯", "Card actions", domain.PopoverTriggerSecondary, domain.PopoverAlignStart, domain.PopoverDensityCompact, "ROWS")
	for _, want := range []string{`popovertarget="pop-`, ` popover data-menu-panel`, `sm:left-[anchor(left)]`, `aria-label="Card actions"`, `>ROWS</div>`} {
		if !strings.Contains(menu, want) {
			t.Errorf("the menu does not carry %q: %s", want, menu)
		}
	}
	got := renderPopover(t, context.Background(), "New task", "", domain.PopoverTriggerFilled, domain.PopoverAlignEnd, domain.PopoverDensityRegular, "FORM")
	for _, want := range []string{`command="show-modal" commandfor="pop-`, `<dialog id="pop-`, `aria-label="New task"`, `command="close"`,
		`class="min-h-0 overflow-y-auto p-4">FORM</div>`, `backdrop:bg-scrim`, `sm:inset-0 sm:m-auto sm:h-fit`, `open:flex`} {
		if !strings.Contains(got, want) {
			t.Errorf("the dialog does not carry %q: %s", want, got)
		}
	}
	// ...and no tap outside closes it: neither a light dismiss nor a handler of its own.
	if strings.Contains(got, ` popover`) || strings.Contains(got, "closedby") || strings.Contains(got, "onclick") {
		t.Errorf("a dialog must close only on purpose: %s", got)
	}
}

// Two popovers on one page each name their own panel.
func TestPopover_eachHasItsOwnPanel(t *testing.T) {
	a := renderPopover(t, context.Background(), "A", "", domain.PopoverTriggerSecondary, domain.PopoverAlignStart, domain.PopoverDensityCompact, "")
	b := renderPopover(t, context.Background(), "A", "", domain.PopoverTriggerSecondary, domain.PopoverAlignStart, domain.PopoverDensityCompact, "")
	if a == b {
		t.Errorf("two popovers draw the same ids: %s", a)
	}
}

// R9: the trigger, the corner, the edge, the fill and the room follow the Workspace's theme, and the label escapes.
func TestPopover_followsTheTheme(t *testing.T) {
	th := domain.DefaultTheme()
	th.Radius[domain.RadiusSurface] = domain.RadiusStepFull
	th.Border[domain.BorderSurface] = domain.BorderDefined
	th.Background[domain.BackgroundRaised] = "#fffdf5"
	th.Gap[domain.GapMicro] = domain.GapAmountThree
	ctx := WithCurrentWorkspace(context.Background(), domain.Workspace{Slug: "m", Theme: th}, "m", false)
	got := resolveColourRoles(t, ctx, renderPopover(t, ctx, `a <b>`, "", domain.PopoverTriggerSecondary, domain.PopoverAlignStart, domain.PopoverDensityCompact, ""))
	for _, want := range []string{"rounded-full", "border-slate-300", "bg-[#fffdf5]", "gap-3", ">a &lt;b&gt;</button>"} {
		if !strings.Contains(got, want) {
			t.Errorf("a declared theme did not move the popover (%q missing): %s", want, got)
		}
	}
}

// A declared page reaches the Component through `uiNode`, and its children land in the panel.
func TestPopover_isDrawnWhenAPageDeclaresItWithItsBody(t *testing.T) {
	var buf bytes.Buffer
	n := ir.UINode{Kind: ir.NodeComponent, Type: string(domain.ComponentPopover),
		Props:    map[string]string{"label": "More", "trigger": "secondary", "align": "end", "density": "compact"},
		Children: []ir.UINode{{Kind: ir.NodeStatic, Type: string(domain.StaticMessage), Props: map[string]string{"text": "Inside."}}}}
	if err := uiNode(n).Render(context.Background(), &buf); err != nil {
		t.Fatalf("Render() error = %v", err)
	}
	got := buf.String()
	for _, want := range []string{` popover data-menu-panel`, ">More</button>", "sm:right-[anchor(right)]"} {
		if !strings.Contains(got, want) {
			t.Errorf("the declared popover lacks %q: %s", want, got)
		}
	}
	if strings.Index(got, "Inside.") < strings.Index(got, "data-menu-panel") {
		t.Errorf("the declared popover's body is not in its panel: %s", got)
	}
}

// formLabelClasses is one look for every label that wraps its control inside a floating form (K-17).
func TestFormLabelClasses_followTheTheme(t *testing.T) {
	if got := resolveColourRoles(t, context.Background(), formLabelClasses(context.Background())); got != "flex flex-col gap-1 text-xs font-medium text-slate-700" {
		t.Errorf("default look = %q", got)
	}
	th := domain.DefaultTheme()
	th.Text[domain.RoleMeta] = domain.TextMedium
	th.Weight[domain.WeightEmphasis] = domain.WeightStepNormal
	th.Gap[domain.GapMicro] = domain.GapAmountThree
	ctx := WithCurrentWorkspace(context.Background(), domain.Workspace{Slug: "m", Theme: th}, "m", false)
	got := resolveColourRoles(t, ctx, formLabelClasses(ctx))
	for _, want := range []string{"text-base", "font-normal", "gap-3"} {
		if !strings.Contains(got, want) {
			t.Errorf("a declared theme did not move the label (%q missing): %s", want, got)
		}
	}
}

// A menu's panel is `fixed`, so the scrolling box of a table cannot cut it, and below `sm` it gets offsets of its own: a gutter in from
// each side at the foot of the screen, wherever its trigger sits. Anchored to the trigger it ran off the left edge of a phone and was cut
// by the table it opened from (the Categories screen).
func TestPopover_isFixedToTheViewportOnAPhone(t *testing.T) {
	for _, al := range []domain.PopoverAlign{domain.PopoverAlignStart, domain.PopoverAlignEnd} {
		got := renderPopover(t, context.Background(), "...", "Actions", domain.PopoverTriggerSecondary, al, domain.PopoverDensityCompact, "ROWS")
		for _, want := range []string{`class="fixed `, "max-sm:inset-x-4", "max-sm:bottom-4", "max-sm:max-h-96", "backdrop:bg-scrim"} {
			if !strings.Contains(got, want) {
				t.Errorf("align %s: the panel does not carry %q: %s", al, want, got)
			}
		}
		// Any translate (even a zero one) makes the panel the containing block of a fixed dialog opened from inside it, and cuts that
		// dialog to the menu's box (New project in the Switch project menu, on a phone).
		if strings.Contains(got, "max-sm:translate-x-") {
			t.Errorf("align %s: the panel carries a translate below sm, which cuts a dialog nested in it: %s", al, got)
		}
	}
}

// A Form inside a dialog draws Cancel beside its submit, in a row pinned under the scrolling body; a Form elsewhere is the submit alone.
func TestForm_drawsCancelAndPinsItsRowOnlyInsideADialog(t *testing.T) {
	render := func(ctx context.Context) string {
		var buf bytes.Buffer
		if err := form("Save", "/x", "", false, "", "").Render(templ.WithChildren(ctx, templ.Raw("<i>controls</i>")), &buf); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}
	inside := render(withPopover(context.Background(), "pop-x"))
	for _, want := range []string{`command="close" commandfor="pop-x" aria-label="Cancel"`, ">Cancel</button>", "sticky -bottom-4", ">Save</button>"} {
		if !strings.Contains(inside, want) {
			t.Errorf("a Form in a dialog does not carry %q: %s", want, inside)
		}
	}
	if strings.Index(inside, ">Cancel</button>") > strings.Index(inside, ">Save</button>") {
		t.Errorf("Cancel must come before the submit: %s", inside)
	}
	if outside := render(context.Background()); strings.Contains(outside, "Cancel") || strings.Contains(outside, "sticky") {
		t.Errorf("a Form outside a dialog drew a Cancel or pinned its row: %s", outside)
	}
}

// The dialog hands its body the knowledge that it is inside one: a Form drawn in the slot gets its Cancel.
func TestPopover_dialogBodyKnowsItIsInsideADialog(t *testing.T) {
	var buf bytes.Buffer
	n := ir.UINode{Kind: ir.NodeComponent, Type: string(domain.ComponentPopover),
		Props: map[string]string{"label": "Edit", "trigger": "secondary", "align": "end", "density": "regular"},
		Children: []ir.UINode{{Kind: ir.NodeComponent, Type: string(domain.ComponentForm), Props: map[string]string{"submit": "Save", "action": "/x"},
			Children: []ir.UINode{{Kind: ir.NodeStatic, Type: string(domain.StaticMessage), Props: map[string]string{"text": "Inside."}}}}}}
	if err := uiNode(n).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	if got := buf.String(); strings.Count(got, `command="close"`) != 2 {
		t.Errorf("want the close mark and the form's Cancel (2 hooks), got %d: %s", strings.Count(got, "data-popover-close"), got)
	}
}

// `trigger: pill` is the trigger's words in a small outlined pill with a chevron after them -- the shared header's "Switch project" -- and
// not a button's height: it is the quieter of the two outlined looks.
func TestPopover_pillTriggerIsWordsAndAChevronInASmallOutline(t *testing.T) {
	got := renderPopover(t, context.Background(), "Switch project", "Switch project", domain.PopoverTriggerPill, domain.PopoverAlignStart, domain.PopoverDensityCompact, "BODY")
	summary := got[strings.Index(got, "<button"):strings.Index(got, "</button>")]
	for _, want := range []string{"Switch project", "<svg", "rounded-full", "border", "inline-flex"} {
		if !strings.Contains(summary, want) {
			t.Errorf("the pill trigger lacks %q:\n%s", want, summary)
		}
	}
	if strings.Contains(summary, "h-9") {
		t.Errorf("a pill is not a button's height:\n%s", summary)
	}
}

// `trigger: link` is the trigger's words as a small accent link: no outline, no fill, no chevron -- "+ New list" beside a section's title, a
// row's "Rename".
func TestPopover_linkTriggerIsWordsInTheAccentWithNoOutline(t *testing.T) {
	got := renderPopover(t, context.Background(), "+ New list", "New list", domain.PopoverTriggerLink, domain.PopoverAlignEnd, domain.PopoverDensityRegular, "BODY")
	summary := got[strings.Index(got, "<button"):strings.Index(got, "</button>")]
	if !strings.Contains(summary, "+ New list") || !strings.Contains(summary, "text-accent") {
		t.Errorf("the link trigger lacks its words or the accent:\n%s", summary)
	}
	for _, absent := range []string{"<svg", "border", "rounded"} {
		if strings.Contains(summary, absent) {
			t.Errorf("a link trigger draws %q:\n%s", absent, summary)
		}
	}
}
