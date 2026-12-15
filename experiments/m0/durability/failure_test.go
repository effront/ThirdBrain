package durability_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// ---------------------------------------------------------------------------
// DB helpers - same pattern as postgres/rls_test.go
// ---------------------------------------------------------------------------

const defaultDSN = "postgres://postgres:postgres_ci@localhost:5432/thirdbrain_test?sslmode=disable"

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
	schema, err := os.ReadFile("../postgres/001_baseline.sql")
	if err != nil {
		t.Fatalf("read schema: %v", err)
	}
	if _, err := db.Exec(string(schema)); err != nil {
		if !strings.Contains(err.Error(), "already exists") {
			t.Fatalf("load schema: %v", err)
		}
	}
}

func setWorkspace(t *testing.T, tx *sql.Tx, wsID string) {
	t.Helper()
	_, err := tx.Exec(fmt.Sprintf("SET LOCAL thirdbrain.workspace_id = '%s'", wsID))
	if err != nil {
		t.Fatalf("set workspace: %v", err)
	}
}

func randomToken() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// ---------------------------------------------------------------------------
// 1. TestCrossWorkspaceLeakMatrix
// Comprehensive A/B test: workspace A inserts notes, observations,
// evidence, private_chunks. Workspace B queries all those tables.
// Verify zero rows from A visible to B and vice versa.
// ---------------------------------------------------------------------------

