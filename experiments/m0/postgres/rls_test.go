package postgres_test

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

const defaultDSN = "postgres://postgres:thirdbrain@localhost:5432/thirdbrain?sslmode=disable"

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("THIRDBRAIN_TEST_DSN")
	if dsn == "" {
		dsn = os.Getenv("THIRDBRAIN_DSN")
	}
	if dsn == "" {
		dsn = defaultDSN
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Skipf("skip: cannot open db: %v", err)
	}
	if err := db.Ping(); err != nil {
		t.Skipf("skip: cannot ping db: %v", err)
	}
	return db
}

func loadSchema(t *testing.T, db *sql.DB) {
	t.Helper()
	schema, err := os.ReadFile("001_baseline.sql")
	if err != nil {
		t.Fatalf("read schema: %v", err)
	}
	if _, err := db.Exec(string(schema)); err != nil {
		if !strings.Contains(err.Error(), "already exists") {
			t.Fatalf("load schema: %v", err)
		}
	}
}

func setWorkspace(t *testing.T, _ *sql.DB, tx *sql.Tx, wsID string) {
	t.Helper()
	_, err := tx.Exec("SELECT set_config('thirdbrain.workspace_id', $1, true)", wsID)
	if err != nil {
		t.Fatalf("set workspace: %v", err)
	}
}

func seedTestData(t *testing.T, db *sql.DB) (alphaID, betaID string) {
	t.Helper()
	alphaID = "00000000-0000-0000-0000-000000000001"
	betaID = "00000000-0000-0000-0000-000000000002"

	ctx := context.Background()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer tx.Rollback()

	setWorkspace(t, db, tx, alphaID)

	tx.Exec(`DELETE FROM notes WHERE workspace_id IN ($1, $2)`, alphaID, betaID)

	tx.Exec(`INSERT INTO notes (workspace_id, author, author_kind, body)
		VALUES ($1, 'analyst-a', 'human', 'Alpha workspace note about SQL injection')
		ON CONFLICT DO NOTHING`, alphaID)

	if err := tx.Commit(); err != nil {
		t.Fatalf("commit seed alpha: %v", err)
	}

	tx2, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin tx2: %v", err)
	}
	defer tx2.Rollback()

	setWorkspace(t, db, tx2, betaID)

	tx2.Exec(`INSERT INTO notes (workspace_id, author, author_kind, body)
		VALUES ($1, 'analyst-b', 'human', 'Beta workspace note about XSS')
		ON CONFLICT DO NOTHING`, betaID)

	if err := tx2.Commit(); err != nil {
		t.Fatalf("commit seed beta: %v", err)
	}

	return alphaID, betaID
}

func TestRLSNotesIsolation(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	loadSchema(t, db)

	alphaID, betaID := seedTestData(t, db)

	ctx := context.Background()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer tx.Rollback()

	tx.Exec("SET LOCAL ROLE thirdbrain_app")
	setWorkspace(t, db, tx, alphaID)

	var count int
	err = tx.QueryRow("SELECT count(*) FROM notes").Scan(&count)
	if err != nil {
		t.Fatalf("count notes as alpha: %v", err)
	}
	if count == 0 {
		t.Fatal("expected at least 1 note in alpha workspace")
	}

	var body string
	rows, err := tx.Query("SELECT body FROM notes")
	if err != nil {
		t.Fatalf("query notes: %v", err)
	}
	defer rows.Close()

	for rows.Next() {
		if err := rows.Scan(&body); err != nil {
			t.Fatalf("scan: %v", err)
		}
		if strings.Contains(body, "Beta") {
			t.Error("LEAK: alpha workspace can see beta's notes")
		}
	}

	t.Logf("alpha workspace sees %d notes, no beta data leaked", count)
	tx.Rollback()

	tx2, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin tx2: %v", err)
	}
	defer tx2.Rollback()

	tx2.Exec("SET LOCAL ROLE thirdbrain_app")
	setWorkspace(t, db, tx2, betaID)

	err = tx2.QueryRow("SELECT count(*) FROM notes").Scan(&count)
	if err != nil {
		t.Fatalf("count notes as beta: %v", err)
	}

	rows2, err := tx2.Query("SELECT body FROM notes")
	if err != nil {
		t.Fatalf("query notes beta: %v", err)
	}
	defer rows2.Close()

	for rows2.Next() {
		if err := rows2.Scan(&body); err != nil {
			t.Fatalf("scan: %v", err)
		}
		if strings.Contains(body, "Alpha") {
			t.Error("LEAK: beta workspace can see alpha's notes")
		}
	}

	t.Logf("beta workspace sees %d notes, no alpha data leaked", count)
}

