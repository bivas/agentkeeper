package secret

import (
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
)

// Option configures a FileProvider.
type Option func(*providerConfig)

type providerConfig struct {
	encryptionKeyFile string
	nameMappings      map[string]string
	auditEmitter      AuditEmitter
	logger            *zap.Logger
	meterProvider     metric.MeterProvider
	tracerProvider    trace.TracerProvider
}

// WithEncryptionKeyFile configures the path to a 32-byte AES-256 encryption key file.
// If omitted, the provider operates in base64 mode with a startup warning.
func WithEncryptionKeyFile(path string) Option {
	return func(c *providerConfig) {
		c.encryptionKeyFile = path
	}
}

// WithNameMappings configures explicit logical-name-to-relative-path mappings.
// If omitted, convention-based name resolution is used.
func WithNameMappings(mappings map[string]string) Option {
	return func(c *providerConfig) {
		c.nameMappings = mappings
	}
}

// WithAuditEmitter injects an audit emitter. If omitted, audit events are not emitted.
func WithAuditEmitter(emitter AuditEmitter) Option {
	return func(c *providerConfig) {
		c.auditEmitter = emitter
	}
}

// WithLogger injects a structured logger. If omitted, a no-op logger is used.
func WithLogger(logger *zap.Logger) Option {
	return func(c *providerConfig) {
		c.logger = logger
	}
}

// WithMeterProvider injects an OTel meter provider. If omitted, no-op.
func WithMeterProvider(mp metric.MeterProvider) Option {
	return func(c *providerConfig) {
		c.meterProvider = mp
	}
}

// WithTracerProvider injects an OTel tracer provider. If omitted, no-op.
func WithTracerProvider(tp trace.TracerProvider) Option {
	return func(c *providerConfig) {
		c.tracerProvider = tp
	}
}