func TestCrossWorkspaceLeakMatrix(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	loadSchema(t, db)

	ctx := context.Background()
	alphaID := "00000000-0000-0000-0000-000000000001"
	betaID := "00000000-0000-0000-0000-000000000002"

	// Ensure workspaces exist
	db.ExecContext(ctx, `INSERT INTO workspaces (id, slug, classification, state)
		VALUES ($1, 'workspace-alpha', 'internal', 'active')
		ON CONFLICT (slug) DO NOTHING`, alphaID)
	db.ExecContext(ctx, `INSERT INTO workspaces (id, slug, classification, state)
		VALUES ($1, 'workspace-beta', 'internal', 'active')
		ON CONFLICT (slug) DO NOTHING`, betaID)

	// Create supporting objects (source, doc, revision) needed for private_chunks
	var sourceID, docID, revID string
	err := db.QueryRowContext(ctx, `INSERT INTO sources (visibility, source_type, trust_tier)
		VALUES ('private', 'manual', 'human_reviewed') RETURNING id`).Scan(&sourceID)
	if err != nil {
		t.Fatalf("insert source: %v", err)
	}
	err = db.QueryRowContext(ctx, `INSERT INTO documents (source_id, canonical_key)
		VALUES ($1, 'leak-matrix-doc-'||gen_random_uuid()::text) RETURNING id`, sourceID).Scan(&docID)
	if err != nil {
		t.Fatalf("insert doc: %v", err)
	}
	err = db.QueryRowContext(ctx, `INSERT INTO document_revisions (document_id, sha256)
		VALUES ($1, 'sha256-leak-matrix-test') RETURNING id`, docID).Scan(&revID)
	if err != nil {
		t.Fatalf("insert rev: %v", err)
	}

	// Seed data for workspace alpha (as superuser, no RLS)
	db.ExecContext(ctx, `INSERT INTO notes (workspace_id, author, author_kind, body)
		VALUES ($1, 'analyst-alpha', 'human', 'Alpha leak-matrix note')`, alphaID)
	db.ExecContext(ctx, `INSERT INTO observations (workspace_id, producer, external_id)
		VALUES ($1, 'scanner-alpha', 'leak-obs-alpha-'||gen_random_uuid()::text)`, alphaID)
	db.ExecContext(ctx, `INSERT INTO evidence (workspace_id, digest, media_type, producer)
		VALUES ($1, 'sha256:aaa', 'text/plain', 'alpha-producer')`, alphaID)
	db.ExecContext(ctx, `INSERT INTO private_chunks (workspace_id, revision_id, ordinal, body, token_count)
		VALUES ($1, $2, 1, 'Alpha secret chunk data', 10)`, alphaID, revID)

	// Seed data for workspace beta
	db.ExecContext(ctx, `INSERT INTO notes (workspace_id, author, author_kind, body)
		VALUES ($1, 'analyst-beta', 'human', 'Beta leak-matrix note')`, betaID)
	db.ExecContext(ctx, `INSERT INTO observations (workspace_id, producer, external_id)
		VALUES ($1, 'scanner-beta', 'leak-obs-beta-'||gen_random_uuid()::text)`, betaID)
	db.ExecContext(ctx, `INSERT INTO evidence (workspace_id, digest, media_type, producer)
		VALUES ($1, 'sha256:bbb', 'text/plain', 'beta-producer')`, betaID)
	db.ExecContext(ctx, `INSERT INTO private_chunks (workspace_id, revision_id, ordinal, body, token_count)
		VALUES ($1, $2, 2, 'Beta secret chunk data', 8)`, betaID, revID)

	// RLS-protected tables to test
	tables := []string{"notes", "observations", "evidence", "private_chunks"}

	for _, table := range tables {
		t.Run("alpha_cannot_see_beta_"+table, func(t *testing.T) {
			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatalf("begin: %v", err)
			}
			defer tx.Rollback()

			tx.Exec("SET LOCAL ROLE thirdbrain_app")
			setWorkspace(t, tx, alphaID)

			var count int
			err = tx.QueryRow(fmt.Sprintf("SELECT count(*) FROM %s WHERE workspace_id = $1", table), betaID).Scan(&count)
			if err != nil {
				t.Fatalf("count %s for beta from alpha: %v", table, err)
			}
			if count != 0 {
				t.Errorf("LEAK: alpha sees %d rows in %s belonging to beta", count, table)
			}

			// Also verify unfiltered query does not leak
			var total int
			err = tx.QueryRow(fmt.Sprintf("SELECT count(*) FROM %s", table)).Scan(&total)
			if err != nil {
				t.Fatalf("count all %s: %v", table, err)
			}

			// All visible rows must belong to alpha
			rows, err := tx.Query(fmt.Sprintf("SELECT workspace_id FROM %s", table))
			if err != nil {
				t.Fatalf("query %s: %v", table, err)
			}
			defer rows.Close()
			for rows.Next() {
				var wsID string
				if err := rows.Scan(&wsID); err != nil {
					t.Fatalf("scan: %v", err)
				}
				if wsID != alphaID {
					t.Errorf("LEAK: alpha sees row from workspace %s in %s", wsID, table)
				}
			}
			t.Logf("alpha sees %d rows in %s, zero from beta", total, table)
		})

		t.Run("beta_cannot_see_alpha_"+table, func(t *testing.T) {
			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatalf("begin: %v", err)
			}
			defer tx.Rollback()

			tx.Exec("SET LOCAL ROLE thirdbrain_app")
			setWorkspace(t, tx, betaID)

			var count int
			err = tx.QueryRow(fmt.Sprintf("SELECT count(*) FROM %s WHERE workspace_id = $1", table), alphaID).Scan(&count)
			if err != nil {
				t.Fatalf("count %s for alpha from beta: %v", table, err)
			}
			if count != 0 {
				t.Errorf("LEAK: beta sees %d rows in %s belonging to alpha", count, table)
			}

			rows, err := tx.Query(fmt.Sprintf("SELECT workspace_id FROM %s", table))
			if err != nil {
				t.Fatalf("query %s: %v", table, err)
			}
			defer rows.Close()
			for rows.Next() {
				var wsID string
				if err := rows.Scan(&wsID); err != nil {
					t.Fatalf("scan: %v", err)
				}
				if wsID != betaID {
					t.Errorf("LEAK: beta sees row from workspace %s in %s", wsID, table)
				}
			}
		})
	}
}

// ---------------------------------------------------------------------------
// 2. TestGrantRevocation
// Insert a grant, verify access works, then set revoked_at, verify
// the grant no longer appears in active grants query.
// ---------------------------------------------------------------------------

