package web

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"menata.app/internal/aiassist"
	"menata.app/internal/authorization"
	"menata.app/internal/composition"
	"menata.app/internal/config"
	"menata.app/internal/data"
	"menata.app/internal/domain"
	"menata.app/internal/execution"
	"menata.app/internal/installer"
	"menata.app/internal/rendering"
)

// errTrialOver rolls the trial's transaction back: nothing a trial writes is ever kept.
var errTrialOver = errors.New("trial over")

// trialPublish uses a proposed change before it is written: one record of each Machine of the Application, saved the way its
// create form saves one, and each of the Application's screens opened as each role. What fails is a rejection of the
// proposal, for the assistant to correct. An update is not blamed for what already fails in the live Application. No rule
// runs and nothing is sent.
func trialPublish(ctx context.Context, store *data.Store, cfg config.Config, manifestPath string, change aiassist.GeneratedChange, publisher string) error {
	if change.ListEdit != nil {
		return nil
	}
	staged, appID, cleanup, err := aiassist.Staged(manifestPath, change)
	if err != nil {
		return err
	}
	defer cleanup()
	problems, err := trialWorkspace(ctx, store, cfg, staged, appID, publisher)
	if err != nil {
		return err
	}
	if change.Kind == aiassist.KindUpdateApplication && len(problems) > 0 {
		already, err := trialWorkspace(ctx, store, cfg, rendering.CurrentWorkspace(ctx), appID, publisher)
		if err != nil {
			return err
		}
		problems = slices.DeleteFunc(problems, func(p string) bool { return slices.Contains(already, p) })
	}
	if len(problems) == 0 {
		return nil
	}
	return installer.Rejected(fmt.Errorf("the application was tried before publishing and does not work:\n- %s", strings.Join(problems, "\n- ")))
}

// trialWorkspace tries one Application of ws and answers what failed, in words the assistant can act on. The error is the
// server's own (the transaction), never the proposal's.
func trialWorkspace(ctx context.Context, store *data.Store, cfg config.Config, ws domain.Workspace, appID, publisher string) ([]string, error) {
	app, ok := ws.ApplicationByID(appID)
	if !ok {
		return nil, nil
	}
	ctx = rendering.WithCurrentWorkspace(ctx, ws, rendering.CurrentWorkspaceName(ctx), false)
	ctx = rendering.WithCurrentApplication(ctx, app)
	var problems []string
	err := store.InTx(ctx, func(ctx context.Context) error {
		records, failed := trialRecords(ctx, store, app, publisher)
		problems = failed
		// A failed statement ends the transaction, so the screens are only opened when every record went in.
		if len(problems) == 0 {
			problems = trialScreens(ctx, store, cfg, ws, app, publisher, records)
		}
		return errTrialOver
	})
	if !errors.Is(err, errTrialOver) {
		return nil, fmt.Errorf("trial of %s: %w", appID, err)
	}
	return problems, nil
}

// trialRecords saves one record of each of the Application's Machines that a person creates, with what its create form would
// send: each control's starting value, and a sample where one is required and has none. A workflow engine's Machines and the
// runtime's own are written by other routes and left out.
func trialRecords(ctx context.Context, store *data.Store, app domain.Application, publisher string) (map[string]*data.Record, []string) {
	machines := machinesFor(ctx)
	records := map[string]*data.Record{}
	var problems []string
	for _, m := range installedMachines(ctx) {
		if m.ApplicationID != app.ID || m.WorkflowEngine != "" || m.RuntimeWritten() {
			continue
		}
		values := trialValues(m, publisher, records)
		data.ApplyDefaults(m, values, publisher)
		execution.ApplyComputed(ctx, store, m, "", values)
		data.ApplyStamps(m, values, publisher)
		if !someoneMayCreate(m, app, values, publisher) {
			problems = append(problems, fmt.Sprintf("nobody can add a %q record: its create permission matches none of the roles %v on the values a new record has", m.Name, app.Roles))
			continue
		}
		if err := execution.AssignNumbers(ctx, store, m, values, time.Now()); err != nil {
			return records, append(problems, fmt.Sprintf("numbering a new %q record fails: %v", m.Name, err))
		}
		if err := data.ValidateRecord(m, values); err != nil {
			problems = append(problems, fmt.Sprintf("a new %q record filled in the way its create form asks cannot be saved: %v. A required field must be asked by the form or have a default", m.Name, err))
			continue
		}
		record, err := store.CreateRecord(ctx, m.ID, values)
		if err != nil {
			return records, append(problems, fmt.Sprintf("saving a new %q record fails: %v", m.Name, err))
		}
		records[m.ID], machines[m.ID] = record, m
	}
	return records, problems
}

