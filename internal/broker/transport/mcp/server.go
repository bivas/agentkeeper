// Package mcp implements the secret-broker MCP stdio transport.
package mcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/broker/domain"
	"github.com/bivas/agentkeeper/pkg/secret"
)

type successResult struct {
	Value         string `json:"value"`
	CorrelationID string `json:"correlationId"`
	AccessedAt    string `json:"accessedAt"`
}

type errorResult struct {
	Error         string `json:"error"`
	Message       string `json:"message"`
	CorrelationID string `json:"correlationId"`
}

const fallbackErrorJSON = `{"error":"internal_error","message":"Internal server error","correlationId":"unknown"}`

func marshalOrFallback(v any, logger *zap.Logger) string {
	data, err := json.Marshal(v)
	if err != nil {
		logger.Error("mcp.json_marshal_failed", zap.Error(err))
		return fallbackErrorJSON
	}
	return string(data)
}

// SecretGetTool returns the agentkeeper_secret_get tool definition and its handler.
// The identity source provides authentication transparently — the tool schema
// has only a path parameter. No session_token is required.
func SecretGetTool(svc domain.BrokerService, ids domain.IdentitySource, logger *zap.Logger) (mcp.Tool, server.ToolHandlerFunc) {
	tool := mcp.NewTool("agentkeeper_secret_get",
		mcp.WithDescription("Retrieve a secret by path. Authentication is handled by the server's pre-bound caller identity."),
		mcp.WithString("path",
			mcp.Description("The logical path of the secret (e.g., 'payments/db-password')"),
			mcp.Required(),
		),
	)

	handler := func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := req.GetArguments()
		if args == nil {
			return nil, fmt.Errorf("%w: missing required parameter: path", mcp.ErrInvalidParams)
		}

		path, _ := args["path"].(string)
		if path == "" {
			return nil, fmt.Errorf("%w: missing required parameter: path", mcp.ErrInvalidParams)
		}

		sc, err := ids.CurrentSession()
		if err != nil {
			var brokerErr *domain.BrokerError
			if errors.As(err, &brokerErr) {
				correlationID := uuid.New().String()
				errBody := errorResult{
					Error:         string(brokerErr.Category),
					Message:       brokerErr.Message,
					CorrelationID: correlationID,
				}
				text := marshalOrFallback(errBody, logger)
				return &mcp.CallToolResult{
					Content: []mcp.Content{mcp.TextContent{Type: "text", Text: text}},
					IsError: true,
				}, nil
			}
			logger.Error("mcp.tool.identity_error", zap.Error(err))
			correlationID := uuid.New().String()
			errBody := errorResult{
				Error:         string(domain.ErrCategoryIdentityInvalid),
				Message:       "Caller identity invalid",
				CorrelationID: correlationID,
			}
			text := marshalOrFallback(errBody, logger)
			return &mcp.CallToolResult{
				Content: []mcp.Content{mcp.TextContent{Type: "text", Text: text}},
				IsError: true,
			}, nil
		}

		correlationID := uuid.New().String()
		accessReq := domain.AccessRequest{
			SecretPath:    path,
			CorrelationID: correlationID,
			IdentityMode:  true,
		}

		ctx = context.WithValue(ctx, domain.TransportKey, "mcp")
		ctx = secret.WithSessionContext(ctx, sc)

		identity := ids.CallerIdentity()
		ctx = domain.WithIdentityMetadata(ctx, domain.IdentityMetadata{
			AuthMethod: "caller_identity",
			KeyPrefix:  identity.KeyPrefix,
			KeyID:      identity.KeyID,
			SessionID:  sc.SessionID,
		})

		resp, err := svc.Access(ctx, accessReq)
		if err != nil {
			var brokerErr *domain.BrokerError
			if errors.As(err, &brokerErr) {
				errBody := errorResult{
					Error:         string(brokerErr.Category),
					Message:       brokerErr.Message,
					CorrelationID: correlationID,
				}
				text := marshalOrFallback(errBody, logger)
				return &mcp.CallToolResult{
					Content: []mcp.Content{mcp.TextContent{Type: "text", Text: text}},
					IsError: true,
				}, nil
			}
			logger.Error("mcp.tool.unexpected_error", zap.Error(err), zap.String("correlation_id", correlationID))
			errBody := errorResult{
				Error:         string(domain.ErrCategoryInternal),
				Message:       "Internal server error",
				CorrelationID: correlationID,
			}
			text := marshalOrFallback(errBody, logger)
			return &mcp.CallToolResult{
				Content: []mcp.Content{mcp.TextContent{Type: "text", Text: text}},
				IsError: true,
			}, nil
		}

		result := successResult{
			Value:         base64.StdEncoding.EncodeToString(resp.Value),
			CorrelationID: resp.CorrelationID,
			AccessedAt:    resp.AccessedAt.Format(time.RFC3339),
		}
		text := marshalOrFallback(result, logger)
		return mcp.NewToolResultText(text), nil
	}

	return tool, handler
}

// NewMCPServer creates a fully configured MCP server with the secret-get tool.
func NewMCPServer(svc domain.BrokerService, ids domain.IdentitySource, logger *zap.Logger) *server.MCPServer {
	mcpSrv := server.NewMCPServer("agentkeeper-secret-broker", "1.0.0")
	tool, handler := SecretGetTool(svc, ids, logger)
	mcpSrv.AddTool(tool, handler)
	return mcpSrv
}

// RunStdio starts the MCP server in stdio mode using os.Stdin/os.Stdout
// and blocks until the context is cancelled.
func RunStdio(ctx context.Context, svc domain.BrokerService, ids domain.IdentitySource, logger *zap.Logger) error {
	mcpSrv := NewMCPServer(svc, ids, logger)
	stdioSrv := server.NewStdioServer(mcpSrv)
	logger.Info("MCP stdio server starting")
	err := stdioSrv.Listen(ctx, os.Stdin, os.Stdout)
	if err != nil {
		return fmt.Errorf("mcp stdio server error: %w", err)
	}
	return nil
}
