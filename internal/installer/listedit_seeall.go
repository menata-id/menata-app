package installer

import (
	"errors"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// editSeeAll puts the list's "see all" link after its Table, changes its words, or takes it away, as a text edit of the Application file: the link is the three lines
//
//   - static: link
//     list_of: <dataset>
//     text: <words>
//
// at the Table's own place in its block list, and nothing else of the file moves. nil, nil is an edit that changes nothing (the link already says that, or there is none to take
// away). A page this edit cannot place a link in, or a link of the list that is not right after it, is refused in words rather than guessed at.
func editSeeAll(src []byte, dataset string, e SeeAllEdit) ([]byte, error) {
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
	table := tables[0]
	seq, at := sequenceHolding(&root, table)
	if seq == nil || seq.Style&yaml.FlowStyle != 0 {
		return nil, errors.New("the Table is not an item of a block list this edit can put a link after")
	}
	lines := strings.Split(string(src), "\n")
	dash := table.Column - 3
	tl := table.Line - 1
	if dash < 0 || tl >= len(lines) || len(lines[tl]) < dash+2 || lines[tl][dash:dash+2] != "- " {
		return nil, errors.New("the Table is not written as a block list item this edit can put a link after")
	}
	var adjacent *yaml.Node
	if at+1 < len(seq.Content) && seeAllLinkOf(seq.Content[at+1], dataset) {
		adjacent = seq.Content[at+1]
	}
	if all := linkNodes(&root, dataset); len(all) > 1 || (len(all) == 1 && adjacent == nil) {
		return nil, errors.New("the link to the whole list is not right after the list; change it in the code view")
	}

	if e.Remove {
		if adjacent == nil {
			return nil, nil
		}
		if adjacent.Style&yaml.FlowStyle != 0 && adjacent.Kind != yaml.MappingNode {
			return nil, errors.New("the link is not written as a block this edit can take away")
		}
		a, b := adjacent.Line, yamlLastLine(adjacent, lines)
		return joinLines(append(append([]string{}, lines[:a-1]...), lines[b:]...)), nil
	}

	words, err := yamlScalar(e.Text)
	if err != nil {
		return nil, err
	}
	if adjacent == nil {
		end := tableEnd(lines, tl, dash)
		if last := yamlLastLine(table, lines); last > end {
			end = last
		}
		pad := strings.Repeat(" ", dash)
		add := []string{pad + "- static: link", pad + "  list_of: " + dataset, pad + "  text: " + words}
		return joinLines(append(append(append([]string{}, lines[:end]...), add...), lines[end:]...)), nil
	}
	_, tv := yamlGet(adjacent, "text")
	if tv == nil {
		return nil, errors.New("the link has no words of its own to change; use the code view")
	}
	if tv.Value == strings.TrimSpace(e.Text) {
		return nil, nil
	}
	if adjacent.Style&yaml.FlowStyle != 0 || tv.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 || strings.Contains(tv.Value, "\n") {
		return nil, errors.New("the link's words are not written as one line this edit can change; use the code view")
	}
	i := tv.Line - 1
	k := strings.Index(lines[i], "text:")
	if k < 0 || strings.Contains(lines[i][k:], " #") {
		return nil, errors.New("the link's words sit on a line this edit cannot rewrite; use the code view")
	}
	out := append([]string{}, lines...)
	out[i] = lines[i][:k] + "text: " + words
	return joinLines(out), nil
}

// tableEnd is the index one past the last line of the block list item that starts on line start with its dash at column dash: the item goes on while lines are blank or
// indented deeper than the dash, and the blank lines that trail it belong to what comes next.
func tableEnd(lines []string, start, dash int) int {
	end := start + 1
	for end < len(lines) {
		l := lines[end]
		if strings.TrimSpace(l) != "" && len(l)-len(strings.TrimLeft(l, " ")) <= dash {
			break
		}
		end++
	}
	for end > start+1 && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}
	return end
}

// sequenceHolding is the block or flow sequence whose item is n, and n's place in it.
func sequenceHolding(root, n *yaml.Node) (*yaml.Node, int) {
	var found *yaml.Node
	at := -1
	var walk func(*yaml.Node)
	walk = func(x *yaml.Node) {
		if found != nil {
			return
		}
		if x.Kind == yaml.SequenceNode {
			for i, c := range x.Content {
				if c == n {
					found, at = x, i
					return
				}
			}
		}
		for _, c := range x.Content {
			walk(c)
		}
	}
	walk(root)
	return found, at
}

// seeAllLinkOf says whether n is a `static: link` with `list_of:` the Dataset.
func seeAllLinkOf(n *yaml.Node, dataset string) bool {
	if n.Kind != yaml.MappingNode {
		return false
	}
	_, s := yamlGet(n, "static")
	_, l := yamlGet(n, "list_of")
	return s != nil && s.Value == "link" && l != nil && l.Value == dataset
}

// linkNodes are every link of the file that opens the Dataset's whole list.
func linkNodes(root *yaml.Node, dataset string) []*yaml.Node {
	var out []*yaml.Node
	var walk func(*yaml.Node)
	walk = func(x *yaml.Node) {
		if seeAllLinkOf(x, dataset) {
			out = append(out, x)
		}
		for _, c := range x.Content {
			walk(c)
		}
	}
	walk(root)
	return out
}

// yamlScalar is text as one YAML value on one line, quoted only when it has to be.
func yamlScalar(text string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" || strings.ContainsAny(text, "\n\r\t") {
		return "", Rejected(errors.New("the words of a link are one line of text"))
	}
	b, err := yaml.Marshal(text)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}
