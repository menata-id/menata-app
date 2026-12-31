package web

import (
	"bytes"
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/go-chi/chi/v5"
	"menata.app/internal/authorization"
	"menata.app/internal/config"
	"menata.app/internal/data"
	"menata.app/internal/domain"
	"menata.app/internal/pdf"
	"menata.app/internal/storage"
)

// This file measures what one authenticated request actually costs in queries, through the real
// router with its real middleware chain -- the thing the log claimed to report and did not.
//
// It exists because the 2026-09-22 log review could not answer "how many queries is a page?"
// from the log, and answering it by reading the call chain produced a number nobody could check.
// Every other test in this package mounts one handler on a bare chi router, which is right for
// testing that handler and useless here: the cost being measured is mostly middleware, and a bare
// router has none of it.
//
// The number is read out of queryDiagnostics' own log line rather than from an instrumented copy
// of it, so what this asserts is exactly what production prints. If the two ever diverge, this
// test is measuring the wrong thing and should fail rather than reassure.

// maxQueriesPerAuthenticatedPage bounds the queries one simple authenticated page may issue.
//
// The number is measured, not chosen, in the same spirit as conformance's maxHandlerLines: /home
// issued seventeen queries before the 2026-09-22 identity work and twelve after, and this ceiling
// leaves an honest page room without leaving room for a re-introduced duplicate read. Raising it
// should be a deliberate act in a commit that says why -- a page quietly costing twice what it
// did is precisely the drift this whole exercise was about.
//
// **It moved 12 -> 14 -> 13 in one day, and both moves are worth keeping.** The first figure was
// measured against a fixture Workspace carrying Machines and no Applications; against the real
// installed Workspace /home also counts each Application's summary Machine, which is two more
// queries it genuinely needs (`mch_document count`, `mch_task count`) -- so 14 was not the page
// getting worse, it was the first measurement being of something thinner than production. 13 is
// the real improvement: GetMembership stopped answering "which Groups is this one person in" by
// reading every Group in the Workspace (data.GroupsForMember).
//
// **13 -> 10 on 2026-10-17.** Installing Example Studio's two Applications into `default` took /home to 14, because it
// counted each Application's summary Machine with its own statement -- every Application installed made the page one
// query dearer. Store.CountRecordsByMachine counts them all in one, so the page no longer grows with the Applications
// a Workspace holds, and the ceiling drops to what it now costs.
const maxQueriesPerAuthenticatedPage = 10

var queryCountPattern = regexp.MustCompile(`queries=(\d+) reads=(\d+) repeated=(\d+)`)

// TestAuthenticatedPageQueryCost measures /home end to end and fails if it costs more than the
// budget or repeats a read it already made.
func TestAuthenticatedPageQueryCost(t *testing.T) {
	h, cookie := newRouterTestSetup(t, "querycost")

	req := httptest.NewRequest(http.MethodGet, "/home", nil)
	req.AddCookie(&http.Cookie{Name: authorization.SessionCookieName, Value: cookie})

	queries, reads, repeated, line := serveAndCount(t, h, req)
	t.Logf("/home: %s", line)

	if queries == 0 {
		t.Fatal("/home issued no queries at all -- the diagnostic is not installed, so this test is measuring nothing")
	}
	if queries != reads {
		t.Errorf("/home: queries=%d but reads=%d -- %d statement(s) were issued by something that did not name itself\n"+
			"  the gap is the blind spot data.QueryTracer exists to expose: find the query and give it a\n"+
			"  readLogFrom(ctx).record(...) target, rather than letting the breakdown stay incomplete",
			queries, reads, queries-reads)
	}
	if queries > maxQueriesPerAuthenticatedPage {
		t.Errorf("/home issued %d queries, over the %d-query budget\n"+
			"  a page this expensive is usually re-resolving identity or Workspace that a middleware\n"+
			"  already resolved for this request -- check ctx before adding a cache",
			queries, maxQueriesPerAuthenticatedPage)
	}
	if repeated > 0 {
		t.Errorf("/home repeated %d read(s) it had already made: %s\n"+
			"  a request-scoped value read twice is the duplication composition.Loader and the ctx-carried\n"+
			"  identity both exist to remove", repeated, line)
	}
}

