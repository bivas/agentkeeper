package audit

import (
	"strings"

	"go.uber.org/zap"
)

// sensitivePatterns are substrings that, when found in a metadata key
// (case-insensitive), trigger redaction per FR-013.
var sensitivePatterns = []string{"secret", "token", "password", "key"}

const redactedValue = "[REDACTED]"

// Sanitize returns a copy of the event with sensitive values replaced
// by [REDACTED]. Checks metadata keys and scans string fields (actor name,
// target name, result reason) for embedded sensitive patterns.
// The original event is never mutated.
func Sanitize(e Event, logger *zap.Logger) Event {
	if e.Actor.Name != "" && containsSensitiveValue(e.Actor.Name) {
		logger.Warn("audit.event.sanitized", zap.String("field", "actor.name"))
		e.Actor.Name = redactedValue
	}
	if e.Target.Name != "" && containsSensitiveValue(e.Target.Name) {
		logger.Warn("audit.event.sanitized", zap.String("field", "target.name"))
		e.Target.Name = redactedValue
	}
	if e.Result.Reason != "" && containsSensitiveValue(e.Result.Reason) {
		logger.Warn("audit.event.sanitized", zap.String("field", "result.reason"))
		e.Result.Reason = redactedValue
	}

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

func containsSensitiveValue(val string) bool {
	lower := strings.ToLower(val)
	for _, pattern := range sensitivePatterns {
		if strings.Contains(lower, pattern) {
			return true
		}
	}
	return false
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
