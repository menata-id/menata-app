// Command server is the Menata App entrypoint: a single binary that will grow to realize
// Runtime Metadata into a running application, per 002-architecture.md's Runtime Realization
// pipeline.
//
// This file is the composition root and nothing else. It reads configuration, loads and
// validates Runtime Metadata once, opens the pool, and hands the assembled dependencies to
// internal/web, which owns the route table and the handlers (development-history.md Phase 19).
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	"menata.app/internal/aiassist"
	"menata.app/internal/config"
	"menata.app/internal/data"
	"menata.app/internal/db"
	"menata.app/internal/domain"
	"menata.app/internal/execution"
	"menata.app/internal/ir"
	"menata.app/internal/mail"
	"menata.app/internal/metadata"
	"menata.app/internal/outbox"
	"menata.app/internal/pdf"
	"menata.app/internal/registry"
	"menata.app/internal/storage"
	"menata.app/internal/web"
)

func main() {
	// UI IR must know which Component types exist before any tree is validated (007 §15.3 rejects an
	// unknown one). Injected here rather than imported, so `internal/ir` depends on neither the catalogue
	// nor the renderer -- the dependency points the way §15.1's pipeline runs.
	ir.RegisterComponentTypes(registry.ComponentTypeNames())
	ir.RegisterSlottedComponentTypes(registry.SlottedComponentTypeNames())

	_ = godotenv.Load()
	cfg := config.Load()
	// SIGTERM (systemctl restart/stop, a deploy) and Ctrl+C end ctx: serve stops taking connections and lets the running
	// requests finish, and every background loop below returns, so a restart no longer cuts an answer in half.
	ctx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()

	if cfg.AdminUsername == "" || cfg.AdminPassword == "" {
		log.Fatal("ADMIN_USERNAME and ADMIN_PASSWORD must both be set -- no safe default exists for a credential")
	}
	// The signing key, and any previous ones that still verify, must be strong enough and not the .env.example placeholder.
	if err := cfg.SessionKeyProblem(); err != nil {
		log.Fatal(err)
	}

	// The tracer is paired with the pool here because it is the one place that may hold both:
	// internal/db must not import internal/data (plane rule), and internal/data does not build
	// pools. data.QueryTracer counts every statement against the request's own ReadLog.
	pool, err := db.Connect(ctx, cfg.DatabaseURL, data.NewQueryTracer(), time.Duration(cfg.StatementTimeoutSeconds)*time.Second)
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	defer pool.Close()
	store := data.NewStore(pool)
	// The process's three background loops. bg is waited for after serve returns, so a tick in progress finishes (or
	// sees its ctx end) before the pool closes under it.
	var bg sync.WaitGroup
	bg.Go(func() { db.ReportPool(ctx, pool, poolReportInterval) })

	files, err := storage.NewStore(cfg.UploadsDir)
	if err != nil {
		log.Fatalf("failed to set up uploads directory: %v", err)
	}

	dh, err := newDynamicHandler(cfg, store, files, defaultWorkspaceID(ctx, store), readyCheck(ctx, pool))
	if err != nil {
		log.Fatalf("failed to load metadata: %v", err)
	}

	// Every email is queued (data.Store.EnqueueEmail) and delivered from here, so one relay shared by all Workspaces is paced and none is lost.
	// The server's Store never relays mail to a domain that cannot exist (RFC 2606): the test fixtures that share this database write to them.
	store.SkipReservedRecipients()
	bg.Go(func() { outbox.Run(ctx, store, mail.NewMailerFromConfig(cfg), outbox.DefaultOptions()) })
	bg.Go(func() { runScheduler(ctx, dh, store, time.Duration(cfg.ScheduleIntervalMinutes)*time.Minute) })
	bg.Go(func() { sweepExtractions(ctx, store, files, extractionKeepFor, extractionSweepEvery) })

	addr := net.JoinHostPort(cfg.ListenHost, cfg.Port)
	log.Printf("menata-app listening on %s (metadata: %s)", addr, cfg.MetadataPath)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatal(err)
	}
	err = serve(ctx, newServer(addr, dh), ln, shutdownGrace)
	bg.Wait()
	if err != nil {
		log.Fatal(err)
	}
	log.Print("menata-app stopped")
}