// maxQueriesPerNavBadge bounds the nav badge's own endpoint, which is deliberately far tighter
// than a page's: it renders one integer, it fires on every page carrying it (a third of all
// requests in the 2026-09-22 log), and it used to compose the entire Approval Inbox -- activity
// log, member names, SLA-breach *writes* and all -- to produce that integer.
const maxQueriesPerNavBadge = 8

// TestNavBadgeQueryCost holds the pending-approval badge to a cost proportionate to what it
// renders, and asserts it stays a read.
func TestNavBadgeQueryCost(t *testing.T) {
	h, cookie := newRouterTestSetup(t, "navbadge")
	logHealthyPolls = true // a healthy poll is otherwise unlogged, and this test reads its line
	t.Cleanup(func() { logHealthyPolls = false })

	req := httptest.NewRequest(http.MethodGet, "/api/approval-inbox/pending-count", nil)
	req.AddCookie(&http.Cookie{Name: authorization.SessionCookieName, Value: cookie})

	queries, _, repeated, line := serveAndCount(t, h, req)
	t.Logf("nav badge: %s", line)

	if queries > maxQueriesPerNavBadge {
		t.Errorf("the nav badge issued %d queries, over the %d-query budget\n"+
			"  it renders a single integer; composing a whole screen to produce one is what this\n"+
			"  budget exists to catch (composition.PendingApprovalCount, not ApprovalInbox)",
			queries, maxQueriesPerNavBadge)
	}
	if repeated > 0 {
		t.Errorf("the nav badge repeated %d read(s): %s", repeated, line)
	}
}

// minSweptRoutes guards this sweep the way conformance's `checked == 0` guards its own static
// checks: a refactor that changed how routes are registered would leave the AST scan finding
// nothing and the sweep passing while exercising zero routes. The number is below today's count
// so ordinary route churn does not trip it, and far above zero so silence fails.
const minSweptRoutes = 8

// getSweepRatchet grandfathers the routes that already violate the two invariants, each with what
// it violated when the sweep was written (2026-09-22). **The list may only shrink.**
//
// It is a ratchet for the same reason TestRenderingUsesProjectionNotRawValues is one: the gate was
// worth having before the routes it found were fixed, and holding it hostage to fixing them first
// is how a check that would have prevented the next instance ends up not existing. Adding an entry
// is not the way to make this pass -- an entry left behind after its route is fixed fails too, so
// the list cannot quietly stop meaning anything.
//
// **IT IS EMPTY, AND THAT IS ITS MOST USEFUL STATE, NOT ITS RETIREMENT.** An empty ratchet is an
// ordinary gate: the next route that repeats a read or issues an unnamed query fails outright,
// with no list to be added to. Deleting the map would delete that.
//
// It went seven -> zero on 2026-09-22, and the shape of how is the part worth keeping. Before the
// sweep existed, two routes of fifty-four were checked -- both of them ones that had just been
// worked on. The sweep found seven more with the same disease, and the seven turned out to have
// **five causes between them**, four of which reached more than one route at once:
//
//	ten read methods in internal/data carried no record() target  -> every `unnamed=`
//	requireWorkspaceAdmin re-read a membership resolveIdentity had -> all three admin screens
//	GetMembership read every Group to find one person's           -> data.GroupsForMember
//	loadWorkspaceChoices fetched one Workspace per membership     -> the only true N+1 found
//	composition.Loader's ListGroups was its one un-memoized read   -> the wizard and its fragment
//
// None of it was visible in the log the day before, which had been printing `repeated=0` for these
// same routes because the diagnostic was registered below the middleware it needed to count.
var getSweepRatchet = map[string]string{}

