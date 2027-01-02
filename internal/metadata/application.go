package metadata

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"menata.app/internal/domain"
	"menata.app/internal/experience"
	"menata.app/internal/expression"
	"menata.app/internal/registry"
)

var (
	// workspaceSlugPattern is the manifest's own key: the slug of the Workspace it installs into
	// (metadata/workspaces/<slug>.yaml). Same shape internal/web.slugify produces when a Workspace
	// is created -- lowercase alphanumerics joined by single hyphens -- so a manifest can only
	// name a Workspace that could actually exist.
	workspaceSlugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	applicationIDPattern = regexp.MustCompile(`^app_[a-z][a-z0-9_]*$`)
)

// ValidWorkspaceSlug reports whether slug is one a manifest may name, and therefore one a manifest
// file may be named after. Exported so a writer derives the file name from the same rule the loader
// enforces on its contents.
func ValidWorkspaceSlug(slug string) bool { return workspaceSlugPattern.MatchString(slug) }

// App is a loaded Workspace manifest: the Workspace itself (including every Application declared
// inside it) and every Machine it owns.
//
// Machines are workspace-level and unique by id across the whole Workspace,
// which is why they live here rather than under one Application -- see domain.Workspace.
type App struct {
	Workspace domain.Workspace
	Machines  []*domain.Machine
}

// workspaceDoc is one Workspace's installation manifest: which Workspace it is for, which Machines
// exist there, and which Applications are installed.
//
// Flat rather than nested under a `workspace:` block, which is what it was earlier: that
// block held the Workspace's own id and name, and neither belongs in a file any more (see
// domain.Workspace.Slug). What is left is a single scalar naming the target, so a nesting level
// that once carried four keys would now carry one.
// themeDoc is the `theme:` block. One sub-block per token category; all nine categories are declarable.
type themeDoc struct {
	Radius map[string]string `yaml:"radius"`
	Weight map[string]string `yaml:"weight"`
	Text   map[string]string `yaml:"text"`
	Gap    map[string]string `yaml:"gap"`
	Border map[string]string `yaml:"border"`
	Tone   map[string]string `yaml:"tone"`
	Ink    map[string]string `yaml:"ink"`

	Background map[string]string `yaml:"background"`
	Padding    map[string]string `yaml:"padding"`
}

// resolveTheme turns the declared block into domain.Theme, reporting every unknown role or step rather than
// the first. **Fail closed**: an unrecognised token is a load error, never a silent default -- the same
// posture 007 §9.2 takes for expression context, and the reason a typo here cannot ship as a missing class.
func resolveTheme(doc *themeDoc) (domain.Theme, []string) {
	t := domain.Theme{}
	if doc == nil {
		return t, nil
	}
	var issues []string
	if len(doc.Radius) > 0 {
		t.Radius = map[domain.RadiusRole]domain.RadiusStep{}
		for role, step := range doc.Radius {
			r, s := domain.RadiusRole(role), domain.RadiusStep(step)
			if !domain.KnownRadiusRoles[r] {
				issues = append(issues, fmt.Sprintf("theme.radius: %q is not a radius role this runtime realizes", role))
				continue
			}
			if !domain.KnownRadiusSteps[s] {
				issues = append(issues, fmt.Sprintf("theme.radius.%s: %q is not a radius step this runtime realizes", role, step))
				continue
			}
			t.Radius[r] = s
		}
	}
	if len(doc.Weight) > 0 {
		t.Weight = map[domain.WeightRole]domain.WeightStep{}
		for role, step := range doc.Weight {
			r, w := domain.WeightRole(role), domain.WeightStep(step)
			if !domain.KnownWeightRoles[r] {
				issues = append(issues, fmt.Sprintf("theme.weight: %q is not a weight role this runtime realizes", role))
				continue
			}
			if !domain.KnownWeightSteps[w] {
				issues = append(issues, fmt.Sprintf("theme.weight.%s: %q is not a weight step this runtime realizes", role, step))
				continue
			}
			t.Weight[r] = w
		}
	}
	if len(doc.Text) > 0 {
		t.Text = map[domain.TextRole]domain.TextScale{}
		for role, step := range doc.Text {
			r, x := domain.TextRole(role), domain.TextScale(step)
			if !domain.KnownTextRoles[r] {
				issues = append(issues, fmt.Sprintf("theme.text: %q is not a text role this runtime realizes", role))
				continue
			}
			if !domain.KnownTextScales[x] {
				issues = append(issues, fmt.Sprintf("theme.text.%s: %q is not a text scale this runtime realizes", role, step))
				continue
			}
			t.Text[r] = x
		}
	}
	if len(doc.Gap) > 0 {
		t.Gap = map[domain.Gap]domain.GapAmount{}
		for step, amount := range doc.Gap {
			g, a := domain.Gap(step), domain.GapAmount(amount)
			if !domain.KnownGaps[g] {
				issues = append(issues, fmt.Sprintf("theme.gap: %q is not a spacing step this runtime realizes", step))
				continue
			}
			if !domain.KnownGapAmounts[a] {
				issues = append(issues, fmt.Sprintf("theme.gap.%s: %q is not a spacing amount this runtime realizes", step, amount))
				continue
			}
			t.Gap[g] = a
		}
	}
	if len(doc.Border) > 0 {
		t.Border = map[domain.BorderRole]domain.BorderShade{}
		for role, shade := range doc.Border {
			r, b := domain.BorderRole(role), domain.BorderShade(shade)
			if !domain.KnownBorderRoles[r] {
				issues = append(issues, fmt.Sprintf("theme.border: %q is not a border role this runtime realizes", role))
				continue
			}
			if !domain.KnownBorderShades[b] {
				issues = append(issues, fmt.Sprintf("theme.border.%s: %q is not a border shade this runtime realizes", role, shade))
				continue
			}
			t.Border[r] = b
		}
	}
	if len(doc.Tone) > 0 {
		t.Tone = map[domain.BadgeTone]domain.TonePalette{}
		for tone, palette := range doc.Tone {
			n, pal := domain.BadgeTone(tone), domain.TonePalette(palette)
			if !domain.KnownBadgeTones[n] {
				issues = append(issues, fmt.Sprintf("theme.tone: %q is not a semantic tone this runtime realizes", tone))
				continue
			}
			if !domain.KnownTonePalettes[pal] {
				issues = append(issues, fmt.Sprintf("theme.tone.%s: %q is not a palette this runtime realizes", tone, palette))
				continue
			}
			t.Tone[n] = pal
		}
	}
	if len(doc.Ink) > 0 {
		t.Ink = map[domain.InkRole]domain.InkShade{}
		for role, shade := range doc.Ink {
			r, s := domain.InkRole(role), domain.InkShade(domain.NormalizeColourValue(shade))
			if !domain.KnownInkRoles[r] {
				issues = append(issues, fmt.Sprintf("theme.ink: %q is not a text-colour role this runtime realizes", role))
				continue
			}
			if !domain.KnownInkShades[s] && !domain.IsColourValue(string(s)) {
				hint := ""
				if shade == "" {
					hint = ` -- a colour value must be quoted ("#be123c"), because YAML reads an unquoted # as a comment`
				}
				issues = append(issues, fmt.Sprintf("theme.ink.%s: %q is not a text-colour shade this runtime realizes%s", role, shade, hint))
				continue
			}
			if !domain.InkShadeFits(r, s) {
				issues = append(issues, fmt.Sprintf("theme.ink.%s: %q does not fit this role -- accent takes a hue (blue, indigo, violet, emerald, rose, cyan), the other roles a grey (darkest, dark, medium, light); a colour value (#rrggbb) fits every role but faint", role, shade))
				continue
			}
			t.Ink[r] = s
		}
	}
	if len(doc.Background) > 0 {
		t.Background = map[domain.BackgroundRole]domain.BackgroundShade{}
		for role, shade := range doc.Background {
			r, s := domain.BackgroundRole(role), domain.BackgroundShade(domain.NormalizeColourValue(shade))
			if !domain.KnownBackgroundRoles[r] {
				issues = append(issues, fmt.Sprintf("theme.background: %q is not a surface role this runtime realizes", role))
				continue
			}
			if !domain.KnownBackgroundShades[s] && !domain.IsColourValue(string(s)) {
				hint := ""
				if shade == "" {
					hint = ` -- a colour value must be quoted ("#f8fafc"), because YAML reads an unquoted # as a comment`
				}
				issues = append(issues, fmt.Sprintf("theme.background.%s: %q is not a surface shade or colour value (#rrggbb) this runtime realizes%s", role, shade, hint))
				continue
			}
			t.Background[r] = s
		}
		// The page behind every surface (base) must differ from the surface (raised) and from the selected-row fill
		// (sunken): base is also the hover wash (DS-D11), so base == raised draws no hover and no edge between page and
		// panel, and base == sunken makes a hovered row look selected (review of DS-D11).
		// A colour value is measured rather than compared by name: two values that differ by a digit are the same
		// surface to the eye (domain.SurfaceSeparationMin). Raised and sunken are kept apart as well: a lane or a
		// selected row that equals its card disappears into it.
		th := domain.Theme{Background: t.Background}
		for _, pair := range [][2]domain.BackgroundRole{{domain.BackgroundBase, domain.BackgroundRaised}, {domain.BackgroundBase, domain.BackgroundSunken}, {domain.BackgroundSunken, domain.BackgroundRaised}} {
			a, b := th.BackgroundFor(pair[0]), th.BackgroundFor(pair[1])
			if a == b {
				issues = append(issues, fmt.Sprintf("theme.background: %s and %s are both %q -- base is the page behind surfaces and the hover wash, and sunken is a lane or a selected row, so each must differ from the surface it sits beside", pair[0], pair[1], a))
			} else if r := domain.ContrastRatio(domain.BackgroundShadeColour(a), domain.BackgroundShadeColour(b)); r < domain.SurfaceSeparationMin {
				issues = append(issues, fmt.Sprintf("theme.background: %s (%s) and %s (%s) are %.3f:1 apart -- they must differ visibly (at least %.2f:1): base is the hover wash, and sunken is a lane or a selected row", pair[0], a, pair[1], b, r, domain.SurfaceSeparationMin))
			}
		}
		// A value may tint a surface, never darken it past the darkest closed shade (domain.SurfaceLuminanceFloor):
		// that is what keeps every colour the loader does not measure -- hand-written literals, tone inks, white
		// fields, mark-good -- as readable as it already is on that shade.
		for _, role := range []domain.BackgroundRole{domain.BackgroundRaised, domain.BackgroundBase, domain.BackgroundSunken} {
			v := th.BackgroundFor(role)
			if c, ok := domain.ParseColourValue(string(v)); ok && c.Luminance() < domain.SurfaceLuminanceFloor()-1e-9 {
				issues = append(issues, fmt.Sprintf("theme.background.%s: %s is darker than the darkest surface shade (light) -- a surface value may tint, not darken: colours the runtime draws on surfaces without a role (a field's white box, a tone's ink, hand-written text) are only guaranteed readable down to that shade. Dark surfaces belong to a dark mode", role, v))
			}
		}
	}
	issues = append(issues, inkContrastIssues(t)...)
	issues = append(issues, fillPairIssues(t)...)
	if len(doc.Padding) > 0 {
		t.Padding = map[domain.PaddingRole]domain.PaddingAmount{}
		for role, amount := range doc.Padding {
			r, a := domain.PaddingRole(role), domain.PaddingAmount(amount)
			if !domain.KnownPaddingRoles[r] {
				issues = append(issues, fmt.Sprintf("theme.padding: %q is not a padding role this runtime realizes", role))
				continue
			}
			if !domain.PaddingAmountAllowed(r.Axis(), a) {
				issues = append(issues, fmt.Sprintf("theme.padding.%s: %q is not an amount on the %q padding ladder", role, amount, r.Axis()))
				continue
			}
			t.Padding[r] = a
		}
	}
	return t, issues
}

