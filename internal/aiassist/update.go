package aiassist

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"menata.app/internal/installer"
	"menata.app/internal/metadata"
)

// writeUpdate applies an update_application change: it reloads the Workspace from the files it is
// about to edit, recomputes the plan against them (a plan computed at review time may be stale),
// refuses if the plan does, and then edits only the keys the generated shape names. Files are edited
// as yaml.Node documents, which keep comments, list styles and every key this package does not know
// -- that is what preserves the blocks the model never saw.
func writeUpdate(written *installer.WriteSet, workspaceManifestPath string, change GeneratedChange, resolve MachineFileResolver) error {
	loaded, err := metadata.LoadApplication(workspaceManifestPath)
	if err != nil {
		return fmt.Errorf("load workspace before updating: %w", err)
	}
	existing := ExistingStateFrom(loaded.Workspace)
	cur, ok := existing.Applications[change.TargetAppID]
	if !ok || change.Application == nil {
		return installer.Rejected(fmt.Errorf("application %q is not installed in this workspace", change.TargetAppID))
	}
	current := DescribeApplication(change.TargetAppID, cur)
	desired := *change.Application
	if plan := PlanUpdate(current, desired); len(plan.Refusals) > 0 {
		return installer.Rejected(fmt.Errorf("the update is refused: %s", strings.Join(Messages(plan.Refusals), "; ")))
	} else if open := plan.Unconfirmed(change.ConfirmedRemovals); len(open) > 0 {
		return installer.Rejected(fmt.Errorf("removals not confirmed: %s", strings.Join(open, ", ")))
	}

	workspaceDir := filepath.Dir(workspaceManifestPath)
	ownDir, err := installer.WorkspaceOwnDir(workspaceManifestPath)
	if err != nil {
		return err
	}
	appRel, err := resolveApplicationFile(workspaceManifestPath, change.TargetAppID)
	if err != nil {
		return err
	}
	appPath := filepath.Join(workspaceDir, appRel)
	app, err := readYAMLDoc(appPath)
	if err != nil {
		return err
	}

	setOrDelete(app, "name", desired.Name, current.Name)
	setOrDelete(app, "description", desired.Description, current.Description)
	setOrDelete(app, "icon", desired.Icon, current.Icon)
	setOrDelete(app, "color", desired.Color, current.Color)
	for _, r := range desired.Roles {
		if !slices.Contains(current.Roles, r) {
			appendScalar(ensureSeq(app, "roles"), r)
		}
	}

	currentMachines := map[string]GeneratedMachine{}
	for _, m := range current.Machines {
		currentMachines[m.ID] = m
	}
	manifest, err := os.ReadFile(workspaceManifestPath)
	if err != nil {
		return fmt.Errorf("read workspace manifest: %w", err)
	}
	manifestChanged := false
	currentNav := map[string]bool{}
	for _, n := range current.Navigation {
		currentNav[n.ID] = true
	}
	desired.Navigation = expandMenu(desired.Navigation)
	navIDs := assignNavIDs(desired.ID, desired.Navigation, currentNav, existing.NavIDs, false)
	lists := listedItems(desired.Navigation, navIDs, currentNav)
	// A list that already exists and was changed is written again from the list as it should be: its page and its Datasets are replaced, nothing else of the
	// entry or its Machine is touched.
	currentLists := map[string]*GeneratedList{}
	for _, n := range current.Navigation {
		currentLists[n.ID] = n.List
	}
	relisted := map[string]listed{}
	for i, n := range desired.Navigation {
		if old, ok := currentLists[navIDs[i]]; ok && old != nil && n.List != nil && !sameList(old, n.List) {
			l := listed{NavID: navIDs[i], DatasetID: listDatasetID(navIDs[i]), Item: n}
			relisted[navIDs[i]] = l
			lists = append(lists, l)
		}
	}
	add := map[string]bool{}
	for _, m := range desired.Machines {
		if _, exists := currentMachines[m.ID]; !exists {
			add[m.ID] = true
		}
	}
	pages := planRecordPages(&desired, add, desired.Navigation, navIDs, existing.NavIDs)
	for _, m := range desired.Machines {
		old, exists := currentMachines[m.ID]
		// A record page is asked of an added machine only: on an installed one the answer changes nothing.
		if exists {
			m.RecordPage = old.RecordPage
		}
		if !exists {
			path := filepath.Join(ownDir, strings.TrimPrefix(m.ID, "mch_")+".yaml")
			if err := installer.RefuseIfExists(path, "machine "+m.ID); err != nil {
				return installer.Rejected(err)
			}
			if err := written.Note(path); err != nil {
				return err
			}
			doc := machineDocFor(m)
			doc.Datasets = append(doc.Datasets, pages.datasets[m.ID]...)
			for _, l := range lists {
				if l.Item.MachineID == m.ID {
					doc.Datasets = append(doc.Datasets, datasetsFor(l, m)...)
				}
			}
			if err := installer.WriteYAMLStrict(path, doc); err != nil {
				return fmt.Errorf("write machine %s: %w", m.ID, err)
			}
			rel, err := filepath.Rel(workspaceDir, path)
			if err != nil {
				return err
			}
			if manifest, err = installer.AppendBlockListItem(manifest, "machines:", toSlash(rel)); err != nil {
				return fmt.Errorf("append machine to workspace manifest: %w", err)
			}
			manifestChanged = true
			appendScalar(ensureSeq(app, "machines"), m.ID)
			continue
		}
		if reflect.DeepEqual(old, m) && !hasList(lists, m.ID) {
			continue
		}
		if err := updateMachineFile(written, workspaceDir, resolve, old, m, listsOn(lists, m.ID), relisted); err != nil {
			return err
		}
	}

	if err := rebuildMenu(ensureSeq(app, "navigation"), desired, navIDs, lists, relisted); err != nil {
		return installer.Rejected(err)
	}
	for _, item := range pages.nav {
		if err := appendEncoded(ensureSeq(app, "navigation"), item); err != nil {
			return err
		}
	}

	if err := writeYAMLDoc[installer.FullApplicationCheckDoc](written, appPath, app); err != nil {
		return err
	}
	if manifestChanged {
		if err := written.Note(workspaceManifestPath); err != nil {
			return err
		}
		if err := installer.WriteFileStrict[installer.WorkspaceManifestCheckDoc](workspaceManifestPath, manifest); err != nil {
			return fmt.Errorf("write workspace manifest: %w", err)
		}
	}
	return nil
}

