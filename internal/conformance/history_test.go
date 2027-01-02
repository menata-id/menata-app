package conformance

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestNoDevelopmentHistoryInThePublicTree keeps the public tree about what the runtime does and why, not about how it came to be: a
// comment, or a line of a user or contributor document, does not name a design screen or record who asked for something.
//
// A date is allowed only where it is the example being explained (a week that starts on a Saturday), so the files that hold one are
// listed with their count, and the list only shrinks. Concept documents under docs/concepts/ are not read.
func TestNoDevelopmentHistoryInThePublicTree(t *testing.T) {
	marker := regexp.MustCompile(`[Mm]ockup|[Oo]wner(?:'s)? (?:decision|request|instruction)|\([Oo]wner[:,;)]`)
	date := regexp.MustCompile(`\b202\d-\d\d-\d\d`)
	comment := regexp.MustCompile(`^\s*(//|#|/\*|\*)`)
	dateExamples := map[string]int{
		"docs/reference/page-actions.md":            1, // the date an extracted value is read as
		"internal/composition/declaredpage.go":      1, // a value that is not a date
		"internal/composition/declaredpage_test.go": 1,
		"internal/conformance/declaredpage_test.go": 1, // the window one week on
		"internal/data/validate_test.go":            1,
		"internal/expression/context_test.go":       2, // the week and the month of a given day
	}
	found := map[string]int{}
	for _, root := range []string{"../../internal", "../../cmd", "../../metadata", "../../static/js", "../../static/css/input.css", "../../docs/contributing", "../../docs/reference", "../../docs/guide", "../../docs/writing-guide.md", "../../docs/README.md",
		"../../README.md", "../../CONTRIBUTING.md", "../../ROADMAP.md", "../../SECURITY.md"} {
		err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			// A Workspace other than `default` is a developer's own data.
			if d.IsDir() {
				if d.Name() == "testdata" || (filepath.Base(filepath.Dir(path)) == "workspaces" && d.Name() != "default") {
					return filepath.SkipDir
				}
				return nil
			}
			ext := filepath.Ext(path)
			if filepath.Base(filepath.Dir(path)) == "workspaces" && filepath.Base(path) != "default.yaml" {
				return nil
			}
			if strings.HasSuffix(path, "_templ.go") || strings.HasSuffix(path, "history_test.go") || !strings.Contains(".go .templ .yaml .js .css .md", ext) {
				return nil
			}
			data, err := os.ReadFile(filepath.Clean(path))
			if err != nil {
				return err
			}
			rel := strings.TrimPrefix(filepath.ToSlash(path), "../../")
			for i, line := range strings.Split(string(data), "\n") {
				if ext != ".md" && !comment.MatchString(line) {
					continue
				}
				if marker.MatchString(line) {
					t.Errorf("%s:%d: development history in a public file: %s", rel, i+1, strings.TrimSpace(line))
				}
				if date.MatchString(line) {
					found[rel]++
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for file, n := range found {
		if n != dateExamples[file] {
			t.Errorf("%s: %d dated lines, %d listed. A date that records when something happened does not belong here; one that is an example is listed in dateExamples.", file, n, dateExamples[file])
		}
	}
	for file := range dateExamples {
		if found[file] == 0 {
			t.Errorf("%s holds no dated line any more: delete its entry", file)
		}
	}
}
