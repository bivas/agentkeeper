package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/mcptest"
	mcpserver "github.com/mark3labs/mcp-go/server"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/broker/domain"
	"github.com/bivas/agentkeeper/pkg/secret"
)

type mockBrokerService struct {
	accessResp *domain.AccessResponse
	accessErr  error
	lastReq    domain.AccessRequest
	lastCtx    context.Context
}

func (m *mockBrokerService) Access(ctx context.Context, req domain.AccessRequest) (*domain.AccessResponse, error) {
	m.lastReq = req
	m.lastCtx = ctx
	return m.accessResp, m.accessErr
}

func (m *mockBrokerService) Health(_ context.Context) domain.HealthReport {
	return domain.HealthReport{Healthy: true}
}

type mockIdentitySource struct {
	session  secret.SessionContext
	sessErr  error
	identity domain.CallerIdentity
}

func (m *mockIdentitySource) CurrentSession() (secret.SessionContext, error) {
	return m.session, m.sessErr
}

func (m *mockIdentitySource) CallerIdentity() domain.CallerIdentity {
	return m.identity
}

func (m *mockIdentitySource) Close() error { return nil }

func newTestMCPServer(t *testing.T, svc domain.BrokerService, ids domain.IdentitySource) *mcptest.Server {
	t.Helper()
	tool, handler := SecretGetTool(svc, ids, zap.NewNop())
	srv, err := mcptest.NewServer(t, mcpserver.ServerTool{Tool: tool, Handler: handler})
	require.NoError(t, err)
	t.Cleanup(srv.Close)
	return srv
}

func callSecretGet(t *testing.T, srv *mcptest.Server, args map[string]any) (*mcp.CallToolResult, error) {
	t.Helper()
	req := mcp.CallToolRequest{}
	req.Params.Name = "agentkeeper_secret_get"
	req.Params.Arguments = args
	return srv.Client().CallTool(context.Background(), req)
}

// --- Phase 5 (US2): Simplified MCP Tool Tests ---

func TestMCP_ValidPath_Success_NoSessionTokenRequired(t *testing.T) {
	svc := &mockBrokerService{
		accessResp: &domain.AccessResponse{
			Value:         []byte("s3cret"),
			CorrelationID: "corr-001",
			AccessedAt:    mustParseTime("2026-04-14T12:00:00Z"),
		},
	}
	ids := &mockIdentitySource{
		session: secret.SessionContext{
			ClientID:      "client-1",
			SessionID:     "sess-001",
			CorrelationID: "corr-abc",
		},
		identity: domain.CallerIdentity{
			ClientID:  "client-1",
			KeyID:     "key-001",
			KeyPrefix: "7f3a8b9c",
		},
	}
	srv := newTestMCPServer(t, svc, ids)

	result, err := callSecretGet(t, srv, map[string]any{
		"path": "payments/db-password",
	})
	require.NoError(t, err)
	assert.False(t, result.IsError, "expected success result")
	require.Len(t, result.Content, 1)

	text := result.Content[0].(mcp.TextContent).Text
	var body map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(text), &body))
	assert.Equal(t, "czNjcmV0", body["value"])
	assert.NotEmpty(t, body["correlationId"])
	assert.Equal(t, "2026-04-14T12:00:00Z", body["accessedAt"])

	assert.Equal(t, "payments/db-password", svc.lastReq.SecretPath)
	assert.NotEmpty(t, svc.lastReq.CorrelationID)
}

func TestMCP_MissingPath_JSONRPCError(t *testing.T) {
	svc := &mockBrokerService{}
	ids := &mockIdentitySource{
		session: secret.SessionContext{ClientID: "client-1", SessionID: "sess-001"},
	}
	srv := newTestMCPServer(t, svc, ids)

	_, err := callSecretGet(t, srv, map[string]any{})
	require.Error(t, err, "expected JSON-RPC error for missing path")
	assert.Contains(t, err.Error(), "path")
}

