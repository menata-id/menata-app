package composition

import (
	"context"
	"time"

	"menata.app/internal/data"
	"menata.app/internal/domain"
	"menata.app/internal/experience"
	"menata.app/internal/rendering"
)

// RecordCards projects every record of a cards or board View (domain.ViewCards, domain.ViewBoard) through m's own
// card_fields, so the renderer receives a display-ready list and never resolves a value itself.
// A board draws each record as a card, so it needs the same projection. Returns nil for any other View kind, the same "the caller supplies only what this arrangement
// needs" shape Loader.BoardColumns already has.
//
// This is the consumer Projection was missing. Its only previous one (PendingApprovalCard)
// projects a list whose role-compatible Fields hold the same value on every row, so the primitive
// could run without any of its output varying; here the projection is the card.
func RecordCards(m *domain.Machine, v domain.View, records []*data.Record, relations rendering.RelationOptions, tags map[string][]rendering.CardTag, now time.Time, nf domain.NumberFormat) []rendering.RecordCard {
	now = m.LocalTime(now)
	if t := v.EffectiveType(); t != domain.ViewCards && t != domain.ViewBoard {
		return nil
	}
	cards := make([]rendering.RecordCard, 0, len(records))
	for _, r := range records {
		cards = append(cards, rendering.RecordCard{
			Record:   r,
			Fields:   ProjectCardFields(m, r, relations, nf),
			Tags:     tags[r.ID],
			Complete: cardComplete(m, r),
			Date:     experience.ResolveCardDate(r.Values[FieldForRole(m, domain.CardFieldRoleDate)], IsComplete(m, r), now),
		})
	}
	return cards
}

// ProjectCardFields resolves m's own card_fields (domain.CardField, 007 §7.6 Projection)
// against record r's stored values into the display-ready rendering.ProjectedField list a
// composed card can render generically -- the same "composition resolves, rendering displays"
// split PendingApprovalCard's other fields (Submitter, Mode, ...) already follow. This is the
// composable-runtime kajian's Fase 1 pilot: a composed card's own field list becomes metadata
// (card_fields:), not a hardcoded struct + .templ edit.
//
// A CardField naming a Field that doesn't actually exist on m (stale metadata after a Field was
// renamed/removed) is skipped silently rather than erroring -- internal/metadata.Validate already
// rejects this at load time, so a live record only hits this path if metadata changed underneath
// an already-running process; skipping degrades the card gracefully instead of 500ing it.
func ProjectCardFields(m *domain.Machine, r *data.Record, relations rendering.RelationOptions, nf domain.NumberFormat) []rendering.ProjectedField {
	var out []rendering.ProjectedField
	for _, cf := range m.CardFields {
		f, ok := m.FieldByID(cf.Field)
		if !ok {
			continue
		}
		out = append(out, rendering.ProjectedField{
			Label:   f.Name,
			Role:    string(cf.Role),
			Display: projectedFieldDisplay(f, r.Values[cf.Field], relations, nf),
		})
	}
	return out
}

// projectedFieldDisplay resolves one Field's stored value to a display string, the same shape
// RecordDetailView's own read-only field dispatch already uses (internal/rendering/detail.templ):
// a reference field resolves through relations, a date field formats the same way buildInbox
// already formats SubmittedAt ("2 Jan 2006"), a figure as domain.FormatFigure writes it, everything else is
// DisplayString as-is.
func projectedFieldDisplay(f domain.Field, value any, relations rendering.RelationOptions, nf domain.NumberFormat) string {
	if f.IsReference() {
		return rendering.RelationLabel(relations, f.RelatedMachine, DisplayString(value))
	}
	if f.Type == domain.FieldTypeDate {
		return domain.FormatDay(DisplayString(value))
	}
	if figure, ok := f.FigureIn(nf, value); ok {
		return figure
	}
	return DisplayString(value)
}

// ProjectedByRole is ProjectCardFields keyed by role, for a screen that renders a record's own shape
// in its *own* markup rather than as a card -- a table cell, a calendar entry, a list row.
//
// It exists because Projection and cards are not the same thing (007 §7.6 declares a record's display
// shape; §12 governs how a Page arranges it). The the project-board scenario screens each render a bespoke layout matched
// to a retired design, and pushing them through a card component to stop them reading
// Values["fld_title"] would have been a visual change disguised as a refactor. What they needed was
// the *declaration* -- which Field is the title, which the status, which the date -- and their own
// markup around it.
//
// A role a Machine declares more than once keeps its first entry, matching the order card_fields is
// written in; a role it declares not at all is absent, and callers render nothing rather than a blank
// they cannot explain.
func ProjectedByRole(m *domain.Machine, r *data.Record, relations rendering.RelationOptions, nf domain.NumberFormat) map[string]string {
	out := map[string]string{}
	for _, pf := range ProjectCardFields(m, r, relations, nf) {
		if _, taken := out[pf.Role]; !taken {
			out[pf.Role] = pf.Display
		}
	}
	return out
}

// FieldForRole is the *id* of the Field a Machine declares in one card_fields role, for the caller
// that needs the stored value rather than its display -- a date handed to an SLA badge, which parses
// it, where the projected "2 Jan 2006" string would be the wrong input.
//
// Reading `record.Values[FieldForRole(m, "date")]` is generic access, the pattern
// internal/conformance's own projection gate names as the target: the Field id comes from a
// declaration, not from the caller. approvalstepper.templ left that ratchet the same way, taking its
// sequence and decision from domain.Sequencing's own OrderField/StateField.
//
// Empty when the Machine declares no such role, and a caller reading Values[""] gets nil, which every
// one of them already handles as "not set".
func FieldForRole(m *domain.Machine, role domain.CardFieldRole) string {
	return m.CardFieldFor(role)
}

// IsComplete reports whether r holds the value m declares as "finished" (domain.Completion). A Machine
// that declares none has no finished records, which is the honest answer rather than a guess at one.
func IsComplete(m *domain.Machine, r *data.Record) bool {
	return m.Completion != nil && DisplayString(r.Values[m.Completion.Field]) == m.Completion.Done
}

// cardComplete is the completion toggle a card offers: the Field it writes and the value a click writes,
// which is the opposite of what the record holds now. Nil when the Machine declares no completion.
func cardComplete(m *domain.Machine, r *data.Record) *rendering.CardComplete {
	if m.Completion == nil {
		return nil
	}
	done := IsComplete(m, r)
	next := m.Completion.Done
	if done {
		next = m.ReopenValue()
	}
	return &rendering.CardComplete{Field: m.Completion.Field, Next: next, Done: done}
}

// NumberFormatOf is how the Workspace of this request writes a figure: its declared `number_format:`, or the international
// one where the request has no Workspace.
func NumberFormatOf(ctx context.Context) domain.NumberFormat {
	return rendering.CurrentWorkspace(ctx).Number.Or()
}

func numberFormatOf(ctx context.Context) domain.NumberFormat { return NumberFormatOf(ctx) }
