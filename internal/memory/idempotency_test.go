package memory

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	dsn := "postgres://localhost:5432/thirdbrain_test?sslmode=disable"

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skipf("skipping: cannot connect to postgres: %v", err)
	}
	t.Cleanup(func() { pool.Close() })

	if err := pool.Ping(ctx); err != nil {
		t.Skipf("skipping: cannot ping postgres: %v", err)
	}
	return pool
}

func cleanupIdempotencyKeys(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `DELETE FROM idempotency_keys WHERE operation = 'test'`)
	if err != nil {
		t.Fatalf("cleanup idempotency_keys: %v", err)
	}
}

func testPrincipalAndWorkspace(t *testing.T, pool *pgxpool.Pool) (string, string) {
	t.Helper()
	ctx := context.Background()

	var workspaceID string
	err := pool.QueryRow(ctx,
		`INSERT INTO workspaces (slug, classification) VALUES ('idem-test-ws', 'internal')
		 ON CONFLICT (slug) DO UPDATE SET slug = EXCLUDED.slug
		 RETURNING id`,
	).Scan(&workspaceID)
	if err != nil {
		t.Fatalf("create test workspace: %v", err)
	}

	var principalID string
	err = pool.QueryRow(ctx,
		`INSERT INTO principals (subject, issuer, display_name) VALUES ('idem-test', 'test', 'Test')
		 ON CONFLICT (subject, issuer) DO UPDATE SET subject = EXCLUDED.subject
		 RETURNING id`,
	).Scan(&principalID)
	if err != nil {
		t.Fatalf("create test principal: %v", err)
	}

	return principalID, workspaceID
}

func TestCheckOrCreate_NewKey(t *testing.T) {
	pool := testPool(t)
	cleanupIdempotencyKeys(t, pool)
	principalID, workspaceID := testPrincipalAndWorkspace(t, pool)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer tx.Rollback(ctx)

	result, err := CheckOrCreate(ctx, tx, principalID, workspaceID, "test", "key-1", "digest-aaa", "ref-001", 1*time.Hour)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != nil {
		t.Fatalf("expected nil result for new key, got %+v", result)
	}

	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit: %v", err)
	}
}

func TestCheckOrCreate_SameKeyDigest(t *testing.T) {
	pool := testPool(t)
	cleanupIdempotencyKeys(t, pool)
	principalID, workspaceID := testPrincipalAndWorkspace(t, pool)
	ctx := context.Background()

	// First call: insert
	tx1, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	_, err = CheckOrCreate(ctx, tx1, principalID, workspaceID, "test", "key-dup", "digest-bbb", "ref-002", 1*time.Hour)
	if err != nil {
		t.Fatalf("first insert: %v", err)
	}
	if err := tx1.Commit(ctx); err != nil {
		t.Fatalf("commit: %v", err)
	}

	// Second call: same key + same digest -> return previous
	tx2, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer tx2.Rollback(ctx)

	result, err := CheckOrCreate(ctx, tx2, principalID, workspaceID, "test", "key-dup", "digest-bbb", "ref-002", 1*time.Hour)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected existing result, got nil")
	}
	if result.ResultRef != "ref-002" {
		t.Fatalf("expected result_ref=ref-002, got %s", result.ResultRef)
	}
	if result.RequestDigest != "digest-bbb" {
		t.Fatalf("expected digest=digest-bbb, got %s", result.RequestDigest)
	}
}

func TestCheckOrCreate_SameKeyDifferentDigest(t *testing.T) {
	pool := testPool(t)
	cleanupIdempotencyKeys(t, pool)
	principalID, workspaceID := testPrincipalAndWorkspace(t, pool)
	ctx := context.Background()

	// First call: insert
	tx1, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	_, err = CheckOrCreate(ctx, tx1, principalID, workspaceID, "test", "key-conflict", "digest-ccc", "ref-003", 1*time.Hour)
	if err != nil {
		t.Fatalf("first insert: %v", err)
	}
	if err := tx1.Commit(ctx); err != nil {
		t.Fatalf("commit: %v", err)
	}

	// Second call: same key + DIFFERENT digest -> CONFLICT
	tx2, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer tx2.Rollback(ctx)

	result, err := CheckOrCreate(ctx, tx2, principalID, workspaceID, "test", "key-conflict", "digest-ddd", "ref-004", 1*time.Hour)
	if !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected ErrIdempotencyConflict, got err=%v result=%+v", err, result)
	}
	if result != nil {
		t.Fatalf("expected nil result on conflict, got %+v", result)
	}
}

func TestCleanupExpired(t *testing.T) {
	pool := testPool(t)
	cleanupIdempotencyKeys(t, pool)
	principalID, workspaceID := testPrincipalAndWorkspace(t, pool)
	ctx := context.Background()

	// Insert a key with very short TTL (already expired)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	_, err = CheckOrCreate(ctx, tx, principalID, workspaceID, "test", "key-expire", "digest-eee", "ref-005", 1*time.Millisecond)
	if err != nil {
		t.Fatalf("insert: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit: %v", err)
	}

	// Wait for expiry
	time.Sleep(10 * time.Millisecond)

	// Cleanup with zero olderThan (removes anything expired)
	deleted, err := CleanupExpired(ctx, pool, 0)
	if err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	if deleted < 1 {
		t.Fatalf("expected at least 1 deleted row, got %d", deleted)
	}

	// Verify it's gone: a new insert with same key should succeed
	tx2, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer tx2.Rollback(ctx)

	result, err := CheckOrCreate(ctx, tx2, principalID, workspaceID, "test", "key-expire", "digest-fff", "ref-006", 1*time.Hour)
	if err != nil {
		t.Fatalf("unexpected error after cleanup: %v", err)
	}
	if result != nil {
		t.Fatalf("expected nil (new key) after cleanup, got %+v", result)
	}
}
