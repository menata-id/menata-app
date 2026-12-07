package installer

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// ControlsEdit is what a list's screen offers to narrow it by: filter chips over one Field (a status) and a search box over some Fields (text), as the assistant's own lists
// draw them. It is the state wanted, not a step: both empty is a list with neither, and what is already so changes nothing.
//
// Both are conditions the screen owns -- an `optional: true` comparison with a request parameter, which holds only when the person has chosen a chip or typed words -- so the
// list's own conditions are not touched, and the chips count the records the list itself keeps.
type ControlsEdit struct {
	// Filter is the Field the chips filter by ("" for none) and FilterName the words that label them.
	Filter, FilterName string
	// Search are the Fields the box looks in and SearchNames their words, for the box's hint; the same number of each, at most maxSearchFields.
	Search, SearchNames []string
}

// maxSearchFields is how many Fields one search box looks in, as in a list the assistant writes.
const maxSearchFields = 4

// The request parameters the two controls travel in, as in a list the assistant writes (`filter` and `q`).
const (
	filterQuery = "filter"
	searchQuery = "q"
)

// ChipsDatasetID is the Dataset the chips of a list count by, one per list.
func ChipsDatasetID(dataset string) string { return dataset + "_filter" }

func validateControls(e ListEdit) error {
	c := e.Controls
	if e.Where != nil || e.Limit != nil || e.Sort != nil || e.Columns != nil || e.SeeAll != nil || e.RowActions != nil || e.Place != nil || e.Metric != nil {
		return Rejected(errors.New("a filter or a search box on a list is a change of its own; ask for it alone"))
	}
	if c.Filter != "" {
		if !edgeID.MatchString(c.Filter) {
			return Rejected(fmt.Errorf("%q is not the id of a Field", c.Filter))
		}
		if strings.TrimSpace(c.FilterName) == "" || len([]rune(c.FilterName)) > 80 {
			return Rejected(errors.New("the chips need the words that name them, at most 80 characters"))
		}
		if _, err := yamlScalar(c.FilterName); err != nil {
			return err
		}
	}
	if len(c.Search) > maxSearchFields || len(c.SearchNames) != len(c.Search) {
		return Rejected(fmt.Errorf("a search box looks in at most %d Fields", maxSearchFields))
	}
	for i, f := range c.Search {
		if !edgeID.MatchString(f) || slices.Contains(c.Search[:i], f) {
			return Rejected(fmt.Errorf("%q is not the id of a Field, or is named twice", f))
		}
		if _, err := yamlScalar(c.SearchNames[i]); err != nil || strings.TrimSpace(c.SearchNames[i]) == "" {
			return Rejected(errors.New("each Field the box looks in needs the words that name it"))
		}
	}
	return nil
}

// controlsFiles is what the controls would write: the Machine's file gets the conditions the screen owns and the Dataset the chips count by (or loses them), the screen's file the row
// of controls before the list (or loses it).
func controlsFiles(manifestPath string, e ListEdit) (map[string][]byte, map[string]func(string, []byte) error, error) {
	c := e.Controls
	dsPath, dsCheck, err := datasetFile(manifestPath, e.Dataset)
	if err != nil {
		return nil, nil, err
	}
	screenPath, err := listFile(manifestPath, e.Dataset)
	if err != nil {
		return nil, nil, err
	}
	original, work := map[string][]byte{}, map[string][]byte{}
	apply := func(path string, step func([]byte) ([]byte, error)) error {
		b, ok := work[path]
		if !ok {
			var err error
			if b, err = os.ReadFile(path); err != nil {
				return err
			}
			original[path], work[path] = b, b
		}
		out, err := step(b)
		if err != nil {
			return Rejected(fmt.Errorf("%s: %w", filepath.Base(path), err))
		}
		if out != nil {
			work[path] = out
		}
		return nil
	}
	chips := ChipsDatasetID(e.Dataset)
	if err := apply(dsPath, func(b []byte) ([]byte, error) { return editWhereWith(b, e.Dataset, controlsWhere(*c)) }); err != nil {
		return nil, nil, err
	}
	if err := apply(dsPath, func(b []byte) ([]byte, error) { return editChipsDataset(b, e.Dataset, chips, c.Filter) }); err != nil {
		return nil, nil, err
	}
	if err := apply(screenPath, func(b []byte) ([]byte, error) { return editBar(b, e.Dataset, *c) }); err != nil {
		return nil, nil, err
	}
	files := map[string][]byte{}
	checks := map[string]func(string, []byte) error{}
	for path, now := range work {
		if string(now) == string(original[path]) {
			continue
		}
		files[path] = now
		if path == dsPath {
			checks[path] = dsCheck
		} else {
			checks[path] = func(p string, b []byte) error { return WriteFileStrict[FullApplicationCheckDoc](p, b) }
		}
	}
	return files, checks, nil
}

// ownedText is a condition a screen owns as it is written on one line.
func ownedText(c Condition) string {
	return strings.TrimSuffix(condText(c), " }") + ", optional: true }"
}