// shutdownGrace is how long a restart waits for requests already running. It sits well under systemd's default 90 s
// stop timeout (so the process exits on its own, not by SIGKILL) and well under WriteTimeout: a Gemini answer that is
// two minutes in is cut at the grace, which is the trade a restart makes; the ones that finish sooner are kept.
const shutdownGrace = 25 * time.Second

// serve runs srv on ln until it fails or ctx ends. On ctx ending it stops accepting, waits up to grace for requests in
// flight, and returns nil when they all finished; requests still running at the grace are cut and reported. A Serve
// failure that is not the shutdown itself (a dead listener) is returned as it was.
func serve(ctx context.Context, srv *http.Server, ln net.Listener, grace time.Duration) error {
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(ln) }()
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	log.Printf("menata-app stopping: waiting up to %s for requests in flight", grace)
	stopCtx, cancel := context.WithTimeout(context.Background(), grace)
	defer cancel()
	if err := srv.Shutdown(stopCtx); err != nil {
		_ = srv.Close()
		return fmt.Errorf("shutdown: requests still running after %s were cut: %w", grace, err)
	}
	if err := <-failed; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// readyCheck is what /ready asks: the process has not begun stopping (ctx is the signal context, so the answer turns
// 503 the moment SIGTERM arrives, before Shutdown, and a proxy that polls it stops sending new requests while the
// ones in flight finish), and the database answers.
func readyCheck(ctx context.Context, pool interface{ Ping(context.Context) error }) func(context.Context) error {
	return func(probe context.Context) error {
		if ctx.Err() != nil {
			return errors.New("stopping")
		}
		return pool.Ping(probe)
	}
}

// newServer is the http.Server with every timeout set (K20, 007 §18.8). http.ListenAndServe sets none, so a
// client that opens a connection and sends a byte a minute held a goroutine and a file descriptor forever.
//
//   - ReadHeaderTimeout is the slow-header (Slowloris) bound and the one that matters most.
//   - ReadTimeout covers the body, which is a file upload at its largest: generous, not tight.
//   - WriteTimeout must outlast the slowest legitimate handler, which is a Gemini call (60s, aiassist's own
//     client timeout) plus its database work, so it sits at two minutes. A tighter value would cut off the
//     AI assistant mid-answer; TestServerTimeoutsOutlastTheAIClient holds the relationship.
//   - IdleTimeout reaps keep-alive connections the proxy left behind.
func newServer(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       120 * time.Second,
		ErrorLog:          web.ServerErrorLog(),
	}
}

// poolReportInterval is how often db.ReportPool writes its POOL line. Five minutes is frequent
// enough to place a leak or a saturation window within one review and rare enough (288 lines a day)
// not to compete with the request lines it sits among.
const poolReportInterval = 5 * time.Minute

// extractionKeepFor is how long a document the reader proposed from is kept for a person to come back to (the page opens with
// ?proposal=<id>); a proposal nobody saved by then is deleted with its document. extractionSweepEvery is how often that is looked for.
const (
	extractionKeepFor    = 24 * time.Hour
	extractionSweepEvery = time.Hour
)

// sweepExtractions deletes, every interval, the document readings nobody saved and the documents they held: without it each
// abandoned reading kept a file on disk for good. A file that is already gone is not an error (storage.Store.Remove).
func sweepExtractions(ctx context.Context, store *data.Store, files *storage.Store, keep, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		keys, err := store.ExpireExtractions(ctx, time.Now().Add(-keep))
		if err != nil {
			log.Printf("extraction sweep: %v", err)
			continue
		}
		for _, key := range keys {
			if err := files.Remove(key); err != nil {
				log.Printf("extraction sweep: removing %q: %v", key, err)
			}
		}
		if len(keys) > 0 {
			log.Printf("extraction sweep: %d unsaved readings deleted", len(keys))
		}
	}
}

