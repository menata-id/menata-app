package installer

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// RowActionEdit is one button a list's Table draws on each row, added or taken away. A button is one of two things: the run of an edge of the Machine
// (Edge, with the words it wears in Label), or Delete (Delete, with the question it asks in Confirm). The button is the page's own `children:` of the Table, the
// way an Edit popover is, and who is shown it, and on which records, is what the Machine's rules say for the edge or for deleting: the page declares no roles.
type RowActionEdit struct {
	// Edge is the id of an edge of the Machine the list reads; the button runs it on its row.
	Edge string
	// Delete is the Delete button instead of an edge's. Exactly one of Edge and Delete.
	Delete bool
	// Label is the words on an edge's button. Delete defaults to "Delete".
	Label string
	// Confirm is the question Delete asks before it deletes ("Delete this note?"). Empty is "Delete this record?".
	Confirm string
	// Remove takes the button away instead of adding it.
	Remove bool
}

var edgeID = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

// validateRowActions refuses a button that is not one, before any file is read.
func validateRowActions(actions []RowActionEdit) error {
	if len(actions) == 0 {
		return Rejected(errors.New("the row actions to change are named"))
	}
	seen := map[string]bool{}
	for _, a := range actions {
		if (a.Edge != "") == a.Delete {
			return Rejected(errors.New("a row action is one button: an edge of the Machine, or Delete, and not both"))
		}
		key := "edge:" + a.Edge
		if a.Delete {
			key = "delete"
		}
		if seen[key] {
			return Rejected(fmt.Errorf("the row action %s is named twice", strings.TrimPrefix(key, "edge:")))
		}
		seen[key] = true
		if a.Edge != "" && !edgeID.MatchString(a.Edge) {
			return Rejected(fmt.Errorf("%q is not the id of an edge", a.Edge))
		}
		if a.Remove {
			continue
		}
		if a.Edge != "" && strings.TrimSpace(a.Label) == "" {
			return Rejected(errors.New("the button of an edge needs the words it wears"))
		}
		for _, words := range []string{a.Label, a.Confirm} {
			if strings.TrimSpace(words) == "" {
				continue
			}
			if _, err := yamlScalar(words); err != nil {
				return err
			}
			if len([]rune(strings.TrimSpace(words))) > 80 {
				return Rejected(errors.New("the words of a button are at most 80 characters"))
			}
		}
	}
	return nil
}

// editRowActions adds or takes away the buttons of the list's Table, one at a time, as text edits of the Application file: the Table's `children:` is made when it has
// none and taken away with its last button, a button joins after the last child there is, and a child that is not one of these buttons is never moved. nil, nil is an edit
// that changes nothing. A Table whose children are not a block list, a button of an edge that the page draws as a form, or a button with a comment in its place are refused in
// words, as an edit this one cannot place.
func editRowActions(src []byte, dataset string, actions []RowActionEdit) ([]byte, error) {
	cur, changed := src, false
	for _, a := range actions {
		out, err := editRowAction(cur, dataset, a)
		if err != nil {
			return nil, err
		}
		if out != nil {
			cur, changed = out, true
		}
	}
	if !changed {
		return nil, nil
	}
	return cur, nil
}

func editRowAction(src []byte, dataset string, a RowActionEdit) ([]byte, error) {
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
	lines := strings.Split(string(src), "\n")
	dash := table.Column - 3
	tl := table.Line - 1
	if dash < 0 || tl >= len(lines) || len(lines[tl]) < dash+2 || lines[tl][dash:dash+2] != "- " {
		return nil, errors.New("the Table is not written as a block list item this edit can put a button in")
	}
	key, kids := yamlGet(table, "children")
	if kids != nil && (kids.Kind != yaml.SequenceNode || kids.Style&yaml.FlowStyle != 0) {
		return nil, errors.New("the Table's children are not written as a block list; change its buttons in the code view")
	}
	var at *yaml.Node
	if kids != nil {
		for _, c := range kids.Content {
			if rowActionIs(c, a) {
				at = c
				break
			}
		}
	}
	if a.Remove {
		return takeAwayRowAction(lines, key, kids, at)
	}
	if at != nil {
		return nil, nil
	}
	item, err := rowActionLines(a)
	if err != nil {
		return nil, err
	}
	if kids == nil {
		end := tableEnd(lines, tl, dash)
		if last := yamlLastLine(table, lines); last > end {
			end = last
		}
		pad := strings.Repeat(" ", dash+2)
		add := append([]string{pad + "children:"}, indentLines(item, pad+"  ")...)
		return joinLines(append(append(append([]string{}, lines[:end]...), add...), lines[end:]...)), nil
	}
	if len(kids.Content) == 0 {
		return nil, errors.New("the Table's children are empty; change its buttons in the code view")
	}
	pad := strings.Repeat(" ", kids.Content[0].Column-3)
	end := yamlLastLine(kids.Content[len(kids.Content)-1], lines)
	return joinLines(append(append(append([]string{}, lines[:end]...), indentLines(item, pad)...), lines[end:]...)), nil
}

// takeAwayRowAction removes the one child that is the button asked for: nothing when there is none, and the `children:` key as well when it was the last. A button
// the page draws as a form, or a comment between the key and the only button, is the page's own and is refused.
func takeAwayRowAction(lines []string, key, kids, at *yaml.Node) ([]byte, error) {
	if at == nil {
		return nil, nil
	}
	if _, c := yamlGet(at, "component"); c == nil || c.Value != "Button" {
		return nil, errors.New("that action is drawn as a form on this list, which asks for something before it moves a record; change it in the code view")
	}
	from, to := at.Line, yamlLastLine(at, lines)
	if len(kids.Content) == 1 {
		for _, l := range lines[key.Line : from-1] {
			if strings.TrimSpace(l) != "" {
				return nil, errors.New("a comment sits between the Table's children and its only button; change it in the code view")
			}
		}
		from = key.Line
	}
	return joinLines(append(append([]string{}, lines[:from-1]...), lines[to:]...)), nil
}

// rowActionIs says whether the child n is the button a: it runs the edge, or it deletes.
func rowActionIs(n *yaml.Node, a RowActionEdit) bool {
	_, b := yamlGet(n, "binding")
	_, w := yamlGet(b, "write")
	if w == nil {
		return false
	}
	if a.Delete {
		return w.Value == "delete"
	}
	_, t := yamlGet(b, "transition")
	return w.Value == "transition" && t != nil && t.Value == a.Edge
}

// rowActionLines is the button as the lines of one block list item, from its dash.
func rowActionLines(a RowActionEdit) ([]string, error) {
	if a.Delete {
		label, confirm := strings.TrimSpace(a.Label), strings.TrimSpace(a.Confirm)
		if label == "" {
			label = "Delete"
		}
		if confirm == "" {
			confirm = "Delete this record?"
		}
		l, err := yamlScalar(label)
		if err != nil {
			return nil, err
		}
		c, err := yamlScalar(confirm)
		if err != nil {
			return nil, err
		}
		return []string{"- component: Button", "  label: " + l, "  variant: danger", "  confirm: " + c, "  binding: { write: delete }"}, nil
	}
	l, err := yamlScalar(a.Label)
	if err != nil {
		return nil, err
	}
	return []string{"- component: Button", "  label: " + l, "  variant: secondary", "  binding: { write: transition, transition: " + a.Edge + " }"}, nil
}

func indentLines(lines []string, pad string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = pad + l
	}
	return out
}