func TestGrantRevocation(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	loadSchema(t, db)

	ctx := context.Background()
	wsID := "00000000-0000-0000-0000-000000000001"

	// Create a principal
	var principalID string
	err := db.QueryRowContext(ctx, `INSERT INTO principals (subject, issuer)
		VALUES ('grant-revocation-test-'||gen_random_uuid()::text, 'test-issuer')
		RETURNING id`).Scan(&principalID)
	if err != nil {
		t.Fatalf("insert principal: %v", err)
	}

	// Insert a grant
	var grantID string
	err = db.QueryRowContext(ctx, `INSERT INTO grants (principal_id, workspace_id, role, scopes)
		VALUES ($1, $2, 'reader', ARRAY['read:notes','read:evidence'])
		RETURNING id`, principalID, wsID).Scan(&grantID)
	if err != nil {
		t.Fatalf("insert grant: %v", err)
	}

	// Verify grant is active
	var activeCount int
	err = db.QueryRowContext(ctx,
		`SELECT count(*) FROM grants WHERE id = $1 AND revoked_at IS NULL`, grantID).Scan(&activeCount)
	if err != nil {
		t.Fatalf("count active grant: %v", err)
	}
	if activeCount != 1 {
		t.Fatalf("expected 1 active grant, got %d", activeCount)
	}
	t.Log("grant is active before revocation")

	// Revoke the grant
	_, err = db.ExecContext(ctx,
		`UPDATE grants SET revoked_at = now() WHERE id = $1`, grantID)
	if err != nil {
		t.Fatalf("revoke grant: %v", err)
	}

	// Verify grant no longer appears in active query
	err = db.QueryRowContext(ctx,
		`SELECT count(*) FROM grants WHERE id = $1 AND revoked_at IS NULL`, grantID).Scan(&activeCount)
	if err != nil {
		t.Fatalf("count after revocation: %v", err)
	}
	if activeCount != 0 {
		t.Errorf("expected 0 active grants after revocation, got %d", activeCount)
	}

	// Verify the grant still exists but is revoked
	var revokedCount int
	err = db.QueryRowContext(ctx,
		`SELECT count(*) FROM grants WHERE id = $1 AND revoked_at IS NOT NULL`, grantID).Scan(&revokedCount)
	if err != nil {
		t.Fatalf("count revoked: %v", err)
	}
	if revokedCount != 1 {
		t.Errorf("expected 1 revoked grant, got %d", revokedCount)
	}
	t.Log("grant revocation effective: active count=0, revoked count=1")
}

// ---------------------------------------------------------------------------
// 3. TestDeletionLedgerDurability
// Insert entries within a transaction, verify sequence monotonicity,
// verify entries survive after commit, verify they cannot be updated
// or deleted (via policy/convention).
// ---------------------------------------------------------------------------

func TestDeletionLedgerDurability(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	loadSchema(t, db)

	ctx := context.Background()

	// Insert entries in a transaction and verify monotonicity
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}

	var seq1, seq2, seq3 int64
	err = tx.QueryRow(`INSERT INTO deletion_ledger (object_kind, object_id, action)
		VALUES ('note', uuid_generate_v4(), 'tombstone') RETURNING sequence`).Scan(&seq1)
	if err != nil {
		t.Fatalf("insert 1: %v", err)
	}

	err = tx.QueryRow(`INSERT INTO deletion_ledger (object_kind, object_id, action)
		VALUES ('observation', uuid_generate_v4(), 'purge') RETURNING sequence`).Scan(&seq2)
	if err != nil {
		t.Fatalf("insert 2: %v", err)
	}

	err = tx.QueryRow(`INSERT INTO deletion_ledger (object_kind, object_id, action)
		VALUES ('grant', uuid_generate_v4(), 'grant_revoked') RETURNING sequence`).Scan(&seq3)
	if err != nil {
		t.Fatalf("insert 3: %v", err)
	}

	// Verify monotonicity
	if seq2 <= seq1 {
		t.Errorf("sequence not monotonic: seq2=%d should be > seq1=%d", seq2, seq1)
	}
	if seq3 <= seq2 {
		t.Errorf("sequence not monotonic: seq3=%d should be > seq2=%d", seq3, seq2)
	}

	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}
	t.Logf("sequences monotonic: %d < %d < %d", seq1, seq2, seq3)

	// Verify entries survive after commit
	var survivedCount int
	err = db.QueryRowContext(ctx,
		`SELECT count(*) FROM deletion_ledger WHERE sequence IN ($1, $2, $3)`,
		seq1, seq2, seq3).Scan(&survivedCount)
	if err != nil {
		t.Fatalf("count after commit: %v", err)
	}
	if survivedCount != 3 {
		t.Errorf("expected 3 entries after commit, got %d", survivedCount)
	}
	t.Log("all 3 entries survived commit")

	// Attempt to UPDATE a ledger entry - append-only should discourage this.
	// The schema does not enforce append-only via a rule/trigger (spike code),
	// but we test the convention: the app role should not have UPDATE/DELETE.
	// Switch to thirdbrain_app role to verify.
	tx2, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin tx2: %v", err)
	}
	defer tx2.Rollback()

	tx2.Exec("SET LOCAL ROLE thirdbrain_app")

	// Attempt UPDATE - should fail because thirdbrain_app only has SELECT
	_, updateErr := tx2.Exec(
		`UPDATE deletion_ledger SET action = 'purge' WHERE sequence = $1`, seq1)
	if updateErr == nil {
		t.Error("expected UPDATE on deletion_ledger to fail for app role, but it succeeded")
	} else {
		t.Logf("UPDATE correctly denied for app role: %v", updateErr)
	}

	// Attempt DELETE - should also fail
	_, deleteErr := tx2.Exec(
		`DELETE FROM deletion_ledger WHERE sequence = $1`, seq1)
	if deleteErr == nil {
		t.Error("expected DELETE on deletion_ledger to fail for app role, but it succeeded")
	} else {
		t.Logf("DELETE correctly denied for app role: %v", deleteErr)
	}
}

