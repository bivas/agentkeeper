//go:build system

package postgres_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/metric"
	metricNoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/trace"
	traceNoop "go.opentelemetry.io/otel/trace/noop"

	adminpg "github.com/bivas/agentkeeper/internal/admin/postgres"
	"github.com/bivas/agentkeeper/internal/testutil/pgcontainer"
)

func noopMeter() metric.Meter  { return metricNoop.Meter{} }
func noopTracer() trace.Tracer { return traceNoop.Tracer{} }

const (
	testDBName = "agentkeeper_test"
)

// setupTestDB starts a PostgreSQL container, runs migrations, and returns a
// connected pgxpool.Pool. The container is terminated when the test finishes.
//
// Phase 13i / T158 (R4-Late NEW-H1): container bring-up is delegated to
// internal/testutil/pgcontainer.Start so this package inherits the
// hardened combined log+port wait strategy, 90 s startup budget, and
// the single-retry papering over the mapped-port-not-yet-registered
// window. The prior inline tcpostgres.Run spelling used a 30 s log-only
// wait, which is the exact shape that surfaced the
// `port "5432/tcp" not found` flake on cold Docker daemons.
func setupTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()

	pgContainer, connStr := pgcontainer.Start(t, ctx, testDBName)
	t.Cleanup(func() {
		if err := pgContainer.Terminate(ctx); err != nil {
			t.Logf("terminate postgres container: %v", err)
		}
	})

	// Build migration URL by replacing the postgres:// scheme with pgx5://
	migrateURL := "pgx5" + connStr[len("postgres"):]
	if err := adminpg.RunMigrations(migrateURL); err != nil {
		t.Fatalf("run migrations: %v", err)
	}

	pool, err := pgxpool.New(ctx, connStr)
	if err != nil {
		t.Fatalf("create pgxpool: %v", err)
	}
	t.Cleanup(func() { pool.Close() })

	return pool
}
