package installer

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"menata.app/internal/metadata"
)

// Condition is one comparison of a record's Field, in the Predicate's own words (expression.Predicate: equals, not_equals,
// is_empty, lt, lte, gt, gte, contains).
type Condition struct {
	Field string
	Op    string
	Value string
}

// WhereEdit replaces the conditions a list's Dataset keeps a record by: every Condition in All must hold, and at least one in
// Any when Any is not empty. A condition the Dataset already holds that carries `optional:` or `if_param:` belongs to a screen
// and is never touched by this edit.
type WhereEdit struct {
	All []Condition
	Any []Condition
}

// ListEdit is one change to one list, in business terms. The inspector, the assistant and the code editor's check all build one
// of these and call EditList, so there is a single definition of what a change is and of what it may touch.
type ListEdit struct {
	// Dataset is the id of the list's Dataset, looked up inside the Workspace the manifest names (ids repeat across Workspaces).
	Dataset string
	Where   *WhereEdit
	// Limit is the most records the list reads (nil leaves it alone); it must be positive.
	Limit *int
	// Sort replaces the order of the list (nil leaves it alone); at least one key.
	Sort []SortKey
	// Columns says which of the Table's columns stay and in what order: the positions (0-based, as the list shows them now) in their new order, so
	// {2, 0} keeps the third column first and the first second and drops every other (nil leaves the columns alone). A column keeps everything it was
	// written with -- its header, alignment, total, cell template -- because its text moves as it is.
	Columns []int
	// SeeAll puts a "see all" link after the list's Table, or takes it away: a `static: link` with `list_of:` the Dataset, the page's own way to open the Machine's
	// whole list (nil leaves it alone).
	SeeAll *SeeAllEdit
	// RowActions adds or takes away the buttons the list's Table draws on each row (nil leaves them alone): a button runs an edge of the Machine, or deletes.
	RowActions []RowActionEdit
	// Place shows the list on another screen, as a small Table of its newest records with a link to the whole list, or takes that away. It is a change of its own.
	Place *PlaceEdit
	// Metric shows a figure of the list on another screen (how many records, or the sum of a Field), or takes it away. It is a change of its own.
	Metric *MetricEdit
	// Controls is what the list's screen offers to narrow it by, filter chips and a search box (nil leaves them alone). It is a change of its own.
	Controls *ControlsEdit
}

// SeeAllEdit says what the list's "see all" link is: its words, or Remove to take it away. Exactly one of the two.
type SeeAllEdit struct {
	Text   string
	Remove bool
}

// SortKey is one key of a list's order. Direction is "asc" or "desc"; empty leaves the loader's default.
type SortKey struct {
	Field     string
	Direction string
}

// EditList applies e to the Workspace's own files as text edits (never a re-encoding of the document), verifies the Workspace
// still loads, and puts the file back when it does not. It reports whether anything changed; asking for the state the list is
// already in writes nothing. Only the Workspace's own copies are edited: a Dataset in a file shared by every Workspace is refused.
func EditList(workspaceManifestPath string, e ListEdit) (changed bool, err error) {
	if err := validateListEdit(e); err != nil {
		return false, err
	}
	files, checks, err := listEditFiles(workspaceManifestPath, e)
	if err != nil {
		return false, err
	}
	if len(files) == 0 {
		return false, nil
	}
	written := NewWriteSet()
	for path := range files {
		if err := written.Note(path); err != nil {
			return false, err
		}
	}
	for path, next := range files {
		if err := checks[path](path, next); err != nil {
			written.Rollback()
			return false, err
		}
	}
	if _, err := metadata.LoadApplication(workspaceManifestPath); err != nil {
		written.Rollback()
		return false, Rejected(fmt.Errorf("the change was written but the Workspace does not load, so it has been put back: %w", err))
	}
	return true, nil
}

