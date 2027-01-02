package aiassist

import (
	"encoding/json"
	"strings"

	"menata.app/internal/domain"
)

// A Requirement is one thing the person asked for, and what became of it in the proposed change. The model lists them; the
// runtime checks that the parts it points at exist (CheckRequirements) and records what is not fully built as a gap.
type Requirement struct {
	Asked  string `json:"asked"`
	Status string `json:"status"`
	How    string `json:"how,omitempty"`
	// Parts are the ids that carry it out: a machine, "machine.field", a rule or a transition.
	Parts []string `json:"parts,omitempty"`
	// GapKey names the capability_gaps entry that says what is missing.
	GapKey string `json:"gap_key,omitempty"`
}

const (
	RequirementBuilt   = "built"
	RequirementPartial = "partial"
	RequirementMissing = "missing"
)

// CheckedRequirement is a Requirement after the runtime looked for its parts. PartsFound says every part it names exists, and
// it names at least one: it is not a proof that they behave as asked.
type CheckedRequirement struct {
	Requirement
	PartsFound bool
}

// CheckRequirements looks for each requirement's parts in the change and in what the Workspace already has (an update keeps
// most of it).
func CheckRequirements(reqs []Requirement, change GeneratedChange, existing []*domain.Machine) []CheckedRequirement {
	known := map[string]bool{}
	var tree any
	if raw, err := json.Marshal(change); err == nil && json.Unmarshal(raw, &tree) == nil {
		collectIDs(tree, "", known)
	}
	for _, m := range existing {
		known[m.ID] = true
		for _, f := range m.Fields {
			known[f.ID], known[m.ID+"."+f.ID] = true, true
		}
		for _, t := range m.Transitions {
			known[t.ID] = true
		}
		for _, e := range m.Events {
			known[e.ID] = true
		}
	}
	out := make([]CheckedRequirement, 0, len(reqs))
	for _, r := range reqs {
		found := len(r.Parts) > 0
		for _, p := range r.Parts {
			found = found && known[strings.TrimSpace(p)]
		}
		out = append(out, CheckedRequirement{Requirement: r, PartsFound: found})
	}
	return out
}

// collectIDs gathers every "id" in the change, and each one under a machine also as "machine.id".
func collectIDs(node any, machine string, into map[string]bool) {
	switch v := node.(type) {
	case map[string]any:
		if id, ok := v["id"].(string); ok && id != "" {
			if strings.HasPrefix(id, "mch_") {
				machine = id
			} else if machine != "" {
				into[machine+"."+id] = true
			}
			into[id] = true
		}
		for _, child := range v {
			collectIDs(child, machine, into)
		}
	case []any:
		for _, child := range v {
			collectIDs(child, machine, into)
		}
	}
}

// requirementGaps is a gap for each requirement not fully built that no named gap covers, so a part left out is recorded
// even when the model does not list it as one.
func requirementGaps(reqs []Requirement, named []CapabilityGap) []CapabilityGap {
	covered := map[string]bool{}
	for _, g := range named {
		covered[GapSlug(g.CapabilityKey)] = true
	}
	var out []CapabilityGap
	for _, r := range reqs {
		if r.Status == RequirementBuilt || strings.TrimSpace(r.Asked) == "" || covered[GapSlug(r.GapKey)] && r.GapKey != "" {
			continue
		}
		out = append(out, CapabilityGap{Requested: r.Asked, Note: r.How, IdealCapability: r.Asked, CapabilityKey: r.GapKey})
	}
	return out
}
