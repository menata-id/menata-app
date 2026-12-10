package installer

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"menata.app/internal/domain"
)

// PageAdd is a new screen of an Application: a navigation item whose page is one placeholder paragraph (route N5, mockup U05). Everything but the App is optional
// and is a key of the navigation item the loader already reads: Label is the name in the menu, Title the heading when it is not the name, Description the sentence
// under it, Icon one of domain.DeclarableIcons, VisibleTo the roles the Application declares, NotInMenu keeps it out of the menu (`in_menu: false`).
type PageAdd struct {
	App         string
	Label       string
	Title       string
	Description string
	Icon        string
	VisibleTo   []string
	NotInMenu   bool
}

// pageAddedText is the one paragraph a new page holds. A page with nothing in it does not load, so the page is born with this and the person takes it out once
// something else is there (a place never loses its last component).
const pageAddedText = "This page is empty. Add components to it from the builder."

// AddPage writes the screen after the last navigation item of the Application's own file and touches nothing else, then loads the Workspace again and puts the file
// back when it does not load. It answers the id it made: "nav_" and the name in lower-case words, with a number after it when that id is taken in the Workspace.
func AddPage(workspaceManifestPath string, a PageAdd) (string, error) {
	path, err := applicationFile(workspaceManifestPath, a.App)
	if err != nil {
		return "", err
	}
	src, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	taken, err := navigationIDs(workspaceManifestPath)
	if err != nil {
		return "", err
	}
	next, id, err := addPage(src, a, taken)
	if err != nil {
		return "", err
	}
	return id, writePageSource(workspaceManifestPath, path, next)
}

// PageAddVersion is a fingerprint of the file AddPage would change, so a draft made against one file is not applied to another.
func PageAddVersion(workspaceManifestPath, app string) (string, error) {
	path, err := applicationFile(workspaceManifestPath, app)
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

// applicationFiles are the Application files this Workspace owns (the ones under its own directory), by the path the manifest lists them at.
func applicationFiles(manifestPath string) (own []string, all []string, err error) {
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, nil, err
	}
	var doc struct {
		Applications []string `yaml:"applications"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, nil, err
	}
	dir := filepath.Dir(manifestPath)
	prefix := strings.TrimSuffix(filepath.Base(manifestPath), ".yaml") + "/"
	for _, rel := range doc.Applications {
		p := filepath.Join(dir, rel)
		all = append(all, p)
		if strings.HasPrefix(filepath.ToSlash(rel), prefix) {
			own = append(own, p)
		}
	}
	return own, all, nil
}

// applicationFile finds the one file of this Workspace's own that declares the Application.
func applicationFile(manifestPath, app string) (string, error) {
	own, _, err := applicationFiles(manifestPath)
	if err != nil {
		return "", err
	}
	for _, p := range own {
		b, err := os.ReadFile(p)
		if err != nil {
			return "", err
		}
		var root yaml.Node
		if yaml.Unmarshal(b, &root) != nil || len(root.Content) == 0 {
			continue
		}
		if _, v := yamlGet(root.Content[0], "id"); v != nil && v.Value == app {
			return p, nil
		}
	}
	return "", Rejected(fmt.Errorf("this Workspace has no application of its own named %s", app))
}

// navigationIDs are the ids every navigation item of the Workspace's Applications holds, which a new one must not repeat.
func navigationIDs(manifestPath string) (map[string]bool, error) {
	_, all, err := applicationFiles(manifestPath)
	if err != nil {
		return nil, err
	}
	taken := map[string]bool{}
	for _, p := range all {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		var root yaml.Node
		if yaml.Unmarshal(b, &root) != nil || len(root.Content) == 0 {
			continue
		}
		_, seq := yamlGet(root.Content[0], "navigation")
		if seq == nil {
			continue
		}
		for _, it := range seq.Content {
			if _, v := yamlGet(it, "id"); v != nil {
				taken[v.Value] = true
			}
		}
	}
	return taken, nil
}

var nonWord = regexp.MustCompile(`[^a-z0-9]+`)

// pageIDFor makes "nav_<words>" from a name and a number after it while the id is taken.
func pageIDFor(label string, taken map[string]bool) string {
	words := strings.Trim(nonWord.ReplaceAllString(strings.ToLower(label), "_"), "_")
	if words == "" {
		words = "page"
	}
	base := "nav_" + words
	id := base
	for n := 2; taken[id]; n++ {
		id = fmt.Sprintf("%s_%d", base, n)
	}
	return id
}

func oneLine(what, v string) error {
	if strings.ContainsAny(v, "\r\n\t") || len(v) > 200 {
		return Rejected(fmt.Errorf("%s is one line of words, up to 200 characters", what))
	}
	return nil
}

func addPage(src []byte, a PageAdd, taken map[string]bool) ([]byte, string, error) {
	if bytesHaveCR(src) {
		return nil, "", Rejected(errors.New("the file uses CRLF line ends, which this edit does not handle yet; use the code view"))
	}
	a.Label = strings.TrimSpace(a.Label)
	if a.Label == "" {
		return nil, "", Rejected(errors.New("a page needs a name, the one the menu shows"))
	}
	for what, v := range map[string]string{"the name": a.Label, "the title": a.Title, "the description": a.Description} {
		if err := oneLine(what, v); err != nil {
			return nil, "", err
		}
	}
	if a.Icon != "" && !domain.DeclarableIcons[a.Icon] {
		return nil, "", Rejected(fmt.Errorf("%q is not an icon the runtime draws", a.Icon))
	}
	var root yaml.Node
	if err := yaml.Unmarshal(src, &root); err != nil {
		return nil, "", err
	}
	if len(root.Content) == 0 {
		return nil, "", Rejected(errors.New("the file is empty"))
	}
	_, seq := yamlGet(root.Content[0], "navigation")
	if seq == nil || seq.Kind != yaml.SequenceNode || len(seq.Content) == 0 || seq.Style&yaml.FlowStyle != 0 {
		return nil, "", Rejected(errors.New("this application's menu is not written one item to a block; add the page in the code view"))
	}
	lines := strings.Split(string(src), "\n")
	last := seq.Content[len(seq.Content)-1]
	dash := strings.Repeat(" ", last.Column-3)
	id := pageIDFor(a.Label, taken)
	block := []string{dash + "- id: " + id, dash + "  label: " + scalarText(a.Label), dash + "  route: /pages/" + id}
	if a.Title != "" {
		block = append(block, dash+"  title: "+scalarText(a.Title))
	}
	if a.Description != "" {
		block = append(block, dash+"  description: "+scalarText(a.Description))
	}
	if a.Icon != "" {
		block = append(block, dash+"  icon: "+a.Icon)
	}
	if len(a.VisibleTo) > 0 {
		quoted := make([]string, len(a.VisibleTo))
		for i, r := range a.VisibleTo {
			quoted[i] = scalarText(r)
		}
		block = append(block, dash+"  visible_to: ["+strings.Join(quoted, ", ")+"]")
	}
	if a.NotInMenu {
		block = append(block, dash+"  in_menu: false")
	}
	block = append(block, dash+"  page:", dash+"    layout: stack", dash+"    gap: default", dash+"    children:", dash+"      - static: paragraph", dash+"        text: "+scalarText(pageAddedText))
	at := yamlLastLine(last, lines)
	out := append([]string{}, lines[:at]...)
	out = append(out, block...)
	return joinLines(append(out, lines[at:]...)), id, nil
}