// validateListEdit refuses an edit that asks for something no list can be, before any file is read.
func validateListEdit(e ListEdit) error {
	if e.Where == nil && e.Limit == nil && e.Sort == nil && e.Columns == nil && e.SeeAll == nil && e.RowActions == nil && e.Place == nil && e.Metric == nil && e.Controls == nil {
		return Rejected(errors.New("the edit names nothing to change"))
	}
	if e.Controls != nil {
		return validateControls(e)
	}
	if e.Metric != nil {
		return validateMetric(e)
	}
	if e.Place != nil {
		return validatePlace(e)
	}
	if e.Limit != nil && *e.Limit < 1 {
		return Rejected(errors.New("a list reads at least one record"))
	}
	if e.Sort != nil && len(e.Sort) == 0 {
		return Rejected(errors.New("an order needs at least one key"))
	}
	for _, k := range e.Sort {
		if k.Field == "" || (k.Direction != "" && k.Direction != "asc" && k.Direction != "desc") {
			return Rejected(errors.New("an order key needs a Field and asc or desc"))
		}
	}
	if e.Columns != nil {
		seen := map[int]bool{}
		for _, c := range e.Columns {
			if c < 0 || seen[c] {
				return Rejected(errors.New("the columns to keep must be distinct positions"))
			}
			seen[c] = true
		}
		if len(e.Columns) == 0 {
			return Rejected(errors.New("a list needs at least one column"))
		}
	}
	if e.RowActions != nil {
		if err := validateRowActions(e.RowActions); err != nil {
			return err
		}
	}
	if e.SeeAll != nil {
		words := strings.TrimSpace(e.SeeAll.Text)
		if (words != "") == e.SeeAll.Remove {
			return Rejected(errors.New("the link to the whole list needs its words, or to be taken away, and not both"))
		}
		if _, err := yamlScalar(words); words != "" && err != nil {
			return err
		}
		if len([]rune(words)) > 80 {
			return Rejected(errors.New("the words of the link to the whole list are at most 80 characters"))
		}
	}
	var wh WhereEdit
	if e.Where != nil {
		wh = *e.Where
	}
	for _, c := range append(append([]Condition{}, wh.All...), wh.Any...) {
		if c.Field == "" || c.Op == "" {
			return Rejected(errors.New("a condition needs a Field and an operator"))
		}
	}
	return nil
}

// listEditFiles is what e would write, file by file, and how each file is checked: nothing is written. An empty answer is an edit that changes nothing.
func listEditFiles(workspaceManifestPath string, e ListEdit) (map[string][]byte, map[string]func(string, []byte) error, error) {
	if e.Place != nil {
		return placeFiles(workspaceManifestPath, e)
	}
	if e.Metric != nil {
		return metricFiles(workspaceManifestPath, e)
	}
	if e.Controls != nil {
		return controlsFiles(workspaceManifestPath, e)
	}
	files := map[string][]byte{}
	checks := map[string]func(string, []byte) error{}
	if e.Where != nil || e.Limit != nil || e.Sort != nil {
		path, check, err := datasetFile(workspaceManifestPath, e.Dataset)
		if err != nil {
			return nil, nil, err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return nil, nil, err
		}
		steps := []func([]byte) ([]byte, error){}
		if e.Where != nil {
			steps = append(steps, func(b []byte) ([]byte, error) { return editWhere(b, e.Dataset, *e.Where) })
		}
		if e.Limit != nil {
			steps = append(steps, func(b []byte) ([]byte, error) { return editLimit(b, e.Dataset, *e.Limit) })
		}
		if e.Sort != nil {
			steps = append(steps, func(b []byte) ([]byte, error) { return editSort(b, e.Dataset, e.Sort) })
		}
		next := src
		for _, step := range steps {
			out, err := step(next)
			if err != nil {
				return nil, nil, Rejected(fmt.Errorf("%s: %w", filepath.Base(path), err))
			}
			if out != nil {
				next = out
			}
		}
		if string(next) != string(src) {
			files[path], checks[path] = next, check
		}
	}
	if e.Columns != nil || e.SeeAll != nil || e.RowActions != nil {
		path, err := drawnFile(workspaceManifestPath, e)
		if err != nil {
			return nil, nil, err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return nil, nil, err
		}
		next := src
		if e.Columns != nil {
			out, err := editColumns(next, e.Dataset, e.Columns)
			if err != nil {
				return nil, nil, Rejected(fmt.Errorf("%s: %w", filepath.Base(path), err))
			}
			if out != nil {
				next = out
			}
		}
		if e.SeeAll != nil {
			out, err := editSeeAll(next, e.Dataset, *e.SeeAll)
			if err != nil {
				return nil, nil, Rejected(fmt.Errorf("%s: %w", filepath.Base(path), err))
			}
			if out != nil {
				next = out
			}
		}
		if e.RowActions != nil {
			out, err := editRowActions(next, e.Dataset, e.RowActions)
			if err != nil {
				return nil, nil, Rejected(fmt.Errorf("%s: %w", filepath.Base(path), err))
			}
			if out != nil {
				next = out
			}
		}
		if string(next) != string(src) {
			files[path] = next
			checks[path] = func(p string, b []byte) error { return WriteFileStrict[FullApplicationCheckDoc](p, b) }
		}
	}
	return files, checks, nil
}

// drawnFile is the file that draws the list e changes: the Table's when the edit needs columns or buttons on a row, the list's (a Table or cards) when it is the link to the whole
// list alone.
func drawnFile(workspaceManifestPath string, e ListEdit) (string, error) {
	if e.Columns == nil && e.RowActions == nil {
		return listFile(workspaceManifestPath, e.Dataset)
	}
	return tableFile(workspaceManifestPath, e.Dataset)
}

