// Package pageprops says what the builder's property panel offers for one node of a screen's `page:`: which properties the node may carry, and for each
// whether it is a switch, a choice among a closed set, or words. Nothing here is a list of its own. The names are the ones a page may write
// (`ir.PermittedProps`, which a gate holds to each Component's contract), a choice is read from the closed vocabulary the runtime already validates against
// (`domain.Known*`), and a property no vocabulary closes is words. A property the runtime learns therefore shows up in the panel the day it is
// declared, and one it drops leaves the panel the same day; the tests in this package are what keeps it so (owner, 2026-12-09: Settings refers to the
// capability).
package pageprops

import (
	"slices"
	"strconv"
	"strings"

	"menata.app/internal/domain"
	"menata.app/internal/ir"
	"menata.app/internal/registry"
)

// Control is how a property is set.
type Control string

const (
	// Toggle is a switch: the value is true or empty.
	Toggle Control = "toggle"
	// Choice is one of a closed set, listed in Spec.Choices.
	Choice Control = "choice"
	// Text is free words, judged by the Component's own validator (registry.Components) or the loader.
	Text Control = "text"
)

// Spec is one property of a node.
type Spec struct {
	Name    string
	Control Control
	Choices []string
}

// For lists the properties a node of this kind ("layout", "static", "component") and type may carry, sorted by name.
func For(kind, typ string) []Spec {
	names := ir.PermittedProps(ir.NodeKind(kind), typ)
	out := make([]Spec, 0, len(names))
	for _, name := range names {
		if lowered(kind, typ, name) {
			continue
		}
		out = append(out, specOf(kind, typ, name))
	}
	return out
}

func specOf(kind, typ, name string) Spec {
	switch kind {
	case "layout":
		if set, ok := layoutChoices[typ+"/"+name]; ok {
			return choice(name, set())
		}
		if set, ok := layoutChoices[name]; ok {
			return choice(name, set())
		}
		if typ == "section" && name == "current" {
			return Spec{Name: name, Control: Toggle}
		}
	case "static":
		if set, ok := staticChoices[typ+"/"+name]; ok {
			return choice(name, set())
		}
	case "component":
		if c, ok := registry.Components[domain.ComponentType(typ)]; ok {
			for _, in := range c.Contract.Inputs {
				if in.Name != name {
					continue
				}
				switch in.Kind {
				case "bool", "boolean":
					return Spec{Name: name, Control: Toggle}
				}
				if set, ok := kindChoices[in.Kind]; ok {
					return choice(name, set())
				}
			}
		}
	}
	return Spec{Name: name, Control: Text}
}

func choice(name string, set []string) Spec {
	return Spec{Name: name, Control: Choice, Choices: set}
}

// members is the sorted members of a closed set.
func members[K ~string](set map[K]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, string(k))
	}
	slices.Sort(out)
	return out
}

// kindChoices is the closed set behind each Kind name a Component contract uses. A Kind that is neither here nor a plain value fails
// TestEveryContractKindIsPlainOrHasItsChoices.
var kindChoices = map[string]func() []string{
	"BadgeTone":      func() []string { return members(domain.KnownBadgeTones) },
	"BadgeSize":      func() []string { return members(domain.KnownBadgeSizes) },
	"AvatarSize":     func() []string { return members(domain.KnownAvatarSizes) },
	"AvatarPresence": func() []string { return members(domain.KnownAvatarPresences) },
	"TileSize":       func() []string { return members(domain.KnownTileSizes) },
	"TileState":      func() []string { return members(domain.KnownTileStates) },
	"TagColor":       func() []string { return stringsOf(domain.KnownTagColors) },
	"ButtonVariant":  func() []string { return members(domain.KnownButtonVariants) },
	"InputKind":      func() []string { return members(domain.KnownInputKinds) },
	"PopoverTrigger": func() []string { return members(domain.KnownPopoverTriggers) },
	"PopoverAlign":   func() []string { return members(domain.KnownPopoverAligns) },
	"PopoverDensity": func() []string { return members(domain.KnownPopoverDensities) },
	"ListDensity":    func() []string { return members(domain.KnownListDensities) },
	"Gap":            func() []string { return members(domain.KnownGaps) },
	"TableDensity":   func() []string { return members(domain.KnownTableDensities) },
	"TableRowTone":   func() []string { return keysOf(domain.TableRowTones) },
}