// TestNoGetRouteRepeatsAReadOrLeavesOneUnnamed sweeps every authenticated GET route that needs no
// path parameter and holds all of them to the two invariants.
//
// WHY A SWEEP AND NOT MORE BUDGETS. The two tests above assert a *number* for one route each,
// which is a threshold someone chose and which will rot; extending that shape to all fifty-four
// routes would produce fifty-four numbers to maintain and an invitation to raise whichever one
// fails. These two properties are different in kind -- they are invariants, with one correct
// value that does not depend on how much data exists:
//
//   - `queries == reads`: every statement named itself, so the breakdown beside it is complete.
//   - `repeated == 0`: nothing was read twice. composition.Loader memoizes within a request and
//     the identity resolves once on ctx, so on a GET there is nothing left that legitimately
//     re-reads. (A write is exempt -- see anomalyPrefix -- which is why this sweep is GET only.)
//
// Routes are discovered by parsing router.go rather than listed here, so a route added tomorrow is
// covered without anyone remembering to add it. That is the failure this sweep exists to prevent:
// before it, two routes of fifty-four were checked, which is a kind of coverage that reassures
// more than it protects.
func TestNoGetRouteRepeatsAReadOrLeavesOneUnnamed(t *testing.T) {
	h, cookie := newRouterTestSetup(t, "getsweep")

	swept, skipped := 0, []string{}
	for _, route := range authenticatedGetRoutes(t) {
		req := httptest.NewRequest(http.MethodGet, route, nil)
		req.AddCookie(&http.Cookie{Name: authorization.SessionCookieName, Value: cookie})

		rec := httptest.NewRecorder()
		var buf bytes.Buffer
		previous, flags := log.Writer(), log.Flags()
		log.SetOutput(&buf)
		log.SetFlags(0)
		h.ServeHTTP(rec, req)
		log.SetOutput(previous)
		log.SetFlags(flags)

		// A route this fixture cannot reach (no Application installed, no seeded record) tells us
		// nothing about its query shape. Recorded rather than passed over silently: an honest
		// sweep says what it did not cover.
		if rec.Code != http.StatusOK {
			skipped = append(skipped, fmt.Sprintf("%s (%d)", route, rec.Code))
			continue
		}
		line := diagnosticLine(buf.String())
		if line == "" {
			skipped = append(skipped, route+" (no diagnostic)")
			continue
		}
		swept++

		queries, reads, repeated := parseCounts(line)
		clean := queries == reads && repeated == 0
		grandfathered, inRatchet := getSweepRatchet[route]

		if inRatchet {
			if clean {
				t.Errorf("%s is in getSweepRatchet (%q) but now satisfies both invariants -- remove the entry\n"+
					"  the list may only shrink, and an entry left behind is one nobody is checking",
					route, grandfathered)
				continue
			}
			// Logged, not silent: a grandfathered route is still being measured every run, and
			// the whole value of a ratchet is seeing whether its entries are getting better or
			// worse before someone gets round to them.
			t.Logf("still grandfathered %s: %s", route, line)
			continue
		}
		if queries != reads {
			t.Errorf("%s: queries=%d reads=%d -- %d statement(s) named nothing\n  %s\n"+
				"  give the query a readLogFrom(ctx).record(...) target. Adding this route to\n"+
				"  getSweepRatchet is not the way to pass",
				route, queries, reads, queries-reads, line)
		}
		if repeated > 0 {
			t.Errorf("%s: repeated=%d -- a GET read the same target twice\n  %s\n"+
				"  composition.Loader memoizes within a request and the identity resolves once on ctx;\n"+
				"  a repeat on a read path means something bypassed both, usually a per-row query in a loop",
				route, repeated, line)
		}
	}

	for route := range getSweepRatchet {
		if !sweptRoute(route, skipped) {
			continue
		}
		t.Errorf("getSweepRatchet names %s, which this sweep never exercised -- the entry protects nothing", route)
	}

	t.Logf("swept %d GET routes; not exercised by this fixture: %v", swept, skipped)
	if swept < minSweptRoutes {
		t.Fatalf("only %d routes were actually exercised (want >= %d) -- this sweep is measuring far less than it appears to",
			swept, minSweptRoutes)
	}
}

// sweptRoute reports whether route was skipped rather than measured -- a ratchet entry for a
// route this fixture never reaches is protecting nothing and should say so.
func sweptRoute(route string, skipped []string) bool {
	for _, s := range skipped {
		if strings.HasPrefix(s, route+" ") {
			return true
		}
	}
	return false
}

// authenticatedGetRoutes returns the literal paths of every GET route registered inside router.go's
// authenticated group that takes **no** path parameter -- the ones this fixture can request as they
// stand.
//
// perRecordGetRoutes returns the complement: the `{...}` and `*` paths, which need a seeded record
// before they mean anything. They were simply dropped here until 2026-09-28, with that reason stated
// in place, and dropping them is how a live 404 on /machines/{machineID}/records/{id}/review survived
// a day in production -- twelve routes that no test exercised at all. TestPerRecordGetRoutes
// (routesweep_test.go) is what exercises them now, and it shares this parse so a route added tomorrow
// lands in one list or the other rather than in neither.
func authenticatedGetRoutes(t *testing.T) []string {
	t.Helper()
	return routerRoutes(t, "Get", false)
}