// updateMachineFile edits one installed Machine's file toward its desired state. PlanUpdate has
// already refused every removal and retyping, so only additions and the permitted changes remain.
func updateMachineFile(written *installer.WriteSet, workspaceDir string, resolve MachineFileResolver, old, m GeneratedMachine, newLists []listed, relisted map[string]listed) error {
	rel, err := resolve.MachineFile(m.ID)
	if err != nil {
		return fmt.Errorf("resolve file for machine %s: %w", m.ID, err)
	}
	path := filepath.Join(workspaceDir, rel)
	doc, err := readYAMLDoc(path)
	if err != nil {
		return err
	}
	setOrDelete(doc, "name", m.Name, old.Name)

	oldFields := map[string]GeneratedField{}
	for _, f := range old.Fields {
		oldFields[f.ID] = f
	}
	fields := ensureSeq(doc, "fields")
	for _, f := range m.Fields {
		of, exists := oldFields[f.ID]
		if !exists {
			if err := appendEncoded(fields, machineDocFor(GeneratedMachine{Fields: []GeneratedField{f}}).Fields[0]); err != nil {
				return err
			}
			continue
		}
		node := navItemByID(fields, f.ID)
		if node == nil {
			return fmt.Errorf("field %s is not declared in %s", f.ID, rel)
		}
		setOrDelete(node, "name", f.Name, of.Name)
		if f.Required != of.Required {
			setBool(node, "required", f.Required)
		}
		for _, o := range f.Options {
			if !slices.Contains(of.Options, o) {
				appendScalar(ensureSeq(node, "options"), o)
			}
		}
		if f.Default != of.Default {
			setOrDelete(node, "default", f.Default, of.Default)
		}
		if !sameShowWhen(f.ShowWhen, of.ShowWhen) {
			deleteKey(node, "show_when")
			if f.ShowWhen != nil {
				if err := setEncoded(node, "show_when", requiredWhenDoc{Field: f.ShowWhen.Field, Equals: f.ShowWhen.Equals}); err != nil {
					return err
				}
			}
		}
		if !slices.Equal(sortedCopy(f.EditableBy), sortedCopy(of.EditableBy)) {
			deleteKey(node, "editable_by")
			if len(f.EditableBy) > 0 {
				if err := setEncoded(node, "editable_by", f.EditableBy); err != nil {
					return err
				}
			}
		}
		if !sameCompute(of.Compute, f.Compute) {
			deleteKey(node, "compute")
			if f.Compute != nil {
				if err := setEncoded(node, "compute", computeDoc{Op: f.Compute.Op, Fields: f.Compute.Fields}); err != nil {
					return err
				}
			}
		}
	}

	kept := map[string]bool{}
	for _, f := range m.Fields {
		kept[f.ID] = true
	}
	for _, f := range old.Fields {
		if kept[f.ID] {
			continue
		}
		if err := removeFieldNode(doc, fields, f.ID); err != nil {
			return installer.Rejected(fmt.Errorf("field %s on %s: %w", f.ID, m.ID, err))
		}
	}

	for _, cf := range m.CardFields {
		if !slices.ContainsFunc(old.CardFields, func(o GeneratedCardField) bool { return o == cf }) {
			if err := appendEncoded(ensureSeq(doc, "card_fields"), cardFieldDoc(cf)); err != nil {
				return err
			}
		}
	}
	if m.StatusCategories != nil && old.StatusCategories == nil {
		vals := map[string]string{}
		for _, v := range m.StatusCategories.Values {
			vals[v.Option] = v.Category
		}
		if err := setEncoded(doc, "status_categories", statusCategoriesDoc{Field: m.StatusCategories.Field, Values: vals}); err != nil {
			return err
		}
	}
	if m.StatusCategories != nil && old.StatusCategories != nil {
		// Entries for options that were not there before join the mapping; PlanUpdate has already refused any other difference.
		var values *yaml.Node
		if sc := mapValue(doc, "status_categories"); sc != nil {
			values = mapValue(sc, "values")
		}
		had := map[string]bool{}
		for _, v := range old.StatusCategories.Values {
			had[v.Option] = true
		}
		for _, v := range m.StatusCategories.Values {
			if !had[v.Option] && values != nil {
				values.Content = append(values.Content, scalar(v.Option), scalar(v.Category))
			}
		}
	}
	oldViews := map[string]GeneratedView{}
	for _, v := range old.Views {
		oldViews[v.ID] = v
	}
	for _, v := range m.Views {
		ov, exists := oldViews[v.ID]
		switch {
		case !exists:
			if err := appendEncoded(ensureSeq(doc, "views"), viewDoc(v)); err != nil {
				return err
			}
		case v.Name != ov.Name:
			node := navItemByID(ensureSeq(doc, "views"), v.ID)
			if node == nil {
				return fmt.Errorf("view %s is not declared in %s", v.ID, rel)
			}
			setScalar(node, "name", v.Name)
		}
	}
	if err := reshapeViews(doc, old, m); err != nil {
		return installer.Rejected(fmt.Errorf("views on %s: %w", m.ID, err))
	}
	if m.Completion != nil && old.Completion == nil {
		if err := setEncoded(doc, "completion", completionDoc{Field: m.Completion.Field, Done: m.Completion.Done}); err != nil {
			return err
		}
	}

	oldPerms := map[string]GeneratedPermission{}
	for _, x := range old.Permissions {
		oldPerms[x.ID] = x
	}
	for _, x := range m.Permissions {
		ox, exists := oldPerms[x.ID]
		switch {
		case !exists:
			if err := appendEncoded(ensureSeq(doc, "permissions"), machineDocFor(GeneratedMachine{Permissions: []GeneratedPermission{x}}).Permissions[0]); err != nil {
				return err
			}
		case !sameSet(x.Roles, ox.Roles):
			node := navItemByID(ensureSeq(doc, "permissions"), x.ID)
			if node == nil {
				return fmt.Errorf("permission %s is not declared in %s", x.ID, rel)
			}
			roles := ensureSeq(node, "roles")
			roles.Content = nil
			for _, r := range x.Roles {
				appendScalar(roles, r)
			}
		}
	}
	oldTrans := map[string]bool{}
	for _, x := range old.Transitions {
		oldTrans[x.ID] = true
	}
	for _, x := range m.Transitions {
		if !oldTrans[x.ID] {
			if err := appendEncoded(ensureSeq(doc, "transitions"), transitionDocOf(x)); err != nil {
				return err
			}
		}
	}
	if old.FrozenWhen == nil && m.FrozenWhen != nil {
		if err := setEncoded(doc, "frozen_when", frozenWhenDoc{Via: m.FrozenWhen.Via, Field: m.FrozenWhen.Field, Equals: m.FrozenWhen.Equals}); err != nil {
			return err
		}
	}
	oldEnsure := map[string]bool{}
	for _, x := range old.Ensure {
		oldEnsure[x.ID] = true
	}
	for _, x := range m.Ensure {
		if !oldEnsure[x.ID] {
			if err := appendEncoded(ensureSeq(doc, "ensure"), ensureDoc(x)); err != nil {
				return err
			}
		}
	}
	oldEvents := map[string]bool{}
	for _, x := range old.Events {
		oldEvents[x.ID] = true
	}
	for _, x := range m.Events {
		if oldEvents[x.ID] {
			// An existing rule takes one change: its switch.
			for _, old := range old.Events {
				if old.ID == x.ID && old.Disabled != x.Disabled {
					if node := navItemByID(ensureSeq(doc, "events"), x.ID); node != nil {
						deleteKey(node, "enabled")
						if x.Disabled {
							node.Content = append(node.Content, scalar("enabled"), &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "false"})
						}
					}
				}
			}
		}
		if !oldEvents[x.ID] {
			if err := appendEncoded(ensureSeq(doc, "events"), machineDocFor(GeneratedMachine{Events: []GeneratedEvent{x}}).Events[0]); err != nil {
				return err
			}
		}
	}
	for _, l := range newLists {
		if _, again := relisted[l.NavID]; again {
			// Its Datasets are written again below; the old ones go first.
			removeListDatasets(doc, l.NavID)
		}
		for _, ds := range datasetsFor(l, m) {
			if err := appendEncoded(ensureSeq(doc, "datasets"), ds); err != nil {
				return err
			}
		}
	}
	return writeYAMLDoc[installer.FullMachineCheckDoc](written, path, doc)
}

