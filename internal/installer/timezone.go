package installer

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"menata.app/internal/domain"
	"menata.app/internal/metadata"
)

// topLevelTimezone matches the `timezone:` key at the left margin, and topLevelWorkspace the manifest's own first key.
var (
	topLevelTimezone  = regexp.MustCompile(`(?m)^timezone:[^\n]*\n?`)
	topLevelWorkspace = regexp.MustCompile(`(?m)^workspace:[^\n]*\n`)
)

// SetTimezone writes `timezone:` into this Workspace's manifest, or into one installed Application's file when appID is
// set, and removes the key when value is empty. A one-line text edit, load-verified and put back if the Workspace does not
// load. It reports whether the file changed.
func SetTimezone(workspaceManifestPath, appID, value string) (changed bool, err error) {
	if _, ok := domain.ParseTimezone(value); value != "" && !ok {
		return false, Rejected(fmt.Errorf("%q is not hours from UTC", value))
	}
	path, after := workspaceManifestPath, topLevelWorkspace
	if appID != "" {
		rel, err := applicationFileOf(workspaceManifestPath, appID)
		if err != nil {
			return false, err
		}
		path, after = filepath.Join(filepath.Dir(workspaceManifestPath), rel), topLevelID
	}
	src, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	var line []byte
	if value != "" {
		line = []byte("timezone: \"" + value + "\"\n")
	}
	next := src
	switch {
	case topLevelTimezone.Match(src):
		next = topLevelTimezone.ReplaceAll(src, line)
	case value != "":
		loc := after.FindIndex(src)
		if loc == nil {
			return false, Rejected(fmt.Errorf("%s has no line to write the timezone after", filepath.Base(path)))
		}
		next = append(append(append([]byte{}, src[:loc[1]]...), line...), src[loc[1]:]...)
	}
	if bytes.Equal(src, next) {
		return false, nil
	}
	written := NewWriteSet()
	if err := written.Note(path); err != nil {
		return false, err
	}
	write := WriteFileStrict[WorkspaceManifestCheckDoc]
	if appID != "" {
		write = WriteFileStrict[FullApplicationCheckDoc]
	}
	if err := write(path, next); err != nil {
		written.Rollback()
		return false, err
	}
	if _, err := metadata.LoadApplication(workspaceManifestPath); err != nil {
		written.Rollback()
		return false, Rejected(fmt.Errorf("the timezone was written but the Workspace does not load, so it has been put back: %w", err))
	}
	return true, nil
}
