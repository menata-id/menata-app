package web

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"

	"menata.app/internal/authorization"
	"menata.app/internal/config"
	"menata.app/internal/data"
)

// requireAuth gates every route in its group behind a valid session cookie
// (internal/authorization, development-history.md Phase 2). An HTMX/API request gets a plain 401 so the
// client can react; a full-page navigation is redirected to /login.
//
// Beyond the cookie's own signature, this also checks its generation against
// data.Store.CurrentSessionGeneration (security audit 2026-09-19, M2): logout and a successful
// password reset each bump the affected subject's generation, so a cookie issued before that bump
// is rejected here even though its HMAC still verifies -- this is the one enforcement point for
// that revocation, the same way this is already the one place Workspace scope gets resolved. A
// stale generation is treated identically to "not authenticated" (redirect/401), not a separate
// error, so it can't be used to distinguish "this cookie used to be valid" from "never was".
//
// Once a session names a real identity, this is also the one place a request's Workspace is
// resolved and put on ctx (development-history.md Phase 21 Step 4) -- 007 §20's own ordering: scope is
// established before any retrieval, not trimmed after. defaultWorkspaceID is the fallback for a
// session whose subject is not a real mch_user record id at all -- exactly the shared admin
// credential's placeholder subject (config.AdminUserID) before it is bootstrapped to a real one
// (Phase 7) -- so that path keeps working exactly as it did before this Step existed.
func requireAuth(store *data.Store, defaultWorkspaceID string, cfg config.Config) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			unauthorized := func() {
				if req.Header.Get("HX-Request") == "true" || strings.HasPrefix(req.URL.Path, "/api/") {
					http.Error(w, "unauthorized", http.StatusUnauthorized)
					return
				}
				http.Redirect(w, req, "/login", http.StatusSeeOther)
			}

			userID, cookieGeneration, ok := authorization.CurrentSession(req, cfg.SessionKeys())
			if !ok {
				unauthorized()
				return
			}
			currentGeneration, err := store.CurrentSessionGeneration(req.Context(), userID)
			if err != nil {
				serverError(w, err)
				return
			}
			if cookieGeneration != currentGeneration {
				unauthorized()
				return
			}

			workspaceID, err := store.ResolveUserWorkspace(req.Context(), userID)
			if err != nil {
				if !errors.Is(err, data.ErrRecordNotFound) {
					serverError(w, err)
					return
				}
				workspaceID = defaultWorkspaceID
			}
			ctx := data.WithWorkspaceScope(req.Context(), workspaceID)
			next.ServeHTTP(w, req.WithContext(ctx))
		})
	}
}

// requireWorkspaceAdmin gates Workspace administration (Members, Groups, the Approval Role
// Matrix) behind a real "admin" WorkspaceRole.
//
// **It used to fail open**, and that was found by the 2026-09-21 authorization review rather than
// by a case: an absent membership row was let through, so the gate passed whenever its own lookup
// found nothing. The intent was narrow and legitimate -- the shared admin credential's
// placeholder identity predates Workspace membership entirely and has no row -- but the
// implementation said "anyone this lookup cannot find", which is a different and much larger set,
// and it is the shape of an authorization gate that admits whatever it fails to identify.
//
// It is now the intent, written literally: that one configured identity, by id, and nobody else.
// Any other identity with no membership row is refused, as it always should have been.
func requireWorkspaceAdmin(store *data.Store, cfg config.Config) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			ctx := req.Context()
			userID, _ := authorization.CurrentUserID(req, cfg.SessionKeys())
			workspaceID, _ := data.WorkspaceScope(ctx)

			// membershipFor, not store.GetMembership: resolveIdentity already read this exact row
			// for this request, and GetMembership is four queries, not one. Every admin route
			// was paying for it twice (2026-09-22 sweep: `/workspace-members` at repeated=6,
			// `/workspace-groups` at 5, `/authorization-matrix` at 4 -- all three behind this gate).
			//
			// The four branches below are unchanged, and that is deliberate rather than incidental:
			// this gate **used to fail open** for any identity it could not find (2026-09-21
			// authorization review), so "row absent -> refuse, except the one configured admin
			// identity" is the behaviour, not an implementation detail. Two shape changes to watch:
			// membershipFor reports an absent row as (nil, nil) where GetMembership reports
			// ErrRecordNotFound, so absence is tested on the value; and when the identity was
			// resolved by middleware, a database error has already been logged and degraded to a
			// nil membership there -- which lands on "refuse", the fail-closed direction, instead
			// of on a 500. Losing the 500 is acceptable here precisely because the alternative
			// direction is the one this gate was once wrong in.
			membership, err := membershipFor(ctx, store, workspaceID, userID)
			if err != nil && !errors.Is(err, data.ErrRecordNotFound) {
				serverError(w, err)
				return
			}
			if membership == nil {
				if userID != "" && userID == cfg.AdminUserID {
					next.ServeHTTP(w, req)
					return
				}
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			if membership.WorkspaceRole != "admin" {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, req)
		})
	}
}

