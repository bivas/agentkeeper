package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"

	"github.com/bivas/agentkeeper/internal/session/domain"
)

type mockCredentialRepo struct {
	createFn              func(ctx context.Context, cred *domain.ClientCredential) error
	getActiveByClientIDFn func(ctx context.Context, clientID uuid.UUID) ([]domain.ClientCredential, error)
	updateLastUsedFn      func(ctx context.Context, id uuid.UUID, at time.Time) error
}

func (m *mockCredentialRepo) Create(ctx context.Context, cred *domain.ClientCredential) error {
	if m.createFn != nil {
		return m.createFn(ctx, cred)
	}
	return nil
}

func (m *mockCredentialRepo) GetActiveByClientID(ctx context.Context, clientID uuid.UUID) ([]domain.ClientCredential, error) {
	if m.getActiveByClientIDFn != nil {
		return m.getActiveByClientIDFn(ctx, clientID)
	}
	return nil, nil
}

func (m *mockCredentialRepo) UpdateLastUsed(ctx context.Context, id uuid.UUID, at time.Time) error {
	if m.updateLastUsedFn != nil {
		return m.updateLastUsedFn(ctx, id, at)
	}
	return nil
}

func TestAuthenticator_ValidSecret(t *testing.T) {
	secret := "my-secret-value"
	hash, err := bcrypt.GenerateFromPassword([]byte(secret), bcrypt.DefaultCost)
	require.NoError(t, err)

	credID := uuid.New()
	clientID := uuid.New()
	var updatedID uuid.UUID

	repo := &mockCredentialRepo{
		getActiveByClientIDFn: func(_ context.Context, id uuid.UUID) ([]domain.ClientCredential, error) {
			assert.Equal(t, clientID, id)
			return []domain.ClientCredential{
				{ID: credID, ClientID: clientID, SecretHash: string(hash), Status: domain.CredentialStatusActive},
			}, nil
		},
		updateLastUsedFn: func(_ context.Context, id uuid.UUID, _ time.Time) error {
			updatedID = id
			return nil
		},
	}

	auth := NewAuthenticator(repo, zap.NewNop())
	err = auth.Authenticate(context.Background(), clientID, secret)

	require.NoError(t, err)
	assert.Equal(t, credID, updatedID)
}

func TestAuthenticator_InvalidSecret(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("correct-secret"), bcrypt.DefaultCost)
	require.NoError(t, err)

	repo := &mockCredentialRepo{
		getActiveByClientIDFn: func(_ context.Context, _ uuid.UUID) ([]domain.ClientCredential, error) {
			return []domain.ClientCredential{
				{ID: uuid.New(), SecretHash: string(hash), Status: domain.CredentialStatusActive},
			}, nil
		},
	}

	auth := NewAuthenticator(repo, zap.NewNop())
	err = auth.Authenticate(context.Background(), uuid.New(), "wrong-secret")

	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrUnauthorized)
}

func TestAuthenticator_NoActiveCredentials(t *testing.T) {
	repo := &mockCredentialRepo{
		getActiveByClientIDFn: func(_ context.Context, _ uuid.UUID) ([]domain.ClientCredential, error) {
			return nil, nil
		},
	}

	auth := NewAuthenticator(repo, zap.NewNop())
	err := auth.Authenticate(context.Background(), uuid.New(), "any-secret")

	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrUnauthorized)
}

func TestAuthenticator_MultipleCredentials_SecondMatches(t *testing.T) {
	secret := "matching-secret"
	badHash, _ := bcrypt.GenerateFromPassword([]byte("other-secret"), bcrypt.DefaultCost)
	goodHash, _ := bcrypt.GenerateFromPassword([]byte(secret), bcrypt.DefaultCost)

	matchingCredID := uuid.New()
	var updatedID uuid.UUID

	repo := &mockCredentialRepo{
		getActiveByClientIDFn: func(_ context.Context, _ uuid.UUID) ([]domain.ClientCredential, error) {
			return []domain.ClientCredential{
				{ID: uuid.New(), SecretHash: string(badHash), Status: domain.CredentialStatusActive},
				{ID: matchingCredID, SecretHash: string(goodHash), Status: domain.CredentialStatusActive},
			}, nil
		},
		updateLastUsedFn: func(_ context.Context, id uuid.UUID, _ time.Time) error {
			updatedID = id
			return nil
		},
	}

	auth := NewAuthenticator(repo, zap.NewNop())
	err := auth.Authenticate(context.Background(), uuid.New(), secret)

	require.NoError(t, err)
	assert.Equal(t, matchingCredID, updatedID)
}