// datasetFile finds the one file of this Workspace that declares the Dataset. The Workspace's own copies live under a directory
// named like its manifest; a file anywhere else is shared and is not this Workspace's to change.
func datasetFile(manifestPath, dataset string) (string, func(string, []byte) error, error) {
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return "", nil, err
	}
	var doc struct {
		Machines     []string `yaml:"machines"`
		Applications []string `yaml:"applications"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return "", nil, err
	}
	dir := filepath.Dir(manifestPath)
	own := strings.TrimSuffix(filepath.Base(manifestPath), ".yaml") + "/"
	type hit struct {
		path  string
		check func(string, []byte) error
	}
	var hits []hit
	shared := false
	scan := func(rels []string, check func(string, []byte) error) error {
		for _, rel := range rels {
			p := filepath.Join(dir, rel)
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			var root yaml.Node
			if yaml.Unmarshal(b, &root) != nil {
				continue
			}
			if findDataset(&root, dataset) == nil {
				continue
			}
			if !strings.HasPrefix(filepath.ToSlash(rel), own) {
				shared = true
				continue
			}
			hits = append(hits, hit{p, check})
		}
		return nil
	}
	if err := scan(doc.Machines, func(p string, b []byte) error { return WriteFileStrict[FullMachineCheckDoc](p, b) }); err != nil {
		return "", nil, err
	}
	if err := scan(doc.Applications, func(p string, b []byte) error { return WriteFileStrict[FullApplicationCheckDoc](p, b) }); err != nil {
		return "", nil, err
	}
	switch {
	case len(hits) == 1:
		return hits[0].path, hits[0].check, nil
	case len(hits) > 1:
		return "", nil, Rejected(fmt.Errorf("%s is declared by %d files of this Workspace", dataset, len(hits)))
	case shared:
		return "", nil, Rejected(fmt.Errorf("%s lives in a file every Workspace shares; it is not this Workspace's to change", dataset))
	}
	return "", nil, Rejected(fmt.Errorf("this Workspace has no list named %s", dataset))
}

// findDataset is the mapping of the item of a `datasets:` sequence whose id is id.
func findDataset(n *yaml.Node, id string) *yaml.Node {
	if n.Kind == yaml.DocumentNode && len(n.Content) > 0 {
		return findDataset(n.Content[0], id)
	}
	_, seq := yamlGet(n, "datasets")
	if seq == nil || seq.Kind != yaml.SequenceNode {
		return nil
	}
	for _, it := range seq.Content {
		if _, v := yamlGet(it, "id"); v != nil && v.Value == id {
			return it
		}
	}
	return nil
}

func yamlGet(m *yaml.Node, key string) (k, v *yaml.Node) {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil, nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i], m.Content[i+1]
		}
	}
	return nil, nil
}

// entry is one condition of the Dataset's where, kept as the text it was written in when a screen owns it.
type entry struct {
	text   string   // one-line flow text, ready to write
	block  []string // a block mapping's lines, the first without its "- " and the rest without the item's own indent
	screen bool     // carries optional: or if_param:
	// optional is set when it carries optional: and not if_param: (an aggregate may hold one, and an if_param is a view of a list that it may not).
	optional bool
	cond     Condition
}

var closingBrackets = regexp.MustCompile(`^\s*[\]\}]+\s*(#.*)?$`)

func yamlLastLine(n *yaml.Node, lines []string) int {
	last := n.Line
	var walk func(*yaml.Node)
	walk = func(c *yaml.Node) {
		if c.Line > last {
			last = c.Line
		}
		for _, k := range c.Content {
			walk(k)
		}
	}
	walk(n)
	for last < len(lines) && closingBrackets.MatchString(lines[last]) {
		last++
	}
	return last
}

func hasCommentLine(lines []string, a, b int) bool {
	for _, l := range lines[a-1 : b] {
		if strings.HasPrefix(strings.TrimSpace(l), "#") {
			return true
		}
	}
	return false
}

func scalarText(v string) string {
	b, _ := yaml.Marshal(v)
	return strings.TrimRight(string(b), "\n")
}

func condText(c Condition) string {
	s := "{ field: " + scalarText(c.Field) + ", op: " + scalarText(c.Op)
	if c.Value != "" {
		s += ", value: " + scalarText(c.Value)
	}
	return s + " }"
}

// readEntries reads the conditions of the where mapping wv (a single condition, or all:/any:) as entries.
func readEntries(wv *yaml.Node, lines []string, listKey string) ([]entry, error) {
	_, seq := yamlGet(wv, listKey)
	if seq == nil {
		return nil, nil
	}
	if seq.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("where.%s is not a list", listKey)
	}
	var out []entry
	for _, it := range seq.Content {
		e, err := readEntry(it, lines)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}

// readEntry reads one condition, keeping what a screen owns as it is written so that it can be written back as it was.
func readEntry(it *yaml.Node, lines []string) (entry, error) {
	var raw struct {
		Field string `yaml:"field"`
		Op    string `yaml:"op"`
		Value any    `yaml:"value"`
	}
	_ = it.Decode(&raw)
	_, opt := yamlGet(it, "optional")
	_, ifp := yamlGet(it, "if_param")
	e := entry{screen: opt != nil || ifp != nil, optional: opt != nil && ifp == nil}
	if raw.Value != nil {
		e.cond = Condition{raw.Field, raw.Op, fmt.Sprint(raw.Value)}
	} else {
		e.cond = Condition{Field: raw.Field, Op: raw.Op}
	}
	if !e.screen {
		return e, nil
	}
	if it.Kind != yaml.MappingNode {
		return e, errors.New("a condition a screen owns is not a mapping, so it cannot be kept by this edit; use the code view")
	}
	last := yamlLastLine(it, lines)
	switch {
	case it.Style&yaml.FlowStyle != 0 && last == it.Line:
		e.text = flowItemText(it, lines)
		if e.text == "" {
			return e, errors.New("a condition a screen owns could not be read back as written; use the code view")
		}
	case it.Style&yaml.FlowStyle == 0:
		if hasCommentLine(lines, it.Line, last) {
			return e, errors.New("a condition a screen owns holds comment lines this edit would move; use the code view")
		}
		indent := strings.Repeat(" ", it.Column-1)
		for n := it.Line; n <= last; n++ {
			l := lines[n-1]
			if n == it.Line {
				e.block = append(e.block, string([]rune(l)[it.Column-1:]))
			} else if strings.HasPrefix(l, indent) {
				e.block = append(e.block, strings.TrimPrefix(l, indent))
			} else {
				return e, errors.New("a condition a screen owns is laid out in a way this edit cannot keep; use the code view")
			}
		}
	default:
		return e, errors.New("a condition a screen owns spans several lines in flow style, so it cannot be kept by this edit; use the code view")
	}
	return e, nil
}

// flowItemText is the text of a one-line flow mapping item as it stands in the file (yaml.v3 columns count characters).
func flowItemText(it *yaml.Node, lines []string) string {
	rs := []rune(lines[it.Line-1])
	if it.Column < 1 || it.Column > len(rs) {
		return ""
	}
	rest := rs[it.Column-1:]
	depth := 0
	for i, r := range rest {
		switch r {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return string(rest[:i+1])
			}
		}
	}
	return ""
}