// rebuildMenu makes the navigation sequence the desired menu: an existing item keeps its node (so
// its route, badge, group, icon and anything else declared stay), takes the new label and moves to
// its new position; a new item is a new node opening its Machine; an item left out is dropped. In a
// menu ordered by priority (domain.NavigationItem.Priority orders ahead of position) every item is
// renumbered, or the new order would not show.
func rebuildMenu(seq *yaml.Node, desired GeneratedApplication, ids []string, lists []listed, relisted map[string]listed) error {
	byID := map[string]*yaml.Node{}
	usesPriority := false
	for _, item := range seq.Content {
		if v := mapValue(item, "id"); v != nil {
			byID[v.Value] = item
		}
		if mapValue(item, "priority") != nil {
			usesPriority = true
		}
	}
	machines := map[string]GeneratedMachine{}
	for _, m := range desired.Machines {
		machines[m.ID] = m
	}
	var rebuilt []*yaml.Node
	for i, n := range desired.Navigation {
		if node, ok := byID[ids[i]]; ok {
			setScalar(node, "label", n.Label)
			setOrDeleteKey(node, "parent", n.Parent)
			if len(n.VisibleTo) > 0 {
				deleteKey(node, "visible_to")
				if err := setEncoded(node, "visible_to", n.VisibleTo); err != nil {
					return err
				}
			}
			setOrDeleteKey(node, "badge", n.Badge)
			if l, again := relisted[ids[i]]; again {
				deleteKey(node, "page")
				if err := setEncoded(node, "page", pageForEntry(l, machines[n.MachineID])); err != nil {
					return err
				}
			}
			rebuilt = append(rebuilt, node)
			delete(byID, ids[i])
			continue
		}
		node := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		setScalar(node, "id", ids[i])
		setScalar(node, "label", n.Label)
		setScalar(node, "route", "/machines/"+n.MachineID)
		if l, ok := listFor(lists, ids[i]); ok {
			setScalar(node, "route", "/pages/"+ids[i])
			if err := setEncoded(node, "page", pageForEntry(l, machines[n.MachineID])); err != nil {
				return err
			}
		}
		rebuilt = append(rebuilt, node)
	}
	// A record page is not in the menu the model sees, so it is kept while its machine is.
	for _, item := range seq.Content {
		if v, of := mapValue(item, "id"), mapValue(item, "record_of"); v != nil && of != nil && byID[v.Value] != nil {
			if _, kept := machines[of.Value]; kept {
				rebuilt = append(rebuilt, item)
			}
		}
	}
	if len(rebuilt) > 0 && !anyHomeCard(rebuilt) {
		setBool(rebuilt[0], "home_card", true)
	}
	if usesPriority {
		for i, item := range rebuilt {
			setScalar(item, "priority", strconv.Itoa(i+1))
			mapValue(item, "priority").Tag = "!!int"
		}
	}
	seq.Content = rebuilt
	seq.Style = 0
	return nil
}

