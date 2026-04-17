//go:build system

package system

import (
	"context"
	"testing"

	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/bivas/agentkeeper/internal/testutil/pgcontainer"
)

// Phase 13i / T157 (R4-Late NEW-H1): the hardened container bring-up
// logic that used to live in this file has been extracted into
// internal/testutil/pgcontainer so _test.go files in any package
// (including non-system ones like internal/admin/postgres and
// internal/session/postgres) can share exactly the same wait-strategy
// + mapped-port retry behaviour instead of re-spelling it inline.
//
// This file now keeps only the thin package-local facade the
// 11 existing system-suite call-sites (broker_helpers_test.go,
// session_helpers_test.go, admin_helpers_test.go) expect, so no
// call-site churn is required to pick up the extraction.
//
// Historical context from the pre-extraction version is preserved in
// internal/testutil/pgcontainer/pgcontainer.go (combined log + port
// wait, 90 s startup budget, 250 ms single-retry on the narrow
// `port "5432/tcp" not found` substring). Earlier sync.Once / sync.Mutex
// "first startup" serialisation was already deleted as part of
// Phase 13d / T139 (R4-M2) and is gone for good.

// startPostgresContainer starts a postgres:16-alpine container via the
// extracted pgcontainer.Start helper and returns the container along
// with a pgx-driver connection string (sslmode=disable). Callers are
// responsible for applying `t.Cleanup(func() { _ = container.Terminate(ctx) })`.
//
// Retaining this wrapper (rather than rewriting every call-site to
// import pgcontainer directly) keeps Phase 13i focussed on the
// extraction itself — migrating the ~11 system-suite call-sites is a
// mechanical follow-up that can happen in a later polish pass without
// any behaviour change.
func startPostgresContainer(
	t *testing.T,
	ctx context.Context,
	dbName string,
) (*tcpostgres.PostgresContainer, string) {
	t.Helper()
	return pgcontainer.Start(ctx, t, dbName)
}