func sameFree(es []entry, want []Condition) bool {
	var have []Condition
	for _, e := range es {
		if !e.screen {
			have = append(have, e.cond)
		}
	}
	if len(have) != len(want) {
		return false
	}
	for i := range have {
		if have[i] != want[i] {
			return false
		}
	}
	return true
}

// editWhere returns src with the Dataset's free where conditions replaced by w, or nil when it already is so.
func editWhere(src []byte, dataset string, w WhereEdit) ([]byte, error) {
	return editWhereWith(src, dataset, func(all, any []entry) ([]entry, []entry, bool, error) {
		if sameFree(all, w.All) && sameFree(any, w.Any) {
			return nil, nil, false, nil
		}
		build := func(old []entry, free []Condition) []entry {
			var out []entry
			for _, e := range old {
				if e.screen {
					out = append(out, e)
				}
			}
			for _, c := range free {
				out = append(out, entry{text: condText(c)})
			}
			return out
		}
		return build(all, w.All), build(any, w.Any), true, nil
	})
}

// editWhereWith reads the Dataset's where conditions (all: and any:, each as the entries it holds), asks change for the entries it is to have instead, and writes them as text, the
// rest of the file as it was. change answers false when nothing is to change, and then nothing is written (nil, nil).
func editWhereWith(src []byte, dataset string, change func(all, any []entry) (newAll, newAny []entry, changed bool, err error)) ([]byte, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(src, &root); err != nil {
		return nil, err
	}
	ds := findDataset(&root, dataset)
	if ds == nil {
		return nil, fmt.Errorf("no list named %s", dataset)
	}
	if bytesHaveCR(src) {
		return nil, errors.New("the file uses CRLF line ends, which this edit does not handle yet; use the code view")
	}
	lines := strings.Split(string(src), "\n")
	wk, wv := yamlGet(ds, "where")

	var all, any []entry
	if wv != nil {
		if wv.Kind != yaml.MappingNode {
			return nil, errors.New("where has a form this edit does not handle")
		}
		_, a1 := yamlGet(wv, "all")
		_, a2 := yamlGet(wv, "any")
		if a1 == nil && a2 == nil {
			// Written back as all:, one bare condition could not be given back as it was, so a bare condition is left to the code view.
			return nil, errors.New("a where with one bare condition is not handled yet; use the code view")
		}
		var err error
		if all, err = readEntries(wv, lines, "all"); err != nil {
			return nil, err
		}
		if any, err = readEntries(wv, lines, "any"); err != nil {
			return nil, err
		}
	}
	newAll, newAny, changed, err := change(all, any)
	if err != nil {
		return nil, err
	}
	if !changed {
		return nil, nil
	}

	flow := ds.Style&yaml.FlowStyle != 0
	if flow {
		return editFlowWhere(lines, ds, wk, wv, newAll, newAny)
	}
	return editBlockWhere(lines, ds, wk, wv, newAll, newAny)
}

