package domain

// PageWidthFull is a screen that takes the whole width of the window (`width: full` on a navigation item, or on a runtime page, the
// builder route N4): the page and the top bar lose the 1180px column the shell centres every other screen in. Absent means the column, which is what
// every screen was before the key existed. A closed set of one value beyond the default, so a typo fails the load instead of drawing a narrow page.
const PageWidthFull = "full"

// KnownPageWidths is the values `width:` may take.
var KnownPageWidths = map[string]bool{PageWidthFull: true}

// NavBadgeDatasetPrefix starts a navigation item's `badge:` that names a Dataset of the Application (`badge: ds_pending`): the item shows how many records
// that Dataset selects for the viewer now (Apps Builder Fase 8c), and nothing while there are none. Anything else is one of KnownNavigationBadges.
const NavBadgeDatasetPrefix = "ds_"

// NavBadgeApprovalInboxPending is the one live count a navigation item may request: the
// signed-in identity's own pending-approval count (already computed by
// composition.ApprovalInbox). Named as a
// constant rather than a free string so a typo in metadata fails validation instead of silently
// rendering no badge.
const NavBadgeApprovalInboxPending = "approval_inbox_pending"

// KnownNavigationBadges is the closed set of badge kinds a NavigationItem may declare -- the
// same static-seam posture as KnownFieldTypes and KnownActions (007 §14): a navigation item
// naming a badge the runtime does not realize would silently show nothing, which is worse than
// no badge declared at all.
// Who a Workspace-level page opens to (`open_to:` on a navigation item of the Workspace manifest). Absent means
// OpenToAdmin, which is what every such page was before the key existed, so adding it moves nothing. A closed set of
// two because the Workspace has two roles; an Application's own pages are gated by that Application's roles and take
// no such key.
const (
	OpenToAdmin  = "admin"
	OpenToMember = "member"
)

// KnownOpenTo is the closed set a Workspace page's `open_to:` may name.
var KnownOpenTo = map[string]bool{OpenToAdmin: true, OpenToMember: true}

var KnownNavigationBadges = map[string]bool{
	NavBadgeApprovalInboxPending: true,
}

