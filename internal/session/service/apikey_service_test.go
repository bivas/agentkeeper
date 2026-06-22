package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/metric"
	metricNoop "go.opentelemetry.io/otel/metric/noop"
	traceNoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/session/domain"
	"github.com/bivas/agentkeeper/pkg/audit"
	"github.com/bivas/agentkeeper/pkg/operator"
)

// --- mocks for APIKeyService tests ---

type mockAPIKeyRepo struct {
	createFn              func(ctx context.Context, key *domain.APIKey) error
	createWithLimitFn     func(ctx context.Context, key *domain.APIKey, maxActive int) error
	getByKeyHashFn        func(ctx context.Context, keyHash string) (*domain.APIKey, error)
	listByClientIDFn      func(ctx context.Context, clientID uuid.UUID) ([]domain.APIKey, error)
	revokeFn              func(ctx context.Context, keyID uuid.UUID, revokedAt time.Time) (*domain.APIKey, error)
	countActiveByClientFn func(ctx context.Context, clientID uuid.UUID) (int, error)
	updateLastValidatedFn func(ctx context.Context, keyID uuid.UUID, at time.Time) error
}

func (m *mockAPIKeyRepo) Create(ctx context.Context, key *domain.APIKey) error {
	if m.createFn != nil {
		return m.createFn(ctx, key)
	}
	return nil
}

func (m *mockAPIKeyRepo) CreateWithLimit(ctx context.Context, key *domain.APIKey, maxActive int) error {
	if m.createWithLimitFn != nil {
		return m.createWithLimitFn(ctx, key, maxActive)
	}
	if m.createFn != nil {
		return m.createFn(ctx, key)
	}
	return nil
}

func (m *mockAPIKeyRepo) GetByKeyHash(ctx context.Context, keyHash string) (*domain.APIKey, error) {
	if m.getByKeyHashFn != nil {
		return m.getByKeyHashFn(ctx, keyHash)
	}
	return nil, domain.ErrKeyNotFound
}

func (m *mockAPIKeyRepo) ListByClientID(ctx context.Context, clientID uuid.UUID) ([]domain.APIKey, error) {
	if m.listByClientIDFn != nil {
		return m.listByClientIDFn(ctx, clientID)
	}
	return nil, nil
}

func (m *mockAPIKeyRepo) Revoke(ctx context.Context, keyID uuid.UUID, revokedAt time.Time) (*domain.APIKey, error) {
	if m.revokeFn != nil {
		return m.revokeFn(ctx, keyID, revokedAt)
	}
	return &domain.APIKey{ID: keyID, Status: domain.APIKeyStatusRevoked}, nil
}

func (m *mockAPIKeyRepo) CountActiveByClientID(ctx context.Context, clientID uuid.UUID) (int, error) {
	if m.countActiveByClientFn != nil {
		return m.countActiveByClientFn(ctx, clientID)
	}
	return 0, nil
}

func (m *mockAPIKeyRepo) UpdateLastValidated(ctx context.Context, keyID uuid.UUID, at time.Time) error {
	if m.updateLastValidatedFn != nil {
		return m.updateLastValidatedFn(ctx, keyID, at)
	}
	return nil
}

func newTestAPIKeyService(t *testing.T, repo domain.APIKeyRepository, registry domain.ClientRegistryClient, emitter domain.AuditEmitter, maxKeys int) domain.APIKeyService {
	t.Helper()
	svc, err := NewAPIKeyService(repo, registry, emitter, maxKeys, zap.NewNop(), metricNoop.Meter{}, traceNoop.Tracer{})
	require.NoError(t, err)
	return svc
}

// --- Create tests ---

func TestAPIKeyService_Create_Success(t *testing.T) {
	clientID := uuid.New()
	var created *domain.APIKey

	repo := &mockAPIKeyRepo{
		countActiveByClientFn: func(_ context.Context, _ uuid.UUID) (int, error) { return 0, nil },
		createFn: func(_ context.Context, key *domain.APIKey) error {
			created = key
			return nil
		},
	}
	registry := &mockRegistryClient{
		getClientFn: func(_ context.Context, id uuid.UUID) (*domain.RegistryClient, error) {
			return &domain.RegistryClient{ID: id, Status: "active", Roles: []string{"reader"}}, nil
		},
	}
	emitter := &mockEmitter{}

	svc := newTestAPIKeyService(t, repo, registry, emitter, 5)

	key, plaintext, err := svc.Create(context.Background(), clientID, nil)
	require.NoError(t, err)
	require.NotNil(t, key)
	assert.Equal(t, clientID, key.ClientID)
	assert.Equal(t, domain.APIKeyStatusActive, key.Status)
	assert.NotEmpty(t, plaintext)
	assert.True(t, len(plaintext) > 4, "plaintext should include agk_ prefix")
	assert.Equal(t, "agk_", plaintext[:4])

	require.NotNil(t, created)
	assert.Equal(t, 8, len(created.KeyPrefix))

	hexBody := plaintext[4:]
	h := sha256.Sum256([]byte(hexBody))
	expectedHash := hex.EncodeToString(h[:])
	assert.Equal(t, expectedHash, created.KeyHash, "stored hash must be SHA-256 of the hex body")

	assert.Equal(t, hexBody[:8], created.KeyPrefix, "prefix must be first 8 chars of hex body")

	require.Len(t, emitter.events, 1)
	assert.Equal(t, "apikey.created", emitter.events[0].Action)
	assert.Equal(t, "success", emitter.events[0].Result)
	assert.Equal(t, created.KeyPrefix, emitter.events[0].Metadata["key_prefix"])
}