func bytesHaveCR(b []byte) bool { return strings.Contains(string(b), "\r") }

func whereLines(ind string, all, any []entry) []string {
	if len(all) == 0 && len(any) == 0 {
		return nil
	}
	out := []string{ind + "where:"}
	if len(all) > 0 {
		out = append(out, ind+"  all:")
		for _, c := range all {
			out = append(out, entryLines(ind+"    ", c)...)
		}
	}
	if len(any) > 0 {
		out = append(out, ind+"  any:")
		for _, c := range any {
			out = append(out, entryLines(ind+"    ", c)...)
		}
	}
	return out
}

func joinLines(lines []string) []byte { return []byte(strings.Join(lines, "\n")) }

func editBlockWhere(lines []string, ds, wk, wv *yaml.Node, all, any []entry) ([]byte, error) {
	if wv == nil {
		ind := strings.Repeat(" ", ds.Content[0].Column-1)
		add := whereLines(ind, all, any)
		anchor := ds.Content[0]
		if _, sel := yamlGet(ds, "select"); sel != nil {
			anchor = sel
		}
		at := yamlLastLine(anchor, lines)
		return joinLines(append(append(append([]string{}, lines[:at]...), add...), lines[at:]...)), nil
	}
	from, to := wk.Line, yamlLastLine(wv, lines)
	if hasCommentLine(lines, from, to) {
		return nil, errors.New("the where block holds comment lines this edit would remove; use the code view")
	}
	ind := strings.Repeat(" ", wk.Column-1)
	add := whereLines(ind, all, any)
	return joinLines(append(append(append([]string{}, lines[:from-1]...), add...), lines[to:]...)), nil
}

// entryLines writes one condition as a list item at indent: a block mapping keeps its own lines, anything else is one line.
func entryLines(indent string, e entry) []string {
	if len(e.block) == 0 {
		return []string{indent + "- " + e.text}
	}
	out := []string{indent + "- " + e.block[0]}
	for _, l := range e.block[1:] {
		out = append(out, indent+"  "+l)
	}
	return out
}

func flowWhereText(all, any []entry) (string, error) {
	texts := func(es []entry) ([]string, error) {
		var out []string
		for _, e := range es {
			if len(e.block) > 0 {
				return nil, errors.New("a list written on one line cannot hold a condition a screen wrote over several lines")
			}
			out = append(out, e.text)
		}
		return out, nil
	}
	a, err := texts(all)
	if err != nil {
		return "", err
	}
	b, err := texts(any)
	if err != nil {
		return "", err
	}
	var parts []string
	if len(a) > 0 {
		parts = append(parts, "all: ["+strings.Join(a, ", ")+"]")
	}
	if len(b) > 0 {
		parts = append(parts, "any: ["+strings.Join(b, ", ")+"]")
	}
	if len(parts) == 0 {
		return "", nil
	}
	return "where: { " + strings.Join(parts, ", ") + " }", nil
}

// editFlowWhere handles a Dataset written as one `{ id: ..., limit: n }` line.
func editFlowWhere(lines []string, ds, wk, wv *yaml.Node, all, any []entry) ([]byte, error) {
	if yamlLastLine(ds, lines) != ds.Line {
		return nil, errors.New("a list written as a flow map over several lines is not handled yet; use the code view")
	}
	line := lines[ds.Line-1]
	text, err := flowWhereText(all, any)
	if err != nil {
		return nil, err
	}
	if wv == nil {
		closing := strings.LastIndex(line, "}")
		if closing < 0 || text == "" {
			return nil, errors.New("cannot find where to write the condition")
		}
		head := strings.TrimRight(line[:closing], " ")
		lines[ds.Line-1] = head + ", " + text + " " + line[closing:]
		return joinLines(lines), nil
	}
	start := strings.Index(line, "where:")
	if start < 0 {
		return nil, errors.New("cannot find the where entry in its line")
	}
	end := start + len("where:")
	depth, i := 0, end
	for ; i < len(line); i++ {
		switch line[i] {
		case '{', '[':
			depth++
		case '}', ']':
			if depth == 0 {
				goto done
			}
			depth--
		case ',':
			if depth == 0 {
				goto done
			}
		}
	}
done:
	tail := line[i:]
	if text == "" {
		head := strings.TrimRight(line[:start], " ")
		head = strings.TrimSuffix(head, ",")
		tail = strings.TrimPrefix(tail, ",")
		lines[ds.Line-1] = strings.TrimRight(head, " ") + " " + strings.TrimLeft(tail, " ")
		return joinLines(lines), nil
	}
	lines[ds.Line-1] = line[:start] + text + tail
	return joinLines(lines), nil
}

