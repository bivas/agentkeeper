package http

import (
	"fmt"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/pkg/operator"
)

const maxRequestIDLen = 128
const maxOperatorValueLen = 128

const headerRequestID = "X-Request-Id"

const defaultOperatorNameHeader = "X-Agentkeeper-Operator-Name"
const defaultOperatorEmailHeader = "X-Agentkeeper-Operator-Email"

// RequestID ensures every request carries a unique X-Request-Id.
// If the caller provides a valid one (printable ASCII, ≤128 chars) it is
// propagated; otherwise a new UUID is generated.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(headerRequestID)
		if id == "" || !isValidRequestID(id) {
			id = uuid.New().String()
			r.Header.Set(headerRequestID, id)
		}
		w.Header().Set(headerRequestID, id)
		next.ServeHTTP(w, r)
	})
}

func isValidRequestID(id string) bool {
	if len(id) > maxRequestIDLen {
		return false
	}
	for i := 0; i < len(id); i++ {
		if id[i] < 0x20 || id[i] > 0x7E {
			return false
		}
	}
	return true
}

func isValidBoundedValue(value string) bool {
	if len(value) > maxOperatorValueLen {
		return false
	}
	for i := 0; i < len(value); i++ {
		if value[i] < 0x20 || value[i] > 0x7E {
			return false
		}
	}
	return true
}

func sanitizeOperatorValue(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" || !isValidBoundedValue(value) {
		return ""
	}
	return value
}

// OperatorIdentity reads configured operator headers and stores identity in the request context.
func OperatorIdentity(nameHeader, emailHeader string) func(http.Handler) http.Handler {
	if nameHeader == "" {
		nameHeader = defaultOperatorNameHeader
	}
	if emailHeader == "" {
		emailHeader = defaultOperatorEmailHeader
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			name := sanitizeOperatorValue(r.Header.Get(nameHeader))
			email := sanitizeOperatorValue(r.Header.Get(emailHeader))
			if name != "" || email != "" {
				r = r.WithContext(operator.WithIdentity(r.Context(), operator.Identity{Name: name, Email: email}))
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequestLogging returns middleware that logs each request with method, path,
// status, duration, and request ID.
func RequestLogging(logger *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			sr := &statusRecorder{ResponseWriter: w, statusCode: http.StatusOK}

			next.ServeHTTP(sr, r)

			fields := []zap.Field{
				zap.String("method", r.Method),
				zap.String("path", r.URL.Path),
				zap.Int("status", sr.statusCode),
				zap.Float64("duration_ms", float64(time.Since(start).Microseconds())/1000.0),
				zap.String("request_id", r.Header.Get(headerRequestID)),
			}
			if id, ok := operator.FromContext(r.Context()); ok {
				_, _, name := id.Attribution()
				fields = append(fields, zap.Bool("operator_present", true), zap.String("operator_name", name))
			} else {
				fields = append(fields, zap.Bool("operator_present", false))
			}
			logger.Info("http.request", fields...)
		})
	}
}

// PanicRecovery returns middleware that catches panics, logs the error, and
// returns a 500 Internal Server Error.
func PanicRecovery(logger *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					logger.Error("http.panic_recovered",
						zap.String("method", r.Method),
						zap.String("path", r.URL.Path),
						zap.String("error", fmt.Sprintf("%v", rec)),
						zap.ByteString("stacktrace", debug.Stack()),
					)
					writeError(w, http.StatusInternalServerError, "internal_error", "Internal server error")
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// statusRecorder wraps http.ResponseWriter to capture the written status code.
type statusRecorder struct {
	http.ResponseWriter
	statusCode int
}

func (sr *statusRecorder) WriteHeader(code int) {
	sr.statusCode = code
	sr.ResponseWriter.WriteHeader(code)
}