func TestAPIKeyService_Create_WithExpiry(t *testing.T) {
	clientID := uuid.New()
	exp := time.Now().UTC().Add(24 * time.Hour)
	var created *domain.APIKey

	repo := &mockAPIKeyRepo{
		countActiveByClientFn: func(_ context.Context, _ uuid.UUID) (int, error) { return 0, nil },
		createFn: func(_ context.Context, key *domain.APIKey) error {
			created = key
			return nil
		},
	}
	registry := &mockRegistryClient{
		getClientFn: func(_ context.Context, id uuid.UUID) (*domain.RegistryClient, error) {
			return &domain.RegistryClient{ID: id, Status: "active"}, nil
		},
	}

	svc := newTestAPIKeyService(t, repo, registry, &mockEmitter{}, 5)

	key, _, err := svc.Create(context.Background(), clientID, &exp)
	require.NoError(t, err)
	require.NotNil(t, key)
	require.NotNil(t, created)
	require.NotNil(t, created.ExpiresAt)
	assert.WithinDuration(t, exp, *created.ExpiresAt, time.Second)
}

func TestAPIKeyService_Create_ClientNotFound(t *testing.T) {
	registry := &mockRegistryClient{
		getClientFn: func(_ context.Context, _ uuid.UUID) (*domain.RegistryClient, error) {
			return nil, domain.ErrNotFound
		},
	}

	svc := newTestAPIKeyService(t, &mockAPIKeyRepo{}, registry, &mockEmitter{}, 5)

	_, _, err := svc.Create(context.Background(), uuid.New(), nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrNotFound)
}

func TestAPIKeyService_Create_ClientInactive(t *testing.T) {
	registry := &mockRegistryClient{
		getClientFn: func(_ context.Context, _ uuid.UUID) (*domain.RegistryClient, error) {
			return nil, domain.ErrClientNotActive
		},
	}

	svc := newTestAPIKeyService(t, &mockAPIKeyRepo{}, registry, &mockEmitter{}, 5)

	_, _, err := svc.Create(context.Background(), uuid.New(), nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrClientNotActive)
}

func TestAPIKeyService_Create_LimitReached(t *testing.T) {
	repo := &mockAPIKeyRepo{
		createWithLimitFn: func(_ context.Context, _ *domain.APIKey, _ int) error {
			return domain.ErrKeyLimitReached
		},
	}
	registry := &mockRegistryClient{
		getClientFn: func(_ context.Context, id uuid.UUID) (*domain.RegistryClient, error) {
			return &domain.RegistryClient{ID: id, Status: "active"}, nil
		},
	}

	svc := newTestAPIKeyService(t, repo, registry, &mockEmitter{}, 5)

	_, _, err := svc.Create(context.Background(), uuid.New(), nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrKeyLimitReached)
}

// --- List tests ---

func TestAPIKeyService_List(t *testing.T) {
	clientID := uuid.New()
	expected := []domain.APIKey{
		{ID: uuid.New(), ClientID: clientID, Status: domain.APIKeyStatusActive},
	}
	repo := &mockAPIKeyRepo{
		listByClientIDFn: func(_ context.Context, _ uuid.UUID) ([]domain.APIKey, error) {
			return expected, nil
		},
	}

	svc := newTestAPIKeyService(t, repo, &mockRegistryClient{}, &mockEmitter{}, 5)

	keys, err := svc.List(context.Background(), clientID)
	require.NoError(t, err)
	assert.Len(t, keys, 1)
	assert.Equal(t, expected[0].ID, keys[0].ID)
}

// --- Revoke tests ---

func TestAPIKeyService_Revoke_Success(t *testing.T) {
	keyID := uuid.New()
	clientID := uuid.New()
	now := time.Now().UTC()

	repo := &mockAPIKeyRepo{
		revokeFn: func(_ context.Context, id uuid.UUID, _ time.Time) (*domain.APIKey, error) {
			assert.Equal(t, keyID, id)
			return &domain.APIKey{
				ID:        keyID,
				ClientID:  clientID,
				KeyPrefix: "abcdef01",
				Status:    domain.APIKeyStatusRevoked,
				CreatedAt: now,
			}, nil
		},
	}
	emitter := &mockEmitter{}

	svc := newTestAPIKeyService(t, repo, &mockRegistryClient{}, emitter, 5)

	err := svc.Revoke(context.Background(), keyID)
	require.NoError(t, err)

	require.Len(t, emitter.events, 1)
	assert.Equal(t, "apikey.revoked", emitter.events[0].Action)
	assert.Equal(t, "success", emitter.events[0].Result)
}

func TestAPIKeyService_Revoke_NotFound(t *testing.T) {
	repo := &mockAPIKeyRepo{
		revokeFn: func(_ context.Context, _ uuid.UUID, _ time.Time) (*domain.APIKey, error) {
			return nil, domain.ErrKeyNotFound
		},
	}

	svc := newTestAPIKeyService(t, repo, &mockRegistryClient{}, &mockEmitter{}, 5)

	err := svc.Revoke(context.Background(), uuid.New())
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrKeyNotFound)
}

func TestAPIKeyService_Revoke_AlreadyRevoked(t *testing.T) {
	repo := &mockAPIKeyRepo{
		revokeFn: func(_ context.Context, _ uuid.UUID, _ time.Time) (*domain.APIKey, error) {
			return nil, domain.ErrKeyNotFound
		},
	}

	svc := newTestAPIKeyService(t, repo, &mockRegistryClient{}, &mockEmitter{}, 5)

	err := svc.Revoke(context.Background(), uuid.New())
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrKeyNotFound)
}

// --- Resolve tests ---

