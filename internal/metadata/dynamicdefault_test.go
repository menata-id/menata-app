package metadata

import (
	"testing"

	"menata.app/internal/domain"
)

func TestAMisplacedTokenDefaultIsRefused(t *testing.T) {
	for _, tc := range []struct {
		field domain.Field
		ok    bool
	}{
		{domain.Field{ID: "a", Type: domain.FieldTypeDate, Default: "$today+3"}, true},
		{domain.Field{ID: "a", Type: domain.FieldTypePerson, Default: "$current_user"}, true},
		{domain.Field{ID: "a", Type: domain.FieldTypeText, Default: "$5 fee"}, true},
		{domain.Field{ID: "a", Type: domain.FieldTypeDate, Default: "$tomorrow"}, false},
		{domain.Field{ID: "a", Type: domain.FieldTypeDate, Default: "$today+x"}, false},
		{domain.Field{ID: "a", Type: domain.FieldTypeText, Default: "$today"}, false},
		{domain.Field{ID: "a", Type: domain.FieldTypeDate, Default: "$current_user"}, false},
		{domain.Field{ID: "a", Type: domain.FieldTypePerson, Default: "$me"}, false},
	} {
		if issues := validateDynamicDefault(tc.field); (len(issues) == 0) != tc.ok {
			t.Errorf("%s default %q: issues %v, want ok=%v", tc.field.Type, tc.field.Default, issues, tc.ok)
		}
	}
}
