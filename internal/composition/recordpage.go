package composition

import (
	"net/url"

	"menata.app/internal/domain"
)

// ComposedPageOf is the designed page a person is shown in place of the runtime's own page of a record, which lists every Field
// and is for Workspace admins: the Machine's own page (`record_of:`), or, for a child row that needs none (`record_page: none`),
// the page of the record it belongs to. ok is false where nothing is designed yet, and the runtime's page then stands.
func ComposedPageOf(machines map[string]*domain.Machine, m *domain.Machine, recordID string, values map[string]any) (route string, ok bool) {
	if m.RecordPage != "" {
		return m.RecordPage + "/" + url.PathEscape(recordID), true
	}
	if !m.NoRecordPage {
		return "", false
	}
	for _, f := range m.Fields {
		if f.Type != domain.FieldTypeRelation {
			continue
		}
		parent, id := machines[f.RelatedMachine], DisplayString(values[f.ID])
		if parent != nil && parent.RecordPage != "" && id != "" {
			return parent.RecordPage + "/" + url.PathEscape(id), true
		}
	}
	return "", false
}