// runScheduler is domain.Event's third trigger shape (Schedule) made real: every interval, for
// every installed Workspace, it asks execution.RunScheduledEvents to evaluate whatever
// schedule-shaped Events the currently-loaded Machines declare (today, mch_document's SLA-breach
// reminder -- Flow 2 canvas re-audit, 2026-09-27). It reads dh's own snapshot fresh on every tick
// rather than once at startup, so a metadata hot-reload (the AI Metadata Assistant's publish path)
// is picked up without restarting the process.
//
// A per-Workspace ctx (data.WithWorkspaceScope) is required because every data.Store read/write
// this reaches is Workspace-scoped by ctx alone (internal/data's own doc comment) -- there is no
// HTTP request here to have set it the way internal/web.currentWorkspace does. schedulerSnapshot's
// own workspaces map is keyed by slug, not by id (domain.Workspace carries no id at all -- see its
// own doc comment: "the ws_... id is generated when a Workspace is created through the UI"), so
// each tick resolves the real id through store.WorkspaceBySlug, the same lookup
// defaultWorkspaceID already makes once at startup for the "default" Workspace alone.
func runScheduler(ctx context.Context, dh *dynamicHandler, store *data.Store, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		for slug, installed := range dh.metadataSnapshot() {
			ws, err := store.WorkspaceBySlug(ctx, slug)
			if err != nil {
				log.Printf("scheduled events: resolving workspace %q: %v", slug, err)
				continue
			}
			wsCtx := data.WithWorkspaceScope(ctx, ws.ID)
			// That Workspace's own Machines, not every Machine in the process. Until 2026-09-27
			// this passed the union, so each Workspace was evaluated against every other
			// Workspace's Machines too -- harmless only because their records are ctx-scoped and
			// so came back empty.
			if err := execution.RunScheduledEvents(wsCtx, store, dh.mailer, installed.Machines, time.Now()); err != nil {
				log.Printf("scheduled events: workspace %q: %v", slug, err)
			}
		}
	}
}

// dynamicHandler holds the whole route table behind an atomic pointer, so it can be rebuilt from
// metadata on disk and swapped in atomically -- the narrow, additive-only slice of
// metadata-hot-reload-safety.md's own design that the AI Metadata Assistant needs (Flow 2 gap
// study Tahap 8) and general hot-reload does not yet have.
//
// This is deliberately *not* the AppState-inside-Deps shape that design sketches (§3.4): every
// handler in internal/web closes over Deps's plain field values once, at web.Routes(d) call time,
// and there is no forcing case yet to change that everywhere it happens. Treating the *whole route
// table* as the swappable unit gets the same property (an in-flight request finishes on a fully
// self-consistent old snapshot; a request arriving after the swap sees the new one, atomically, no
// lock on the hot read path) by reusing web.Routes/web.Deps completely unchanged, at the cost of
// discarding a handful of in-memory-only counters (the login/registration rate limiters
// web.Routes constructs fresh each call) on the rare, deliberate admin action that triggers a
// reload -- an accepted, named trade-off, not an oversight.
type dynamicHandler struct {
	current atomic.Pointer[http.Handler]
	mu      sync.Mutex // serializes concurrent reload attempts (mirrors hot-reload-safety.md §3.5)

	// schedulerState is a second snapshot, swapped in the same Reload() call as current -- runScheduler
	// reads it fresh on every tick so a metadata hot-reload changes what the scheduler evaluates
	// without a process restart, the same property current already gives request handling.
	schedulerState atomic.Pointer[schedulerSnapshot]

	// state is what the live route table was built from (K09/K10), guarded by mu. Reload consults its
	// unavailable set to tell "this Workspace was already broken" (tolerated) from "this reload broke it"
	// (rejected); ReloadWorkspace copies it and replaces one Workspace.
	state *metadataState

	cfg                config.Config
	store              *data.Store
	files              *storage.Store
	mailer             mail.Mailer
	aiClient           aiassist.Client
	printer            *pdf.Printer
	extractor          aiassist.Extractor
	defaultWorkspaceID string
	// ready is what GET /ready asks (web.Deps.Ready); see readyCheck.
	ready func(context.Context) error
}