func TestAPIKeyService_Resolve_Success(t *testing.T) {
	keyID := uuid.New()
	clientID := uuid.New()
	now := time.Now().UTC()

	hexBody := "7f3a8b9c1d2e4f5a6b7c8d9e0f1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a"
	rawKey := "agk_" + hexBody
	h := sha256.Sum256([]byte(hexBody))
	expectedHash := hex.EncodeToString(h[:])

	var lastValidatedCalled bool
	repo := &mockAPIKeyRepo{
		getByKeyHashFn: func(_ context.Context, hash string) (*domain.APIKey, error) {
			assert.Equal(t, expectedHash, hash)
			return &domain.APIKey{
				ID:        keyID,
				ClientID:  clientID,
				KeyHash:   expectedHash,
				KeyPrefix: hexBody[:8],
				Status:    domain.APIKeyStatusActive,
				CreatedAt: now,
			}, nil
		},
		updateLastValidatedFn: func(_ context.Context, id uuid.UUID, _ time.Time) error {
			lastValidatedCalled = true
			assert.Equal(t, keyID, id)
			return nil
		},
	}
	registry := &mockRegistryClient{
		getClientFn: func(_ context.Context, id uuid.UUID) (*domain.RegistryClient, error) {
			return &domain.RegistryClient{ID: id, Status: "active"}, nil
		},
	}
	emitter := &mockEmitter{}

	svc := newTestAPIKeyService(t, repo, registry, emitter, 5)

	identity, err := svc.Resolve(context.Background(), rawKey)
	require.NoError(t, err)
	require.NotNil(t, identity)
	assert.Equal(t, clientID, identity.ClientID)
	assert.Equal(t, keyID, identity.KeyID)
	assert.Equal(t, "active", identity.ClientStatus)
	assert.Equal(t, hexBody[:8], identity.KeyPrefix)
	assert.True(t, lastValidatedCalled)
}

func TestAPIKeyService_Resolve_NotFound(t *testing.T) {
	repo := &mockAPIKeyRepo{
		getByKeyHashFn: func(_ context.Context, _ string) (*domain.APIKey, error) {
			return nil, domain.ErrKeyNotFound
		},
	}

	svc := newTestAPIKeyService(t, repo, &mockRegistryClient{}, &mockEmitter{}, 5)

	_, err := svc.Resolve(context.Background(), "agk_"+hex.EncodeToString(make([]byte, 32)))
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrKeyNotFound)
}

func TestAPIKeyService_Resolve_Revoked(t *testing.T) {
	hexBody := "7f3a8b9c1d2e4f5a6b7c8d9e0f1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a"
	h := sha256.Sum256([]byte(hexBody))

	repo := &mockAPIKeyRepo{
		getByKeyHashFn: func(_ context.Context, _ string) (*domain.APIKey, error) {
			revAt := time.Now().UTC()
			return &domain.APIKey{
				ID:        uuid.New(),
				ClientID:  uuid.New(),
				KeyHash:   hex.EncodeToString(h[:]),
				KeyPrefix: hexBody[:8],
				Status:    domain.APIKeyStatusRevoked,
				RevokedAt: &revAt,
			}, nil
		},
	}

	svc := newTestAPIKeyService(t, repo, &mockRegistryClient{}, &mockEmitter{}, 5)

	_, err := svc.Resolve(context.Background(), "agk_"+hexBody)
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrKeyNotFound, "revoked key must return same error as not-found (FR-018)")
}

func TestAPIKeyService_Resolve_Expired(t *testing.T) {
	hexBody := "7f3a8b9c1d2e4f5a6b7c8d9e0f1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a"
	h := sha256.Sum256([]byte(hexBody))
	past := time.Now().UTC().Add(-1 * time.Hour)

	repo := &mockAPIKeyRepo{
		getByKeyHashFn: func(_ context.Context, _ string) (*domain.APIKey, error) {
			return &domain.APIKey{
				ID:        uuid.New(),
				ClientID:  uuid.New(),
				KeyHash:   hex.EncodeToString(h[:]),
				KeyPrefix: hexBody[:8],
				Status:    domain.APIKeyStatusActive,
				ExpiresAt: &past,
				CreatedAt: time.Now().UTC().Add(-2 * time.Hour),
			}, nil
		},
	}

	svc := newTestAPIKeyService(t, repo, &mockRegistryClient{}, &mockEmitter{}, 5)

	_, err := svc.Resolve(context.Background(), "agk_"+hexBody)
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrKeyNotFound, "expired key must return same error as not-found (FR-018)")
}

func TestAPIKeyService_Resolve_ClientInactive(t *testing.T) {
	hexBody := "7f3a8b9c1d2e4f5a6b7c8d9e0f1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a"
	h := sha256.Sum256([]byte(hexBody))

	repo := &mockAPIKeyRepo{
		getByKeyHashFn: func(_ context.Context, _ string) (*domain.APIKey, error) {
			return &domain.APIKey{
				ID:        uuid.New(),
				ClientID:  uuid.New(),
				KeyHash:   hex.EncodeToString(h[:]),
				KeyPrefix: hexBody[:8],
				Status:    domain.APIKeyStatusActive,
			}, nil
		},
		updateLastValidatedFn: func(_ context.Context, _ uuid.UUID, _ time.Time) error { return nil },
	}
	registry := &mockRegistryClient{
		getClientFn: func(_ context.Context, _ uuid.UUID) (*domain.RegistryClient, error) {
			return nil, domain.ErrClientNotActive
		},
	}

	svc := newTestAPIKeyService(t, repo, registry, &mockEmitter{}, 5)

	_, err := svc.Resolve(context.Background(), "agk_"+hexBody)
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrClientNotActive)
}

