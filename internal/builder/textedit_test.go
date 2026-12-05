package builder

import (
	"errors"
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

// A list edit goes through the same fence as Commit: it applies when the installation is the one it was reviewed against, and is refused with ErrStale, writing
// nothing, when anyone has written since.
func TestCommitListEditAppliesOnTheReviewedVersionAndRefusesAStaleOne(t *testing.T) {
	manifest, _ := installedWithList(t)
	ds := listDatasetOf(t, manifest)
	edit := installer.ListEdit{Dataset: ds, Where: &installer.WhereEdit{
		All: []installer.Condition{{Field: "fld_status", Op: "not_equals", Value: "sent"}},
	}}
	plan, err := ReviewListEdit(manifest, edit)
	if err != nil || len(plan) != 1 {
		t.Fatalf("review: plan=%+v err=%v", plan, err)
	}
	reviewed := mustVersion(t, manifest)

	// Someone else writes after the review.
	other := 5
	if _, err := installer.EditList(manifest, installer.ListEdit{Dataset: ds, Limit: &other}); err != nil {
		t.Fatal(err)
	}
	filesAfterOther := tree(t, manifest)
	changed, err := CommitListEdit(manifest, edit, reviewed)
	if !errors.Is(err, ErrStale) || changed {
		t.Fatalf("stale commit: changed=%v err=%v, want ErrStale", changed, err)
	}
	if !reflect.DeepEqual(tree(t, manifest), filesAfterOther) {
		t.Error("a stale commit wrote something")
	}

	changed, err = CommitListEdit(manifest, edit, mustVersion(t, manifest))
	if err != nil || !changed {
		t.Fatalf("commit on the live version: changed=%v err=%v", changed, err)
	}
}

// Edits made against one version cannot more than one apply: the first moves the version and the rest are stale. The lock makes that hold when they race, which
// is why there are eight of them and they start together.
func TestManyListEditsOnOneVersionApplyExactlyOnce(t *testing.T) {
	manifest, _ := installedWithList(t)
	ds := listDatasetOf(t, manifest)
	version := mustVersion(t, manifest)
	const writers = 8
	start := make(chan struct{})
	results := make(chan error, writers)
	for n := 1; n <= writers; n++ {
		n := n + 10
		go func() {
			<-start
			_, err := CommitListEdit(manifest, installer.ListEdit{Dataset: ds, Limit: &n}, version)
			results <- err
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
		t.Errorf("%d edits on one version: %d applied, %d stale, want 1 and %d", writers, ok, stale, writers-1)
	}
}

// CommitListEdit waits for the Workspace's lock: while another writer holds it, nothing is applied, and the edit goes through once it is released. This is the lock
// itself, checked directly (a race between goroutines does not show a missing lock on a one-CPU host).
func TestCommitListEditWaitsForTheWorkspaceLock(t *testing.T) {
	manifest, _ := installedWithList(t)
	ds := listDatasetOf(t, manifest)
	version := mustVersion(t, manifest)
	held, _ := lock.LoadOrStore(manifest, &sync.Mutex{})
	mu := held.(*sync.Mutex)
	mu.Lock()
	done := make(chan error, 1)
	n := 12
	go func() {
		_, err := CommitListEdit(manifest, installer.ListEdit{Dataset: ds, Limit: &n}, version)
		done <- err
	}()
	select {
	case err := <-done:
		mu.Unlock()
		t.Fatalf("CommitListEdit went ahead while the Workspace lock was held (err=%v)", err)
	case <-time.After(300 * time.Millisecond):
	}
	mu.Unlock()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("after the lock was released: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("CommitListEdit never finished after the lock was released")
	}
}