// schedulerSnapshot is the slice of Reload()'s own state runScheduler needs: every installed
// Workspace, which carries both its own Machines (to find schedule-shaped Events) and the slug
// needed to scope a ctx per Workspace -- data.WithWorkspaceScope requiring an id, not a route,
// being the reason this is a separate snapshot rather than a read off web.Deps, which the route
// table already owns.
type schedulerSnapshot struct {
	workspaces map[string]domain.Workspace
}

// metadataSnapshot returns the currently-loaded Workspaces, each carrying its own Machines, for
// runScheduler's own tick -- never nil after newDynamicHandler has returned successfully, since
// Reload() populates it before this handler is ever handed to http.ListenAndServe.
func (dh *dynamicHandler) metadataSnapshot() map[string]domain.Workspace {
	return dh.schedulerState.Load().workspaces
}

func newDynamicHandler(cfg config.Config, store *data.Store, files *storage.Store, defaultWorkspaceID string, ready func(context.Context) error) (*dynamicHandler, error) {
	dh := &dynamicHandler{
		cfg: cfg, store: store, files: files,
		mailer:             mail.NewMailerFromConfig(cfg),
		aiClient:           aiassist.NewClientFromConfig(cfg),
		printer:            newPrinter(cfg),
		extractor:          aiassist.NewExtractorFromConfig(cfg),
		defaultWorkspaceID: defaultWorkspaceID,
		ready:              ready,
	}
	if err := dh.Reload(); err != nil {
		return nil, err
	}
	return dh, nil
}

func (dh *dynamicHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	handler := dh.current.Load()
	(*handler).ServeHTTP(w, r)
}

// Reload re-runs metadata.LoadWorkspaces from disk (the identical call this file always made at
// startup) and, only if it succeeds, builds a brand-new route table and swaps it in -- a parse or
// validation failure leaves whatever is currently live completely untouched and returns the error
// to the caller (internal/web's own AI-assistant publish handler, via Deps.ReloadMetadata), which
// must not report success.
//
// No data-compatibility gate (metadata-hot-reload-safety.md §3.3) runs here, and that is a
// deliberate, narrow decision rather than an oversight: every write this reload is ever asked to
// pick up comes from internal/aiassist, whose own writer never emits anything but a new file or an
// appended list entry (internal/aiassist's own doc comment). That class of change is exactly the
// row §3.3/§7.2's own classification table already calls safe without checking stored data. A
// general "reload after any hand-edit" endpoint would need that gate built first; this one does
// not, because it cannot be asked to make the kind of change the gate exists to catch.
func (dh *dynamicHandler) Reload() error {
	dh.mu.Lock()
	defer dh.mu.Unlock()

	userMachine, workspaces, failures, err := loadMetadataState(dh.cfg)
	if err != nil {
		return err
	}
	// First build: every failure is tolerated, the process serves what loaded (K09). Later: a Workspace that
	// loaded before and fails now was broken by whatever triggered this reload, so the change is rejected and
	// the live table stays untouched -- exactly what a failed reload did before it was per-Workspace.
	// A Workspace already unavailable stays unavailable without blocking an unrelated publish.
	if dh.state != nil {
		for _, f := range failures {
			if !dh.state.unavailable[f.Slug] {
				return f.Err
			}
		}
	}
	unavailable := make(map[string]bool, len(failures))
	for _, f := range failures {
		unavailable[f.Slug] = true
		logWorkspaceUnavailable(f.Slug, f.Err)
	}
	dh.install(metadataState{userMachine: userMachine, workspaces: workspaces, unavailable: unavailable})
	for slug, ws := range workspaces {
		dh.recompute(slug, ws)
	}
	return nil
}

