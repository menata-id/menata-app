package builder

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"menata.app/internal/aiassist"
	"menata.app/internal/installer"
)

// ListEditOp is what an edit_list_text operation carries: the list's navigation item, the edit, the state of the files the edit would change when it was staged (Base,
// from installer.ListEditVersion: a hand edit of those files makes the operation stale even though the Application's model is the same), and the edit in words for the
// draft bar.
type ListEditOp struct {
	Item    string             `json:"item"`
	Edit    installer.ListEdit `json:"edit"`
	Base    string             `json:"base"`
	Summary string             `json:"summary"`
}

// NewEditListText makes the operation for a list edit against the installation as it is now.
func NewEditListText(workspaceManifestPath, item string, e installer.ListEdit, summary string) (Op, error) {
	base, err := installer.ListEditVersion(workspaceManifestPath, e)
	if err != nil {
		return Op{}, err
	}
	return Op{Kind: OpEditListText, Item: item, ListEdit: &ListEditOp{Item: item, Edit: e, Base: base, Summary: summary}}, nil
}

// splitOps separates the operations that change the model from the text edits, each in the order given.
// PageNodeOp is what an edit_page_node operation carries: the edit, the fingerprint of the file it was made against (a draft made against an older file is stale) and
// the words the review shows.
type PageNodeOp struct {
	Edit    installer.PageNodeEdit `json:"edit"`
	Base    string                 `json:"base"`
	Summary string                 `json:"summary"`
}

// NewEditPageNode is the operation that sets one property of one component of a page, made against the file as it is now.
func NewEditPageNode(workspaceManifestPath string, e installer.PageNodeEdit, summary string) (Op, error) {
	base, err := installer.PageNodeEditVersion(workspaceManifestPath, e)
	if err != nil {
		return Op{}, err
	}
	return Op{Kind: OpEditPageNode, Item: e.Nav, PageNode: &PageNodeOp{Edit: e, Base: base, Summary: summary}}, nil
}

// PageShapeOp is what a move_page_node, add_page_node or remove_page_node operation carries: the one change it makes, the fingerprint of the file it was made against and the
// words the review shows. A change of the page's shape moves the places its components are addressed by, so a draft holds one such change to a screen (checkTextEdits).
type PageShapeOp struct {
	Move    *installer.PageNodeMove   `json:"move,omitempty"`
	Add     *installer.PageNodeAdd    `json:"add,omitempty"`
	Remove  *installer.PageNodeRemove `json:"remove,omitempty"`
	Base    string                    `json:"base"`
	Summary string                    `json:"summary"`
}

// nav is the screen the change is to.
func (p PageShapeOp) nav() string {
	switch {
	case p.Move != nil:
		return p.Move.Nav
	case p.Add != nil:
		return p.Add.Nav
	case p.Remove != nil:
		return p.Remove.Nav
	}
	return ""
}

func newPageShape(kind, workspaceManifestPath string, shape PageShapeOp, summary string) (Op, error) {
	base, err := installer.PageNodeEditVersion(workspaceManifestPath, installer.PageNodeEdit{Nav: shape.nav()})
	if err != nil {
		return Op{}, err
	}
	shape.Base, shape.Summary = base, summary
	return Op{Kind: kind, Item: shape.nav(), PageShape: &shape}, nil
}

// NewMovePageNode is the operation that moves one component of a page one place among its siblings, made against the file as it is now.
func NewMovePageNode(workspaceManifestPath string, m installer.PageNodeMove, summary string) (Op, error) {
	return newPageShape(OpMovePageNode, workspaceManifestPath, PageShapeOp{Move: &m}, summary)
}

// NewAddPageNode is the operation that adds a component at the end of a layout of a page.
func NewAddPageNode(workspaceManifestPath string, a installer.PageNodeAdd, summary string) (Op, error) {
	return newPageShape(OpAddPageNode, workspaceManifestPath, PageShapeOp{Add: &a}, summary)
}

// NewRemovePageNode is the operation that takes one component out of a page.
func NewRemovePageNode(workspaceManifestPath string, r installer.PageNodeRemove, summary string) (Op, error) {
	return newPageShape(OpRemovePageNode, workspaceManifestPath, PageShapeOp{Remove: &r}, summary)
}

