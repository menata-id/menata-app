package web

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"menata.app/internal/aiassist"
	"menata.app/internal/applog"
	"menata.app/internal/data"
)

// THE LOG IS A CONTRACT (audits/2026-12-04-peta-pembaca-log-sebelum-slog.md).
//
// Scripts a person runs (guides/ai-*-report.sh, the awk of log-review.md Appendix B) and tests read these lines by
// shape: their field order, which values are quoted, the date prefix. A change that keeps every message but moves a
// field leaves each of those readers running and reporting nothing. Each test below drives the real emitter, then holds
// the line to its reader: first a pattern copied from the reader, then (when the companion repo is checked out beside
// this one) the reader itself. A migration of the logging (slog) has to leave all of them green, untouched.

// captured runs emit with the std logger writing the date prefix to a buffer and returns the line(s) it wrote.
func captured(t *testing.T, emit func()) string {
	t.Helper()
	var buf bytes.Buffer
	prevOut, prevFlags := log.Writer(), log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(log.LstdFlags)
	defer func() { log.SetOutput(prevOut); log.SetFlags(prevFlags) }()
	emit()
	return buf.String()
}

// datePrefix is what every reader anchors on ("2026/10/05 01:09:47 ").
var datePrefix = regexp.MustCompile(`^\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2} `)

// contractLine is one line: how it is made, and the pattern its reader depends on.
type contractLine struct {
	name   string
	emit   func()
	reader *regexp.Regexp // from the reader named in the comment beside it
}

func contractLines() []contractLine {
	ctx := data.WithWorkspaceScope(context.Background(), "ws_a")
	return []contractLine{
		// ai-reject-report.sh: sed -E 's/.*AI-REJECT stage=([a-z]+) final=([a-z]+) attempt=[0-9]+ workspace=[^ ]+ session=[^ ]+ issue=(.*)$/'
		{"AI-REJECT", func() {
			logAIReject(ctx, "sess1", "publish", "returned", 2, errors.New("machine mch_x is already here"))
		},
			regexp.MustCompile(`AI-REJECT stage=([a-z]+) final=([a-z]+) attempt=[0-9]+ workspace=[^ ]+ session=[^ ]+ issue=("[^"]*")$`)},
		// ai-update-report.sh: sed -E 's/.*AI-UPDATE app=([^ ]+) workspace=[^ ]+ session=[^ ]+ age_hours=([^ ]+) adds=([0-9]+) changes=([0-9]+) removes=([0-9]+) plan=(.*)$/'
		// (its emitter has no function of its own; aiupdate_test.go holds that line, and this table holds the reader's pattern in TestAIUpdateLineStillMatchesItsReader)
		// ai-gap-report.sh: picks key=, class=, requested=, session=, workspace=, kind= by name from a line that begins AI-GAP
		{"AI-GAP", func() {
			logAIGap("ws_a", "sess1", aiassist.CapabilityGap{Kind: "runtime", Requested: "board view", Note: "n", CapabilityKey: "board-view", Class: "ui_component", IdealCapability: "A board."})
		}, regexp.MustCompile(`AI-GAP kind=runtime workspace=ws_a session=sess1 requested="board view" note="n" key=board-view class=ui_component ideal="A board\." shape="" where="" intent="" benchmark=""$`)},
		// log-review.md D.4: AI-PROVIDER fault= status= session=
		{"AI-PROVIDER", func() { logAIProvider(aiassist.Fault("quota"), 429, "sess1") },
			regexp.MustCompile(`AI-PROVIDER fault=quota status=429 session=sess1$`)},
		{"APP-SWITCH", func() { logAppSwitch("app_a", "ws_a", true) }, regexp.MustCompile(`APP-SWITCH app=app_a workspace=ws_a inactive=true$`)},
		{"APP-UNDO", func() { logAppUndo("app_a", "ws_a") }, regexp.MustCompile(`APP-UNDO app=app_a workspace=ws_a$`)},
		{"BUILDER-APPLY", func() { logBuilderApply("app_a", "ws_a", 3) }, regexp.MustCompile(`BUILDER-APPLY app=app_a workspace=ws_a ops=3$`)},
		{"RECORD-PATCH", func() { logPatch("mch_task", "rec_1", []string{"fld_a", "fld_b"}) },
			regexp.MustCompile(`RECORD-PATCH machine=mch_task record=rec_1 fields=fld_a,fld_b$`)},
		{"AI-EXTRACT-FAIL", func() { logExtractFailed("nav_x", "mch_x", 1200, 1500*time.Millisecond, errors.New("model said no")) },
			regexp.MustCompile(`AI-EXTRACT-FAIL nav=nav_x machine=mch_x bytes=1200 after=1\.5s: "model said no"$`)},
		{"AI-EXTRACT-EMPTY", func() { logExtractEmpty("nav_x", "mch_x", "ext_1", 1200, 2*time.Second) },
			regexp.MustCompile(`AI-EXTRACT-EMPTY nav=nav_x machine=mch_x extraction=ext_1 bytes=1200 took=2s$`)},
		{"AI-EXTRACT", func() { logExtractSaved("nav_x", "mch_x", "ext_1", 1200, 7, 3, 2*time.Second) },
			regexp.MustCompile(`AI-EXTRACT nav=nav_x machine=mch_x extraction=ext_1 bytes=1200 values=7 rows=3 took=2s$`)},
		// log-review.md: rid= closes the line, after the counts
		{"ASSISTANT-LIMIT", func() {
			logAssistantLimit(applog.WithRequestID(ctx, "abc"), "ws_a", "usr_1", 41, 40, 7, 120)
		},
			regexp.MustCompile(`ASSISTANT-LIMIT ws=ws_a user=usr_1 turns_user=41/40 turns_workspace=7/120 rid=abc$`)},
		{"READY-FAIL", func() { logReadyFail(applog.WithRequestID(ctx, "abc"), errors.New("dial refused")) },
			regexp.MustCompile(`READY-FAIL: dial refused rid=abc$`)},
	}
}