// inkContrastIssues is DS-D15 stage 2's second condition: once a Theme moves any ink or background role, every ink
// role -- a colour value or a closed shade -- is measured at load on the surfaces it is drawn on (domain.InkSurfaces)
// and refused below WCAG 1.4.3's 4.5:1, with the ratio. A closed shade is measured too, because moving only the
// background can make a default shade unreadable (the review: `base: light` put secondary at 4.35:1 with
// nothing refusing it). A Theme that moves neither is the default, which TestThemeColourPairsMeetContrast holds.
func inkContrastIssues(t domain.Theme) []string {
	if len(t.Ink) == 0 && len(t.Background) == 0 {
		return nil
	}
	var issues []string
	roles := make([]string, 0, len(domain.KnownInkRoles))
	for r := range domain.KnownInkRoles {
		roles = append(roles, string(r))
	}
	slices.Sort(roles)
	for _, role := range roles {
		shade := t.InkFor(domain.InkRole(role))
		fg, ok := domain.InkColour(shade)
		if !ok {
			continue
		}
		for _, bg := range domain.InkSurfaces(domain.InkRole(role)) {
			bgShade := t.BackgroundFor(bg)
			ratio := domain.ContrastRatio(fg, domain.BackgroundShadeColour(bgShade))
			if ratio < domain.TextContrastMin {
				issues = append(issues, fmt.Sprintf("theme.ink.%s: %s is %.2f:1 on the %s background (%s), below the %.1f:1 text needs -- choose a darker ink or a lighter background", role, shade, ratio, bg, bgShade, domain.TextContrastMin))
			}
		}
	}
	return issues
}

// fillPairIssues measures the pairs 3.2d's reader forms put a colour role in, which inkContrastIssues does not see
// (the review of 3.2d: `tone.bad: grey-faint` loaded and turned every count badge white on slate-400, 2.63:1):
//   - each tone's ink (but `muted`, low by design) on raised and base: it is drawn alone as danger or warning text, and
//     as a solid fill under raised text on a count badge -- the same pair, since contrast is symmetric;
//   - the primary button's hover: raised text on `strong` at 90% over raised;
//   - `body` text on `border.surface` used as a fill (an avatar's initials).
func fillPairIssues(t domain.Theme) []string {
	if len(t.Ink) == 0 && len(t.Background) == 0 && len(t.Tone) == 0 && len(t.Border) == 0 {
		return nil
	}
	var issues []string
	raised := domain.BackgroundShadeColour(t.BackgroundFor(domain.BackgroundRaised))
	base := domain.BackgroundShadeColour(t.BackgroundFor(domain.BackgroundBase))
	tones := make([]string, 0, len(domain.KnownBadgeTones))
	for tone := range domain.KnownBadgeTones {
		tones = append(tones, string(tone))
	}
	slices.Sort(tones)
	for _, tone := range tones {
		if domain.BadgeTone(tone) == domain.ToneMuted {
			continue
		}
		p := t.ToneFor(domain.BadgeTone(tone))
		ink := domain.TonePaletteInkColour(p)
		for _, bg := range []struct {
			name string
			c    domain.Colour
		}{{"raised", raised}, {"base", base}} {
			if r := domain.ContrastRatio(ink, bg.c); r < domain.TextContrastMin {
				issues = append(issues, fmt.Sprintf("theme.tone.%s: the %s palette's ink is %.2f:1 on the %s background, below %.1f:1 -- it is drawn alone as text and as a filled badge under %s text; choose a darker palette", tone, p, r, bg.name, domain.TextContrastMin, "raised"))
			}
		}
	}
	if strong, ok := domain.InkColour(t.InkFor(domain.InkStrong)); ok {
		hover := strong.Over(raised, domain.PrimaryHoverAlpha)
		if r := domain.ContrastRatio(raised, hover); r < domain.TextContrastMin {
			issues = append(issues, fmt.Sprintf("theme.ink.strong: the primary button's hover (%s at %.0f%%) carries its text at %.2f:1, below %.1f:1 -- the button is strong as a fill with the raised colour as text; choose a darker strong ink", t.InkFor(domain.InkStrong), domain.PrimaryHoverAlpha*100, r, domain.TextContrastMin))
		}
	}
	if body, ok := domain.InkColour(t.InkFor(domain.InkBody)); ok {
		fill := domain.BorderShadeColour(t.BorderFor(domain.BorderSurface))
		if r := domain.ContrastRatio(body, fill); r < domain.TextContrastMin {
			issues = append(issues, fmt.Sprintf("theme.ink.body: an avatar's initials (body on border.surface as a fill) are %.2f:1, below %.1f:1 -- choose a darker body ink or a softer surface border", r, domain.TextContrastMin))
		}
	}
	return issues
}

type workspaceDoc struct {
	// Workspace is the target Workspace's slug -- see domain.Workspace.Slug.
	Workspace string `yaml:"workspace"`
	// Theme is this Workspace's own token set (006). Optional: an absent block means DefaultTheme, which is
	// what the corpus rendered before Theme existed, so adding the key changed nothing anywhere.
	Theme *themeDoc `yaml:"theme"`
	// Machines are file paths, resolved relative to this manifest. Workspace-level and unique by
	// id: an Application *selects* from this set by id rather than owning files, because several
	// Applications genuinely share one (mch_user, mch_activity).
	Machines []string `yaml:"machines"`
	// Navigation is the Workspace's own items. It stopped being a menu (a Workspace's menu is derived from
	// the Applications it contains), and it is where a Workspace declares pages no Application owns: an
	// item with a `page:` is drawn at /pages/<id> for Workspace admins (and for members when it says `open_to: member`); the shell lists none, so a link from another page or its route reaches it. The runtime still
	// reads it first when it resolves an id, so an installation that declares one wins.
	Navigation []navItemDoc `yaml:"navigation"`
	// Applications are file paths, resolved relative to this manifest. One file per Application:
	// a navigation block alone runs to ~40 lines, so inlining several would bury the manifest's
	// own point, and it keeps one Application's menu changes off another's lines.
	//
	// An Application file names no Workspace of its own: it is a reusable declaration, and several
	// Workspaces may install the same one. Listing it here is what installs it -- and an empty
	// list is a perfectly valid Workspace, which is exactly what one looks like the moment it is
	// created through the UI.
	Applications []string `yaml:"applications"`
	// SuggestedApplications -- see domain.ApplicationSuggestion's own doc comment.
	SuggestedApplications []suggestedApplicationDoc `yaml:"suggested_applications"`
	// NumberFormat is how this Workspace writes a figure: "international" (1,234.50) or "indonesian" (1.234,50). One for
	// every Application in it; empty is international.
	NumberFormat string `yaml:"number_format"`
	// Timezone is hours from UTC ("+7", "-3", "+5:30") for every Application that declares none; empty is UTC.
	Timezone string `yaml:"timezone"`
}

// suggestedApplicationDoc is the YAML serialization of a domain.ApplicationSuggestion.
type suggestedApplicationDoc struct {
	Label  string `yaml:"label"`
	Prompt string `yaml:"prompt"`
}

// applicationDoc is one Application's own file.
type applicationDoc struct {
	ID       string   `yaml:"id"`
	Name     string   `yaml:"name"`
	Machines []string `yaml:"machines"`
	// Roles is this Application's own role vocabulary -- see domain.Application.Roles. Optional:
	// an Application that declares none offers no role, rather than falling back to another's.
	Roles []string `yaml:"roles"`
	// Description/Icon/Color/SummaryMachine are the Application's card face on Workspace Home --
	// see domain.Application for what each is and why the count is declared rather than summed.
	Description    string `yaml:"description"`
	Icon           string `yaml:"icon"`
	Color          string `yaml:"color"`
	SummaryMachine string `yaml:"summary_machine"`
	// CompanionOf names the template Application this one is installed together with -- see domain.Application.CompanionOf.
	CompanionOf string `yaml:"companion_of"`
	// Inactive -- see domain.Application.Inactive. Absent means active.
	Inactive bool `yaml:"inactive"`
	// Timezone overrides the Workspace's `timezone:` for this Application.
	Timezone string `yaml:"timezone"`
	// ShowNav defaults to *true* when the key is absent, which is why it is a *bool here: an
	// Application that says nothing about its menu keeps it (the old design's own
	// convention -- Project Management has no showNav field and keeps both bars). A plain bool would default
	// to false and silently suppress every Application's menu.
	ShowNav    *bool        `yaml:"show_nav"`
	Navigation []navItemDoc `yaml:"navigation"`
	// ViewGroups -- see domain.ViewGroup. Optional.
	ViewGroups []viewGroupDoc `yaml:"view_groups"`
	// Workflow binds this Application to a runtime workflow engine and says which of its own
	// Machines plays each role -- see domain.Workflow. Optional: a plain CRUD Application declares
	// none, which is the normal case.
	Workflow *workflowDoc `yaml:"workflow"`
}

