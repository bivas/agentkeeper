package service

import (
	"context"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/bivas/agentkeeper/internal/session/domain"
)

type authenticator struct {
	creds domain.CredentialRepository
}

// NewAuthenticator returns an Authenticator that verifies secrets against active credentials.
func NewAuthenticator(creds domain.CredentialRepository) domain.Authenticator {
	return &authenticator{creds: creds}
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
			_ = a.creds.UpdateLastUsed(ctx, c.ID, time.Now().UTC())
			return nil
		}
	}

	return domain.ErrUnauthorized
}