// NavigationItem is one destination in the Application's own menu (004 §Navigation Metadata,
// 006 §Navigation: "menus, breadcrumbs, tabs, shortcuts, contextual links, quick actions").
//
// It is a declared pointer to an already-existing route, not something that generates a route
// the way declaring a Machine generates that Machine's own CRUD page -- most of this
// Application's real destinations (/calendar, /approval-inbox, ...) are bespoke composed
// routes in internal/web, not generic Machine pages, so a navigation schema here can only name
// *where to go*, never *what's there* (006 §Navigation: "must remain separate from business
// execution and physical data access"). Route existence is therefore not cross-checked against
// anything at load time, the one field this package cannot validate the way it validates a
// Constraint's related Field -- routes are a runtime/internal/web concern, not a metadata one.
type NavigationItem struct {
	ID    string
	Label string
	Route string
	// Group is the per-Application submenu this item belongs to (e.g. "Document Approval"),
	// matching the old design's own per-Application nav list. Empty means the item
	// renders flat at the top level (e.g. "Home"), not inside a dropdown.
	Group string
	// Priority orders items within their own Group (and orders ungrouped items among
	// themselves); ties keep declaration order.
	Priority int
	// Badge, if non-empty, must be one of KnownNavigationBadges -- the live count the runtime
	// renders next to this item's label.
	Badge string
	// HomeCard marks the one navigation item Workspace Home's own Application card should link
	// to (rendering.WorkspaceHomePage) -- at most one item across an Application's navigation may
	// set this. It exists so that card's route comes from metadata (001 Principle #3 Metadata
	// First, #8 Reference over Duplication) instead of being retyped as a literal in
	// workspacehome.templ, which is exactly the drift internal/conformance's
	// TestWorkspaceHomeHasNoHardcodedApplicationRoute now catches. No item marked: Workspace Home
	// falls back to linking at itself ("/home"), never a guessed Application route.
	HomeCard bool
	// Title is the heading the destination screen renders for *itself* -- its own <h1> -- and
	// Description the sentence under it. Both optional. **Title stays exactly as declared** -- the
	// resolution lives in Heading below, because "did an author write this heading" is the question
	// metadata.ExplainNavigation has to answer precisely. Historically a screen with no Title fell back
	// to Label (rendering.titleByID), which is what every screen did unconditionally until.
	// They are separate from Label because they answer a different question, and the design
	// is where that stopped being theoretical: its Approval Inbox is labelled "Inbox" in the menu
	// and headed "Pending my approval" on the page. A menu entry has to be short enough to sit in
	// a tab strip and a 4-column bottom bar; a heading is the screen telling you what you are
	// looking at, and the two are only the same string by coincidence. Forcing them to be one
	// meant every screen's heading was constrained by how it had to read in a bottom bar.
	// Description had no home at all before this -- every screen's own subtitle was a literal in
	// its .templ (approvalinbox.templ carried two), which is the metadata-hardcoding violation
	// CLAUDE.md's decision path describes, hiding in the one place the label gate could not see:
	// a sentence is not a Title-Case phrase, so nothing matched it.
	Title string
	// Heading is what a screen's own <h1> says: Title when an author declared one, Label otherwise.
	//
	// **A separate field rather than Title overwritten, and the difference is load-bearing.** The first
	// attempt stamped Title = Label when Title was empty, which destroyed the one fact a
	// reader needs: *whether an author wrote this heading*. metadata.ExplainNavigation then had to guess
	// it from `Title == Label`, a heuristic that is simply wrong for a screen whose heading legitimately
	// equals its menu label. It also doubled the population of
	// conformance.TestRenderingHasNoHardcodedPageHeading, which compares against *declared* strings --
	// with every label stamped as a title, that gate started flagging what the label gate already owns.
	//
	// So Title stays exactly as declared (possibly empty), Heading carries the resolved answer, and the
	// inference is both exact and explainable (domain.DerivationNavTitle). Resolved in
	// metadata.LoadApplication, before AllNavigation freezes -- see the comment there.
	Heading     string
	Description string
	// SettingsHub marks the one navigation item that *is* an Application's Settings landing page -- at most one per Application,
	// validated the same way HomeCard is. Its own Label/Title/Description/Route/Icon are what the
	// Application chrome's "Settings" link and the hub page's own heading read, the same "declare
	// it once, read it everywhere" shape HomeRoute already established.
	SettingsHub bool
	// SettingsHubMember marks any *other* item reached from that hub (e.g. the Permissions page)
	// rather than from the main menu -- mutually exclusive with SettingsHub on one item, and
	// excluded from appshell.templ's tab strip / bottom bar exactly like the hub root is.
	//
	// Deliberately a bool, not a string naming which section it sits under: Configuration is the one
	// section an Application's own items fill, and a classification value would declare a fact
	// metadata does not yet have two real answers for. Access is not declared at all -- it is derived
	// from Application.Roles by internal/composition/appsettings.go, so an Application emptying its
	// roles cannot leave a dead-looking row behind.
	SettingsHubMember bool
	// VisibleTo (`visible_to: [role, ...]`, Apps Builder Fase 8b) limits who is offered this item and may open its address to the Application
	// roles it names (the Application's own `roles:`); empty is everyone who may open the Application. The menu leaves the item out and the
	// route answers 403 for anyone else, both reading this one declaration; a Workspace admin is not held back (they could rewrite it).
	VisibleTo []string
	// Parent (`parent: nav_x`, Apps Builder Fase 8a) hangs this item under another item of the same Application, one level only: the menu
	// draws it in its parent's own list and not in the row of top-level tabs, and the page it opens marks its parent as where you are. The parent is a
	// top-level item of the same list (never itself, never an item that has a parent), which also rules out a cycle. Empty is a top-level item.
	Parent string
	// NotInMenu (`in_menu: false`) is a screen reached from another screen rather than from the menu: the
	// "New contract" form a list's action opens. It keeps its route and is resolved by id like any item
	// (Application.AllNavigation); only the Application's menu leaves it out.
	NotInMenu bool
	// Width (`width: full`) says the screen is drawn the full width of the window; empty is the shell's centred column. See PageWidthFull.
	Width string
	// RecordOf (`record_of: mch_x`, plan B1) makes this page one record's page: it is opened at
	// `/pages/<id>/<record id>`, reads the record as `$parameters.id`, draws its own heading, and is no menu entry. Every
	// link to a record of that Machine opens it (Machine.RecordPage).
	RecordOf string
	// BackTo (`back_to: nav_contracts`, on a `record_of:` page) is the screen of the same Application a person
	// goes back to once the record this page is about is gone: deleting it from its own page lands there, not on a
	// page that no longer has a record.
	BackTo string
	// Icon must be one of KnownIcons, the same convention as Application.Icon. It was a single
	// literal character earlier -- see KnownIcons for why that convention ended and what
	// a name buys over a glyph.
	//
	// Rendered by appShell's mobile bottom bar (the old design's "Menu Navigasi":
	// "untuk mobile ada di bagian bawah berupa bottom bar menu, dengan 3-4 icon") -- the desktop
	// row stays plain text links, so an item with no Icon still renders fully there. Optional:
	// only the items a bottom bar actually shows (appshell.templ's bottomBarItems) need one.
	Icon string
	// Page, when non-nil, is the screen's declared body (`page:`, 007 §12.4). The item's route must be
	// `/pages/<ID>`, which the one generic handler renders; its header still comes from Heading and
	// Description above, so a Page never restates them (001 #8). Nil is every item that existed before the
	// key did, and means a bespoke Go screen renders the route.
	Page *PageNode
	// OpenTo says who may open a Workspace-level page: OpenToAdmin (also what empty means) or OpenToMember, any active
	// member of the Workspace. Only a page of the Workspace's own navigation takes it. It decides who may *open* the
	// page; what is drawn inside for each viewer is `when:`. A member-open page reads its Datasets with no Application
	// role check, so it is the author's statement that those figures are for every member (read permissions are D5).
	OpenTo string
	// SettingsSection, when set, makes this item a row of the NavList of that section (a domain.KnownNavSections member);
	// SettingsGroup is the heading it sits under, and groups appear in the order their first row is declared. Priority
	// orders rows inside a group, as it does everywhere. Declared on the runtime's own screens, which is where the
	// Workspace settings sections live.
	SettingsSection string
	SettingsGroup   string
	// Placeholder marks a row for a section that does not exist yet (General, Authentication): it is listed, said to be
	// not built, and linked to nothing, so there is no destination to declare and Route may be empty.
	Placeholder bool
	// SidebarOnly keeps a row out of the page-wide variant: the sidebar's "Danger zone" jumps to a section the hub itself
	// already draws.
	SidebarOnly bool
	// SettingsCurrent names the settings row this screen sits under, when it is not itself a row: a Group's own screen
	// marks "Groups" as where the viewer is. Empty means the screen's own id.
	SettingsCurrent string
	// ViewGroup (`view_group: vg_tasks`) makes this screen one arrangement of that Application ViewGroup: it draws the group's
	// header (title, summary, the switch between arrangements, the scope control) instead of its own heading, and the group's
	// scope parameter is carried by every link between its members.
	ViewGroup string
	// ScopeOnly (`scope_of: vg_tasks`, which also sets ViewGroup) says the screen is about one record of that group's scope
	// without being one of its arrangements: it draws the title and the scope control, and neither the counts nor the switch.
	ScopeOnly bool
	// SummaryCounts (`summary: counts`) says the group's header words this screen with the group's counts ("11 tasks · grouped
	// by List · 2 complete") instead of its own Description, for the arrangements that show every record.
	SummaryCounts bool
	// OwnsHeading says the page draws its own heading (a record's name), so the generic header is not drawn above it.
	OwnsHeading bool
	// RecordSource, on a runtime screen that is one record's page, names the registry.RuntimeSources entry the record
	// comes from; the route's id is that record's, and an id the source does not provide is a 404.
	RecordSource string
	// RecordParam is the name the page reads the route's id under (`$parameters.<name>`); empty means "id".
	RecordParam string
}

