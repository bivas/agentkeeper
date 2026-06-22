package sessions

import "github.com/go-chi/chi/v5"

// Service is the sessions slice application service. Phase 3/4 add grouped-read
// and revoke methods with downstream client dependencies.
type Service struct{}

// RegisterRoutes mounts sessions API routes on r under the foundation middleware stack.
// Route handlers are wired per user story:
//   - US1: GET /api/sessions
//   - US2: DELETE /api/sessions/{sessionId}
func RegisterRoutes(r chi.Router, svc *Service) {
	_ = r
	_ = svc
}