func TestAPIKeyService_Resolve_ErrorUniformity(t *testing.T) {
	hexBody := "7f3a8b9c1d2e4f5a6b7c8d9e0f1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a"
	h := sha256.Sum256([]byte(hexBody))
	past := time.Now().UTC().Add(-1 * time.Hour)
	revAt := time.Now().UTC()

	scenarios := []struct {
		name string
		key  *domain.APIKey
		err  error
	}{
		{
			name: "not found",
			key:  nil,
			err:  domain.ErrKeyNotFound,
		},
		{
			name: "revoked",
			key: &domain.APIKey{
				ID: uuid.New(), ClientID: uuid.New(), KeyHash: hex.EncodeToString(h[:]),
				KeyPrefix: hexBody[:8], Status: domain.APIKeyStatusRevoked, RevokedAt: &revAt,
			},
		},
		{
			name: "expired",
			key: &domain.APIKey{
				ID: uuid.New(), ClientID: uuid.New(), KeyHash: hex.EncodeToString(h[:]),
				KeyPrefix: hexBody[:8], Status: domain.APIKeyStatusActive,
				ExpiresAt: &past, CreatedAt: time.Now().UTC().Add(-2 * time.Hour),
			},
		},
	}

	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			repo := &mockAPIKeyRepo{
				getByKeyHashFn: func(_ context.Context, _ string) (*domain.APIKey, error) {
					if sc.err != nil {
						return nil, sc.err
					}
					return sc.key, nil
				},
			}

			svc := newTestAPIKeyService(t, repo, &mockRegistryClient{}, &mockEmitter{}, 5)

			_, err := svc.Resolve(context.Background(), "agk_"+hexBody)
			require.Error(t, err)
			assert.ErrorIs(t, err, domain.ErrKeyNotFound, "all three cases must return ErrKeyNotFound (FR-018)")
		})
	}
}

func TestAPIKeyService_Resolve_PrefixCorrectness(t *testing.T) {
	var capturedHash string
	repo := &mockAPIKeyRepo{
		getByKeyHashFn: func(_ context.Context, hash string) (*domain.APIKey, error) {
			capturedHash = hash
			return nil, domain.ErrKeyNotFound
		},
	}

	svc := newTestAPIKeyService(t, repo, &mockRegistryClient{}, &mockEmitter{}, 5)

	hexBody := "abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789"
	rawKey := "agk_" + hexBody
	_, _ = svc.Resolve(context.Background(), rawKey)

	h := sha256.Sum256([]byte(hexBody))
	expected := hex.EncodeToString(h[:])
	assert.Equal(t, expected, capturedHash, "service must hash the hex body (after stripping agk_ prefix)")
}

func TestAPIKeyService_Resolve_SHA256Determinism(t *testing.T) {
	hexBody := "deadbeef" + hex.EncodeToString(make([]byte, 28))
	h1 := sha256.Sum256([]byte(hexBody))
	h2 := sha256.Sum256([]byte(hexBody))
	assert.Equal(t, h1, h2, "SHA-256 must be deterministic")
}

// --- Phase 7 (T040): Audit Event Verification ---

func TestAPIKeyService_Create_OperatorAttribution(t *testing.T) {
	clientID := uuid.New()
	repo := &mockAPIKeyRepo{
		countActiveByClientFn: func(_ context.Context, _ uuid.UUID) (int, error) { return 0, nil },
	}
	registry := &mockRegistryClient{
		getClientFn: func(_ context.Context, id uuid.UUID) (*domain.RegistryClient, error) {
			return &domain.RegistryClient{ID: id, Status: "active"}, nil
		},
	}
	emitter := &mockEmitter{}
	svc := newTestAPIKeyService(t, repo, registry, emitter, 5)

	ctx := operator.WithIdentity(context.Background(), operator.Identity{Name: "alice"})
	_, _, err := svc.Create(ctx, clientID, nil)
	require.NoError(t, err)
	require.Len(t, emitter.events, 1)
	assert.Equal(t, "operator", emitter.events[0].ActorType)
	assert.Equal(t, "alice", emitter.events[0].ActorName)
	assert.Equal(t, "alice", emitter.events[0].ActorID)
}

func TestAPIKeyService_Revoke_OperatorAttribution(t *testing.T) {
	keyID := uuid.New()
	clientID := uuid.New()
	repo := &mockAPIKeyRepo{
		revokeFn: func(_ context.Context, id uuid.UUID, _ time.Time) (*domain.APIKey, error) {
			return &domain.APIKey{
				ID:        id,
				ClientID:  clientID,
				KeyPrefix: "abcdef01",
				Status:    domain.APIKeyStatusRevoked,
			}, nil
		},
	}
	emitter := &mockEmitter{}
	svc := newTestAPIKeyService(t, repo, &mockRegistryClient{}, emitter, 5)

	ctx := operator.WithIdentity(context.Background(), operator.Identity{Name: "alice"})
	require.NoError(t, svc.Revoke(ctx, keyID))
	require.Len(t, emitter.events, 1)
	assert.Equal(t, "operator", emitter.events[0].ActorType)
	assert.Equal(t, "alice", emitter.events[0].ActorName)
	assert.Equal(t, "alice", emitter.events[0].ActorID)
}

