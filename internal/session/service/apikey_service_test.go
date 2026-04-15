package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/metric/noop"
	traceNoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/session/domain"
)

// --- mocks for APIKeyService tests ---

type mockAPIKeyRepo struct {
	createFn              func(ctx context.Context, key *domain.APIKey) error
	getByKeyHashFn        func(ctx context.Context, keyHash string) (*domain.APIKey, error)
	listByClientIDFn      func(ctx context.Context, clientID uuid.UUID) ([]domain.APIKey, error)
	revokeFn              func(ctx context.Context, keyID uuid.UUID, revokedAt time.Time) error
	countActiveByClientFn func(ctx context.Context, clientID uuid.UUID) (int, error)
	updateLastValidatedFn func(ctx context.Context, keyID uuid.UUID, at time.Time) error
}

func (m *mockAPIKeyRepo) Create(ctx context.Context, key *domain.APIKey) error {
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

func (m *mockAPIKeyRepo) Revoke(ctx context.Context, keyID uuid.UUID, revokedAt time.Time) error {
	if m.revokeFn != nil {
		return m.revokeFn(ctx, keyID, revokedAt)
	}
	return nil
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
	svc, err := NewAPIKeyService(repo, registry, emitter, maxKeys, zap.NewNop(), noop.Meter{}, traceNoop.Tracer{})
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
		countActiveByClientFn: func(_ context.Context, _ uuid.UUID) (int, error) { return 5, nil },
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
		revokeFn: func(_ context.Context, id uuid.UUID, _ time.Time) error {
			assert.Equal(t, keyID, id)
			return nil
		},
		getByKeyHashFn: func(_ context.Context, _ string) (*domain.APIKey, error) {
			return &domain.APIKey{
				ID:        keyID,
				ClientID:  clientID,
				KeyPrefix: "abcdef01",
				Status:    domain.APIKeyStatusActive,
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
		revokeFn: func(_ context.Context, _ uuid.UUID, _ time.Time) error {
			return domain.ErrKeyNotFound
		},
	}

	svc := newTestAPIKeyService(t, repo, &mockRegistryClient{}, &mockEmitter{}, 5)

	err := svc.Revoke(context.Background(), uuid.New())
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrKeyNotFound)
}

func TestAPIKeyService_Revoke_AlreadyRevoked(t *testing.T) {
	repo := &mockAPIKeyRepo{
		revokeFn: func(_ context.Context, _ uuid.UUID, _ time.Time) error {
			return domain.ErrKeyNotFound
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