// requireWorkspaceMember admits a member of the current Workspace, whatever their role there: a page that says
// `open_to: member` is opened by this. It is requireWorkspaceAdmin with the role test taken out and nothing else loosened --
// an identity with no membership row is refused, except the one configured admin identity, by id. A deactivated member
// never reaches it (requireActiveMembership runs first on every authenticated route).
func requireWorkspaceMember(store *data.Store, cfg config.Config) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			ctx := req.Context()
			userID, _ := authorization.CurrentUserID(req, cfg.SessionKeys())
			workspaceID, _ := data.WorkspaceScope(ctx)
			membership, err := membershipFor(ctx, store, workspaceID, userID)
			if err != nil && !errors.Is(err, data.ErrRecordNotFound) {
				serverError(w, err)
				return
			}
			if membership == nil && !(userID != "" && userID == cfg.AdminUserID) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, req)
		})
	}
}

// activeMembershipReadAllowlist is requireActiveMembership's own named exception, the same
// discipline archivedWriteAllowlist below already documents: small, frequently-polled GET
// fragments (a badge count, a lazily-fetched menu section) that would otherwise gain a query they
// do not currently pay for just to recheck a state their own page's last real navigation already
// checked (each is measured or will be, the same "budget rots, so it stays a threshold, not a
// one-time check" reasoning TestNavBadgeQueryCost's own doc comment gives). A deactivated member
// reaching one of these sees at most brief staleness -- a count or a menu list, never a record's
// own content -- until their next real page load or write, both of which requireActiveMembership
// still gates in full. Mutating routes are never eligible for this list, allowlisted or not.
var activeMembershipReadAllowlist = map[string]bool{
	"/api/approval-inbox/pending-count": true,
	"/api/notifications/unread-count":   true,
}

// requireActiveMembership evicts a deactivated member (Flow 2 canvas re-audit, ROADMAP.md,
// 2026-09-27) from every request, not just future logins -- the mockup's own guarantee is "can no
// longer open [this workspace]", present tense. Registered immediately after resolveIdentity, the
// same position blockWritesToArchivedWorkspace already takes and for the identical reason: it
// reads what resolveIdentity already resolved (membershipFor, zero extra query on any route that
// already needs membership for something else), and resolveIdentity re-fetches membership fresh on
// every single request (requestIdentity.Membership, no cross-request cache) -- so an already-open
// tab loses access on its very next real page load or write, not merely its next login, with no
// separate revocation mechanism needed.
//
// Unlike blockWritesToArchivedWorkspace, this blocks every method on everything not allowlisted,
// not just writes: an archived Workspace is deliberately still readable (its own "read-only"
// framing), while a deactivated membership's own guarantee is that the person can no longer open
// the Workspace at all.
//
// The shared admin credential's placeholder identity (cfg.AdminUserID) has no membership row --
// membershipFor returns (nil, nil) for it, which this treats as active, the same fail-open-for-
// exactly-that-one-identity posture requireWorkspaceAdmin already documents for the identical case.
func requireActiveMembership(store *data.Store, cfg config.Config) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if req.Method == http.MethodGet && activeMembershipReadAllowlist[req.URL.Path] {
				next.ServeHTTP(w, req)
				return
			}

			ctx := req.Context()
			userID, _ := authorization.CurrentUserID(req, cfg.SessionKeys())
			workspaceID, _ := data.WorkspaceScope(ctx)

			membership, err := membershipFor(ctx, store, workspaceID, userID)
			if err != nil && !errors.Is(err, data.ErrRecordNotFound) {
				serverError(w, err)
				return
			}
			if membership != nil && membership.Deactivated {
				if req.Header.Get("HX-Request") == "true" || strings.HasPrefix(req.URL.Path, "/api/") {
					http.Error(w, "unauthorized", http.StatusUnauthorized)
					return
				}
				http.Redirect(w, req, "/login", http.StatusSeeOther)
				return
			}
			next.ServeHTTP(w, req)
		})
	}
}

