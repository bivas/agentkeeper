package http

import (
	"net/http"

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
		id, _ := operator.FromContext(r.Context())
		writeJSON(w, http.StatusOK, meResponse{
			Name:  id.Name,
			Email: id.Email,
		})
	})
}
