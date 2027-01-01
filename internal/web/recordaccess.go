package web

import (
	"net/http"

	"menata.app/internal/config"
	"menata.app/internal/data"
	"menata.app/internal/domain"
	"menata.app/internal/rendering"
)

// recordAccess hands the Store the `access:` rules of the request's Workspace, so every record read and write that follows is held to
// them. A Workspace where no Machine declares one costs nothing; who is asking is resolved only when a restricted Machine is read.
func recordAccess(store *data.Store, cfg config.Config) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if rules := accessRules(rendering.CurrentWorkspace(req.Context()).Machines); len(rules) > 0 {
				asked := req
				req = req.WithContext(data.WithAccess(req.Context(), rules, func() data.AccessViewer {
					actor := currentActor(asked, store, cfg)
					viewer := data.AccessViewer{UserID: actor.ID, Roles: actor.Roles, All: actor.WorkspaceRole == domain.WorkspaceRoleAdmin}
					for id, member := range actor.Groups {
						if member {
							viewer.Groups = append(viewer.Groups, id)
						}
					}
					return viewer
				}))
			}
			next.ServeHTTP(w, req)
		})
	}
}

// accessRules translates each Machine's declaration into what the Store filters by.
func accessRules(machines []*domain.Machine) map[string]data.AccessRule {
	rules := map[string]data.AccessRule{}
	for _, m := range machines {
		a := m.Access
		if a == nil {
			continue
		}
		rule := data.AccessRule{Application: m.ApplicationID}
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
	return rules
}
