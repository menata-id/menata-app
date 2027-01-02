package web

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// scriptBytes is what each of the runtime's scripts weighs as it is sent, before compression. Every phone pays for it, so the figure is
// exact and moves only on purpose: a script that grows, a new script, and one that shrinks each change a line here.
var scriptBytes = map[string]int{
	"approvers.js":           610,
	"board.js":               12444,
	"builder-preview.js":     1148,
	"calendar-move.js":       3885,
	"frame.js":               504,
	"leave-guard.js":         1419,
	"new-application.js":     483,
	"pwa.js":                 130,
	"reorder.js":             2216,
	"review-document.js":     1905,
	"shell.js":               5539,
	"signature-placement.js": 2021,
	"tree-move.js":           2134,
}

// inlineHandlers is the script still written on an element, per template: small one-liners that predate the files. It only shrinks.
var inlineHandlers = map[string]int{
	"authshell.templ": 1, // show or hide a password
	"controls.templ":  2, // print, and download as PDF
	"detail.templ":    1, // copy this page's link
	"filter.templ":    1, // apply a filter as it is chosen
}

// Script is the exception (docs/contributing/client-scripts.md): every script is a file under static/js that the list there names,
// no template carries a script of its own, and what a phone downloads is counted.
func TestScriptsAreSmallAndListed(t *testing.T) {
	list, err := os.ReadFile("../../docs/contributing/client-scripts.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, found := strings.Cut(string(list), "\n## The list\n")
	if !found {
		t.Fatal("client-scripts.md has no \"The list\" section")
	}
	section, _, _ = strings.Cut(section, "\n## ")

	paths, err := filepath.Glob("../../static/js/*.js")
	if err != nil || len(paths) == 0 {
		t.Fatalf("no script found (err %v)", err)
	}
	seen := map[string]bool{}
	for _, p := range paths {
		src, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		name, sent := filepath.Base(p), stripScript(src)
		seen[name] = true
		if !strings.Contains(section, "`"+name+"`") {
			t.Errorf("static/js/%s is not named in the list in docs/contributing/client-scripts.md", name)
		}
		if bytes.ContainsRune(sent, '`') || bytes.Contains(sent, []byte("/*")) {
			t.Errorf("static/js/%s has a template literal or a block comment, which stripScript does not read", name)
		}
		if len(sent) != scriptBytes[name] {
			t.Errorf("static/js/%s is sent as %d bytes, and scriptBytes says %d: set it, on purpose", name, len(sent), scriptBytes[name])
		}
	}
	for name := range scriptBytes {
		if !seen[name] {
			t.Errorf("scriptBytes lists %s, which is gone", name)
		}
	}

	handler := regexp.MustCompile(`(?:\son[a-z]+|\s_|\shx-on[:a-z-]*)=["{]`)
	evaluated := regexp.MustCompile(`hx-trigger="[^"]*\[`)
	templs, _ := filepath.Glob("../rendering/*.templ")
	got := map[string]int{}
	for _, f := range templs {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(src), "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "//") {
				continue
			}
			if trimmed == "<script>" {
				t.Errorf("%s carries an inline <script>: make it a file under static/js and load it with scriptFile", filepath.Base(f))
			}
			if evaluated.MatchString(line) {
				t.Errorf("%s has an hx-trigger filter, which the Content-Security-Policy refuses to evaluate: raise a named event from a script", filepath.Base(f))
			}
			if n := len(handler.FindAllString(line, -1)); n > 0 {
				got[filepath.Base(f)] += n
			}
		}
	}
	for f, n := range got {
		if n != inlineHandlers[f] {
			t.Errorf("%s writes %d script attribute(s), inlineHandlers says %d", f, n, inlineHandlers[f])
		}
	}
	for f, n := range inlineHandlers {
		if got[f] == 0 && n != 0 {
			t.Errorf("inlineHandlers lists %s, which writes none: remove it", f)
		}
	}
}

// A script is sent without its comments, cached for good under its content hash, and nothing outside static/js is reachable through it.
func TestScriptAssetsAreStrippedAndCached(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.js"), []byte("// why\n\n\tvar a = 1; // kept\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	handler := scriptAssets(dir)
	// An edit after the router is built is not served: the hash in a page's URL was computed from the file as it was.
	if err := os.WriteFile(filepath.Join(dir, "a.js"), []byte("var edited;\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w
	}
	w := get("/js/a.0123abcd.js")
	if w.Code != http.StatusOK || w.Body.String() != "var a = 1; // kept\n" || !strings.Contains(w.Header().Get("Cache-Control"), "immutable") || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/javascript") {
		t.Errorf("got %d %q %v", w.Code, w.Body.String(), w.Header())
	}
	if c := get("/js/a.js").Header().Get("Cache-Control"); c != "no-cache" {
		t.Errorf("an unhashed URL must be revalidated, got %q", c)
	}
	for _, path := range []string{"/js/missing.js", "/js/../scripts_test.go", "/js/sub/a.js", "/js/a.css"} {
		if code := get(path).Code; code != http.StatusNotFound {
			t.Errorf("%s answered %d, want 404", path, code)
		}
	}
}