// archivedWriteAllowlist is the small, named exception to blockWritesToArchivedWorkspace below:
// requests a member sitting inside an archived Workspace must still be able to make even though
// every other write is refused. Each entry carries its own reason rather than being pooled into
// one comment, the same discipline readPathWriters/getSweepRatchet already document their own
// exceptions with (CLAUDE.md's "a named, forward-checkable exception").
var archivedWriteAllowlist = map[string]bool{
	// Signing out must always work, archived Workspace or not -- refusing it would leave someone
	// stuck signed into a read-only Workspace with no way to leave the session.
	"/logout": true,
	// Switching to a DIFFERENT Workspace must always work -- otherwise a member whose current
	// Workspace was archived out from under them could never reach any other one they belong to.
	"/switch-workspace": true,
	// Restoring THIS Workspace is the one write an archived Workspace must accept -- see
	// restoreWorkspaceIfAdmin (auth.go), which re-checks admin status on the target Workspace
	// itself rather than trusting this allowlist as the authorization.
	"/switch-workspace/restore": true,
	// Creating a brand-new Workspace is unrelated to the current one's archived state.
	"/create-workspace": true,
}

// blockWritesToArchivedWorkspace is Tahap 7's own gate (Flow 2 gap study, menata-app-document's
// audits/2026-09-23-kajian-gap-mockup-flow2.md §5.2): "read-only" for an archived Workspace is not
// a per-Machine Permission, it is one gate above every write action, regardless of which Machine
// or Application the route concerns. Registered once in the authenticated group, right after
// resolveIdentity/currentWorkspace establish which Workspace this request is in.
//
// Method-based rather than per-route: any request that is not GET/HEAD is a write by this app's
// own convention (internal/conformance.TestGetRoutesDoNotWrite proves the converse holds -- no GET
// route reaches a mutation), so refusing every non-GET/HEAD request is precise with no per-Machine
// or per-Application awareness needed. Costs no extra query: currentWorkspaceRow reads the
// identity's already-resolved Workspace row (resolveIdentity's own eager GetWorkspace).
func blockWritesToArchivedWorkspace(store *data.Store) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if req.Method != http.MethodGet && req.Method != http.MethodHead && !archivedWriteAllowlist[req.URL.Path] {
				if row, ok := currentWorkspaceRow(req.Context(), store); ok && row.Archived {
					http.Error(w, "this workspace is archived and read-only", http.StatusForbidden)
					return
				}
			}
			next.ServeHTTP(w, req)
		})
	}
}

