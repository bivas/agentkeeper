package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/metric/noop"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	traceNoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/session/domain"
	"github.com/bivas/agentkeeper/pkg/audit"
	"github.com/bivas/agentkeeper/pkg/operator"
)

type mockSessionRepo struct {
	createFn             func(ctx context.Context, session *domain.Session) error
	getByIDFn            func(ctx context.Context, id uuid.UUID) (*domain.Session, error)
	getByTokenHashFn     func(ctx context.Context, tokenHash string) (*domain.Session, error)
	updateLastActivityFn func(ctx context.Context, id uuid.UUID, at time.Time) error
	refreshExpiryFn      func(ctx context.Context, id uuid.UUID, newExpiresAt time.Time) error
	revokeByClientFn     func(ctx context.Context, clientID uuid.UUID) ([]uuid.UUID, error)
	revokeByIDFn         func(ctx context.Context, id uuid.UUID) (*domain.Session, bool, error)
	sweepExpiredFn       func(ctx context.Context) ([]uuid.UUID, error)
	listFn               func(ctx context.Context, filter domain.SessionFilter) (*domain.SessionPage, error)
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

func (m *mockSessionRepo) RevokeByClient(ctx context.Context, clientID uuid.UUID) ([]uuid.UUID, error) {
	if m.revokeByClientFn != nil {
		return m.revokeByClientFn(ctx, clientID)
	}
	return nil, nil
}

func (m *mockSessionRepo) RevokeByID(ctx context.Context, id uuid.UUID) (*domain.Session, bool, error) {
	if m.revokeByIDFn != nil {
		return m.revokeByIDFn(ctx, id)
	}
	return nil, false, domain.ErrNotFound
}

func (m *mockSessionRepo) SweepExpired(ctx context.Context) ([]uuid.UUID, error) {
	if m.sweepExpiredFn != nil {
		return m.sweepExpiredFn(ctx)
	}
	return nil, nil
}

func (m *mockSessionRepo) List(ctx context.Context, filter domain.SessionFilter) (*domain.SessionPage, error) {
	if m.listFn != nil {
		return m.listFn(ctx, filter)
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

func mustNewSessionService(t *testing.T, sessions domain.SessionRepository, creds domain.CredentialRepository, auth domain.Authenticator, registry domain.ClientRegistryClient, cache domain.SessionCache, emitter domain.AuditEmitter, ttl time.Duration) domain.SessionService {
	t.Helper()
	svc, err := NewSessionService(sessions, creds, auth, registry, cache, emitter, zap.NewNop(), noop.Meter{}, traceNoop.Tracer{}, ttl)
	require.NoError(t, err)
	return svc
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

	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, registry, &mockCache{}, emitter, time.Hour)

	session, token, err := svc.Create(context.Background(), clientID, "my-secret", 0, uuid.Nil)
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
	svc := mustNewSessionService(t,
		&mockSessionRepo{}, &mockCredentialRepo{},
		&mockAuthenticator{
			authenticateFn: func(_ context.Context, _ uuid.UUID, _ string) error {
				return domain.ErrUnauthorized
			},
		},
		&mockRegistryClient{}, &mockCache{}, emitter, time.Hour,
	)

	_, _, err := svc.Create(context.Background(), uuid.New(), "bad-secret", 0, uuid.Nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrUnauthorized)

	require.Len(t, emitter.events, 1)
	assert.Equal(t, "session.create-denied", emitter.events[0].Action)
	assert.Equal(t, "denied", emitter.events[0].Result)
}

func TestSessionService_Create_ClientNotActive(t *testing.T) {
	emitter := &mockEmitter{}
	svc := mustNewSessionService(t,
		&mockSessionRepo{}, &mockCredentialRepo{}, &mockAuthenticator{},
		&mockRegistryClient{
			getClientFn: func(_ context.Context, _ uuid.UUID) (*domain.RegistryClient, error) {
				return nil, domain.ErrClientNotActive
			},
		},
		&mockCache{}, emitter, time.Hour,
	)

	_, _, err := svc.Create(context.Background(), uuid.New(), "secret", 0, uuid.Nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrClientNotActive)

	require.Len(t, emitter.events, 1)
	assert.Equal(t, "session.create-denied", emitter.events[0].Action)
}

func TestSessionService_Create_RegistryInfraFailure(t *testing.T) {
	svc := mustNewSessionService(t,
		&mockSessionRepo{}, &mockCredentialRepo{}, &mockAuthenticator{},
		&mockRegistryClient{
			getClientFn: func(_ context.Context, _ uuid.UUID) (*domain.RegistryClient, error) {
				return nil, domain.ErrInfrastructure
			},
		},
		&mockCache{}, &mockEmitter{}, time.Hour,
	)

	_, _, err := svc.Create(context.Background(), uuid.New(), "secret", 0, uuid.Nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrInfrastructure)
}

func TestSessionService_Validate_CacheHit(t *testing.T) {
	clientID := uuid.New()
	sessionID := uuid.New()
	expiresAt := time.Now().UTC().Add(time.Hour)

	cache := &mockCache{
		getFn: func(tokenHash string) (*domain.CacheEntry, bool) {
			return &domain.CacheEntry{
				TokenHash: tokenHash,
				SessionID: sessionID,
				ClientID:  clientID,
				Roles:     []string{"reader", "writer"},
				Status:    domain.SessionStatusActive,
				ExpiresAt: expiresAt,
				LoadedAt:  time.Now().UTC(),
			}, true
		},
	}

	var updatedActivityID uuid.UUID
	sessionRepo := &mockSessionRepo{
		updateLastActivityFn: func(_ context.Context, id uuid.UUID, _ time.Time) error {
			updatedActivityID = id
			return nil
		},
	}

	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, cache, &mockEmitter{}, time.Hour)

	result, err := svc.Validate(context.Background(), "a3f8c2e1d4b5a3f8c2e1d4b5a3f8c2e1d4b5a3f8c2e1d4b5a3f8c2e1d4b5a3f8")
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.True(t, result.Valid)
	assert.Equal(t, sessionID, result.SessionID)
	assert.Equal(t, clientID, result.ClientID)
	assert.Equal(t, []string{"reader", "writer"}, result.Roles)
	assert.Equal(t, domain.SessionStatusActive, result.Status)
	assert.True(t, result.RemainingTTL > 0)
	assert.Equal(t, sessionID, updatedActivityID)
}

func TestSessionService_Validate_CacheMiss_DBHit(t *testing.T) {
	clientID := uuid.New()
	sessionID := uuid.New()
	now := time.Now().UTC()
	expiresAt := now.Add(time.Hour)

	cache := &mockCache{}
	var storedEntry *domain.CacheEntry
	cache.storeFn = func(entry *domain.CacheEntry) {
		storedEntry = entry
	}

	sessionRepo := &mockSessionRepo{
		getByTokenHashFn: func(_ context.Context, _ string) (*domain.Session, error) {
			return &domain.Session{
				ID:             sessionID,
				ClientID:       clientID,
				TokenHash:      "somehash",
				Status:         domain.SessionStatusActive,
				CreatedAt:      now,
				ExpiresAt:      expiresAt,
				LastActivityAt: now,
			}, nil
		},
	}

	registry := &mockRegistryClient{
		getClientFn: func(_ context.Context, id uuid.UUID) (*domain.RegistryClient, error) {
			return &domain.RegistryClient{ID: id, Status: "active", Roles: []string{"admin"}}, nil
		},
	}

	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, registry, cache, &mockEmitter{}, time.Hour)

	result, err := svc.Validate(context.Background(), "a3f8c2e1d4b5a3f8c2e1d4b5a3f8c2e1d4b5a3f8c2e1d4b5a3f8c2e1d4b5a3f8")
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.True(t, result.Valid)
	assert.Equal(t, sessionID, result.SessionID)
	assert.Equal(t, clientID, result.ClientID)
	assert.Equal(t, []string{"admin"}, result.Roles)
	assert.NotNil(t, storedEntry, "cache should be populated on miss")
	assert.Equal(t, sessionID, storedEntry.SessionID)
}