// recompute brings one Workspace's stored computed values in line with the formulas its metadata now declares (owner
// decision K3, plan A1): every record of a Machine with a computed Field is recomputed, and only one whose values change
// is written. Run after every load, so a formula published or fixed reaches the records already stored. A failure is
// logged and leaves the records as they were; it never blocks serving.
func (dh *dynamicHandler) recompute(slug string, ws domain.Workspace) {
	if dh.store == nil {
		return
	}
	ctx := context.Background()
	row, err := dh.store.WorkspaceBySlug(ctx, slug)
	if err != nil {
		return // a manifest with no Workspace row yet holds no records
	}
	n, err := execution.RecomputeAll(data.WithWorkspaceScope(ctx, row.ID), dh.store, ws.Machines)
	if err != nil {
		log.Printf("recompute %q: %v", slug, err)
		return
	}
	if n > 0 {
		log.Printf("recompute %q: %d record(s) now follow their formulas", slug, n)
	}
}

// ReloadWorkspace re-reads one Workspace's manifest and swaps in a route table carrying it (K10). Every other
// Workspace stays exactly as last loaded -- not re-read -- so one Workspace's hand-edit never decides whether
// another's publish succeeds, and a manifest that fails to load changes nothing: the previous version keeps
// serving and the error (which names the file) goes back to the caller. A Workspace that was unavailable
// becomes available the moment its manifest loads.
//
// This is the hook the publish and install handlers and the admin "reload" action call (Deps.ReloadMetadata).
// Reload (all Workspaces) remains for the first build.
func (dh *dynamicHandler) ReloadWorkspace(slug string) error {
	dh.mu.Lock()
	defer dh.mu.Unlock()
	if dh.state == nil {
		return errors.New("no metadata has been loaded yet")
	}
	if slug == "" || strings.ContainsAny(slug, `/\.`) {
		return fmt.Errorf("%q is not a workspace slug", slug)
	}
	path := filepath.Join(dh.cfg.MetadataPath, slug+".yaml")
	app, err := metadata.LoadApplication(path)
	if err != nil {
		if !strings.Contains(err.Error(), path) {
			err = fmt.Errorf("%s: %w", path, err)
		}
		return err
	}
	if app.Workspace.Slug != slug {
		return fmt.Errorf("%s declares workspace %q, not %q", path, app.Workspace.Slug, slug)
	}
	next := dh.state.clone()
	next.workspaces[slug] = app.Workspace
	delete(next.unavailable, slug)
	dh.install(next)
	dh.recompute(slug, app.Workspace)
	return nil
}

// metadataState is everything a route table is built from. Copied, never mutated in place, because the
// previous route table's handlers still hold the previous maps until their in-flight requests finish.
type metadataState struct {
	userMachine *domain.Machine
	workspaces  map[string]domain.Workspace
	unavailable map[string]bool
}

func (st *metadataState) clone() metadataState {
	out := metadataState{userMachine: st.userMachine,
		workspaces:  make(map[string]domain.Workspace, len(st.workspaces)),
		unavailable: make(map[string]bool, len(st.unavailable))}
	for k, v := range st.workspaces {
		out.workspaces[k] = v
	}
	for k, v := range st.unavailable {
		out.unavailable[k] = v
	}
	return out
}

// install builds a route table from st and swaps it in, with the scheduler's snapshot. Caller holds dh.mu.
func (dh *dynamicHandler) install(st metadataState) {
	deps := web.Deps{
		UserMachine:           st.userMachine,
		Store:                 dh.store,
		Files:                 dh.files,
		Mailer:                dh.mailer,
		Cfg:                   dh.cfg,
		Workspaces:            st.workspaces,
		UnavailableWorkspaces: st.unavailable,
		DefaultWorkspaceID:    dh.defaultWorkspaceID,
		AIClient:              dh.aiClient,
		Printer:               dh.printer,
		Extractor:             dh.extractor,
		ReloadMetadata:        dh.ReloadWorkspace,
		Ready:                 dh.ready,
	}
	handler := web.Routes(deps)
	dh.current.Store(&handler)
	dh.state = &st
	dh.schedulerState.Store(&schedulerSnapshot{workspaces: st.workspaces})
}

