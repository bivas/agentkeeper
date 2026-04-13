package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/internal/session/domain"
)

type mockSessionRepo struct {
	createFn             func(ctx context.Context, session *domain.Session) error
	getByIDFn            func(ctx context.Context, id uuid.UUID) (*domain.Session, error)
	getByTokenHashFn     func(ctx context.Context, tokenHash string) (*domain.Session, error)
	updateLastActivityFn func(ctx context.Context, id uuid.UUID, at time.Time) error
	refreshExpiryFn      func(ctx context.Context, id uuid.UUID, newExpiresAt time.Time) error
	revokeByClientFn     func(ctx context.Context, clientID uuid.UUID) (int, error)
	sweepExpiredFn       func(ctx context.Context) ([]uuid.UUID, error)
}

func (m *mockSessionRepo) Create(ctx context.Context, session *domain.Session) error {
	if m.createFn != nil {
		return m.createFn(ctx, session)
	}
	return nil
}

func (m *mockSessionRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.Session, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return nil, domain.ErrNotFound
}

func (m *mockSessionRepo) GetByTokenHash(ctx context.Context, tokenHash string) (*domain.Session, error) {
	if m.getByTokenHashFn != nil {
		return m.getByTokenHashFn(ctx, tokenHash)
	}
	return nil, domain.ErrNotFound
}

func (m *mockSessionRepo) UpdateLastActivity(ctx context.Context, id uuid.UUID, at time.Time) error {
	if m.updateLastActivityFn != nil {
		return m.updateLastActivityFn(ctx, id, at)
	}
	return nil
}

func (m *mockSessionRepo) RefreshExpiry(ctx context.Context, id uuid.UUID, newExpiresAt time.Time) error {
	if m.refreshExpiryFn != nil {
		return m.refreshExpiryFn(ctx, id, newExpiresAt)
	}
	return nil
}

func (m *mockSessionRepo) RevokeByClient(ctx context.Context, clientID uuid.UUID) (int, error) {
	if m.revokeByClientFn != nil {
		return m.revokeByClientFn(ctx, clientID)
	}
	return 0, nil
}

func (m *mockSessionRepo) SweepExpired(ctx context.Context) ([]uuid.UUID, error) {
	if m.sweepExpiredFn != nil {
		return m.sweepExpiredFn(ctx)
	}
	return nil, nil
}

type mockAuthenticator struct {
	authenticateFn func(ctx context.Context, clientID uuid.UUID, secret string) error
}

func (m *mockAuthenticator) Authenticate(ctx context.Context, clientID uuid.UUID, secret string) error {
	if m.authenticateFn != nil {
		return m.authenticateFn(ctx, clientID, secret)
	}
	return nil
}

type mockRegistryClient struct {
	getClientFn func(ctx context.Context, clientID uuid.UUID) (*domain.RegistryClient, error)
}

func (m *mockRegistryClient) GetClient(ctx context.Context, clientID uuid.UUID) (*domain.RegistryClient, error) {
	if m.getClientFn != nil {
		return m.getClientFn(ctx, clientID)
	}
	return &domain.RegistryClient{ID: clientID, Status: "active", Roles: []string{"reader"}}, nil
}

type mockCache struct {
	getFn                func(tokenHash string) (*domain.CacheEntry, bool)
	storeFn              func(entry *domain.CacheEntry)
	invalidateByClientFn func(clientID uuid.UUID)
}

func (m *mockCache) Get(tokenHash string) (*domain.CacheEntry, bool) {
	if m.getFn != nil {
		return m.getFn(tokenHash)
	}
	return nil, false
}

func (m *mockCache) Store(entry *domain.CacheEntry) {
	if m.storeFn != nil {
		m.storeFn(entry)
	}
}

func (m *mockCache) InvalidateByClient(clientID uuid.UUID) {
	if m.invalidateByClientFn != nil {
		m.invalidateByClientFn(clientID)
	}
}

type mockEmitter struct {
	events []domain.AuditEvent
}

func (m *mockEmitter) Emit(_ context.Context, event domain.AuditEvent) {
	m.events = append(m.events, event)
}

