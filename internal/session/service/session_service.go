// Package service implements business logic for the session-manager domain.
package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/google/uuid"

	sessioncache "github.com/bivas/agentkeeper/internal/session/cache"
	"github.com/bivas/agentkeeper/internal/session/domain"
)

// SessionServiceImpl implements domain.SessionService.
type SessionServiceImpl struct {
	sessions domain.SessionRepository
	creds    domain.CredentialRepository
	auth     domain.Authenticator
	registry domain.ClientRegistryClient
	cache    domain.SessionCache
	audit    domain.AuditEmitter
	ttl      time.Duration
}

// NewSessionService creates a SessionService with all dependencies.
func NewSessionService(
	sessions domain.SessionRepository,
	creds domain.CredentialRepository,
	auth domain.Authenticator,
	registry domain.ClientRegistryClient,
	cache domain.SessionCache,
	audit domain.AuditEmitter,
	ttl time.Duration,
) domain.SessionService {
	if cache == nil {
		cache = sessioncache.Noop()
	}
	return &SessionServiceImpl{
		sessions: sessions,
		creds:    creds,
		auth:     auth,
		registry: registry,
		cache:    cache,
		audit:    audit,
		ttl:      ttl,
	}
}

func (s *SessionServiceImpl) Create(ctx context.Context, clientID uuid.UUID, secret string) (*domain.Session, string, error) {
	if err := s.auth.Authenticate(ctx, clientID, secret); err != nil {
		s.audit.Emit(ctx, domain.AuditEvent{
			Action:     "session.create-denied",
			ActorID:    clientID.String(),
			ActorType:  "client",
			TargetID:   clientID.String(),
			TargetType: "client",
			Result:     "denied",
			Metadata:   map[string]string{"reason": "authentication_failed"},
		})
		return nil, "", err
	}

	rc, err := s.registry.GetClient(ctx, clientID)
	if err != nil {
		if err != domain.ErrInfrastructure {
			s.audit.Emit(ctx, domain.AuditEvent{
				Action:     "session.create-denied",
				ActorID:    clientID.String(),
				ActorType:  "client",
				TargetID:   clientID.String(),
				TargetType: "client",
				Result:     "denied",
				Metadata:   map[string]string{"reason": "client_not_active"},
			})
		}
		return nil, "", err
	}

	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, "", fmt.Errorf("%w: generate token: %w", domain.ErrInfrastructure, err)
	}
	rawToken := hex.EncodeToString(tokenBytes)

	hash := sha256.Sum256([]byte(rawToken))
	tokenHash := hex.EncodeToString(hash[:])

	now := time.Now().UTC()
	session := &domain.Session{
		ID:             uuid.New(),
		ClientID:       clientID,
		TokenHash:      tokenHash,
		Status:         domain.SessionStatusActive,
		CreatedAt:      now,
		ExpiresAt:      now.Add(s.ttl),
		LastActivityAt: now,
	}

	if err := s.sessions.Create(ctx, session); err != nil {
		return nil, "", err
	}

	s.audit.Emit(ctx, domain.AuditEvent{
		Action:     "session.create",
		ActorID:    clientID.String(),
		ActorType:  "client",
		TargetID:   session.ID.String(),
		TargetType: "session",
		Result:     "success",
		Metadata: map[string]string{
			"client_id": clientID.String(),
			"roles":     fmt.Sprintf("%v", rc.Roles),
		},
	})

	return session, rawToken, nil
}

func (s *SessionServiceImpl) Validate(ctx context.Context, token string) (*domain.ValidationResult, error) {
	hash := sha256.Sum256([]byte(token))
	tokenHash := hex.EncodeToString(hash[:])

	if entry, ok := s.cache.Get(tokenHash); ok {
		return s.evaluateCacheEntry(ctx, entry)
	}

	session, err := s.sessions.GetByTokenHash(ctx, tokenHash)
	if err != nil {
		if err == domain.ErrNotFound {
			s.audit.Emit(ctx, domain.AuditEvent{
				Action:     "session.validate-denied",
				ActorID:    "unknown",
				ActorType:  "system",
				TargetID:   "unknown",
				TargetType: "session",
				Result:     "denied",
				Metadata:   map[string]string{"reason": "session not found"},
			})
			return &domain.ValidationResult{Valid: false, DenialReason: "session not found"}, nil
		}
		return nil, err
	}

	return s.evaluateSession(ctx, session, tokenHash)
}

func (s *SessionServiceImpl) evaluateCacheEntry(ctx context.Context, entry *domain.CacheEntry) (*domain.ValidationResult, error) {
	now := time.Now().UTC()

	if entry.Status == domain.SessionStatusRevoked {
		s.audit.Emit(ctx, domain.AuditEvent{
			Action:     "session.validate-denied",
			ActorID:    entry.ClientID.String(),
			ActorType:  "client",
			TargetID:   entry.SessionID.String(),
			TargetType: "session",
			Result:     "denied",
			Metadata:   map[string]string{"reason": "session revoked"},
		})
		return &domain.ValidationResult{Valid: false, DenialReason: "session revoked"}, nil
	}

	if now.After(entry.ExpiresAt) {
		s.audit.Emit(ctx, domain.AuditEvent{
			Action:     "session.validate-denied",
			ActorID:    entry.ClientID.String(),
			ActorType:  "client",
			TargetID:   entry.SessionID.String(),
			TargetType: "session",
			Result:     "denied",
			Metadata:   map[string]string{"reason": "session expired"},
		})
		return &domain.ValidationResult{Valid: false, DenialReason: "session expired"}, nil
	}

	_ = s.sessions.UpdateLastActivity(ctx, entry.SessionID, now)

	return &domain.ValidationResult{
		Valid:        true,
		SessionID:    entry.SessionID,
		ClientID:     entry.ClientID,
		Roles:        entry.Roles,
		Status:       entry.Status,
		ExpiresAt:    entry.ExpiresAt,
		RemainingTTL: time.Until(entry.ExpiresAt),
	}, nil
}

