package builder

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"menata.app/internal/installer"
)

var generatedListDataset = regexp.MustCompile(`id: (ds_\w+_list)\b`)

func listDatasetOf(t *testing.T, manifest string) string {
	t.Helper()
	for _, text := range tree(t, manifest) {
		if m := generatedListDataset.FindStringSubmatch(text); m != nil {
			return m[1]
		}
	}
	t.Fatal("the fixture wrote no list Dataset")
	return ""
}

// A free condition written into a list the assistant wrote (installer.EditList, the text-edit pattern) is a person's own addition, so the list is no longer read back
// as one the model rewrites: the model pattern refuses it rather than rewrite it and drop the condition. Clearing the condition makes it the assistant's list again.
// This is the coexistence rule between the two write patterns, measured (audits/2026-12-05-t1b-desain-operasi-sunting-daftar.md §9).
func TestAFreeConditionTakesAListOutOfTheModelPatternAndClearingItBringsItBack(t *testing.T) {
	manifest, nav := installedWithList(t)
	ds := listDatasetOf(t, manifest)
	if current(t, manifest).Navigation[0].List == nil {
		t.Fatal("the fixture list is not read back as a list to begin with")
	}

	changed, err := installer.EditList(manifest, installer.ListEdit{Dataset: ds, Where: &installer.WhereEdit{
		All: []installer.Condition{{Field: "fld_status", Op: "not_equals", Value: "sent"}},
	}})
	if err != nil || !changed {
		t.Fatalf("EditList: changed=%v err=%v", changed, err)
	}
	if got := current(t, manifest).Navigation[0]; got.List != nil {
		t.Errorf("a list with a free condition is still read as the assistant's list: %+v", got.List)
	}
	err = func() error {
		_, err := Review(manifest, appID, []Op{{Kind: OpSetListSort, Item: nav, Field: "fld_judul", Value: "asc"}})
		return err
	}()
	if err == nil || !strings.Contains(err.Error(), "not a list this editor can change") {
		t.Errorf("the model pattern on an edited list: err=%v, want the refusal that names why", err)
	}
	var rej *installer.RejectedError
	if !errors.As(err, &rej) {
		t.Errorf("the refusal is not a RejectedError the person is shown: %T", err)
	}

	if _, err := installer.EditList(manifest, installer.ListEdit{Dataset: ds, Where: &installer.WhereEdit{}}); err != nil {
		t.Fatal(err)
	}
	if current(t, manifest).Navigation[0].List == nil {
		t.Error("after clearing the free condition the list is still not the assistant's")
	}
}

// The conditions the assistant's own list carries for its chips and its search box (written as blocks over several lines) survive a free condition written beside
// them, byte for byte, in the same place under all: and any:.
func TestTheChipsAndSearchConditionsSurviveAFreeCondition(t *testing.T) {
	manifest, _ := installedWithList(t)
	ds := listDatasetOf(t, manifest)
	const chip = "            - field: fld_status\n              op: equals\n              value: $parameters.filter\n              optional: true\n"
	const search = "            - field: fld_judul\n              op: contains\n              value: $parameters.q\n              optional: true\n"
	if _, err := installer.EditList(manifest, installer.ListEdit{Dataset: ds, Where: &installer.WhereEdit{
		All: []installer.Condition{{Field: "fld_status", Op: "not_equals", Value: "sent"}},
	}}); err != nil {
		t.Fatal(err)
	}
	var text string
	for p, s := range tree(t, manifest) {
		if strings.HasSuffix(p, "catat.yaml") {
			text = s
		}
	}
	for name, want := range map[string]string{"chip": chip, "search": search} {
		if !strings.Contains(text, strings.ReplaceAll(want, "            ", "        ")) {
			t.Errorf("the %s condition did not survive as written:\n%s", name, text)
		}
	}
}

