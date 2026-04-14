package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/bivas/agentkeeper/internal/session/domain"
)

func TestCredentialService_CreateCredential_Success(t *testing.T) {
	clientID := uuid.New()
	var createdCred *domain.ClientCredential

	repo := &mockCredentialRepo{
		createFn: func(_ context.Context, cred *domain.ClientCredential) error {
			createdCred = cred
			return nil
		},
	}

	svc := NewCredentialService(repo)

	cred, plainSecret, err := svc.CreateCredential(context.Background(), clientID)

	require.NoError(t, err)
	require.NotNil(t, cred)
	assert.Equal(t, clientID, cred.ClientID)
	assert.Equal(t, domain.CredentialStatusActive, cred.Status)
	assert.NotEqual(t, uuid.Nil, cred.ID)
	assert.NotEmpty(t, cred.SecretHash)
	assert.NotEmpty(t, plainSecret)
	assert.False(t, cred.CreatedAt.IsZero())

	err = bcrypt.CompareHashAndPassword([]byte(cred.SecretHash), []byte(plainSecret))
	assert.NoError(t, err)

	require.NotNil(t, createdCred)
	assert.Equal(t, cred.ID, createdCred.ID)
}

func TestCredentialService_CreateCredential_RepoError(t *testing.T) {
	repoErr := errors.New("connection refused")
	repo := &mockCredentialRepo{
		createFn: func(_ context.Context, _ *domain.ClientCredential) error {
			return repoErr
		},
	}

	svc := NewCredentialService(repo)

	cred, plainSecret, err := svc.CreateCredential(context.Background(), uuid.New())

	require.Error(t, err)
	assert.Nil(t, cred)
	assert.Empty(t, plainSecret)
	assert.ErrorIs(t, err, repoErr)
}

func TestCredentialService_CreateCredential_NilClientID(t *testing.T) {
	repo := &mockCredentialRepo{}
	svc := NewCredentialService(repo)

	cred, plainSecret, err := svc.CreateCredential(context.Background(), uuid.Nil)

	require.Error(t, err)
	assert.Nil(t, cred)
	assert.Empty(t, plainSecret)
	assert.True(t, domain.IsValidationError(err))
}
