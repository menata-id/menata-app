package installer

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// MetricEdit shows a figure of a list on another screen: how many records it holds, or the sum of a number Field over them, as a Metric. It gets a Dataset of its own for the
// place (the same Machine, one measure, the list's own conditions) so the list keeps what it reads, and it is taken away again with that Dataset.
type MetricEdit struct {
	// Screen is the menu item of the screen that gets the Metric.
	Screen string
	// Label is what the Metric says it is ("Open tickets").
	Label string
	// Sum is the id of a number or money Field to add up; empty counts the records.
	Sum string
	// Remove takes the Metric and its Dataset away instead.
	Remove bool
}

// PlacedFigureID is the id of the Dataset a figure has of its own, by the list and the screen; the measure in it is named after it.
func PlacedFigureID(dataset, screen string) string { return dataset + "_figure_on_" + screen }

func figureMeasureID(dataset string) string { return "msr_" + strings.TrimPrefix(dataset, "ds_") }

func validateMetric(e ListEdit) error {
	m := e.Metric
	if e.Where != nil || e.Limit != nil || e.Sort != nil || e.Columns != nil || e.SeeAll != nil || e.RowActions != nil || e.Place != nil || e.Controls != nil {
		return Rejected(errors.New("showing a figure of a list on another screen is a change of its own; ask for it alone"))
	}
	if !edgeID.MatchString(m.Screen) {
		return Rejected(fmt.Errorf("%q is not the id of a screen", m.Screen))
	}
	if m.Sum != "" && !edgeID.MatchString(m.Sum) {
		return Rejected(fmt.Errorf("%q is not the id of a Field", m.Sum))
	}
	if m.Remove {
		return nil
	}
	if strings.TrimSpace(m.Label) == "" {
		return Rejected(errors.New("the figure needs the words it is called by"))
	}
	if _, err := yamlScalar(m.Label); err != nil {
		return err
	}
	if len([]rune(strings.TrimSpace(m.Label))) > 80 {
		return Rejected(errors.New("the words of a figure are at most 80 characters"))
	}
	return nil
}

