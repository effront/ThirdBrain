// Package integration provides integration tests for Third Brain Sec M1 Secure Foundation.
// All database tests require THIRDBRAIN_TEST_DSN to be set and skip otherwise.
package integration

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/effront/ThirdBrain/internal/storage/postgres"
)

// testDSN returns the DSN from THIRDBRAIN_TEST_DSN or skips the test.
func testDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("THIRDBRAIN_TEST_DSN")
	if dsn == "" {
		t.Skip("THIRDBRAIN_TEST_DSN not set")
	}
	return dsn
}

// setupDB creates a pool, drops all tables for a clean slate, then runs
// migrations from the repo root migrations/ directory. Returns the pool
// and a cleanup function.
func setupDB(t *testing.T) (*pgxpool.Pool, func()) {
	t.Helper()
	ctx := context.Background()
	dsn := testDSN(t)

	pool, err := postgres.NewPool(ctx, dsn)
	if err != nil {
		t.Fatalf("setupDB: NewPool: %v", err)
	}

	// Clean slate: drop all tables in reverse dependency order.
	dropAllTables(t, ctx, pool)

	// Run production migrations from the repo root.
	migrationsFS := os.DirFS("../../migrations")
	if err := postgres.RunMigrations(ctx, pool, migrationsFS); err != nil {
		pool.Close()
		t.Fatalf("setupDB: RunMigrations: %v", err)
	}

	cleanup := func() {
		dropAllTables(t, ctx, pool)
		pool.Close()
	}

	return pool, cleanup
}

// dropAllTables drops all application tables to ensure a clean slate.
// Uses CASCADE to handle foreign key dependencies.
func dropAllTables(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	// Drop tables in an order that respects (or cascades) FK dependencies.
	tables := []string{
		"schema_migrations",
		"idempotency_keys",
		"corpus_releases",
		"audit_events",
		"deletion_ledger",
		"observation_revisions",
		"observations",
		"findings",
		"relationships",
		"notes",
		"evidence",
		"advisories",
		"private_embeddings",
		"private_chunks",
		"public_embeddings",
		"public_chunks",
		"document_revisions",
		"documents",
		"ingestion_jobs",
		"sources",
		"grants",
		"principals",
		"engagements",
		"assets",
		"workspaces",
	}
	for _, table := range tables {
		_, err := pool.Exec(ctx, "DROP TABLE IF EXISTS "+table+" CASCADE")
		if err != nil {
			// Not fatal - table may not exist on first run.
			t.Logf("dropAllTables: DROP %s: %v", table, err)
		}
	}
}

// createWorkspace inserts a workspace and returns its UUID as a string.
func createWorkspace(t *testing.T, ctx context.Context, pool *pgxpool.Pool, slug string) string {
	t.Helper()
	var id string
	err := pool.QueryRow(ctx,
		"INSERT INTO workspaces (slug, classification, state) VALUES ($1, 'internal', 'active') RETURNING id::text",
		slug,
	).Scan(&id)
	if err != nil {
		t.Fatalf("createWorkspace(%s): %v", slug, err)
	}
	return id
}

// insertNote inserts a note in the given workspace, bypassing RLS by using
// the superuser connection (not SET LOCAL ROLE thirdbrain_app).
func insertNote(t *testing.T, ctx context.Context, pool *pgxpool.Pool, workspaceID, author, body string) {
	t.Helper()
	_, err := pool.Exec(ctx,
		`INSERT INTO notes (workspace_id, author, author_kind, body)
		 VALUES ($1::uuid, $2, 'human', $3)`,
		workspaceID, author, body,
	)
	if err != nil {
		t.Fatalf("insertNote(ws=%s): %v", workspaceID, err)
	}
}

// insertObservation inserts an observation in the given workspace.
func insertObservation(t *testing.T, ctx context.Context, pool *pgxpool.Pool, workspaceID, producer, externalID string) {
	t.Helper()
	_, err := pool.Exec(ctx,
		`INSERT INTO observations (workspace_id, producer, external_id)
		 VALUES ($1::uuid, $2, $3)`,
		workspaceID, producer, externalID,
	)
	if err != nil {
		t.Fatalf("insertObservation(ws=%s): %v", workspaceID, err)
	}
}

// insertFinding inserts a finding in the given workspace.
func insertFinding(t *testing.T, ctx context.Context, pool *pgxpool.Pool, workspaceID, summary string) {
	t.Helper()
	_, err := pool.Exec(ctx,
		`INSERT INTO findings (workspace_id, summary)
		 VALUES ($1::uuid, $2)`,
		workspaceID, summary,
	)
	if err != nil {
		t.Fatalf("insertFinding(ws=%s): %v", workspaceID, err)
	}
}

// insertEvidence inserts an evidence record in the given workspace.
func insertEvidence(t *testing.T, ctx context.Context, pool *pgxpool.Pool, workspaceID, producer string) {
	t.Helper()
	_, err := pool.Exec(ctx,
		`INSERT INTO evidence (workspace_id, digest, media_type, size, producer)
		 VALUES ($1::uuid, 'sha256:deadbeef', 'application/octet-stream', 0, $2)`,
		workspaceID, producer,
	)
	if err != nil {
		t.Fatalf("insertEvidence(ws=%s): %v", workspaceID, err)
	}
}

