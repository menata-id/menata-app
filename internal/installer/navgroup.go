package installer

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// NavGroupEdit sets the group a menu item sits under: the label of the submenu the top bar draws it in (`group:` of a navigation item, route N6). An empty Group takes the key off,
// so the item is in no group and draws at the top level.
type NavGroupEdit struct {
	Nav   string
	Group string
}

// EditNavGroup writes the group on the item in the Workspace's own copy of the Application's file and touches nothing else; the Workspace must still load afterwards or the file is
// put back. It reports whether anything changed.
func EditNavGroup(workspaceManifestPath string, e NavGroupEdit) (bool, error) {
	path, err := navigationFile(workspaceManifestPath, e.Nav)
	if err != nil {
		return false, err
	}
	src, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	next, err := editNavGroup(src, e)
	if err != nil {
		return false, err
	}
	if next == nil {
		return false, nil
	}
	return true, writePageSource(workspaceManifestPath, path, next)
}

func editNavGroup(src []byte, e NavGroupEdit) ([]byte, error) {
	e.Group = strings.TrimSpace(e.Group)
	if strings.ContainsAny(e.Group, "\r\n\t") || len(e.Group) > 60 {
		return nil, Rejected(errors.New("a group is named in one line of words, up to 60 characters"))
	}
	if bytesHaveCR(src) {
		return nil, Rejected(errors.New("the file uses CRLF line ends, which this edit does not handle yet; use the code view"))
	}
	var root yaml.Node
	if err := yaml.Unmarshal(src, &root); err != nil {
		return nil, err
	}
	item := navigationItem(&root, e.Nav)
	if item == nil {
		return nil, Rejected(fmt.Errorf("this Workspace has no menu item named %s", e.Nav))
	}
	if item.Style&yaml.FlowStyle != 0 {
		return nil, Rejected(errors.New("that menu item is written on one line; change it in the code view"))
	}
	lines := strings.Split(string(src), "\n")
	kn, v := yamlGet(item, "group")
	switch {
	case v == nil && e.Group == "":
		return nil, nil
	case v == nil:
		idKey, _ := yamlGet(item, "id")
		at := idKey.Line
		out := append([]string{}, lines[:at]...)
		out = append(out, strings.Repeat(" ", idKey.Column-1)+"group: "+scalarText(e.Group))
		return joinLines(append(out, lines[at:]...)), nil
	case v.Kind != yaml.ScalarNode || v.Line != kn.Line:
		return nil, Rejected(errors.New("the group is not a plain value on one line; change it in the code view"))
	case v.Value == e.Group:
		return nil, nil
	case e.Group == "":
		if !strings.HasPrefix(strings.TrimSpace(lines[kn.Line-1]), "group:") {
			return nil, Rejected(errors.New("the group shares its line with another key; change it in the code view"))
		}
		return joinLines(append(append([]string{}, lines[:kn.Line-1]...), lines[kn.Line:]...)), nil
	}
	if !strings.HasPrefix(strings.TrimSpace(lines[kn.Line-1]), "group:") {
		return nil, Rejected(errors.New("the group shares its line with another key; change it in the code view"))
	}
	indent := strings.Repeat(" ", kn.Column-1)
	lines[kn.Line-1] = indent + "group: " + scalarText(e.Group)
	return joinLines(lines), nil
}
