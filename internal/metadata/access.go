package metadata

import (
	"fmt"
	"slices"

	"menata.app/internal/domain"
)

// accessDoc is the YAML serialization of a domain.AccessRule.
type accessDoc struct {
	Read []accessArmDoc `yaml:"read"`
	From string         `yaml:"from"`
}

type accessArmDoc struct {
	Group   string `yaml:"group"`
	Person  string `yaml:"person"`
	AppRole string `yaml:"app_role"`
}

func accessRule(doc *accessDoc) *domain.AccessRule {
	if doc == nil {
		return nil
	}
	rule := &domain.AccessRule{From: doc.From}
	for _, a := range doc.Read {
		rule.Read = append(rule.Read, domain.AccessArm{Group: a.Group, Person: a.Person, AppRole: a.AppRole})
	}
	return rule
}

// validateAccess refuses a rule that would not restrict what it reads as restricting: a Field of the wrong type, a role no Application
// declares, a `from:` that leads to a Machine without a rule (which would be open to all) or back to where it started.
func validateAccess(apps []domain.Application, machines []*domain.Machine) error {
	byID := make(map[string]*domain.Machine, len(machines))
	for _, m := range machines {
		byID[m.ID] = m
	}
	var issues []string
	for _, m := range machines {
		rule := m.Access
		if rule == nil {
			continue
		}
		bad := func(format string, args ...any) {
			issues = append(issues, fmt.Sprintf("machine %q: access: ", m.ID)+fmt.Sprintf(format, args...))
		}
		if (rule.From == "") == (len(rule.Read) == 0) {
			bad("declare exactly one of read: (a list) or from: (a relation field)")
			continue
		}
		field := func(id string, want domain.FieldType) {
			f, ok := m.FieldByID(id)
			if !ok {
				bad("%q is not a field of this machine", id)
			} else if f.Type != want {
				bad("field %q is %s, want %s", id, f.Type, want)
			}
		}
		for _, arm := range rule.Read {
			set := 0
			for _, v := range []string{arm.Group, arm.Person, arm.AppRole} {
				if v != "" {
					set++
				}
			}
			switch {
			case set != 1:
				bad("each read: entry names exactly one of group:, person: or app_role:")
			case arm.Group != "":
				field(arm.Group, domain.FieldTypeGroup)
			case arm.Person != "":
				field(arm.Person, domain.FieldTypePerson)
			case !applicationDeclaresRole(apps, m.ApplicationID, arm.AppRole):
				bad("the application claiming this machine declares no role %q", arm.AppRole)
			}
		}
		seen := map[string]bool{}
		for at := m; at.Access != nil && at.Access.From != ""; {
			seen[at.ID] = true
			f, ok := at.FieldByID(at.Access.From)
			if !ok || f.Type != domain.FieldTypeRelation {
				bad("from: %q of machine %q is not a relation field", at.Access.From, at.ID)
				break
			}
			parent := byID[f.RelatedMachine]
			switch {
			case parent == nil:
				bad("from: %q points at %q, which is not a machine here", f.ID, f.RelatedMachine)
			case parent.Access == nil:
				bad("from: %q points at %q, which declares no access: of its own", f.ID, parent.ID)
			case seen[parent.ID]:
				bad("from: leads back to %q", parent.ID)
			default:
				at = parent
				continue
			}
			break
		}
	}
	if len(issues) > 0 {
		return &ValidationError{Issues: slices.Compact(issues)}
	}
	return nil
}

func applicationDeclaresRole(apps []domain.Application, applicationID, role string) bool {
	for _, a := range apps {
		if a.ID == applicationID {
			return slices.Contains(a.Roles, role)
		}
	}
	return false
}

// validateMembershipRoles holds `membership: role:` to the roles of the Application that owns the Machine, and asks for it
// wherever that Application declares roles: someone invited to a record holds no role yet.
func validateMembershipRoles(apps []domain.Application, machines []*domain.Machine) error {
	var issues []string
	for _, m := range machines {
		if m.Membership == nil {
			continue
		}
		for _, a := range apps {
			if !slices.Contains(a.Machines, m.ID) {
				continue
			}
			if len(a.Roles) > 0 && !slices.Contains(a.Roles, m.Membership.Role) {
				issues = append(issues, fmt.Sprintf("machine %q: membership: role: names one of %s's roles %v, not %q", m.ID, a.ID, a.Roles, m.Membership.Role))
			}
		}
	}
	if len(issues) > 0 {
		return &ValidationError{Issues: issues}
	}
	return nil
}