// layoutChoices is the closed set of each Layout property, keyed like ir's own value check (`<type>/<key>` first, then `<key>`); a Layout property
// not here is words (an anchor, a track list). ir.PropValueAllowed is what TestEveryChoiceIsAValueTheRuntimeAccepts holds each member to.
var layoutChoices = map[string]func() []string{
	"gap":           func() []string { return members(domain.KnownGaps) },
	"align":         func() []string { return members(domain.KnownRowAligns) },
	"columns/align": func() []string { return members(domain.KnownColumnsAligns) },
	"justify":       func() []string { return members(domain.KnownRowJustifies) },
	"row/wrap":      func() []string { return members(domain.KnownRowWraps) },
	"row/mark":      func() []string { return members(domain.KnownRowMarks) },
	"side":          func() []string { return members(domain.KnownSplitSides) },
	"aside":         func() []string { return members(domain.KnownAsideWidths) },
	"panel/density": func() []string { return members(domain.KnownPanelDensities) },
	"panel/frame":   func() []string { return members(domain.KnownPanelFrames) },
	"mobile":        gridColumns,
	"columns":       gridColumns,
}

func gridColumns() []string {
	out := make([]string, 0, len(domain.KnownGridCols))
	for c := range domain.KnownGridCols {
		out = append(out, strconv.Itoa(int(c)))
	}
	slices.SortFunc(out, func(a, b string) int {
		x, _ := strconv.Atoi(a)
		y, _ := strconv.Atoi(b)
		return x - y
	})
	return out
}

var staticChoices = map[string]func() []string{
	"paragraph/tone": func() []string { return members(domain.KnownBadgeTones) },
	"link/variant":   func() []string { return members(domain.KnownLinkVariants) },
	"link/icon":      func() []string { return keysOf(domain.KnownLinkIcons) },
}

func keysOf(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// stringsOf is a closed list that keeps its own order.
func stringsOf[K ~string](list []K) []string {
	out := make([]string, len(list))
	for i, k := range list {
		out[i] = string(k)
	}
	return out
}

// lowered says lowering writes the property from something else the page declares, so no page types it (the Component's contract says so: ComponentInput.Lowered).
func lowered(kind, typ, name string) bool {
	if kind != "component" {
		return false
	}
	if c, ok := registry.Components[domain.ComponentType(typ)]; ok {
		for _, in := range c.Contract.Inputs {
			if in.Name == name {
				return in.Lowered
			}
		}
	}
	return false
}

// Addition is one component the builder offers to add inside a layout: the node as it is first written, with every property its type needs to load.
type Addition struct {
	Kind, Type string
	// Props are the properties it starts with (its words, when its type takes words).
	Props map[string]string
}

// Addable lists what may be added inside a node of this kind and type (route N4, P4). Only a layout holds children; a Component's slot repeats its children for each
// record, which is a different thing to add and waits for the Collection's own form. What is offered is read from the runtime's closed vocabulary (domain.KnownStaticKinds)
// and from what each type permits (ir.PermittedProps), never listed: a static kind that takes words starts with some; a kind with no property starts with none. A kind that
// cannot load on its own is left out -- a link needs somewhere to go, a layout or a Component that is bound needs a Dataset, and the form that asks for those comes later --
// and the test beside this names why for each.
func Addable(parentKind, parentType string) []Addition {
	if parentKind != "layout" || !domain.KnownLayoutKinds[domain.LayoutKind(parentType)] {
		return nil
	}
	var out []Addition
	for k := range domain.KnownStaticKinds {
		if k == domain.StaticLink {
			continue
		}
		a := Addition{Kind: "static", Type: string(k), Props: map[string]string{}}
		if slices.Contains(ir.PermittedProps(ir.NodeStatic, string(k)), "text") {
			a.Props["text"] = "New " + string(k)
		}
		out = append(out, a)
	}
	slices.SortFunc(out, func(a, b Addition) int { return strings.Compare(a.Type, b.Type) })
	return out
}