// Many publishes of one staged text edit apply it once: the first moves the files the edit was staged against and the rest are stale. The lock makes that hold when they
// race, which is why there are eight of them and they start together.
func TestManyPublishesOfOneTextEditApplyItExactlyOnce(t *testing.T) {
	manifest, nav := installedWithList(t)
	op := limitEdit(t, manifest, nav, 11)
	version := mustVersion(t, manifest)
	const writers = 8
	start := make(chan struct{})
	results := make(chan error, writers)
	for i := 0; i < writers; i++ {
		go func() {
			<-start
			results <- Commit(manifest, appID, []Op{op}, version, nil)
		}()
	}
	close(start)
	var stale, ok int
	for i := 0; i < writers; i++ {
		if err := <-results; errors.Is(err, ErrStale) {
			stale++
		} else if err == nil {
			ok++
		} else {
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if ok != 1 || stale != writers-1 {
		t.Errorf("%d publishes of one edit: %d applied, %d stale, want 1 and %d", writers, ok, stale, writers-1)
	}
}

// A publish that holds a text edit waits for the Workspace's lock: while another writer holds it, nothing is applied, and the edit goes through once it is released. This
// is the lock itself, checked directly (a race between goroutines does not show a missing lock on a one-CPU host).
func TestAPublishOfATextEditWaitsForTheWorkspaceLock(t *testing.T) {
	manifest, nav := installedWithList(t)
	op := limitEdit(t, manifest, nav, 12)
	version := mustVersion(t, manifest)
	held, _ := lock.LoadOrStore(manifest, &sync.Mutex{})
	mu := held.(*sync.Mutex)
	mu.Lock()
	done := make(chan error, 1)
	go func() { done <- Commit(manifest, appID, []Op{op}, version, nil) }()
	select {
	case err := <-done:
		mu.Unlock()
		t.Fatalf("Commit went ahead while the Workspace lock was held (err=%v)", err)
	case <-time.After(300 * time.Millisecond):
	}
	mu.Unlock()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("after the lock was released: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Commit never finished after the lock was released")
	}
}

func snapshotOfInstallation(t *testing.T, manifest string) map[string]string {
	t.Helper()
	return tree(t, manifest)
}

func limitEdit(t *testing.T, manifest, nav string, n int) Op {
	t.Helper()
	op, err := NewEditListText(manifest, nav, installer.ListEdit{Dataset: listDatasetOf(t, manifest), Limit: &n}, "list: reads rows")
	if err != nil {
		t.Fatal(err)
	}
	return op
}

// A draft that holds a text edit is reviewed in words and writes nothing: the plan carries the edit's own summary beside the model's lines, and no live file moves.
func TestAReviewedTextEditIsInThePlanAndWritesNothing(t *testing.T) {
	manifest, nav := installedWithList(t)
	before := snapshotOfInstallation(t, manifest)
	plan, err := Review(manifest, appID, []Op{
		{Kind: OpRenameField, Machine: "mch_catat", Field: "fld_judul", Value: "Judul laporan"},
		limitEdit(t, manifest, nav, 7),
	})
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, it := range plan.Plan.Items {
		said = append(said, it.What)
	}
	if !strings.Contains(strings.Join(said, "|"), "list: reads rows") || len(plan.Plan.Items) < 2 {
		t.Errorf("the plan does not carry the text edit beside the model's lines: %q", said)
	}
	if !reflect.DeepEqual(snapshotOfInstallation(t, manifest), before) {
		t.Error("reviewing wrote a live file")
	}
	if !HasTextEdits([]Op{limitEdit(t, manifest, nav, 7)}) || HasTextEdits([]Op{{Kind: OpRenameField}}) {
		t.Error("HasTextEdits does not tell a text edit from a model operation")
	}
}

// Publish writes the model change and then the text edit, and when the second cannot be written the first is taken back too: no file is left as the model change made it.
func TestATextEditThatFailsAfterTheModelWriteLeavesEveryFileAsItWas(t *testing.T) {
	manifest, nav := installedWithList(t)
	before := snapshotOfInstallation(t, manifest)
	model := []Op{{Kind: OpRenameField, Machine: "mch_catat", Field: "fld_judul", Value: "Judul laporan"}}
	plan, err := Review(manifest, appID, model)
	if err != nil {
		t.Fatal(err)
	}
	good := limitEdit(t, manifest, nav, 7)
	bad := limitEdit(t, manifest, nav, 9)
	bad.ListEdit.Edit.Dataset = "ds_that_is_nowhere"
	bad.ListEdit.Item = "another_item"
	err = commitWithTextEdits(manifest, plan, append(append([]Op{}, model...), good, bad), nil)
	if err == nil {
		t.Fatal("a text edit of a Dataset that is nowhere was written")
	}
	if !reflect.DeepEqual(snapshotOfInstallation(t, manifest), before) {
		t.Errorf("a failed publish left files as the first writes made them:\nbefore %v\nafter  %v", before, snapshotOfInstallation(t, manifest))
	}
	// And the same two operations, both good, are written together.
	if err := Commit(manifest, appID, append(append([]Op{}, model...), good), mustVersion(t, manifest), nil); err != nil {
		t.Fatalf("both operations: %v", err)
	}
	after := snapshotOfInstallation(t, manifest)
	joined := ""
	for _, text := range after {
		joined += text
	}
	if !strings.Contains(joined, "Judul laporan") || !strings.Contains(joined, "limit: 7") {
		t.Errorf("a publish of a model change and a text edit did not write both:\n%s", joined)
	}
}

// What puts the files back puts back exactly what was there: changed files as they were, files made since removed, files removed since returned.
func TestRestoringAnInstallationPutsBackWhatWasThere(t *testing.T) {
	manifest, _ := installedWithList(t)
	before := snapshotOfInstallation(t, manifest)
	restore, err := captureInstallation(manifest)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(manifest)
	var someFile string
	for rel := range before {
		if strings.HasPrefix(rel, "sample/") {
			someFile = filepath.Join(root, rel)
			break
		}
	}
	if someFile == "" {
		t.Fatal("the fixture has no file of its own")
	}
	if err := os.WriteFile(someFile, []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "sample", "made-since.yaml"), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifest, []byte("workspace: sample\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := restore(); err != nil {
		t.Fatal(err)
	}
	if got := snapshotOfInstallation(t, manifest); !reflect.DeepEqual(got, before) {
		t.Errorf("restored installation differs:\nbefore %v\nafter  %v", before, got)
	}
}

// An edit goes stale when the files it would edit changed under it -- a hand edit of the Dataset's file is not a change of the model, and still counts -- and only then: a
// file the edit does not reach changing does not make it stale. A stale edit is refused whole, and nothing is written.
func TestATextEditIsStaleWhenItsOwnFilesChangedAndNotOtherwise(t *testing.T) {
	manifest, nav := installedWithList(t)
	op := limitEdit(t, manifest, nav, 7)
	ds := listDatasetOf(t, manifest)
	var datasetFile, otherFile string
	for rel, text := range tree(t, manifest) {
		switch {
		case strings.Contains(text, "id: "+ds):
			datasetFile = filepath.Join(filepath.Dir(manifest), rel)
		case strings.HasPrefix(rel, "sample/") && !strings.Contains(text, "id: "+ds):
			otherFile = filepath.Join(filepath.Dir(manifest), rel)
		}
	}
	if datasetFile == "" || otherFile == "" {
		t.Fatalf("the fixture has no separate files: %q %q", datasetFile, otherFile)
	}
	appendTo := func(path string) {
		b, _ := os.ReadFile(path)
		if err := os.WriteFile(path, append(b, []byte("\n# touched\n")...), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	appendTo(otherFile)
	if err := StaleTextEdits(manifest, []Op{op}); err != nil {
		t.Errorf("a file the edit does not reach changed and made it stale: %v", err)
	}
	appendTo(datasetFile)
	if err := StaleTextEdits(manifest, []Op{op}); !errors.Is(err, ErrStale) {
		t.Fatalf("a hand edit of the Dataset's file did not make the edit stale: %v", err)
	}
	before := snapshotOfInstallation(t, manifest)
	if err := Commit(manifest, appID, []Op{op}, mustVersion(t, manifest), nil); !errors.Is(err, ErrStale) {
		t.Errorf("Commit of a stale edit: %v, want ErrStale", err)
	}
	if !reflect.DeepEqual(snapshotOfInstallation(t, manifest), before) {
		t.Error("a stale edit wrote a file")
	}
}

// One draft changes a list once, and in one way: a second edit of the same list would be read against positions the first has moved, and a model operation on the same
// list would rewrite what the text edit means.
func TestADraftChangesOneListOnceAndInOneWay(t *testing.T) {
	manifest, nav := installedWithList(t)
	twice := []Op{limitEdit(t, manifest, nav, 7), limitEdit(t, manifest, nav, 8)}
	if _, err := Review(manifest, appID, twice); err == nil || !strings.Contains(err.Error(), "already changes the list") {
		t.Errorf("two edits of one list: %v", err)
	}
	both := []Op{{Kind: OpSetListSort, Item: nav, Field: "fld_judul", Value: "asc"}, limitEdit(t, manifest, nav, 7)}
	var rej *installer.RejectedError
	if _, err := Review(manifest, appID, both); !errors.As(err, &rej) || !strings.Contains(err.Error(), "two ways") {
		t.Errorf("a model operation and a text edit on one list: %v", err)
	}
}

// Reviewing carries the text edit out on a staged copy, so an edit the loader would refuse is refused at the review, in the draft, and not at Publish.
func TestReviewRefusesATextEditTheLoaderWouldRefuse(t *testing.T) {
	manifest, nav := installedWithList(t)
	op, err := NewEditListText(manifest, nav, installer.ListEdit{Dataset: listDatasetOf(t, manifest), Where: &installer.WhereEdit{
		All: []installer.Condition{{Field: "fld_nowhere", Op: "equals", Value: "x"}}}}, "list: nowhere")
	if err != nil {
		t.Fatal(err)
	}
	before := snapshotOfInstallation(t, manifest)
	var rej *installer.RejectedError
	if _, err := Review(manifest, appID, []Op{op}); !errors.As(err, &rej) || !strings.Contains(err.Error(), "fld_nowhere") {
		t.Errorf("review of an edit the loader refuses: %v", err)
	}
	if !reflect.DeepEqual(snapshotOfInstallation(t, manifest), before) {
		t.Error("the review wrote a live file")
	}
}