func TestSessionService_Validate_ExpiredToken(t *testing.T) {
	clientID := uuid.New()
	sessionID := uuid.New()
	now := time.Now().UTC()

	sessionRepo := &mockSessionRepo{
		getByTokenHashFn: func(_ context.Context, _ string) (*domain.Session, error) {
			return &domain.Session{
				ID:             sessionID,
				ClientID:       clientID,
				TokenHash:      "somehash",
				Status:         domain.SessionStatusActive,
				CreatedAt:      now.Add(-2 * time.Hour),
				ExpiresAt:      now.Add(-1 * time.Hour),
				LastActivityAt: now.Add(-2 * time.Hour),
			}, nil
		},
	}

	emitter := &mockEmitter{}
	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, emitter, time.Hour)

	result, err := svc.Validate(context.Background(), "a3f8c2e1d4b5a3f8c2e1d4b5a3f8c2e1d4b5a3f8c2e1d4b5a3f8c2e1d4b5a3f8")
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.False(t, result.Valid)
	assert.Equal(t, "session expired", result.DenialReason)
}

func TestSessionService_Validate_RevokedToken(t *testing.T) {
	clientID := uuid.New()
	sessionID := uuid.New()
	now := time.Now().UTC()
	revokedAt := now.Add(-30 * time.Minute)

	sessionRepo := &mockSessionRepo{
		getByTokenHashFn: func(_ context.Context, _ string) (*domain.Session, error) {
			return &domain.Session{
				ID:             sessionID,
				ClientID:       clientID,
				TokenHash:      "somehash",
				Status:         domain.SessionStatusRevoked,
				CreatedAt:      now.Add(-time.Hour),
				ExpiresAt:      now.Add(time.Hour),
				LastActivityAt: now.Add(-time.Hour),
				RevokedAt:      &revokedAt,
			}, nil
		},
	}

	emitter := &mockEmitter{}
	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, emitter, time.Hour)

	result, err := svc.Validate(context.Background(), "a3f8c2e1d4b5a3f8c2e1d4b5a3f8c2e1d4b5a3f8c2e1d4b5a3f8c2e1d4b5a3f8")
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.False(t, result.Valid)
	assert.Equal(t, "session revoked", result.DenialReason)
}

func TestSessionService_Validate_UnknownToken(t *testing.T) {
	sessionRepo := &mockSessionRepo{
		getByTokenHashFn: func(_ context.Context, _ string) (*domain.Session, error) {
			return nil, domain.ErrNotFound
		},
	}

	emitter := &mockEmitter{}
	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, emitter, time.Hour)

	result, err := svc.Validate(context.Background(), "a3f8c2e1d4b5a3f8c2e1d4b5a3f8c2e1d4b5a3f8c2e1d4b5a3f8c2e1d4b5a3f8")
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.False(t, result.Valid)
	assert.Equal(t, "session not found", result.DenialReason)
}

func TestSessionService_Validate_CacheHit_ExpiredEntry(t *testing.T) {
	sessionID := uuid.New()
	clientID := uuid.New()

	cache := &mockCache{
		getFn: func(_ string) (*domain.CacheEntry, bool) {
			return &domain.CacheEntry{
				SessionID: sessionID,
				ClientID:  clientID,
				Status:    domain.SessionStatusActive,
				ExpiresAt: time.Now().UTC().Add(-time.Hour),
				LoadedAt:  time.Now().UTC(),
			}, true
		},
	}

	svc := mustNewSessionService(t, &mockSessionRepo{}, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, cache, &mockEmitter{}, time.Hour)

	result, err := svc.Validate(context.Background(), "tok123")
	require.NoError(t, err)
	assert.False(t, result.Valid)
	assert.Equal(t, "session expired", result.DenialReason)
}

