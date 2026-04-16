//go:build system

package system

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

// Phase 12 / R2-H6b test-harness reproducibility (T113).
//
// Historically the five tcpostgres.Run call-sites across broker_helpers_test.go,
// session_helpers_test.go, and admin_helpers_test.go each spelled their own
// wait strategy and relied on log-only readiness. Two flake classes came from
// that:
//
//  1. On a cold Docker daemon the very first container's image pull races
//     port allocation with later packages' containers; the log-based wait
//     returned before the TCP listener was fully bound, and downstream
//     ConnectionString() calls surfaced `port "5432/tcp" not found`.
//  2. The startup budget (30s) was tight on machines under load, especially
//     immediately after a `docker pull postgres:16-alpine`.
//
// This helper centralises Postgres bring-up with:
//
//   - Combined log + port wait strategy.
//   - 90s startup timeout, matching Codex H6b guidance.
//   - A package-level mutex that serialises the FIRST bring-up of a test run
//     (to let Docker finish the image pull); subsequent bring-ups proceed
//     unsynchronised.
//   - A single 250ms retry on the `port "5432/tcp" not found` error surfaced
//     by ConnectionString() when the port mapping hasn't propagated yet.
//
// Existing helpers should be refactored to call this instead of spelling
// tcpostgres.Run inline.

var (
	postgresFirstStartupOnce sync.Once
	postgresFirstStartupMu   sync.Mutex
)

const (
	postgresMappedPortRetryHint = `port "5432/tcp" not found`
	postgresStartupTimeout      = 90 * time.Second
)

// startPostgresContainer starts a postgres:16-alpine container with the
// hardened wait strategy and returns the container along with a pgx-driver
// connection string (sslmode=disable). Callers are responsible for applying
// `t.Cleanup(func() { _ = container.Terminate(ctx) })` — returning the
// container directly keeps the existing call-site cleanup idiom intact.
func startPostgresContainer(
	t *testing.T,
	ctx context.Context,
	dbName string,
) (*tcpostgres.PostgresContainer, string) {
	t.Helper()

	// Only the first call in a test run takes the first-startup lock — this
	// lets Docker finish its image pull without parallel packages racing for
	// bind ports. Subsequent calls are fast-path and skip the lock.
	var releaseFirstStartup func()
	postgresFirstStartupOnce.Do(func() {
		postgresFirstStartupMu.Lock()
		releaseFirstStartup = postgresFirstStartupMu.Unlock
	})
	defer func() {
		if releaseFirstStartup != nil {
			releaseFirstStartup()
		}
	}()

	container, err := tcpostgres.Run(ctx,
		"postgres:16-alpine",
		tcpostgres.WithDatabase(dbName),
		tcpostgres.WithUsername("testuser"),
		tcpostgres.WithPassword("testpass"),
		testcontainers.WithWaitStrategy(
			wait.ForAll(
				wait.ForLog("database system is ready to accept connections").
					WithOccurrence(2),
				wait.ForListeningPort("5432/tcp"),
			).WithStartupTimeout(postgresStartupTimeout),
		),
	)
	require.NoError(t, err, "start postgres container (db=%s)", dbName)

	connStr, err := postgresConnectionStringWithRetry(ctx, container)
	require.NoError(t, err, "resolve postgres connection string (db=%s)", dbName)
	return container, connStr
}

// postgresConnectionStringWithRetry calls container.ConnectionString once,
// and on the narrow `port "5432/tcp" not found` substring match retries
// exactly once after a 250ms back-off. Any other error is returned as-is so
// real failures aren't masked.
func postgresConnectionStringWithRetry(
	ctx context.Context,
	container *tcpostgres.PostgresContainer,
) (string, error) {
	connStr, err := container.ConnectionString(ctx, "sslmode=disable")
	if err == nil {
		return connStr, nil
	}
	if !isMappedPortMissingErr(err) {
		return "", err
	}
	select {
	case <-ctx.Done():
		return "", errors.Join(err, ctx.Err())
	case <-time.After(250 * time.Millisecond):
	}
	return container.ConnectionString(ctx, "sslmode=disable")
}

func isMappedPortMissingErr(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), postgresMappedPortRetryHint)
}
