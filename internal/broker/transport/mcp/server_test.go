package mcp

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/mcptest"
	mcpserver "github.com/mark3labs/mcp-go/server"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/broker/domain"
)

type mockBrokerService struct {
	accessResp *domain.AccessResponse
	accessErr  error
	lastReq    domain.AccessRequest
}

func (m *mockBrokerService) Access(_ context.Context, req domain.AccessRequest) (*domain.AccessResponse, error) {
	m.lastReq = req
	return m.accessResp, m.accessErr
}

func (m *mockBrokerService) Health(_ context.Context) domain.HealthReport {
	return domain.HealthReport{Healthy: true}
}

func newTestMCPServer(t *testing.T, svc domain.BrokerService) *mcptest.Server {
	t.Helper()
	tool, handler := SecretGetTool(svc, zap.NewNop())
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

func TestMCP_ValidToolCall_Success(t *testing.T) {
	svc := &mockBrokerService{
		accessResp: &domain.AccessResponse{
			Value:         []byte("s3cret"),
			CorrelationID: "corr-001",
			AccessedAt:    mustParseTime("2026-04-14T12:00:00Z"),
		},
	}
	srv := newTestMCPServer(t, svc)

	result, err := callSecretGet(t, srv, map[string]any{
		"session_token": "valid-token",
		"path":          "payments/db-password",
	})
	require.NoError(t, err)
	assert.False(t, result.IsError, "expected success result")
	require.Len(t, result.Content, 1)

	text := result.Content[0].(mcp.TextContent).Text
	var body map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(text), &body))
	assert.Equal(t, "czNjcmV0", body["value"]) // base64("s3cret")
	assert.NotEmpty(t, body["correlationId"])
	assert.Equal(t, "2026-04-14T12:00:00Z", body["accessedAt"])

	assert.Equal(t, "valid-token", svc.lastReq.SessionToken)
	assert.Equal(t, "payments/db-password", svc.lastReq.SecretPath)
	assert.NotEmpty(t, svc.lastReq.CorrelationID)
}

func TestMCP_MissingSessionToken_Error(t *testing.T) {
	svc := &mockBrokerService{}
	srv := newTestMCPServer(t, svc)

	result, err := callSecretGet(t, srv, map[string]any{
		"path": "payments/db-password",
	})
	require.NoError(t, err)
	assert.True(t, result.IsError, "expected error result for missing session_token")

	text := result.Content[0].(mcp.TextContent).Text
	assert.Contains(t, text, "session_token")
}

func TestMCP_MissingPath_Error(t *testing.T) {
	svc := &mockBrokerService{}
	srv := newTestMCPServer(t, svc)

	result, err := callSecretGet(t, srv, map[string]any{
		"session_token": "valid-token",
	})
	require.NoError(t, err)
	assert.True(t, result.IsError, "expected error result for missing path")

	text := result.Content[0].(mcp.TextContent).Text
	assert.Contains(t, text, "path")
}

func TestMCP_AuthenticationError_IsError(t *testing.T) {
	svc := &mockBrokerService{
		accessErr: domain.NewBrokerError(domain.ErrCategoryAuthentication, nil),
	}
	srv := newTestMCPServer(t, svc)

	result, err := callSecretGet(t, srv, map[string]any{
		"session_token": "bad-token",
		"path":          "payments/db-password",
	})
	require.NoError(t, err)
	assert.True(t, result.IsError)

	text := result.Content[0].(mcp.TextContent).Text
	var body map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(text), &body))
	assert.Equal(t, "authentication_failed", body["error"])
	assert.Equal(t, "Authentication failed", body["message"])
	assert.NotEmpty(t, body["correlationId"])
}

func TestMCP_AuthorizationError_IsError(t *testing.T) {
	svc := &mockBrokerService{
		accessErr: domain.NewBrokerError(domain.ErrCategoryAuthorization, nil),
	}
	srv := newTestMCPServer(t, svc)

	result, err := callSecretGet(t, srv, map[string]any{
		"session_token": "valid-token",
		"path":          "admin/master-key",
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
	srv := newTestMCPServer(t, svc)

	result, err := callSecretGet(t, srv, map[string]any{
		"session_token": "valid-token",
		"path":          "missing/secret",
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
	srv := newTestMCPServer(t, svc)

	result, err := callSecretGet(t, srv, map[string]any{
		"session_token": "valid-token",
		"path":          "huge/secret",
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
	srv := newTestMCPServer(t, svc)

	result, err := callSecretGet(t, srv, map[string]any{
		"session_token": "valid-token",
		"path":          "broken/secret",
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
	srv := newTestMCPServer(t, svc)

	result, err := callSecretGet(t, srv, map[string]any{
		"session_token": "valid-token",
		"path":          "payments/db-password",
	})
	require.NoError(t, err)
	assert.True(t, result.IsError)

	text := result.Content[0].(mcp.TextContent).Text
	var body map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(text), &body))
	assert.Equal(t, "dependency_unavailable", body["error"])
}

func TestMCP_NilArguments_Error(t *testing.T) {
	svc := &mockBrokerService{}
	srv := newTestMCPServer(t, svc)

	result, err := callSecretGet(t, srv, nil)
	require.NoError(t, err)
	assert.True(t, result.IsError, "expected error for nil arguments")
}

func mustParseTime(s string) time.Time {
	t0, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t0
}
