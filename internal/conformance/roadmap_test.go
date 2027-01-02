package conformance

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestRoadmapIsWrittenForThePublic keeps ROADMAP.md a page for someone deciding whether to use the product: what it does and what
// comes next, in short plain lines. How something is built, checked or planned in detail is development writing and belongs
// elsewhere.
//
// It judges form, not fit: code, file names, dates, hashes and working vocabulary are refused, a line and the whole page are
// bounded, and the three sections are fixed. A line that passes can still be about the wrong thing; read it as a newcomer would.
func TestRoadmapIsWrittenForThePublic(t *testing.T) {
	body, err := os.ReadFile(filepath.Join(repoRoot(), "ROADMAP.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range roadmapProblems(string(body)) {
		t.Error(p)
	}
}

const (
	roadmapMaxWords     = 450
	roadmapMaxLineWords = 25
)

var roadmapSections = []string{"Shipped", "In progress", "Planned"}

var roadmapNotForReaders = []struct {
	re  *regexp.Regexp
	why string
}{
	{regexp.MustCompile("`"), "code formatting: say it in words"},
	{regexp.MustCompile(`\b\w+_\w+\b`), "an identifier from the code or the metadata"},
	{regexp.MustCompile(`\.(go|templ|md|yaml|js|sh)\b|\b(internal|docs|cmd)/`), "a file name or path"},
	{regexp.MustCompile(`\b20\d\d-\d\d|\b[0-9a-f]{7,40}\b`), "a date or a commit hash"},
	{regexp.MustCompile(`(?i)\b(tests?|gates?|ratchets?|slices?|audits?|backlog|corpus|refactor\w*|measured|conformance|runtime|loader|ledger|stage \d)\b`), "development vocabulary"},
	{regexp.MustCompile(`(?i)\bfrom now on\b|\bdone means\b|\bmockups?\b|\bowner\b`), "a note to the people building it"},
}

func roadmapProblems(doc string) []string {
	var problems, sections []string
	words := 0
	// A wrapped line continues its bullet or paragraph, so a long sentence cannot pass by being broken up.
	var blocks []string
	for _, line := range strings.Split(doc, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "## "):
			sections = append(sections, strings.TrimPrefix(line, "## "))
			blocks = append(blocks, "")
		case trimmed == "" || strings.HasPrefix(line, "#"):
			blocks = append(blocks, "")
		case len(blocks) > 0 && blocks[len(blocks)-1] != "" && strings.HasPrefix(line, " "):
			blocks[len(blocks)-1] += " " + trimmed
		default:
			blocks = append(blocks, trimmed)
		}
	}
	for _, b := range blocks {
		n := len(strings.Fields(b))
		words += n
		if strings.HasPrefix(b, "- ") && n > roadmapMaxLineWords+1 {
			problems = append(problems, "a bullet is too long for a roadmap line: "+b)
		}
		for _, rule := range roadmapNotForReaders {
			if m := rule.re.FindString(b); m != "" {
				problems = append(problems, "ROADMAP.md is public; "+rule.why+" (\""+m+"\") in: "+b)
			}
		}
	}
	if words > roadmapMaxWords {
		problems = append(problems, "ROADMAP.md is too long: shorten a line before adding one")
	}
	if strings.Join(sections, ",") != strings.Join(roadmapSections, ",") {
		problems = append(problems, "ROADMAP.md has the sections "+strings.Join(roadmapSections, ", ")+", in that order, and no other")
	}
	return problems
}

func TestRoadmapProblemsAreFound(t *testing.T) {
	ok := "# R\n\n## Shipped\n- Boards.\n\n## In progress\n\n## Planned\n- Maps.\n"
	if p := roadmapProblems(ok); len(p) != 0 {
		t.Fatalf("a plain roadmap was refused: %v", p)
	}
	for _, bad := range []string{
		"- Uses `x`.", "- The card_fields key.", "- See docs/x.", "- Since 2027-01-01.", "- Commit 1a2b3c4d.", "- Held by a gate.",
		"- From now on, more.", "- " + strings.Repeat("word ", 30), "- A bullet\n  that goes on " + strings.Repeat("word ", 30), "\n## Notes\n- x.",
	} {
		if len(roadmapProblems(ok+bad+"\n")) == 0 {
			t.Errorf("not refused: %q", bad)
		}
	}
}