func TestMCP_SessionTokenNotInToolSchema(t *testing.T) {
	svc := &mockBrokerService{}
	ids := &mockIdentitySource{
		session: secret.SessionContext{ClientID: "client-1", SessionID: "sess-001"},
	}
	tool, _ := SecretGetTool(svc, ids, zap.NewNop())

	schema := tool.InputSchema
	props := schema.Properties
	_, hasSessionToken := props["session_token"]
	assert.False(t, hasSessionToken, "tool schema must NOT contain session_token parameter")

	_, hasPath := props["path"]
	assert.True(t, hasPath, "tool schema must contain path parameter")
}

func TestMCP_IdentityInvalid_ToolError(t *testing.T) {
	svc := &mockBrokerService{
		accessErr: domain.NewBrokerError(domain.ErrCategoryIdentityInvalid, errors.New("degraded")),
	}
	ids := &mockIdentitySource{
		session: secret.SessionContext{ClientID: "client-1", SessionID: "sess-001"},
	}
	srv := newTestMCPServer(t, svc, ids)

	result, err := callSecretGet(t, srv, map[string]any{
		"path": "payments/db-password",
	})
	require.NoError(t, err)
	assert.True(t, result.IsError)

	text := result.Content[0].(mcp.TextContent).Text
	var body map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(text), &body))
	assert.Equal(t, "identity_invalid", body["error"])
	assert.Equal(t, "Caller identity invalid", body["message"])
}

func TestMCP_IdentitySourceError_ToolError(t *testing.T) {
	svc := &mockBrokerService{}
	ids := &mockIdentitySource{
		sessErr: domain.NewBrokerError(domain.ErrCategoryIdentityInvalid, errors.New("degraded state")),
	}
	srv := newTestMCPServer(t, svc, ids)

	result, err := callSecretGet(t, srv, map[string]any{
		"path": "payments/db-password",
	})
	require.NoError(t, err)
	assert.True(t, result.IsError)

	text := result.Content[0].(mcp.TextContent).Text
	var body map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(text), &body))
	assert.Equal(t, "identity_invalid", body["error"])
}

func TestMCP_AuthorizationError_IsError(t *testing.T) {
	svc := &mockBrokerService{
		accessErr: domain.NewBrokerError(domain.ErrCategoryAuthorization, nil),
	}
	ids := &mockIdentitySource{
		session: secret.SessionContext{ClientID: "client-1", SessionID: "sess-001"},
	}
	srv := newTestMCPServer(t, svc, ids)

	result, err := callSecretGet(t, srv, map[string]any{
		"path": "admin/master-key",
	})
	require.NoError(t, err)
	assert.True(t, result.IsError)

	text := result.Content[0].(mcp.TextContent).Text
	var body map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(text), &body))
	assert.Equal(t, "authorization_denied", body["error"])
	assert.Equal(t, "Access denied", body["message"])
}

func TestMCP_NotFoundError_IsError(t *testing.T) {
	svc := &mockBrokerService{
		accessErr: domain.NewBrokerError(domain.ErrCategoryNotFound, nil),
	}
	ids := &mockIdentitySource{
		session: secret.SessionContext{ClientID: "client-1", SessionID: "sess-001"},
	}
	srv := newTestMCPServer(t, svc, ids)

	result, err := callSecretGet(t, srv, map[string]any{
		"path": "missing/secret",
	})
	require.NoError(t, err)
	assert.True(t, result.IsError)

	text := result.Content[0].(mcp.TextContent).Text
	var body map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(text), &body))
	assert.Equal(t, "secret_not_found", body["error"])
}