// controlsWhere says which conditions the Dataset holds for the controls: `equals` the filter parameter in all:, `contains` the search parameter in any:. What a list of its own
// holds under those parameters in another shape is not this edit's to replace, and a search beside the list's own any: would widen what the list keeps, so both are refused.
func controlsWhere(c ControlsEdit) func(all, any []entry) ([]entry, []entry, bool, error) {
	return func(all, any []entry) ([]entry, []entry, bool, error) {
		const own = "the list already has a filter or a search of its own, written another way; use the code view"
		var nowFilter, nowSearch []Condition
		var restAll, restAny []entry
		for _, e := range all {
			switch {
			case e.screen && e.cond.Value == searchParam:
				return nil, nil, false, errors.New(own)
			case e.screen && e.cond.Value == filterParam && e.cond.Op == "equals":
				nowFilter = append(nowFilter, e.cond)
			case e.screen && e.cond.Value == filterParam:
				return nil, nil, false, errors.New(own)
			default:
				restAll = append(restAll, keepEntry(e))
			}
		}
		for _, e := range any {
			switch {
			case e.screen && e.cond.Value == filterParam:
				return nil, nil, false, errors.New(own)
			case e.screen && e.cond.Value == searchParam && e.cond.Op == "contains":
				nowSearch = append(nowSearch, e.cond)
			case e.screen && e.cond.Value == searchParam:
				return nil, nil, false, errors.New(own)
			default:
				restAny = append(restAny, keepEntry(e))
			}
		}
		var wantFilter, wantSearch []Condition
		if c.Filter != "" {
			wantFilter = append(wantFilter, Condition{Field: c.Filter, Op: "equals", Value: filterParam})
		}
		for _, f := range c.Search {
			wantSearch = append(wantSearch, Condition{Field: f, Op: "contains", Value: searchParam})
		}
		if slices.Equal(nowFilter, wantFilter) && slices.Equal(nowSearch, wantSearch) {
			return nil, nil, false, nil
		}
		if len(wantSearch) > 0 {
			for _, e := range restAny {
				if !e.screen {
					return nil, nil, false, errors.New("the list has an any-of condition of its own, which a search box would widen; use the code view")
				}
			}
		}
		for _, w := range wantFilter {
			restAll = append(restAll, entry{text: ownedText(w), screen: true, cond: w})
		}
		for _, w := range wantSearch {
			restAny = append(restAny, entry{text: ownedText(w), screen: true, cond: w})
		}
		return restAll, restAny, true, nil
	}
}

// keepEntry is an entry as it is written back: a condition the list holds is written from what it says, one a screen owns as it was.
func keepEntry(e entry) entry {
	if e.screen {
		return e
	}
	return entry{text: condText(e.cond), cond: e.cond}
}

// Where the controls' parameters are written, as a condition's value.
const (
	filterParam = "$parameters." + filterQuery
	searchParam = "$parameters." + searchQuery
)

// editChipsDataset makes the Dataset the chips count by: one count per value of the Field, under the list's own conditions. A Dataset that counts by another Field is made again, and
// with no filter wanted the Dataset is taken away.
func editChipsDataset(src []byte, source, id, field string) ([]byte, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(src, &root); err != nil {
		return nil, err
	}
	have := findDataset(&root, id)
	if have != nil {
		if _, d := yamlGet(have, "dimension"); field != "" && d != nil && d.Value == field {
			return nil, nil
		}
		next, err := removeDataset(src, id)
		if err != nil {
			return nil, err
		}
		src = next
	}
	if field == "" {
		if have == nil {
			return nil, nil
		}
		return src, nil
	}
	return addAggregateDataset(src, source, id, field, "", "the Dataset that chips count by", true)
}

// barItem says whether n is the row this edit writes: a `layout: row` of nothing but the chips over the list's chips Dataset and a search box.
func barItem(n *yaml.Node, chips string) bool {
	if n == nil || n.Kind != yaml.MappingNode {
		return false
	}
	if _, l := yamlGet(n, "layout"); l == nil || l.Value != "row" {
		return false
	}
	_, kids := yamlGet(n, "children")
	if kids == nil || kids.Kind != yaml.SequenceNode || len(kids.Content) == 0 {
		return false
	}
	for _, k := range kids.Content {
		_, comp := yamlGet(k, "component")
		_, q := yamlGet(k, "query")
		if comp == nil || q == nil {
			return false
		}
		switch {
		case comp.Value == "FilterChips" && q.Value == filterQuery:
			_, b := yamlGet(k, "binding")
			_, d := yamlGet(b, "dataset")
			if d == nil || d.Value != chips {
				return false
			}
		case comp.Value == "SearchBox" && q.Value == searchQuery:
		default:
			return false
		}
	}
	return true
}

