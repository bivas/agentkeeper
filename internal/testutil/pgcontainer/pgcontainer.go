// Package pgcontainer provides a hardened Testcontainers helper for
// bringing up postgres:16-alpine instances from Go tests.
//
// The helper was lifted out of tests/system/postgres_helpers_test.go as
// part of Phase 13i / T157 (R4-Late NEW-H1). That file is constrained
// to `//go:build system` and lives in `package system`, which means the
// hardened wait-strategy + mapped-port retry logic could only be reused
// by tests that ran under the `system` tag. Package-local _test.go
// helpers under `internal/admin/postgres` and `internal/session/postgres`
// used to spell their own `tcpostgres.Run(...)` call-sites with a
// 30 s log-only wait strategy, which is the exact shape that surfaces
// the `port "5432/tcp" not found` flake on cold Docker daemons.
//
// This package has NO build tag so _test.go files in any package can
// import it. It preserves the hardened behaviour verbatim and adds
// outer-retry hardening for Docker-daemon stalls:
//
//   - Combined log + port wait strategy (wait.ForAll of ForLog +
//     ForListeningPort) so the container only reports ready once the
//     TCP listener is bound, not just the startup log line.
//   - 90 s startup timeout (postgresStartupTimeout) to tolerate cold
//     `docker pull postgres:16-alpine` on loaded machines.
//   - Outer retry loop around tcpostgres.Run (Phase 13i / T160) that
//     re-attempts container creation when testcontainers-go's internal
//     wait strategy bails with `mapped port: check target ... context
//     deadline exceeded` on `docker.sock`. This surface appears when
//     Postgres itself comes up fine (the "database system is ready"
//     line is emitted inside the container) but the Docker daemon's
//     `/containers/{id}/json` endpoint stalls long enough for the
//     wait strategy's 90 s budget to expire. The outer retry is
//     narrow by design: only the two substrings in isRetryableStartErr
//     trigger it, so real Postgres startup failures still surface
//     immediately.
//   - Single 250 ms retry on the narrow
//     `port "5432/tcp" not found` substring match surfaced by
//     container.ConnectionString when the mapped port hasn't
//     propagated yet. Any other error is returned as-is so real
//     failures aren't masked.
//
// The earlier sync.Once / sync.Mutex "first startup" serialisation has
// already been deleted as part of Phase 13d / T139 (R4-M2) — the
// combined wait strategy gates on the TCP listener being bound, which
// subsumes what the sync primitives tried to enforce.
package pgcontainer

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

const (
	// postgresMappedPortRetryHint is the exact substring surfaced by
	// testcontainers-go when ConnectionString is called before the
	// mapped port has been reported by the Docker daemon. Matching on
	// this substring (rather than a typed error) is deliberate: the
	// testcontainers API returns a plain string-formatted error for
	// this case.
	postgresMappedPortRetryHint = `port "5432/tcp" not found`

	// postgresStartupTimeout bounds the combined log+port wait. 90 s
	// accommodates a cold image pull plus a loaded Docker daemon; it
	// matches the Codex H6b guidance and the value used in the
	// pre-extraction helper at tests/system/postgres_helpers_test.go.
	postgresStartupTimeout = 90 * time.Second

	// mappedPortRetryBackoff is the single-retry back-off window after
	// the mapped-port error. Kept intentionally short (250 ms): the
	// retry is only meant to paper over the narrow window between
	// "wait strategy satisfied" and "Docker daemon surfaces the mapped
	// port" — anything longer would mask real failures.
	mappedPortRetryBackoff = 250 * time.Millisecond

	// postgresStartAttempts caps the outer tcpostgres.Run retry loop.
	// 3 attempts handles the observed Docker-daemon stall pattern
	// (Phase 13i / T160: one stalled attempt, one clean retry) with
	// one extra attempt as insurance. Total worst-case elapsed is
	// 3 × 90 s startupTimeout + 2 backoffs — which a 120 s stalled
	// first attempt far exceeds, so in practice callers never wait
	// for all three to burn through.
	postgresStartAttempts = 3

	// postgresStartRetryBackoff pauses between outer Run retries so
	// the Docker daemon has a chance to drain its in-flight queue
	// before we ask it to allocate another container. Multiplied by
	// the attempt index to provide light exponential back-off.
	postgresStartRetryBackoff = 2 * time.Second

	// dockerSockSubstring is matched alongside "context deadline
	// exceeded" to confirm the deadline came from a Docker daemon
	// call (rather than from the caller's own context). This avoids
	// retrying when the test itself has cancelled the context.
	dockerSockSubstring = "docker.sock"

	// mappedPortCheckTargetSubstring is testcontainers-go's phrase
	// when its internal wait strategy loop gives up checking the
	// mapped port. Matching on this anchors the retry decision to
	// the specific daemon-stall surface rather than any stray
	// "port 5432" mention.
	mappedPortCheckTargetSubstring = "mapped port: check target"
)

