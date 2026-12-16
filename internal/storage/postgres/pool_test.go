package postgres_test

import (
	"context"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/effront/ThirdBrain/internal/storage/postgres"
)

// testDSN returns the PostgreSQL DSN for integration tests.
// Tests are skipped when TBS_TEST_DSN is not set.
func testDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("TBS_TEST_DSN")
	if dsn == "" {
		t.Skip("TBS_TEST_DSN not set, skipping database test")
	}
	return dsn
}

// migrationsFS returns an os.DirFS rooted at the repository's migrations/
// directory. It tries both the path relative to the package directory and
// the repository root.
func migrationsFS(t *testing.T) fs.FS {
	t.Helper()
	candidates := []string{
		"../../../migrations",
		"migrations",
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && info.IsDir() {
			return os.DirFS(c)
		}
	}
	t.Fatal("could not locate migrations/ directory")
	return nil // unreachable
}

func TestNewPool(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()

	pool, err := postgres.NewPool(ctx, dsn)
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}
	defer pool.Close()

	// Verify the pool is functional.
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("pool.Ping: %v", err)
	}
}

func TestWithWorkspace(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()

	pool, err := postgres.NewPool(ctx, dsn)
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}
	defer pool.Close()

	// Run migrations first so roles and tables exist.
	if err := postgres.RunMigrations(ctx, pool, migrationsFS(t)); err != nil {
		t.Fatalf("RunMigrations: %v", err)
	}

	workspaceID := "00000000-0000-0000-0000-000000000099"

	tx, err := postgres.WithWorkspace(ctx, pool, workspaceID)
	if err != nil {
		t.Fatalf("WithWorkspace: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Verify the role was set.
	var role string
	if err := tx.QueryRow(ctx, "SELECT current_user").Scan(&role); err != nil {
		t.Fatalf("query current_user: %v", err)
	}
	if role != "thirdbrain_app" {
		t.Errorf("expected role thirdbrain_app, got %s", role)
	}

	// Verify the workspace_id GUC was set.
	var wsID string
	if err := tx.QueryRow(ctx, "SELECT current_setting('thirdbrain.workspace_id', true)").Scan(&wsID); err != nil {
		t.Fatalf("query workspace_id setting: %v", err)
	}
	if wsID != workspaceID {
		t.Errorf("expected workspace_id %s, got %s", workspaceID, wsID)
	}
}

func TestMigrationRunner(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()

	pool, err := postgres.NewPool(ctx, dsn)
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}
	defer pool.Close()

	if err := postgres.RunMigrations(ctx, pool, migrationsFS(t)); err != nil {
		t.Fatalf("RunMigrations: %v", err)
	}

	// Verify schema_migrations is populated.
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM schema_migrations").Scan(&count); err != nil {
		t.Fatalf("query schema_migrations: %v", err)
	}
	if count < 4 {
		t.Errorf("expected at least 4 migrations recorded, got %d", count)
	}
}

func TestMigrationIdempotent(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()

	pool, err := postgres.NewPool(ctx, dsn)
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}
	defer pool.Close()

	// First run.
	if err := postgres.RunMigrations(ctx, pool, migrationsFS(t)); err != nil {
		t.Fatalf("RunMigrations (first): %v", err)
	}

	// Second run - should succeed without error.
	if err := postgres.RunMigrations(ctx, pool, migrationsFS(t)); err != nil {
		t.Fatalf("RunMigrations (second): %v", err)
	}
}

func TestMigrationChecksumMismatch(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()

	pool, err := postgres.NewPool(ctx, dsn)
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}
	defer pool.Close()

	// Apply real migrations first.
	if err := postgres.RunMigrations(ctx, pool, migrationsFS(t)); err != nil {
		t.Fatalf("RunMigrations: %v", err)
	}

	// Tamper with a checksum in schema_migrations.
	if _, err := pool.Exec(ctx,
		"UPDATE schema_migrations SET checksum = 'tampered' WHERE version = 0",
	); err != nil {
		t.Fatalf("tamper checksum: %v", err)
	}

	// Re-running should detect the mismatch.
	err = postgres.RunMigrations(ctx, pool, migrationsFS(t))
	if err == nil {
		t.Fatal("expected checksum mismatch error, got nil")
	}
	if !strings.Contains(err.Error(), "checksum mismatch") {
		t.Errorf("expected 'checksum mismatch' in error, got: %v", err)
	}

	// Restore the checksum so other tests can run.
	if _, err := pool.Exec(ctx,
		"DELETE FROM schema_migrations WHERE version = 0",
	); err != nil {
		t.Fatalf("cleanup tampered checksum: %v", err)
	}
}

func TestHealthCheck(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()

	pool, err := postgres.NewPool(ctx, dsn)
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}
	defer pool.Close()

	// Apply migrations so schema_migrations exists.
	if err := postgres.RunMigrations(ctx, pool, migrationsFS(t)); err != nil {
		t.Fatalf("RunMigrations: %v", err)
	}

	if err := postgres.CheckHealth(ctx, pool); err != nil {
		t.Errorf("CheckHealth: %v", err)
	}

	// CheckReady with -1 (at least one migration applied).
	if err := postgres.CheckReady(ctx, pool, -1); err != nil {
		t.Errorf("CheckReady(-1): %v", err)
	}

	// CheckReady with version 3 (the latest migration).
	if err := postgres.CheckReady(ctx, pool, 3); err != nil {
		t.Errorf("CheckReady(3): %v", err)
	}

	// CheckReady with a future version should fail.
	if err := postgres.CheckReady(ctx, pool, 999); err == nil {
		t.Error("CheckReady(999): expected error for future version, got nil")
	}
}
