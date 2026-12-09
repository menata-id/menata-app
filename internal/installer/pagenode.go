package installer

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"menata.app/internal/metadata"
	"menata.app/internal/pageprops"
)

// PageNodeEdit is one property of one component of a screen's `page:` set to a value (route N4, P2). The node is addressed by the navigation item and
// the child indexes from the page's root, the address the builder's preview names it by; an empty Path is the root. An empty Value takes the property
// off the node, so it is the default again.
type PageNodeEdit struct {
	Nav   string
	Path  []int
	Key   string
	Value string
}

// EditPageNode writes the edit where the node is, in the Workspace's own copy of the Application's file, and touches nothing else: every other line,
// comment included, is byte-identical. What a node of that kind may carry, and the choices a closed property has, are the capability's
// (internal/pageprops), not a list of this package's; the Workspace must still load afterwards or the file is put back. It reports whether anything
// changed, and answers a RejectedError for an edit no page could hold.
func EditPageNode(workspaceManifestPath string, e PageNodeEdit) (changed bool, err error) {
	path, err := navigationFile(workspaceManifestPath, e.Nav)
	if err != nil {
		return false, err
	}
	src, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	next, err := editPageNode(src, e)
	if err != nil {
		return false, err
	}
	if next == nil {
		return false, nil
	}
	return true, writePageSource(workspaceManifestPath, path, next)
}

// writePageSource writes the file strictly and loads the Workspace again, and puts the file back when either fails.
func writePageSource(workspaceManifestPath, path string, next []byte) error {
	written := NewWriteSet()
	if err := written.Note(path); err != nil {
		return err
	}
	if err := WriteFileStrict[FullApplicationCheckDoc](path, next); err != nil {
		written.Rollback()
		return err
	}
	if _, err := metadata.LoadApplication(workspaceManifestPath); err != nil {
		written.Rollback()
		return Rejected(fmt.Errorf("the change was written but the Workspace does not load, so it has been put back: %w", err))
	}
	return nil
}

// navigationFile finds the one Application file of this Workspace's own that declares the navigation item.
func navigationFile(manifestPath, nav string) (string, error) {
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
	shared := false
	for _, rel := range doc.Applications {
		p := filepath.Join(dir, rel)
		b, err := os.ReadFile(p)
		if err != nil {
			return "", err
		}
		var root yaml.Node
		if yaml.Unmarshal(b, &root) != nil || navigationItem(&root, nav) == nil {
			continue
		}
		if !strings.HasPrefix(filepath.ToSlash(rel), own) {
			shared = true
			continue
		}
		hits = append(hits, p)
	}
	switch {
	case len(hits) == 1:
		return hits[0], nil
	case len(hits) > 1:
		return "", Rejected(fmt.Errorf("%s is declared by %d files of this Workspace", nav, len(hits)))
	case shared:
		return "", Rejected(fmt.Errorf("%s lives in a file every Workspace shares; it is not this Workspace's to change", nav))
	}
	return "", Rejected(fmt.Errorf("this Workspace has no screen named %s", nav))
}