func TestMCP_SizeExceededError_IsError(t *testing.T) {
	svc := &mockBrokerService{
		accessErr: domain.NewBrokerError(domain.ErrCategorySizeExceeded, nil),
	}
	ids := &mockIdentitySource{
		session: secret.SessionContext{ClientID: "client-1", SessionID: "sess-001"},
	}
	srv := newTestMCPServer(t, svc, ids)

	result, err := callSecretGet(t, srv, map[string]any{
		"path": "huge/secret",
	})
	require.NoError(t, err)
	assert.True(t, result.IsError)

	text := result.Content[0].(mcp.TextContent).Text
	var body map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(text), &body))
	assert.Equal(t, "size_exceeded", body["error"])
}

func TestMCP_InternalError_IsError(t *testing.T) {
	svc := &mockBrokerService{
		accessErr: domain.NewBrokerError(domain.ErrCategoryInternal, nil),
	}
	ids := &mockIdentitySource{
		session: secret.SessionContext{ClientID: "client-1", SessionID: "sess-001"},
	}
	srv := newTestMCPServer(t, svc, ids)

	result, err := callSecretGet(t, srv, map[string]any{
		"path": "broken/secret",
	})
	require.NoError(t, err)
	assert.True(t, result.IsError)

	text := result.Content[0].(mcp.TextContent).Text
	var body map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(text), &body))
	assert.Equal(t, "internal_error", body["error"])
}

func TestMCP_DependencyError_IsError(t *testing.T) {
	svc := &mockBrokerService{
		accessErr: domain.NewBrokerError(domain.ErrCategoryDependencyUnavail, nil),
	}
	ids := &mockIdentitySource{
		session: secret.SessionContext{ClientID: "client-1", SessionID: "sess-001"},
	}
	srv := newTestMCPServer(t, svc, ids)

	result, err := callSecretGet(t, srv, map[string]any{
		"path": "payments/db-password",
	})
	require.NoError(t, err)
	assert.True(t, result.IsError)

	text := result.Content[0].(mcp.TextContent).Text
	var body map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(text), &body))
	assert.Equal(t, "dependency_unavailable", body["error"])
}

func TestMCP_NilArguments_JSONRPCError(t *testing.T) {
	svc := &mockBrokerService{}
	ids := &mockIdentitySource{
		session: secret.SessionContext{ClientID: "client-1", SessionID: "sess-001"},
	}
	srv := newTestMCPServer(t, svc, ids)

	_, err := callSecretGet(t, srv, nil)
	require.Error(t, err, "expected JSON-RPC error for nil arguments, not a tool result")
	assert.Contains(t, err.Error(), "invalid params")
}

func TestMCP_ToolDescription_UpdatedForIdentity(t *testing.T) {
	svc := &mockBrokerService{}
	ids := &mockIdentitySource{}
	tool, _ := SecretGetTool(svc, ids, zap.NewNop())

	assert.Contains(t, tool.Description, "caller identity",
		"tool description should reference pre-bound caller identity")
	assert.NotContains(t, tool.Description, "session token",
		"tool description should not reference session token")
}

// --- Phase 11 (T084): json.Marshal Failure Handling ---

func TestMarshalOrFallback_ValidInput(t *testing.T) {
	result := marshalOrFallback(errorResult{
		Error:         "test_error",
		Message:       "test message",
		CorrelationID: "corr-123",
	}, zap.NewNop())

	var parsed map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(result), &parsed))
	assert.Equal(t, "test_error", parsed["error"])
	assert.Equal(t, "test message", parsed["message"])
	assert.Equal(t, "corr-123", parsed["correlationId"])
}

func TestMarshalOrFallback_InvalidInput_ReturnsFallback(t *testing.T) {
	unmarshallable := map[string]interface{}{
		"bad": make(chan int),
	}

	result := marshalOrFallback(unmarshallable, zap.NewNop())
	assert.Equal(t, fallbackErrorJSON, result)

	var parsed map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(result), &parsed),
		"fallback must be valid JSON")
	assert.Equal(t, "internal_error", parsed["error"])
}

func mustParseTime(s string) time.Time {
	t0, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t0
}