// loadMetadataState loads every installed Workspace it can, for both the first build and every later
// Reload. Each Workspace carries its own Machines (domain.Workspace.Machines) -- nothing is
// unioned across Workspaces any more.
//
// It used to flatten them all into one process-wide id-keyed map, deduping by id so the first
// Workspace loaded won, which meant two Workspaces could not hold different definitions under one
// id. That is the whole thing this signature's shrinking is about; see web.Deps.UserMachine for
// the single, named exception that survives it.
//
// userMachine is that exception, resolved here because every Workspace's manifest references the
// same mch_user file. Absent, it is fatal rather than nil: /register would otherwise fail on the
// first real sign-up rather than at boot, and a runtime that cannot create a person cannot do
// anything else either.
func loadMetadataState(cfg config.Config) (userMachine *domain.Machine, workspaces map[string]domain.Workspace, failures []metadata.WorkspaceFailure, err error) {
	installed, failures, err := metadata.LoadWorkspacesTolerant(cfg.MetadataPath)
	if err != nil {
		return nil, nil, nil, err
	}

	workspaces = make(map[string]domain.Workspace, len(installed))
	for slug, ws := range installed {
		workspaces[slug] = ws.Workspace
		for _, m := range ws.Machines {
			if m.ID == domain.UserMachineID && userMachine == nil {
				userMachine = m
			}
		}
	}
	if userMachine == nil {
		// Still fatal, and the one load failure that should be: with no Workspace loaded there is nothing to
		// serve, and the failures below are why. They are in the error rather than lost.
		msg := fmt.Sprintf("no installed Workspace declares %s -- every Workspace needs it, since a membership points at one of its records", domain.UserMachineID)
		for _, f := range failures {
			msg += "\n  " + f.Err.Error()
		}
		return nil, nil, nil, errors.New(msg)
	}
	return userMachine, workspaces, failures, nil
}

// defaultWorkspaceID resolves requireAuth's fallback Workspace: the one slugged "default".
//
// It reads the database rather than a manifest, because a manifest no longer declares a Workspace
// id -- it names its target by slug, and the id is generated when the Workspace is created. Fatal
// when absent: the fallback exists so a session that resolves to no mch_user record still lands
// somewhere real, and a missing one would fail later, per request, as a confusing empty scope.
func defaultWorkspaceID(ctx context.Context, store *data.Store) string {
	ws, err := store.WorkspaceBySlug(ctx, "default")
	if err != nil {
		log.Fatalf("failed to resolve the default workspace (slug %q): %v", "default", err)
	}
	return ws.ID
}

// newPrinter is the process's one PDF printer (`write: pdf`): the configured browser, else one found on PATH, else none --
// and then no page offers a PDF button. Two prints at a time at most.
func newPrinter(cfg config.Config) *pdf.Printer {
	browser, err := pdf.FindBrowser(cfg.PDFBrowser)
	if err != nil {
		log.Printf("PDF output is off: %v", err)
	}
	if browser == "" {
		return pdf.NewPrinter("", 1)
	}
	log.Printf("PDF output prints with %s", browser)
	return pdf.NewPrinter(browser, 2)
}

// logWorkspaceUnavailable is the line a Workspace that did not load leaves (guides/log-review.md names it; its test is
// TestWorkspaceUnavailableLineKeepsItsShape). The slug is quoted, the cause follows a colon.
func logWorkspaceUnavailable(slug string, cause error) {
	log.Printf("WORKSPACE UNAVAILABLE %q: %v", slug, cause)
}