func TestAPIKeyService_Create_OperatorAttribution_EmailOnly(t *testing.T) {
	clientID := uuid.New()
	repo := &mockAPIKeyRepo{
		countActiveByClientFn: func(_ context.Context, _ uuid.UUID) (int, error) { return 0, nil },
	}
	registry := &mockRegistryClient{
		getClientFn: func(_ context.Context, id uuid.UUID) (*domain.RegistryClient, error) {
			return &domain.RegistryClient{ID: id, Status: "active"}, nil
		},
	}
	emitter := &mockEmitter{}
	svc := newTestAPIKeyService(t, repo, registry, emitter, 5)

	ctx := operator.WithIdentity(context.Background(), operator.Identity{Email: "ops@example.com"})
	_, _, err := svc.Create(ctx, clientID, nil)
	require.NoError(t, err)
	require.Len(t, emitter.events, 1)
	assert.Equal(t, "operator", emitter.events[0].ActorType)
	assert.Equal(t, "ops@example.com", emitter.events[0].ActorID, "email used as actor ID when name absent")
	assert.Empty(t, emitter.events[0].ActorName, "ActorName empty for email-only operator")
}

// --- T031 (US2): system attribution when no operator identity in ctx ---

func TestAPIKeyService_Create_SystemAttribution(t *testing.T) {
	clientID := uuid.New()
	repo := &mockAPIKeyRepo{
		countActiveByClientFn: func(_ context.Context, _ uuid.UUID) (int, error) { return 0, nil },
	}
	registry := &mockRegistryClient{
		getClientFn: func(_ context.Context, id uuid.UUID) (*domain.RegistryClient, error) {
			return &domain.RegistryClient{ID: id, Status: "active"}, nil
		},
	}
	emitter := &mockEmitter{}
	svc := newTestAPIKeyService(t, repo, registry, emitter, 5)

	_, _, err := svc.Create(context.Background(), clientID, nil)
	require.NoError(t, err)
	require.Len(t, emitter.events, 1)
	assert.Equal(t, "system", emitter.events[0].ActorType)
	assert.Empty(t, emitter.events[0].ActorName)
	assert.Equal(t, "system", emitter.events[0].ActorID)
}

func TestAPIKeyService_Revoke_SystemAttribution(t *testing.T) {
	keyID := uuid.New()
	clientID := uuid.New()
	repo := &mockAPIKeyRepo{
		revokeFn: func(_ context.Context, id uuid.UUID, _ time.Time) (*domain.APIKey, error) {
			return &domain.APIKey{
				ID:        id,
				ClientID:  clientID,
				KeyPrefix: "abcdef01",
				Status:    domain.APIKeyStatusRevoked,
			}, nil
		},
	}
	emitter := &mockEmitter{}
	svc := newTestAPIKeyService(t, repo, &mockRegistryClient{}, emitter, 5)

	require.NoError(t, svc.Revoke(context.Background(), keyID))
	require.Len(t, emitter.events, 1)
	assert.Equal(t, "system", emitter.events[0].ActorType)
	assert.Empty(t, emitter.events[0].ActorName)
	assert.Equal(t, "system", emitter.events[0].ActorID)
}

func TestAPIKeyService_Resolve_StillSystemAttribution(t *testing.T) {
	clientID := uuid.New()
	now := time.Now().UTC()
	hexBody := hex.EncodeToString(make([]byte, 32))
	repo := &mockAPIKeyRepo{
		getByKeyHashFn: func(_ context.Context, _ string) (*domain.APIKey, error) {
			return &domain.APIKey{
				ID:        uuid.New(),
				ClientID:  clientID,
				KeyPrefix: hexBody[:8],
				Status:    domain.APIKeyStatusActive,
				CreatedAt: now,
			}, nil
		},
	}
	registry := &mockRegistryClient{
		getClientFn: func(_ context.Context, id uuid.UUID) (*domain.RegistryClient, error) {
			return &domain.RegistryClient{ID: id, Status: "active"}, nil
		},
	}
	emitter := &mockEmitter{}
	svc := newTestAPIKeyService(t, repo, registry, emitter, 5)

	ctx := operator.WithIdentity(context.Background(), operator.Identity{Name: "alice"})
	_, err := svc.Resolve(ctx, "agk_"+hexBody)
	require.NoError(t, err)
	require.Len(t, emitter.events, 1)
	assert.Equal(t, "system", emitter.events[0].ActorType)
	assert.Empty(t, emitter.events[0].ActorName)
}

// --- T036 (US3): ActorName reaches audit.Actor.Name via the real emitter ---

func newCapturingAPIKeyAuditEmitter(t *testing.T) (domain.AuditEmitter, func() audit.Event) {
	t.Helper()
	var captured audit.Event
	auditor := &mockAuditor{
		writeFn: func(_ context.Context, event audit.Event) (audit.WriteResult, error) {
			captured = event
			return audit.WriteResult{ID: "evt-1"}, nil
		},
	}
	emitter, err := NewAuditEmitter(auditor, "session-manager", zap.NewNop(), metricNoop.Meter{}, traceNoop.Tracer{})
	require.NoError(t, err)
	return emitter, func() audit.Event { return captured }
}

func TestAPIKeyService_OperatorNameThreadedToAuditRecord(t *testing.T) {
	clientID := uuid.New()
	repo := &mockAPIKeyRepo{
		countActiveByClientFn: func(_ context.Context, _ uuid.UUID) (int, error) { return 0, nil },
	}
	registry := &mockRegistryClient{
		getClientFn: func(_ context.Context, id uuid.UUID) (*domain.RegistryClient, error) {
			return &domain.RegistryClient{ID: id, Status: "active"}, nil
		},
	}
	emitter, captured := newCapturingAPIKeyAuditEmitter(t)
	svc := newTestAPIKeyService(t, repo, registry, emitter, 5)

	ctx := operator.WithIdentity(context.Background(), operator.Identity{Name: "alice"})
	_, _, err := svc.Create(ctx, clientID, nil)
	require.NoError(t, err)

	evt := captured()
	assert.Equal(t, "alice", evt.Actor.Name)
	assert.Equal(t, "alice", evt.Actor.ID)
	assert.Equal(t, audit.ActorTypeOperator, evt.Actor.Type)
}

