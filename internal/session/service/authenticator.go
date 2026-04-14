package service

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"

	"github.com/bivas/agentkeeper/internal/session/domain"
)

type authenticator struct {
	creds  domain.CredentialRepository
	logger *zap.Logger
}

// NewAuthenticator returns an Authenticator that verifies secrets against active credentials.
func NewAuthenticator(creds domain.CredentialRepository, logger *zap.Logger) domain.Authenticator {
	return &authenticator{creds: creds, logger: logger}
}

func (a *authenticator) Authenticate(ctx context.Context, clientID uuid.UUID, secret string) error {
	creds, err := a.creds.GetActiveByClientID(ctx, clientID)
	if err != nil {
		return err
	}

	if len(creds) == 0 {
		return domain.ErrUnauthorized
	}

	for _, c := range creds {
		if bcrypt.CompareHashAndPassword([]byte(c.SecretHash), []byte(secret)) == nil {
			if err := a.creds.UpdateLastUsed(ctx, c.ID, time.Now().UTC()); err != nil {
				a.logger.Warn("credential.update_last_used.failed",
					zap.String("credential_id", c.ID.String()),
					zap.String("client_id", clientID.String()),
					zap.Error(err),
				)
			}
			return nil
		}
	}

	return domain.ErrUnauthorized
}