// ---------------------------------------------------------------------------
// 4. TestCursorInvalidationOnRevocation
// Simulate cursor-based pagination: create a cursor with workspace_id
// and policy version, revoke the grant, verify re-validating the cursor
// detects the revocation.
// ---------------------------------------------------------------------------

// CursorState represents a server-side cursor token with authorization context.
type CursorState struct {
	Token         string
	WorkspaceID   string
	PrincipalID   string
	GrantID       string
	PolicyVersion int64 // snapshot of latest sequence from deletion_ledger at cursor creation
	CreatedAt     time.Time
	ExpiresAt     time.Time
}

// validateCursor checks if the cursor is still valid by verifying
// the grant is not revoked and the policy version has not changed.
func validateCursor(ctx context.Context, db *sql.DB, cursor CursorState) error {
	if time.Now().After(cursor.ExpiresAt) {
		return errors.New("cursor expired")
	}

	// Check grant is still active
	var activeCount int
	err := db.QueryRowContext(ctx,
		`SELECT count(*) FROM grants WHERE id = $1 AND revoked_at IS NULL`,
		cursor.GrantID).Scan(&activeCount)
	if err != nil {
		return fmt.Errorf("check grant: %w", err)
	}
	if activeCount == 0 {
		return errors.New("grant revoked: cursor invalidated")
	}

	// Check if policy version has advanced (new deletions/revocations since cursor creation)
	var currentPolicyVersion int64
	err = db.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(sequence), 0) FROM deletion_ledger
		 WHERE workspace_id = $1 AND sequence > $2`,
		cursor.WorkspaceID, cursor.PolicyVersion).Scan(&currentPolicyVersion)
	if err != nil {
		return fmt.Errorf("check policy version: %w", err)
	}
	if currentPolicyVersion > 0 {
		return fmt.Errorf("policy changed: new ledger entries since cursor creation (latest=%d)", currentPolicyVersion)
	}

	return nil
}

func TestCursorInvalidationOnRevocation(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	loadSchema(t, db)

	ctx := context.Background()
	wsID := "00000000-0000-0000-0000-000000000001"

	// Create principal and grant
	var principalID string
	err := db.QueryRowContext(ctx, `INSERT INTO principals (subject, issuer)
		VALUES ('cursor-test-'||gen_random_uuid()::text, 'test-issuer')
		RETURNING id`).Scan(&principalID)
	if err != nil {
		t.Fatalf("insert principal: %v", err)
	}

	var grantID string
	err = db.QueryRowContext(ctx, `INSERT INTO grants (principal_id, workspace_id, role, scopes)
		VALUES ($1, $2, 'reader', ARRAY['read:notes'])
		RETURNING id`, principalID, wsID).Scan(&grantID)
	if err != nil {
		t.Fatalf("insert grant: %v", err)
	}

	// Get current policy version (max sequence in deletion_ledger for this workspace)
	var policyVersion int64
	err = db.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(sequence), 0) FROM deletion_ledger WHERE workspace_id = $1`,
		wsID).Scan(&policyVersion)
	if err != nil {
		t.Fatalf("get policy version: %v", err)
	}

	// Create cursor
	cursor := CursorState{
		Token:         randomToken(),
		WorkspaceID:   wsID,
		PrincipalID:   principalID,
		GrantID:       grantID,
		PolicyVersion: policyVersion,
		CreatedAt:     time.Now(),
		ExpiresAt:     time.Now().Add(1 * time.Hour),
	}

	// Validate cursor - should be valid
	if err := validateCursor(ctx, db, cursor); err != nil {
		t.Fatalf("cursor should be valid initially: %v", err)
	}
	t.Log("cursor valid before revocation")

	// Revoke the grant
	_, err = db.ExecContext(ctx, `UPDATE grants SET revoked_at = now() WHERE id = $1`, grantID)
	if err != nil {
		t.Fatalf("revoke grant: %v", err)
	}

	// Record revocation in deletion_ledger
	_, err = db.ExecContext(ctx,
		`INSERT INTO deletion_ledger (object_kind, object_id, workspace_id, action)
		VALUES ('grant', $1::uuid, $2::uuid, 'grant_revoked')`, grantID, wsID)
	if err != nil {
		t.Fatalf("record revocation in ledger: %v", err)
	}

	// Validate cursor again - should detect revocation
	err = validateCursor(ctx, db, cursor)
	if err == nil {
		t.Error("cursor should be invalidated after grant revocation, but validation passed")
	} else {
		t.Logf("cursor correctly invalidated: %v", err)
	}
}