func TestSessionService_Refresh_ActiveSession(t *testing.T) {
	sessionID := uuid.New()
	clientID := uuid.New()
	now := time.Now().UTC()
	originalExpiry := now.Add(30 * time.Minute)

	sessionRepo := &mockSessionRepo{
		getByIDFn: func(_ context.Context, id uuid.UUID) (*domain.Session, error) {
			assert.Equal(t, sessionID, id)
			return &domain.Session{
				ID:             sessionID,
				ClientID:       clientID,
				TokenHash:      "deadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeef",
				Status:         domain.SessionStatusActive,
				CreatedAt:      now.Add(-30 * time.Minute),
				ExpiresAt:      originalExpiry,
				LastActivityAt: now.Add(-10 * time.Minute),
			}, nil
		},
		refreshExpiryFn: func(_ context.Context, id uuid.UUID, newExpiresAt time.Time) error {
			assert.Equal(t, sessionID, id)
			assert.True(t, newExpiresAt.After(originalExpiry), "new expiry should be after original")
			return nil
		},
	}

	var cacheInvalidated bool
	cache := &mockCache{
		invalidateByClientFn: func(id uuid.UUID) {
			assert.Equal(t, clientID, id)
			cacheInvalidated = true
		},
	}

	emitter := &mockEmitter{}
	ttl := time.Hour
	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, cache, emitter, ttl)

	session, err := svc.Refresh(context.Background(), sessionID)
	require.NoError(t, err)
	require.NotNil(t, session)
	assert.Equal(t, sessionID, session.ID)
	assert.Equal(t, domain.SessionStatusActive, session.Status)
	assert.True(t, session.ExpiresAt.After(originalExpiry))

	assert.True(t, cacheInvalidated, "cache should be invalidated on refresh")

	require.Len(t, emitter.events, 1)
	assert.Equal(t, "session.refresh", emitter.events[0].Action)
	assert.Equal(t, "success", emitter.events[0].Result)
	assert.Equal(t, sessionID.String(), emitter.events[0].TargetID)
}

func TestSessionService_Refresh_ExpiredSession(t *testing.T) {
	sessionID := uuid.New()
	clientID := uuid.New()
	now := time.Now().UTC()

	sessionRepo := &mockSessionRepo{
		getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Session, error) {
			return &domain.Session{
				ID:             sessionID,
				ClientID:       clientID,
				Status:         domain.SessionStatusActive,
				CreatedAt:      now.Add(-2 * time.Hour),
				ExpiresAt:      now.Add(-1 * time.Hour),
				LastActivityAt: now.Add(-2 * time.Hour),
			}, nil
		},
	}

	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, &mockEmitter{}, time.Hour)

	_, err := svc.Refresh(context.Background(), sessionID)
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrSessionExpired)
}

func TestSessionService_Refresh_RevokedSession(t *testing.T) {
	sessionID := uuid.New()
	clientID := uuid.New()
	now := time.Now().UTC()
	revokedAt := now.Add(-30 * time.Minute)

	sessionRepo := &mockSessionRepo{
		getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Session, error) {
			return &domain.Session{
				ID:             sessionID,
				ClientID:       clientID,
				Status:         domain.SessionStatusRevoked,
				CreatedAt:      now.Add(-time.Hour),
				ExpiresAt:      now.Add(time.Hour),
				LastActivityAt: now.Add(-time.Hour),
				RevokedAt:      &revokedAt,
			}, nil
		},
	}

	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, &mockEmitter{}, time.Hour)

	_, err := svc.Refresh(context.Background(), sessionID)
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrSessionRevoked)
}

func TestSessionService_Refresh_NotFound(t *testing.T) {
	sessionRepo := &mockSessionRepo{
		getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Session, error) {
			return nil, domain.ErrNotFound
		},
	}

	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, &mockEmitter{}, time.Hour)

	_, err := svc.Refresh(context.Background(), uuid.New())
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrNotFound)
}

func TestSessionService_RevokeByClient_ActiveSessions(t *testing.T) {
	clientID := uuid.New()
	id1, id2, id3 := uuid.New(), uuid.New(), uuid.New()

	sessionRepo := &mockSessionRepo{
		revokeByClientFn: func(_ context.Context, id uuid.UUID) ([]uuid.UUID, error) {
			assert.Equal(t, clientID, id)
			return []uuid.UUID{id1, id2, id3}, nil
		},
	}

	var cacheInvalidated bool
	cache := &mockCache{
		invalidateByClientFn: func(id uuid.UUID) {
			assert.Equal(t, clientID, id)
			cacheInvalidated = true
		},
	}

	emitter := &mockEmitter{}
	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, cache, emitter, time.Hour)

	count, err := svc.RevokeByClient(context.Background(), clientID)
	require.NoError(t, err)
	assert.Equal(t, 3, count)
	assert.True(t, cacheInvalidated, "cache should be invalidated for client")

	require.Len(t, emitter.events, 3)
	for i, id := range []uuid.UUID{id1, id2, id3} {
		assert.Equal(t, "session.revoke", emitter.events[i].Action)
		assert.Equal(t, "success", emitter.events[i].Result)
		assert.Equal(t, id.String(), emitter.events[i].TargetID)
		assert.Equal(t, "session", emitter.events[i].TargetType)
		assert.Equal(t, clientID.String(), emitter.events[i].Metadata["client_id"])
	}
}

func TestSessionService_RevokeByClient_NoActiveSessions(t *testing.T) {
	clientID := uuid.New()

	sessionRepo := &mockSessionRepo{
		revokeByClientFn: func(_ context.Context, _ uuid.UUID) ([]uuid.UUID, error) {
			return nil, nil
		},
	}

	emitter := &mockEmitter{}
	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, emitter, time.Hour)

	count, err := svc.RevokeByClient(context.Background(), clientID)
	require.NoError(t, err)
	assert.Equal(t, 0, count)
	assert.Empty(t, emitter.events, "no audit event when zero sessions revoked")
}

func TestSessionService_RevokeByClient_RepoError(t *testing.T) {
	sessionRepo := &mockSessionRepo{
		revokeByClientFn: func(_ context.Context, _ uuid.UUID) ([]uuid.UUID, error) {
			return nil, domain.ErrInfrastructure
		},
	}

	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, &mockEmitter{}, time.Hour)

	_, err := svc.RevokeByClient(context.Background(), uuid.New())
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrInfrastructure)
}

