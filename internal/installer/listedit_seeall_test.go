package installer

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"menata.app/internal/metadata"
)

const seeAllLines = "        - static: link\n          list_of: ds_open_notes\n          text: See all notes\n"

// The "see all" link of a list is a `static: link` with `list_of:` the Dataset, a sibling right after the list's Table. Adding it inserts those three lines and nothing else
// moves; the same words again change nothing; other words change one line; taking it away gives back the bytes the file had; and an edit that says neither or both is refused.
func TestEditListAddsAndRemovesTheSeeAllLink(t *testing.T) {
	manifest, appFile := tableFixture(t)
	before, _ := os.ReadFile(appFile)

	changed, err := EditList(manifest, ListEdit{Dataset: "ds_open_notes", SeeAll: &SeeAllEdit{Text: "See all notes"}})
	if err != nil || !changed {
		t.Fatalf("adding the link: changed=%v err=%v", changed, err)
	}
	after, _ := os.ReadFile(appFile)
	if string(after) != string(before)+seeAllLines {
		t.Errorf("the link is not the three lines after the Table:\n%s", after)
	}
	if got := headersAfterLoad(t, manifest); len(got) != 3 {
		t.Errorf("the Workspace does not load as it did: %v", got)
	}

	if changed, err := EditList(manifest, ListEdit{Dataset: "ds_open_notes", SeeAll: &SeeAllEdit{Text: "See all notes"}}); err != nil || changed {
		t.Errorf("the same words again: changed=%v err=%v, want no change", changed, err)
	}

	if changed, err := EditList(manifest, ListEdit{Dataset: "ds_open_notes", SeeAll: &SeeAllEdit{Text: "Every note"}}); err != nil || !changed {
		t.Fatalf("other words: changed=%v err=%v", changed, err)
	}
	words, _ := os.ReadFile(appFile)
	if string(words) != string(before)+strings.Replace(seeAllLines, "See all notes", "Every note", 1) {
		t.Errorf("other words changed more than the one line:\n%s", words)
	}

	if changed, err := EditList(manifest, ListEdit{Dataset: "ds_open_notes", SeeAll: &SeeAllEdit{Remove: true}}); err != nil || !changed {
		t.Fatalf("taking it away: changed=%v err=%v", changed, err)
	}
	if gone, _ := os.ReadFile(appFile); string(gone) != string(before) {
		t.Errorf("taking the link away did not give back the file:\n%s", gone)
	}
	if changed, err := EditList(manifest, ListEdit{Dataset: "ds_open_notes", SeeAll: &SeeAllEdit{Remove: true}}); err != nil || changed {
		t.Errorf("taking away what is not there: changed=%v err=%v, want no change", changed, err)
	}

	for name, e := range map[string]*SeeAllEdit{"neither words nor removal": {}, "both words and removal": {Text: "x", Remove: true}} {
		var rej *RejectedError
		if _, err := EditList(manifest, ListEdit{Dataset: "ds_open_notes", SeeAll: e}); !errors.As(err, &rej) {
			t.Errorf("%s: %v, want a refusal in words", name, err)
		}
	}
	if final, _ := os.ReadFile(appFile); string(final) != string(before) {
		t.Error("a refused edit changed the file")
	}
}

