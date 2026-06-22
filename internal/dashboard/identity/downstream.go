package identity

import (
	"context"
	"net/http"

	"github.com/bivas/agentkeeper/pkg/operator"
)

// DownstreamHeaders holds outbound operator identity header names for downstream calls.
type DownstreamHeaders struct {
	NameHeader  string
	EmailHeader string
}

// InjectDownstream sets the configured operator headers on req from the
// identity in ctx. No-op when no identity is present in ctx.
func InjectDownstream(ctx context.Context, req *http.Request, names DownstreamHeaders) {
	id, ok := operator.FromContext(ctx)
	if !ok {
		return
	}
	if id.Name != "" {
		req.Header.Set(names.NameHeader, id.Name)
	}
	if id.Email != "" {
		req.Header.Set(names.EmailHeader, id.Email)
	}
}