func TestRLSNoWorkspaceSetReturnsEmpty(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	loadSchema(t, db)
	seedTestData(t, db)

	ctx := context.Background()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer tx.Rollback()

	tx.Exec("SET LOCAL ROLE thirdbrain_app")

	var count int
	err = tx.QueryRow("SELECT count(*) FROM notes").Scan(&count)
	if err != nil {
		t.Fatalf("count: %v", err)
	}

	if count != 0 {
		t.Errorf("expected 0 notes without workspace set, got %d", count)
	}

	t.Logf("no workspace set: %d notes visible (expected 0)", count)
}

func TestRLSPrivateChunksIsolation(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	loadSchema(t, db)

	alphaID := "00000000-0000-0000-0000-000000000001"
	betaID := "00000000-0000-0000-0000-000000000002"

	ctx := context.Background()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer tx.Rollback()

	var sourceID, docID, revID string
	err = tx.QueryRow(`INSERT INTO sources (visibility, source_type, trust_tier)
		VALUES ('private', 'manual', 'human_reviewed') RETURNING id`).Scan(&sourceID)
	if err != nil {
		t.Fatalf("insert source: %v", err)
	}

	err = tx.QueryRow(`INSERT INTO documents (source_id, canonical_key)
		VALUES ($1, 'test-doc-rls') RETURNING id`, sourceID).Scan(&docID)
	if err != nil {
		t.Fatalf("insert doc: %v", err)
	}

	err = tx.QueryRow(`INSERT INTO document_revisions (document_id, sha256)
		VALUES ($1, 'abc123') RETURNING id`, docID).Scan(&revID)
	if err != nil {
		t.Fatalf("insert rev: %v", err)
	}

	tx.Exec(`INSERT INTO private_chunks (workspace_id, revision_id, ordinal, body, token_count)
		VALUES ($1, $2, 1, 'Secret alpha data about vuln CVE-2025-9999', 10)`, alphaID, revID)

	tx.Exec(`INSERT INTO private_chunks (workspace_id, revision_id, ordinal, body, token_count)
		VALUES ($1, $2, 2, 'Secret beta data about ransomware', 8)`, betaID, revID)

	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	tx2, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin tx2: %v", err)
	}
	defer tx2.Rollback()

	tx2.Exec("SET LOCAL ROLE thirdbrain_app")
	setWorkspace(t, db, tx2, alphaID)

	var chunkCount int
	err = tx2.QueryRow("SELECT count(*) FROM private_chunks").Scan(&chunkCount)
	if err != nil {
		t.Fatalf("count private chunks: %v", err)
	}

	rows, err := tx2.Query("SELECT body FROM private_chunks")
	if err != nil {
		t.Fatalf("query private chunks: %v", err)
	}
	defer rows.Close()

	for rows.Next() {
		var body string
		rows.Scan(&body)
		if strings.Contains(body, "beta") || strings.Contains(body, "ransomware") {
			t.Error("LEAK: alpha can read beta's private chunks")
		}
	}

	t.Logf("alpha sees %d private chunks, beta data isolated", chunkCount)
}