type workflowDoc struct {
	Engine string `yaml:"engine"`
	// Roles maps a role name the engine requires to a Machine id, e.g. `document: mch_document`.
	// A map rather than named keys per role, so an engine's cast is declared by
	// registry.KnownWorkflowEngines and validated against it, instead of every engine's roles
	// needing their own struct field here.
	Roles map[string]string `yaml:"roles"`
}

type navItemDoc struct {
	ID       string `yaml:"id"`
	Label    string `yaml:"label"`
	Route    string `yaml:"route"`
	Group    string `yaml:"group"`
	Priority int    `yaml:"priority"`
	Badge    string `yaml:"badge"`
	HomeCard bool   `yaml:"home_card"`
	// Title/Description -- see domain.NavigationItem. Both optional; Title falls back to Label.
	Title       string `yaml:"title"`
	Description string `yaml:"description"`
	// Icon -- see domain.NavigationItem.Icon. Optional.
	Icon string `yaml:"icon"`
	// SettingsHub/SettingsHubMember -- see domain.NavigationItem. Both optional; absent means an
	// ordinary navigation item, unchanged from before either field existed.
	SettingsHub       bool `yaml:"settings_hub"`
	SettingsHubMember bool `yaml:"settings_hub_member"`
	// Page -- see domain.NavigationItem.Page. Optional; absent means a bespoke Go screen.
	Page *pageNodeDoc `yaml:"page"`
	// OpenTo -- see domain.NavigationItem.OpenTo. Optional; only on a Workspace page.
	OpenTo string `yaml:"open_to"`
	// Width -- see domain.NavigationItem.Width. Optional; absent means the shell's column.
	Width string `yaml:"width"`
	// InMenu -- see domain.NavigationItem.NotInMenu. Optional; absent means true.
	InMenu *bool `yaml:"in_menu"`
	// RecordOf -- see domain.NavigationItem.RecordOf. Optional.
	RecordOf string `yaml:"record_of"`
	// BackTo -- see domain.NavigationItem.BackTo. Optional; only on a record page.
	BackTo string `yaml:"back_to"`
	// ViewGroup and Summary -- see domain.NavigationItem.ViewGroup and .SummaryCounts. Optional.
	ViewGroup string `yaml:"view_group"`
	// ScopeOf -- see domain.NavigationItem.ScopeOnly. Optional.
	ScopeOf string `yaml:"scope_of"`
	Summary string `yaml:"summary"`
	// Parent -- see domain.NavigationItem.Parent.
	Parent string `yaml:"parent"`
	// VisibleTo -- see domain.NavigationItem.VisibleTo.
	VisibleTo []string `yaml:"visible_to"`
}

// Workspaces is every installed Workspace manifest, keyed by the slug it names. A Workspace whose
// slug is absent from this map has no manifest, which is not an error: it has no Applications, no
// Machines, and renders an empty Home -- exactly the state a Workspace is in the moment it is
// created through the UI, before anyone installs anything into it.
type Workspaces map[string]*App

// LoadWorkspaces reads every Workspace manifest in dir, keyed by slug.
//
// Scanning a directory, rather than reading an index file that lists the manifests, is what makes
// installation a file operation: dropping <slug>.yaml in here installs its Applications into that
// Workspace, and deleting it uninstalls them. An index would mean every install also edited a
// second file, and a Workspace whose manifest existed but went unlisted would be invisible for a
// reason nothing in its own file could explain.
//
// It replaced a single process-wide manifest. Until this, one file was loaded once at startup and
// handed to every request, so every Workspace showed the same Applications no matter which one the
// viewer was in -- a `workspaces` row scoped records and membership, but not what the Workspace
// *was*. That gap is what the owner saw on Example Studio's own Home page: a brand-new, empty
// Workspace showing two Applications it had never installed.
//
// Two manifests naming the same slug is refused rather than resolved by filename order: both
// would claim to be that Workspace's installation, and picking one silently would make the
// Applications a Workspace has depend on how its files happen to sort.
func LoadWorkspaces(dir string) (Workspaces, error) {
	loaded, failures, err := LoadWorkspacesTolerant(dir)
	if err != nil {
		return nil, err
	}
	if len(failures) > 0 {
		return nil, failures[0].Err
	}
	return loaded, nil
}

// WorkspaceFailure is one manifest that did not load. Slug is the manifest's file stem, which is the
// convention (`metadata/workspaces/<slug>.yaml`) and the only name available for a file that never parsed.
type WorkspaceFailure struct {
	Slug string
	Path string
	// Err names Path and carries every issue the validation stages found.
	Err error
}

// LoadWorkspacesTolerant loads every manifest it can and reports each one it cannot, instead of stopping at
// the first (K09; 005 Failure Handling: "existing valid applications should remain stable while invalid
// changes are rejected", 001 #9). The error return is only for a directory that cannot be read at all.
//
// Failures come back in file-name order, so the same broken tree reports the same way twice. Two manifests
// naming one Workspace fail the second, not both: the first is still a complete installation.
func LoadWorkspacesTolerant(dir string) (Workspaces, []WorkspaceFailure, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, fmt.Errorf("read workspace manifests %s: %w", dir, err)
	}

	loaded := Workspaces{}
	var failures []WorkspaceFailure
	from := map[string]string{}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || (!strings.HasSuffix(name, ".yaml") && !strings.HasSuffix(name, ".yml")) {
			continue
		}
		path := filepath.Join(dir, name)
		fail := func(err error) {
			if !strings.Contains(err.Error(), path) {
				err = fmt.Errorf("%s: %w", path, err)
			}
			failures = append(failures, WorkspaceFailure{Slug: strings.TrimSuffix(strings.TrimSuffix(name, ".yaml"), ".yml"), Path: path, Err: err})
		}
		app, err := loadApplicationRecovering(path)
		if err != nil {
			fail(err)
			continue
		}
		slug := app.Workspace.Slug
		if earlier, taken := from[slug]; taken {
			fail(&ValidationError{Issues: []string{fmt.Sprintf(
				"workspace %q is installed by two manifests (%s and %s) -- one Workspace has one installation",
				slug, earlier, path)}})
			continue
		}
		from[slug] = path
		loaded[slug] = app
	}
	return loaded, failures, nil
}

// loadApplicationRecovering is LoadApplication that turns a panic into an error. The stages are wrapped
// individually (runStages); this covers the parse and per-file code before them.
func loadApplicationRecovering(path string) (app *App, err error) {
	defer func() {
		if r := recover(); r != nil {
			app, err = nil, fmt.Errorf("loading panicked: %v", r)
		}
	}()
	return LoadApplication(path)
}

// LoadApplicationFile reads and validates one Application file on its own, outside any Workspace --
// what the template library holds (metadata/applications/*.yaml) before anything installs it.
//
// It is loadApplicationFile with no Workspace slug, exported for internal/installer, which has to
// know what a template declares (its id, its card face, the Machines it claims, the workflow it
// binds) before it can plan a copy. Exported rather than letting that package parse the file itself:
// an Application's shape is declared once, here, and a second reader would be the two-lists drift
// this repo has already paid for.
//
// Every check loadApplicationFile makes runs, and every check it cannot make still cannot be made --
// summary_machine is verified against this Application's own machines:, but whether those Machines
// exist at all is a Workspace-level question (validateApplicationClaims), which is exactly what
// installer's own load-verify after the copy is for.
func LoadApplicationFile(path string) (*domain.Application, error) {
	return loadApplicationFile(path, "")
}

