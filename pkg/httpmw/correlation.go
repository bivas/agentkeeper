package httpmw

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/bivas/agentkeeper/pkg/operator"
)

// DefaultCorrelationIDHeader is the header dashboard-api's Users-tab upstream
// clients use to propagate a correlation ID to downstream services for
// audit-event linkage (see internal/dashboard/identity.HeaderCorrelationID).
const DefaultCorrelationIDHeader = "X-Correlation-Id"

// fallbackRequestIDHeader is the header dashboard-api's Sessions-tab revoke
// flow already forwards as its correlation surface (see
// internal/dashboard/sessions.SessionRevokerClient), predating
// DefaultCorrelationIDHeader. When a caller sends this but not
// DefaultCorrelationIDHeader, we still correlate on it rather than minting an
// unrelated ID that would silently sever the linkage that caller intended.
const fallbackRequestIDHeader = "X-Request-Id"

// CorrelationID reads DefaultCorrelationIDHeader from the incoming request,
// falling back to fallbackRequestIDHeader, and generating a fresh UUID when
// both are absent or invalid. The resolved ID is stored in the request
// context so audit emitters can stamp downstream events with it, and echoed
// back on the response so the caller can correlate its own logs even when it
// didn't supply one.
func CorrelationID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := SanitizeOperatorValue(r.Header.Get(DefaultCorrelationIDHeader))
		if id == "" {
			id = SanitizeOperatorValue(r.Header.Get(fallbackRequestIDHeader))
		}
		if id == "" {
			id = uuid.New().String()
		}
		r = r.WithContext(operator.WithCorrelationID(r.Context(), id))
		w.Header().Set(DefaultCorrelationIDHeader, id)
		next.ServeHTTP(w, r)
	})
}