// PageAddOp is what an add_page operation carries: the screen, the fingerprint of the Application's file it was made against and the words the review shows.
type PageAddOp struct {
	Add     installer.PageAdd `json:"add"`
	Base    string            `json:"base"`
	Summary string            `json:"summary"`
}

// NewAddPage is the operation that adds a screen to an Application, made against its file as it is now.
func NewAddPage(workspaceManifestPath string, a installer.PageAdd, summary string) (Op, error) {
	base, err := installer.PageAddVersion(workspaceManifestPath, a.App)
	if err != nil {
		return Op{}, err
	}
	return Op{Kind: OpAddPage, Item: a.Label, PageAdd: &PageAddOp{Add: a, Base: base, Summary: summary}}, nil
}

// MenuGroupOp is what a set_menu_group operation carries: the group of one menu item, the fingerprint of the file it was made against and the words the review shows.
type MenuGroupOp struct {
	Edit    installer.NavGroupEdit `json:"edit"`
	Base    string                 `json:"base"`
	Summary string                 `json:"summary"`
}

// NewSetMenuGroup is the operation that puts a menu item in a group, or out of every group when the group is empty, made against the file as it is now.
func NewSetMenuGroup(workspaceManifestPath string, e installer.NavGroupEdit, summary string) (Op, error) {
	base, err := installer.PageNodeEditVersion(workspaceManifestPath, installer.PageNodeEdit{Nav: e.Nav})
	if err != nil {
		return Op{}, err
	}
	return Op{Kind: OpSetMenuGroup, Item: e.Nav, MenuGroup: &MenuGroupOp{Edit: e, Base: base, Summary: summary}}, nil
}

func splitOps(ops []Op) (model, text []Op) {
	for _, op := range ops {
		if op.Kind == OpEditListText || op.Kind == OpEditPageNode || op.Kind == OpAddPage || op.Kind == OpSetMenuGroup || isPageShape(op.Kind) {
			text = append(text, op)
		} else {
			model = append(model, op)
		}
	}
	return model, text
}

// carryOut writes one text operation against the Workspace at manifest and answers the words that say what it did.
func carryOut(manifest string, op Op) (string, error) {
	if isPageShape(op.Kind) {
		var err error
		switch {
		case op.PageShape.Move != nil:
			_, err = installer.MovePageNode(manifest, *op.PageShape.Move)
		case op.PageShape.Add != nil:
			_, err = installer.AddPageNode(manifest, *op.PageShape.Add)
		case op.PageShape.Remove != nil:
			_, err = installer.RemovePageNode(manifest, *op.PageShape.Remove)
		}
		return op.PageShape.Summary, err
	}
	if op.Kind == OpSetMenuGroup {
		_, err := installer.EditNavGroup(manifest, op.MenuGroup.Edit)
		return op.MenuGroup.Summary, err
	}
	if op.Kind == OpAddPage {
		_, err := installer.AddPage(manifest, op.PageAdd.Add)
		return op.PageAdd.Summary, err
	}
	if op.Kind == OpEditPageNode {
		_, err := installer.EditPageNode(manifest, op.PageNode.Edit)
		return op.PageNode.Summary, err
	}
	_, err := installer.EditList(manifest, op.ListEdit.Edit)
	return op.ListEdit.Summary, err
}

func hasModelOps(ops []Op) bool { m, _ := splitOps(ops); return len(m) > 0 }

// HasTextEdits says whether ops hold an edit of a list written as text, which the model does not show: changes that leave the model as it is installed are not then an
// empty draft.
func HasTextEdits(ops []Op) bool { _, t := splitOps(ops); return len(t) > 0 }