// LoadApplication reads a Workspace manifest: its own Machine files and navigation, then every
// Application file it references (all paths resolved relative to the manifest's own directory),
// validating each in turn (005-runtime-lifecycle.md Phase 3-4: invalid metadata must not enter
// execution).
//
// The name is kept for its callers' sake; what it loads is a Workspace, of which an Application is
// now one part.
func LoadApplication(path string) (*App, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read application manifest %s: %w", path, err)
	}

	var doc workspaceDoc
	if err := decodeStrict(data, &doc, "a workspace manifest"); err != nil {
		return nil, fmt.Errorf("parse workspace manifest %s: %w", path, err)
	}

	var issues []string
	if !workspaceSlugPattern.MatchString(doc.Workspace) {
		issues = append(issues, fmt.Sprintf("workspace slug %q must match %s", doc.Workspace, workspaceSlugPattern.String()))
	}
	if len(doc.Machines) == 0 {
		issues = append(issues, fmt.Sprintf("workspace %q: at least one machine is required", doc.Workspace))
	}
	// No "at least one application" check, deliberately, and this is the change that makes a
	// Workspace installable rather than born fully formed: a Workspace with nothing installed is
	// the normal state of one that was just created, not a broken manifest.
	for i, s := range doc.SuggestedApplications {
		if strings.TrimSpace(s.Label) == "" {
			issues = append(issues, fmt.Sprintf("workspace %q: suggested_applications[%d]: label is required", doc.Workspace, i))
		}
		if strings.TrimSpace(s.Prompt) == "" {
			issues = append(issues, fmt.Sprintf("workspace %q: suggested_applications[%d]: prompt is required", doc.Workspace, i))
		}
	}
	number := domain.NumberFormatInternational
	if doc.NumberFormat != "" {
		var ok bool
		if number, ok = domain.NumberFormatNamed(doc.NumberFormat); !ok {
			issues = append(issues, fmt.Sprintf("workspace %q: number_format %q is not one this runtime writes (%s)", doc.Workspace, doc.NumberFormat, strings.Join(slices.Sorted(maps.Keys(domain.KnownNumberFormats)), ", ")))
		}
	}
	zone, zoneIssue := declaredTimezone("workspace "+strconv.Quote(doc.Workspace), doc.Timezone)
	issues = append(issues, zoneIssue...)
	if len(issues) > 0 {
		return nil, &ValidationError{Issues: issues}
	}

	workspaceNav := toNavigationItems(doc.Navigation)
	if navIssues := validateNavigation(workspaceNav); len(navIssues) > 0 {
		return nil, &ValidationError{Issues: navIssues}
	}
	// A record page belongs to the Application that claims its Machine: a Workspace's own navigation cannot declare one.
	for _, item := range workspaceNav {
		if item.RecordOf != "" {
			return nil, &ValidationError{Issues: []string{fmt.Sprintf("workspace navigation item %q: record_of belongs on an Application's navigation, which claims the Machine", item.ID)}}
		}
	}

	dir := filepath.Dir(path)
	suggestions := make([]domain.ApplicationSuggestion, 0, len(doc.SuggestedApplications))
	for _, s := range doc.SuggestedApplications {
		suggestions = append(suggestions, domain.ApplicationSuggestion{Label: s.Label, Prompt: s.Prompt})
	}
	theme, themeIssues := resolveTheme(doc.Theme)
	if len(themeIssues) > 0 {
		return nil, fmt.Errorf("%s: %s", path, strings.Join(themeIssues, "; "))
	}
	runtimePages, err := loadRuntimePages()
	if err != nil {
		return nil, err
	}
	runtimeMachines, err := loadRuntimeMachines()
	if err != nil {
		return nil, err
	}
	app := &App{
		Workspace: domain.Workspace{
			Slug:                  doc.Workspace,
			Navigation:            workspaceNav,
			RuntimePages:          runtimePages,
			RuntimeMachines:       runtimeMachines,
			SuggestedApplications: suggestions,
			Theme:                 theme,
			Number:                number,
			Zone:                  zone,
			Timezone:              doc.Timezone,
		},
	}

	// Machines first, and once: every Application selects from this one set by id, so they must
	// exist before any Application is resolved against them.
	for _, rel := range doc.Machines {
		m, err := Load(filepath.Join(dir, rel))
		if err != nil {
			return nil, fmt.Errorf("workspace %q: machine %s: %w", doc.Workspace, rel, err)
		}
		if m.Runtime != "" {
			return nil, fmt.Errorf("workspace %q: machine %s declares runtime: %q, which only the runtime's own machines may", doc.Workspace, rel, m.Runtime)
		}
		app.Machines = append(app.Machines, m)
		app.Workspace.MachineIDs = append(app.Workspace.MachineIDs, m.ID)
	}
	if err := validateMachineIDsAreUnique(app.Machines); err != nil {
		return nil, err
	}
	// A runtime page is offered to a Workspace that has what it reads, the way an Application's route is absent from a
	// Workspace that did not install it. Everything else about it is still checked below.
	app.Workspace.RuntimePages = runtimePagesThisWorkspaceCanDraw(app.Workspace.RuntimePages, append(slices.Clone(app.Machines), runtimeMachines...))

	for _, rel := range doc.Applications {
		application, err := loadApplicationFile(filepath.Join(dir, rel), doc.Workspace)
		if err != nil {
			return nil, err
		}
		app.Workspace.Applications = append(app.Workspace.Applications, *application)
	}
	if err := validateApplicationClaims(app.Workspace.Applications, app.Machines); err != nil {
		return nil, err
	}
	// Stamping comes straight after the claim check, and before any validator that reads it: a
	// Machine's ApplicationID is only unambiguous once "claimed by at most one Application" has
	// been established.
	stampApplicationIDs(app.Workspace.Applications, app.Machines)
	stampTimezones(zone, app.Workspace.Applications, app.Machines)
	stampWorkflowRoles(app.Workspace.Applications, app.Machines)
	if err := stampRecordPages(app.Workspace.Applications, app.Machines); err != nil {
		return nil, err
	}
	if err := validateForeignLinks(app.Workspace.Applications); err != nil {
		return nil, err
	}
	// After stamping, because it asks each cast Machine a question -- and before the Dataset validators
	// below, so "the engine needs this Dataset" is reported ahead of "this Dataset is malformed".
	//
	// Every stage from here runs even when an earlier one failed, and the result is one error listing all of
	// them (K09, 005 Failure Handling). They are independent questions over
	// the same finished Machine set -- none consumes another's output -- so stopping at the first made an
	// author fix one fault, reload, and meet the next. The four cross-Machine ones below run over the
	// Workspace's whole Machine set, not one Application's. That is not a widening for convenience: a Machine
	// shared by two Applications (mch_user, mch_activity) has exactly one declaration, so a per-Application
	// scope would ask the same question twice and make dataset-id uniqueness incoherent -- the same
	// declaration living in two scopes at once. See validateDatasetIDsAreUnique's own doc comment.
	apps, machines := app.Workspace.Applications, app.Machines
	if err := runStages([]stage{
		{"workflow datasets", func() error { return validateWorkflowDatasets(apps, machines) }},
		{"permission roles", func() error { return validatePermissionRoles(apps, machines) }},
		{"record access", func() error { return validateAccess(apps, machines) }},
		{"membership roles", func() error { return validateMembershipRoles(apps, machines) }},
		{"pages", func() error {
			return validatePages(apps, machines, app.Workspace.Navigation, app.Workspace.RuntimePages, app.Workspace.RuntimeMachines)
		}},
		{"navigation ids", func() error { return validateNavigationIDsAreUnique(app.Workspace) }},
		// After stampWorkflowRoles, because it asks which Machines an engine casts.
		{"computed fields", func() error { return validateComputedFieldsAreGenericallyWritten(machines) }},
		{"stamped fields", func() error { return validateStampedFieldsAreGenericallyWritten(machines) }},
		{"numbered fields", func() error { return validateNumberedFieldsAreGenericallyWritten(machines) }},
		{"conditional and derived fields", func() error { return validateDerivedFieldsAreGenericallyWritten(machines) }},
		{"aggregate bounds", func() error { return validateBoundsAreGenericallyWritten(machines) }},
		{"frozen records", func() error { return validateFrozenWhen(machines) }},
		{"generated schedules", func() error { return validateGenerates(machines) }},
		{"balanced edges", func() error { return validateBalanced(machines) }},
		{"dataset relations", func() error { return validateDatasetRelations(machines) }},
		{"card tags", func() error { return validateCardTags(machines) }},
		{"relation targets", func() error { return validateRelationTargets(machines) }},
		{"constraint targets", func() error { return validateConstraintTargets(machines) }},
		{"parent actors", func() error { return validateParentActors(machines) }},
		{"dataset ids", func() error { return validateDatasetIDsAreUnique(machines) }},
		{"rollup targets", func() error { return validateRollupTargets(machines) }},
		{"copy targets", func() error { return validateCopyTargets(machines) }},
		{"compute targets", func() error { return validateComputeTargets(machines) }},
		{"composite targets", func() error { return validateCompositeTargets(machines) }},
		{"sequencing modes", func() error { return validateSequencingModes(machines) }},
	}); err != nil {
		return nil, err
	}

	// The Workspace carries its own loaded Machines, not only their ids: what a Machine id means
	// is a per-Workspace fact (domain.Workspace.Machines). Assigned here, once everything above
	// has finished building and stamping them, so the two can never be out of step.
	app.Workspace.Machines = app.Machines
	return app, nil
}

// validateForeignLinks holds a link into another Application (`in:`) to what it can be held to when the Workspace's
// Applications are all in front of the loader: it names an Application other than its own and, when that Application is
// installed here, a screen of it that exists and is not a record page. An Application that is not installed is no fault --
// the link is not drawn -- because Applications install and remove on their own.
func validateForeignLinks(apps []domain.Application) error {
	byID := make(map[string]domain.Application, len(apps))
	for _, a := range apps {
		byID[a.ID] = a
	}
	var issues []string
	var walk func(app domain.Application, nav string, n domain.PageNode)
	walk = func(app domain.Application, nav string, n domain.PageNode) {
		if n.In != "" {
			target, installed := byID[n.In]
			var item domain.NavigationItem
			var found bool
			if installed {
				item, found = target.NavigationItemByID(n.To)
			}
			switch {
			case n.In == app.ID:
				issues = append(issues, fmt.Sprintf("application %q: navigation item %q: in: %s is this Application -- name the item with to: alone", app.ID, nav, n.In))
			case installed && (!found || item.RecordOf != ""):
				issues = append(issues, fmt.Sprintf("application %q: navigation item %q: in: %s has no screen %q to link to (a record page cannot be linked from outside: it needs a record)", app.ID, nav, n.In, n.To))
			}
		}
		for _, c := range n.Children {
			walk(app, nav, c)
		}
	}
	for _, app := range apps {
		for _, item := range app.AllNavigation {
			if item.Page != nil {
				walk(app, item.ID, *item.Page)
			}
		}
	}
	if len(issues) > 0 {
		return &ValidationError{Issues: issues}
	}
	return nil
}

