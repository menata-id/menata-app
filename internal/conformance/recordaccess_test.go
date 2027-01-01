package conformance

import (
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestEveryRecordStatementAppliesAccess reads internal/data: a function that reads, updates or deletes `records` applies the viewer's
// access condition, or is listed here with why it needs none. A new read that forgets it would show a restricted record to anyone.
func TestEveryRecordStatementAppliesAccess(t *testing.T) {
	// The function, and why it may see every record.
	unfiltered := map[string]string{
		"CreateRecord":         "the next sort position; a write into a record one may not see is refused by the relation check",
		"EachRecordPage":       "the system's recompute after a formula changes",
		"PlaceRecord":          "renumbers positions; returns no record",
		"HighestNumber":        "a number is unique across the Workspace, whoever asks",
		"ResolveUserWorkspace": "reads mch_user to find a session's Workspace",
	}
	files, err := filepath.Glob("../data/*.go")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		src, err := os.ReadFile(filepath.Clean(path))
		if err != nil {
			t.Fatal(err)
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			var b strings.Builder
			if err := printer.Fprint(&b, fset, fn.Body); err != nil {
				t.Fatal(err)
			}
			body := b.String()
			if !strings.Contains(body, "FROM records") && !strings.Contains(body, "UPDATE records") {
				continue
			}
			name := fn.Name.Name
			filtered := strings.Contains(body, "andAccess(") || strings.Contains(body, "accessCondition(") || filepath.Base(path) == "access.go"
			if _, listed := unfiltered[name]; listed {
				seen[name] = true
			} else if !filtered {
				t.Errorf("%s: %s touches records without the access condition (andAccess)", path, name)
			}
		}
	}
	for name := range unfiltered {
		if !seen[name] {
			t.Errorf("%s no longer touches records: delete its entry", name)
		}
	}
}