// queryDiagnostics reports what each request actually read: how many statements it issued, how
// many of those repeated a target it had already fetched, and the per-target breakdown
// (development-history.md Phase 18 Step 3). Phase 6 needed a throwaway probe inside internal/data to learn
// this; making it permanent is what lets the next forcing condition show up as a number during
// development rather than as a surprise in production -- see the Method's 2026-09-18 correction
// for why this repo can no longer wait for real use to reveal its thresholds.
//
// It logs rather than setting a response header because the count is only final once the handler
// has rendered, by which point the headers are already on the wire.
//
// TWO COUNTS, AND WHY BOTH ARE PRINTED. `queries` is data.QueryTracer's: every statement the pool
// issued, counted by the driver, which no Store method can forget to increment. `reads` is the
// named half, recorded by the Store methods themselves, and it is what the breakdown lists. They
// should agree. **When they don't, the difference is the point** -- it is a statement issued by
// something that did not name itself, which is precisely the state that made this diagnostic
// under-report every authenticated request before 2026-09-22: it was registered below four
// middlewares and counted none of them. Reconciling the two numbers into one would restore
// exactly the blind spot the second number exists to expose, so the gap is printed instead.
func queryDiagnostics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		ctx, reads := data.WithReadLog(req.Context())
		reads.SetRequest(req.Method, req.URL.Path)
		ww := chimw.NewWrapResponseWriter(w, req.ProtoMajor)
		started := time.Now()
		completed := false
		// The line is written from a defer so a request that panics is still reported: recoverRequest
		// (requestid.go) sits above this and turns the panic into a 500, but by then this frame has
		// unwound, so without the defer the most broken request of all was the one line missing.
		defer func() {
			status := strconv.Itoa(ww.Status())
			if !completed {
				status = "panic"
			} else if ww.Status() == 0 {
				status = "200" // net/http's implicit status when a handler writes nothing
			}
			logRequest(req, reads, status, time.Since(started))
		}()
		next.ServeHTTP(ww, req.WithContext(ctx))
		completed = true
	})
}

// logRequest prints one request's line. Every request in the authenticated group gets one, a request
// that issued no query included: a 303 to /login and a 401 are requests too, and before this the log
// was silent on exactly the traffic that never reached the database.
func logRequest(req *http.Request, reads *data.ReadLog, status string, elapsed time.Duration) {
	if quietPoll(req, reads, status, elapsed) {
		return
	}
	parts := make([]string, 0, 8)
	for _, tc := range reads.Breakdown() {
		if tc.Reads > 1 {
			parts = append(parts, fmt.Sprintf("%s x%d", tc.Target, tc.Reads))
			continue
		}
		parts = append(parts, tc.Target)
	}
	// unnamed is the gap described above, printed only when there is one so a healthy line
	// stays as short as it was.
	gap := reads.Unnamed()
	unnamed := ""
	if gap > 0 {
		unnamed = fmt.Sprintf(" unnamed=%d", gap)
	}
	// route is chi's matched pattern (/machines/{machineID}/records/{id}), which groups requests the
	// path cannot: the path carries the id, so a per-route latency over paths has one bucket per
	// record. It is read after the handler ran, since the mux fills it in while routing. "-" when
	// nothing matched.
	route := "-"
	if rctx := chi.RouteContext(req.Context()); rctx != nil && rctx.RoutePattern() != "" {
		route = rctx.RoutePattern()
	}
	// writes=, db=, total=, method=, status= and route= close the line, after the bracket, so everything
	// a periodic review parses by position (count fields, then the path) stays where it was. db is the
	// summed statement time, total is the handler's wall time; total minus db is what the page spent
	// outside the database.
	// rid= closes the line (requestid.go) and is the id the person was shown in X-Request-Id. ws= follows route= and is printed only when the request reached a Workspace, so a pre-auth line
	// is as short as it was. Without it a slow or failing route cannot be attributed to a Workspace
	// from the log, though every Workspace has its own copy of the metadata behind that route.
	ws := ""
	if slug := reads.Workspace(); slug != "" {
		ws = " ws=" + slug
	}
	log.Printf("%squeries=%d reads=%d repeated=%d%s %s [%s] writes=%d db=%s total=%s method=%s status=%s route=%s%s%s",
		anomalyPrefix(req.Method, status, reads.Repeated(), gap),
		reads.Queries(), reads.Total(), reads.Repeated(), unnamed, req.URL.Path, strings.Join(parts, ", "), reads.Writes(),
		formatMillis(reads.DBTime()), formatMillis(elapsed), req.Method, status, route, ws, requestIDField(req.Context()))
}

