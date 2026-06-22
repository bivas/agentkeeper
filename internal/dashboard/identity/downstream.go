package identity

import (
	"context"
	"net/http"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/trace"

	"github.com/bivas/agentkeeper/pkg/operator"
)

const (
	// HeaderCorrelationID is forwarded on downstream mutations for audit convergence.
	HeaderCorrelationID = "X-Correlation-Id"
)

// DownstreamHeaders holds outbound operator identity header names for downstream calls.
type DownstreamHeaders struct {
	NameHeader  string
	EmailHeader string
}

// ResolveCorrelationID returns the active trace ID or a fresh UUID when no span is present.
func ResolveCorrelationID(ctx context.Context) string {
	span := trace.SpanFromContext(ctx)
	if sc := span.SpanContext(); sc.HasTraceID() {
		return sc.TraceID().String()
	}
	return uuid.New().String()
}

// InjectDownstream sets operator identity and correlation headers on req from ctx.
func InjectDownstream(ctx context.Context, req *http.Request, names DownstreamHeaders) {
	id, ok := operator.FromContext(ctx)
	if ok {
		if id.Name != "" {
			req.Header.Set(names.NameHeader, id.Name)
		}
		if id.Email != "" {
			req.Header.Set(names.EmailHeader, id.Email)
		}
	}
	if corrID := ResolveCorrelationID(ctx); corrID != "" {
		req.Header.Set(HeaderCorrelationID, corrID)
	}
}
