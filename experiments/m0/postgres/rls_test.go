package postgres_test

import (
	"context"
	"database/sql"
	"fmt"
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

func setWorkspace(t *testing.T, db *sql.DB, tx *sql.Tx, wsID string) {
	t.Helper()
	_, err := tx.Exec(fmt.Sprintf("SET LOCAL thirdbrain.workspace_id = '%s'", wsID))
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
			rows, err := tx.Query("EXPLAIN (FORMAT JSON) " + q.query)
			if err != nil {
				t.Fatalf("explain %s: %v", q.name, err)
			}
			defer rows.Close()

			var plan string
			if rows.Next() {
				rows.Scan(&plan)
			}

			hasRLSFilter := strings.Contains(plan, "thirdbrain.workspace_id") ||
				strings.Contains(plan, "workspace_isolation") ||
				strings.Contains(plan, "SubPlan") ||
				strings.Contains(plan, "Security Barrier")
			if !hasRLSFilter {
				t.Errorf("plan for %s missing RLS filter: private query must show workspace isolation in plan", q.name)
			}

			t.Logf("%s plan: %s", q.name, plan[:min(len(plan), 200)])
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

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
