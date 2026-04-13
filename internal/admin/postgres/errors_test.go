package postgres

import (
	"context"
	"fmt"
	"net"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"

	"github.com/bivas/agentkeeper/internal/admin/domain"
)

func TestWrapInfraError_NonClass23PgError_Wrapped(t *testing.T) {
	pgErr := &pgconn.PgError{
		Severity: "ERROR",
		Code:     "42P01",
		Message:  "undefined_table",
	}
	err := wrapInfraError(pgErr)
	assert.ErrorIs(t, err, domain.ErrInfrastructure)
	assert.ErrorAs(t, err, new(*pgconn.PgError))
}

func TestWrapInfraError_Class23PgError_Unchanged(t *testing.T) {
	pgErr := &pgconn.PgError{
		Severity: "ERROR",
		Code:     "23505",
		Message:  "unique_violation",
	}
	err := wrapInfraError(pgErr)
	assert.NotErrorIs(t, err, domain.ErrInfrastructure)
	assert.Equal(t, pgErr, err)
}

func TestWrapInfraError_ConnectError_Wrapped(t *testing.T) {
	connErr := &pgconn.ConnectError{
		Config: &pgconn.Config{Host: "localhost", User: "test", Database: "testdb"},
	}
	err := wrapInfraError(connErr)
	assert.ErrorIs(t, err, domain.ErrInfrastructure)
	assert.ErrorAs(t, err, new(*pgconn.ConnectError))
}

func TestWrapInfraError_NetOpError_Wrapped(t *testing.T) {
	opErr := &net.OpError{
		Op:  "dial",
		Net: "tcp",
		Err: fmt.Errorf("connection refused"),
	}
	err := wrapInfraError(opErr)
	assert.ErrorIs(t, err, domain.ErrInfrastructure)
	assert.ErrorAs(t, err, new(*net.OpError))
}

func TestWrapInfraError_DeadlineExceeded_Wrapped(t *testing.T) {
	err := wrapInfraError(context.DeadlineExceeded)
	assert.ErrorIs(t, err, domain.ErrInfrastructure)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestWrapInfraError_GenericError_Unchanged(t *testing.T) {
	orig := fmt.Errorf("some application error")
	err := wrapInfraError(orig)
	assert.NotErrorIs(t, err, domain.ErrInfrastructure)
	assert.Equal(t, orig, err)
}

func TestWrapInfraError_WrappedNonClass23PgError_Wrapped(t *testing.T) {
	pgErr := &pgconn.PgError{
		Severity: "ERROR",
		Code:     "08006",
		Message:  "connection_failure",
	}
	wrapped := fmt.Errorf("repo: %w", pgErr)
	err := wrapInfraError(wrapped)
	assert.ErrorIs(t, err, domain.ErrInfrastructure)
	assert.ErrorAs(t, err, new(*pgconn.PgError))
}

func TestWrapInfraError_WrappedClass23PgError_Unchanged(t *testing.T) {
	pgErr := &pgconn.PgError{
		Severity: "ERROR",
		Code:     "23503",
		Message:  "foreign_key_violation",
	}
	wrapped := fmt.Errorf("assign role: %w", pgErr)
	err := wrapInfraError(wrapped)
	assert.NotErrorIs(t, err, domain.ErrInfrastructure)
	assert.Equal(t, wrapped, err)
}