// logHealthyPolls turns quietPoll off. Only a test sets it: the query budget of a badge poll is measured from the
// line the poll logs, and a healthy poll logs none.
var logHealthyPolls = false

// slowPollAt is the wall time from which a badge poll is logged even though it answered 200.
const slowPollAt = 100 * time.Millisecond

// quietPoll reports whether a request is a healthy badge poll, which logRequest leaves out. The two
// badge counts are fetched on a timer by every open tab and were half of all request lines measured
// 2026-10-24, so the log was mostly the same four statements repeated. Their cost is not lost: the
// query budget is held by TestNavBadgeQueryCost, a slow statement still writes SLOW-QUERY, and a poll
// that is not a plain 200, that repeats or leaves a statement unnamed, or that takes slowPollAt is
// logged like any other request. The set is activeMembershipReadAllowlist's, the routes already
// named there as small, frequently-polled GET fragments.
func quietPoll(req *http.Request, reads *data.ReadLog, status string, elapsed time.Duration) bool {
	return !logHealthyPolls && req.Method == http.MethodGet && activeMembershipReadAllowlist[req.URL.Path] &&
		status == "200" && reads.Repeated() == 0 && reads.Unnamed() == 0 && elapsed < slowPollAt
}

// formatMillis prints a duration as milliseconds with one decimal ("12.3ms"). Whole milliseconds
// would show most database time as 0, which is the common case on a healthy page.
func formatMillis(d time.Duration) string {
	return fmt.Sprintf("%.1fms", float64(d)/float64(time.Millisecond))
}

// anomalyMarker is the token a periodic log review greps for.
//
// It exists because the 2026-09-22 review had to read 1853 lines to find what was wrong with
// them. Conformance gates cover the routes someone wrote a fixture for -- two of fifty-four when
// this was added -- so the log is the only thing that observes the rest, and it observes them
// under real traffic rather than under a test's idea of it. Marking the interesting lines is what
// turns the next review from a read into a grep.
const anomalyMarker = "ANOMALY"

// anomalyPrefix marks a request whose own counts say something is wrong with it.
//
// Two conditions, and the asymmetry between them is deliberate:
//
//   - **An unnamed query is always anomalous**, whatever the method. It means a statement was
//     issued by something that did not call record(), so the breakdown beside it is incomplete --
//     precisely the blind spot that made this diagnostic under-report for months.
//
//   - **A repeated read is anomalous only on a safe method.** A GET that reads the same target
//     twice is waste: composition.Loader memoizes within a request and the identity is resolved
//     once on ctx, so there is nothing left that legitimately re-reads. A write is different --
//     composition.Loader's own doc comment forbids one memo from spanning a mutation, so a POST
//     re-reading after its write is the correct behaviour, not a defect. Flagging it would train
//     the reader to ignore the marker, which is the only way a marker like this fails.
//
//   - **A failed request is always anomalous**: a 5xx status, or a handler that panicked (status
//     "panic"). Nothing else in this line says a request failed -- a page that errors out early issues
//     *fewer* queries, so its counts look healthier than a working page's.
func anomalyPrefix(method, status string, repeated, unnamed int) string {
	var reasons []string
	if status == "panic" {
		reasons = append(reasons, "panic")
	} else if strings.HasPrefix(status, "5") {
		reasons = append(reasons, "5xx")
	}
	if unnamed > 0 {
		reasons = append(reasons, "unnamed")
	}
	if repeated > 0 && (method == http.MethodGet || method == http.MethodHead) {
		reasons = append(reasons, "repeated")
	}
	if len(reasons) == 0 {
		return ""
	}
	return anomalyMarker + "(" + strings.Join(reasons, ",") + ") "
}
