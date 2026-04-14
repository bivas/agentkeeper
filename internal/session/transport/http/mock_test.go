package http

import (
	"context"

	"github.com/google/uuid"

	"github.com/bivas/agentkeeper/internal/session/domain"
)

type mockSessionService struct {
	createFn         func(ctx context.Context, clientID uuid.UUID, secret string) (*domain.Session, string, error)
	validateFn       func(ctx context.Context, token string) (*domain.ValidationResult, error)
	refreshFn        func(ctx context.Context, sessionID uuid.UUID) (*domain.Session, error)
	revokeByClientFn func(ctx context.Context, clientID uuid.UUID) (int, error)
	getFn            func(ctx context.Context, sessionID uuid.UUID) (*domain.Session, error)
	sweepExpiredFn   func(ctx context.Context) (int, error)
}

func (m *mockSessionService) Create(ctx context.Context, clientID uuid.UUID, secret string) (*domain.Session, string, error) {
	if m.createFn != nil {
		return m.createFn(ctx, clientID, secret)
	}
	return nil, "", nil
}

func (m *mockSessionService) Validate(ctx context.Context, token string) (*domain.ValidationResult, error) {
	if m.validateFn != nil {
		return m.validateFn(ctx, token)
	}
	return &domain.ValidationResult{Valid: false, DenialReason: "not implemented"}, nil
}

func (m *mockSessionService) Refresh(ctx context.Context, sessionID uuid.UUID) (*domain.Session, error) {
	if m.refreshFn != nil {
		return m.refreshFn(ctx, sessionID)
	}
	return nil, domain.ErrNotFound
}

func (m *mockSessionService) RevokeByClient(ctx context.Context, clientID uuid.UUID) (int, error) {
	if m.revokeByClientFn != nil {
		return m.revokeByClientFn(ctx, clientID)
	}
	return 0, nil
}

func (m *mockSessionService) Get(ctx context.Context, sessionID uuid.UUID) (*domain.Session, error) {
	if m.getFn != nil {
		return m.getFn(ctx, sessionID)
	}
	return nil, domain.ErrNotFound
}

func (m *mockSessionService) SweepExpired(ctx context.Context) (int, error) {
	if m.sweepExpiredFn != nil {
		return m.sweepExpiredFn(ctx)
	}
	return 0, nil
}

type mockCredentialService struct {
	createFn func(ctx context.Context, clientID uuid.UUID) (*domain.ClientCredential, string, error)
}

func (m *mockCredentialService) CreateCredential(ctx context.Context, clientID uuid.UUID) (*domain.ClientCredential, string, error) {
	if m.createFn != nil {
		return m.createFn(ctx, clientID)
	}
	return nil, "", nil
}