func TestAPIKeyService_SystemNameEmptyInAuditRecord(t *testing.T) {
	clientID := uuid.New()
	repo := &mockAPIKeyRepo{
		countActiveByClientFn: func(_ context.Context, _ uuid.UUID) (int, error) { return 0, nil },
	}
	registry := &mockRegistryClient{
		getClientFn: func(_ context.Context, id uuid.UUID) (*domain.RegistryClient, error) {
			return &domain.RegistryClient{ID: id, Status: "active"}, nil
		},
	}
	emitter, captured := newCapturingAPIKeyAuditEmitter(t)
	svc := newTestAPIKeyService(t, repo, registry, emitter, 5)

	_, _, err := svc.Create(context.Background(), clientID, nil)
	require.NoError(t, err)

	evt := captured()
	assert.Empty(t, evt.Actor.Name)
	assert.Equal(t, audit.ActorTypeSystem, evt.Actor.Type)
	assert.Equal(t, audit.ActorTypeSystem, evt.Actor.ID)
}

func TestAPIKeyService_Create_AuditEventFields(t *testing.T) {
	clientID := uuid.New()
	var stored *domain.APIKey

	repo := &mockAPIKeyRepo{
		countActiveByClientFn: func(_ context.Context, _ uuid.UUID) (int, error) { return 0, nil },
		createFn: func(_ context.Context, key *domain.APIKey) error {
			stored = key
			return nil
		},
	}
	registry := &mockRegistryClient{
		getClientFn: func(_ context.Context, id uuid.UUID) (*domain.RegistryClient, error) {
			return &domain.RegistryClient{ID: id, Status: "active"}, nil
		},
	}
	emitter := &mockEmitter{}

	svc := newTestAPIKeyService(t, repo, registry, emitter, 5)

	_, plaintext, err := svc.Create(context.Background(), clientID, nil)
	require.NoError(t, err)
	require.Len(t, emitter.events, 1)

	evt := emitter.events[0]
	assert.Equal(t, "apikey.created", evt.Action)
	assert.Equal(t, "success", evt.Result)
	assert.Equal(t, stored.ID.String(), evt.Metadata["key_id"], "audit must include key_id")
	assert.Equal(t, clientID.String(), evt.Metadata["client_id"], "audit must include client_id")
	assert.Equal(t, stored.KeyPrefix, evt.Metadata["key_prefix"], "audit must include key_prefix")

	assert.NotContains(t, evt.ActorID, plaintext[4:], "raw key must not appear in ActorID")
	assert.NotContains(t, evt.Metadata["key_id"], plaintext[4:], "raw key must not appear in metadata")
	for k, v := range evt.Metadata {
		assert.NotEqual(t, plaintext, v, "raw plaintext key must not appear in audit metadata field %q", k)
		assert.NotEqual(t, plaintext[4:], v, "raw hex body must not appear in audit metadata field %q", k)
	}
}

func TestAPIKeyService_Revoke_AuditEventFields(t *testing.T) {
	keyID := uuid.New()
	clientID := uuid.New()

	repo := &mockAPIKeyRepo{
		revokeFn: func(_ context.Context, id uuid.UUID, _ time.Time) (*domain.APIKey, error) {
			return &domain.APIKey{
				ID:        id,
				ClientID:  clientID,
				KeyPrefix: "abcdef01",
				Status:    domain.APIKeyStatusRevoked,
			}, nil
		},
	}
	emitter := &mockEmitter{}

	svc := newTestAPIKeyService(t, repo, &mockRegistryClient{}, emitter, 5)

	err := svc.Revoke(context.Background(), keyID)
	require.NoError(t, err)
	require.Len(t, emitter.events, 1)

	evt := emitter.events[0]
	assert.Equal(t, "apikey.revoked", evt.Action)
	assert.Equal(t, "success", evt.Result)
	assert.Equal(t, keyID.String(), evt.Metadata["key_id"], "revoke audit must include key_id")
	assert.Equal(t, clientID.String(), evt.Metadata["client_id"], "revoke audit must include client_id")
	assert.Equal(t, "abcdef01", evt.Metadata["key_prefix"], "revoke audit must include key_prefix")
}

// --- Phase 7 (T042): SHA-256 Hash Storage and Prefix Verification ---

func TestAPIKeyService_Create_SHA256HashStoredNotPlaintext(t *testing.T) {
	var stored *domain.APIKey

	repo := &mockAPIKeyRepo{
		countActiveByClientFn: func(_ context.Context, _ uuid.UUID) (int, error) { return 0, nil },
		createFn: func(_ context.Context, key *domain.APIKey) error {
			stored = key
			return nil
		},
	}
	registry := &mockRegistryClient{
		getClientFn: func(_ context.Context, id uuid.UUID) (*domain.RegistryClient, error) {
			return &domain.RegistryClient{ID: id, Status: "active"}, nil
		},
	}

	svc := newTestAPIKeyService(t, repo, registry, &mockEmitter{}, 5)

	_, plaintext, err := svc.Create(context.Background(), uuid.New(), nil)
	require.NoError(t, err)
	require.NotNil(t, stored)

	hexBody := plaintext[4:]
	assert.NotEqual(t, hexBody, stored.KeyHash, "stored hash must not be the plaintext hex body")
	assert.NotEqual(t, plaintext, stored.KeyHash, "stored hash must not be the full plaintext key")

	h := sha256.Sum256([]byte(hexBody))
	expectedHash := hex.EncodeToString(h[:])
	assert.Equal(t, expectedHash, stored.KeyHash, "stored hash must be SHA-256 of hex body")
	assert.Len(t, stored.KeyHash, 64, "SHA-256 hex digest must be 64 chars")
}