func perRecordGetRoutes(t *testing.T) []string {
	t.Helper()
	return routerRoutes(t, "Get", true)
}

// postRoutesByGroup is **every** POST router.go registers, mapped to the router it was registered on
// -- "pr"/"ar" for the authenticated groups, "r" for the public one.
//
// The receiver is returned rather than filtered on, and that is the whole design. A first attempt at
// the write-side sweep discovered only pr/ar routes, so moving a POST to the public router did not
// fail it -- the route simply left the population, which is the failure mode the sweep exists to
// catch. Mutation-testing found that on the first try. Returning every route and asserting *which*
// group each belongs in is what makes the move visible (routesweep_test.go).
func postRoutesByGroup(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, recv := range []string{"pr", "ar", "r"} {
		for _, path := range routerRoutesOn(t, "Post", recv) {
			out[path] = recv
		}
	}
	return out
}

// routerRoutes is the one parse of router.go every list comes from. method is the chi method name and
// withParams selects paths with or without a `{...}`/`*` segment.
func routerRoutes(t *testing.T, method string, withParams bool) []string {
	t.Helper()
	return routerRoutesMatching(t, method, withParams, true, "pr", "ar")
}

// routerRoutesOn returns one receiver's routes of one method, both parameterised and not.
func routerRoutesOn(t *testing.T, method, recv string) []string {
	t.Helper()
	return routerRoutesMatching(t, method, false, false, recv)
}

func routerRoutesMatching(t *testing.T, method string, withParams, filterParams bool, receivers ...string) []string {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "router.go", nil, 0)
	if err != nil {
		t.Fatalf("parse router.go: %v", err)
	}

	var routes []string
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != method || len(call.Args) != 2 {
			return true
		}
		// pr and ar are the authenticated group and its admin subgroup; r is the public router, whose
		// routes carry no session and so no identity cost to measure. Which of them a caller wants is
		// the caller's business -- the query sweeps want pr/ar, the POST sweep wants each in turn.
		recv, ok := sel.X.(*ast.Ident)
		if !ok || !slices.Contains(receivers, recv.Name) {
			return true
		}
		lit, ok := call.Args[0].(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		path := strings.Trim(lit.Value, `"`)
		if filterParams && strings.ContainsAny(path, "{*") != withParams {
			return true
		}
		routes = append(routes, path)
		return true
	})
	sort.Strings(routes)
	return routes
}

// diagnosticLine picks queryDiagnostics' own line out of captured log output.
func diagnosticLine(captured string) string {
	for _, l := range strings.Split(captured, "\n") {
		if queryCountPattern.MatchString(l) {
			return l
		}
	}
	return ""
}

// parseCounts reads the three numbers back out of a diagnostic line.
func parseCounts(line string) (queries, reads, repeated int) {
	m := queryCountPattern.FindStringSubmatch(line)
	if m == nil {
		return 0, 0, 0
	}
	queries, _ = strconv.Atoi(m[1])
	reads, _ = strconv.Atoi(m[2])
	repeated, _ = strconv.Atoi(m[3])
	return queries, reads, repeated
}

// serveAndCount runs one request through h and returns the counts queryDiagnostics logged for it.
func serveAndCount(t *testing.T, h http.Handler, req *http.Request) (queries, reads, repeated int, line string) {
	t.Helper()
	var buf bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&buf)
	flags := log.Flags()
	log.SetFlags(0)
	t.Cleanup(func() {
		log.SetOutput(previous)
		log.SetFlags(flags)
	})

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	// A redirect counts as a failure here too: /home redirecting to /login means the session was
	// rejected, and the two or three queries that got that far are not a page's cost.
	if rec.Code != http.StatusOK {
		t.Fatalf("%s returned %d (want 200) -- measuring a redirect or error page's query count would be meaningless\n%s",
			req.URL.Path, rec.Code, buf.String())
	}
	for _, l := range strings.Split(buf.String(), "\n") {
		m := queryCountPattern.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		queries, _ = strconv.Atoi(m[1])
		reads, _ = strconv.Atoi(m[2])
		repeated, _ = strconv.Atoi(m[3])
		return queries, reads, repeated, l
	}
	t.Fatalf("no queries= diagnostic line was logged for %s -- queryDiagnostics is not in the chain\n%s",
		req.URL.Path, buf.String())
	return 0, 0, 0, ""
}