// insertPrivateChunk inserts a private_chunk record. Requires a source,
// document, and document_revision to satisfy FK constraints.
func insertPrivateChunk(t *testing.T, ctx context.Context, pool *pgxpool.Pool, workspaceID string, ordinal int) {
	t.Helper()

	// Create the source, document, and revision chain needed for FK.
	var sourceID string
	err := pool.QueryRow(ctx,
		`INSERT INTO sources (source_type) VALUES ('test') RETURNING id::text`,
	).Scan(&sourceID)
	if err != nil {
		t.Fatalf("insertPrivateChunk: create source: %v", err)
	}

	var docID string
	err = pool.QueryRow(ctx,
		`INSERT INTO documents (source_id, canonical_key) VALUES ($1::uuid, $2)
		 RETURNING id::text`,
		sourceID, "test-doc-"+workspaceID+"-"+string(rune('0'+ordinal)),
	).Scan(&docID)
	if err != nil {
		t.Fatalf("insertPrivateChunk: create document: %v", err)
	}

	var revID string
	err = pool.QueryRow(ctx,
		`INSERT INTO document_revisions (document_id, sha256) VALUES ($1::uuid, 'sha256:test')
		 RETURNING id::text`,
		docID,
	).Scan(&revID)
	if err != nil {
		t.Fatalf("insertPrivateChunk: create revision: %v", err)
	}

	_, err = pool.Exec(ctx,
		`INSERT INTO private_chunks (workspace_id, revision_id, ordinal, body, token_count)
		 VALUES ($1::uuid, $2::uuid, $3, 'test chunk', 10)`,
		workspaceID, revID, ordinal,
	)
	if err != nil {
		t.Fatalf("insertPrivateChunk(ws=%s, ord=%d): %v", workspaceID, ordinal, err)
	}
}

// queryNotesAsWorkspace counts notes visible through RLS for the given workspace.
func queryNotesAsWorkspace(t *testing.T, ctx context.Context, pool *pgxpool.Pool, workspaceID string) int {
	t.Helper()
	tx, err := postgres.WithWorkspace(ctx, pool, workspaceID)
	if err != nil {
		t.Fatalf("queryNotesAsWorkspace: WithWorkspace: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var count int
	err = tx.QueryRow(ctx, "SELECT count(*) FROM notes").Scan(&count)
	if err != nil {
		t.Fatalf("queryNotesAsWorkspace: count: %v", err)
	}
	return count
}

// queryObservationsAsWorkspace counts observations visible through RLS.
func queryObservationsAsWorkspace(t *testing.T, ctx context.Context, pool *pgxpool.Pool, workspaceID string) int {
	t.Helper()
	tx, err := postgres.WithWorkspace(ctx, pool, workspaceID)
	if err != nil {
		t.Fatalf("queryObservationsAsWorkspace: WithWorkspace: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var count int
	err = tx.QueryRow(ctx, "SELECT count(*) FROM observations").Scan(&count)
	if err != nil {
		t.Fatalf("queryObservationsAsWorkspace: count: %v", err)
	}
	return count
}

// queryFindingsAsWorkspace counts findings visible through RLS.
func queryFindingsAsWorkspace(t *testing.T, ctx context.Context, pool *pgxpool.Pool, workspaceID string) int {
	t.Helper()
	tx, err := postgres.WithWorkspace(ctx, pool, workspaceID)
	if err != nil {
		t.Fatalf("queryFindingsAsWorkspace: WithWorkspace: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var count int
	err = tx.QueryRow(ctx, "SELECT count(*) FROM findings").Scan(&count)
	if err != nil {
		t.Fatalf("queryFindingsAsWorkspace: count: %v", err)
	}
	return count
}

// queryEvidenceAsWorkspace counts evidence visible through RLS.
func queryEvidenceAsWorkspace(t *testing.T, ctx context.Context, pool *pgxpool.Pool, workspaceID string) int {
	t.Helper()
	tx, err := postgres.WithWorkspace(ctx, pool, workspaceID)
	if err != nil {
		t.Fatalf("queryEvidenceAsWorkspace: WithWorkspace: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var count int
	err = tx.QueryRow(ctx, "SELECT count(*) FROM evidence").Scan(&count)
	if err != nil {
		t.Fatalf("queryEvidenceAsWorkspace: count: %v", err)
	}
	return count
}

// queryPrivateChunksAsWorkspace counts private_chunks visible through RLS.
func queryPrivateChunksAsWorkspace(t *testing.T, ctx context.Context, pool *pgxpool.Pool, workspaceID string) int {
	t.Helper()
	tx, err := postgres.WithWorkspace(ctx, pool, workspaceID)
	if err != nil {
		t.Fatalf("queryPrivateChunksAsWorkspace: WithWorkspace: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var count int
	err = tx.QueryRow(ctx, "SELECT count(*) FROM private_chunks").Scan(&count)
	if err != nil {
		t.Fatalf("queryPrivateChunksAsWorkspace: count: %v", err)
	}
	return count
}

// queryCountWithRole counts rows in a table using a specific role and
// workspace GUC setting.
func queryCountWithRole(t *testing.T, ctx context.Context, pool *pgxpool.Pool, table, role, workspaceID string) int {
	t.Helper()
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatalf("queryCountWithRole: Acquire: %v", err)
	}
	defer conn.Release()

	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatalf("queryCountWithRole: Begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, "SET LOCAL ROLE "+role); err != nil {
		t.Fatalf("queryCountWithRole: SET LOCAL ROLE %s: %v", role, err)
	}

	if workspaceID != "" {
		if _, err := tx.Exec(ctx, "SELECT set_config('thirdbrain.workspace_id', $1, true)", workspaceID); err != nil {
			t.Fatalf("queryCountWithRole: set workspace_id: %v", err)
		}
	}

	var count int
	err = tx.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&count)
	if err != nil {
		t.Fatalf("queryCountWithRole: count %s: %v", table, err)
	}
	return count
}