func TestRLSExplainAnalyze(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	loadSchema(t, db)
	seedTestData(t, db)

	alphaID := "00000000-0000-0000-0000-000000000001"
	ctx := context.Background()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer tx.Rollback()

	tx.Exec("SET LOCAL ROLE thirdbrain_app")
	setWorkspace(t, db, tx, alphaID)

	queries := []struct {
		name  string
		query string
	}{
		{"notes_select", "SELECT * FROM notes"},
		{"notes_count", "SELECT count(*) FROM notes"},
		{"observations_select", "SELECT * FROM observations"},
		{"private_chunks_select", "SELECT * FROM private_chunks"},
		{"evidence_select", "SELECT * FROM evidence"},
	}

	for _, q := range queries {
		t.Run(q.name, func(t *testing.T) {
			rows, err := tx.Query("EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) " + q.query) // nosemgrep: go.lang.security.audit.sqli.tainted-sql-string
			if err != nil {
				t.Fatalf("explain %s: %v", q.name, err)
			}
			defer rows.Close()

			var plan string
			if rows.Next() {
				rows.Scan(&plan)
			}

			// Verify ANALYZE actually ran (plan must include execution timing).
			if !strings.Contains(plan, "Execution Time") && !strings.Contains(plan, "actual") {
				t.Errorf("plan for %s missing execution timing - ANALYZE may not have run", q.name)
			}

			hasRLSFilter := strings.Contains(plan, "thirdbrain.workspace_id") ||
				strings.Contains(plan, "workspace_isolation") ||
				strings.Contains(plan, "SubPlan") ||
				strings.Contains(plan, "Security Barrier")
			if !hasRLSFilter {
				t.Errorf("plan for %s missing RLS filter: private query must show workspace isolation in plan", q.name)
			}

			// Assert private queries never reference public corpus indexes.
			planLower := strings.ToLower(plan)
			for _, forbidden := range []string{"public_chunks", "public_embeddings", "idx_public"} {
				if strings.Contains(planLower, forbidden) {
					t.Errorf("plan for %s references %q - private queries must not use public corpus indexes", q.name, forbidden)
				}
			}

			t.Logf("%s plan: %s", q.name, plan[:min(len(plan), 200)])
		})
	}
}

// TestPrivateQueryNeverUsesPublicIndex directly validates the PRD criterion
// "consultas privadas nunca usam indice do corpus publico" by running
// EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) on private table queries under the
// application role and asserting that no public corpus table or index appears
// in the query plan.
func TestPrivateQueryNeverUsesPublicIndex(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	loadSchema(t, db)
	seedTestData(t, db)

	ctx := context.Background()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer tx.Rollback()

	tx.Exec("SET LOCAL ROLE thirdbrain_app")
	setWorkspace(t, db, tx, "00000000-0000-0000-0000-000000000001")

	privateTables := []struct {
		name  string
		query string
	}{
		{
			"private_chunks_by_workspace",
			"SELECT * FROM private_chunks WHERE workspace_id::text = current_setting('thirdbrain.workspace_id', true)",
		},
		{
			"private_embeddings_by_workspace",
			"SELECT * FROM private_embeddings WHERE workspace_id::text = current_setting('thirdbrain.workspace_id', true)",
		},
	}

	forbidden := []string{"public_chunks", "public_embeddings", "idx_public"}

	for _, pt := range privateTables {
		t.Run(pt.name, func(t *testing.T) {
			rows, err := tx.Query("EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) " + pt.query) // nosemgrep: go.lang.security.audit.sqli.tainted-sql-string
			if err != nil {
				t.Fatalf("EXPLAIN for %s failed: %v", pt.name, err)
			}
			defer rows.Close()

			var plan string
			if rows.Next() {
				rows.Scan(&plan)
			}

			if len(plan) == 0 {
				t.Fatal("EXPLAIN plan is empty")
			}

			planLower := strings.ToLower(plan)
			for _, needle := range forbidden {
				if strings.Contains(planLower, needle) {
					t.Errorf("private query %s references %q in plan - violates PRD criterion: "+
						"consultas privadas nunca usam indice do corpus publico.\nPlan: %s",
						pt.name, needle, plan[:min(len(plan), 500)])
				}
			}

			t.Logf("%s plan validated - no public index references found", pt.name)
		})
	}
}

func TestPublicChunksNoRLS(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	loadSchema(t, db)

	ctx := context.Background()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer tx.Rollback()

	tx.Exec("SET LOCAL ROLE thirdbrain_app")

	var count int
	err = tx.QueryRow("SELECT count(*) FROM public_chunks").Scan(&count)
	if err != nil {
		t.Fatalf("count public chunks: %v", err)
	}

	t.Logf("public_chunks accessible without workspace_id: %d rows (no RLS on public corpus)", count)
}