// trialValues is what a filled create form of m would send. A relation names the record already tried, when there is one.
func trialValues(m *domain.Machine, publisher string, made map[string]*data.Record) map[string]any {
	var files []string
	for _, f := range m.Fields {
		if f.Type == domain.FieldTypeFile {
			files = append(files, f.ID)
		}
	}
	inputs, _ := m.CreateFormInputs(files...)
	m.ResolveInputDefaults(inputs, time.Now(), publisher)
	values := map[string]any{}
	for _, in := range inputs {
		f, ok := m.FieldByID(in.FieldID)
		if !ok {
			continue
		}
		switch {
		case f.Type.IsNumeric() && (f.Required || in.Default != ""):
			values[f.ID] = float64(1)
		case f.Type == domain.FieldTypeBoolean:
			values[f.ID] = in.Default == "true"
		case in.Default != "":
			values[f.ID] = in.Default
		case !f.Required:
		case f.Type == domain.FieldTypeDate:
			values[f.ID] = m.LocalTime(time.Now()).Format("2006-01-02")
		case f.Type == domain.FieldTypeStatus && len(f.Options) > 0:
			values[f.ID] = f.Options[0]
		case f.Type == domain.FieldTypePerson:
			values[f.ID] = publisher
		case f.Type == domain.FieldTypeRelation && made[f.RelatedMachine] != nil:
			values[f.ID] = made[f.RelatedMachine].ID
		default:
			values[f.ID] = "trial"
		}
	}
	return values
}

// trialActors is the publisher as each role of the Application, and as a Workspace admin.
func trialActors(app domain.Application, publisher string) map[string]domain.Actor {
	actors := map[string]domain.Actor{"admin": {ID: publisher, WorkspaceRole: domain.WorkspaceRoleAdmin}}
	for _, role := range app.Roles {
		actors[role] = domain.Actor{ID: publisher, WorkspaceRole: "member", Roles: map[string][]string{app.ID: {role}}}
	}
	return actors
}

func someoneMayCreate(m *domain.Machine, app domain.Application, values map[string]any, publisher string) bool {
	for _, actor := range trialActors(app, publisher) {
		if authorization.AllowsAction(m, domain.ActionCreate, values, actor) {
			return true
		}
	}
	return false
}

// trialScreens opens each of the Application's designed screens as each role, a record's page on the record just tried.
func trialScreens(ctx context.Context, store *data.Store, cfg config.Config, ws domain.Workspace, app domain.Application, publisher string, records map[string]*data.Record) []string {
	var problems []string
	actors := trialActors(app, publisher)
	roles := make([]string, 0, len(actors))
	for role := range actors {
		roles = append(roles, role)
	}
	slices.Sort(roles)
	for _, item := range app.AllNavigation {
		if item.Page == nil {
			continue
		}
		params := map[string]string{}
		if item.RecordOf != "" {
			record := records[item.RecordOf]
			if record == nil {
				continue
			}
			m := machinesFor(ctx)[item.RecordOf]
			for name, v := range recordParams(m, record.Values) {
				params[name] = v
			}
			params["id"], params["machine"], params["record"] = record.ID, m.ID, record.ID
		}
		for _, role := range roles {
			if err := trialScreen(ctx, store, cfg, ws, app, item, actors[role], params); err != nil {
				return append(problems, fmt.Sprintf("the screen %q does not open for the role %q: %v", item.Label, role, err))
			}
		}
	}
	return problems
}

func trialScreen(ctx context.Context, store *data.Store, cfg config.Config, ws domain.Workspace, app domain.Application, item domain.NavigationItem, actor domain.Actor, params map[string]string) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("%v", p)
		}
	}()
	targets := linkTargetsFor(ws, app, actor, cfg)
	loader := composition.NewLoader(store, machinesFor(ctx))
	body, err := composition.DeclaredPageCarrying(ctx, loader, actor, params, domain.LocalTime(time.Now(), app.Zone), targets, item.ID, *item.Page, nil)
	if err != nil {
		return err
	}
	return rendering.DeclaredScreen(item.ID, body, nil, rendering.CurrentWorkspaceName(ctx), rendering.Viewer{}, "").Render(ctx, io.Discard)
}
