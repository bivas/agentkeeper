// Package http provides the dashboard-api HTTP transport layer.
package http

import (
	"net/http"

	dashboardadmin "github.com/bivas/agentkeeper/internal/dashboard/upstream/admin"
	"github.com/bivas/agentkeeper/pkg/operator"
)

type meResponse struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// MeHandler returns the acting operator from request context as JSON.
// No audit event or downstream I/O is performed.
func MeHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Identity is guaranteed by the upstream identity middleware; the boolean is always true here.
		id, _ := operator.FromContext(r.Context())
		writeJSON(w, http.StatusOK, meResponse{
			Name:  id.Name,
			Email: id.Email,
		})
	})
}

type listRolesResponse struct {
	Roles []dashboardadmin.Role `json:"roles"`
}

// RolesHandler returns the role catalog from the injected RoleCatalog source.
// No audit event is emitted.
func RolesHandler(catalog dashboardadmin.RoleCatalog) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		roles, err := catalog.ListRoles(r.Context())
		if err != nil {
			writeError(w, http.StatusBadGateway, "upstream_unavailable", "role catalog is temporarily unavailable")
			return
		}
		writeJSON(w, http.StatusOK, listRolesResponse{Roles: roles})
	})
}
