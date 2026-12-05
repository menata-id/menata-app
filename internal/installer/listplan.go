package installer

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"menata.app/internal/metadata"
)

// FileChange is one file an edit would write: the text it has now and the text it would have.
type FileChange struct {
	Path   string
	Before string
	After  string
}

// PlanListEdit is EditList without the write: the files e would change, each with its text before and after, verified to load as a Workspace on a scratch copy of the
// files the manifest names, so a change that would not load is refused here, before anything of the live installation has been touched. It writes nothing under the
// manifest's directory. An edit that changes nothing is an empty plan.
func PlanListEdit(workspaceManifestPath string, e ListEdit) ([]FileChange, error) {
	if err := validateListEdit(e); err != nil {
		return nil, err
	}
	files, checks, err := listEditFiles(workspaceManifestPath, e)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, nil
	}
	scratch, err := os.MkdirTemp("", "list-edit-plan-*")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(scratch) }()
	copyOf, err := scratchCopy(workspaceManifestPath, scratch)
	if err != nil {
		return nil, err
	}
	var plan []FileChange
	for path, next := range files {
		before, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		dst, ok := copyOf[path]
		if !ok {
			return nil, fmt.Errorf("%s is not among the files the manifest names", path)
		}
		if err := checks[path](dst, next); err != nil {
			return nil, err
		}
		plan = append(plan, FileChange{Path: path, Before: string(before), After: string(next)})
	}
	slices.SortFunc(plan, func(a, b FileChange) int { return strings.Compare(a.Path, b.Path) })
	if _, err := metadata.LoadApplication(copyOf[workspaceManifestPath]); err != nil {
		return nil, Rejected(fmt.Errorf("the change would leave the Workspace unable to load: %w", err))
	}
	return plan, nil
}

// scratchCopy copies the manifest and every file it names into scratch, keeping their places relative to one another (under the deepest directory they all share,
// so a file the manifest reaches by "../" or by "../../" lands where the loader will look for it), and answers where each original went, the manifest included.
func scratchCopy(manifestPath, scratch string) (map[string]string, error) {
	base := filepath.Dir(manifestPath)
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Machines     []string `yaml:"machines"`
		Applications []string `yaml:"applications"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	sources := []string{manifestPath}
	for _, rel := range append(slices.Clone(doc.Machines), doc.Applications...) {
		sources = append(sources, filepath.Join(base, rel))
	}
	root := base
	for _, src := range sources {
		for {
			if rel, err := filepath.Rel(root, src); err == nil && !strings.HasPrefix(rel, "..") {
				break
			}
			up := filepath.Dir(root)
			if up == root {
				return nil, errors.New("the manifest names files with no directory in common")
			}
			root = up
		}
	}
	home := filepath.Join(scratch, "w")
	out := map[string]string{}
	for _, src := range sources {
		rel, err := filepath.Rel(root, src)
		if err != nil {
			return nil, err
		}
		b, err := os.ReadFile(src)
		if err != nil {
			return nil, err
		}
		dst := filepath.Join(home, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(dst, b, 0o644); err != nil {
			return nil, err
		}
		out[src] = dst
	}
	return out, nil
}
