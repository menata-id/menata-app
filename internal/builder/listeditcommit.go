package builder

import (
	"sync"

	"menata.app/internal/installer"
)

// ReviewListEdit is what CommitListEdit would write, without writing it: the files, each with its text before and after, already checked to load. It is the
// plan a person (or the assistant) sees before a list edit is applied, the way Review is for a model-pattern edit.
func ReviewListEdit(workspaceManifestPath string, e installer.ListEdit) ([]installer.FileChange, error) {
	return installer.PlanListEdit(workspaceManifestPath, e)
}

// CommitListEdit applies a list edit the text-edit way (installer.EditList) behind the same fence Commit puts round the model way: one writer per Workspace manifest
// at a time, and only if the installation is still the one the edit was reviewed against (ErrStale otherwise, so nothing is applied blind). It reports whether anything
// changed. Snapshot and reload belong to the caller, as for Commit. This is the only way outside internal/installer to change a list in place: a door that called
// installer.EditList itself would skip the lock and the version.
func CommitListEdit(workspaceManifestPath string, e installer.ListEdit, version string) (bool, error) {
	mu, _ := lock.LoadOrStore(workspaceManifestPath, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	defer mu.(*sync.Mutex).Unlock()

	live, err := Version(workspaceManifestPath)
	if err != nil {
		return false, err
	}
	if live != version {
		return false, ErrStale
	}
	return installer.EditList(workspaceManifestPath, e)
}
