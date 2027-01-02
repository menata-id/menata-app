package rendering

import (
	"menata.app/internal/aiassist"
	"menata.app/internal/domain"
)

// RequestReview is what the review page says about the person's request.
type RequestReview struct {
	// Items are the things asked for, each with what became of it. Empty for a change whose reply listed none.
	Items []aiassist.CheckedRequirement
	// Unsupported is what else the conversation said cannot be built.
	Unsupported []string
}

// requirementBadge words one item. "Built" is said only when the parts named for it exist.
func requirementBadge(it aiassist.CheckedRequirement) (string, domain.BadgeTone) {
	switch {
	case it.Status == aiassist.RequirementMissing:
		return "Not built", domain.ToneWarn
	case it.Status == aiassist.RequirementPartial:
		return "Partly", domain.ToneWarn
	case !it.PartsFound:
		return "Not confirmed", domain.ToneWarn
	}
	return "Built", domain.ToneGood
}
