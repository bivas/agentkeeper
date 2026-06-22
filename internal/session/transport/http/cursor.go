package http

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/session/domain"
)

type cursorPayload struct {
	C string `json:"c"`
	T string `json:"t"`
	I string `json:"i"`
}

func encodeCursor(c *domain.SessionCursor) string {
	if c == nil {
		return ""
	}
	payload := cursorPayload{
		C: c.ClientID.String(),
		T: c.CreatedAt.UTC().Format(time.RFC3339Nano),
		I: c.ID.String(),
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		responseLogger.Error("failed to encode next-page cursor", zap.Error(err))
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(raw)
}

func decodeCursor(s string) (*domain.SessionCursor, error) {
	if s == "" {
		return nil, fmt.Errorf("cursor: empty")
	}

	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("cursor: invalid base64: %w", err)
	}

	var payload cursorPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("cursor: invalid json: %w", err)
	}

	if payload.C == "" || payload.T == "" || payload.I == "" {
		return nil, fmt.Errorf("cursor: missing required fields")
	}

	clientID, err := uuid.Parse(payload.C)
	if err != nil {
		return nil, fmt.Errorf("cursor: invalid client id: %w", err)
	}

	createdAt, err := time.Parse(time.RFC3339Nano, payload.T)
	if err != nil {
		createdAt, err = time.Parse(time.RFC3339, payload.T)
		if err != nil {
			return nil, fmt.Errorf("cursor: invalid timestamp: %w", err)
		}
	}

	id, err := uuid.Parse(payload.I)
	if err != nil {
		return nil, fmt.Errorf("cursor: invalid session id: %w", err)
	}

	return &domain.SessionCursor{
		ClientID:  clientID,
		CreatedAt: createdAt.UTC(),
		ID:        id,
	}, nil
}
