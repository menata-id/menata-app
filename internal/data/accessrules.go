package data

import "menata.app/internal/domain"

// The two Machines every Workspace shares, whose records are about somebody or something else.
const (
	activityMachineID     = "mch_activity"
	notificationMachineID = "mch_notification"
)

// AccessRules translates what the Machines declare into what the Store filters by, and adds the two rules no manifest
// states: a notification is its recipient's alone, and an activity entry is seen by whoever sees the record it is about
// -- a history would otherwise tell what the record itself does not.
func AccessRules(machines []*domain.Machine) map[string]AccessRule {
	rules := map[string]AccessRule{}
	restricted, activity, notifications := false, false, false
	for _, m := range machines {
		activity = activity || m.ID == activityMachineID
		notifications = notifications || m.ID == notificationMachineID
		a := m.Access
		if a == nil {
			continue
		}
		restricted = true
		rule := AccessRule{Application: m.ApplicationID}
		if a.From != "" {
			f, _ := m.FieldByID(a.From)
			rule.ParentField, rule.ParentMachine = a.From, f.RelatedMachine
		}
		for _, arm := range a.Read {
			switch {
			case arm.Group != "":
				rule.GroupFields = append(rule.GroupFields, arm.Group)
			case arm.Person != "":
				rule.PersonFields = append(rule.PersonFields, arm.Person)
			default:
				rule.Roles = append(rule.Roles, arm.AppRole)
			}
		}
		rules[m.ID] = rule
	}
	if notifications {
		rules[notificationMachineID] = AccessRule{PersonFields: []string{"fld_recipient"}}
	}
	if activity && restricted {
		rules[activityMachineID] = AccessRule{SubjectMachine: "fld_machine_id", SubjectRecord: "fld_record_id"}
	}
	return rules
}
