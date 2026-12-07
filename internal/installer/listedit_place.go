package installer

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// PlaceEdit shows a list on another screen: the newest Rows of its records as a small Table with a link to the whole list, or takes that Table away again. It makes a list
// of its own for the place (a Dataset of the same Machine, with the list's own conditions, newest first, Rows long) rather than reading the list's, so the screen it was
// made for keeps reading what it read and the place can be changed without changing it.
type PlaceEdit struct {
	// Screen is the menu item of the screen that gets the Table (one of this Workspace's Applications' screens, whose page is a block list of components).
	Screen string
	// Label is the heading of the placed Table.
	Label string
	// Rows is how many records it shows; empty is 5.
	Rows int
	// Words are those of the link to the whole list under it; empty is "See all".
	Words string
	// Remove takes the placed Table, its link and its list away instead.
	Remove bool
}

const (
	placedRows  = 5
	placedWords = "See all"
	placedCols  = 3
)

// PlacedDatasetID is the id of the list a place has of its own: the list it shows, and the screen it is on, so the same list placed on two screens has two, and asking
// again finds the one there is.
func PlacedDatasetID(dataset, screen string) string { return dataset + "_on_" + screen }

func validatePlace(e ListEdit) error {
	p := e.Place
	if e.Where != nil || e.Limit != nil || e.Sort != nil || e.Columns != nil || e.SeeAll != nil || e.RowActions != nil || e.Metric != nil || e.Controls != nil {
		return Rejected(errors.New("showing a list on another screen is a change of its own; ask for it alone"))
	}
	if !edgeID.MatchString(p.Screen) {
		return Rejected(fmt.Errorf("%q is not the id of a screen", p.Screen))
	}
	if p.Rows < 0 || p.Rows > 50 {
		return Rejected(errors.New("a place shows between 1 and 50 rows"))
	}
	if !p.Remove && strings.TrimSpace(p.Label) == "" {
		return Rejected(errors.New("the Table on the other screen needs a heading"))
	}
	for _, words := range []string{p.Label, p.Words} {
		if strings.TrimSpace(words) == "" {
			continue
		}
		if _, err := yamlScalar(words); err != nil {
			return err
		}
		if len([]rune(strings.TrimSpace(words))) > 80 {
			return Rejected(errors.New("the words of a heading or a link are at most 80 characters"))
		}
	}
	return nil
}