// HomeCardRoute returns the route of items' one HomeCard item, or "" if none is marked --
// internal/web/workspacehome.go's own caller decides the fallback ("/home"), since a sensible
// default belongs with the handler that already knows "/home" always resolves, not duplicated
// here.
func HomeCardRoute(items []NavigationItem) string {
	for _, item := range items {
		if item.HomeCard {
			return item.Route
		}
	}
	return ""
}

// ResolveNavigationHeadings fills each item's Heading: its Title when declared, its Label otherwise.
//
// A `domain` function rather than a `metadata` one for a plane reason, not a taste one: `internal/metadata`
// calls it at load (005 Phase 4 owns the inference), and **`internal/rendering` is forbidden from
// importing `internal/metadata`**, so a rendering test building a Workspace fixture by hand could not
// otherwise reach the resolution. One implementation both planes call is 001 #8; two would be the
// "fixture looser than the real thing" failure this repo has found three times.
//
// Asking a fixture to hand-write Heading was the alternative, and it is the inversion
// TestMachineFixturesPassProductionValidation's own comment rejects for RelatedMachine: an inference the
// runtime makes is not something a fixture should be asked to know.
//
// Idempotent, so calling it twice is harmless -- a fixture may hand it an already-resolved list.
func ResolveNavigationHeadings(items []NavigationItem) {
	for i := range items {
		items[i].Heading = items[i].Title
		if items[i].Heading == "" {
			items[i].Heading = items[i].Label
		}
	}
}
