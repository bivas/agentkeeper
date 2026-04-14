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

func (s *SessionServiceImpl) Validate(_ context.Context, _ string) (*domain.ValidationResult, error) {
	return &domain.ValidationResult{Valid: false, DenialReason: "not implemented"}, nil
}

func (s *SessionServiceImpl) Refresh(_ context.Context, _ uuid.UUID) (*domain.Session, error) {
	return nil, domain.ErrNotFound
}

func (s *SessionServiceImpl) RevokeByClient(_ context.Context, _ uuid.UUID) (int, error) {
	return 0, nil
}

func (s *SessionServiceImpl) Get(_ context.Context, _ uuid.UUID) (*domain.Session, error) {
	return nil, domain.ErrNotFound
}

func (s *SessionServiceImpl) SweepExpired(_ context.Context) (int, error) {
	return 0, nil
}