// stampRecordPages gives each Machine an Application declares a record page for (`record_of:`) that page's route
// (domain.Machine.RecordPage), so a declared page's link to one of its records (`href: record`) and a create Form's
// `then: record` open the page the Application declared. The generic record route and a notification's link still open
// the generic page. A page names a Machine its own Application claims, one page per Machine, and
// is a `page:` at `/pages/<its id>`.
func stampRecordPages(apps []domain.Application, machines []*domain.Machine) error {
	byID := make(map[string]*domain.Machine, len(machines))
	for _, m := range machines {
		byID[m.ID] = m
	}
	var issues []string
	for _, app := range apps {
		for _, item := range app.AllNavigation {
			if item.BackTo != "" {
				back, found := app.NavigationItemByID(item.BackTo)
				switch {
				case item.RecordOf == "":
					issues = append(issues, fmt.Sprintf("application %q: navigation item %q: back_to belongs on a record page (record_of), the page that is left when its record is gone", app.ID, item.ID))
				case !found || back.RecordOf != "":
					issues = append(issues, fmt.Sprintf("application %q: navigation item %q: back_to %q is not a screen of this Application a person can land on (not a record page)", app.ID, item.ID, item.BackTo))
				}
			}
			if item.RecordOf == "" {
				continue
			}
			m, ok := byID[item.RecordOf]
			switch {
			case !ok || !slices.Contains(app.Machines, item.RecordOf):
				issues = append(issues, fmt.Sprintf("application %q: navigation item %q: record_of %q is not a Machine this Application claims", app.ID, item.ID, item.RecordOf))
			case item.Page == nil || item.Route != "/pages/"+item.ID:
				issues = append(issues, fmt.Sprintf("application %q: navigation item %q: a record page declares page: and the route /pages/%s", app.ID, item.ID, item.ID))
			case m.NoRecordPage:
				issues = append(issues, fmt.Sprintf("application %q: navigation item %q: machine %q says `record_page: none`", app.ID, item.ID, m.ID))
			case m.RecordPage != "":
				issues = append(issues, fmt.Sprintf("application %q: navigation item %q: machine %q already has a record page (%s)", app.ID, item.ID, m.ID, m.RecordPage))
			default:
				m.RecordPage = item.Route
			}
		}
	}
	if len(issues) > 0 {
		return &ValidationError{Issues: issues}
	}
	return nil
}

// loadApplicationFile reads and validates one Application's own file.
func loadApplicationFile(path, workspaceSlug string) (*domain.Application, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read application %s: %w", path, err)
	}
	var doc applicationDoc
	if err := decodeStrict(data, &doc, "an application file"); err != nil {
		return nil, fmt.Errorf("parse application %s: %w", path, err)
	}

	var issues []string
	if !applicationIDPattern.MatchString(doc.ID) {
		issues = append(issues, fmt.Sprintf("application id %q must match %s", doc.ID, applicationIDPattern.String()))
	}
	if len(doc.Machines) == 0 {
		issues = append(issues, fmt.Sprintf("application %q: at least one machine is required", doc.ID))
	}
	// Roles are a plain vocabulary, so the only things worth checking are that each word is
	// usable and said once. A blank entry would render an unlabelled option indistinguishable
	// from "no role"; a duplicate would render the same option twice.
	seenRole := make(map[string]bool, len(doc.Roles))
	for _, r := range doc.Roles {
		switch {
		case strings.TrimSpace(r) == "":
			issues = append(issues, fmt.Sprintf("application %q: roles entry is empty -- omit the role rather than declaring a blank one, which is how \"no role\" is already said", doc.ID))
		case seenRole[r]:
			issues = append(issues, fmt.Sprintf("application %q: role %q is declared more than once", doc.ID, r))
		default:
			seenRole[r] = true
		}
	}
	if doc.Color != "" && !domain.KnownApplicationColors[doc.Color] {
		issues = append(issues, fmt.Sprintf("application %q: color %q is not a known application color", doc.ID, doc.Color))
	}
	if doc.Icon != "" && !domain.KnownIcons[doc.Icon] {
		issues = append(issues, fmt.Sprintf("application %q: icon %q is not a known icon -- see domain.KnownIcons", doc.ID, doc.Icon))
	}
	// summary_machine must be one of this Application's *own* machines. Pointing at another
	// Application's would put that Application's record count on this card -- the same misleading
	// number the declaration exists to prevent, just sourced differently.
	if doc.SummaryMachine != "" && !slices.Contains(doc.Machines, doc.SummaryMachine) {
		issues = append(issues, fmt.Sprintf("application %q: summary_machine %q is not one of this application's own machines -- a card must report its own count, not another application's", doc.ID, doc.SummaryMachine))
	}
	if doc.CompanionOf == doc.ID && doc.ID != "" {
		issues = append(issues, fmt.Sprintf("application %q: companion_of names the application itself -- it names the Application it is installed together with", doc.ID))
	}
	issues = append(issues, validateWorkflowBinding(doc)...)
	issues = append(issues, validateViewGroupShape(doc)...)
	if len(issues) > 0 {
		return nil, &ValidationError{Issues: issues}
	}

	navigation := toNavigationItems(doc.Navigation)
	if navIssues := validateNavigation(navigation); len(navIssues) > 0 {
		return nil, &ValidationError{Issues: navIssues}
	}

	// A navigation item's Heading: its `title:` when declared, its `label:` otherwise -- resolved here, at
	// load, rather than by whoever renders it. Title itself is left exactly as declared, so "did an author
	// write this heading" stays answerable (domain.NavigationItem.Heading explains why that matters).
	//
	// **This was a fallback inside rendering.titleByID earlier.** As a render-time fallback it
	// was an inference that nothing could explain: 005 Phase 4 puts "expand authoring conveniences" in
	// normalization and requires the result be "inspectable enough to explain important runtime
	// decisions", and 001 #6's second clause names *rendering* among the things an unexplained inference
	// must not silently affect. Stamping it here puts it in the phase that owns it and lets
	// metadata.ExplainNavigation report it (domain.DerivationNavTitle).
	//
	// Before the three fields below are decided, deliberately: AllNavigation freezes the full list, and a
	// title stamped after that freeze would be missing from exactly the lookup rendering.titleByID reads.
	domain.ResolveNavigationHeadings(navigation)

	// PrimaryNavGroup, HomeRoute and AllNavigation are all decided from the full declared list,
	// *before* show_nav suppresses anything -- the same freeze-then-filter ordering
	// hidden_nav_groups needed, and load-bearing for the same three reasons: suppressing a menu
	// must never promote a different group into PrimaryNavGroup's "always open" role, never
	// silently blank out HomeRoute, and never (AllNavigation) make a route unreachable by id for
	// a contextual in-page link. internal/rendering's routeByID/labelByID resolve against
	// AllNavigation, and both metadata-hardcoding conformance gates depend on that.
	var primaryNavGroup string
	for _, g := range experience.GroupNavigation(navigation) {
		if g.Label != "" {
			primaryNavGroup = g.Label
			break
		}
	}
	homeRoute := domain.HomeCardRoute(navigation)
	allNavigation := navigation

	// show_nav absent means true -- an Application that says nothing about its menu keeps it.
	showNav := doc.ShowNav == nil || *doc.ShowNav
	if !showNav {
		navigation = nil
	}
	// An item declared `in_menu: false` is a screen reached from another one (a form a page's action opens), so it
	// leaves the menu and keeps its route, by the same freeze: AllNavigation still resolves it by id.
	var inMenu []domain.NavigationItem
	for _, item := range navigation {
		if !item.NotInMenu {
			inMenu = append(inMenu, item)
		}
	}
	navigation = inMenu

	var workflow *domain.Workflow
	if doc.Workflow != nil {
		roles := make(map[string]string, len(doc.Workflow.Roles))
		for role, machineID := range doc.Workflow.Roles {
			roles[role] = machineID
		}
		workflow = &domain.Workflow{Engine: doc.Workflow.Engine, Roles: roles}
	}

	zone, zoneIssue := declaredTimezone("application "+strconv.Quote(doc.ID), doc.Timezone)
	if len(zoneIssue) > 0 {
		return nil, &ValidationError{Issues: zoneIssue}
	}

	return &domain.Application{
		Zone:            zone,
		Timezone:        doc.Timezone,
		ID:              doc.ID,
		Name:            doc.Name,
		WorkspaceSlug:   workspaceSlug,
		Machines:        doc.Machines,
		Roles:           doc.Roles,
		Description:     doc.Description,
		Icon:            doc.Icon,
		Color:           doc.Color,
		SummaryMachine:  doc.SummaryMachine,
		CompanionOf:     doc.CompanionOf,
		Inactive:        doc.Inactive,
		ShowNav:         showNav,
		Navigation:      navigation,
		PrimaryNavGroup: primaryNavGroup,
		HomeRoute:       homeRoute,
		AllNavigation:   allNavigation,
		ViewGroups:      toViewGroups(doc.ViewGroups),
		Workflow:        workflow,
	}, nil
}

