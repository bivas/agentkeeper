package http

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/pkg/operator"
)

const maxRequestIDLen = 128

const headerRequestID = "X-Request-Id"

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
	for i := range len(id) {
		if id[i] < 0x20 || id[i] > 0x7E {
			return false
		}
	}
	return true
}

type bodyLoggingPolicyKey struct{}

type bodyLoggingPolicy struct {
	suppressed bool
}

// WithSuppressBodyLogging marks a route so request/response bodies are never logged (FR-013).
func WithSuppressBodyLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if policy, ok := r.Context().Value(bodyLoggingPolicyKey{}).(*bodyLoggingPolicy); ok && policy != nil {
			policy.suppressed = true
		}
		next.ServeHTTP(w, r)
	})
}

func attachBodyLoggingPolicy(r *http.Request) (*http.Request, *bodyLoggingPolicy) {
	if policy, ok := r.Context().Value(bodyLoggingPolicyKey{}).(*bodyLoggingPolicy); ok && policy != nil {
		return r, policy
	}
	policy := &bodyLoggingPolicy{}
	return r.WithContext(context.WithValue(r.Context(), bodyLoggingPolicyKey{}, policy)), policy
}

const maxLoggedBodyBytes = 1 << 10

// RequestLogging returns middleware that logs each request with method, path,
// status, duration, and request ID. Request/response bodies are logged unless
// the route opted out via WithSuppressBodyLogging.
func RequestLogging(logger *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			r, policy := attachBodyLoggingPolicy(r)
			suppressed := policy.suppressed

			var reqBody []byte
			if !suppressed && r.Body != nil && r.Method != http.MethodGet && r.Method != http.MethodHead {
				reqBody, _ = io.ReadAll(io.LimitReader(r.Body, maxLoggedBodyBytes))
				r.Body = io.NopCloser(bytes.NewReader(reqBody))
			}

			sr := &bodyCaptureRecorder{
				statusRecorder: statusRecorder{ResponseWriter: w, statusCode: http.StatusOK},
				policy:         policy,
			}

			next.ServeHTTP(sr, r)

			suppressed = policy.suppressed
			if suppressed {
				// Erase any request body captured before route-level suppression was applied.
				for i := range reqBody {
					reqBody[i] = 0
				}
				reqBody = nil
			}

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
			if !suppressed {
				if len(reqBody) > 0 {
					fields = append(fields, zap.ByteString("request_body", reqBody))
				}
				if len(sr.body) > 0 {
					fields = append(fields, zap.ByteString("response_body", sr.body))
				}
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

// Flush delegates to the underlying ResponseWriter when it implements http.Flusher.
// Without this delegation, streaming handlers that rely on chunked transfer encoding
// (e.g. the audit export proxy) cannot flush headers before writing body bytes, causing
// Go's net/http server to set Content-Length on small responses instead of using chunked TE.
func (sr *statusRecorder) Flush() {
	if f, ok := sr.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap returns the underlying ResponseWriter for use with http.ResponseController.
func (sr *statusRecorder) Unwrap() http.ResponseWriter {
	return sr.ResponseWriter
}

type bodyCaptureRecorder struct {
	statusRecorder
	body   []byte
	policy *bodyLoggingPolicy
}

func (bc *bodyCaptureRecorder) Write(p []byte) (int, error) {
	// Skip capture entirely when suppressed — checked at write time so route-level
	// middleware (WithSuppressBodyLogging) that runs after recorder creation is honoured.
	if !bc.policy.suppressed && len(bc.body) < maxLoggedBodyBytes {
		remaining := maxLoggedBodyBytes - len(bc.body)
		if len(p) > remaining {
			bc.body = append(bc.body, p[:remaining]...)
		} else {
			bc.body = append(bc.body, p...)
		}
	}
	return bc.ResponseWriter.Write(p)
}
