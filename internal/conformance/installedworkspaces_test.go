package conformance

import (
	"path/filepath"
	"sync"

	"menata.app/internal/metadata"
)

// loadInstalledWorkspaces is every Workspace the gates sweep: the ones installed under metadata/workspaces/ and the tracked
// samples under metadata/samples/.
//
// metadata/workspaces/ holds what people build through the UI and is git-ignored except `default`, so a clean clone (CI) has
// only that one. The samples are real installed copies of the library and of the hand-written Applications the gates measure
// (a linking Metric, a `page:` over documents, Production Contracts' computed trees); they stand in for the Workspaces a
// developer's own checkout happens to hold, and a gate that needs a shape names it through them. Slugs never collide: a sample's
// is prefixed `sample-`.
//
// Parsed once per test binary and handed out as a copy of the map (the *App values are shared, and no gate writes to them):
// nineteen gates call this, and each re-decoded every manifest (profiled 2026-11-28, audits/2026-11-25-rencana-percepatan-gerbang.md R2).
func loadInstalledWorkspaces() (metadata.Workspaces, error) {
	installedOnce.Do(func() { installedAll, installedErr = readInstalledWorkspaces() })
	if installedErr != nil {
		return nil, installedErr
	}
	out := make(metadata.Workspaces, len(installedAll))
	for slug, ws := range installedAll {
		out[slug] = ws
	}
	return out, nil
}

var (
	installedOnce sync.Once
	installedAll  metadata.Workspaces
	installedErr  error
)

func readInstalledWorkspaces() (metadata.Workspaces, error) {
	all, err := metadata.LoadWorkspaces(filepath.Join(repoRoot(), "metadata", "workspaces"))
	if err != nil {
		return nil, err
	}
	samples, err := metadata.LoadWorkspaces(filepath.Join(repoRoot(), "metadata", "samples"))
	if err != nil {
		return nil, err
	}
	for slug, ws := range samples {
		all[slug] = ws
	}
	return all, nil
}