// tracedTestPool is authTestPool with the query tracer production installs, which this file and
// only this file needs: authTestPool builds a bare pgxpool, so a request served through it issues
// untraced queries and queryDiagnostics logs nothing at all. That is harmless for every other
// test in this package -- none of them measures cost -- and fatal here, so the pool is built the
// way cmd/server builds it rather than borrowing one that differs from production in exactly the
// dimension under test. It mirrors db.Connect, which internal/web may not import (plane rule).
func tracedTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL to run internal/web's query-cost measurement")
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatalf("parse DATABASE_URL: %v", err)
	}
	cfg.ConnConfig.Tracer = data.NewQueryTracer()
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// newRouterTestSetup builds the *real* router over a real Workspace and returns it with a session
// cookie for a member of that Workspace.
func newRouterTestSetup(t *testing.T, name string) (http.Handler, string) {
	t.Helper()
	h, cookie, _, _, _, _, _ := routerSetupParts(t, name)
	return h, cookie
}

// routerSetupParts is the same fixture with its pieces returned, for the per-record sweep, which has
// to seed records into the very Workspace and store this builds (routesweep_test.go). Split rather
// than copied: two fixtures claiming to be "a real authenticated request" that drift apart is the
// same two-lists-that-drift failure this package already gates elsewhere.
func routerSetupParts(t *testing.T, name string) (http.Handler, string, context.Context, *data.Store, *storage.Store, domain.Workspace, string) {
	t.Helper()
	return routerSetupFor(t, name, "default")
}

// routerSetupFor is the fixture over one named manifest under metadata/workspaces/. Deps.Workspaces
// holds **every** installed manifest, the way production does, with the one under test also keyed by
// the throwaway Workspace's slug -- so a middleware that reasons across Workspaces (the owned-route
// set) sees what it sees in production, not a map of one.
func routerSetupFor(t *testing.T, name, manifest string) (http.Handler, string, context.Context, *data.Store, *storage.Store, domain.Workspace, string) {
	t.Helper()
	pool := tracedTestPool(t)
	store := data.NewStore(pool)
	cfg := config.Config{SessionSecret: name + "-secret", SecureCookies: false, TemplatePath: realLibrary(t)}
	ctx := context.Background()
	email := name + "@example.com"

	ws, err := store.CreateWorkspace(ctx, name, name)
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	cleanupAuthTest(t, pool, ws.ID, email)
	wsCtx := data.WithWorkspaceScope(ctx, ws.ID)

	actor, err := store.CreateRecord(wsCtx, "mch_user", map[string]any{"fld_email": email})
	if err != nil {
		t.Fatalf("CreateRecord(actor): %v", err)
	}
	if err := store.AddMember(ctx, ws.ID, actor.ID, email, "admin", ""); err != nil {
		t.Fatalf("AddMember: %v", err)
	}

	// The *real* installed Workspace, not testWorkspaceFor's Machine-ids-only stand-in: these
	// tests measure the middleware chain, and that chain resolves the current Application and its
	// navigation. A Workspace with no Applications would make several screens panic in
	// labelByID (they render a declared nav label) and would let requireApplicationAccess pass
	// trivially -- measuring a shape production never serves.
	machines, installed := loadRealMachinesFrom(t, manifest)
	installed.Slug = ws.Slug
	all := allInstalledWorkspaces(t)
	all[ws.Slug] = installed

	// A real role in each Application that declares a vocabulary, rather than pointing
	// cfg.AdminUserID at this member: the admin bypass would skip a branch every real request
	// takes, and the point here is to measure what a real member's request costs.
	for _, app := range installed.Applications {
		if len(app.Roles) == 0 {
			continue
		}
		if err := store.SetMemberAppRole(ctx, ws.ID, actor.ID, app.ID, app.Roles[0]); err != nil {
			t.Fatalf("SetMemberAppRole(%s): %v", app.ID, err)
		}
	}

	files, err := storage.NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("storage.NewStore: %v", err)
	}

	h := Routes(Deps{
		UserMachine:        machines[domain.UserMachineID],
		Store:              store,
		Files:              files,
		Cfg:                cfg,
		Workspaces:         all,
		DefaultWorkspaceID: ws.ID,
		Printer:            testPrinter(),
		StaticDir:          "../../static",
	})
	return h, sessionCookieValueForTest(t, cfg, actor.ID, 0), wsCtx, store, files, installed, actor.ID
}

