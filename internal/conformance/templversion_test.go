package conformance

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// TestTemplIsOneVersion holds the templ generator and the templ runtime to one version. The version is written in five
// places -- go.mod (the runtime the generated code imports), the Makefile and both CI jobs (the generator, pinned so the
// generated output cannot drift silently), and the header of every *_templ.go -- and a change to any one without the
// others builds nothing: generated code calls runtime functions the other version does not have.
//
// What forced it (measured 2026-11-28, `gh run list` over 200 runs): three of the five failed Build runs were Dependabot
// pull requests bumping only go.mod's templ (0.3.1100, 0.3.1118) while the generator stayed 0.3.1020; CI died with
// "undefined: templ.ResolveAttributeValue" and nothing said why. This names the mismatch. A real upgrade moves all five
// together; .github/dependabot.yml ignores templ version updates for the same reason (security updates still open).
func TestTemplIsOneVersion(t *testing.T) {
	root := repoRoot()
	read := func(rel string) string {
		b, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		return string(b)
	}
	find := func(rel, pattern string) []string {
		var out []string
		for _, m := range regexp.MustCompile(pattern).FindAllStringSubmatch(read(rel), -1) {
			out = append(out, m[1])
		}
		return out
	}

	found := map[string][]string{
		"go.mod":                   find("go.mod", `github\.com/a-h/templ (v[0-9.]+)`),
		"Makefile":                 find("Makefile", `a-h/templ/cmd/templ@(v[0-9.]+)`),
		".github/workflows/ci.yml": find(".github/workflows/ci.yml", `a-h/templ/cmd/templ@(v[0-9.]+)`),
	}
	want := map[string]int{"go.mod": 1, "Makefile": 1, ".github/workflows/ci.yml": 2}

	header := map[string]bool{}
	headerRe := regexp.MustCompile(`(?m)^// templ: version: (v[0-9.]+)`)
	err := filepath.WalkDir(filepath.Join(root, "internal"), func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, "_templ.go") {
			return err
		}
		b, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		if m := headerRe.FindSubmatch(b); m != nil {
			header[string(m[1])] = true
		} else {
			t.Errorf("%s has no `// templ: version:` header", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for v := range header {
		found["*_templ.go headers"] = append(found["*_templ.go headers"], v)
	}

	// A pattern that stopped matching would make every comparison below vacuous.
	for src, n := range want {
		if len(found[src]) != n {
			t.Errorf("%s names templ %d time(s), want %d -- did its spelling change? this gate reads it by pattern", src, len(found[src]), n)
		}
	}
	if len(header) == 0 {
		t.Fatal("no generated *_templ.go found")
	}

	versions := map[string][]string{}
	for src, vs := range found {
		for _, v := range vs {
			versions[v] = append(versions[v], src)
		}
	}
	if len(versions) > 1 {
		var lines []string
		for v, srcs := range versions {
			sort.Strings(srcs)
			lines = append(lines, "  "+v+": "+strings.Join(srcs, ", "))
		}
		sort.Strings(lines)
		t.Errorf("templ is not one version:\n%s\nmove go.mod, the Makefile pin, both ci.yml pins and the generated headers (`make generate`) together", strings.Join(lines, "\n"))
	}
}
