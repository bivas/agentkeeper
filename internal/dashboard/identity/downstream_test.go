package identity_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/internal/dashboard/identity"
	"github.com/bivas/agentkeeper/pkg/httpmw"
	"github.com/bivas/agentkeeper/pkg/operator"
)

func TestInjectDownstream_WithIdentity_SetsConfiguredHeaders(t *testing.T) {
	ctx := operator.WithIdentity(context.Background(), operator.Identity{
		Name:  "Alice Operator",
		Email: "alice@example.com",
	})
	req := httptest.NewRequest(http.MethodGet, "http://client-admin/v1/roles", nil)
	names := identity.DownstreamHeaders{
		NameHeader:  httpmw.DefaultOperatorNameHeader,
		EmailHeader: httpmw.DefaultOperatorEmailHeader,
	}

	identity.InjectDownstream(ctx, req, names)

	assert.Equal(t, "Alice Operator", req.Header.Get(httpmw.DefaultOperatorNameHeader))
	assert.Equal(t, "alice@example.com", req.Header.Get(httpmw.DefaultOperatorEmailHeader))
}

func TestInjectDownstream_NoIdentity_NoOp(t *testing.T) {
	ctx := context.Background()
	req := httptest.NewRequest(http.MethodGet, "http://client-admin/v1/roles", nil)
	names := identity.DownstreamHeaders{
		NameHeader:  httpmw.DefaultOperatorNameHeader,
		EmailHeader: httpmw.DefaultOperatorEmailHeader,
	}

	identity.InjectDownstream(ctx, req, names)

	assert.Empty(t, req.Header.Get(httpmw.DefaultOperatorNameHeader))
	assert.Empty(t, req.Header.Get(httpmw.DefaultOperatorEmailHeader))
}

func TestInjectDownstream_EmptyEmailOmitted(t *testing.T) {
	ctx := operator.WithIdentity(context.Background(), operator.Identity{
		Name: "Bob",
	})
	req := httptest.NewRequest(http.MethodGet, "http://client-admin/v1/roles", nil)
	names := identity.DownstreamHeaders{
		NameHeader:  httpmw.DefaultOperatorNameHeader,
		EmailHeader: httpmw.DefaultOperatorEmailHeader,
	}

	identity.InjectDownstream(ctx, req, names)

	assert.Equal(t, "Bob", req.Header.Get(httpmw.DefaultOperatorNameHeader))
	_, emailPresent := req.Header[httpmw.DefaultOperatorEmailHeader]
	assert.False(t, emailPresent, "empty email must not set the email header")
}

func TestInjectDownstream_CustomOutboundHeaderNames(t *testing.T) {
	const (
		outboundName  = "X-Custom-Downstream-Name"
		outboundEmail = "X-Custom-Downstream-Email"
	)
	ctx := operator.WithIdentity(context.Background(), operator.Identity{
		Name:  "Carol",
		Email: "carol@example.com",
	})
	req := httptest.NewRequest(http.MethodGet, "http://client-admin/v1/roles", nil)
	names := identity.DownstreamHeaders{
		NameHeader:  outboundName,
		EmailHeader: outboundEmail,
	}

	identity.InjectDownstream(ctx, req, names)

	assert.Equal(t, "Carol", req.Header.Get(outboundName))
	assert.Equal(t, "carol@example.com", req.Header.Get(outboundEmail))
	assert.Empty(t, req.Header.Get(httpmw.DefaultOperatorNameHeader))
	assert.Empty(t, req.Header.Get(httpmw.DefaultOperatorEmailHeader))
}

func TestInjectDownstream_SyntheticIdentity_ThreadedIdentically(t *testing.T) {
	dev := identity.DevConfig{
		Enabled: true,
		Name:    "Local Dev",
		Email:   "dev@localhost",
	}
	synthetic := identity.SyntheticIdentity(dev)
	require.Equal(t, operator.Identity{Name: "Local Dev", Email: "dev@localhost"}, synthetic)

	ctx := operator.WithIdentity(context.Background(), synthetic)
	req := httptest.NewRequest(http.MethodGet, "http://client-admin/v1/roles", nil)
	names := identity.DownstreamHeaders{
		NameHeader:  httpmw.DefaultOperatorNameHeader,
		EmailHeader: httpmw.DefaultOperatorEmailHeader,
	}

	identity.InjectDownstream(ctx, req, names)

	assert.Equal(t, "Local Dev", req.Header.Get(httpmw.DefaultOperatorNameHeader))
	assert.Equal(t, "dev@localhost", req.Header.Get(httpmw.DefaultOperatorEmailHeader))
}

func TestDownstreamHeaders_Validate_Valid(t *testing.T) {
	h := identity.DownstreamHeaders{
		NameHeader:  "X-Operator-Name",
		EmailHeader: "X-Operator-Email",
	}
	assert.NoError(t, h.Validate())
}

func TestDownstreamHeaders_Validate_EmptyNameHeader(t *testing.T) {
	h := identity.DownstreamHeaders{
		NameHeader:  "",
		EmailHeader: "X-Operator-Email",
	}
	err := h.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "NameHeader")
}

func TestDownstreamHeaders_Validate_EmptyEmailHeader(t *testing.T) {
	h := identity.DownstreamHeaders{
		NameHeader:  "X-Operator-Name",
		EmailHeader: "",
	}
	err := h.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "EmailHeader")
}

func TestDownstreamHeaders_Validate_BothEmpty(t *testing.T) {
	h := identity.DownstreamHeaders{}
	err := h.Validate()
	require.Error(t, err)
	// NameHeader is checked first; the returned error names the first offending field.
	assert.Contains(t, err.Error(), "NameHeader")
}
