package installer

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// PageNodeMove is one component of a screen's `page:` moved one place among its siblings (route N4, P3): By is -1 for up and 1 for down. The component is addressed as a
// PageNodeEdit's is, by the navigation item and the child indexes from the page's root; the root has no siblings.
type PageNodeMove struct {
	Nav  string
	Path []int
	By   int
}

// MovePageNode swaps the component with the sibling beside it, in the Workspace's own copy of the Application's file. Each component moves as the block of lines it is written
// in, with the comment above it, and every other line is byte-identical; the Workspace must still load afterwards or the file is put back. It reports whether anything
// changed, and answers a RejectedError for a move no page could hold.
func MovePageNode(workspaceManifestPath string, m PageNodeMove) (changed bool, err error) {
	path, err := navigationFile(workspaceManifestPath, m.Nav)
	if err != nil {
		return false, err
	}
	src, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	next, err := movePageNode(src, m)
	if err != nil {
		return false, err
	}
	return true, writePageSource(workspaceManifestPath, path, next)
}

// movePageNode is the move on the file's text.
func movePageNode(src []byte, m PageNodeMove) ([]byte, error) {
	if m.By != -1 && m.By != 1 {
		return nil, Rejected(errors.New("a component moves one place, up or down"))
	}
	if len(m.Path) == 0 {
		return nil, Rejected(errors.New("the page's own root has no siblings to move among"))
	}
	if bytesHaveCR(src) {
		return nil, Rejected(errors.New("the file uses CRLF line ends, which this edit does not handle yet; use the code view"))
	}
	var root yaml.Node
	if err := yaml.Unmarshal(src, &root); err != nil {
		return nil, err
	}
	item := navigationItem(&root, m.Nav)
	if item == nil {
		return nil, Rejected(fmt.Errorf("this Workspace has no screen named %s", m.Nav))
	}
	_, node := yamlGet(item, "page")
	if node == nil || node.Kind != yaml.MappingNode {
		return nil, Rejected(fmt.Errorf("%s is drawn by code, not by a page: block, so it has no components to move here", m.Nav))
	}
	var kids *yaml.Node
	for _, i := range m.Path {
		_, kids = yamlGet(node, "children")
		if kids == nil || kids.Kind != yaml.SequenceNode || i < 0 || i >= len(kids.Content) {
			return nil, Rejected(fmt.Errorf("%s has no component at child %d of that place", m.Nav, i))
		}
		node = kids.Content[i]
	}
	if kids.Style&yaml.FlowStyle != 0 {
		return nil, Rejected(errors.New("these components are written on one line; move them in the code view"))
	}
	at := m.Path[len(m.Path)-1]
	to := at + m.By
	if to < 0 || to >= len(kids.Content) {
		if m.By < 0 {
			return nil, Rejected(errors.New("that component is already the first of its place"))
		}
		return nil, Rejected(errors.New("that component is already the last of its place"))
	}
	a, b := min(at, to), max(at, to)
	lines := strings.Split(string(src), "\n")
	startA := blockStart(kids.Content[a], lines)
	startB := blockStart(kids.Content[b], lines)
	endB := yamlLastLine(kids.Content[b], lines)
	if b+1 < len(kids.Content) {
		endB = blockStart(kids.Content[b+1], lines) - 1
	}
	if startA >= startB || startB > endB {
		return nil, errors.New("the components could not be found where the file says they are")
	}
	blockA := lines[startA-1 : startB-1]
	blockB := lines[startB-1 : endB]
	out := append([]string{}, lines[:startA-1]...)
	out = append(out, blockB...)
	out = append(out, blockA...)
	out = append(out, lines[endB:]...)
	return joinLines(out), nil
}

// blockStart is the first line of a component of a `children:` list: the line of the `- ` that opens it, or the first of the comment lines directly above it, which are
// the component's own.
func blockStart(n *yaml.Node, lines []string) int {
	start := n.Line
	if n.HeadComment != "" {
		for left := strings.Count(n.HeadComment, "\n") + 1; left > 0 && start > 1 && strings.HasPrefix(strings.TrimSpace(lines[start-2]), "#"); left-- {
			start--
		}
	}
	return start
}

// PageNodeMoveVersion is a fingerprint of the file the move would change, so a draft made against one file is not applied to another.
func PageNodeMoveVersion(workspaceManifestPath string, m PageNodeMove) (string, error) {
	return PageNodeEditVersion(workspaceManifestPath, PageNodeEdit{Nav: m.Nav})
}