// ---------------------------------------------------------------------------
// 5. TestReconciliationSequence
// Simulate restore reconciliation from PRD 12.4: insert objects,
// record deletions in ledger, verify that replaying ledger entries
// correctly marks objects as inaccessible.
// ---------------------------------------------------------------------------

func TestReconciliationSequence(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	loadSchema(t, db)

	ctx := context.Background()
	wsID := "00000000-0000-0000-0000-000000000001"

	// --- Phase 1: Insert objects ---

	// Insert a note
	var noteID string
	err := db.QueryRowContext(ctx,
		`INSERT INTO notes (workspace_id, author, author_kind, body)
		VALUES ($1, 'reconcile-test', 'human', 'Note to be tombstoned')
		RETURNING id`, wsID).Scan(&noteID)
	if err != nil {
		t.Fatalf("insert note: %v", err)
	}

	// Insert a principal and grant
	var principalID string
	err = db.QueryRowContext(ctx, `INSERT INTO principals (subject, issuer)
		VALUES ('reconcile-test-'||gen_random_uuid()::text, 'test')
		RETURNING id`).Scan(&principalID)
	if err != nil {
		t.Fatalf("insert principal: %v", err)
	}

	var grantID string
	err = db.QueryRowContext(ctx, `INSERT INTO grants (principal_id, workspace_id, role, scopes)
		VALUES ($1, $2, 'reader', ARRAY['read:notes'])
		RETURNING id`, principalID, wsID).Scan(&grantID)
	if err != nil {
		t.Fatalf("insert grant: %v", err)
	}

	// --- Phase 2: Record deletions in ledger (simulating pre-restore state) ---

	// Tombstone the note
	_, err = db.ExecContext(ctx,
		`INSERT INTO deletion_ledger (object_kind, object_id, workspace_id, action)
		VALUES ('note', $1::uuid, $2::uuid, 'tombstone')`, noteID, wsID)
	if err != nil {
		t.Fatalf("record tombstone: %v", err)
	}

	// Revoke the grant
	_, err = db.ExecContext(ctx,
		`INSERT INTO deletion_ledger (object_kind, object_id, workspace_id, action)
		VALUES ('grant', $1::uuid, $2::uuid, 'grant_revoked')`, grantID, wsID)
	if err != nil {
		t.Fatalf("record grant revocation: %v", err)
	}

	// Purge entry for an observation-like object (simulate)
	_, err = db.ExecContext(ctx,
		`INSERT INTO deletion_ledger (object_kind, object_id, workspace_id, action)
		VALUES ('evidence', uuid_generate_v4(), $1::uuid, 'purge')`, wsID)
	if err != nil {
		t.Fatalf("record purge: %v", err)
	}

	// Key destroyed entry
	_, err = db.ExecContext(ctx,
		`INSERT INTO deletion_ledger (object_kind, object_id, workspace_id, action)
		VALUES ('encryption_key', uuid_generate_v4(), $1::uuid, 'key_destroyed')`, wsID)
	if err != nil {
		t.Fatalf("record key_destroyed: %v", err)
	}

	// --- Phase 3: Replay reconciliation ---
	// Apply tombstones: mark note as tombstoned
	_, err = db.ExecContext(ctx,
		`UPDATE notes SET state = 'tombstoned', deleted_at = now()
		 WHERE id = $1 AND state = 'active'`, noteID)
	if err != nil {
		t.Fatalf("apply tombstone: %v", err)
	}

	// Apply grant revocation
	_, err = db.ExecContext(ctx,
		`UPDATE grants SET revoked_at = COALESCE(revoked_at, now())
		 WHERE id = $1`, grantID)
	if err != nil {
		t.Fatalf("apply grant revocation: %v", err)
	}

	// --- Phase 4: Verify objects are inaccessible ---

	// Note should not be visible via RLS (state != 'active' and RLS policy)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer tx.Rollback()

	tx.Exec("SET LOCAL ROLE thirdbrain_app")
	setWorkspace(t, tx, wsID)

	var noteCount int
	err = tx.QueryRow(
		`SELECT count(*) FROM notes WHERE id = $1 AND state = 'active'`, noteID).Scan(&noteCount)
	if err != nil {
		t.Fatalf("check note: %v", err)
	}
	if noteCount != 0 {
		t.Error("tombstoned note still visible as active after reconciliation")
	}

	tx.Rollback()

	// Grant should not appear as active
	var grantActive int
	err = db.QueryRowContext(ctx,
		`SELECT count(*) FROM grants WHERE id = $1 AND revoked_at IS NULL`, grantID).Scan(&grantActive)
	if err != nil {
		t.Fatalf("check grant: %v", err)
	}
	if grantActive != 0 {
		t.Error("revoked grant still appears as active after reconciliation")
	}

	t.Log("reconciliation sequence complete: tombstoned note inaccessible, grant revoked")
}

