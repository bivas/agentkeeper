package identity

import (
	"net/http"

	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/pkg/httpmw"
	"github.com/bivas/agentkeeper/pkg/operator"
)

// Mw returns chi-compatible middleware that reads and sanitizes inbound operator
// identity headers. When a usable identity is present it is stored in the
// request context for downstream handlers and logging.
func Mw(cfg Config, _ *zap.Logger, _ *Metrics) func(http.Handler) http.Handler {
	nameHeader := cfg.NameHeader
	if nameHeader == "" {
		nameHeader = httpmw.DefaultOperatorNameHeader
	}
	emailHeader := cfg.EmailHeader
	if emailHeader == "" {
		emailHeader = httpmw.DefaultOperatorEmailHeader
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			name := httpmw.SanitizeOperatorValue(r.Header.Get(nameHeader))
			email := httpmw.SanitizeOperatorValue(r.Header.Get(emailHeader))
			if name != "" || email != "" {
				r = r.WithContext(operator.WithIdentity(r.Context(), operator.Identity{
					Name:  name,
					Email: email,
				}))
			}
			next.ServeHTTP(w, r)
		})
	}
}