// validateWorkflowBinding closes every way a `workflow:` block could name something the runtime
// cannot realize. Each of these failures is silent at runtime if it loads, which is why they are
// all load-time errors (005 Phase 3: invalid metadata must not enter execution):
//
//   - an unknown engine would bind to nothing, and the Application would render its screens while
//     no approval mechanics ever engaged;
//   - a missing *required* role would leave the engine half-cast, failing on the first request
//     rather than at load (an optional one is a legitimate smaller installation -- see
//     registry.WorkflowEngineSpec for where that distinction is drawn);
//   - an unknown role name is almost always a misspelled real one, which without this check reports
//     as "missing" *and* leaves the typo unexplained;
//   - a role naming a Machine this Application does not claim would hand the engine records
//     belonging to another Application, past the claim boundary Machine.ApplicationID establishes;
//   - two roles naming one Machine would make two of the engine's predicates true for it, and every
//     caller that branches on them would take whichever branch it happens to test first;
//   - half a saved approval flow (a template Machine with no template-step Machine, or the reverse)
//     is the one pair whose halves are useless apart -- CAP-V28 writes both records or neither, so a
//     one-sided cast would be a feature that silently stores nothing.
func validateWorkflowBinding(doc applicationDoc) []string {
	w := doc.Workflow
	if w == nil {
		return nil
	}

	var issues []string
	spec, known := registry.KnownWorkflowEngines[w.Engine]
	if !known {
		return []string{fmt.Sprintf("application %q: workflow.engine %q is not an engine this runtime realizes -- see registry.KnownWorkflowEngines", doc.ID, w.Engine)}
	}
	for _, role := range spec.Required {
		if strings.TrimSpace(w.Roles[role]) == "" {
			issues = append(issues, fmt.Sprintf("application %q: workflow engine %q requires a machine for role %q -- an engine cannot run against a partial cast", doc.ID, w.Engine, role))
		}
	}
	byMachine := make(map[string]string, len(w.Roles))
	for _, role := range slices.Sorted(maps.Keys(w.Roles)) {
		machineID := w.Roles[role]
		if !slices.Contains(spec.Roles(), role) {
			issues = append(issues, fmt.Sprintf("application %q: workflow engine %q declares no role %q -- its roles are %v", doc.ID, w.Engine, role, spec.Roles()))
			continue
		}
		if !slices.Contains(doc.Machines, machineID) {
			issues = append(issues, fmt.Sprintf("application %q: workflow role %q names machine %q, which is not one of this application's own machines -- an engine may only act on the records its application claims", doc.ID, role, machineID))
		}
		if earlier, taken := byMachine[machineID]; taken {
			issues = append(issues, fmt.Sprintf("application %q: machine %q is declared for both workflow roles %q and %q -- one Machine plays one role", doc.ID, machineID, earlier, role))
			continue
		}
		byMachine[machineID] = role
	}
	if template, step := w.Roles[domain.WorkflowRoleFlowTemplate] != "", w.Roles[domain.WorkflowRoleFlowTemplateStep] != ""; template != step {
		issues = append(issues, fmt.Sprintf("application %q: workflow roles %q and %q are optional but inseparable -- a saved approval flow is a template *and* its steps, so casting one without the other declares a feature that stores nothing", doc.ID, domain.WorkflowRoleFlowTemplate, domain.WorkflowRoleFlowTemplateStep))
	}
	return issues
}

// validateWorkflowDatasets closes the gap that shipped a 500 to two Workspaces for a day: an engine
// needs a Dataset to select through, the id is named from Go, and nothing made the Machine cast in that
// role declare it.
//
// Tahap A replaced three hand-written Document-to-Step index loops with one declared
// Relation, `ds_documents_with_steps`, and added it to the template library plus `default`'s own copy.
// An install *copies*, so that never reached `example-shop` or `example-studio`, both of which cast the
// engine's roles -- and composition.selectRecords answers a missing Dataset with an error, so every
// approval screen in both returned 500 unconditionally. Nothing was red: the handler was registered,
// the YAML was valid, and the requirement existed only inside a Go constant.
//
// So this runs where the *Machines* are visible, after stampWorkflowRoles, rather than inside
// validateWorkflowBinding, which sees only one applicationDoc. It asks the engine what each role owes
// (registry.WorkflowEngineSpec.Datasets) and asks the Machine cast in that role whether it declares it --
// so a Workspace whose Machines were renamed on install is checked by *role*, never by file or id. That
// distinction is not theoretical: example-studio's `document` role is `mch_document_approval`, while its
// own unrelated `mch_document` is the unbound Machine that has panicked two pages before.
//
// A load error rather than a per-request one, the same reason a missing Required role is: an engine that
// cannot select its own records cannot run, and refusing to start beats serving a screen that throws.
func validateWorkflowDatasets(applications []domain.Application, machines []*domain.Machine) error {
	byID := make(map[string]*domain.Machine, len(machines))
	for _, m := range machines {
		byID[m.ID] = m
	}
	var issues []string
	for _, app := range applications {
		if app.Workflow == nil {
			continue
		}
		spec, known := registry.KnownWorkflowEngines[app.Workflow.Engine]
		if !known {
			continue // validateWorkflowBinding already reported this
		}
		for _, role := range slices.Sorted(maps.Keys(spec.Datasets)) {
			machineID := app.Workflow.MachineForRole(role)
			if machineID == "" {
				continue // an uncast optional role owes nothing
			}
			m := byID[machineID]
			if m == nil {
				continue // validateWorkflowBinding already reported this
			}
			for _, want := range spec.DatasetsFor(role) {
				if !slices.ContainsFunc(m.Datasets, func(ds domain.Dataset) bool { return ds.ID == want }) {
					issues = append(issues, fmt.Sprintf("application %q: workflow engine %q selects through dataset %q, which machine %q (its %q role) does not declare -- the engine's own screens would fail at request time, not here. Copy the dataset from the template library's own machine file",
						app.ID, app.Workflow.Engine, want, machineID, role))
				}
			}
		}
	}
	if len(issues) > 0 {
		return fmt.Errorf("%s", strings.Join(issues, "; "))
	}
	return nil
}

func toNavigationItems(docs []navItemDoc) []domain.NavigationItem {
	var items []domain.NavigationItem
	for _, n := range docs {
		var page *domain.PageNode
		if n.Page != nil {
			p := n.Page.toDomain()
			page = &p
		}
		items = append(items, domain.NavigationItem{
			ID:                n.ID,
			Label:             n.Label,
			Route:             n.Route,
			Group:             n.Group,
			Priority:          n.Priority,
			Badge:             n.Badge,
			HomeCard:          n.HomeCard,
			Icon:              n.Icon,
			Title:             n.Title,
			Description:       n.Description,
			SettingsHub:       n.SettingsHub,
			SettingsHubMember: n.SettingsHubMember,
			Page:              page,
			OpenTo:            n.OpenTo,
			Width:             n.Width,
			NotInMenu:         (n.InMenu != nil && !*n.InMenu) || n.RecordOf != "",
			RecordOf:          n.RecordOf,
			BackTo:            n.BackTo,
			OwnsHeading:       n.RecordOf != "",
			ViewGroup:         cmp.Or(n.ViewGroup, n.ScopeOf),
			ScopeOnly:         n.ScopeOf != "",
			Parent:            n.Parent,
			VisibleTo:         n.VisibleTo,
			SummaryCounts:     n.Summary == domain.SummaryCounts,
		})
	}
	return items
}

// validateSequencingModes closes the cross-Machine half of a sequencing declaration: mode_field
// lives on the parent Machine, and sequential_value must be a value that Field can actually hold.
// A typo in either would mean ordering silently never applies -- every step permanently unlocked,
// with no error anywhere, which is the failure this runtime least wants to be quiet about.
func validateSequencingModes(machines []*domain.Machine) error {
	byID := make(map[string]*domain.Machine, len(machines))
	for _, m := range machines {
		byID[m.ID] = m
	}

	var issues []string
	for _, m := range machines {
		s := m.Sequencing
		if s == nil {
			continue
		}
		parentField, ok := m.FieldByID(s.ParentField)
		if !ok {
			continue // already reported by validateSequencing
		}
		parent, ok := byID[parentField.RelatedMachine]
		if !ok {
			issues = append(issues, fmt.Sprintf("machine %q: sequencing.parent_field %q points at machine %q, which this workspace does not declare", m.ID, s.ParentField, parentField.RelatedMachine))
			continue
		}
		modeField, ok := parent.FieldByID(s.ModeField)
		if !ok {
			issues = append(issues, fmt.Sprintf("machine %q: sequencing.mode_field %q is not a field of parent machine %q", m.ID, s.ModeField, parent.ID))
			continue
		}
		if len(modeField.Options) > 0 && !contains(modeField.Options, s.SequentialValue) {
			issues = append(issues, fmt.Sprintf("machine %q: sequencing.sequential_value %q is not one of parent field %q's options %v", m.ID, s.SequentialValue, s.ModeField, modeField.Options))
		}
	}
	if len(issues) > 0 {
		return &ValidationError{Issues: issues}
	}
	return nil
}

// validateRollupTargets closes the half of a rollup declaration a single Machine file cannot check
// for itself: the Field it writes lives on the *parent* Machine, so its existence, and whether the
// values the rollup sets are among that Field's own options, can only be verified once every
// Machine is loaded -- the same reason validateRelationTargets exists.
//
// Without this, a rollup naming a field the parent doesn't have would write a value nothing reads,
// and a rollup setting a value outside the parent field's options would store a status no screen
// can render -- both silent at load time, both visible only as a page that quietly shows the wrong
// thing.
func validateRollupTargets(machines []*domain.Machine) error {
	byID := make(map[string]*domain.Machine, len(machines))
	for _, m := range machines {
		byID[m.ID] = m
	}

	var issues []string
	for _, m := range machines {
		for _, e := range m.Events {
			r := e.Then.Rollup
			if r == nil {
				continue
			}
			parentField, ok := m.FieldByID(r.ParentField)
			if !ok {
				continue // already reported by validateRollup
			}
			parent, ok := byID[parentField.RelatedMachine]
			if !ok {
				issues = append(issues, fmt.Sprintf("machine %q: event %q: then.parent_field %q points at machine %q, which this workspace does not declare", m.ID, e.ID, r.ParentField, parentField.RelatedMachine))
				continue
			}
			target, ok := parent.FieldByID(r.TargetField)
			if !ok {
				issues = append(issues, fmt.Sprintf("machine %q: event %q: then.target_field %q is not a field of parent machine %q", m.ID, e.ID, r.TargetField, parent.ID))
				continue
			}
			for _, w := range []struct{ key, value string }{{"any.set", r.AnySet}, {"all.set", r.AllSet}, {"default", r.Default}} {
				if w.value == "" {
					continue
				}
				if len(target.Options) > 0 && !contains(target.Options, w.value) {
					issues = append(issues, fmt.Sprintf("machine %q: event %q: then.%s %q is not one of parent field %q's options %v", m.ID, e.ID, w.key, w.value, r.TargetField, target.Options))
				}
			}
		}
	}
	if len(issues) > 0 {
		return &ValidationError{Issues: issues}
	}
	return nil
}

