package pageprops

import (
	"slices"
	"testing"

	"menata.app/internal/domain"
	"menata.app/internal/ir"
	"menata.app/internal/registry"
)

// The builder's property panel reads what a node of a kind may carry from the same lists that decide what a page may write (route N4, P1c;
// owner 2026-12-09: Settings refers to the capability, so the code and the capability cannot differ). So every closed vocabulary here is a
// test of the panel against the runtime, and none is a second copy of it.

type nodeType struct{ kind, typ string }

func everyNodeType() []nodeType {
	var all []nodeType
	for k := range domain.KnownLayoutKinds {
		all = append(all, nodeType{"layout", string(k)})
	}
	for k := range domain.KnownStaticKinds {
		all = append(all, nodeType{"static", string(k)})
	}
	for k := range registry.Components {
		all = append(all, nodeType{"component", string(k)})
	}
	return all
}

// A panel lists exactly the properties a page may write for the node: no fewer (a property nobody can set) and no more (one the loader refuses).
func TestThePanelListsExactlyWhatAPageMayWrite(t *testing.T) {
	for _, n := range everyNodeType() {
		var got []string
		for _, s := range For(n.kind, n.typ) {
			got = append(got, s.Name)
		}
		slices.Sort(got)
		var want []string
		for _, k := range ir.PermittedProps(ir.NodeKind(n.kind), n.typ) {
			if !lowered(n.kind, n.typ, k) {
				want = append(want, k)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s/%s: the panel lists %v, a page may write %v", n.kind, n.typ, got, want)
		}
	}
}

// Every choice offered is a value the runtime accepts, and a closed vocabulary is offered as a choice and not as free text.
func TestEveryChoiceIsAValueTheRuntimeAccepts(t *testing.T) {
	choices := 0
	for _, n := range everyNodeType() {
		for _, s := range For(n.kind, n.typ) {
			if s.Control != Choice {
				if len(s.Choices) != 0 {
					t.Errorf("%s/%s %s is %s and carries choices", n.kind, n.typ, s.Name, s.Control)
				}
				continue
			}
			choices++
			if len(s.Choices) < 1 {
				t.Errorf("%s/%s %s is a choice of %v", n.kind, n.typ, s.Name, s.Choices)
			}
			for _, c := range s.Choices {
				if n.kind == "layout" && !ir.PropValueAllowed(ir.NodeKind(n.kind), n.typ, s.Name, c) {
					t.Errorf("%s/%s offers %s=%q, which a page may not write", n.kind, n.typ, s.Name, c)
				}
			}
		}
	}
	if choices < 20 {
		t.Fatalf("only %d choices across every node type -- the panel offers too little", choices)
	}
}

// A Kind a contract names is either a plain value or has a closed set to choose from: a new named Kind with no set fails here, not in a person's hands.
func TestEveryContractKindIsPlainOrHasItsChoices(t *testing.T) {
	plain := map[string]bool{"string": true, "bool": true, "boolean": true, "number": true, "int": true, "route": true}
	for typ, c := range registry.Components {
		for _, in := range c.Contract.Inputs {
			if !plain[in.Kind] && kindChoices[in.Kind] == nil {
				t.Errorf("%s input %q has Kind %q, which is neither plain nor a closed set the panel can list", typ, in.Name, in.Kind)
			}
		}
	}
	for kind, set := range kindChoices {
		if len(set()) < 1 {
			t.Errorf("Kind %s lists %v", kind, set())
		}
	}
}

// What lowering writes is not offered: a person cannot type a Table's `headers`, which the columns make.
func TestThePanelDoesNotOfferWhatLoweringWrites(t *testing.T) {
	for _, s := range For("component", "Table") {
		switch s.Name {
		case "headers", "aligns", "hidden", "truncated", "footer", "groups", "rowtones":
			t.Errorf("a Table's %s is written by lowering and the panel offers it", s.Name)
		}
	}
	names := map[string]bool{}
	for _, s := range For("component", "Table") {
		names[s.Name] = true
	}
	for _, want := range []string{"label", "density", "row_tone", "framed"} {
		if !names[want] {
			t.Errorf("a Table's %s is written by a page and the panel does not offer it", want)
		}
	}
}

func TestThePanelNamesTheControlOfWhatItKnows(t *testing.T) {
	find := func(kind, typ, name string) Spec {
		for _, s := range For(kind, typ) {
			if s.Name == name {
				return s
			}
		}
		t.Fatalf("%s/%s has no %s", kind, typ, name)
		return Spec{}
	}
	if s := find("layout", "stack", "gap"); s.Control != Choice || !slices.Contains(s.Choices, "tight") || !slices.Contains(s.Choices, "default") {
		t.Errorf("stack gap: %+v", s)
	}
	if s := find("layout", "grid", "columns"); s.Control != Choice || !slices.Contains(s.Choices, "4") {
		t.Errorf("grid columns: %+v", s)
	}
	if s := find("component", "Collection", "density"); s.Control != Choice || !slices.Equal(s.Choices, []string{"regular", "roomy"}) {
		t.Errorf("Collection density: %+v", s)
	}
	if s := find("component", "Collection", "ordered"); s.Control != Toggle {
		t.Errorf("Collection ordered: %+v", s)
	}
	if s := find("static", "heading", "text"); s.Control != Text {
		t.Errorf("heading text: %+v", s)
	}
	if s := find("component", "Metric", "tone"); s.Control != Choice || !slices.Contains(s.Choices, "good") {
		t.Errorf("Metric tone: %+v", s)
	}
}
