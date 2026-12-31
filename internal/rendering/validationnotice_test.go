package rendering

import (
	"bytes"
	"context"
	"menata.app/internal/domain"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A form the browser holds back for an empty required control sends no request, so neither the refusal notice nor the
// server can say why. The shell says it, on every page, from the one place that already shows a refused write -- the
// Example Studio contract read from a document sat unsaveable and silent because the reader left a required date empty.
func TestShellSaysWhyAFormWasHeldBackForARequiredField(t *testing.T) {
	html := renderLeaveGuardShell(t, "admin", "/switch-workspace")
	for _, want := range []string{`htmx:validation:halted`, `required field`, `scrollIntoView`} {
		if !strings.Contains(html, want) {
			t.Errorf("the shell does not carry %q: a form held back for an empty required field would stay silent", want)
		}
	}
}

// A control under a column header has no visible label of its own: it carries a hidden one, so a screen reader still hears
// which cell it is -- and one with no `label` draws none.
func TestFormInputUnderAColumnHeaderCarriesAHiddenLabel(t *testing.T) {
	var with, without bytes.Buffer
	if err := formInput("c1", "rows.0.0.fld_gross", "number", "", "54", "Instalments 1 · Gross", false, false, false).Render(context.Background(), &with); err != nil {
		t.Fatal(err)
	}
	if err := formInput("c1", "rows.0.0.fld_gross", "number", "", "54", "", false, false, false).Render(context.Background(), &without); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(with.String(), `<label for="c1" class="sr-only">Instalments 1 · Gross</label>`) {
		t.Errorf("no hidden label: %s", with.String())
	}
	if strings.Contains(without.String(), "<label") {
		t.Errorf("a control with no label drew one: %s", without.String())
	}
}

// A money control carries the Workspace's marks for the shell's script (grouping as it is typed, two decimals, the plain
// decimal sent); a plain number stays a number control.
func TestMoneyControlCarriesTheWorkspacesMarks(t *testing.T) {
	render := func(nf domain.NumberFormat, money bool) string {
		ctx := WithCurrentWorkspace(context.Background(), domain.Workspace{Number: nf}, "W", false)
		var buf bytes.Buffer
		if err := formInput("c1", "fld_gross", "number", "", "54000000", "", false, false, money).Render(ctx, &buf); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}
	if got := render(domain.NumberFormatInternational, true); !strings.Contains(got, `data-money`) || !strings.Contains(got, `data-thousands=","`) || !strings.Contains(got, `data-decimal="."`) || !strings.Contains(got, `value="54000000"`) {
		t.Errorf("international money control: %s", got)
	}
	if got := render(domain.NumberFormatIndonesian, true); !strings.Contains(got, `data-thousands="."`) || !strings.Contains(got, `data-decimal=","`) {
		t.Errorf("indonesian money control: %s", got)
	}
	if got := render(domain.NumberFormat{}, true); !strings.Contains(got, `data-thousands=","`) {
		t.Errorf("a Workspace that declares nothing must read international: %s", got)
	}
	if got := render(domain.NumberFormatIndonesian, false); strings.Contains(got, "data-money") || !strings.Contains(got, `type="number"`) {
		t.Errorf("a plain number became a money control: %s", got)
	}
}

// The money control's script lives in the shell and its markup in controls.templ, and nowhere else.
func TestTheMoneyControlIsHandledByTheShellAlone(t *testing.T) {
	files, _ := filepath.Glob("*.templ")
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(src), "data-money") && f != "controls.templ" && f != "appshell.templ" {
			t.Errorf("%s handles the money control: its script belongs in the shell, and its markup in controls.templ", f)
		}
	}
}

// The top bar's content and the page share one column (pageColumnClasses): the bar's rows and <main> all carry it, so on a wide
// screen the bar's left edge is the page's left edge. Inside an Application there are three: the bar's top row, its menu row and
// the page.
func TestTopBarAndPageShareOneColumn(t *testing.T) {
	items := []domain.NavigationItem{{ID: "nav_home", Label: "Home", Route: "/home"}, {ID: "nav_one", Label: "One", Route: "/one"}, {ID: "nav_two", Label: "Two", Route: "/two"}}
	app := domain.Application{ID: "app_x", Name: "Docs", Navigation: items, AllNavigation: items}
	ctx := WithCurrentWorkspace(context.Background(), domain.Workspace{Navigation: items}, "W", false)
	ctx = WithCurrentApplication(ctx, app)
	ctx = WithCurrentPath(ctx, "/one", "")
	var buf bytes.Buffer
	if err := appShell("T", "W", Viewer{Initials: "AN"}, "/s").Render(ctx, &buf); err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(buf.String(), "mx-auto w-full max-w-[1180px] px-4 sm:px-6"); got != 3 {
		t.Errorf("the bar's two rows and the page share the column %d times, want 3", got)
	}
	// The bar's rule and background still run edge to edge: they are on the <header>, not in the column.
	if !strings.Contains(buf.String(), `<header class="sticky top-0 z-40 flex flex-col border-b`) {
		t.Error("the header lost its full-width bar")
	}
}
