package identity

import (
	"encoding/json"
	"net/http"

	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/pkg/httpmw"
	"github.com/bivas/agentkeeper/pkg/operator"
)

type unauthorizedResponse struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

// Mw returns chi-compatible middleware that reads and sanitizes inbound operator
// identity headers. When a usable identity is present it is stored in the
// request context for downstream handlers and logging. When dev mode is enabled
// and no usable proxy identity is present, a synthetic operator is injected.
// In production mode (dev disabled), requests without a usable identity are
// rejected before next.
func Mw(cfg Config, logger *zap.Logger, metrics *Metrics) func(http.Handler) http.Handler {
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
				next.ServeHTTP(w, r)
				return
			}

			if cfg.Dev.Enabled {
				r = r.WithContext(operator.WithIdentity(r.Context(), SyntheticIdentity(cfg.Dev)))
				next.ServeHTTP(w, r)
				return
			}

			metrics.RecordRejection(r.Context())
			logger.Warn("operator identity rejected",
				zap.String("method", r.Method),
				zap.String("path", r.URL.Path),
			)
			writeUnauthorized(w)
		})
	}
}

func writeUnauthorized(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusUnauthorized)
	_ = json.NewEncoder(w).Encode(unauthorizedResponse{
		Error:   "unauthorized",
		Message: "operator identity required",
	})
}