// validateCompositeTargets is composite_signed_document's cross-Machine half, the exact shape
// validateRollupTargets already has and for the identical reason: source_field and target_field live on
// the *parent*, so whether they exist -- and whether they can hold a file at all -- can only be checked
// once every Machine is loaded.
//
// Without it, a composite naming a Field the parent does not have would run, produce a correct PDF, and
// store its key under a name nothing reads: the signed document would exist on disk and be unreachable
// from every screen, with no error anywhere.
func validateCompositeTargets(machines []*domain.Machine) error {
	byID := make(map[string]*domain.Machine, len(machines))
	for _, m := range machines {
		byID[m.ID] = m
	}

	var issues []string
	for _, m := range machines {
		for _, e := range m.Events {
			if e.Then.Composite == nil {
				continue
			}
			c := *e.Then.Composite
			parentField, ok := m.FieldByID(c.ParentField)
			if !ok {
				continue // already reported by validateComposite
			}
			parent, ok := byID[parentField.RelatedMachine]
			if !ok {
				issues = append(issues, fmt.Sprintf("machine %q: event %q: then.parent_field %q points at machine %q, which this workspace does not declare", m.ID, e.ID, c.ParentField, parentField.RelatedMachine))
				continue
			}
			for _, f := range []struct{ key, value string }{{"source_field", c.SourceField}, {"target_field", c.TargetField}} {
				target, ok := parent.FieldByID(f.value)
				if !ok {
					issues = append(issues, fmt.Sprintf("machine %q: event %q: then.%s %q is not a field of parent machine %q", m.ID, e.ID, f.key, f.value, parent.ID))
					continue
				}
				if target.Type != domain.FieldTypeFile {
					issues = append(issues, fmt.Sprintf("machine %q: event %q: then.%s %q is a %q field on %q -- compositing reads and writes an uploaded document, so both must be file fields", m.ID, e.ID, f.key, f.value, target.Type, parent.ID))
				}
			}
		}
	}
	if len(issues) > 0 {
		return &ValidationError{Issues: issues}
	}
	return nil
}

// validateDatasetIDsAreUnique makes a Dataset id unique across every Machine loaded here, not
// just within its own Machine file -- which a single file cannot check for itself.
//
// This is what makes a Dataset addressable by id alone (composition.Loader.Dataset): a screen
// names ds_task_by_status and the runtime knows which Machine's records that means, because
// exactly one Machine can declare it. Without this the id would be ambiguous and every caller
// would have to keep naming a Machine id alongside it -- which is precisely the hardcoding this
// resolution exists to remove.
//
// Scope, decided while planning multi-Application support and **realized the same day**
// when Fase 3 made `applications:` a list: that uniqueness is **workspace-wide, not
// per-Application**. This validator and the three named below now genuinely receive the
// Workspace's whole Machine set (LoadApplication), where before the distinction was invisible
// because exactly one Application existed.
//
// The reasoning, so it isn't re-derived: Machines are shared between Applications (mch_user
// certainly, mch_activity likely), which makes per-Application scoping incoherent -- a shared
// Machine's own Dataset would live in two scopes at once, and per-Application ownership would
// force loading the same file twice and leave cross-Application relations either illegal or
// unchecked. So Machines stay workspace-level, loaded once and unique by id across the workspace,
// and an Application selects which of them it exposes plus its own navigation. The same scope
// applies to validateRelationTargets, validateRollupTargets and validateSequencingModes, all of
// which take the same flat Machine set for the same reason.
func validateDatasetIDsAreUnique(machines []*domain.Machine) error {
	owner := make(map[string]string)
	var issues []string
	for _, m := range machines {
		for _, ds := range m.Datasets {
			if prev, taken := owner[ds.ID]; taken {
				issues = append(issues, fmt.Sprintf("dataset id %q is declared by both machine %q and machine %q -- a dataset id must be unique across the workspace, since screens resolve it by id alone", ds.ID, prev, m.ID))
				continue
			}
			owner[ds.ID] = m.ID
		}
	}
	if len(issues) > 0 {
		return &ValidationError{Issues: issues}
	}
	return nil
}

// validateRelationTargets checks that every reference field's target Machine ID (Relation's
// explicit `machine:`, or Person's implicit mch_user) is actually among the Application's own
// Machines -- a single Machine file can't know this on its own, since it only sees its own
// declaration (006-runtime-model.md "Relation": reusable, grounded in existing Machine/reference
// semantics).
// validateDatasetRelations is the Workspace-level half of a Dataset's `relations:` check: whether the
// Machine it names exists, and whether `via:` really is a reference Field on that Machine pointing back
// at the declaring one.
//
// It lives here rather than in validateDataset for the same reason validateRelationTargets below does:
// a Machine file is validated alone and cannot see its siblings, while this question is about two
// Machines. And it is the check that makes 007 §7.5's "reuse existing Machine reference semantics
// rather than inventing a second relationship identity" enforceable -- without it, `relations:` would
// be free to describe an association no Field expresses, which is precisely a second identity.
func validateDatasetRelations(machines []*domain.Machine) error {
	byID := make(map[string]*domain.Machine, len(machines))
	for _, m := range machines {
		byID[m.ID] = m
	}

	var issues []string
	for _, m := range machines {
		for _, ds := range m.Datasets {
			for _, rel := range ds.Relations {
				child, ok := byID[rel.Machine]
				if !ok {
					issues = append(issues, fmt.Sprintf("machine %q dataset %q relation %q: machine %q is not installed in this workspace", m.ID, ds.ID, rel.ID, rel.Machine))
					continue
				}
				f, ok := child.FieldByID(rel.Via)
				if !ok {
					issues = append(issues, fmt.Sprintf("machine %q dataset %q relation %q: %q has no field %q", m.ID, ds.ID, rel.ID, rel.Machine, rel.Via))
					continue
				}
				if !f.IsReference() {
					issues = append(issues, fmt.Sprintf("machine %q dataset %q relation %q: %s.%s is a %s field, not a reference -- a relation reuses an existing reference field (007 §7.5) rather than describing an association of its own", m.ID, ds.ID, rel.ID, rel.Machine, rel.Via, f.Type))
					continue
				}
				if f.RelatedMachine != m.ID {
					issues = append(issues, fmt.Sprintf("machine %q dataset %q relation %q: %s.%s references %q, not %q -- a relation follows a field that points back at the declaring machine", m.ID, ds.ID, rel.ID, rel.Machine, rel.Via, f.RelatedMachine, m.ID))
				}
				for _, msg := range relationWhereIssues(child, rel.Where) {
					issues = append(issues, fmt.Sprintf("machine %q dataset %q relation %q: where %s", m.ID, ds.ID, rel.ID, msg))
				}
			}
		}
	}
	if len(issues) > 0 {
		return &ValidationError{Issues: issues}
	}
	return nil
}

// relationWhereIssues checks a Relation's `where:` against the child Machine it filters: each comparison names one
// of the child's Fields, a known operator and a value the Field could hold; the only context values are `$done`
// (the child's own completion value) and `$today` -- a Relation is read once per page, with no viewer or request
// parameter to resolve anything else against, so those are refused rather than compared as literal text.
func relationWhereIssues(child *domain.Machine, where *expression.Predicate) []string {
	var issues []string
	for _, c := range where.Comparisons() {
		f, ok := child.FieldByID(c.Field)
		if !ok {
			issues = append(issues, fmt.Sprintf("field %q is not a field of machine %q", c.Field, child.ID))
			continue
		}
		if !expression.KnownOps[c.Op] {
			issues = append(issues, fmt.Sprintf("op %q is not a known operator", c.Op))
			continue
		}
		if msg := emptyComparisonIssue(c); msg != "" {
			issues = append(issues, msg)
			continue
		}
		if msg := containsIssue(f, c); msg != "" {
			issues = append(issues, msg)
			continue
		}
		if c.IfParam != "" || c.Optional {
			issues = append(issues, fmt.Sprintf("field %q: a relation reads its children once per page, with no request, so a comparison in its where: is neither optional nor if_param", c.Field))
			continue
		}
		switch {
		case c.Value == expression.SentinelDone:
			if child.Completion == nil || c.Field != child.Completion.Field || (c.Op != expression.OpEquals && c.Op != expression.OpNotEquals) {
				issues = append(issues, doneIssue(child, c))
			}
		case expression.IsSentinel(c.Value) && !expression.IsToday(c.Value):
			issues = append(issues, fmt.Sprintf("value %q is a runtime context value a relation cannot resolve -- only %s and %s", c.Value, expression.SentinelDone, expression.SentinelToday))
		case c.Op != expression.OpIsEmpty && !expression.IsSentinel(c.Value) && f.ViolatesOptions(c.Value):
			issues = append(issues, fmt.Sprintf("value %q is not one of field %q's options %v", c.Value, c.Field, f.Options))
		default:
			issues = append(issues, orderedComparisonIssues(f, c)...)
		}
	}
	return issues
}

// validateCardTags checks every `card_tags:` against the Machines it names, which a per-Machine Validate
// cannot see. A card_tags that loads but draws nothing -- a `via` that does not point back, a tag Machine
// with no colour role, a colour outside the palette -- is a board that silently shows no chips, which is
// the shape this loader refuses everywhere else it can.
func validateCardTags(machines []*domain.Machine) error {
	byID := make(map[string]*domain.Machine, len(machines))
	for _, m := range machines {
		byID[m.ID] = m
	}
	var issues []string
	for _, m := range machines {
		ct := m.CardTags
		if ct == nil {
			continue
		}
		bad := func(format string, args ...any) {
			issues = append(issues, fmt.Sprintf("machine %q card_tags: ", m.ID)+fmt.Sprintf(format, args...))
		}
		join, ok := byID[ct.Machine]
		if !ok {
			bad("machine %q is not installed in this workspace", ct.Machine)
			continue
		}
		via, ok := join.FieldByID(ct.Via)
		switch {
		case !ok:
			bad("%q has no field %q", ct.Machine, ct.Via)
		case !via.IsReference() || via.RelatedMachine != m.ID:
			bad("%s.%s must be a reference field pointing back at %q", ct.Machine, ct.Via, m.ID)
		}
		tag, ok := join.FieldByID(ct.Tag)
		if !ok || !tag.IsReference() {
			bad("%s.%s must be a reference field naming the tag", ct.Machine, ct.Tag)
			continue
		}
		tagMachine, ok := byID[tag.RelatedMachine]
		if !ok {
			bad("tag machine %q is not installed in this workspace", tag.RelatedMachine)
			continue
		}
		var hasTitle bool
		for _, cf := range tagMachine.CardFields {
			if cf.Role == domain.CardFieldRoleTitle {
				hasTitle = true
			}
			if cf.Role != domain.CardFieldRoleColor {
				continue
			}
			f, _ := tagMachine.FieldByID(cf.Field)
			if f.Type != domain.FieldTypeStatus {
				bad("%s.%s has the color role, so it must be a status field whose options are the palette", tagMachine.ID, cf.Field)
				continue
			}
			for _, o := range f.Options {
				if !domain.IsTagColor(o) {
					bad("%s.%s offers %q, which is not in the palette %v", tagMachine.ID, cf.Field, o, domain.KnownTagColors)
				}
			}
		}
		if !hasTitle {
			bad("%s declares no card_fields entry with the title role, so a tag would have no name to draw", tagMachine.ID)
		}
	}
	if len(issues) > 0 {
		return &ValidationError{Issues: issues}
	}
	return nil
}

