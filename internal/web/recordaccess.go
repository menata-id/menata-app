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
			if rules := data.AccessRules(rendering.CurrentWorkspace(req.Context()).Machines); len(rules) > 0 {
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