// datasetIn parses src and returns its lines and the mapping of the Dataset, refusing the files this edit does not handle.
func datasetIn(src []byte, dataset string) ([]string, *yaml.Node, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(src, &root); err != nil {
		return nil, nil, err
	}
	ds := findDataset(&root, dataset)
	if ds == nil {
		return nil, nil, fmt.Errorf("no list named %s", dataset)
	}
	if bytesHaveCR(src) {
		return nil, nil, errors.New("the file uses CRLF line ends, which this edit does not handle yet; use the code view")
	}
	return strings.Split(string(src), "\n"), ds, nil
}

// editLimit rewrites the number after `limit:` where it stands, on a block line or inside a one-line flow map alike; nil when it is already n.
func editLimit(src []byte, dataset string, n int) ([]byte, error) {
	lines, ds, err := datasetIn(src, dataset)
	if err != nil {
		return nil, err
	}
	_, v := yamlGet(ds, "limit")
	if v == nil || v.Kind != yaml.ScalarNode || v.Style != 0 || v.Line != yamlLastLine(v, lines) {
		return nil, errors.New("limit is not a plain number on one line")
	}
	if v.Value == fmt.Sprint(n) {
		return nil, nil
	}
	rs := []rune(lines[v.Line-1])
	at := v.Column - 1
	if at < 0 || at+len([]rune(v.Value)) > len(rs) || string(rs[at:at+len([]rune(v.Value))]) != v.Value {
		return nil, errors.New("the number could not be found where the file says it is")
	}
	lines[v.Line-1] = string(rs[:at]) + fmt.Sprint(n) + string(rs[at+len([]rune(v.Value)):])
	return joinLines(lines), nil
}

func sortText(keys []SortKey) string {
	var parts []string
	for _, k := range keys {
		p := "{ field: " + scalarText(k.Field)
		if k.Direction != "" {
			p += ", direction: " + k.Direction
		}
		parts = append(parts, p+" }")
	}
	return "sort: [" + strings.Join(parts, ", ") + "]"
}

// editSort replaces the Dataset's `sort:` entry by one line; nil when the order is already keys.
func editSort(src []byte, dataset string, keys []SortKey) ([]byte, error) {
	lines, ds, err := datasetIn(src, dataset)
	if err != nil {
		return nil, err
	}
	sk, sv := yamlGet(ds, "sort")
	if sv != nil {
		var have []struct {
			Field     string `yaml:"field"`
			Direction string `yaml:"direction"`
			By        string `yaml:"by"`
		}
		if sv.Decode(&have) == nil && len(have) == len(keys) {
			same := true
			for i := range have {
				if have[i].Field != keys[i].Field || have[i].Direction != keys[i].Direction || have[i].By != "" {
					same = false
				}
			}
			if same {
				return nil, nil
			}
		}
	}
	text := sortText(keys)
	if ds.Style&yaml.FlowStyle != 0 {
		if yamlLastLine(ds, lines) != ds.Line {
			return nil, errors.New("a list written as a flow map over several lines is not handled yet; use the code view")
		}
		return setFlowEntry(lines, ds.Line, "sort:", sv != nil, text)
	}
	if sv == nil {
		anchor := ds.Content[0]
		if _, sel := yamlGet(ds, "select"); sel != nil {
			anchor = sel
		}
		at := yamlLastLine(anchor, lines)
		ind := strings.Repeat(" ", ds.Content[0].Column-1)
		return joinLines(append(append(append([]string{}, lines[:at]...), ind+text), lines[at:]...)), nil
	}
	from, to := sk.Line, yamlLastLine(sv, lines)
	if hasCommentLine(lines, from, to) {
		return nil, errors.New("the sort entry holds comment lines this edit would remove; use the code view")
	}
	ind := strings.Repeat(" ", sk.Column-1)
	return joinLines(append(append(append([]string{}, lines[:from-1]...), ind+text), lines[to:]...)), nil
}