func TestDeletionLedgerAppendOnly(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	loadSchema(t, db)

	ctx := context.Background()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer tx.Rollback()

	var seq int64
	err = tx.QueryRow(`INSERT INTO deletion_ledger (object_kind, object_id, action)
		VALUES ('note', uuid_generate_v4(), 'tombstone') RETURNING sequence`).Scan(&seq)
	if err != nil {
		t.Fatalf("insert ledger: %v", err)
	}

	if seq <= 0 {
		t.Errorf("expected positive sequence, got %d", seq)
	}

	var seq2 int64
	err = tx.QueryRow(`INSERT INTO deletion_ledger (object_kind, object_id, action)
		VALUES ('observation', uuid_generate_v4(), 'purge') RETURNING sequence`).Scan(&seq2)
	if err != nil {
		t.Fatalf("insert ledger 2: %v", err)
	}

	if seq2 <= seq {
		t.Errorf("expected monotonic sequence: %d should be > %d", seq2, seq)
	}

	t.Logf("deletion ledger sequences: %d, %d (monotonic)", seq, seq2)
}

func TestIdempotencyKeyConstraint(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	loadSchema(t, db)

	ctx := context.Background()

	var principalID string
	err := db.QueryRowContext(ctx, `INSERT INTO principals (subject, issuer)
		VALUES ('test-idempotency', 'test') RETURNING id`).Scan(&principalID)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate") {
			db.QueryRowContext(ctx, `SELECT id FROM principals WHERE subject = 'test-idempotency'`).Scan(&principalID)
		} else {
			t.Fatalf("insert principal: %v", err)
		}
	}

	wsID := "00000000-0000-0000-0000-000000000001"

	_, err = db.ExecContext(ctx, `DELETE FROM idempotency_keys
		WHERE principal_id = $1 AND workspace_id = $2 AND operation = 'save_note' AND key = 'test-key-1'`,
		principalID, wsID)
	if err != nil {
		t.Fatalf("cleanup: %v", err)
	}

	_, err = db.ExecContext(ctx, `INSERT INTO idempotency_keys
		(principal_id, workspace_id, operation, key, request_digest, expires_at)
		VALUES ($1, $2, 'save_note', 'test-key-1', 'digest-abc', now() + interval '1 hour')`,
		principalID, wsID)
	if err != nil {
		t.Fatalf("insert idempotency key: %v", err)
	}

	_, err = db.ExecContext(ctx, `INSERT INTO idempotency_keys
		(principal_id, workspace_id, operation, key, request_digest, expires_at)
		VALUES ($1, $2, 'save_note', 'test-key-1', 'digest-different', now() + interval '1 hour')`,
		principalID, wsID)

	if err == nil {
		t.Error("expected duplicate key error, got nil")
	} else if !strings.Contains(err.Error(), "duplicate") && !strings.Contains(err.Error(), "violates unique") {
		t.Errorf("expected unique violation, got: %v", err)
	}

	t.Log("idempotency key uniqueness constraint enforced")
}

func mustExec(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatalf("exec %q: %v", query[:min(len(query), 60)], err)
	}
}

func countAsWorkspace(t *testing.T, db *sql.DB, workspaceID, query string, args ...any) int {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer tx.Rollback()

	if _, err := tx.Exec("SET LOCAL ROLE thirdbrain_app"); err != nil {
		t.Fatalf("set role: %v", err)
	}
	if _, err := tx.Exec(
		"SELECT set_config('thirdbrain.workspace_id', $1, true)", workspaceID); err != nil {
		t.Fatalf("set workspace: %v", err)
	}

	rows, err := tx.Query(query, args...)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	defer rows.Close()

	n := 0
	for rows.Next() {
		n++
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows iteration: %v", err)
	}
	return n
}

func countOnConn(t *testing.T, ctx context.Context, conn *sql.Conn, workspaceID, query string) int {
	t.Helper()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer tx.Rollback()

	if _, err := tx.Exec("SET LOCAL ROLE thirdbrain_app"); err != nil {
		t.Fatalf("set role: %v", err)
	}
	if _, err := tx.Exec(
		"SELECT set_config('thirdbrain.workspace_id', $1, true)", workspaceID); err != nil {
		t.Fatalf("set workspace: %v", err)
	}

	rows, err := tx.Query(query)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	defer rows.Close()

	n := 0
	for rows.Next() {
		n++
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows iteration: %v", err)
	}
	return n
}