// ---------------------------------------------------------------------------
// 6. TestStdioCredentialRevalidation
// Unit test (no DB needed): verify that a credential check function
// returns error for expired/revoked credentials.
// ---------------------------------------------------------------------------

// StdioCredential represents a local stdio credential with expiry and revocation.
type StdioCredential struct {
	PrincipalID string
	Secret      string
	IssuedAt    time.Time
	ExpiresAt   time.Time
	RevokedAt   *time.Time
}

// ErrCredentialExpired is returned when the credential has passed its expiry.
var ErrCredentialExpired = errors.New("credential expired")

// ErrCredentialRevoked is returned when the credential has been revoked.
var ErrCredentialRevoked = errors.New("credential revoked")

// ValidateStdioCredential checks expiry and revocation of a stdio credential.
// Per PRD 9.1: credentials are revalidated at every call, with a short cache.
// Revoked or expired credentials cause UNAUTHENTICATED on subsequent calls.
func ValidateStdioCredential(cred StdioCredential, now time.Time) error {
	if cred.RevokedAt != nil && !cred.RevokedAt.IsZero() {
		if now.After(*cred.RevokedAt) || now.Equal(*cred.RevokedAt) {
			return ErrCredentialRevoked
		}
	}
	if !cred.ExpiresAt.IsZero() && now.After(cred.ExpiresAt) {
		return ErrCredentialExpired
	}
	return nil
}

func TestStdioCredentialRevalidation(t *testing.T) {
	now := time.Now()

	t.Run("valid_credential", func(t *testing.T) {
		cred := StdioCredential{
			PrincipalID: "test-principal",
			Secret:      "secret-token",
			IssuedAt:    now.Add(-1 * time.Hour),
			ExpiresAt:   now.Add(1 * time.Hour),
			RevokedAt:   nil,
		}
		if err := ValidateStdioCredential(cred, now); err != nil {
			t.Errorf("valid credential should pass: %v", err)
		}
	})

	t.Run("expired_credential", func(t *testing.T) {
		cred := StdioCredential{
			PrincipalID: "test-principal",
			Secret:      "secret-token",
			IssuedAt:    now.Add(-2 * time.Hour),
			ExpiresAt:   now.Add(-1 * time.Hour),
			RevokedAt:   nil,
		}
		err := ValidateStdioCredential(cred, now)
		if !errors.Is(err, ErrCredentialExpired) {
			t.Errorf("expected ErrCredentialExpired, got: %v", err)
		}
	})

	t.Run("revoked_credential", func(t *testing.T) {
		revokedAt := now.Add(-30 * time.Minute)
		cred := StdioCredential{
			PrincipalID: "test-principal",
			Secret:      "secret-token",
			IssuedAt:    now.Add(-2 * time.Hour),
			ExpiresAt:   now.Add(1 * time.Hour),
			RevokedAt:   &revokedAt,
		}
		err := ValidateStdioCredential(cred, now)
		if !errors.Is(err, ErrCredentialRevoked) {
			t.Errorf("expected ErrCredentialRevoked, got: %v", err)
		}
	})

	t.Run("revoked_before_expiry", func(t *testing.T) {
		revokedAt := now.Add(-10 * time.Minute)
		cred := StdioCredential{
			PrincipalID: "test-principal",
			Secret:      "secret-token",
			IssuedAt:    now.Add(-1 * time.Hour),
			ExpiresAt:   now.Add(1 * time.Hour),
			RevokedAt:   &revokedAt,
		}
		// Revocation takes precedence over expiry
		err := ValidateStdioCredential(cred, now)
		if !errors.Is(err, ErrCredentialRevoked) {
			t.Errorf("expected revocation to take precedence, got: %v", err)
		}
	})

	t.Run("future_revocation_still_valid", func(t *testing.T) {
		revokedAt := now.Add(1 * time.Hour)
		cred := StdioCredential{
			PrincipalID: "test-principal",
			Secret:      "secret-token",
			IssuedAt:    now.Add(-1 * time.Hour),
			ExpiresAt:   now.Add(2 * time.Hour),
			RevokedAt:   &revokedAt,
		}
		// Revocation is in the future, credential still valid now
		err := ValidateStdioCredential(cred, now)
		if err != nil {
			t.Errorf("credential with future revocation should be valid now: %v", err)
		}
	})

	t.Run("zero_expiry_never_expires", func(t *testing.T) {
		cred := StdioCredential{
			PrincipalID: "test-principal",
			Secret:      "secret-token",
			IssuedAt:    now.Add(-24 * time.Hour),
			ExpiresAt:   time.Time{},
			RevokedAt:   nil,
		}
		if err := ValidateStdioCredential(cred, now); err != nil {
			t.Errorf("zero expiry should mean no expiry: %v", err)
		}
	})
}

