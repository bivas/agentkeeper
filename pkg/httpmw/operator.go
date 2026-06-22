// Package httpmw provides shared HTTP middleware for the Agentkeeper services.
package httpmw

import (
	"net/http"
	"strings"

	"github.com/bivas/agentkeeper/pkg/operator"
)

const maxOperatorValueLen = 128

// DefaultOperatorNameHeader is the default HTTP header carrying the operator name.
const DefaultOperatorNameHeader = "X-Agentkeeper-Operator-Name"

// DefaultOperatorEmailHeader is the default HTTP header carrying the operator email.
const DefaultOperatorEmailHeader = "X-Agentkeeper-Operator-Email"

// OperatorIdentity reads configured operator headers and stores identity in the request context.
// If nameHeader or emailHeader is empty, the respective default header name is used.
// Values are sanitized: length-capped (≤128 bytes), printable ASCII only; whitespace-only
// values are treated as absent. If both fields are absent after sanitization, the context
// is not modified and the request proceeds with system attribution.
func OperatorIdentity(nameHeader, emailHeader string) func(http.Handler) http.Handler {
	if nameHeader == "" {
		nameHeader = DefaultOperatorNameHeader
	}
	if emailHeader == "" {
		emailHeader = DefaultOperatorEmailHeader
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			name := SanitizeOperatorValue(r.Header.Get(nameHeader))
			email := SanitizeOperatorValue(r.Header.Get(emailHeader))
			if name != "" || email != "" {
				r = r.WithContext(operator.WithIdentity(r.Context(), operator.Identity{Name: name, Email: email}))
			}
			next.ServeHTTP(w, r)
		})
	}
}

// SanitizeOperatorValue trims, length-caps (≤128 bytes), and rejects non-printable
// ASCII values. Whitespace-only input is treated as absent (returns "").
func SanitizeOperatorValue(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" || !isValidBoundedValue(value) {
		return ""
	}
	return value
}

func isValidBoundedValue(value string) bool {
	if len(value) > maxOperatorValueLen {
		return false
	}
	for i := range len(value) {
		if value[i] < 0x20 || value[i] > 0x7E {
			return false
		}
	}
	return true
}