// Start brings up a postgres:16-alpine container with the hardened
// wait strategy and returns the container along with a pgx-driver
// connection string (`sslmode=disable`). The caller is responsible for
// registering cleanup via t.Cleanup(func() { _ = container.Terminate(ctx) });
// returning the container lets callers preserve their existing cleanup
// idiom without this helper having to own the cleanup lifecycle.
//
// dbName is passed to tcpostgres.WithDatabase and is the only parameter
// that varies across call-sites today (admin_test, session_test,
// us1_identity_mcp, etc.). Username/password are fixed at
// testuser/testpass; if a future call-site needs to override them we
// can add functional options without breaking current callers.
func Start(
	t *testing.T,
	ctx context.Context,
	dbName string,
) (*tcpostgres.PostgresContainer, string) {
	t.Helper()

	var (
		container *tcpostgres.PostgresContainer
		lastErr   error
	)
	for attempt := 1; attempt <= postgresStartAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			require.NoError(t, err,
				"start postgres container (db=%s): caller context cancelled before attempt %d",
				dbName, attempt)
		}

		c, err := tcpostgres.Run(ctx,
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
		if err == nil {
			container = c
			lastErr = nil
			break
		}
		lastErr = err

		if c != nil {
			termCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			_ = c.Terminate(termCtx)
			cancel()
		}

		if attempt == postgresStartAttempts || !isRetryableStartErr(err) {
			break
		}

		backoff := time.Duration(attempt) * postgresStartRetryBackoff
		t.Logf("pgcontainer.Start: retrying postgres container startup (db=%s, attempt %d/%d, backoff=%s) after transient Docker-daemon stall: %v",
			dbName, attempt, postgresStartAttempts, backoff, err)
		select {
		case <-ctx.Done():
			require.NoError(t, errors.Join(err, ctx.Err()),
				"start postgres container (db=%s): context cancelled while backing off between attempts",
				dbName)
		case <-time.After(backoff):
		}
	}
	require.NoError(t, lastErr, "start postgres container (db=%s) after %d attempts", dbName, postgresStartAttempts)

	connStr, err := connectionStringWithRetry(ctx, container)
	require.NoError(t, err, "resolve postgres connection string (db=%s)", dbName)
	return container, connStr
}

// isRetryableStartErr reports whether a tcpostgres.Run failure matches
// the Docker-daemon stall surface we want to paper over. It matches on:
//
//   - the `port "5432/tcp" not found` substring (the existing
//     mapped-port-missing hint; can appear both in the final run
//     error chain and mid-wait-strategy logs),
//   - testcontainers-go's `mapped port: check target` wait-loop
//     phrase combined with `context deadline exceeded` on a
//     `docker.sock` URL, which is the confirmed signature of a
//     Docker daemon that's become unresponsive under load while
//     the Postgres container itself is healthy.
//
// Anything outside these narrow surfaces is not retried so real
// Postgres startup regressions still fail fast.
func isRetryableStartErr(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	if strings.Contains(msg, postgresMappedPortRetryHint) {
		return true
	}
	if strings.Contains(msg, mappedPortCheckTargetSubstring) &&
		strings.Contains(msg, "context deadline exceeded") &&
		strings.Contains(msg, dockerSockSubstring) {
		return true
	}
	return false
}

// connectionStringWithRetry calls container.ConnectionString once and
// retries exactly once after a 250 ms back-off on the narrow
// `port "5432/tcp" not found` substring match. Any other error is
// returned as-is so real failures aren't masked.
func connectionStringWithRetry(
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
	case <-time.After(mappedPortRetryBackoff):
	}
	return container.ConnectionString(ctx, "sslmode=disable")
}

// isMappedPortMissingErr reports whether the testcontainers-go error
// corresponds to the mapped-port-not-yet-registered window described in
// postgresMappedPortRetryHint.
func isMappedPortMissingErr(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), postgresMappedPortRetryHint)
}