// TestEveryContractLineKeepsItsShape: each emitter writes exactly one line, behind the date prefix, matching the pattern
// its reader depends on.
func TestEveryContractLineKeepsItsShape(t *testing.T) {
	for _, c := range contractLines() {
		t.Run(c.name, func(t *testing.T) {
			out := captured(t, c.emit)
			if strings.Count(out, "\n") != 1 || !strings.HasSuffix(out, "\n") {
				t.Fatalf("want exactly one line, got %q", out)
			}
			if !datePrefix.MatchString(out) {
				t.Errorf("the line lost its date prefix, which every reader anchors on: %q", out)
			}
			if !c.reader.MatchString(strings.TrimSuffix(out, "\n")) {
				t.Errorf("the line no longer matches its reader's pattern %s:\n%s", c.reader, out)
			}
		})
	}
}

// TestAIUpdateLineStillMatchesItsReader: the AI-UPDATE emitter is inside a larger function, so it is held through the
// capture its own test makes (aiupdate_test.go) and the reader's sed pattern here.
func TestAIUpdateLineStillMatchesItsReader(t *testing.T) {
	reader := regexp.MustCompile(`.*AI-UPDATE app=([^ ]+) workspace=[^ ]+ session=[^ ]+ age_hours=([^ ]+) adds=([0-9]+) changes=([0-9]+) removes=([0-9]+) plan=(.*)$`)
	line := captured(t, func() {
		log.Printf("AI-UPDATE app=%s workspace=%s session=%s age_hours=%s adds=%d changes=%d removes=%d plan=%q", "app_a", "ws_a", "s1", "0.5", 1, 2, 3, "add: x; change: y")
	})
	if !reader.MatchString(strings.TrimSpace(line)) {
		t.Errorf("sample line does not match the reader: %s", line)
	}
	src, err := os.ReadFile("aiupdate.go")
	if err != nil {
		t.Fatal(err)
	}
	want := `"AI-UPDATE app=%s workspace=%s session=%s age_hours=%s adds=%d changes=%d removes=%d plan=%q"`
	if !strings.Contains(string(src), want) {
		t.Errorf("aiupdate.go no longer writes the AI-UPDATE format the reader expects: %s", want)
	}
}