func TestSessionService_RevokeByClient_OperatorAttribution(t *testing.T) {
	clientID := uuid.New()
	id1, id2 := uuid.New(), uuid.New()

	sessionRepo := &mockSessionRepo{
		revokeByClientFn: func(_ context.Context, id uuid.UUID) ([]uuid.UUID, error) {
			assert.Equal(t, clientID, id)
			return []uuid.UUID{id1, id2}, nil
		},
	}

	emitter := &mockEmitter{}
	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, emitter, time.Hour)

	ctx := operator.WithIdentity(context.Background(), operator.Identity{Name: "alice"})
	count, err := svc.RevokeByClient(ctx, clientID)
	require.NoError(t, err)
	assert.Equal(t, 2, count)

	require.Len(t, emitter.events, 2)
	for _, evt := range emitter.events {
		assert.Equal(t, "session.revoke", evt.Action)
		assert.Equal(t, "operator", evt.ActorType)
		assert.Equal(t, "alice", evt.ActorName)
		assert.Equal(t, "alice", evt.ActorID)
	}
}

// --- T031 (US2): system attribution when no operator identity in ctx ---

func TestSessionService_RevokeByClient_SystemAttribution(t *testing.T) {
	clientID := uuid.New()
	id1, id2 := uuid.New(), uuid.New()

	sessionRepo := &mockSessionRepo{
		revokeByClientFn: func(_ context.Context, id uuid.UUID) ([]uuid.UUID, error) {
			assert.Equal(t, clientID, id)
			return []uuid.UUID{id1, id2}, nil
		},
	}

	emitter := &mockEmitter{}
	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, emitter, time.Hour)

	count, err := svc.RevokeByClient(context.Background(), clientID)
	require.NoError(t, err)
	assert.Equal(t, 2, count)

	require.Len(t, emitter.events, 2)
	for _, evt := range emitter.events {
		assert.Equal(t, "session.revoke", evt.Action)
		assert.Equal(t, "system", evt.ActorType)
		assert.Empty(t, evt.ActorName)
		assert.Equal(t, "system", evt.ActorID)
	}
}

// --- T036 (US3): ActorName reaches audit.Actor.Name via the real emitter ---

func newCapturingSessionAuditEmitter(t *testing.T) (domain.AuditEmitter, func() []audit.Event) {
	t.Helper()
	var captured []audit.Event
	auditor := &mockAuditor{
		writeFn: func(_ context.Context, event audit.Event) (audit.WriteResult, error) {
			captured = append(captured, event)
			return audit.WriteResult{ID: "evt-1"}, nil
		},
	}
	emitter, err := NewAuditEmitter(auditor, "session-manager", zap.NewNop(), noop.Meter{}, traceNoop.Tracer{})
	require.NoError(t, err)
	return emitter, func() []audit.Event { return captured }
}

func TestSessionService_OperatorNameThreadedToAuditRecord(t *testing.T) {
	clientID := uuid.New()
	id1, id2 := uuid.New(), uuid.New()

	sessionRepo := &mockSessionRepo{
		revokeByClientFn: func(_ context.Context, _ uuid.UUID) ([]uuid.UUID, error) {
			return []uuid.UUID{id1, id2}, nil
		},
	}

	emitter, captured := newCapturingSessionAuditEmitter(t)
	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, emitter, time.Hour)

	ctx := operator.WithIdentity(context.Background(), operator.Identity{Name: "alice"})
	_, err := svc.RevokeByClient(ctx, clientID)
	require.NoError(t, err)

	events := captured()
	require.Len(t, events, 2)
	for _, evt := range events {
		assert.Equal(t, "alice", evt.Actor.Name)
		assert.Equal(t, "alice", evt.Actor.ID)
		assert.Equal(t, audit.ActorTypeOperator, evt.Actor.Type)
	}
}

func TestSessionService_SystemNameEmptyInAuditRecord(t *testing.T) {
	clientID := uuid.New()
	id1, id2 := uuid.New(), uuid.New()

	sessionRepo := &mockSessionRepo{
		revokeByClientFn: func(_ context.Context, _ uuid.UUID) ([]uuid.UUID, error) {
			return []uuid.UUID{id1, id2}, nil
		},
	}

	emitter, captured := newCapturingSessionAuditEmitter(t)
	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, emitter, time.Hour)

	_, err := svc.RevokeByClient(context.Background(), clientID)
	require.NoError(t, err)

	events := captured()
	require.Len(t, events, 2)
	for _, evt := range events {
		assert.Empty(t, evt.Actor.Name)
		assert.Equal(t, audit.ActorTypeSystem, evt.Actor.Type)
		assert.Equal(t, audit.ActorTypeSystem, evt.Actor.ID)
	}
}

func TestSessionService_RevokeByClient_CacheInvalidated(t *testing.T) {
	clientID := uuid.New()

	sessionRepo := &mockSessionRepo{
		revokeByClientFn: func(_ context.Context, _ uuid.UUID) ([]uuid.UUID, error) {
			return []uuid.UUID{uuid.New(), uuid.New()}, nil
		},
	}

	var invalidatedClientID uuid.UUID
	cache := &mockCache{
		invalidateByClientFn: func(id uuid.UUID) {
			invalidatedClientID = id
		},
	}

	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, cache, &mockEmitter{}, time.Hour)

	_, err := svc.RevokeByClient(context.Background(), clientID)
	require.NoError(t, err)
	assert.Equal(t, clientID, invalidatedClientID, "cache should be invalidated for correct client")
}

func TestSessionService_SweepExpired_MarksAndAudits(t *testing.T) {
	id1, id2 := uuid.New(), uuid.New()

	sessionRepo := &mockSessionRepo{
		sweepExpiredFn: func(_ context.Context) ([]uuid.UUID, error) {
			return []uuid.UUID{id1, id2}, nil
		},
	}

	emitter := &mockEmitter{}
	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, emitter, time.Hour)

	count, err := svc.SweepExpired(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 2, count)

	require.Len(t, emitter.events, 2)
	for i, id := range []uuid.UUID{id1, id2} {
		assert.Equal(t, "session.expire", emitter.events[i].Action)
		assert.Equal(t, "system", emitter.events[i].ActorType)
		assert.Equal(t, id.String(), emitter.events[i].TargetID)
		assert.Equal(t, "session", emitter.events[i].TargetType)
		assert.Equal(t, "success", emitter.events[i].Result)
	}
}