func TestSessionService_Create_Success(t *testing.T) {
	clientID := uuid.New()
	var createdSession *domain.Session

	sessionRepo := &mockSessionRepo{
		createFn: func(_ context.Context, s *domain.Session) error {
			createdSession = s
			return nil
		},
	}
	registry := &mockRegistryClient{
		getClientFn: func(_ context.Context, id uuid.UUID) (*domain.RegistryClient, error) {
			return &domain.RegistryClient{ID: id, Status: "active", Roles: []string{"reader", "writer"}}, nil
		},
	}
	emitter := &mockEmitter{}

	svc := NewSessionService(sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, registry, &mockCache{}, emitter, time.Hour)

	session, token, err := svc.Create(context.Background(), clientID, "my-secret")
	require.NoError(t, err)
	require.NotNil(t, session)
	assert.NotEmpty(t, token)
	assert.Len(t, token, 64)
	assert.Equal(t, clientID, session.ClientID)
	assert.Equal(t, domain.SessionStatusActive, session.Status)
	assert.NotEqual(t, uuid.Nil, session.ID)

	require.NotNil(t, createdSession)
	assert.Equal(t, clientID, createdSession.ClientID)
	assert.NotEmpty(t, createdSession.TokenHash)
	assert.Len(t, createdSession.TokenHash, 64)
	assert.NotEqual(t, token, createdSession.TokenHash)

	require.Len(t, emitter.events, 1)
	assert.Equal(t, "session.create", emitter.events[0].Action)
	assert.Equal(t, "success", emitter.events[0].Result)
}

func TestSessionService_Create_AuthenticationFails(t *testing.T) {
	emitter := &mockEmitter{}
	svc := NewSessionService(
		&mockSessionRepo{}, &mockCredentialRepo{},
		&mockAuthenticator{
			authenticateFn: func(_ context.Context, _ uuid.UUID, _ string) error {
				return domain.ErrUnauthorized
			},
		},
		&mockRegistryClient{}, &mockCache{}, emitter, time.Hour,
	)

	_, _, err := svc.Create(context.Background(), uuid.New(), "bad-secret")
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrUnauthorized)

	require.Len(t, emitter.events, 1)
	assert.Equal(t, "session.create-denied", emitter.events[0].Action)
	assert.Equal(t, "denied", emitter.events[0].Result)
}

func TestSessionService_Create_ClientNotActive(t *testing.T) {
	emitter := &mockEmitter{}
	svc := NewSessionService(
		&mockSessionRepo{}, &mockCredentialRepo{}, &mockAuthenticator{},
		&mockRegistryClient{
			getClientFn: func(_ context.Context, _ uuid.UUID) (*domain.RegistryClient, error) {
				return nil, domain.ErrClientNotActive
			},
		},
		&mockCache{}, emitter, time.Hour,
	)

	_, _, err := svc.Create(context.Background(), uuid.New(), "secret")
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrClientNotActive)

	require.Len(t, emitter.events, 1)
	assert.Equal(t, "session.create-denied", emitter.events[0].Action)
}

func TestSessionService_Create_RegistryInfraFailure(t *testing.T) {
	svc := NewSessionService(
		&mockSessionRepo{}, &mockCredentialRepo{}, &mockAuthenticator{},
		&mockRegistryClient{
			getClientFn: func(_ context.Context, _ uuid.UUID) (*domain.RegistryClient, error) {
				return nil, domain.ErrInfrastructure
			},
		},
		&mockCache{}, &mockEmitter{}, time.Hour,
	)

	_, _, err := svc.Create(context.Background(), uuid.New(), "secret")
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrInfrastructure)
}

func TestSessionService_Create_SessionTTLApplied(t *testing.T) {
	ttl := 2 * time.Hour
	var createdSession *domain.Session

	sessionRepo := &mockSessionRepo{
		createFn: func(_ context.Context, s *domain.Session) error {
			createdSession = s
			return nil
		},
	}

	svc := NewSessionService(sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, &mockEmitter{}, ttl)

	session, _, err := svc.Create(context.Background(), uuid.New(), "secret")
	require.NoError(t, err)

	expectedExpiry := session.CreatedAt.Add(ttl)
	assert.WithinDuration(t, expectedExpiry, createdSession.ExpiresAt, time.Second)
}
