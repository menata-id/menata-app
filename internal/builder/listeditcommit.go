package builder

import "menata.app/internal/installer"

// ReviewListEdit is what a list edit would write, without writing it: the files, each with its text before and after, already checked to load. A form asks it whether a
// wish would change anything before it stages one. Writing a list edit is not here: a text edit is an operation of a draft (OpEditListText), and Commit carries it out
// behind the Workspace's lock, the staleness check and the all-or-none restore.
func ReviewListEdit(workspaceManifestPath string, e installer.ListEdit) ([]installer.FileChange, error) {
	return installer.PlanListEdit(workspaceManifestPath, e)
}