func cleanupTestData(t *testing.T, db *sql.DB) {
	t.Helper()
	stmts := []string{
		"DELETE FROM private_embeddings",
		"DELETE FROM private_chunks",
		"DELETE FROM observation_revisions",
		"DELETE FROM observations",
		"DELETE FROM notes",
		"DELETE FROM evidence",
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Logf("cleanup warning: %v", err)
		}
	}
}

func seedFKChain(t *testing.T, db *sql.DB) string {
	t.Helper()
	const (
		srcID = "10000000-0000-0000-0000-000000000001"
		docID = "20000000-0000-0000-0000-000000000001"
		revID = "30000000-0000-0000-0000-000000000001"
	)
	mustExec(t, db,
		`INSERT INTO sources (id, source_type, trust_tier)
		 VALUES ($1, 'manual', 'reviewed')
		 ON CONFLICT DO NOTHING`, srcID)
	mustExec(t, db,
		`INSERT INTO documents (id, source_id, canonical_key)
		 VALUES ($1, $2, 'rls-test-doc')
		 ON CONFLICT (source_id, canonical_key) DO NOTHING`, docID, srcID)
	mustExec(t, db,
		`INSERT INTO document_revisions (id, document_id, sha256)
		 VALUES ($1, $2, 'aa00000000000000000000000000000000000000000000000000000000000000')
		 ON CONFLICT DO NOTHING`, revID, docID)
	return revID
}

const (
	wsAlphaID = "00000000-0000-0000-0000-000000000001"
	wsBetaID  = "00000000-0000-0000-0000-000000000002"
)

func TestRLSSearchIsolation(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	loadSchema(t, db)
	cleanupTestData(t, db)

	mustExec(t, db,
		`INSERT INTO notes (workspace_id, author, author_kind, body)
		 VALUES ($1, 'alice', 'human', 'SQL injection vulnerability report')`,
		wsAlphaID)
	mustExec(t, db,
		`INSERT INTO notes (workspace_id, author, author_kind, body)
		 VALUES ($1, 'bob', 'human', 'Buffer overflow in authentication')`,
		wsBetaID)

	n := countAsWorkspace(t, db, wsAlphaID,
		`SELECT id FROM notes
		 WHERE to_tsvector('english', body) @@ plainto_tsquery('english', 'buffer overflow')`)
	if n != 0 {
		t.Errorf("alpha saw %d rows for beta's 'buffer overflow'; want 0", n)
	}

	n = countAsWorkspace(t, db, wsAlphaID,
		`SELECT id FROM notes
		 WHERE to_tsvector('english', body) @@ plainto_tsquery('english', 'SQL injection')`)
	if n != 1 {
		t.Errorf("alpha saw %d rows for own 'SQL injection'; want 1", n)
	}
}

func TestRLSVectorSearchIsolation(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	loadSchema(t, db)
	cleanupTestData(t, db)
	revID := seedFKChain(t, db)

	const (
		chunkAlpha = "a2000000-0000-0000-0000-000000000001"
		chunkBeta  = "a2000000-0000-0000-0000-000000000002"
	)

	mustExec(t, db,
		`INSERT INTO private_chunks (id, workspace_id, revision_id, ordinal, body, token_count)
		 VALUES ($1, $2, $3, 1, 'alpha secret chunk', 5)`,
		chunkAlpha, wsAlphaID, revID)
	mustExec(t, db,
		`INSERT INTO private_embeddings (chunk_id, workspace_id, model_revision, vector_dimension, embedding)
		 VALUES ($1, $2, 'test-v1', 3, '[0.1,0.2,0.3]')`,
		chunkAlpha, wsAlphaID)

	mustExec(t, db,
		`INSERT INTO private_chunks (id, workspace_id, revision_id, ordinal, body, token_count)
		 VALUES ($1, $2, $3, 1, 'beta secret chunk', 5)`,
		chunkBeta, wsBetaID, revID)
	mustExec(t, db,
		`INSERT INTO private_embeddings (chunk_id, workspace_id, model_revision, vector_dimension, embedding)
		 VALUES ($1, $2, 'test-v1', 3, '[0.9,0.8,0.7]')`,
		chunkBeta, wsBetaID)

	n := countAsWorkspace(t, db, wsAlphaID,
		`SELECT chunk_id FROM private_embeddings
		 ORDER BY embedding <=> '[0.1,0.2,0.3]'::vector LIMIT 5`)
	if n != 1 {
		t.Errorf("alpha vector search returned %d rows; want 1 (only alpha's)", n)
	}

	n = countAsWorkspace(t, db, wsBetaID,
		`SELECT chunk_id FROM private_embeddings
		 ORDER BY embedding <=> '[0.1,0.2,0.3]'::vector LIMIT 5`)
	if n != 1 {
		t.Errorf("beta vector search returned %d rows; want 1 (only beta's)", n)
	}
}