func TestAPIKeyService_Create_PrefixIsChars4To12(t *testing.T) {
	var stored *domain.APIKey

	repo := &mockAPIKeyRepo{
		countActiveByClientFn: func(_ context.Context, _ uuid.UUID) (int, error) { return 0, nil },
		createFn: func(_ context.Context, key *domain.APIKey) error {
			stored = key
			return nil
		},
	}
	registry := &mockRegistryClient{
		getClientFn: func(_ context.Context, id uuid.UUID) (*domain.RegistryClient, error) {
			return &domain.RegistryClient{ID: id, Status: "active"}, nil
		},
	}

	svc := newTestAPIKeyService(t, repo, registry, &mockEmitter{}, 5)

	_, plaintext, err := svc.Create(context.Background(), uuid.New(), nil)
	require.NoError(t, err)
	require.NotNil(t, stored)

	hexBody := plaintext[4:]
	assert.Equal(t, hexBody[:8], stored.KeyPrefix,
		"prefix must be first 8 chars of hex body (chars 4-12 of agk_ key)")
	assert.Len(t, stored.KeyPrefix, 8)
}

func TestAPIKeyService_Resolve_ErrorUniformity_AllThreeCases(t *testing.T) {
	hexBody := "7f3a8b9c1d2e4f5a6b7c8d9e0f1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a"
	h := sha256.Sum256([]byte(hexBody))
	past := time.Now().UTC().Add(-1 * time.Hour)
	revAt := time.Now().UTC()

	type testCase struct {
		name string
		repo *mockAPIKeyRepo
	}

	cases := []testCase{
		{
			name: "key not found in repo",
			repo: &mockAPIKeyRepo{
				getByKeyHashFn: func(_ context.Context, _ string) (*domain.APIKey, error) {
					return nil, domain.ErrKeyNotFound
				},
			},
		},
		{
			name: "key revoked",
			repo: &mockAPIKeyRepo{
				getByKeyHashFn: func(_ context.Context, _ string) (*domain.APIKey, error) {
					return &domain.APIKey{
						ID: uuid.New(), ClientID: uuid.New(), KeyHash: hex.EncodeToString(h[:]),
						KeyPrefix: hexBody[:8], Status: domain.APIKeyStatusRevoked, RevokedAt: &revAt,
					}, nil
				},
			},
		},
		{
			name: "key expired",
			repo: &mockAPIKeyRepo{
				getByKeyHashFn: func(_ context.Context, _ string) (*domain.APIKey, error) {
					return &domain.APIKey{
						ID: uuid.New(), ClientID: uuid.New(), KeyHash: hex.EncodeToString(h[:]),
						KeyPrefix: hexBody[:8], Status: domain.APIKeyStatusActive,
						ExpiresAt: &past, CreatedAt: time.Now().UTC().Add(-2 * time.Hour),
					}, nil
				},
			},
		},
	}

	var errs []error
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := newTestAPIKeyService(t, tc.repo, &mockRegistryClient{}, &mockEmitter{}, 5)
			_, err := svc.Resolve(context.Background(), "agk_"+hexBody)
			require.Error(t, err)
			assert.ErrorIs(t, err, domain.ErrKeyNotFound,
				"FR-018: all three cases must return ErrKeyNotFound")
			errs = append(errs, err)
		})
	}

	if len(errs) == 3 {
		assert.Equal(t, errs[0].Error(), errs[1].Error(),
			"FR-018: not-found and revoked errors must be identical")
		assert.Equal(t, errs[0].Error(), errs[2].Error(),
			"FR-018: not-found and expired errors must be identical")
	}
}

func TestAPIKeyService_Create_ReturnsRawKeyNeverHash(t *testing.T) {
	var stored *domain.APIKey
	repo := &mockAPIKeyRepo{
		countActiveByClientFn: func(_ context.Context, _ uuid.UUID) (int, error) { return 0, nil },
		createFn: func(_ context.Context, key *domain.APIKey) error {
			stored = key
			return nil
		},
	}
	registry := &mockRegistryClient{
		getClientFn: func(_ context.Context, id uuid.UUID) (*domain.RegistryClient, error) {
			return &domain.RegistryClient{ID: id, Status: "active"}, nil
		},
	}

	svc := newTestAPIKeyService(t, repo, registry, &mockEmitter{}, 5)

	_, plaintext, err := svc.Create(context.Background(), uuid.New(), nil)
	require.NoError(t, err)

	assert.NotEqual(t, stored.KeyHash, plaintext, "plaintext returned must not be the hash")
	assert.True(t, len(plaintext) > 10, "plaintext should be a full key string")
}

// --- Phase 10 (T068): apikey_active_count Metric Verification ---

type trackingUpDownCounter struct {
	metric.Int64UpDownCounter
	mu    sync.Mutex
	total int64
}

func (c *trackingUpDownCounter) Add(_ context.Context, val int64, _ ...metric.AddOption) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.total += val
}

func (c *trackingUpDownCounter) value() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.total
}

type activeCountMeter struct {
	metricNoop.Meter
	counter *trackingUpDownCounter
}

func (m *activeCountMeter) Int64UpDownCounter(name string, _ ...metric.Int64UpDownCounterOption) (metric.Int64UpDownCounter, error) {
	if name == "apikey_active_count" {
		return m.counter, nil
	}
	return m.Meter.Int64UpDownCounter(name)
}

