package aiassist

import (
	"fmt"

	"menata.app/internal/domain"
	"menata.app/internal/installer"
	"menata.app/internal/metadata"
)

// Staged writes change into a throwaway copy of the Workspace and loads it: the Workspace as it would be once published, and
// the id of the Application the change is about. Nothing reaches the live files. The caller calls cleanup.
func Staged(manifestPath string, change GeneratedChange) (ws domain.Workspace, appID string, cleanup func(), err error) {
	staged, cleanup, err := installer.StageWorkspace(manifestPath)
	if err != nil {
		return ws, "", nil, err
	}
	// The copy must load before the change is written into it: a copy that does not is the server's fault, not the proposal's.
	if _, err = metadata.LoadApplication(staged); err != nil {
		cleanup()
		return ws, "", nil, fmt.Errorf("the copy of the workspace made to try the change does not load: %w", err)
	}
	if change.Kind == KindUpdateApplication {
		change.ConfirmedRemovals = allRemovalKeys(staged, change)
	}
	appID, err = Write(staged, change, FileMachineResolver{WorkspaceManifestPath: staged})
	if err != nil {
		cleanup()
		return ws, "", nil, err
	}
	if change.Kind == KindUpdateApplication {
		appID = change.TargetAppID
	}
	loaded, err := metadata.LoadApplication(staged)
	if err != nil {
		cleanup()
		return ws, "", nil, installer.Rejected(err)
	}
	return loaded.Workspace, appID, cleanup, nil
}