// getSweepVariants are the query-string variants of a swept route whose cost differs from the bare
// route's. TestNoGetRouteRepeatsAReadOrLeavesOneUnnamed requests each route bare, so a branch behind
// ?tab=/?status= is reached by nothing: the log review of 2026-10-05 found 176 of 857 /approval-inbox
// visits repeating a read, and the bare route is clean. A named list rather than a discovery, because
// "which query strings change a handler's reads" is a judgement a scan of router.go cannot make.
var getSweepVariants = []string{
	"/approval-inbox?tab=assigned",
}

func TestNoGetRouteVariantRepeatsAReadOrLeavesOneUnnamed(t *testing.T) {
	h, cookie := newRouterTestSetup(t, "getvariants")
	for _, url := range getSweepVariants {
		req := httptest.NewRequest(http.MethodGet, url, nil)
		req.AddCookie(&http.Cookie{Name: authorization.SessionCookieName, Value: cookie})
		queries, reads, repeated, line := serveAndCount(t, h, req)
		if queries != reads {
			t.Errorf("%s: queries=%d reads=%d -- %d statement(s) named nothing\n  %s", url, queries, reads, queries-reads, line)
		}
		if repeated > 0 {
			t.Errorf("%s: repeated=%d -- the variant read the same target twice\n  %s", url, repeated, line)
		}
	}
}

var queryTimingPattern = regexp.MustCompile(`\] writes=\d+ db=([0-9.]+)ms total=([0-9.]+)ms method=[A-Z]+ status=(\d+|panic) route=\S+( ws=\S+)?( rid=\S+)?$`)

// TestDiagnosticLineReportsDurations holds the two timing fields the log review of 2026-10-05 found
// missing (it could say how many statements a page ran but never how long it took). db must be
// nonzero on a route that queries -- a tracer whose End never reports would print db=0.0ms on every
// line and read as a fast database -- and total, the handler's wall time, must cover it. Both sit at
// the end of the line so the positional fields a review script parses did not move.
func TestDiagnosticLineReportsDurations(t *testing.T) {
	h, cookie := newRouterTestSetup(t, "durations")
	req := httptest.NewRequest(http.MethodGet, "/approval-inbox", nil)
	req.AddCookie(&http.Cookie{Name: authorization.SessionCookieName, Value: cookie})
	_, _, _, line := serveAndCount(t, h, req)
	m := queryTimingPattern.FindStringSubmatch(strings.TrimSpace(line))
	if m == nil {
		t.Fatalf("diagnostic line carries no trailing `writes=N db=…ms total=…ms`:\n  %s", line)
	}
	db, _ := strconv.ParseFloat(m[1], 64)
	total, _ := strconv.ParseFloat(m[2], 64)
	if db <= 0 {
		t.Errorf("db=%vms on a route that issued queries -- QueryTracer.TraceQueryEnd is not reporting", db)
	}
	if total < db {
		t.Errorf("total=%vms is below db=%vms -- the two clocks disagree", total, db)
	}
}