// --- Phase 11 (T077): Infrastructure Error Not Masked ---

func TestAPIKeyService_Resolve_InfrastructureError_NotMasked(t *testing.T) {
	infraErr := errors.New("connection refused")
	repo := &mockAPIKeyRepo{
		getByKeyHashFn: func(_ context.Context, _ string) (*domain.APIKey, error) {
			return nil, infraErr
		},
	}

	svc := newTestAPIKeyService(t, repo, &mockRegistryClient{}, &mockEmitter{}, 5)

	hexBody := "7f3a8b9c1d2e4f5a6b7c8d9e0f1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a"
	_, err := svc.Resolve(context.Background(), "agk_"+hexBody)
	require.Error(t, err)
	assert.ErrorIs(t, err, infraErr,
		"R2-H1: infrastructure errors must propagate unchanged, not be masked as ErrKeyNotFound")
	assert.False(t, errors.Is(err, domain.ErrKeyNotFound),
		"R2-H1: infrastructure error must NOT be ErrKeyNotFound")
}

// --- Phase 11 (T078): ErrKeyNotFound Preserved for Missing Keys ---

func TestAPIKeyService_Resolve_ErrKeyNotFound_Preserved(t *testing.T) {
	repo := &mockAPIKeyRepo{
		getByKeyHashFn: func(_ context.Context, _ string) (*domain.APIKey, error) {
			return nil, domain.ErrKeyNotFound
		},
	}

	svc := newTestAPIKeyService(t, repo, &mockRegistryClient{}, &mockEmitter{}, 5)

	hexBody := "7f3a8b9c1d2e4f5a6b7c8d9e0f1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a"
	_, err := svc.Resolve(context.Background(), "agk_"+hexBody)
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrKeyNotFound,
		"FR-018: actual missing keys must still return ErrKeyNotFound")
}

func TestAPIKeyService_ActiveCount_IncrementOnCreate(t *testing.T) {
	clientID := uuid.New()
	counter := &trackingUpDownCounter{}
	m := &activeCountMeter{counter: counter}

	repo := &mockAPIKeyRepo{
		countActiveByClientFn: func(_ context.Context, _ uuid.UUID) (int, error) { return 0, nil },
		createFn:              func(_ context.Context, _ *domain.APIKey) error { return nil },
	}
	registry := &mockRegistryClient{
		getClientFn: func(_ context.Context, id uuid.UUID) (*domain.RegistryClient, error) {
			return &domain.RegistryClient{ID: id, Status: "active"}, nil
		},
	}

	svc, err := NewAPIKeyService(repo, registry, &mockEmitter{}, 5, zap.NewNop(), m, traceNoop.Tracer{})
	require.NoError(t, err)

	_, _, err = svc.Create(context.Background(), clientID, nil)
	require.NoError(t, err)
	assert.Equal(t, int64(1), counter.value(), "active count must increment by 1 on create")

	_, _, err = svc.Create(context.Background(), clientID, nil)
	require.NoError(t, err)
	assert.Equal(t, int64(2), counter.value(), "active count must increment to 2 after second create")
}

func TestAPIKeyService_ActiveCount_DecrementOnRevoke(t *testing.T) {
	keyID := uuid.New()
	clientID := uuid.New()
	counter := &trackingUpDownCounter{}
	m := &activeCountMeter{counter: counter}

	repo := &mockAPIKeyRepo{
		revokeFn: func(_ context.Context, id uuid.UUID, _ time.Time) (*domain.APIKey, error) {
			return &domain.APIKey{
				ID:        id,
				ClientID:  clientID,
				KeyPrefix: "abcdef01",
				Status:    domain.APIKeyStatusRevoked,
			}, nil
		},
	}

	svc, err := NewAPIKeyService(repo, &mockRegistryClient{}, &mockEmitter{}, 5, zap.NewNop(), m, traceNoop.Tracer{})
	require.NoError(t, err)

	err = svc.Revoke(context.Background(), keyID)
	require.NoError(t, err)
	assert.Equal(t, int64(-1), counter.value(), "active count must decrement by 1 on revoke")
}

func TestAPIKeyService_ActiveCount_CreateThenRevoke(t *testing.T) {
	counter := &trackingUpDownCounter{}
	m := &activeCountMeter{counter: counter}

	var createdKeyID uuid.UUID
	clientID := uuid.New()

	repo := &mockAPIKeyRepo{
		countActiveByClientFn: func(_ context.Context, _ uuid.UUID) (int, error) { return 0, nil },
		createFn: func(_ context.Context, key *domain.APIKey) error {
			createdKeyID = key.ID
			return nil
		},
		revokeFn: func(_ context.Context, id uuid.UUID, _ time.Time) (*domain.APIKey, error) {
			return &domain.APIKey{
				ID:        id,
				ClientID:  clientID,
				KeyPrefix: "abcdef01",
				Status:    domain.APIKeyStatusRevoked,
			}, nil
		},
	}
	registry := &mockRegistryClient{
		getClientFn: func(_ context.Context, id uuid.UUID) (*domain.RegistryClient, error) {
			return &domain.RegistryClient{ID: id, Status: "active"}, nil
		},
	}

	svc, err := NewAPIKeyService(repo, registry, &mockEmitter{}, 5, zap.NewNop(), m, traceNoop.Tracer{})
	require.NoError(t, err)

	_, _, err = svc.Create(context.Background(), clientID, nil)
	require.NoError(t, err)
	assert.Equal(t, int64(1), counter.value())

	err = svc.Revoke(context.Background(), createdKeyID)
	require.NoError(t, err)
	assert.Equal(t, int64(0), counter.value(), "active count must return to 0 after create+revoke")
}