func TestSessionService_SweepExpired_NoExpiredSessions(t *testing.T) {
	sessionRepo := &mockSessionRepo{
		sweepExpiredFn: func(_ context.Context) ([]uuid.UUID, error) {
			return nil, nil
		},
	}

	emitter := &mockEmitter{}
	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, emitter, time.Hour)

	count, err := svc.SweepExpired(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 0, count)
	assert.Empty(t, emitter.events, "no audit events when nothing expired")
}

func TestSessionService_SweepExpired_RepoError(t *testing.T) {
	sessionRepo := &mockSessionRepo{
		sweepExpiredFn: func(_ context.Context) ([]uuid.UUID, error) {
			return nil, domain.ErrInfrastructure
		},
	}

	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, &mockEmitter{}, time.Hour)

	_, err := svc.SweepExpired(context.Background())
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrInfrastructure)
}

func TestSessionService_Get_ActiveSession(t *testing.T) {
	sessionID := uuid.New()
	clientID := uuid.New()
	now := time.Now().UTC()

	sessionRepo := &mockSessionRepo{
		getByIDFn: func(_ context.Context, id uuid.UUID) (*domain.Session, error) {
			assert.Equal(t, sessionID, id)
			return &domain.Session{
				ID:             sessionID,
				ClientID:       clientID,
				TokenHash:      "deadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeef",
				Status:         domain.SessionStatusActive,
				CreatedAt:      now.Add(-30 * time.Minute),
				ExpiresAt:      now.Add(30 * time.Minute),
				LastActivityAt: now.Add(-10 * time.Minute),
			}, nil
		},
	}

	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, &mockEmitter{}, time.Hour)

	session, err := svc.Get(context.Background(), sessionID)
	require.NoError(t, err)
	require.NotNil(t, session)
	assert.Equal(t, sessionID, session.ID)
	assert.Equal(t, clientID, session.ClientID)
	assert.Equal(t, domain.SessionStatusActive, session.Status)
	assert.Nil(t, session.RevokedAt)
}

func TestSessionService_Get_RevokedSession(t *testing.T) {
	sessionID := uuid.New()
	clientID := uuid.New()
	now := time.Now().UTC()
	revokedAt := now.Add(-15 * time.Minute)

	sessionRepo := &mockSessionRepo{
		getByIDFn: func(_ context.Context, id uuid.UUID) (*domain.Session, error) {
			assert.Equal(t, sessionID, id)
			return &domain.Session{
				ID:             sessionID,
				ClientID:       clientID,
				TokenHash:      "deadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeef",
				Status:         domain.SessionStatusRevoked,
				CreatedAt:      now.Add(-time.Hour),
				ExpiresAt:      now.Add(time.Hour),
				LastActivityAt: now.Add(-30 * time.Minute),
				RevokedAt:      &revokedAt,
			}, nil
		},
	}

	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, &mockEmitter{}, time.Hour)

	session, err := svc.Get(context.Background(), sessionID)
	require.NoError(t, err)
	require.NotNil(t, session)
	assert.Equal(t, sessionID, session.ID)
	assert.Equal(t, clientID, session.ClientID)
	assert.Equal(t, domain.SessionStatusRevoked, session.Status)
	require.NotNil(t, session.RevokedAt)
	assert.Equal(t, revokedAt, *session.RevokedAt)
}

func TestSessionService_Get_NotFound(t *testing.T) {
	sessionRepo := &mockSessionRepo{
		getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Session, error) {
			return nil, domain.ErrNotFound
		},
	}

	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, &mockEmitter{}, time.Hour)

	_, err := svc.Get(context.Background(), uuid.New())
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrNotFound)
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

	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, &mockEmitter{}, ttl)

	session, _, err := svc.Create(context.Background(), uuid.New(), "secret", 0, uuid.Nil)
	require.NoError(t, err)

	expectedExpiry := session.CreatedAt.Add(ttl)
	assert.WithinDuration(t, expectedExpiry, createdSession.ExpiresAt, time.Second)
}

func TestSessionService_Create_NoRotatesFrom_RotatedAtNil(t *testing.T) {
	var createdSession *domain.Session
	sessionRepo := &mockSessionRepo{
		createFn: func(_ context.Context, s *domain.Session) error {
			createdSession = s
			return nil
		},
	}
	emitter := &mockEmitter{}

	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, emitter, time.Hour)

	session, _, err := svc.Create(context.Background(), uuid.New(), "secret", 0, uuid.Nil)
	require.NoError(t, err)
	assert.Nil(t, session.RotatedAt)
	require.NotNil(t, createdSession)
	assert.Nil(t, createdSession.RotatedAt)

	require.Len(t, emitter.events, 1)
	assert.Equal(t, "session.create", emitter.events[0].Action)
	_, hasRotationMeta := emitter.events[0].Metadata["rotated_from_session_id"]
	assert.False(t, hasRotationMeta)
}

func TestSessionService_Create_ValidRotatesFrom_StampsRotatedAt(t *testing.T) {
	clientID := uuid.New()
	priorSessionID := uuid.New()
	var createdSession *domain.Session

	sessionRepo := &mockSessionRepo{
		getByIDFn: func(_ context.Context, id uuid.UUID) (*domain.Session, error) {
			if id == priorSessionID {
				return &domain.Session{ID: priorSessionID, ClientID: clientID, Status: domain.SessionStatusActive}, nil
			}
			return nil, domain.ErrNotFound
		},
		createFn: func(_ context.Context, s *domain.Session) error {
			createdSession = s
			return nil
		},
	}
	emitter := &mockEmitter{}
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	meter := mp.Meter("test")

	svc, err := NewSessionService(sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, emitter, zap.NewNop(), meter, traceNoop.Tracer{}, time.Hour)
	require.NoError(t, err)

	session, _, err := svc.Create(context.Background(), clientID, "secret", 0, priorSessionID)
	require.NoError(t, err)
	require.NotNil(t, session.RotatedAt)
	assert.Equal(t, session.CreatedAt, *session.RotatedAt)
	require.NotNil(t, createdSession.RotatedAt)
	assert.Equal(t, createdSession.CreatedAt, *createdSession.RotatedAt)

	require.Len(t, emitter.events, 1)
	assert.Equal(t, priorSessionID.String(), emitter.events[0].Metadata["rotated_from_session_id"])

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))
	assert.Equal(t, int64(1), findCreateCounterValue(t, rm, "success", true))
}