// Every Table of every sample Workspace takes the link: exactly three lines are added after it and none other moves, every comment is still there, the Workspace still loads,
// and taking the link away gives back the very bytes the file had. A refusal is a failure: all of them take it today, so a shape that does not is a regression to see.
func TestASeeAllLinkAddsOnlyItsThreeLinesToEverySampleTable(t *testing.T) {
	root := t.TempDir()
	samples := filepath.Join("..", "..", "metadata", "samples")
	shared, _ := filepath.Glob(filepath.Join("..", "..", "metadata", "*.yaml"))
	for _, p := range shared {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, filepath.Base(p)), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	dst := filepath.Join(root, "workspaces")
	err := filepath.WalkDir(samples, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(samples, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		if !strings.HasSuffix(p, ".yaml") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	manifests, _ := filepath.Glob(filepath.Join(dst, "sample-*.yaml"))
	if len(manifests) == 0 {
		t.Fatal("no sample Workspace found")
	}
	added := 0
	for _, manifest := range manifests {
		var doc struct {
			Applications []string `yaml:"applications"`
		}
		raw, _ := os.ReadFile(manifest)
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		own := strings.TrimSuffix(filepath.Base(manifest), ".yaml") + "/"
		for _, rel := range doc.Applications {
			if !strings.HasPrefix(rel, own) {
				continue
			}
			file := filepath.Join(filepath.Dir(manifest), rel)
			orig, _ := os.ReadFile(file)
			var n yaml.Node
			if err := yaml.Unmarshal(orig, &n); err != nil || len(n.Content) == 0 {
				continue
			}
			for _, ds := range tableDatasetsOf(n.Content[0]) {
				changed, err := EditList(manifest, ListEdit{Dataset: ds, SeeAll: &SeeAllEdit{Text: "See all"}})
				if err != nil || !changed {
					t.Errorf("%s %s: adding the link: changed=%v err=%v", rel, ds, changed, err)
					_ = os.WriteFile(file, orig, 0o644)
					continue
				}
				after, _ := os.ReadFile(file)
				added++
				ol, al := strings.Split(string(orig), "\n"), strings.Split(string(after), "\n")
				if len(al) != len(ol)+3 {
					t.Errorf("%s %s: %d lines became %d, want exactly three more", rel, ds, len(ol), len(al))
				}
				if !subsequence(ol, al) {
					t.Errorf("%s %s: a line other than the three moved or changed", rel, ds)
				}
				if commentCount(string(orig)) != commentCount(string(after)) {
					t.Errorf("%s %s: comments %d -> %d", rel, ds, commentCount(string(orig)), commentCount(string(after)))
				}
				if _, err := metadata.LoadApplication(manifest); err != nil {
					t.Errorf("%s %s: the Workspace does not load: %v", rel, ds, err)
				}
				if changed, err := EditList(manifest, ListEdit{Dataset: ds, SeeAll: &SeeAllEdit{Remove: true}}); err != nil || !changed {
					t.Errorf("%s %s: taking the link away: changed=%v err=%v", rel, ds, changed, err)
				}
				if back, _ := os.ReadFile(file); string(back) != string(orig) {
					t.Errorf("%s %s: taking the link away did not give back the file", rel, ds)
				}
				_ = os.WriteFile(file, orig, 0o644)
			}
		}
	}
	if added < 8 {
		t.Errorf("only %d sample Tables took the link; the gate is not looking at what it should", added)
	}
}

// tableDatasetsOf are the Datasets the Tables of records under n are bound to, once each.
func tableDatasetsOf(n *yaml.Node) []string {
	seen := map[string]bool{}
	var out []string
	var walk func(*yaml.Node)
	walk = func(x *yaml.Node) {
		if x.Kind == yaml.MappingNode {
			if _, c := yamlGet(x, "component"); c != nil && c.Value == "Table" {
				if _, b := yamlGet(x, "binding"); b != nil {
					// Only a list of records has a whole list to see: a Table built from a dimension or a measure is a summary, not a list.
					_, rows := yamlGet(b, "rows")
					summary := rows != nil && rows.Value != "records"
					if _, d := yamlGet(b, "dataset"); d != nil && !seen[d.Value] && !summary {
						seen[d.Value] = true
						out = append(out, d.Value)
					}
				}
			}
		}
		for _, c := range x.Content {
			walk(c)
		}
	}
	walk(n)
	return out
}

// subsequence says whether every line of short appears in long in the same order: the lines that were there are still there, unmoved among themselves.
func subsequence(short, long []string) bool {
	i := 0
	for _, l := range long {
		if i < len(short) && short[i] == l {
			i++
		}
	}
	return i == len(short)
}

// The link goes right after the Table, before the comment that belongs to the next item of the page, and words that YAML would misread are quoted and read back as written.
func TestTheSeeAllLinkSitsBeforeTheNextItemsCommentAndItsWordsSurviveYAML(t *testing.T) {
	manifest, appFile := tableFixture(t)
	withNext := tableApp + "        # A comment that belongs to the next item.\n        - static: caption\n          text: After\n"
	if err := os.WriteFile(appFile, []byte(withNext), 0o644); err != nil {
		t.Fatal(err)
	}
	words := "Notes: all of them # really"
	if changed, err := EditList(manifest, ListEdit{Dataset: "ds_open_notes", SeeAll: &SeeAllEdit{Text: words}}); err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	after, _ := os.ReadFile(appFile)
	link, comment, binding := strings.Index(string(after), "list_of: ds_open_notes"), strings.Index(string(after), "# A comment that belongs"), strings.Index(string(after), "binding: { dataset: ds_open_notes")
	if !(binding < link && link < comment) {
		t.Errorf("the link is not between the Table and the next item's comment (binding %d, link %d, comment %d):\n%s", binding, link, comment, after)
	}
	var root yaml.Node
	if err := yaml.Unmarshal(after, &root); err != nil {
		t.Fatal(err)
	}
	links := linkNodes(&root, "ds_open_notes")
	if len(links) != 1 {
		t.Fatalf("%d links", len(links))
	}
	if _, v := yamlGet(links[0], "text"); v == nil || v.Value != words {
		t.Errorf("the words read back as %v, want %q", v, words)
	}
	if got := headersAfterLoad(t, manifest); len(got) != 3 {
		t.Errorf("the Workspace does not load as it did: %v", got)
	}
	if changed, err := EditList(manifest, ListEdit{Dataset: "ds_open_notes", SeeAll: &SeeAllEdit{Remove: true}}); err != nil || !changed {
		t.Fatalf("removal: changed=%v err=%v", changed, err)
	}
	if back, _ := os.ReadFile(appFile); string(back) != withNext {
		t.Errorf("removal did not give back the file:\n%s", back)
	}
}

// A link to the whole list that is not right after it is the person's own arrangement of the page: it is refused in words and nothing is written, whichever way the edit goes.
func TestASeeAllLinkElsewhereOnThePageIsLeftAlone(t *testing.T) {
	manifest, appFile := tableFixture(t)
	elsewhere := strings.Replace(tableApp, "        - component: Table", "        - static: link\n          list_of: ds_open_notes\n          text: Up here\n        - component: Table", 1)
	if err := os.WriteFile(appFile, []byte(elsewhere), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, e := range map[string]SeeAllEdit{"add": {Text: "See all"}, "remove": {Remove: true}} {
		var rej *RejectedError
		if _, err := EditList(manifest, ListEdit{Dataset: "ds_open_notes", SeeAll: &e}); !errors.As(err, &rej) || !strings.Contains(err.Error(), "right after the list") {
			t.Errorf("%s: %v, want a refusal that says where the link is", name, err)
		}
	}
	if now, _ := os.ReadFile(appFile); string(now) != elsewhere {
		t.Error("a refused edit changed the file")
	}
}

// A comment at the end of the Table, indented as the Table's own keys, belongs to the Table: the link goes after it, not between the Table's last key and its comment.
func TestTheSeeAllLinkGoesAfterACommentAtTheEndOfTheTable(t *testing.T) {
	manifest, appFile := tableFixture(t)
	withTail := tableApp + "          # the last word about this Table\n"
	if err := os.WriteFile(appFile, []byte(withTail), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := EditList(manifest, ListEdit{Dataset: "ds_open_notes", SeeAll: &SeeAllEdit{Text: "See all"}}); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(appFile)
	if comment, link := strings.Index(string(after), "the last word"), strings.Index(string(after), "list_of: ds_open_notes"); !(comment < link) {
		t.Errorf("the link is before the Table's own comment:\n%s", after)
	}
}

// Words that say the same are not a change, however the file happens to quote them: asking for what the link already says does not rewrite its line.
func TestTheSeeAllLinkAskedForWhatItAlreadySaysIsNotRewritten(t *testing.T) {
	manifest, appFile := tableFixture(t)
	quoted := tableApp + "        - static: link\n          list_of: ds_open_notes\n          text: \"See all notes\"\n"
	if err := os.WriteFile(appFile, []byte(quoted), 0o644); err != nil {
		t.Fatal(err)
	}
	if changed, err := EditList(manifest, ListEdit{Dataset: "ds_open_notes", SeeAll: &SeeAllEdit{Text: "See all notes"}}); err != nil || changed {
		t.Errorf("the same words, quoted in the file: changed=%v err=%v, want no change", changed, err)
	}
	if now, _ := os.ReadFile(appFile); string(now) != quoted {
		t.Error("the file was rewritten for words that did not change")
	}
}

// The state a draft keeps for a link edit is that of the Application file the link goes into: a hand edit of it makes the edit stale, and the Dataset's own file does not.
func TestASeeAllEditIsStaleWhenTheApplicationFileChanged(t *testing.T) {
	manifest, appFile := tableFixture(t)
	edit := ListEdit{Dataset: "ds_open_notes", SeeAll: &SeeAllEdit{Text: "See all"}}
	before, err := ListEditVersion(manifest, edit)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(appFile)
	if err := os.WriteFile(appFile, append(b, []byte("# touched\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	if after, _ := ListEditVersion(manifest, edit); after == before {
		t.Error("a hand edit of the Application file did not change the version of an edit that writes into it")
	}
}