// setFlowEntry writes `key: value` text into a one-line flow map: over the existing entry of that key, or at the end.
func setFlowEntry(lines []string, at int, key string, exists bool, text string) ([]byte, error) {
	line := lines[at-1]
	if !exists {
		closing := strings.LastIndex(line, "}")
		if closing < 0 {
			return nil, errors.New("cannot find where to write the entry")
		}
		lines[at-1] = strings.TrimRight(line[:closing], " ") + ", " + text + " " + line[closing:]
		return joinLines(lines), nil
	}
	start := strings.Index(line, key)
	if start < 0 {
		return nil, errors.New("cannot find the entry in its line")
	}
	depth, i := 0, start+len(key)
	for ; i < len(line); i++ {
		c := line[i]
		if c == '{' || c == '[' {
			depth++
		} else if c == '}' || c == ']' {
			if depth == 0 {
				break
			}
			depth--
		} else if c == ',' && depth == 0 {
			break
		}
	}
	gap := " "
	if i < len(line) && line[i] == ',' {
		gap = ""
	}
	lines[at-1] = line[:start] + text + gap + line[i:]
	return joinLines(lines), nil
}

// drawnAs lists the nodes of src bound to dataset as the rows of a list (`binding: {dataset: X, rows: records}`) whose component is one of kinds.
func drawnAs(root *yaml.Node, dataset string, kinds ...string) []*yaml.Node {
	var out []*yaml.Node
	var walk func(*yaml.Node)
	walk = func(n *yaml.Node) {
		if n.Kind == yaml.MappingNode {
			if _, c := yamlGet(n, "component"); c != nil && slices.Contains(kinds, c.Value) {
				if _, b := yamlGet(n, "binding"); b != nil {
					_, d := yamlGet(b, "dataset")
					_, r := yamlGet(b, "rows")
					if d != nil && d.Value == dataset && (r == nil || r.Value == "records") {
						out = append(out, n)
					}
				}
			}
		}
		for _, c := range n.Content {
			walk(c)
		}
	}
	walk(root)
	return out
}

// tableNodes lists the Table nodes of src bound to dataset as the rows of a list. What needs columns (the columns, the buttons on a row, the small Table of another screen)
// reads these.
func tableNodes(root *yaml.Node, dataset string) []*yaml.Node { return drawnAs(root, dataset, "Table") }

// listNodes lists the nodes that are the list dataset is drawn as: its Tables, and when it has none its Collections (cards). A Table keeps the place it always had as the list; cards
// are the list only where there is no Table. What needs no columns (the link to the whole list) reads these.
func listNodes(root *yaml.Node, dataset string) []*yaml.Node {
	if tables := tableNodes(root, dataset); len(tables) > 0 {
		return tables
	}
	return collectionNodes(root, dataset)
}

// tableFile is the one Application file of this Workspace that draws the list's Table. A list drawn as cards has none, which is said so.
func tableFile(manifestPath, dataset string) (string, error) {
	path, err := drawnIn(manifestPath, dataset, tableNodes, "Table")
	if err != nil && strings.HasPrefix(err.Error(), "no Table") {
		if _, again := drawnIn(manifestPath, dataset, collectionNodes, "list"); again == nil {
			return "", Rejected(fmt.Errorf("the list %s is drawn as cards, which have no columns, buttons on a row or small Table to show elsewhere", dataset))
		}
	}
	return path, err
}

// listFile is the one Application file of this Workspace that draws the list, as a Table or as cards.
func listFile(manifestPath, dataset string) (string, error) {
	path, err := drawnIn(manifestPath, dataset, tableNodes, "Table")
	if err != nil && strings.HasPrefix(err.Error(), "no Table") {
		return drawnIn(manifestPath, dataset, collectionNodes, "list")
	}
	return path, err
}

// collectionNodes lists the Collection nodes of src bound to dataset as the rows of a list.
func collectionNodes(root *yaml.Node, dataset string) []*yaml.Node {
	return drawnAs(root, dataset, "Collection")
}