// TestAWriteRequestIsNotReportedUnnamed is the write-side counterpart of the GET sweep, which by
// design cannot see one: /logout bumps the session generation (an UPDATE) and was marked
// ANOMALY(unnamed) on every call -- 24 of the 171 anomalies in the 2026-10-05 log review, and in all,
// 28 of 28 unnamed lines in that day's window were writes. `reads` counts reads, so before the
// tracer classified INSERT/UPDATE/DELETE a healthy write could not pass.
func TestAWriteRequestIsNotReportedUnnamed(t *testing.T) {
	h, cookie := newRouterTestSetup(t, "writeunnamed")
	req := httptest.NewRequest(http.MethodPost, "/logout", nil)
	req.AddCookie(&http.Cookie{Name: authorization.SessionCookieName, Value: cookie})
	req.AddCookie(&http.Cookie{Name: authorization.CSRFCookieName, Value: "write-test-token"})
	req.Header.Set("X-CSRF-Token", "write-test-token")
	var c routeCase
	_, _, _, line := serveAndCountStatus(t, h, req, &c)
	if c.status != http.StatusSeeOther {
		t.Fatalf("/logout returned %d (want 303) -- the request did not reach the handler", c.status)
	}
	if strings.Contains(line, "unnamed=") || strings.Contains(line, "ANOMALY") {
		t.Errorf("a write request was reported as an anomaly:\n  %s", line)
	}
	if strings.Contains(line, "writes=0") {
		t.Errorf("/logout reported no write -- the test is not reaching the UPDATE it stands for:\n  %s", line)
	}
}

// diagnosticLineFor drives one request through queryDiagnostics around h, mounted on a real chi
// router at pattern so the route pattern exists, and returns the line it logged.
func diagnosticLineFor(t *testing.T, pattern string, h http.HandlerFunc, method, target string) string {
	t.Helper()
	r := chi.NewRouter()
	r.Use(requestID) // the production pair, not chi's Recoverer: the harness once passed against a safety net production lacked
	r.Use(recoverRequest)
	r.Group(func(g chi.Router) {
		g.Use(queryDiagnostics)
		g.MethodFunc(method, pattern, h)
	})
	var buf bytes.Buffer
	flags := log.Flags()
	log.SetFlags(0)
	log.SetOutput(&buf)
	defer func() { log.SetOutput(os.Stderr); log.SetFlags(flags) }()
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(method, target, nil))
	for _, l := range strings.Split(buf.String(), "\n") {
		if strings.Contains(l, "queries=") {
			return l
		}
	}
	return ""
}

// TestDiagnosticLineCarriesMethodStatusAndRoutePattern: route= is the pattern, so /things/a and
// /things/b are one bucket; a request that never touched the database is still a line; and a
// handler's own status is the one reported.
func TestDiagnosticLineCarriesMethodStatusAndRoutePattern(t *testing.T) {
	line := diagnosticLineFor(t, "/things/{id}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}, http.MethodGet, "/things/abc")
	if line == "" {
		t.Fatal("a request with no queries logged nothing -- the zero-query traffic is still invisible")
	}
	for _, want := range []string{"queries=0 reads=0 repeated=0 /things/abc [] writes=0", "method=GET status=418 route=/things/{id}"} {
		if !strings.Contains(line, want) {
			t.Errorf("line lacks %q:\n  %s", want, line)
		}
	}
	if !queryTimingPattern.MatchString(line) {
		t.Errorf("line does not end in the documented trailing fields:\n  %s", line)
	}

	implicit := diagnosticLineFor(t, "/quiet", func(http.ResponseWriter, *http.Request) {}, http.MethodGet, "/quiet")
	if !strings.Contains(implicit, "status=200") {
		t.Errorf("a handler that wrote nothing is a 200:\n  %s", implicit)
	}
}

// TestDiagnosticLineNamesTheWorkspace: queryDiagnostics runs outside the middleware that resolves the
// Workspace, so ws= only appears if that middleware reports it back; a request that never reached a
// Workspace carries no ws= at all.
func TestDiagnosticLineNamesTheWorkspace(t *testing.T) {
	in := diagnosticLineFor(t, "/w", func(w http.ResponseWriter, r *http.Request) {
		data.NoteWorkspace(r.Context(), "acme")
	}, http.MethodGet, "/w")
	if !strings.HasSuffix(withoutRID(in), " route=/w ws=acme") {
		t.Errorf("a request inside a Workspace does not name it:\n  %s", in)
	}
	if !queryTimingPattern.MatchString(in) {
		t.Errorf("ws= broke the documented trailing fields:\n  %s", in)
	}
	// The wiring itself: currentWorkspace is what reports the slug, reading the identity's row.
	wired := diagnosticLineFor(t, "/w", func(w http.ResponseWriter, r *http.Request) {
		id := &requestIdentity{workspace: &data.Workspace{Slug: "acme"}}
		r = r.WithContext(context.WithValue(r.Context(), identityKey{}, id))
		currentWorkspace(nil, map[string]domain.Workspace{}, config.Config{})(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).ServeHTTP(w, r)
	}, http.MethodGet, "/w")
	if !strings.HasSuffix(withoutRID(wired), " route=/w ws=acme") {
		t.Errorf("currentWorkspace does not report the Workspace to the diagnostic line:\n  %s", wired)
	}
	out := diagnosticLineFor(t, "/w", func(http.ResponseWriter, *http.Request) {}, http.MethodGet, "/w")
	if strings.Contains(out, "ws=") {
		t.Errorf("a request outside any Workspace names one:\n  %s", out)
	}
}

// TestHealthyBadgePollsAreNotLogged: the two badge counts were half of all request lines. A plain 200
// is left out; the same route failing, or any other route, is still a line.
func TestHealthyBadgePollsAreNotLogged(t *testing.T) {
	const poll = "/api/notifications/unread-count"
	if line := diagnosticLineFor(t, poll, func(http.ResponseWriter, *http.Request) {}, http.MethodGet, poll); line != "" {
		t.Errorf("a healthy badge poll was logged:\n  %s", line)
	}
	failed := diagnosticLineFor(t, poll, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}, http.MethodGet, poll)
	if !strings.HasPrefix(failed, "ANOMALY(5xx) ") {
		t.Errorf("a failing badge poll must still be logged and marked:\n  %s", failed)
	}
	if line := diagnosticLineFor(t, "/home", func(http.ResponseWriter, *http.Request) {}, http.MethodGet, "/home"); line == "" {
		t.Error("an ordinary page must still be logged")
	}
}

