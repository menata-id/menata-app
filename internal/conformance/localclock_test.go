package conformance

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Which day "today" is depends on the declared `timezone:`, so a clock reading that reaches a date is taken there: wrapped
// in LocalTime, or handed to a function that converts it for the Machine. Every other reading in the screen and write code
// is a duration or a file stamp, and is counted here; a new one fails until someone says which it is.
var clockReadsOutsideTheTimezone = map[string]int{
	"web/applicationswitch.go": 2, // the publish undo window
	"web/aiupdate.go":          1, // a log line
	"web/assistantbudget.go":   1, // a budget window
	"web/extract.go":           2, // a rate window and a duration
	"web/middleware.go":        1, // request duration
	"web/ratelimit.go":         2, // rate windows
	"web/reloadworkspace.go":   1, // a snapshot's file name
	"web/runtimeactions.go":    2, // snapshot file names
	"composition/loader.go":    1, // the publish undo window
}

func TestClockReadingsThatReachADateUseTheTimezone(t *testing.T) {
	// Functions that convert the reading themselves, from the Machine they are given.
	converts := regexp.MustCompile(`LocalTime\(time\.Now\(\)|(AssignNumbers|ApplyTransitionSets|PlanGenerated|DryRun|RecordCards|ResolveInputDefaults|WithViewer)\(.*time\.Now\(\)`)
	got := map[string]int{}
	for _, dir := range []string{"web", "composition"} {
		files, err := filepath.Glob(filepath.Join("..", dir, "*.go"))
		if err != nil || len(files) == 0 {
			t.Fatalf("read %s: %v", dir, err)
		}
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") || strings.HasSuffix(f, "_templ.go") {
				continue
			}
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			for _, line := range strings.Split(string(src), "\n") {
				if strings.Contains(line, "time.Now()") && !strings.HasPrefix(strings.TrimSpace(line), "//") && !converts.MatchString(line) {
					got[dir+"/"+filepath.Base(f)]++
				}
			}
		}
	}
	for f, n := range got {
		if n != clockReadsOutsideTheTimezone[f] {
			t.Errorf("%s reads the clock %d times outside the timezone, expected %d: wrap a reading that reaches a date in domain.LocalTime", f, n, clockReadsOutsideTheTimezone[f])
		}
	}
	for f := range clockReadsOutsideTheTimezone {
		if got[f] == 0 {
			t.Errorf("%s no longer reads the clock; remove its entry", f)
		}
	}
}