// companion returns the doc repo's guides directory when it is checked out beside this repo, "" otherwise.
func companion(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "..", "..", "menata-app-document", "guides"))
	if err != nil {
		return ""
	}
	if _, err := os.Stat(filepath.Join(dir, "ai-reject-report.sh")); err != nil {
		return ""
	}
	return dir
}

// TestTheReportScriptsReadTheLinesTheRuntimeWrites runs the real scripts over lines the real emitters wrote. A script
// that no longer matches prints nothing, so "something came out, and it names what was written" is the whole assertion.
func TestTheReportScriptsReadTheLinesTheRuntimeWrites(t *testing.T) {
	guides := companion(t)
	if guides == "" {
		t.Skip("menata-app-document is not checked out beside this repo")
	}
	lines := captured(t, func() {
		logAIReject(data.WithWorkspaceScope(context.Background(), "ws_a"), "sess1", "publish", "returned", 2, errors.New("machine mch_x is already here"))
		logAIGap("ws_a", "sess1", aiassist.CapabilityGap{Kind: "runtime", Requested: "board view", Note: "n", CapabilityKey: "board-view", Class: "ui_component", IdealCapability: "A board."})
		log.Printf("AI-UPDATE app=%s workspace=%s session=%s age_hours=%s adds=%d changes=%d removes=%d plan=%q", "app_a", "ws_a", "s1", "0.5", 1, 2, 3, "add: x")
	})
	path := filepath.Join(t.TempDir(), "app.log")
	if err := os.WriteFile(path, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	for script, want := range map[string]string{
		"ai-reject-report.sh": "publish returned",
		"ai-update-report.sh": "app_a age_h=0.5 +1 ~2 -3",
		"ai-gap-report.sh":    "board-view",
	} {
		out, err := exec.Command("sh", filepath.Join(guides, script), path).CombinedOutput()
		if err != nil {
			t.Errorf("%s failed: %v\n%s", script, err, out)
			continue
		}
		if !strings.Contains(string(out), want) {
			t.Errorf("%s printed %q, which does not name %q: the line shape and the script have come apart", script, out, want)
		}
	}
}

// TestTheRouteScriptsReadTheRequestLine runs log-review.md's Appendix B awk over a request line the real middleware
// wrote: the route must come out as the chi pattern and the query count as written.
func TestTheRouteScriptsReadTheRequestLine(t *testing.T) {
	guides := companion(t)
	if guides == "" {
		t.Skip("menata-app-document is not checked out beside this repo")
	}
	doc, err := os.ReadFile(filepath.Join(guides, "log-review.md"))
	if err != nil {
		t.Skip("log-review.md unreadable")
	}
	appendix := string(doc)[strings.Index(string(doc), "## Lampiran B"):]
	blocks := regexp.MustCompile("(?s)```sh\n(.*?)```").FindAllStringSubmatch(appendix, 2)
	if len(blocks) != 2 {
		t.Fatalf("want the two scripts of Appendix B, found %d fenced blocks", len(blocks))
	}

	r := chi.NewRouter()
	r.Use(requestID, queryDiagnostics)
	r.Get("/machines/{machineID}/records/{id}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	line := captured(t, func() {
		r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/machines/mch_task/records/rec_ab12cd", nil))
	})
	dir := t.TempDir()
	logPath := filepath.Join(dir, "app.log")
	if err := os.WriteFile(logPath, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"/machines/{machineID}/records/{id}", "/machines/{machineID}/records/{id}"} {
		script := filepath.Join(dir, "s"+string(rune('0'+i))+".sh")
		if err := os.WriteFile(script, []byte(blocks[i][1]), 0o700); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command("sh", script, logPath).CombinedOutput()
		if err != nil {
			t.Fatalf("script %d failed: %v\n%s", i, err, out)
		}
		if !strings.Contains(string(out), want) {
			t.Errorf("script %d printed %q, want it to name the route %q (request line was %q)", i, out, want, line)
		}
	}
}