// TestDiagnosticLineSurvivesAPanicAndMarksIt: the Recoverer above turns a panic into a 500 after this
// frame has unwound, so without the deferred log the most broken request was the one line missing.
// Measured 2026-10-05: eight routes panicked in four Workspaces and the diagnostic said nothing.
func TestDiagnosticLineSurvivesAPanicAndMarksIt(t *testing.T) {
	line := diagnosticLineFor(t, "/boom", func(http.ResponseWriter, *http.Request) { panic("boom") }, http.MethodGet, "/boom")
	if !strings.HasPrefix(line, "ANOMALY(panic) ") || !strings.Contains(line, "status=panic") {
		t.Errorf("a panicking request was not reported as one:\n  %s", line)
	}
}

func TestAnomalyPrefixMarksFailedRequests(t *testing.T) {
	for _, c := range []struct {
		method, status string
		repeated, gap  int
		want           string
	}{
		{"GET", "200", 0, 0, ""},
		{"GET", "404", 0, 0, ""}, // a 404 is an answer, not a failure
		{"GET", "500", 0, 0, "ANOMALY(5xx) "},
		{"POST", "503", 0, 0, "ANOMALY(5xx) "},
		{"GET", "panic", 0, 0, "ANOMALY(panic) "},
		{"GET", "500", 2, 1, "ANOMALY(5xx,unnamed,repeated) "},
		{"POST", "200", 2, 0, ""},
	} {
		if got := anomalyPrefix(c.method, c.status, c.repeated, c.gap); got != c.want {
			t.Errorf("anomalyPrefix(%s, %s, %d, %d) = %q, want %q", c.method, c.status, c.repeated, c.gap, got, c.want)
		}
	}
}

// testPrinter is the host's real headless browser when it has one (PDF_BROWSER or one on PATH), else a printer with none.
func testPrinter() *pdf.Printer {
	browser, _ := pdf.FindBrowser(os.Getenv("PDF_BROWSER"))
	return pdf.NewPrinter(browser, 1)
}

// pdfStatus is what a page's /pdf answers for a page that opens: the PDF where the host can print, else not found.
func pdfStatus() int {
	if testPrinter().Available() {
		return http.StatusOK
	}
	return http.StatusNotFound
}

// withoutRID drops the closing " rid=<id>" field (requestid.go), so a test of the fields before it keeps asserting the
// tail it documents: rid= was added after them and does not move them.
func withoutRID(line string) string {
	if i := strings.LastIndex(line, " rid="); i >= 0 && !strings.Contains(line[i+1:], " ") {
		return line[:i]
	}
	return line
}
