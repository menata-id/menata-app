package installer

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"

	"menata.app/internal/pageprops"
)

// PageNodeAdd is one component added at the end of the children of a layout of a screen's `page:` (route N4, P4). Path addresses the layout, as a PageNodeEdit's does the
// component; Kind and Type are what is added, and only what pageprops.Addable offers for that layout is accepted.
type PageNodeAdd struct {
	Nav        string
	Path       []int
	Kind, Type string
}

// PageNodeRemove is one component taken out of its place in a screen's `page:`.
type PageNodeRemove struct {
	Nav  string
	Path []int
}

// AddPageNode writes the component after the last child of the layout, in the Workspace's own copy of the Application's file, and touches nothing else. The Workspace must
// still load afterwards or the file is put back. It answers a RejectedError for an addition no page could hold.
func AddPageNode(workspaceManifestPath string, a PageNodeAdd) (changed bool, err error) {
	return writeShape(workspaceManifestPath, a.Nav, func(src []byte) ([]byte, error) { return addPageNode(src, a) })
}

// RemovePageNode takes the component out, with every line of its block and the comment above it, and touches nothing else.
func RemovePageNode(workspaceManifestPath string, r PageNodeRemove) (changed bool, err error) {
	return writeShape(workspaceManifestPath, r.Nav, func(src []byte) ([]byte, error) { return removePageNode(src, r) })
}

func writeShape(workspaceManifestPath, nav string, edit func([]byte) ([]byte, error)) (bool, error) {
	path, err := navigationFile(workspaceManifestPath, nav)
	if err != nil {
		return false, err
	}
	src, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	next, err := edit(src)
	if err != nil {
		return false, err
	}
	return true, writePageSource(workspaceManifestPath, path, next)
}

// nodeAtPath walks a page's child indexes from the screen's root and answers the node reached.
func nodeAtPath(src []byte, nav string, path []int) (*yaml.Node, []string, error) {
	if bytesHaveCR(src) {
		return nil, nil, Rejected(errors.New("the file uses CRLF line ends, which this edit does not handle yet; use the code view"))
	}
	var root yaml.Node
	if err := yaml.Unmarshal(src, &root); err != nil {
		return nil, nil, err
	}
	item := navigationItem(&root, nav)
	if item == nil {
		return nil, nil, Rejected(fmt.Errorf("this Workspace has no screen named %s", nav))
	}
	_, node := yamlGet(item, "page")
	if node == nil || node.Kind != yaml.MappingNode {
		return nil, nil, Rejected(fmt.Errorf("%s is drawn by code, not by a page: block, so it has no components to change here", nav))
	}
	for _, i := range path {
		_, kids := yamlGet(node, "children")
		if kids == nil || kids.Kind != yaml.SequenceNode || i < 0 || i >= len(kids.Content) {
			return nil, nil, Rejected(fmt.Errorf("%s has no component at child %d of that place", nav, i))
		}
		node = kids.Content[i]
	}
	return node, strings.Split(string(src), "\n"), nil
}

func nodeKindType(node *yaml.Node) (kind, typ string) {
	for _, k := range []string{"layout", "static", "component"} {
		if kn, v := yamlGet(node, k); kn != nil {
			return k, v.Value
		}
	}
	return "", ""
}

func addPageNode(src []byte, a PageNodeAdd) ([]byte, error) {
	parent, lines, err := nodeAtPath(src, a.Nav, a.Path)
	if err != nil {
		return nil, err
	}
	pk, pt := nodeKindType(parent)
	var add *pageprops.Addition
	for _, o := range pageprops.Addable(pk, pt) {
		if o.Kind == a.Kind && o.Type == a.Type {
			o := o
			add = &o
		}
	}
	if add == nil {
		return nil, Rejected(fmt.Errorf("a %s %s cannot have a %s %s added to it here", pk, pt, a.Kind, a.Type))
	}
	_, kids := yamlGet(parent, "children")
	if kids == nil || kids.Kind != yaml.SequenceNode || len(kids.Content) == 0 || kids.Style&yaml.FlowStyle != 0 {
		return nil, Rejected(errors.New("this layout's children are not written one to a block; add to them in the code view"))
	}
	last := kids.Content[len(kids.Content)-1]
	dash := strings.Repeat(" ", last.Column-3)
	block := []string{dash + "- " + a.Kind + ": " + a.Type}
	for _, name := range sortedKeys(add.Props) {
		block = append(block, dash+"  "+name+": "+scalarText(add.Props[name]))
	}
	at := yamlLastLine(last, lines)
	out := append([]string{}, lines[:at]...)
	out = append(out, block...)
	return joinLines(append(out, lines[at:]...)), nil
}

func removePageNode(src []byte, r PageNodeRemove) ([]byte, error) {
	if len(r.Path) == 0 {
		return nil, Rejected(errors.New("the page's own root cannot be taken out; it is the screen"))
	}
	parent, lines, err := nodeAtPath(src, r.Nav, r.Path[:len(r.Path)-1])
	if err != nil {
		return nil, err
	}
	_, kids := yamlGet(parent, "children")
	i := r.Path[len(r.Path)-1]
	if kids == nil || kids.Kind != yaml.SequenceNode || i < 0 || i >= len(kids.Content) {
		return nil, Rejected(fmt.Errorf("%s has no component at child %d of that place", r.Nav, i))
	}
	if kids.Style&yaml.FlowStyle != 0 {
		return nil, Rejected(errors.New("these components are written on one line; remove them in the code view"))
	}
	if len(kids.Content) == 1 {
		return nil, Rejected(errors.New("that is the only component of its place, and a place with nothing in it does not load; add the one that replaces it first, or remove the place"))
	}
	start := blockStart(kids.Content[i], lines)
	end := yamlLastLine(kids.Content[i], lines)
	if i+1 < len(kids.Content) {
		end = blockStart(kids.Content[i+1], lines) - 1
	}
	if start > end || end > len(lines) {
		return nil, errors.New("the component could not be found where the file says it is")
	}
	return joinLines(append(append([]string{}, lines[:start-1]...), lines[end:]...)), nil
}