// checkTextEdits refuses what a draft cannot carry out as asked: an edit with nothing in it, one list changed twice or both ways in one draft (the second would be read
// against positions the first has moved), and an edit whose files are no longer what they were when it was staged.
func checkTextEdits(workspaceManifestPath string, model, text []Op) error {
	seen := map[string]bool{}
	moved := map[string]bool{}
	for _, op := range text {
		if isPageShape(op.Kind) {
			p := op.PageShape
			if p == nil || p.nav() == "" {
				return installer.Rejected(errors.New("a change of a page's shape carries no change"))
			}
			if moved[p.nav()] {
				return installer.Rejected(fmt.Errorf("this draft already changes the shape of %s (a component moved, added or removed): publish or discard that change first", p.nav()))
			}
			moved[p.nav()] = true
			now, err := installer.PageNodeEditVersion(workspaceManifestPath, installer.PageNodeEdit{Nav: p.nav()})
			if err != nil {
				return err
			}
			if now != p.Base {
				return ErrStale
			}
			continue
		}
		if op.Kind == OpSetMenuGroup {
			if op.MenuGroup == nil {
				return installer.Rejected(errors.New("a group change carries no group"))
			}
			id := "group/" + op.MenuGroup.Edit.Nav
			if seen[id] {
				return installer.Rejected(fmt.Errorf("this draft already changes the group of %s: publish or discard that change first", op.MenuGroup.Edit.Nav))
			}
			seen[id] = true
			now, err := installer.PageNodeEditVersion(workspaceManifestPath, installer.PageNodeEdit{Nav: op.MenuGroup.Edit.Nav})
			if err != nil {
				return err
			}
			if now != op.MenuGroup.Base {
				return ErrStale
			}
			continue
		}
		if op.Kind == OpAddPage {
			if op.PageAdd == nil {
				return installer.Rejected(errors.New("a new page carries no page"))
			}
			id := "page/" + op.PageAdd.Add.App + "/" + strings.ToLower(strings.TrimSpace(op.PageAdd.Add.Label))
			if seen[id] {
				return installer.Rejected(fmt.Errorf("this draft already adds a page named %q: publish or discard it first", op.PageAdd.Add.Label))
			}
			seen[id] = true
			now, err := installer.PageAddVersion(workspaceManifestPath, op.PageAdd.Add.App)
			if err != nil {
				return err
			}
			if now != op.PageAdd.Base {
				return ErrStale
			}
			continue
		}
		if op.Kind == OpEditPageNode {
			if moved[op.PageNode.Edit.Nav] {
				// A move changes the places its siblings are addressed by, and a later edit was addressed before it.
				return installer.Rejected(fmt.Errorf("this draft already changes the shape of %s, so the places in it have changed: publish or discard that change first", op.PageNode.Edit.Nav))
			}
			if op.PageNode == nil {
				return installer.Rejected(errors.New("a page edit carries no edit"))
			}
			e := op.PageNode.Edit
			id := fmt.Sprint(e.Nav, "/", e.Path, "/", e.Key)
			if seen[id] {
				return installer.Rejected(fmt.Errorf("this draft already changes %s of that component: publish or discard that change first", e.Key))
			}
			seen[id] = true
			now, err := installer.PageNodeEditVersion(workspaceManifestPath, e)
			if err != nil {
				return err
			}
			if now != op.PageNode.Base {
				return ErrStale
			}
			continue
		}
		if op.ListEdit == nil {
			return installer.Rejected(errors.New("a list edit carries no edit"))
		}
		if seen[op.ListEdit.Item] {
			return installer.Rejected(fmt.Errorf("this draft already changes the list %q: publish or discard that change first", op.ListEdit.Item))
		}
		seen[op.ListEdit.Item] = true
		for _, m := range model {
			if m.Item == op.ListEdit.Item {
				return installer.Rejected(fmt.Errorf("this draft changes the list %q in two ways at once: publish or discard one first", op.ListEdit.Item))
			}
		}
		now, err := installer.ListEditVersion(workspaceManifestPath, op.ListEdit.Edit)
		if err != nil {
			return err
		}
		if now != op.ListEdit.Base {
			return ErrStale
		}
	}
	return nil
}

