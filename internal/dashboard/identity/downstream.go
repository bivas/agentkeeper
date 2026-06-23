package identity

import (
	"context"
	"errors"
	"net/http"

	"github.com/bivas/agentkeeper/pkg/operator"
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
