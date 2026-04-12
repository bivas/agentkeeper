package audit

import (
	"strings"

	"go.uber.org/zap"
)

// sensitivePatterns are substrings that, when found in a metadata key
// (case-insensitive), trigger redaction per FR-013.
var sensitivePatterns = []string{"secret", "token", "password", "key"}

const redactedValue = "[REDACTED]"

// Sanitize returns a copy of the event with sensitive metadata values replaced
// by [REDACTED]. A zap warning is emitted for each redacted key. The original
// event is never mutated.
func Sanitize(e Event, logger *zap.Logger) Event {
	if len(e.Metadata) == 0 {
		return e
	}

	cleaned := make(map[string]string, len(e.Metadata))
	for k, v := range e.Metadata {
		if isSensitiveKey(k) {
			cleaned[k] = redactedValue
			logger.Warn("audit.event.sanitized",
				zap.String("key", k),
			)
		} else {
			cleaned[k] = v
		}
	}

	e.Metadata = cleaned
	return e
}

func isSensitiveKey(key string) bool {
	lower := strings.ToLower(key)
	for _, pattern := range sensitivePatterns {
		if strings.Contains(lower, pattern) {
			return true
		}
	}
	return false
}