// navigationItem is the mapping of the `navigation:` item with this id.
func navigationItem(n *yaml.Node, id string) *yaml.Node {
	if n.Kind == yaml.DocumentNode && len(n.Content) > 0 {
		return navigationItem(n.Content[0], id)
	}
	_, seq := yamlGet(n, "navigation")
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

// editPageNode is the edit on the file's text: nil when the node already says it.
func editPageNode(src []byte, e PageNodeEdit) ([]byte, error) {
	if strings.ContainsAny(e.Value, "\r\n") {
		return nil, Rejected(errors.New("a property is one line of words"))
	}
	var root yaml.Node
	if err := yaml.Unmarshal(src, &root); err != nil {
		return nil, err
	}
	if bytesHaveCR(src) {
		return nil, Rejected(errors.New("the file uses CRLF line ends, which this edit does not handle yet; use the code view"))
	}
	item := navigationItem(&root, e.Nav)
	if item == nil {
		return nil, Rejected(fmt.Errorf("this Workspace has no screen named %s", e.Nav))
	}
	_, node := yamlGet(item, "page")
	if node == nil || node.Kind != yaml.MappingNode {
		return nil, Rejected(fmt.Errorf("%s is drawn by code, not by a page: block, so it has no components to change here", e.Nav))
	}
	for _, i := range e.Path {
		_, kids := yamlGet(node, "children")
		if kids == nil || kids.Kind != yaml.SequenceNode || i < 0 || i >= len(kids.Content) {
			return nil, Rejected(fmt.Errorf("%s has no component at child %d of that place", e.Nav, i))
		}
		node = kids.Content[i]
	}
	if node.Kind != yaml.MappingNode || node.Style&yaml.FlowStyle != 0 {
		return nil, Rejected(errors.New("that component is written on one line; change it in the code view"))
	}
	var kind, typ string
	var disc *yaml.Node
	for _, k := range []string{"layout", "static", "component"} {
		if kn, v := yamlGet(node, k); kn != nil {
			kind, typ, disc = k, v.Value, kn
		}
	}
	if disc == nil {
		return nil, Rejected(errors.New("that is not a component"))
	}
	var spec *pageprops.Spec
	for _, s := range pageprops.For(kind, typ) {
		if s.Name == e.Key {
			s := s
			spec = &s
		}
	}
	if spec == nil {
		return nil, Rejected(fmt.Errorf("a %s %s has no property %q", kind, typ, e.Key))
	}
	if err := checkValue(*spec, e.Value); err != nil {
		return nil, Rejected(fmt.Errorf("%s of a %s %s: %w", e.Key, kind, typ, err))
	}
	lines := strings.Split(string(src), "\n")
	kn, v := yamlGet(node, e.Key)
	switch {
	case v == nil && e.Value == "":
		return nil, nil
	case v == nil:
		// A new property goes on the line after the one that names the component's type, at the same indent.
		at := disc.Line
		indent := strings.Repeat(" ", disc.Column-1)
		out := append([]string{}, lines[:at]...)
		out = append(out, indent+e.Key+": "+scalarText(e.Value))
		return joinLines(append(out, lines[at:]...)), nil
	case v.Kind != yaml.ScalarNode || v.Style != 0 || v.Line != yamlLastLine(v, lines):
		return nil, Rejected(fmt.Errorf("%s is not a plain value on one line; change it in the code view", e.Key))
	case v.Value == e.Value:
		return nil, nil
	case e.Value == "":
		line := strings.TrimSpace(lines[kn.Line-1])
		if !strings.HasPrefix(line, e.Key+":") {
			return nil, Rejected(fmt.Errorf("%s shares its line with another property; change it in the code view", e.Key))
		}
		return joinLines(append(append([]string{}, lines[:kn.Line-1]...), lines[kn.Line:]...)), nil
	}
	rs := []rune(lines[v.Line-1])
	at, n := v.Column-1, len([]rune(v.Value))
	if at < 0 || at+n > len(rs) || string(rs[at:at+n]) != v.Value {
		return nil, errors.New("the value could not be found where the file says it is")
	}
	lines[v.Line-1] = string(rs[:at]) + scalarText(e.Value) + string(rs[at+n:])
	return joinLines(lines), nil
}

// checkValue holds a value to what the capability says the property takes.
func checkValue(s pageprops.Spec, value string) error {
	switch s.Control {
	case pageprops.Choice:
		if value != "" && !contains(s.Choices, value) {
			return fmt.Errorf("%q is not one of %s", value, strings.Join(s.Choices, ", "))
		}
	case pageprops.Toggle:
		if value != "" && value != "true" && value != "false" {
			return fmt.Errorf("%q is not true or false", value)
		}
	}
	return nil
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// PageNodeEditVersion is a fingerprint of the file the edit would change, so a draft made against one file is not applied to another.
func PageNodeEditVersion(workspaceManifestPath string, e PageNodeEdit) (string, error) {
	path, err := navigationFile(workspaceManifestPath, e.Nav)
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(append([]byte(filepath.Base(path)+"\x00"), b...))
	return hex.EncodeToString(sum[:])[:16], nil
}
