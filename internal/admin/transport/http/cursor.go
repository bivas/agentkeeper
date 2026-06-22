package http

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/bivas/agentkeeper/internal/admin/domain"
)

type cursorPayload struct {
	C string `json:"c"`
	I string `json:"i"`
}

func encodeCursor(c domain.ClientCursor) string {
	payload := cursorPayload{
		C: c.CreatedAt.UTC().Format(time.RFC3339Nano),
		I: c.ID.String(),
	}
	b, _ := json.Marshal(payload)
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeCursor(token string) (domain.ClientCursor, error) {
	if token == "" {
		return domain.ClientCursor{}, errors.New("empty cursor")
	}

	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return domain.ClientCursor{}, fmt.Errorf("invalid base64: %w", err)
	}

	var payload cursorPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return domain.ClientCursor{}, fmt.Errorf("invalid json: %w", err)
	}
	if payload.C == "" || payload.I == "" {
		return domain.ClientCursor{}, errors.New("missing cursor field")
	}

	createdAt, err := time.Parse(time.RFC3339Nano, payload.C)
	if err != nil {
		return domain.ClientCursor{}, fmt.Errorf("invalid timestamp: %w", err)
	}

	id, err := uuid.Parse(payload.I)
	if err != nil {
		return domain.ClientCursor{}, fmt.Errorf("invalid uuid: %w", err)
	}

	return domain.ClientCursor{CreatedAt: createdAt, ID: id}, nil
}