// TestNoSourceReplacesTheLoggerWithoutTheContract: the line tests above build their output through the std logger, so a
// process-wide swap made in main (slog.SetDefault turns every log.Printf into `time=… level=INFO msg="…"`; log.SetFlags or
// SetPrefix drops the date every reader anchors on) would pass all of them while changing every line in production. Measured
// 2026-12-04 (audits/2026-12-04-peta-pembaca-log-sebelum-slog.md §3). A migration installs its handler by making the
// std logger write the contract's shape, and then edits this list on purpose.
func TestNoSourceReplacesTheLoggerWithoutTheContract(t *testing.T) {
	forbidden := regexp.MustCompile(`\b(slog\.SetDefault|log\.SetFlags|log\.SetPrefix)\(`)
	var hits []string
	for _, root := range []string{"../../cmd", ".."} {
		_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			src, rerr := os.ReadFile(path)
			if rerr != nil {
				return nil
			}
			for i, l := range strings.Split(string(src), "\n") {
				if code, _, _ := strings.Cut(l, "//"); forbidden.MatchString(code) {
					hits = append(hits, fmt.Sprintf("%s:%d", path, i+1))
				}
			}
			return nil
		})
	}
	if len(hits) > 0 {
		t.Errorf("non-test code replaces the process logger, which changes every line's shape: %v", hits)
	}
}

// TestTheFailurePhrasesTheReviewGrepsForStayWritten: log-review.md §2.1 greps these as phrases, not as fields. The phrase
// stays first on the line; the level and the request id follow it (`lvl=ERROR rid=<id>`), the id being the one the
// response carried, which is also the one the person is shown on the 500 page.
func TestTheFailurePhrasesTheReviewGrepsForStayWritten(t *testing.T) {
	cases := map[string]struct {
		err  error
		want string
	}{
		"fault":     {errors.New("boom"), "internal error: boom lvl=ERROR rid=r-1\n"},
		"abandoned": {context.Canceled, "request abandoned by client: context canceled lvl=WARN rid=r-1\n"},
	}
	for name, c := range cases {
		rec := httptest.NewRecorder()
		rec.Header().Set(requestIDHeader, "r-1")
		out := captured(t, func() { serverError(rec, c.err) })
		if !datePrefix.MatchString(out) || !strings.HasSuffix(out, " "+c.want) {
			t.Errorf("%s: want a dated line ending %q, got %q", name, c.want, out)
		}
	}
}

// TestTheErrorPageNamesTheIdTheLogLineCarries: a person reporting "it failed" can quote the id, and the same id is on the log line.
func TestTheErrorPageNamesTheIdTheLogLineCarries(t *testing.T) {
	rec := httptest.NewRecorder()
	rec.Header().Set(requestIDHeader, "r-9")
	line := captured(t, func() { serverError(rec, errors.New("boom")) })
	if got := rec.Body.String(); got != "internal error (request r-9)\n" || rec.Code != 500 {
		t.Errorf("500 page = %d %q", rec.Code, got)
	}
	if !strings.HasSuffix(line, " rid=r-9\n") {
		t.Errorf("log line lacks the id the page shows: %q", line)
	}
	bare := httptest.NewRecorder() // outside the middleware there is no id; the page keeps its old words
	_ = captured(t, func() { serverError(bare, errors.New("boom")) })
	if bare.Body.String() != "internal error\n" {
		t.Errorf("without an id the page changed: %q", bare.Body.String())
	}
}