func validateRelationTargets(machines []*domain.Machine) error {
	known := make(map[string]bool, len(machines))
	for _, m := range machines {
		known[m.ID] = true
	}

	var issues []string
	for _, m := range machines {
		for _, f := range m.Fields {
			if !f.IsReference() {
				continue
			}
			if !known[f.RelatedMachine] {
				issues = append(issues, fmt.Sprintf("machine %q field %q: relation target %q is not a machine in this application", m.ID, f.ID, f.RelatedMachine))
			}
		}
	}
	if len(issues) > 0 {
		return &ValidationError{Issues: issues}
	}
	return nil
}

// validateConstraintTargets checks, once every Machine is loaded, that each Constraint's
// block_if actually names a real related Machine and Field -- and that the related field is
// itself a relation pointing back to this Machine, otherwise "related_field" wouldn't identify
// which of the related Machine's records belong to the record being transitioned.
func validateConstraintTargets(machines []*domain.Machine) error {
	byID := make(map[string]*domain.Machine, len(machines))
	for _, m := range machines {
		byID[m.ID] = m
	}

	var issues []string
	for _, m := range machines {
		for _, c := range m.Constraints {
			related, ok := byID[c.BlockIf.RelatedMachine]
			if !ok {
				issues = append(issues, fmt.Sprintf("machine %q constraint %q: block_if.related_machine %q is not a machine in this application", m.ID, c.ID, c.BlockIf.RelatedMachine))
				continue
			}

			relatedField, ok := related.FieldByID(c.BlockIf.RelatedField)
			if !ok {
				issues = append(issues, fmt.Sprintf("machine %q constraint %q: block_if.related_field %q is not a field of machine %q", m.ID, c.ID, c.BlockIf.RelatedField, related.ID))
			} else if relatedField.Type != domain.FieldTypeRelation || relatedField.RelatedMachine != m.ID {
				issues = append(issues, fmt.Sprintf("machine %q constraint %q: block_if.related_field %q must be a relation field on %q pointing back to %q", m.ID, c.ID, c.BlockIf.RelatedField, related.ID, m.ID))
			}

			if _, ok := related.FieldByID(c.BlockIf.Condition.Field); !ok {
				issues = append(issues, fmt.Sprintf("machine %q constraint %q: block_if.condition.field %q is not a field of machine %q", m.ID, c.ID, c.BlockIf.Condition.Field, related.ID))
			}
		}
	}
	if len(issues) > 0 {
		return &ValidationError{Issues: issues}
	}
	return nil
}

// stage is one named validation over a loaded Workspace.
type stage struct {
	name string
	run  func() error
}

// runStages runs every stage and returns one ValidationError holding what all of them found, or nil. A stage
// that panics is reported as a failure of that stage rather than taking the process down: a validator reading
// a Machine another stage already found malformed is exactly the input that tends to expose a nil it assumed
// away, and "one broken Workspace must not stop the others" includes the load itself.
func runStages(stages []stage) error {
	var issues []string
	for _, st := range stages {
		issues = append(issues, runStage(st)...)
	}
	if len(issues) == 0 {
		return nil
	}
	return &ValidationError{Issues: issues}
}

func runStage(st stage) (issues []string) {
	defer func() {
		if r := recover(); r != nil {
			issues = []string{fmt.Sprintf("validation stage %q panicked: %v -- the metadata it was reading is malformed in a way no earlier check caught", st.name, r)}
		}
	}()
	err := st.run()
	if err == nil {
		return nil
	}
	var ve *ValidationError
	if errors.As(err, &ve) {
		return ve.Issues
	}
	return []string{err.Error()}
}

// validateParentActors is the cross-Machine half of parent_actor: the Field it names must exist on the Machine
// `via` points at, and must be a reference to a person (the only thing an actor can equal).
func validateParentActors(machines []*domain.Machine) error {
	byID := make(map[string]*domain.Machine, len(machines))
	for _, m := range machines {
		byID[m.ID] = m
	}
	var issues []string
	for _, m := range machines {
		for _, p := range m.Permissions {
			if p.ParentActor == nil {
				continue
			}
			via, ok := m.FieldByID(p.ParentActor.ViaField)
			if !ok || via.Type != domain.FieldTypeRelation {
				continue // reported per Machine by validateParentActorVia
			}
			parent, ok := byID[via.RelatedMachine]
			if !ok {
				continue // reported by validateRelationTargets
			}
			f, ok := parent.FieldByID(p.ParentActor.ActorField)
			switch {
			case !ok:
				issues = append(issues, fmt.Sprintf("machine %q permission %q: parent_actor.field %q is not a field of %q, which %q points at", m.ID, p.ID, p.ParentActor.ActorField, parent.ID, p.ParentActor.ViaField))
			case f.Type != domain.FieldTypePerson:
				issues = append(issues, fmt.Sprintf("machine %q permission %q: parent_actor.field %q on %q must be a person field, got %q -- an actor can only equal a person", m.ID, p.ID, p.ParentActor.ActorField, parent.ID, f.Type))
			}
		}
	}
	if len(issues) > 0 {
		return &ValidationError{Issues: issues}
	}
	return nil
}

// validateCopyTargets holds a copy_records rule to the Machines it names: the template rows (from) are picked by a relation to
// the same Machine the new record's own matches, the copies (into) point back through a relation to this Machine, each carried
// Field exists on both sides with one type, and nothing the copies require is left unfilled.
func validateCopyTargets(machines []*domain.Machine) error {
	byID := map[string]*domain.Machine{}
	for _, m := range machines {
		byID[m.ID] = m
	}
	var issues []string
	for _, m := range machines {
		for _, e := range m.Events {
			c := e.Then.Copy
			if e.Then.Name != domain.ServiceCopyRecords || c == nil {
				continue
			}
			where := fmt.Sprintf("machine %q: event %q: copy", m.ID, e.ID)
			from, into := byID[c.From], byID[c.Into]
			if from == nil || into == nil {
				issues = append(issues, fmt.Sprintf("%s: from %q and into %q must both be machines of this workspace", where, c.From, c.Into))
				continue
			}
			equals, _ := m.FieldByID(c.Equals)
			if f, ok := from.FieldByID(c.Where); !ok || f.RelatedMachine != equals.RelatedMachine {
				issues = append(issues, fmt.Sprintf("%s: where %q must be a relation of %q to %q, as equals is", where, c.Where, from.ID, equals.RelatedMachine))
			}
			if f, ok := into.FieldByID(c.Via); !ok || f.Type != domain.FieldTypeRelation || f.RelatedMachine != m.ID {
				issues = append(issues, fmt.Sprintf("%s: via %q must be a relation of %q to this machine", where, c.Via, into.ID))
			}
			for _, to := range slices.Sorted(maps.Keys(c.Fields)) {
				target, okTo := into.FieldByID(to)
				source, okFrom := from.FieldByID(c.Fields[to])
				switch {
				case !okTo || !okFrom:
					issues = append(issues, fmt.Sprintf("%s: fields: %s: %s -- one of them is not a field", where, to, c.Fields[to]))
				case target.Type != source.Type || target.RelatedMachine != source.RelatedMachine || !slices.Equal(target.Options, source.Options):
					issues = append(issues, fmt.Sprintf("%s: fields: %s is %s and %s is %s: a value is copied between fields of one kind", where, to, target.Type, c.Fields[to], source.Type))
				}
			}
			for _, f := range into.Fields {
				if _, carried := c.Fields[f.ID]; f.Required && f.Default == nil && f.ID != c.Via && !carried {
					issues = append(issues, fmt.Sprintf("%s: %q requires %q, which the copy does not fill", where, into.ID, f.ID))
				}
			}
		}
	}
	if len(issues) > 0 {
		return fmt.Errorf("invalid metadata:\n  - %s", strings.Join(issues, "\n  - "))
	}
	return nil
}

// declaredTimezone reads a `timezone:` value; empty declares none.
func declaredTimezone(where, value string) (*time.Location, []string) {
	if value == "" {
		return nil, nil
	}
	zone, ok := domain.ParseTimezone(value)
	if !ok {
		return nil, []string{fmt.Sprintf("%s: timezone %q is not hours from UTC between -12 and +14, such as +7, -3 or +5:30", where, value)}
	}
	return zone, nil
}

// stampTimezones gives every Application and Machine the timezone that applies to it: the Application's own, or else the
// Workspace's.
func stampTimezones(workspace *time.Location, apps []domain.Application, machines []*domain.Machine) {
	own := map[string]*time.Location{}
	for i := range apps {
		if apps[i].Zone == nil {
			apps[i].Zone = workspace
		}
		own[apps[i].ID] = apps[i].Zone
	}
	for _, m := range machines {
		if m.Zone = own[m.ApplicationID]; m.Zone == nil {
			m.Zone = workspace
		}
	}
}