// placeFiles is what the place would write: the Machine's file gets the list of its own (or has it taken away), the screen's file the Table and the link under it (or loses
// them). Each file is edited as one working copy, so a screen and a list that share a file are written once.
func placeFiles(manifestPath string, e ListEdit) (map[string][]byte, map[string]func(string, []byte) error, error) {
	p := e.Place
	rows, words := p.Rows, strings.TrimSpace(p.Words)
	if rows == 0 {
		rows = placedRows
	}
	if words == "" {
		words = placedWords
	}
	newID := PlacedDatasetID(e.Dataset, p.Screen)
	dsPath, dsCheck, err := datasetFile(manifestPath, e.Dataset)
	if err != nil {
		return nil, nil, err
	}
	srcTablePath, err := tableFile(manifestPath, e.Dataset)
	if err != nil {
		return nil, nil, err
	}
	screenPath, err := screenFile(manifestPath, p.Screen)
	if err != nil {
		return nil, nil, err
	}
	original, work := map[string][]byte{}, map[string][]byte{}
	read := func(path string) ([]byte, error) {
		if b, ok := work[path]; ok {
			return b, nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		original[path], work[path] = b, b
		return b, nil
	}
	apply := func(path string, step func([]byte) ([]byte, error)) error {
		b, err := read(path)
		if err != nil {
			return err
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
	exists := func(path, dataset string, table bool) (bool, error) {
		b, err := read(path)
		if err != nil {
			return false, err
		}
		var r yaml.Node
		if err := yaml.Unmarshal(b, &r); err != nil {
			return false, err
		}
		if table {
			return len(tableNodes(&r, dataset)) > 0, nil
		}
		return findDataset(&r, dataset) != nil, nil
	}
	have, err := exists(dsPath, newID, false)
	if err != nil {
		return nil, nil, err
	}
	placed, err := exists(screenPath, newID, true)
	if err != nil {
		return nil, nil, err
	}

	if p.Remove {
		if placed {
			if err := apply(screenPath, func(b []byte) ([]byte, error) {
				out, err := editSeeAll(b, newID, SeeAllEdit{Remove: true})
				if err != nil {
					return nil, err
				}
				if out != nil {
					b = out
				}
				return removeTable(b, newID)
			}); err != nil {
				return nil, nil, err
			}
		}
		if have {
			if err := apply(dsPath, func(b []byte) ([]byte, error) { return removeDataset(b, newID) }); err != nil {
				return nil, nil, err
			}
		}
	} else {
		if have {
			if err := apply(dsPath, func(b []byte) ([]byte, error) { return editLimit(b, newID, rows) }); err != nil {
				return nil, nil, err
			}
		} else if err := apply(dsPath, func(b []byte) ([]byte, error) { return addPlacedDataset(b, e.Dataset, newID, rows) }); err != nil {
			return nil, nil, err
		}
		if placed {
			if err := apply(screenPath, func(b []byte) ([]byte, error) { return editSeeAll(b, newID, SeeAllEdit{Text: words}) }); err != nil {
				return nil, nil, err
			}
		} else {
			srcTable, err := read(srcTablePath)
			if err != nil {
				return nil, nil, err
			}
			shape, err := columnsToPlace(srcTable, e.Dataset)
			if err != nil {
				return nil, nil, Rejected(fmt.Errorf("%s: %w", filepath.Base(srcTablePath), err))
			}
			heading := strings.TrimSpace(p.Label)
			if heading == "" {
				heading = shape.heading
			}
			if err := apply(screenPath, func(b []byte) ([]byte, error) {
				return addPlacedTable(b, p.Screen, newID, shape, heading, words)
			}); err != nil {
				return nil, nil, err
			}
		}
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

// screenFile is the one Application file of this Workspace's own whose navigation holds the screen.
func screenFile(manifestPath, screen string) (string, error) {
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
	for _, rel := range doc.Applications {
		b, err := os.ReadFile(filepath.Join(dir, rel))
		if err != nil {
			return "", err
		}
		var root yaml.Node
		if yaml.Unmarshal(b, &root) != nil {
			continue
		}
		if screenNode(&root, screen) != nil {
			if !strings.HasPrefix(filepath.ToSlash(rel), own) {
				return "", Rejected(fmt.Errorf("the screen %s is in a file every Workspace shares", screen))
			}
			hits = append(hits, filepath.Join(dir, rel))
		}
	}
	if len(hits) != 1 {
		return "", Rejected(fmt.Errorf("this Workspace has no single screen %s that a list can be shown on", screen))
	}
	return hits[0], nil
}

// screenNode is the navigation item whose id is the screen.
func screenNode(root *yaml.Node, screen string) *yaml.Node {
	var found *yaml.Node
	var walk func(*yaml.Node)
	walk = func(n *yaml.Node) {
		if found != nil {
			return
		}
		if k, nav := yamlGet(n, "navigation"); k != nil && nav != nil && nav.Kind == yaml.SequenceNode {
			for _, it := range nav.Content {
				if _, id := yamlGet(it, "id"); id != nil && id.Value == screen {
					found = it
					return
				}
			}
		}
		for _, c := range n.Content {
			walk(c)
		}
	}
	walk(root)
	return found
}

// placedShape is what a placed Table borrows from the list's own: its heading, its empty words, and the text of its first few columns.
type placedShape struct {
	heading, empty string
	framed         bool
	cols           [][]string // each column's lines as one block list item, from its dash
}

// columnsToPlace reads the list's Table for the place: the heading, the words of an empty list, whether it is framed, and the first columns, each as the lines it is written in.
func columnsToPlace(src []byte, dataset string) (placedShape, error) {
	var shape placedShape
	var root yaml.Node
	if err := yaml.Unmarshal(src, &root); err != nil {
		return shape, err
	}
	tables := tableNodes(&root, dataset)
	if len(tables) != 1 {
		return shape, fmt.Errorf("no single Table of %s in this file", dataset)
	}
	t := tables[0]
	if _, v := yamlGet(t, "label"); v != nil && v.Kind == yaml.ScalarNode {
		shape.heading = v.Value
	}
	if _, v := yamlGet(t, "empty"); v != nil && v.Kind == yaml.ScalarNode {
		shape.empty = v.Value
	}
	if _, v := yamlGet(t, "framed"); v != nil && v.Value == "true" {
		shape.framed = true
	}
	_, cols := yamlGet(t, "columns")
	if cols == nil || cols.Kind != yaml.SequenceNode || cols.Style&yaml.FlowStyle != 0 || len(cols.Content) == 0 {
		return shape, errors.New("the columns are not a block list this edit can copy")
	}
	lines := strings.Split(string(src), "\n")
	for i, c := range cols.Content {
		if i == placedCols {
			break
		}
		a, b := c.Line, yamlLastLine(c, lines)
		dash := c.Column - 3
		var item []string
		for _, l := range lines[a-1 : b] {
			if len(l) < dash || strings.TrimSpace(l[:dash]) != "" {
				return shape, errors.New("a column is laid out in a way this edit cannot copy; use the code view")
			}
			item = append(item, l[dash:])
		}
		shape.cols = append(shape.cols, item)
	}
	return shape, nil
}

// ownConditionsOf reads the conditions of the list's Dataset that are the list's own, as text ready to write: what a screen owns (optional: or if_param:) is left out, one bare
// condition counts as one, and a value the page gives ($parameters), which another screen does not, is refused.
func ownConditionsOf(lines []string, ds *yaml.Node) (all, anyOf []entry, err error) {
	return conditionsOf(lines, ds, false)
}

// conditionsOf is ownConditionsOf, and for a copy that stays on the list's own screen (inScreen) also what that screen can give it: a condition the screen owns that takes a value from the request and may be left out (a view group's scope), except the two the controls of this edit write. A condition for a view of the list
// (`if_param:`) is not kept: an aggregate has none.
func conditionsOf(lines []string, ds *yaml.Node, inScreen bool) (all, anyOf []entry, err error) {
	if _, wv := yamlGet(ds, "where"); wv != nil {
		if wv.Kind != yaml.MappingNode {
			return nil, nil, errors.New("the list's condition has a form this edit cannot copy")
		}
		_, a1 := yamlGet(wv, "all")
		_, a2 := yamlGet(wv, "any")
		if a1 == nil && a2 == nil {
			// One bare condition: the list's own, unless it carries what a screen owns.
			var raw struct {
				Field string `yaml:"field"`
				Op    string `yaml:"op"`
				Value any    `yaml:"value"`
			}
			_ = wv.Decode(&raw)
			_, opt := yamlGet(wv, "optional")
			_, ifp := yamlGet(wv, "if_param")
			if raw.Field == "" || raw.Op == "" {
				return nil, nil, errors.New("the list's condition has a form this edit cannot copy")
			}
			if opt == nil && ifp == nil {
				c := Condition{Field: raw.Field, Op: raw.Op}
				if raw.Value != nil {
					c.Value = fmt.Sprint(raw.Value)
				}
				if strings.Contains(c.Value, "$parameters") {
					return nil, nil, errors.New("the list asks the page for a value ($parameters), which another screen does not give; use the code view")
				}
				all = append(all, entry{text: condText(c), cond: c})
			} else if inScreen {
				c := Condition{Field: raw.Field, Op: raw.Op}
				if raw.Value != nil {
					c.Value = fmt.Sprint(raw.Value)
				}
				if opt != nil && ifp == nil && strings.HasPrefix(c.Value, "$parameters.") && c.Value != filterParam && c.Value != searchParam {
					all = append(all, entry{text: ownedText(c), cond: c, screen: true, optional: true})
				}
			}
			wv = nil
		}
		var keep = func(listKey string) ([]entry, error) {
			if wv == nil {
				return nil, nil
			}
			es, err := readEntries(wv, lines, listKey)
			if err != nil {
				return nil, err
			}
			var out []entry
			for _, e := range es {
				switch {
				case !e.screen:
					if strings.Contains(e.cond.Value, "$parameters") {
						return nil, errors.New("the list asks the page for a value ($parameters), which another screen does not give; use the code view")
					}
					out = append(out, entry{text: condText(e.cond), cond: e.cond})
				case inScreen && e.optional && strings.HasPrefix(e.cond.Value, "$parameters.") && e.cond.Value != filterParam && e.cond.Value != searchParam:
					out = append(out, entry{text: ownedText(e.cond), cond: e.cond, screen: true, optional: true})
				}
			}
			return out, nil
		}
		if wv != nil {
			if all, err = keep("all"); err != nil {
				return nil, nil, err
			}
			if anyOf, err = keep("any"); err != nil {
				return nil, nil, err
			}
		}
	}
	return all, anyOf, nil
}

// addPlacedDataset appends the place's own list to the Machine's `datasets:` right after the last one there: the same Machine's records, the list's own conditions (what a
// screen owns -- chips and search -- is not copied), newest first, rows long.
func addPlacedDataset(src []byte, source, newID string, rows int) ([]byte, error) {
	lines, ds, err := datasetIn(src, source)
	if err != nil {
		return nil, err
	}
	var root yaml.Node
	_ = yaml.Unmarshal(src, &root)
	_, seq := yamlGet(root.Content[0], "datasets")
	if seq == nil || seq.Style&yaml.FlowStyle != 0 || len(seq.Content) == 0 {
		return nil, errors.New("the lists are not written as a block list this edit can add to")
	}
	if _, sel := yamlGet(ds, "select"); sel == nil || sel.Value != "records" {
		return nil, errors.New("only a list of records can be shown on another screen")
	}
	for i := 0; i+1 < len(ds.Content); i += 2 {
		switch k := ds.Content[i].Value; k {
		case "id", "select", "where", "sort", "limit", "viewer_scoped":
		default:
			return nil, fmt.Errorf("the list has %s of its own, which a copy on another screen would lack; use the code view", k)
		}
	}
	all, anyOf, err := ownConditionsOf(lines, ds)
	if err != nil {
		return nil, err
	}
	pad := strings.Repeat(" ", ds.Column-3)
	add := []string{pad + "- id: " + newID, pad + "  select: records"}
	if _, v := yamlGet(ds, "viewer_scoped"); v != nil && v.Value == "true" {
		add = append(add, pad+"  viewer_scoped: true")
	}
	add = append(add, whereLines(pad+"  ", all, anyOf)...)
	add = append(add, pad+"  sort: [{ field: created_at, direction: desc }]", pad+"  limit: "+fmt.Sprint(rows))
	end := yamlLastLine(seq.Content[len(seq.Content)-1], lines)
	return joinLines(append(append(append([]string{}, lines[:end]...), add...), lines[end:]...)), nil
}

// addPlacedTable puts the Table and the link under it at the end of the screen's page, after its last component.
func addPlacedTable(src []byte, screen, newID string, shape placedShape, heading, words string) ([]byte, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(src, &root); err != nil {
		return nil, err
	}
	if bytesHaveCR(src) {
		return nil, errors.New("the file uses CRLF line ends, which this edit does not handle yet; use the code view")
	}
	nav := screenNode(&root, screen)
	if nav == nil {
		return nil, fmt.Errorf("no screen %s in this file", screen)
	}
	_, page := yamlGet(nav, "page")
	_, kids := yamlGet(page, "children")
	if page == nil || kids == nil || kids.Kind != yaml.SequenceNode || kids.Style&yaml.FlowStyle != 0 || len(kids.Content) == 0 {
		return nil, errors.New("the screen's page is not a block list of components this edit can add to")
	}
	lines := strings.Split(string(src), "\n")
	head, err := yamlScalar(heading)
	if err != nil {
		return nil, err
	}
	link, err := yamlScalar(words)
	if err != nil {
		return nil, err
	}
	pad := strings.Repeat(" ", kids.Content[0].Column-3)
	add := []string{pad + "- component: Table", pad + "  label: " + head}
	if shape.empty != "" {
		e, err := yamlScalar(shape.empty)
		if err != nil {
			return nil, err
		}
		add = append(add, pad+"  empty: "+e)
	}
	if shape.framed {
		add = append(add, pad+"  framed: true")
	}
	add = append(add, pad+"  columns:")
	for _, c := range shape.cols {
		add = append(add, indentLines(c, pad+"    ")...)
	}
	add = append(add, pad+"  binding: { dataset: "+newID+", rows: records }",
		pad+"- static: link", pad+"  list_of: "+newID, pad+"  text: "+link)
	end := yamlLastLine(kids.Content[len(kids.Content)-1], lines)
	return joinLines(append(append(append([]string{}, lines[:end]...), add...), lines[end:]...)), nil
}

// removeTable takes the Table of the Dataset out of its block list, with the lines it is written in.
func removeTable(src []byte, dataset string) ([]byte, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(src, &root); err != nil {
		return nil, err
	}
	tables := tableNodes(&root, dataset)
	if len(tables) != 1 {
		return nil, fmt.Errorf("no single Table of %s in this file", dataset)
	}
	table := tables[0]
	seq, _ := sequenceHolding(&root, table)
	if seq == nil || seq.Style&yaml.FlowStyle != 0 {
		return nil, errors.New("the Table is not an item of a block list this edit can take it out of")
	}
	lines := strings.Split(string(src), "\n")
	dash, tl := table.Column-3, table.Line-1
	if dash < 0 || tl >= len(lines) || len(lines[tl]) < dash+2 || lines[tl][dash:dash+2] != "- " {
		return nil, errors.New("the Table is not written as a block list item this edit can take out")
	}
	end := tableEnd(lines, tl, dash)
	if last := yamlLastLine(table, lines); last > end {
		end = last
	}
	return joinLines(append(append([]string{}, lines[:tl]...), lines[end:]...)), nil
}

// removeDataset takes the list's own out of the Machine's `datasets:`.
func removeDataset(src []byte, id string) ([]byte, error) {
	lines, ds, err := datasetIn(src, id)
	if err != nil {
		return nil, err
	}
	var root yaml.Node
	_ = yaml.Unmarshal(src, &root)
	_, seq := yamlGet(root.Content[0], "datasets")
	if seq == nil || seq.Style&yaml.FlowStyle != 0 || len(seq.Content) < 2 {
		return nil, errors.New("it is the last list in the file; use the code view")
	}
	return joinLines(append(append([]string{}, lines[:ds.Line-1]...), lines[yamlLastLine(ds, lines):]...)), nil
}