// reviewWithTextEdits is Review for a draft that holds text edits: the model operations are reviewed as ever, and the text edits are carried out, in order, on a staged
// copy of the Workspace that already has the model change written, so each is judged against what the draft would leave and the loader has the last word. Nothing live is
// written.
func reviewWithTextEdits(workspaceManifestPath, appID string, model, text []Op) (Plan, error) {
	if err := checkTextEdits(workspaceManifestPath, model, text); err != nil {
		return Plan{}, err
	}
	var out Plan
	var err error
	if len(model) > 0 {
		if out, err = reviewModel(workspaceManifestPath, appID, model); err != nil {
			return out, err
		}
	} else if out.Version, err = Version(workspaceManifestPath); err != nil {
		return Plan{}, err
	}
	staged, cleanup, err := installer.StageWorkspace(workspaceManifestPath)
	if err != nil {
		return out, err
	}
	defer cleanup()
	if len(model) > 0 {
		change := out.Change
		for _, it := range out.Plan.Items {
			if it.Confirm != "" {
				change.ConfirmedRemovals = append(change.ConfirmedRemovals, it.Confirm) // previewed as if confirmed, as aiassist.Preview does
			}
		}
		if _, err := aiassist.Write(staged, change, aiassist.FileMachineResolver{WorkspaceManifestPath: staged}); err != nil {
			return out, err
		}
	}
	for _, op := range text {
		what, err := carryOut(staged, op)
		if err != nil {
			return out, err
		}
		out.Plan.Items = append(out.Plan.Items, aiassist.PlanItem{Op: "change", What: what})
	}
	return out, nil
}

// commitWithTextEdits writes a draft that holds text edits: the model change first, then each edit, all or none. Reviewed first (so a stale edit or one the loader would
// refuse writes nothing); if a write fails after another has been made, every file goes back as it was.
func commitWithTextEdits(workspaceManifestPath string, plan Plan, ops []Op, confirmed []string) error {
	model, text := splitOps(ops)
	restore, err := captureInstallation(workspaceManifestPath)
	if err != nil {
		return err
	}
	if len(model) > 0 {
		plan.Change.ConfirmedRemovals = confirmed
		if _, err := aiassist.Write(workspaceManifestPath, plan.Change, aiassist.FileMachineResolver{WorkspaceManifestPath: workspaceManifestPath}); err != nil {
			return errors.Join(err, restore())
		}
	}
	for _, op := range text {
		if _, err := carryOut(workspaceManifestPath, op); err != nil {
			return errors.Join(err, restore())
		}
	}
	return nil
}

// captureInstallation reads the Workspace's manifest and every file under its own directory, and answers a function that puts them back: files it holds are written as
// they were and files made since are removed.
func captureInstallation(workspaceManifestPath string) (restore func() error, err error) {
	own := strings.TrimSuffix(workspaceManifestPath, filepath.Ext(workspaceManifestPath))
	held := map[string][]byte{}
	read := func(p string) error {
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		held[p] = b
		return nil
	}
	if err := read(workspaceManifestPath); err != nil {
		return nil, err
	}
	walk := func(fn func(p string) error) error {
		return filepath.WalkDir(own, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				if os.IsNotExist(err) {
					return nil
				}
				return err
			}
			if d.IsDir() || !d.Type().IsRegular() {
				return nil
			}
			return fn(p)
		})
	}
	if err := walk(read); err != nil {
		return nil, err
	}
	return func() error {
		var errs []error
		paths := make([]string, 0, len(held))
		for p := range held {
			paths = append(paths, p)
		}
		slices.Sort(paths)
		for _, p := range paths {
			if cur, err := os.ReadFile(p); err == nil && string(cur) == string(held[p]) {
				continue
			}
			errs = append(errs, os.WriteFile(p, held[p], 0o644))
		}
		errs = append(errs, walk(func(p string) error {
			if _, ok := held[p]; !ok {
				return os.Remove(p)
			}
			return nil
		}))
		return errors.Join(errs...)
	}, nil
}

// StaleTextEdits says whether a text edit among ops is no longer what its files say (ErrStale), asking nothing else of them and writing nothing: a caller that takes a
// snapshot before it writes asks this first, so a draft that is going to be refused leaves nothing behind.
func StaleTextEdits(workspaceManifestPath string, ops []Op) error {
	model, text := splitOps(ops)
	return checkTextEdits(workspaceManifestPath, model, text)
}

func isPageShape(kind string) bool {
	return kind == OpMovePageNode || kind == OpAddPageNode || kind == OpRemovePageNode
}