// barLines is the row as it is written with its dash at column dash.
func barLines(dash int, dataset string, c ControlsEdit) ([]string, error) {
	pad := strings.Repeat(" ", dash)
	out := []string{pad + "- layout: row", pad + "  gap: tight", pad + "  align: center", pad + "  children:"}
	if c.Filter != "" {
		name, err := yamlScalar(strings.TrimSpace(c.FilterName))
		if err != nil {
			return nil, err
		}
		chips := ChipsDatasetID(dataset)
		out = append(out, pad+"    - component: FilterChips", pad+"      label: "+name, pad+"      query: "+filterQuery, pad+"      all: All",
			pad+"      binding: { dataset: "+chips+", measure: "+figureMeasureID(chips)+", rows: dimension }")
	}
	if len(c.Search) > 0 {
		hint, err := yamlScalar("Search " + strings.ToLower(strings.Join(c.SearchNames, ", ")))
		if err != nil {
			return nil, err
		}
		out = append(out, pad+"    - component: SearchBox", pad+"      label: Search", pad+"      query: "+searchQuery, pad+"      placeholder: "+hint)
	}
	return out, nil
}

// editBar puts the row of controls right before the list in its block list, changes it to what is wanted, or takes it away. A screen that has a filter or a search of its own over
// these parameters is refused: two of them would fight over one query.
func editBar(src []byte, dataset string, c ControlsEdit) ([]byte, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(src, &root); err != nil {
		return nil, err
	}
	if bytesHaveCR(src) {
		return nil, errors.New("the file uses CRLF line ends, which this edit does not handle yet; use the code view")
	}
	lists := listNodes(&root, dataset)
	if len(lists) != 1 {
		return nil, fmt.Errorf("no single list of %s in this file", dataset)
	}
	list := lists[0]
	seq, at := sequenceHolding(&root, list)
	if seq == nil || seq.Style&yaml.FlowStyle != 0 {
		return nil, errors.New("the list is not an item of a block list this edit can put controls before")
	}
	lines := strings.Split(string(src), "\n")
	dash := list.Column - 3
	tl := list.Line - 1
	if dash < 0 || tl >= len(lines) || len(lines[tl]) < dash+2 || lines[tl][dash:dash+2] != "- " {
		return nil, errors.New("the list is not written as a block list item this edit can put controls before")
	}
	var bar *yaml.Node
	if at > 0 && barItem(seq.Content[at-1], ChipsDatasetID(dataset)) {
		bar = seq.Content[at-1]
	}
	if screen := itemHolding(&root, list); screen != nil {
		for _, n := range controlNodes(screen) {
			if bar != nil && within(bar, n) {
				continue
			}
			return nil, errors.New("the screen has a filter or a search box of its own over the same request, so a second would fight it; use the code view")
		}
	}
	want := c.Filter != "" || len(c.Search) > 0
	if bar == nil && !want {
		return nil, nil
	}
	if bar != nil {
		a, b := bar.Line, yamlLastLine(bar, lines)
		if hasCommentLine(lines, a, b) || slices.ContainsFunc(lines[a-1:b], func(l string) bool { return strings.Contains(l, " #") }) {
			return nil, errors.New("the controls hold comment lines this edit would move; use the code view")
		}
		if !want {
			return joinLines(append(append([]string{}, lines[:a-1]...), lines[b:]...)), nil
		}
		add, err := barLines(dash, dataset, c)
		if err != nil {
			return nil, err
		}
		if slices.Equal(lines[a-1:b], add) {
			return nil, nil
		}
		return joinLines(append(append(append([]string{}, lines[:a-1]...), add...), lines[b:]...)), nil
	}
	add, err := barLines(dash, dataset, c)
	if err != nil {
		return nil, err
	}
	return joinLines(append(append(append([]string{}, lines[:tl]...), add...), lines[tl:]...)), nil
}

// itemHolding is the navigation item of the Application file whose subtree holds n.
func itemHolding(root, n *yaml.Node) *yaml.Node {
	if root.Kind == yaml.DocumentNode && len(root.Content) > 0 {
		root = root.Content[0]
	}
	_, nav := yamlGet(root, "navigation")
	if nav == nil || nav.Kind != yaml.SequenceNode {
		return nil
	}
	for _, it := range nav.Content {
		if within(it, n) {
			return it
		}
	}
	return nil
}

// within says whether n is the node top or in its subtree.
func within(top, n *yaml.Node) bool {
	if top == n {
		return true
	}
	for _, c := range top.Content {
		if within(c, n) {
			return true
		}
	}
	return false
}

// controlNodes are the chips and search boxes under n that read the filter or the search request.
func controlNodes(n *yaml.Node) []*yaml.Node {
	var out []*yaml.Node
	var walk func(*yaml.Node)
	walk = func(x *yaml.Node) {
		if x.Kind == yaml.MappingNode {
			if _, c := yamlGet(x, "component"); c != nil && (c.Value == "FilterChips" || c.Value == "SearchBox") {
				if _, q := yamlGet(x, "query"); q != nil && (q.Value == filterQuery || q.Value == searchQuery) {
					out = append(out, x)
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
