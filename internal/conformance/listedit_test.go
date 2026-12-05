package conformance

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TestAListIsEditedInPlaceOnlyThroughTheBuilder: a list is changed in place (installer.EditList, a text edit of the Workspace's own files) only by internal/builder's
// Commit, which takes the Workspace's lock and refuses a stale edit first. A door -- the inspector, the assistant, anything after them -- that called
// installer.EditList itself would write with neither, and two people editing one Workspace could overwrite each other without being told.
func TestAListIsEditedInPlaceOnlyThroughTheBuilder(t *testing.T) {
	call := regexp.MustCompile(`\binstaller\.EditList\(`)
	var hits []string
	for _, root := range []string{"../../internal", "../../cmd"} {
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			slash := filepath.ToSlash(path)
			if strings.Contains(slash, "/internal/builder/") || strings.Contains(slash, "/internal/installer/") {
				return nil
			}
			src, rerr := os.ReadFile(path)
			if rerr != nil {
				return nil
			}
			for i, l := range strings.Split(string(src), "\n") {
				if code, _, _ := strings.Cut(l, "//"); call.MatchString(code) {
					hits = append(hits, slash+":"+strconv.Itoa(i+1))
				}
			}
			return nil
		})
	}
	if len(hits) > 0 {
		t.Errorf("a list is edited in place outside internal/builder, past its lock and version check; stage an edit_list_text operation (builder.NewEditListText) and let builder.Commit write it: %v", hits)
	}
}
