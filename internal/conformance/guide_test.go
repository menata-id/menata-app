package conformance

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"menata.app/internal/metadata"
)

// The writing guide is the one document an author reads, so it is held to the loader in the three ways a test can: every key is
// mentioned, every example is YAML (and a whole Machine loads), and the places that say something is not possible do not multiply.
// Whether a sentence about a key is true is still a reader's job.

// guideKeyExceptions are loader keys an author never writes.
var guideKeyExceptions = map[string]string{
	"runtime": "only the runtime's own Machines, embedded in the binary, declare it",
}

func TestEveryLoaderKeyIsInTheWritingGuide(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(repoRoot(), "internal", "metadata", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string]bool{}
	tag := regexp.MustCompile(`yaml:"([a-z0-9_]+)[",]`)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		for _, m := range tag.FindAllStringSubmatch(readFile(t, f), -1) {
			keys[m[1]] = true
		}
	}
	if len(keys) < 100 {
		t.Fatalf("found %d loader keys: this gate is looking in the wrong place", len(keys))
	}
	guide := writingGuide(t)
	var missing []string
	for k := range keys {
		mentioned := regexp.MustCompile("`" + k + `\b|\b` + k + `:`).MatchString(guide)
		_, excused := guideKeyExceptions[k]
		switch {
		case !mentioned && !excused:
			missing = append(missing, k)
		case mentioned && excused:
			t.Errorf("guideKeyExceptions excuses %q, which the guide mentions: remove the entry", k)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("the loader reads %s and the writing guide never mentions it: say what it does in docs/reference/", strings.Join(missing, ", "))
	}
}

var (
	guideFence        = regexp.MustCompile("(?ms)^```ya?ml\n(.*?)^```")
	guideWholeMachine = regexp.MustCompile(`(?m)^id: mch_`)
	guideFields       = regexp.MustCompile(`(?m)^fields:`)
)

func TestWritingGuideExamplesLoad(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join(repoRoot(), "docs", "reference", "*.md"))
	fences, machines := 0, 0
	for _, f := range append(files, docFile("writing-guide.md")) {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, m := range guideFence.FindAllStringSubmatch(string(b), -1) {
			fences++
			example := m[1]
			var any yaml.Node
			if err := yaml.Unmarshal([]byte(example), &any); err != nil {
				t.Errorf("%s: yaml example %d does not parse: %v", filepath.Base(f), i+1, err)
				continue
			}
			if !guideWholeMachine.MatchString(example) || !guideFields.MatchString(example) {
				continue
			}
			machines++
			machine, err := metadata.Parse([]byte(example))
			if err == nil {
				err = metadata.Validate(metadata.Normalize(machine))
			}
			if err != nil {
				t.Errorf("%s: yaml example %d is a whole Machine the loader refuses: %v", filepath.Base(f), i+1, err)
			}
		}
	}
	if fences < 50 || machines == 0 {
		t.Fatalf("read %d examples, %d whole Machines: this gate is measuring nothing", fences, machines)
	}
}

// guideSaysNotPossible counts, per file, the lines that say something is not built. Shrink-only both ways. Such a sentence goes
// stale silently when the code moves on, so a new limit is written in docs/reference/limits.md (not counted here), and a limit that
// is lifted lowers the number.
var guideSaysNotPossible = map[string]int{
	"data.md":          1,
	"grammar.md":       1,
	"page-actions.md":  3, // one of them quotes a reason a user reads ("not yet Paid")
	"rules.md":         1,
	"writing-guide.md": 1, // the row that points to limits.md
}

func TestGuideLimitsDoNotSpread(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join(repoRoot(), "docs", "reference", "*.md"))
	files = append(files, docFile("writing-guide.md"), docFile("getting-started.md"), filepath.Join(repoRoot(), "README.md"))
	says := regexp.MustCompile(`(?i)\bnot (yet )?(built|supported)\b|\bnot yet\b`)
	got := map[string]int{}
	for _, f := range files {
		if filepath.Base(f) == "limits.md" {
			continue
		}
		for _, line := range strings.Split(readFile(t, f), "\n") {
			if says.MatchString(line) {
				got[filepath.Base(f)]++
			}
		}
	}
	for file, n := range got {
		if n != guideSaysNotPossible[file] {
			t.Errorf("%s: %d lines say something is not built, %d listed. Check each is still true; put a new one in docs/reference/limits.md.", file, n, guideSaysNotPossible[file])
		}
	}
	for file := range guideSaysNotPossible {
		if got[file] == 0 {
			t.Errorf("%s no longer says anything is not built: delete its entry", file)
		}
	}
}
