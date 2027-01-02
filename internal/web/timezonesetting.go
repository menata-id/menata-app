package web

import (
	"errors"
	"net/http"

	"menata.app/internal/data"
	"menata.app/internal/installer"
)

// set_workspace_timezone and set_application_timezone write `timezone:` (the record of the second is the Application's id).
func runSetWorkspaceTimezone(w http.ResponseWriter, req *http.Request, env actionEnv, record string) (string, bool) {
	return setTimezone(w, req, env, "")
}

func runSetApplicationTimezone(w http.ResponseWriter, req *http.Request, env actionEnv, record string) (string, bool) {
	return setTimezone(w, req, env, record)
}

func setTimezone(w http.ResponseWriter, req *http.Request, env actionEnv, appID string) (string, bool) {
	ctx := req.Context()
	if env.reload == nil {
		serverError(w, errors.New("this process has no reload hook configured"))
		return "", false
	}
	manifestPath, _, err := workspaceInstallation(ctx, env.store, env.cfg)
	if err != nil {
		serverError(w, err)
		return "", false
	}
	snapshotBeforeWrite(env.cfg, manifestPath)
	changed, err := installer.SetTimezone(manifestPath, appID, req.FormValue("timezone"))
	var rejected *installer.RejectedError
	switch {
	case errors.As(err, &rejected):
		http.Error(w, rejected.Error(), http.StatusUnprocessableEntity)
		return "", false
	case err != nil:
		serverError(w, err)
		return "", false
	case !changed:
		return "", true
	}
	workspaceID, _ := data.WorkspaceScope(ctx)
	if err := reloadCurrentWorkspace(ctx, env.store, env.reload); err != nil {
		serverError(w, errors.Join(errors.New("the timezone is saved but the reload of "+workspaceID+" failed; a restart picks it up"), err))
		return "", false
	}
	return "", true
}