func TestSessionService_Create_RotatesFromNotHonored(t *testing.T) {
	clientID := uuid.New()
	otherClientID := uuid.New()
	unknownID := uuid.New()
	priorSessionID := uuid.New()

	tests := []struct {
		name        string
		rotatesFrom uuid.UUID
		getByIDFn   func(ctx context.Context, id uuid.UUID) (*domain.Session, error)
	}{
		{
			name:        "unknown_session",
			rotatesFrom: unknownID,
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Session, error) {
				return nil, domain.ErrNotFound
			},
		},
		{
			name:        "cross_client",
			rotatesFrom: priorSessionID,
			getByIDFn: func(_ context.Context, id uuid.UUID) (*domain.Session, error) {
				return &domain.Session{ID: id, ClientID: otherClientID, Status: domain.SessionStatusActive}, nil
			},
		},
		{
			name:        "infra_error",
			rotatesFrom: priorSessionID,
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Session, error) {
				return nil, fmt.Errorf("lookup: %w", domain.ErrInfrastructure)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var createdSession *domain.Session
			sessionRepo := &mockSessionRepo{
				getByIDFn: tt.getByIDFn,
				createFn: func(_ context.Context, s *domain.Session) error {
					createdSession = s
					return nil
				},
			}
			emitter := &mockEmitter{}
			reader := sdkmetric.NewManualReader()
			mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
			meter := mp.Meter("test")

			svc, err := NewSessionService(sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, emitter, zap.NewNop(), meter, traceNoop.Tracer{}, time.Hour)
			require.NoError(t, err)

			session, _, err := svc.Create(context.Background(), clientID, "secret", 0, tt.rotatesFrom)
			require.NoError(t, err)
			assert.Nil(t, session.RotatedAt)
			require.NotNil(t, createdSession)
			assert.Nil(t, createdSession.RotatedAt)

			require.Len(t, emitter.events, 1)
			_, hasRotationMeta := emitter.events[0].Metadata["rotated_from_session_id"]
			assert.False(t, hasRotationMeta)

			var rm metricdata.ResourceMetrics
			require.NoError(t, reader.Collect(context.Background(), &rm))
			assert.Equal(t, int64(1), findCreateCounterValue(t, rm, "success", false))
		})
	}
}

func findCreateCounterValue(t *testing.T, rm metricdata.ResourceMetrics, status string, rotation bool) int64 {
	t.Helper()
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != "session_create_total" {
				continue
			}
			sum, ok := m.Data.(metricdata.Sum[int64])
			if !ok {
				continue
			}
			for _, dp := range sum.DataPoints {
				attrs := dp.Attributes.ToSlice()
				var gotStatus string
				var gotRotation bool
				for _, kv := range attrs {
					switch string(kv.Key) {
					case "status":
						gotStatus = kv.Value.AsString()
					case "rotation":
						gotRotation = kv.Value.AsString() == "true"
					}
				}
				if gotStatus == status && gotRotation == rotation {
					return dp.Value
				}
			}
		}
	}
	t.Errorf("metric session_create_total with status=%q rotation=%v not found", status, rotation)
	return -1
}

// --- T070: Regression tests for wrapped sentinel error handling ---

func TestSessionService_Create_WrappedInfraError_NoFalseDeniedAudit(t *testing.T) {
	emitter := &mockEmitter{}
	svc := mustNewSessionService(t,
		&mockSessionRepo{}, &mockCredentialRepo{}, &mockAuthenticator{},
		&mockRegistryClient{
			getClientFn: func(_ context.Context, _ uuid.UUID) (*domain.RegistryClient, error) {
				return nil, fmt.Errorf("lookup: %w", domain.ErrInfrastructure)
			},
		},
		&mockCache{}, emitter, time.Hour,
	)

	_, _, err := svc.Create(context.Background(), uuid.New(), "secret", 0, uuid.Nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrInfrastructure)

	for _, evt := range emitter.events {
		assert.NotEqual(t, "session.create-denied", evt.Action,
			"wrapped ErrInfrastructure must NOT emit session.create-denied audit")
	}
}

func TestSessionService_Validate_WrappedNotFoundError_HandledAsNotFound(t *testing.T) {
	sessionRepo := &mockSessionRepo{
		getByTokenHashFn: func(_ context.Context, _ string) (*domain.Session, error) {
			return nil, fmt.Errorf("pg: %w", domain.ErrNotFound)
		},
	}

	emitter := &mockEmitter{}
	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, emitter, time.Hour)

	result, err := svc.Validate(context.Background(), "a3f8c2e1d4b5a3f8c2e1d4b5a3f8c2e1d4b5a3f8c2e1d4b5a3f8c2e1d4b5a3f8")
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.False(t, result.Valid)
	assert.Equal(t, "session not found", result.DenialReason)
}

func TestSessionService_Validate_WrappedInfraError_InEvaluateSession_Propagates(t *testing.T) {
	clientID := uuid.New()
	sessionID := uuid.New()
	now := time.Now().UTC()

	sessionRepo := &mockSessionRepo{
		getByTokenHashFn: func(_ context.Context, _ string) (*domain.Session, error) {
			return &domain.Session{
				ID:             sessionID,
				ClientID:       clientID,
				TokenHash:      "somehash",
				Status:         domain.SessionStatusActive,
				CreatedAt:      now,
				ExpiresAt:      now.Add(time.Hour),
				LastActivityAt: now,
			}, nil
		},
	}

	registry := &mockRegistryClient{
		getClientFn: func(_ context.Context, _ uuid.UUID) (*domain.RegistryClient, error) {
			return nil, fmt.Errorf("registry down: %w", domain.ErrInfrastructure)
		},
	}

	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, registry, &mockCache{}, &mockEmitter{}, time.Hour)

	_, err := svc.Validate(context.Background(), "a3f8c2e1d4b5a3f8c2e1d4b5a3f8c2e1d4b5a3f8c2e1d4b5a3f8c2e1d4b5a3f8")
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrInfrastructure,
		"wrapped ErrInfrastructure in evaluateSession must propagate as error, not fallthrough to nil roles")
}

// --- T076: Regression test for missing domain validation in Create ---