func TestRLSObservationRevisionsIsolation(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	loadSchema(t, db)
	cleanupTestData(t, db)

	const (
		obsID    = "a3000000-0000-0000-0000-000000000001"
		obsRevID = "a3000000-0000-0000-0000-000000000011"
	)

	mustExec(t, db,
		`INSERT INTO observations (id, workspace_id, producer, external_id)
		 VALUES ($1, $2, 'scanner', 'ext-001')`,
		obsID, wsAlphaID)
	mustExec(t, db,
		`INSERT INTO observation_revisions
		    (id, observation_id, workspace_id, revision_number,
		     content_digest, payload, observed_at)
		 VALUES ($1, $2, $3, 1, 'digest001', '{"severity":"high"}', now())`,
		obsRevID, obsID, wsAlphaID)

	n := countAsWorkspace(t, db, wsBetaID, "SELECT id FROM observation_revisions")
	if n != 0 {
		t.Errorf("beta saw %d observation_revisions; want 0", n)
	}

	n = countAsWorkspace(t, db, wsAlphaID, "SELECT id FROM observation_revisions")
	if n != 1 {
		t.Errorf("alpha saw %d observation_revisions; want 1", n)
	}
}

func TestRLSPrivateEmbeddingsIsolation(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	loadSchema(t, db)
	cleanupTestData(t, db)
	revID := seedFKChain(t, db)

	const chunkID = "a4000000-0000-0000-0000-000000000001"

	mustExec(t, db,
		`INSERT INTO private_chunks (id, workspace_id, revision_id, ordinal, body, token_count)
		 VALUES ($1, $2, $3, 1, 'alpha embedding test', 4)`,
		chunkID, wsAlphaID, revID)
	mustExec(t, db,
		`INSERT INTO private_embeddings
		    (chunk_id, workspace_id, model_revision, vector_dimension, embedding)
		 VALUES ($1, $2, 'test-v1', 3, '[0.5,0.5,0.5]')`,
		chunkID, wsAlphaID)

	n := countAsWorkspace(t, db, wsBetaID, "SELECT chunk_id FROM private_embeddings")
	if n != 0 {
		t.Errorf("beta saw %d private_embeddings; want 0", n)
	}

	n = countAsWorkspace(t, db, wsAlphaID, "SELECT chunk_id FROM private_embeddings")
	if n != 1 {
		t.Errorf("alpha saw %d private_embeddings; want 1", n)
	}
}

func TestRLSCacheIsolation(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	loadSchema(t, db)
	cleanupTestData(t, db)

	mustExec(t, db,
		`INSERT INTO notes (workspace_id, author, author_kind, body)
		 VALUES ($1, 'alice', 'human', 'alpha cache test note')`,
		wsAlphaID)
	mustExec(t, db,
		`INSERT INTO notes (workspace_id, author, author_kind, body)
		 VALUES ($1, 'bob', 'human', 'beta cache test note')`,
		wsBetaID)

	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatalf("acquire connection: %v", err)
	}
	defer conn.Close()

	alphaCount := countOnConn(t, ctx, conn, wsAlphaID, "SELECT id FROM notes")
	if alphaCount != 1 {
		t.Errorf("alpha saw %d notes on first tx; want 1", alphaCount)
	}

	betaCount := countOnConn(t, ctx, conn, wsBetaID, "SELECT id FROM notes")
	if betaCount != 1 {
		t.Errorf("beta saw %d notes on second tx; want 1 (no alpha leak)", betaCount)
	}
}