// metricFiles is what the figure would write: the Machine's file gets the Dataset of its own (or loses it), the screen's file the Metric after its last component (or loses it).
func metricFiles(manifestPath string, e ListEdit) (map[string][]byte, map[string]func(string, []byte) error, error) {
	m := e.Metric
	newID := PlacedFigureID(e.Dataset, m.Screen)
	dsPath, dsCheck, err := datasetFile(manifestPath, e.Dataset)
	if err != nil {
		return nil, nil, err
	}
	screenPath, err := screenFile(manifestPath, m.Screen)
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
	has := func(path string, finder func(*yaml.Node) bool) (bool, error) {
		b, err := read(path)
		if err != nil {
			return false, err
		}
		var r yaml.Node
		if err := yaml.Unmarshal(b, &r); err != nil {
			return false, err
		}
		return finder(&r), nil
	}
	haveDS, err := has(dsPath, func(r *yaml.Node) bool { return findDataset(r, newID) != nil })
	if err != nil {
		return nil, nil, err
	}
	placed, err := has(screenPath, func(r *yaml.Node) bool { return len(metricNodes(r, newID)) > 0 })
	if err != nil {
		return nil, nil, err
	}
	switch {
	case m.Remove:
		if placed {
			if err := apply(screenPath, func(b []byte) ([]byte, error) { return removeMetric(b, newID) }); err != nil {
				return nil, nil, err
			}
		}
		if haveDS {
			if err := apply(dsPath, func(b []byte) ([]byte, error) { return removeDataset(b, newID) }); err != nil {
				return nil, nil, err
			}
		}
	case haveDS && placed:
		if err := apply(dsPath, func(b []byte) ([]byte, error) { return checkFigureSum(b, newID, m.Sum) }); err != nil {
			return nil, nil, err
		}
		if err := apply(screenPath, func(b []byte) ([]byte, error) { return editMetricLabel(b, newID, m.Label) }); err != nil {
			return nil, nil, err
		}
	default:
		if !haveDS {
			if err := apply(dsPath, func(b []byte) ([]byte, error) { return addFigureDataset(b, e.Dataset, newID, m.Sum) }); err != nil {
				return nil, nil, err
			}
		}
		if !placed {
			if err := apply(screenPath, func(b []byte) ([]byte, error) { return addMetric(b, m.Screen, newID, strings.TrimSpace(m.Label)) }); err != nil {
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

// metricNodes are the Metrics of the Dataset in the file.
func metricNodes(root *yaml.Node, dataset string) []*yaml.Node {
	var out []*yaml.Node
	var walk func(*yaml.Node)
	walk = func(n *yaml.Node) {
		if n.Kind == yaml.MappingNode {
			if _, c := yamlGet(n, "component"); c != nil && c.Value == "Metric" {
				if _, b := yamlGet(n, "binding"); b != nil {
					if _, d := yamlGet(b, "dataset"); d != nil && d.Value == dataset {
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

// addFigureDataset appends the figure's own Dataset after the last one: one measure, a count of the records or the sum of a Field, that holds the list's own conditions. A
// condition about the viewer has no meaning for a number that has no viewer, and is refused.
func addFigureDataset(src []byte, source, newID, sum string) ([]byte, error) {
	return addAggregateDataset(src, source, newID, "", sum, "a figure", false)
}

// addAggregateDataset appends a Dataset of one measure over the list's records to the Machine's `datasets:`: counting them or adding the Field sum up, under the list's own
// conditions, and by the Field dimension when there is one (what the chips of a filter count by). what is how a refusal names it.
func addAggregateDataset(src []byte, source, newID, dimension, sum, what string, inScreen bool) ([]byte, error) {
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
		return nil, fmt.Errorf("only a list of records can be shown as %s", what)
	}
	all, anyOf, err := conditionsOf(lines, ds, inScreen)
	if err != nil {
		return nil, err
	}
	for _, c := range append(append([]entry{}, all...), anyOf...) {
		if inScreen && strings.HasPrefix(c.cond.Value, "$parameters.") {
			continue // the chips are on the list's own screen, which gives them the request
		}
		if strings.HasPrefix(c.cond.Value, "$") && !strings.HasPrefix(c.cond.Value, "$today") && c.cond.Value != "$done" {
			return nil, fmt.Errorf("the list's condition is about who is looking (%s), and %s has no viewer; use the code view", c.cond.Value, what)
		}
	}
	pad := strings.Repeat(" ", ds.Column-3)
	add := []string{pad + "- id: " + newID}
	if dimension != "" {
		add = append(add, pad+"  dimension: "+dimension)
	}
	add = append(add, pad+"  measures:", pad+"    - id: "+figureMeasureID(newID))
	if sum == "" {
		add = append(add, pad+"      aggregate: count")
	} else {
		add = append(add, pad+"      aggregate: sum", pad+"      field: "+sum)
	}
	add = append(add, whereLines(pad+"      ", all, anyOf)...)
	end := yamlLastLine(seq.Content[len(seq.Content)-1], lines)
	return joinLines(append(append(append([]string{}, lines[:end]...), add...), lines[end:]...)), nil
}

// checkFigureSum refuses a figure that is there already as something else: counting and adding up are different figures, and changing one into the other is taking it away and
// making it again.
func checkFigureSum(src []byte, id, sum string) ([]byte, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(src, &root); err != nil {
		return nil, err
	}
	ds := findDataset(&root, id)
	_, ms := yamlGet(ds, "measures")
	if ms == nil || len(ms.Content) != 1 {
		return nil, errors.New("the figure's list has more than one measure; use the code view")
	}
	_, field := yamlGet(ms.Content[0], "field")
	have := ""
	if field != nil {
		have = field.Value
	}
	if have != sum {
		return nil, errors.New("the figure is there already as another kind (a count, or the sum of another Field); take it off and make it again")
	}
	return nil, nil
}

// editMetricLabel changes the words of the Metric where they stand; nil when they are the same.
func editMetricLabel(src []byte, id, label string) ([]byte, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(src, &root); err != nil {
		return nil, err
	}
	nodes := metricNodes(&root, id)
	if len(nodes) != 1 {
		return nil, fmt.Errorf("no single Metric of %s in this file", id)
	}
	words, err := yamlScalar(label)
	if err != nil {
		return nil, err
	}
	_, lv := yamlGet(nodes[0], "label")
	if lv == nil || lv.Kind != yaml.ScalarNode {
		return nil, errors.New("the figure has no words of its own to change; use the code view")
	}
	if lv.Value == strings.TrimSpace(label) {
		return nil, nil
	}
	lines := strings.Split(string(src), "\n")
	i := lv.Line - 1
	k := strings.Index(lines[i], "label:")
	if k < 0 || strings.Contains(lines[i][k:], " #") || lv.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
		return nil, errors.New("the figure's words sit on a line this edit cannot rewrite; use the code view")
	}
	out := append([]string{}, lines...)
	out[i] = lines[i][:k] + "label: " + words
	return joinLines(out), nil
}

// addMetric puts the Metric after the last component of the screen's page.
func addMetric(src []byte, screen, dataset, label string) ([]byte, error) {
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
	words, err := yamlScalar(label)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(string(src), "\n")
	pad := strings.Repeat(" ", kids.Content[0].Column-3)
	add := []string{pad + "- component: Metric", pad + "  label: " + words, pad + "  binding: { dataset: " + dataset + ", measure: " + figureMeasureID(dataset) + ", rows: total }"}
	end := yamlLastLine(kids.Content[len(kids.Content)-1], lines)
	return joinLines(append(append(append([]string{}, lines[:end]...), add...), lines[end:]...)), nil
}

// removeMetric takes the Metric of the Dataset out of its block list.
func removeMetric(src []byte, dataset string) ([]byte, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(src, &root); err != nil {
		return nil, err
	}
	nodes := metricNodes(&root, dataset)
	if len(nodes) != 1 {
		return nil, fmt.Errorf("no single Metric of %s in this file", dataset)
	}
	n := nodes[0]
	seq, _ := sequenceHolding(&root, n)
	if seq == nil || seq.Style&yaml.FlowStyle != 0 {
		return nil, errors.New("the Metric is not an item of a block list this edit can take it out of")
	}
	lines := strings.Split(string(src), "\n")
	dash, at := n.Column-3, n.Line-1
	if dash < 0 || at >= len(lines) || len(lines[at]) < dash+2 || lines[at][dash:dash+2] != "- " {
		return nil, errors.New("the Metric is not written as a block list item this edit can take out")
	}
	return joinLines(append(append([]string{}, lines[:at]...), lines[yamlLastLine(n, lines):]...)), nil
}
