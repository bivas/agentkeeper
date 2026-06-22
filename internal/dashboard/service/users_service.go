// Package service implements dashboard BFF application orchestration.
package service

import (
	"time"

	"github.com/bivas/agentkeeper/internal/dashboard/domain"
)

// UsersServiceConfig holds slice-specific settings for Users orchestration.
type UsersServiceConfig struct {
	ActiveSessionCountLookback time.Duration
	ActiveSessionCountWindow   time.Duration
	ActiveSessionCountMaxPages int
}

// UsersService orchestrates Users slice fan-out, aggregation, and operator-intent audit.
type UsersService struct {
	admin   domain.ClientAdminPort
	session domain.SessionManagerPort
	audit   domain.AuditEmitter
	cfg     UsersServiceConfig
}

// NewUsersService constructs a UsersService with the given downstream ports and config.
func NewUsersService(
	adminPort domain.ClientAdminPort,
	sessionPort domain.SessionManagerPort,
	auditEmitter domain.AuditEmitter,
	cfg UsersServiceConfig,
) *UsersService {
	return &UsersService{
		admin:   adminPort,
		session: sessionPort,
		audit:   auditEmitter,
		cfg:     cfg,
	}
}
