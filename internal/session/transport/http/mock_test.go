package http

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/bivas/agentkeeper/internal/session/domain"
)

type mockSessionService struct {
	createFn         func(ctx context.Context, clientID uuid.UUID, secret string, ttl time.Duration, rotatesFrom uuid.UUID) (*domain.Session, string, error)
	validateFn       func(ctx context.Context, token string) (*domain.ValidationResult, error)
	refreshFn        func(ctx context.Context, sessionID uuid.UUID) (*domain.Session, error)
	revokeByClientFn func(ctx context.Context, clientID uuid.UUID) (int, error)
	revokeFn         func(ctx context.Context, sessionID uuid.UUID) (*domain.Session, error)
	getFn            func(ctx context.Context, sessionID uuid.UUID) (*domain.Session, error)
	sweepExpiredFn   func(ctx context.Context) (int, error)
	listFn           func(ctx context.Context, filter domain.SessionFilter) (*domain.SessionPage, error)
}

func (m *mockSessionService) Create(ctx context.Context, clientID uuid.UUID, secret string, ttl time.Duration, rotatesFrom uuid.UUID) (*domain.Session, string, error) {
	if m.createFn != nil {
		return m.createFn(ctx, clientID, secret, ttl, rotatesFrom)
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

func (m *mockSessionService) Revoke(ctx context.Context, sessionID uuid.UUID) (*domain.Session, error) {
	if m.revokeFn != nil {
		return m.revokeFn(ctx, sessionID)
	}
	return nil, domain.ErrNotFound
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

func (m *mockSessionService) List(ctx context.Context, filter domain.SessionFilter) (*domain.SessionPage, error) {
	if m.listFn != nil {
		return m.listFn(ctx, filter)
	}
	return nil, nil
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

type mockAPIKeyService struct {
	createFn  func(ctx context.Context, clientID uuid.UUID, expiresAt *time.Time) (*domain.APIKey, string, error)
	listFn    func(ctx context.Context, clientID uuid.UUID) ([]domain.APIKey, error)
	revokeFn  func(ctx context.Context, keyID uuid.UUID) error
	resolveFn func(ctx context.Context, rawKey string) (*domain.ResolvedIdentity, error)
}

func (m *mockAPIKeyService) Create(ctx context.Context, clientID uuid.UUID, expiresAt *time.Time) (*domain.APIKey, string, error) {
	if m.createFn != nil {
		return m.createFn(ctx, clientID, expiresAt)
	}
	return nil, "", nil
}

func (m *mockAPIKeyService) List(ctx context.Context, clientID uuid.UUID) ([]domain.APIKey, error) {
	if m.listFn != nil {
		return m.listFn(ctx, clientID)
	}
	return nil, nil
}

func (m *mockAPIKeyService) Revoke(ctx context.Context, keyID uuid.UUID) error {
	if m.revokeFn != nil {
		return m.revokeFn(ctx, keyID)
	}
	return nil
}

func (m *mockAPIKeyService) Resolve(ctx context.Context, rawKey string) (*domain.ResolvedIdentity, error) {
	if m.resolveFn != nil {
		return m.resolveFn(ctx, rawKey)
	}
	return nil, domain.ErrKeyNotFound
}
