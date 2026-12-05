package builder

import (
	"errors"
	"regexp"
	"strings"
	"testing"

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