func hasList(lists []listed, machineID string) bool { return len(listsOn(lists, machineID)) > 0 }

func listsOn(lists []listed, machineID string) []listed {
	var out []listed
	for _, l := range lists {
		if l.Item.MachineID == machineID {
			out = append(out, l)
		}
	}
	return out
}

func listFor(lists []listed, navID string) (listed, bool) {
	for _, l := range lists {
		if l.NavID == navID {
			return l, true
		}
	}
	return listed{}, false
}

// anyHomeCard: the item the Home card opens may have been removed from the menu; the first item then
// takes over, since an Application whose card leads nowhere links back to /home.
func anyHomeCard(items []*yaml.Node) bool {
	for _, item := range items {
		if v := mapValue(item, "home_card"); v != nil && v.Value == "true" {
			return true
		}
	}
	return false
}

func uniqueNavID(base string, taken map[string]bool) string {
	id := base
	for i := 2; taken[id]; i++ {
		id = base + "_" + strconv.Itoa(i)
	}
	return id
}

func setOrDelete(m *yaml.Node, key, desired, current string) {
	if desired == current {
		return
	}
	if desired == "" {
		deleteKey(m, key)
		return
	}
	setScalar(m, key, desired)
}

func setBool(m *yaml.Node, key string, v bool) {
	setScalar(m, key, strconv.FormatBool(v))
	mapValue(m, key).Tag = "!!bool"
}