// drawnIn is the one Application file of this Workspace with exactly one node of find over the Dataset; what the node is called in a sentence is what.
func drawnIn(manifestPath, dataset string, find func(*yaml.Node, string) []*yaml.Node, what string) (string, error) {
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return "", err
	}
	var doc struct {
		Applications []string `yaml:"applications"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return "", err
	}
	dir := filepath.Dir(manifestPath)
	own := strings.TrimSuffix(filepath.Base(manifestPath), ".yaml") + "/"
	var hits []string
	found := 0
	for _, rel := range doc.Applications {
		b, err := os.ReadFile(filepath.Join(dir, rel))
		if err != nil {
			return "", err
		}
		var root yaml.Node
		if yaml.Unmarshal(b, &root) != nil {
			continue
		}
		if n := len(find(&root, dataset)); n > 0 {
			found += n
			if strings.HasPrefix(filepath.ToSlash(rel), own) {
				hits = append(hits, filepath.Join(dir, rel))
			}
		}
	}
	switch {
	case found == 0:
		return "", Rejected(fmt.Errorf("no %s of this Workspace draws %s", what, dataset))
	case found > 1:
		return "", Rejected(fmt.Errorf("%d lists draw %s, so which one to change is not clear; use the code view", found, dataset))
	case len(hits) != 1:
		return "", Rejected(fmt.Errorf("the %s that draws %s is in a file every Workspace shares", what, dataset))
	}
	return hits[0], nil
}

// editColumns keeps the Table's columns at keep, in that order, moving each column's text as written; nil when that is already how they are.
func editColumns(src []byte, dataset string, keep []int) ([]byte, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(src, &root); err != nil {
		return nil, err
	}
	if bytesHaveCR(src) {
		return nil, errors.New("the file uses CRLF line ends, which this edit does not handle yet; use the code view")
	}
	tables := tableNodes(&root, dataset)
	if len(tables) != 1 {
		return nil, fmt.Errorf("no single Table of %s in this file", dataset)
	}
	_, cols := yamlGet(tables[0], "columns")
	if cols == nil || cols.Kind != yaml.SequenceNode || cols.Style&yaml.FlowStyle != 0 {
		return nil, errors.New("the columns are not a block list this edit can move")
	}
	n := len(cols.Content)
	identity := len(keep) == n
	for i, k := range keep {
		if k >= n {
			return nil, fmt.Errorf("the Table has %d columns; there is no column %d", n, k+1)
		}
		if k != i {
			identity = false
		}
	}
	if identity {
		return nil, nil
	}
	lines := strings.Split(string(src), "\n")
	type span struct{ a, b int }
	spans := make([]span, n)
	for i, it := range cols.Content {
		a, b := it.Line, yamlLastLine(it, lines)
		if i+1 < n && b >= cols.Content[i+1].Line {
			return nil, errors.New("two columns share a line; use the code view")
		}
		spans[i] = span{a, b}
	}
	// Each item's own lines, and the lines between items (comments, blanks), which stay where they are.
	var item [][]string
	for _, sp := range spans {
		item = append(item, append([]string{}, lines[sp.a-1:sp.b]...))
	}
	var gaps [][]string
	for i := 0; i+1 < n; i++ {
		gaps = append(gaps, append([]string{}, lines[spans[i].b:spans[i+1].a-1]...))
	}
	if len(keep) != n {
		for _, g := range gaps[len(keep)-1:] {
			if hasCommentLine(g, 1, len(g)) {
				return nil, errors.New("a comment sits between columns that would be removed; use the code view")
			}
		}
	}
	var out []string
	for j, k := range keep {
		out = append(out, item[k]...)
		if j+1 < len(keep) {
			out = append(out, gaps[j]...)
		}
	}
	first, last := spans[0].a, spans[n-1].b
	return joinLines(append(append(append([]string{}, lines[:first-1]...), out...), lines[last:]...)), nil
}

// ListEditVersion names the state of the files e would edit: a hash over each file's path and bytes, the Dataset's and, when e moves columns, the Table's. A draft keeps it
// beside the edit it holds, and the edit is stale when it is no longer what the files say -- a hand edit of that file does not change the Application's model, so only the
// bytes can tell. The files the edit does not reach do not count: another list published meanwhile does not make this one stale.
func ListEditVersion(workspaceManifestPath string, e ListEdit) (string, error) {
	if err := validateListEdit(e); err != nil {
		return "", err
	}
	var paths []string
	path, _, err := datasetFile(workspaceManifestPath, e.Dataset)
	if err != nil {
		return "", err
	}
	paths = append(paths, path)
	if e.Controls != nil {
		p, err := listFile(workspaceManifestPath, e.Dataset)
		if err != nil {
			return "", err
		}
		if !slices.Contains(paths, p) {
			paths = append(paths, p)
		}
	}
	if e.Metric != nil {
		p, err := screenFile(workspaceManifestPath, e.Metric.Screen)
		if err != nil {
			return "", err
		}
		if !slices.Contains(paths, p) {
			paths = append(paths, p)
		}
	}
	if e.Place != nil {
		for _, f := range []func() (string, error){func() (string, error) { return tableFile(workspaceManifestPath, e.Dataset) }, func() (string, error) { return screenFile(workspaceManifestPath, e.Place.Screen) }} {
			p, err := f()
			if err != nil {
				return "", err
			}
			if !slices.Contains(paths, p) {
				paths = append(paths, p)
			}
		}
	}
	if e.Columns != nil || e.SeeAll != nil || e.RowActions != nil {
		table, err := drawnFile(workspaceManifestPath, e)
		if err != nil {
			return "", err
		}
		if table != path {
			paths = append(paths, table)
		}
	}
	sort.Strings(paths)
	h := sha256.New()
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			return "", err
		}
		h.Write([]byte(filepath.Base(p) + "\x00"))
		h.Write(b)
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:16], nil
}
