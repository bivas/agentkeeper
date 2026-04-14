package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/bivas/agentkeeper/internal/session/domain"
)

// CredentialServiceImpl implements domain.CredentialService.
type CredentialServiceImpl struct {
	creds domain.CredentialRepository
}

// NewCredentialService creates a CredentialService backed by the given repository.
func NewCredentialService(creds domain.CredentialRepository) domain.CredentialService {
	return &CredentialServiceImpl{creds: creds}
}

// CreateCredential generates a new credential for the client, persists it, and returns the plaintext secret.
func (s *CredentialServiceImpl) CreateCredential(ctx context.Context, clientID uuid.UUID) (*domain.ClientCredential, string, error) {
	if clientID == uuid.Nil {
		return nil, "", domain.NewValidationError(domain.FieldError{
			Field: "clientId", Message: "must be a valid non-zero UUID",
		})
	}

	secretBytes := make([]byte, 32)
	if _, err := rand.Read(secretBytes); err != nil {
		return nil, "", fmt.Errorf("%w: generate credential secret: %w", domain.ErrInfrastructure, err)
	}
	plainSecret := hex.EncodeToString(secretBytes)

	hash, err := bcrypt.GenerateFromPassword([]byte(plainSecret), bcrypt.DefaultCost)
	if err != nil {
		return nil, "", fmt.Errorf("%w: hash credential secret: %w", domain.ErrInfrastructure, err)
	}

	now := time.Now().UTC()
	cred := &domain.ClientCredential{
		ID:         uuid.New(),
		ClientID:   clientID,
		SecretHash: string(hash),
		Status:     domain.CredentialStatusActive,
		CreatedAt:  now,
	}

	if err := s.creds.Create(ctx, cred); err != nil {
		return nil, "", err
	}

	return cred, plainSecret, nil
}