func deleteKey(m *yaml.Node, key string) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content = append(m.Content[:i], m.Content[i+2:]...)
			return
		}
	}
}

func encodeNode(v any) (*yaml.Node, error) {
	var n yaml.Node
	if err := n.Encode(v); err != nil {
		return nil, err
	}
	return &n, nil
}

func appendEncoded(seq *yaml.Node, v any) error {
	n, err := encodeNode(v)
	if err != nil {
		return err
	}
	seq.Content = append(seq.Content, n)
	return nil
}

func setEncoded(m *yaml.Node, key string, v any) error {
	n, err := encodeNode(v)
	if err != nil {
		return err
	}
	m.Content = append(m.Content, scalar(key), n)
	return nil
}

// --- yaml.Node helpers ---------------------------------------------------------------------------

// readYAMLDoc returns the top-level mapping of a YAML file.
func readYAMLDoc(path string) (*yaml.Node, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(src, &doc); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%s is not a YAML mapping", path)
	}
	return doc.Content[0], nil
}

func writeYAMLDoc[T any](written *installer.WriteSet, path string, root *yaml.Node) error {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{root}}); err != nil {
		return fmt.Errorf("encode %s: %w", path, err)
	}
	if err := enc.Close(); err != nil {
		return err
	}
	if err := written.Note(path); err != nil {
		return err
	}
	return installer.WriteFileStrict[T](path, buf.Bytes())
}

func mapValue(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

// ensureSeq returns m's sequence under key, creating an empty block sequence when it is absent or
// an empty flow one ("key: []").
func ensureSeq(m *yaml.Node, key string) *yaml.Node {
	if v := mapValue(m, key); v != nil {
		if v.Kind == yaml.SequenceNode {
			if len(v.Content) == 0 {
				v.Style = 0
			}
			return v
		}
		v.Kind, v.Tag, v.Value, v.Style = yaml.SequenceNode, "!!seq", "", 0
		return v
	}
	seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, seq)
	return seq
}

func scalar(v string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v} }

func appendScalar(seq *yaml.Node, v string) { seq.Content = append(seq.Content, scalar(v)) }

func setScalar(m *yaml.Node, key, v string) {
	if existing := mapValue(m, key); existing != nil {
		existing.Kind, existing.Tag, existing.Value, existing.Style = yaml.ScalarNode, "!!str", v, 0
		return
	}
	m.Content = append(m.Content, scalar(key), scalar(v))
}

// navItemByID finds the mapping in seq whose id: is id -- a navigation item, or a Field.
func navItemByID(seq *yaml.Node, id string) *yaml.Node {
	for _, item := range seq.Content {
		if item.Kind == yaml.MappingNode {
			if v := mapValue(item, "id"); v != nil && v.Value == id {
				return item
			}
		}
	}
	return nil
}