func TestSessionService_Create_RejectsInvalidSession(t *testing.T) {
	sessionRepo := &mockSessionRepo{
		createFn: func(_ context.Context, _ *domain.Session) error {
			t.Fatal("repo.Create should not be called when session validation fails")
			return nil
		},
	}

	svc := mustNewSessionService(t,
		sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{},
		&mockRegistryClient{},
		&mockCache{}, &mockEmitter{}, -time.Hour,
	)

	_, _, err := svc.Create(context.Background(), uuid.New(), "secret", 0, uuid.Nil)
	require.Error(t, err)
	assert.True(t, domain.IsValidationError(err),
		"expected ValidationError when session fails domain validation, got: %v", err)
}

func TestSessionService_Validate_SuccessfulValidationAudit_Disabled(t *testing.T) {
	clientID := uuid.New()
	sessionID := uuid.New()
	now := time.Now().UTC()

	sessionRepo := &mockSessionRepo{
		getByTokenHashFn: func(_ context.Context, _ string) (*domain.Session, error) {
			return &domain.Session{
				ID:        sessionID,
				ClientID:  clientID,
				TokenHash: "somehash",
				Status:    domain.SessionStatusActive,
				CreatedAt: now,
				ExpiresAt: now.Add(time.Hour),
			}, nil
		},
	}

	emitter := &mockEmitter{}
	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, emitter, time.Hour)

	result, err := svc.Validate(context.Background(), "a3f8c2e1d4b5a3f8c2e1d4b5a3f8c2e1d4b5a3f8c2e1d4b5a3f8c2e1d4b5a3f8")
	require.NoError(t, err)
	assert.True(t, result.Valid)

	for _, evt := range emitter.events {
		assert.NotEqual(t, "session.validate", evt.Action, "no session.validate audit when disabled")
	}
}

func TestSessionService_Validate_SuccessfulValidationAudit_Enabled(t *testing.T) {
	clientID := uuid.New()
	sessionID := uuid.New()
	now := time.Now().UTC()

	sessionRepo := &mockSessionRepo{
		getByTokenHashFn: func(_ context.Context, _ string) (*domain.Session, error) {
			return &domain.Session{
				ID:        sessionID,
				ClientID:  clientID,
				TokenHash: "somehash",
				Status:    domain.SessionStatusActive,
				CreatedAt: now,
				ExpiresAt: now.Add(time.Hour),
			}, nil
		},
	}

	emitter := &mockEmitter{}
	svc, err := NewSessionService(sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, emitter, zap.NewNop(), noop.Meter{}, traceNoop.Tracer{}, time.Hour, WithLogSuccessfulValidations(true))
	require.NoError(t, err)

	result, err := svc.Validate(context.Background(), "a3f8c2e1d4b5a3f8c2e1d4b5a3f8c2e1d4b5a3f8c2e1d4b5a3f8c2e1d4b5a3f8")
	require.NoError(t, err)
	assert.True(t, result.Valid)

	var found bool
	for _, evt := range emitter.events {
		if evt.Action == "session.validate" {
			found = true
			assert.Equal(t, "success", evt.Result)
			assert.Equal(t, sessionID.String(), evt.TargetID)
			assert.Equal(t, "session", evt.TargetType)
			assert.Equal(t, clientID.String(), evt.ActorID)
		}
	}
	assert.True(t, found, "expected session.validate audit event when enabled")
}

func findRevokeCounterValue(t *testing.T, rm metricdata.ResourceMetrics, scope, result string) int64 {
	t.Helper()
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != "session_revoke_total" {
				continue
			}
			sum, ok := m.Data.(metricdata.Sum[int64])
			if !ok {
				continue
			}
			for _, dp := range sum.DataPoints {
				attrs := dp.Attributes.ToSlice()
				var gotScope, gotResult string
				for _, kv := range attrs {
					switch string(kv.Key) {
					case "scope":
						gotScope = kv.Value.AsString()
					case "result":
						gotResult = kv.Value.AsString()
					}
				}
				if gotScope == scope && gotResult == result {
					return dp.Value
				}
			}
		}
	}
	t.Errorf("metric session_revoke_total with scope=%q result=%q not found", scope, result)
	return -1
}

func TestSessionService_Revoke_Success(t *testing.T) {
	sessionID := uuid.New()
	clientID := uuid.New()
	now := time.Now().UTC()

	sessionRepo := &mockSessionRepo{
		revokeByIDFn: func(_ context.Context, id uuid.UUID) (*domain.Session, bool, error) {
			assert.Equal(t, sessionID, id)
			revokedAt := now
			return &domain.Session{
				ID:             sessionID,
				ClientID:       clientID,
				Status:         domain.SessionStatusRevoked,
				CreatedAt:      now,
				ExpiresAt:      now.Add(time.Hour),
				LastActivityAt: now,
				RevokedAt:      &revokedAt,
			}, false, nil
		},
	}

	var cacheInvalidated bool
	cache := &mockCache{
		invalidateByClientFn: func(id uuid.UUID) {
			assert.Equal(t, clientID, id)
			cacheInvalidated = true
		},
	}

	emitter := &mockEmitter{}
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	meter := mp.Meter("test")

	svc, err := NewSessionService(sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, cache, emitter, zap.NewNop(), meter, traceNoop.Tracer{}, time.Hour)
	require.NoError(t, err)

	session, err := svc.Revoke(context.Background(), sessionID)
	require.NoError(t, err)
	require.NotNil(t, session)
	assert.Equal(t, domain.SessionStatusRevoked, session.Status)
	assert.True(t, cacheInvalidated)

	require.Len(t, emitter.events, 1)
	assert.Equal(t, "session.revoke", emitter.events[0].Action)
	assert.Equal(t, "session", emitter.events[0].TargetType)
	assert.Equal(t, sessionID.String(), emitter.events[0].TargetID)
	assert.Equal(t, "system", emitter.events[0].ActorType)
	assert.Equal(t, "system", emitter.events[0].ActorID)
	assert.Equal(t, "success", emitter.events[0].Result)
	assert.Equal(t, clientID.String(), emitter.events[0].Metadata["client_id"])
	assert.NotEqual(t, "true", emitter.events[0].Metadata["idempotent"])

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))
	assert.Equal(t, int64(1), findRevokeCounterValue(t, rm, "session", "success"))
}