func (s *SessionServiceImpl) evaluateSession(ctx context.Context, session *domain.Session, tokenHash string) (*domain.ValidationResult, error) {
	now := time.Now().UTC()

	if session.Status == domain.SessionStatusRevoked {
		s.audit.Emit(ctx, domain.AuditEvent{
			Action:     "session.validate-denied",
			ActorID:    session.ClientID.String(),
			ActorType:  "client",
			TargetID:   session.ID.String(),
			TargetType: "session",
			Result:     "denied",
			Metadata:   map[string]string{"reason": "session revoked"},
		})
		return &domain.ValidationResult{Valid: false, DenialReason: "session revoked"}, nil
	}

	if now.After(session.ExpiresAt) {
		s.audit.Emit(ctx, domain.AuditEvent{
			Action:     "session.validate-denied",
			ActorID:    session.ClientID.String(),
			ActorType:  "client",
			TargetID:   session.ID.String(),
			TargetType: "session",
			Result:     "denied",
			Metadata:   map[string]string{"reason": "session expired"},
		})
		return &domain.ValidationResult{Valid: false, DenialReason: "session expired"}, nil
	}

	rc, err := s.registry.GetClient(ctx, session.ClientID)
	if err != nil {
		if err == domain.ErrInfrastructure {
			return nil, err
		}
		rc = &domain.RegistryClient{ID: session.ClientID, Roles: nil}
	}

	_ = s.sessions.UpdateLastActivity(ctx, session.ID, now)

	s.cache.Store(&domain.CacheEntry{
		TokenHash: tokenHash,
		SessionID: session.ID,
		ClientID:  session.ClientID,
		Roles:     rc.Roles,
		Status:    session.Status,
		ExpiresAt: session.ExpiresAt,
		LoadedAt:  now,
	})

	return &domain.ValidationResult{
		Valid:        true,
		SessionID:    session.ID,
		ClientID:     session.ClientID,
		Roles:        rc.Roles,
		Status:       session.Status,
		ExpiresAt:    session.ExpiresAt,
		RemainingTTL: time.Until(session.ExpiresAt),
	}, nil
}

func (s *SessionServiceImpl) Refresh(ctx context.Context, sessionID uuid.UUID) (*domain.Session, error) {
	session, err := s.sessions.GetByID(ctx, sessionID)
	if err != nil {
		return nil, err
	}

	if session.Status == domain.SessionStatusRevoked {
		return nil, domain.ErrSessionRevoked
	}

	now := time.Now().UTC()
	if now.After(session.ExpiresAt) {
		return nil, domain.ErrSessionExpired
	}

	newExpiresAt := now.Add(s.ttl)
	if err := s.sessions.RefreshExpiry(ctx, sessionID, newExpiresAt); err != nil {
		return nil, err
	}

	session.ExpiresAt = newExpiresAt
	s.cache.InvalidateByClient(session.ClientID)

	s.audit.Emit(ctx, domain.AuditEvent{
		Action:     "session.refresh",
		ActorID:    session.ClientID.String(),
		ActorType:  "client",
		TargetID:   sessionID.String(),
		TargetType: "session",
		Result:     "success",
	})

	return session, nil
}

func (s *SessionServiceImpl) RevokeByClient(ctx context.Context, clientID uuid.UUID) (int, error) {
	count, err := s.sessions.RevokeByClient(ctx, clientID)
	if err != nil {
		return 0, err
	}

	s.cache.InvalidateByClient(clientID)

	if count > 0 {
		s.audit.Emit(ctx, domain.AuditEvent{
			Action:     "session.revoke",
			ActorID:    "operator",
			ActorType:  "operator",
			TargetID:   clientID.String(),
			TargetType: "client",
			Result:     "success",
			Metadata: map[string]string{
				"client_id":     clientID.String(),
				"revoked_count": fmt.Sprintf("%d", count),
			},
		})
	}

	return count, nil
}

func (s *SessionServiceImpl) Get(ctx context.Context, sessionID uuid.UUID) (*domain.Session, error) {
	return s.sessions.GetByID(ctx, sessionID)
}

func (s *SessionServiceImpl) SweepExpired(ctx context.Context) (int, error) {
	ids, err := s.sessions.SweepExpired(ctx)
	if err != nil {
		return 0, err
	}

	for _, id := range ids {
		s.audit.Emit(ctx, domain.AuditEvent{
			Action:     "session.expire",
			ActorID:    "system",
			ActorType:  "system",
			TargetID:   id.String(),
			TargetType: "session",
			Result:     "success",
		})
	}

	return len(ids), nil
}