// removeFieldNode drops one Field's declaration from a Machine file. It refuses while anything else in the
// same file still names the id -- a transition, a card projection, a view, a Dataset, a constraint, which
// include blocks the assistant never saw -- since removing the Field under them would leave a Machine the
// loader rejects (or worse, accepts and renders blank). Another Machine's reference is caught by the load
// verification Write ends with.
func removeFieldNode(doc, fields *yaml.Node, id string) error {
	idx := -1
	for i, n := range fields.Content {
		if v := mapValue(n, "id"); v != nil && v.Value == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("is not declared in this file")
	}
	target := fields.Content[idx]
	if where := mentionOutside(doc, target, id, ""); where != "" {
		return fmt.Errorf("is still used by %s -- remove that first", where)
	}
	fields.Content = append(fields.Content[:idx], fields.Content[idx+1:]...)
	return nil
}

// mentionOutside finds a scalar equal to id anywhere under n except inside skip, returning the key path.
func mentionOutside(n, skip *yaml.Node, id, path string) string {
	if n == nil || n == skip {
		return ""
	}
	if n.Kind == yaml.ScalarNode {
		if n.Value == id {
			return path
		}
		return ""
	}
	for i, c := range n.Content {
		next := path
		if n.Kind == yaml.MappingNode && i%2 == 1 {
			next = strings.TrimPrefix(path+"."+n.Content[i-1].Value, ".")
		}
		if n.Kind == yaml.MappingNode && i%2 == 0 {
			continue
		}
		if w := mentionOutside(c, skip, id, next); w != "" {
			return w
		}
	}
	return ""
}

// reshapeViews removes the views the desired machine no longer lists and puts the rest in its order.
// A view that anything else in the file names is not removed (the same rule as a field): the
// reference would dangle.
func reshapeViews(doc *yaml.Node, old, m GeneratedMachine) error {
	want := map[string]int{}
	for i, v := range m.Views {
		want[v.ID] = i
	}
	views := ensureSeq(doc, "views")
	for _, ov := range old.Views {
		if _, keep := want[ov.ID]; keep {
			continue
		}
		idx := slices.IndexFunc(views.Content, func(n *yaml.Node) bool {
			v := mapValue(n, "id")
			return v != nil && v.Value == ov.ID
		})
		if idx < 0 {
			return fmt.Errorf("view %s is not declared in this file", ov.ID)
		}
		if where := mentionOutside(doc, views.Content[idx], ov.ID, ""); where != "" {
			return fmt.Errorf("view %s is still used by %s -- remove that first", ov.ID, where)
		}
		views.Content = append(views.Content[:idx], views.Content[idx+1:]...)
	}
	rank := func(n *yaml.Node) int {
		if v := mapValue(n, "id"); v != nil {
			if i, ok := want[v.Value]; ok {
				return i
			}
		}
		return len(m.Views)
	}
	slices.SortStableFunc(views.Content, func(a, b *yaml.Node) int { return rank(a) - rank(b) })
	return nil
}

// setOrDeleteKey writes a scalar key when the desired value is not empty and removes the key when it is, leaving a node that never had it untouched.
func setOrDeleteKey(node *yaml.Node, key, value string) {
	switch {
	case value != "":
		setScalar(node, key, value)
	case mapValue(node, key) != nil:
		deleteKey(node, key)
	}
}

// removeListDatasets drops the Datasets a list was written with before they are written again: its own, and the chips' only when it is the one the generator writes
// (counting by the measure it names) -- a Dataset of a person's own that happens to sit under that id is left, and the rewrite then fails on the id rather than lose it.
func removeListDatasets(doc *yaml.Node, navID string) {
	removeDatasetNodes(doc, listDatasetID(navID))
	if seq := mapValue(doc, "datasets"); seq != nil {
		for _, ds := range seq.Content {
			if id := mapValue(ds, "id"); id != nil && id.Value == tableFilterDatasetID(navID) {
				if ms := mapValue(ds, "measures"); ms != nil && len(ms.Content) == 1 {
					if mid := mapValue(ms.Content[0], "id"); mid != nil && mid.Value == tableFilterMeasureID(navID) {
						removeDatasetNodes(doc, tableFilterDatasetID(navID))
					}
				}
			}
		}
	}
}

// removeDatasetNodes drops the Datasets of a Machine file with these ids, so a list written again does not leave the old ones beside the new.
func removeDatasetNodes(doc *yaml.Node, ids ...string) {
	seq := mapValue(doc, "datasets")
	if seq == nil {
		return
	}
	kept := seq.Content[:0]
	for _, ds := range seq.Content {
		if id := mapValue(ds, "id"); id != nil && slices.Contains(ids, id.Value) {
			continue
		}
		kept = append(kept, ds)
	}
	seq.Content = kept
}