func TestSessionService_Revoke_Idempotent(t *testing.T) {
	sessionID := uuid.New()
	clientID := uuid.New()
	now := time.Now().UTC()
	revokedAt := now.Add(-15 * time.Minute)

	sessionRepo := &mockSessionRepo{
		revokeByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Session, bool, error) {
			return &domain.Session{
				ID:             sessionID,
				ClientID:       clientID,
				Status:         domain.SessionStatusRevoked,
				CreatedAt:      now.Add(-time.Hour),
				ExpiresAt:      now.Add(time.Hour),
				LastActivityAt: now.Add(-30 * time.Minute),
				RevokedAt:      &revokedAt,
			}, true, nil
		},
	}

	emitter := &mockEmitter{}
	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, emitter, time.Hour)

	session, err := svc.Revoke(context.Background(), sessionID)
	require.NoError(t, err)
	require.NotNil(t, session)
	assert.Equal(t, domain.SessionStatusRevoked, session.Status)

	require.Len(t, emitter.events, 1)
	assert.Equal(t, "true", emitter.events[0].Metadata["idempotent"])
}

func TestSessionService_Revoke_NotFound(t *testing.T) {
	sessionID := uuid.New()

	sessionRepo := &mockSessionRepo{
		revokeByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Session, bool, error) {
			return nil, false, domain.ErrNotFound
		},
	}

	emitter := &mockEmitter{}
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	meter := mp.Meter("test")

	svc, err := NewSessionService(sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, emitter, zap.NewNop(), meter, traceNoop.Tracer{}, time.Hour)
	require.NoError(t, err)

	_, err = svc.Revoke(context.Background(), sessionID)
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrNotFound)
	assert.Empty(t, emitter.events)

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))
	assert.Equal(t, int64(1), findRevokeCounterValue(t, rm, "session", "not_found"))
}

func TestSessionService_Revoke_RepoError(t *testing.T) {
	sessionRepo := &mockSessionRepo{
		revokeByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Session, bool, error) {
			return nil, false, domain.ErrInfrastructure
		},
	}

	emitter := &mockEmitter{}
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	meter := mp.Meter("test")

	svc, err := NewSessionService(sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, emitter, zap.NewNop(), meter, traceNoop.Tracer{}, time.Hour)
	require.NoError(t, err)

	_, err = svc.Revoke(context.Background(), uuid.New())
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrInfrastructure)
	assert.Empty(t, emitter.events)

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))
	assert.Equal(t, int64(1), findRevokeCounterValue(t, rm, "session", "error"))
}

func TestSessionService_Revoke_OperatorAttribution(t *testing.T) {
	sessionID := uuid.New()
	clientID := uuid.New()
	now := time.Now().UTC()
	operatorID := "alice@example.com"

	sessionRepo := &mockSessionRepo{
		revokeByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Session, bool, error) {
			revokedAt := now
			return &domain.Session{
				ID:             sessionID,
				ClientID:       clientID,
				Status:         domain.SessionStatusRevoked,
				CreatedAt:      now,
				ExpiresAt:      now.Add(time.Hour),
				LastActivityAt: now,
				RevokedAt:      &revokedAt,
			}, false, nil
		},
	}

	emitter := &mockEmitter{}
	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, emitter, time.Hour)

	ctx := operator.WithIdentity(context.Background(), operator.Identity{Email: operatorID})
	_, err := svc.Revoke(ctx, sessionID)
	require.NoError(t, err)

	require.Len(t, emitter.events, 1)
	assert.Equal(t, "session.revoke", emitter.events[0].Action)
	assert.Equal(t, "operator", emitter.events[0].ActorType)
	assert.Equal(t, operatorID, emitter.events[0].ActorID)
	assert.Equal(t, "session", emitter.events[0].TargetType)
	assert.Equal(t, sessionID.String(), emitter.events[0].TargetID)
}

func TestSessionService_Revoke_CacheInvalidated(t *testing.T) {
	sessionID := uuid.New()
	clientID := uuid.New()

	sessionRepo := &mockSessionRepo{
		revokeByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Session, bool, error) {
			return &domain.Session{ID: sessionID, ClientID: clientID, Status: domain.SessionStatusRevoked}, false, nil
		},
	}

	var invalidatedClientID uuid.UUID
	cache := &mockCache{
		invalidateByClientFn: func(id uuid.UUID) {
			invalidatedClientID = id
		},
	}

	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, cache, &mockEmitter{}, time.Hour)

	_, err := svc.Revoke(context.Background(), sessionID)
	require.NoError(t, err)
	assert.Equal(t, clientID, invalidatedClientID)
}

func TestSessionService_Revoke_AuditWriteFailure_StillSucceeds(t *testing.T) {
	sessionID := uuid.New()
	clientID := uuid.New()
	now := time.Now().UTC()

	sessionRepo := &mockSessionRepo{
		revokeByIDFn: func(_ context.Context, id uuid.UUID) (*domain.Session, bool, error) {
			assert.Equal(t, sessionID, id)
			revokedAt := now
			return &domain.Session{
				ID:             sessionID,
				ClientID:       clientID,
				Status:         domain.SessionStatusRevoked,
				CreatedAt:      now,
				ExpiresAt:      now.Add(time.Hour),
				LastActivityAt: now,
				RevokedAt:      &revokedAt,
			}, false, nil
		},
	}

	auditor := &mockAuditor{
		writeFn: func(_ context.Context, _ audit.Event) (audit.WriteResult, error) {
			return audit.WriteResult{}, fmt.Errorf("write failed")
		},
	}
	emitter, err := NewAuditEmitter(auditor, "session-manager", zap.NewNop(), noop.Meter{}, traceNoop.Tracer{})
	require.NoError(t, err)

	svc := mustNewSessionService(t, sessionRepo, &mockCredentialRepo{}, &mockAuthenticator{}, &mockRegistryClient{}, &mockCache{}, emitter, time.Hour)

	session, err := svc.Revoke(context.Background(), sessionID)
	require.NoError(t, err)
	require.NotNil(t, session)
	assert.Equal(t, domain.SessionStatusRevoked, session.Status)
}
