package identity

import (
	"context"
	"errors"
	"net/http"
	"strings"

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

// Validate returns an error when any header name is blank, which would silently
// produce malformed downstream requests.
func (h DownstreamHeaders) Validate() error {
	if h.NameHeader == "" {
		return errors.New("DownstreamHeaders.NameHeader must not be empty")
	}
	if h.EmailHeader == "" {
		return errors.New("DownstreamHeaders.EmailHeader must not be empty")
	}
	return nil
}

// ResolveCorrelationID returns the ID the request-scoped CorrelationID
// middleware (pkg/httpmw) resolved for this request, if present — this is
// what makes every call site within one request (an operator-intent audit
// event here, a downstream header in InjectDownstream) agree on the same
// value. Falls back to the active trace ID, then a fresh UUID, for callers
// that reach this without going through that middleware (e.g. tests
// constructing a bare context, or a background job).
func ResolveCorrelationID(ctx context.Context) string {
	if id := operator.CorrelationIDFromContext(ctx); id != "" {
		return id
	}
	span := trace.SpanFromContext(ctx)
	if sc := span.SpanContext(); sc.HasTraceID() {
		return sc.TraceID().String()
	}
	return uuid.New().String()
}

// ResolveDownstreamActor returns the operator string for client-admin assignedBy/createdBy
// fields (research R7): name, else email, else "operator".
func ResolveDownstreamActor(ctx context.Context) string {
	id, ok := operator.FromContext(ctx)
	if !ok {
		return "operator"
	}
	name := strings.TrimSpace(id.Name)
	email := strings.TrimSpace(id.Email)
	if name != "" {
		return name
	}
	if email != "" {
		return email
	}
	return "operator"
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