// ---------------------------------------------------------------------------
// 7. TestHLedger01Scenario
// H-LEDGER-01 hypothesis: after a simulated restore, all deletion_ledger
// entries must be replayed before readyz returns true.
// Sequence: insert data, delete via ledger, simulate "restore" by
// re-inserting the data, replay ledger, verify data is inaccessible again.
// ---------------------------------------------------------------------------

// ReadyzState represents the readiness state of the service after restore.
type ReadyzState struct {
	Ready                bool
	LedgerReplayed       bool
	CachesInvalidated    bool
	NoResurrectedObjects bool
}

// checkReadyz determines if the service should report ready after restore.
// Per PRD 12.4: readyz stays negative until:
// (1) all ledger entries replayed
// (2) caches invalidated
// (3) no ledger object is serveable
func checkReadyz(state ReadyzState) bool {
	return state.LedgerReplayed && state.CachesInvalidated && state.NoResurrectedObjects
}

func TestHLedger01Scenario(t *testing.T) {
	db := testDB(t)
	defer db.Close()
	loadSchema(t, db)

	ctx := context.Background()
	wsID := "00000000-0000-0000-0000-000000000001"

	// --- Step 1: Insert data ---
	var noteID string
	err := db.QueryRowContext(ctx,
		`INSERT INTO notes (workspace_id, author, author_kind, body, state)
		VALUES ($1, 'hledger-test', 'human', 'H-LEDGER-01 test note', 'active')
		RETURNING id`, wsID).Scan(&noteID)
	if err != nil {
		t.Fatalf("insert note: %v", err)
	}

	// Create a principal and a grant to test grant revocation path
	var principalID string
	err = db.QueryRowContext(ctx, `INSERT INTO principals (subject, issuer)
		VALUES ('hledger-principal-'||gen_random_uuid()::text, 'test')
		RETURNING id`).Scan(&principalID)
	if err != nil {
		t.Fatalf("insert principal: %v", err)
	}

	var grantID string
	err = db.QueryRowContext(ctx,
		`INSERT INTO grants (principal_id, workspace_id, role, scopes)
		VALUES ($1, $2, 'reader', ARRAY['read:notes'])
		RETURNING id`, principalID, wsID).Scan(&grantID)
	if err != nil {
		t.Fatalf("insert grant: %v", err)
	}

	// --- Step 2: Delete via ledger (original deletion before backup) ---
	_, err = db.ExecContext(ctx,
		`UPDATE notes SET state = 'tombstoned', deleted_at = now() WHERE id = $1`, noteID)
	if err != nil {
		t.Fatalf("tombstone note: %v", err)
	}

	_, err = db.ExecContext(ctx,
		`INSERT INTO deletion_ledger (object_kind, object_id, workspace_id, action)
		VALUES ('note', $1::uuid, $2::uuid, 'tombstone')`, noteID, wsID)
	if err != nil {
		t.Fatalf("record tombstone in ledger: %v", err)
	}

	_, err = db.ExecContext(ctx,
		`UPDATE grants SET revoked_at = now() WHERE id = $1`, grantID)
	if err != nil {
		t.Fatalf("revoke grant: %v", err)
	}

	_, err = db.ExecContext(ctx,
		`INSERT INTO deletion_ledger (object_kind, object_id, workspace_id, action)
		VALUES ('grant', $1::uuid, $2::uuid, 'grant_revoked')`, grantID, wsID)
	if err != nil {
		t.Fatalf("record grant revocation in ledger: %v", err)
	}

	// --- Step 3: Simulate "restore" - re-insert the data as if backup was restored ---
	// In a real restore, the DB would be restored from a backup that predates
	// the deletion. We simulate this by reverting the note and grant to active state.
	_, err = db.ExecContext(ctx,
		`UPDATE notes SET state = 'active', deleted_at = NULL WHERE id = $1`, noteID)
	if err != nil {
		t.Fatalf("simulate restore - reactivate note: %v", err)
	}

	_, err = db.ExecContext(ctx,
		`UPDATE grants SET revoked_at = NULL WHERE id = $1`, grantID)
	if err != nil {
		t.Fatalf("simulate restore - reactivate grant: %v", err)
	}

	// At this point, deleted data has been "resurrected" by the restore.
	// readyz should be false.
	preReplayState := ReadyzState{
		LedgerReplayed:       false,
		CachesInvalidated:    false,
		NoResurrectedObjects: false,
	}
	if checkReadyz(preReplayState) {
		t.Error("readyz should be false before ledger replay")
	}

	// --- Step 4: Replay ledger entries ---
	// Query all ledger entries for this workspace and replay them
	rows, err := db.QueryContext(ctx,
		`SELECT object_kind, object_id, action FROM deletion_ledger
		 WHERE workspace_id = $1 ORDER BY sequence ASC`, wsID)
	if err != nil {
		t.Fatalf("query ledger: %v", err)
	}
	defer rows.Close()

	var replayedCount int
	for rows.Next() {
		var objectKind, objectID, action string
		if err := rows.Scan(&objectKind, &objectID, &action); err != nil {
			t.Fatalf("scan ledger entry: %v", err)
		}

		switch action {
		case "tombstone":
			if objectKind == "note" {
				_, err = db.ExecContext(ctx,
					`UPDATE notes SET state = 'tombstoned', deleted_at = COALESCE(deleted_at, now())
					 WHERE id = $1 AND state = 'active'`, objectID)
				if err != nil {
					t.Fatalf("replay tombstone note: %v", err)
				}
			}
		case "grant_revoked":
			_, err = db.ExecContext(ctx,
				`UPDATE grants SET revoked_at = COALESCE(revoked_at, now())
				 WHERE id = $1 AND revoked_at IS NULL`, objectID)
			if err != nil {
				t.Fatalf("replay grant revocation: %v", err)
			}
		case "purge":
			// In a real system, purge would delete the object entirely
			t.Logf("replay purge for %s %s (no-op in test)", objectKind, objectID)
		case "key_destroyed":
			t.Logf("replay key_destroyed for %s %s (no-op in test)", objectKind, objectID)
		}
		replayedCount++
	}

	if replayedCount == 0 {
		t.Fatal("no ledger entries replayed - test setup issue")
	}
	t.Logf("replayed %d ledger entries", replayedCount)

	// --- Step 5: Verify data is inaccessible again ---

	// Check note is tombstoned
	var noteState string
	err = db.QueryRowContext(ctx, `SELECT state FROM notes WHERE id = $1`, noteID).Scan(&noteState)
	if err != nil {
		t.Fatalf("check note state: %v", err)
	}
	if noteState != "tombstoned" {
		t.Errorf("note should be tombstoned after replay, got state=%s", noteState)
	}

	// Check grant is revoked
	var grantRevoked bool
	err = db.QueryRowContext(ctx,
		`SELECT revoked_at IS NOT NULL FROM grants WHERE id = $1`, grantID).Scan(&grantRevoked)
	if err != nil {
		t.Fatalf("check grant revocation: %v", err)
	}
	if !grantRevoked {
		t.Error("grant should be revoked after replay")
	}

	// Verify via RLS that tombstoned note is not visible as active
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer tx.Rollback()

	tx.Exec("SET LOCAL ROLE thirdbrain_app")
	setWorkspace(t, tx, wsID)

	var activeNoteCount int
	err = tx.QueryRow(
		`SELECT count(*) FROM notes WHERE id = $1 AND state = 'active'`, noteID).Scan(&activeNoteCount)
	if err != nil {
		t.Fatalf("count active notes: %v", err)
	}
	if activeNoteCount != 0 {
		t.Error("RESURRECTION: tombstoned note visible as active after ledger replay")
	}

	tx.Rollback()

	// Now readyz can be true
	postReplayState := ReadyzState{
		LedgerReplayed:       true,
		CachesInvalidated:    true,
		NoResurrectedObjects: activeNoteCount == 0 && grantRevoked,
	}
	if !checkReadyz(postReplayState) {
		t.Error("readyz should be true after successful reconciliation")
	}

	t.Log("H-LEDGER-01 scenario passed: no silent resurrection after restore + reconciliation")
}
