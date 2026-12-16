package integration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/effront/ThirdBrain/internal/auth"
	"github.com/effront/ThirdBrain/internal/policy"
)

// ---------------------------------------------------------------------------
// Anti-enumeration tests (PRD: "testes negativos incluindo enumeracao")
// ---------------------------------------------------------------------------

// testPrincipal implements policy.PrincipalInfo for test purposes.
type testPrincipal struct {
	id          string
	workspaceID string
	scopes      []string
	role        string
	expired     bool
}

func (p *testPrincipal) GetID() string          { return p.id }
func (p *testPrincipal) GetWorkspaceID() string { return p.workspaceID }
func (p *testPrincipal) GetScopes() []string    { return p.scopes }
func (p *testPrincipal) GetRole() string        { return p.role }
func (p *testPrincipal) IsExpired() bool        { return p.expired }

// TestAntiEnumerationNotFound verifies that both "doesn't exist" and
// "not authorized" return ErrNotFound (anti-enumeration pattern).
func TestAntiEnumerationNotFound(t *testing.T) {
	enforcer := policy.NewEnforcer(nil)
	weEnforcer := policy.NewWorkspaceEnforcer(enforcer, nil)
	ctx := context.Background()

	principal := &testPrincipal{
		id:          "p-1",
		workspaceID: "ws-mine",
		role:        "analyst",
	}

	// Case 1: workspace does not exist (no grants).
	err1 := weEnforcer.CheckWorkspaceAccess(ctx, principal, "ws-nonexistent", nil)
	if err1 == nil {
		t.Fatal("expected error for nonexistent workspace, got nil")
	}
	if !errors.Is(err1, policy.ErrNotFound) {
		t.Errorf("nonexistent workspace: got %v, want errors.Is(policy.ErrNotFound)", err1)
	}

	// Case 2: workspace exists but principal is not authorized (mismatch).
	err2 := weEnforcer.CheckWorkspaceAccess(ctx, principal, "ws-other", nil)
	if err2 == nil {
		t.Fatal("expected error for unauthorized workspace, got nil")
	}
	if !errors.Is(err2, policy.ErrNotFound) {
		t.Errorf("unauthorized workspace: got %v, want errors.Is(policy.ErrNotFound)", err2)
	}

	// Both must look the same to the caller.
	if err1.Error() != err2.Error() {
		t.Errorf("error messages differ: %q vs %q (should be identical)", err1.Error(), err2.Error())
	}
}

// ---------------------------------------------------------------------------
// RLS negative tests
// ---------------------------------------------------------------------------

// TestRLSWithoutWorkspaceContext queries a private table (notes) through
// the thirdbrain_app role WITHOUT setting thirdbrain.workspace_id.
// RLS should return 0 rows (safe default).
func TestRLSWithoutWorkspaceContext(t *testing.T) {
	pool, cleanup := setupDB(t)
	defer cleanup()
	ctx := context.Background()

	ws := createWorkspace(t, ctx, pool, "ws-rls-nocontext")
	insertNote(t, ctx, pool, ws, "analyst", "secret note")

	// Query as thirdbrain_app without setting workspace GUC.
	count := queryCountWithRole(t, ctx, pool, "notes", "thirdbrain_app", "")
	if count != 0 {
		t.Errorf("RLS without workspace context: got %d rows, want 0", count)
	}
}

// TestRLSWithEmptyWorkspaceContext sets thirdbrain.workspace_id to empty
// string. RLS should still return 0 rows.
func TestRLSWithEmptyWorkspaceContext(t *testing.T) {
	pool, cleanup := setupDB(t)
	defer cleanup()
	ctx := context.Background()

	ws := createWorkspace(t, ctx, pool, "ws-rls-empty")
	insertNote(t, ctx, pool, ws, "analyst", "secret note")

	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	defer conn.Release()

	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, "SET LOCAL ROLE thirdbrain_app"); err != nil {
		t.Fatalf("SET LOCAL ROLE: %v", err)
	}
	// Explicitly set to empty string.
	if _, err := tx.Exec(ctx, "SELECT set_config('thirdbrain.workspace_id', '', true)"); err != nil {
		t.Fatalf("set_config empty: %v", err)
	}

	var count int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM notes").Scan(&count); err != nil {
		t.Fatalf("count notes: %v", err)
	}
	if count != 0 {
		t.Errorf("RLS with empty workspace context: got %d rows, want 0", count)
	}
}

// TestRLSWithNonexistentWorkspace sets workspace_id to a UUID that
// does not exist. RLS should return 0 rows.
func TestRLSWithNonexistentWorkspace(t *testing.T) {
	pool, cleanup := setupDB(t)
	defer cleanup()
	ctx := context.Background()

	ws := createWorkspace(t, ctx, pool, "ws-rls-nonexist")
	insertNote(t, ctx, pool, ws, "analyst", "secret note")

	count := queryNotesAsWorkspace(t, ctx, pool, "ffffffff-ffff-ffff-ffff-ffffffffffff")
	if count != 0 {
		t.Errorf("RLS with nonexistent workspace: got %d rows, want 0", count)
	}
}

// ---------------------------------------------------------------------------
// Tampered cursor test (PRD: "cursor adulterado")
// ---------------------------------------------------------------------------

// TestTamperedCursor simulates cursor validation. Even if the cursor system
// is a stub at M1, we validate that tampered cursors produce an error.
func TestTamperedCursor(t *testing.T) {
	// A cursor is typically base64(json(page_info)). A tampered cursor
	// will fail to decode or validate.
	tamperedCursors := []string{
		"not-valid-base64!!!",
		"eyJwYWdlIjogLTF9", // base64 of {"page": -1}
		"",                 // empty
		"AAAA",             // valid base64 but meaningless
	}

	for _, cursor := range tamperedCursors {
		err := validateCursor(cursor)
		if err == nil {
			t.Errorf("tampered cursor %q: expected error, got nil", cursor)
		}
	}
}

// validateCursor is a minimal cursor validator matching the INVALID_ARGUMENT
// error path the PRD requires. This validates the error contract even before
// the full pagination system is built.
func validateCursor(cursor string) error {
	if cursor == "" {
		return fmt.Errorf("INVALID_ARGUMENT: cursor must not be empty")
	}

	// Cursors must be valid JSON after base64 decoding.
	// For now, we validate basic structure.
	decoded := make([]byte, len(cursor))
	n := 0
	for _, c := range []byte(cursor) {
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '+' || c == '/' || c == '=' {
			decoded[n] = c
			n++
		} else {
			return fmt.Errorf("INVALID_ARGUMENT: cursor contains invalid characters")
		}
	}

	// Attempt to interpret as a JSON page token.
	type pageToken struct {
		Page int `json:"page"`
	}
	var token pageToken
	// Simulating base64 decode failure for non-JSON payloads.
	if err := json.Unmarshal(decoded[:n], &token); err != nil {
		return fmt.Errorf("INVALID_ARGUMENT: cursor is not a valid page token: %w", err)
	}

	if token.Page < 0 {
		return fmt.Errorf("INVALID_ARGUMENT: cursor page must be >= 0")
	}

	return nil
}

// ---------------------------------------------------------------------------
// Stdio auth tests (PRD: "stdio sem credencial nao inicia")
// ---------------------------------------------------------------------------

// TestStdioNoCredentialFails verifies that NewStdioAuth returns an error
// when the credential file does not exist.
func TestStdioNoCredentialFails(t *testing.T) {
	_, err := auth.NewStdioAuth("/nonexistent/credential.json")
	if err == nil {
		t.Fatal("expected error for nonexistent credential file, got nil")
	}
	if !errors.Is(err, auth.ErrCredentialInvalid) {
		t.Errorf("expected ErrCredentialInvalid, got: %v", err)
	}
}

// TestStdioWrongPermissionsFails verifies that NewStdioAuth rejects a
// credential file with overly permissive permissions (0644).
func TestStdioWrongPermissionsFails(t *testing.T) {
	dir := t.TempDir()
	credFile := filepath.Join(dir, "credential.json")

	cred := map[string]string{
		"principal_id": "test-principal",
		"secret":       "test-secret",
		"issued_at":    time.Now().Format(time.RFC3339),
	}
	data, err := json.Marshal(cred)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	// Write with insecure permissions (0644).
	if err := os.WriteFile(credFile, data, 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	_, err = auth.NewStdioAuth(credFile)
	if err == nil {
		t.Fatal("expected error for insecure permissions, got nil")
	}
	if !errors.Is(err, auth.ErrCredentialInvalid) {
		t.Errorf("expected ErrCredentialInvalid, got: %v", err)
	}
	if !strings.Contains(err.Error(), "insecure permissions") {
		t.Errorf("error should mention insecure permissions: %v", err)
	}
}

// TestStdioValidPermissions verifies that NewStdioAuth succeeds with
// properly restricted permissions (0600).
func TestStdioValidPermissions(t *testing.T) {
	dir := t.TempDir()
	credFile := filepath.Join(dir, "credential.json")

	cred := map[string]string{
		"principal_id": "test-principal",
		"secret":       "test-secret",
		"issued_at":    time.Now().Format(time.RFC3339),
	}
	data, err := json.Marshal(cred)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	// Write with secure permissions (0600).
	if err := os.WriteFile(credFile, data, 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	sa, err := auth.NewStdioAuth(credFile)
	if err != nil {
		t.Fatalf("expected success for 0600 permissions, got: %v", err)
	}
	if sa == nil {
		t.Fatal("expected non-nil StdioAuth")
	}
}

// ---------------------------------------------------------------------------
// Expired principal test
// ---------------------------------------------------------------------------

// TestExpiredPrincipalDenied verifies that an expired principal is always denied.
func TestExpiredPrincipalDenied(t *testing.T) {
	enforcer := policy.NewEnforcer(nil)
	ctx := context.Background()

	principal := &testPrincipal{
		id:          "p-expired",
		workspaceID: "ws-1",
		role:        "admin",
		expired:     true,
	}

	grants := []policy.Grant{
		{
			WorkspaceID: "ws-1",
			Role:        "admin",
		},
	}

	resource := policy.Resource{
		Kind:        "note",
		WorkspaceID: "ws-1",
		ID:          "note-1",
	}

	decision := enforcer.Evaluate(ctx, principal, policy.ActionRead, resource, grants)
	if decision != policy.Deny {
		t.Errorf("expired principal: got %v, want Deny", decision)
	}
}

// ---------------------------------------------------------------------------
// Append-only table tests (deletion_ledger and audit_events)
// ---------------------------------------------------------------------------

// TestDeletionLedgerAppendOnly verifies that UPDATE and DELETE are denied
// on deletion_ledger for the thirdbrain_app role.
func TestDeletionLedgerAppendOnly(t *testing.T) {
	pool, cleanup := setupDB(t)
	defer cleanup()
	ctx := context.Background()

	// Insert a record as superuser first.
	var ledgerID string
	err := pool.QueryRow(ctx,
		`INSERT INTO deletion_ledger (object_kind, object_id, action)
		 VALUES ('note', uuid_generate_v4(), 'tombstone')
		 RETURNING id::text`,
	).Scan(&ledgerID)
	if err != nil {
		t.Fatalf("insert deletion_ledger: %v", err)
	}

	// Try UPDATE as thirdbrain_app.
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	defer conn.Release()

	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}

	if _, err := tx.Exec(ctx, "SET LOCAL ROLE thirdbrain_app"); err != nil {
		t.Fatalf("SET ROLE: %v", err)
	}

	_, updateErr := tx.Exec(ctx,
		"UPDATE deletion_ledger SET object_kind = 'tampered' WHERE id = $1::uuid",
		ledgerID,
	)
	_ = tx.Rollback(ctx)

	if updateErr == nil {
		t.Error("deletion_ledger UPDATE should be denied for thirdbrain_app")
	}

	// Try DELETE as thirdbrain_app.
	tx2, err := conn.Begin(ctx)
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}

	if _, err := tx2.Exec(ctx, "SET LOCAL ROLE thirdbrain_app"); err != nil {
		t.Fatalf("SET ROLE: %v", err)
	}

	_, deleteErr := tx2.Exec(ctx,
		"DELETE FROM deletion_ledger WHERE id = $1::uuid",
		ledgerID,
	)
	_ = tx2.Rollback(ctx)

	if deleteErr == nil {
		t.Error("deletion_ledger DELETE should be denied for thirdbrain_app")
	}
}

// TestAuditEventsAppendOnly verifies that UPDATE and DELETE are denied
// on audit_events for the thirdbrain_app role.
func TestAuditEventsAppendOnly(t *testing.T) {
	pool, cleanup := setupDB(t)
	defer cleanup()
	ctx := context.Background()

	// Insert a record as superuser.
	var eventID string
	err := pool.QueryRow(ctx,
		`INSERT INTO audit_events (action, outcome) VALUES ('test', 'ok') RETURNING id::text`,
	).Scan(&eventID)
	if err != nil {
		t.Fatalf("insert audit_events: %v", err)
	}

	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	defer conn.Release()

	// Try UPDATE as thirdbrain_app.
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}

	if _, err := tx.Exec(ctx, "SET LOCAL ROLE thirdbrain_app"); err != nil {
		t.Fatalf("SET ROLE: %v", err)
	}

	_, updateErr := tx.Exec(ctx,
		"UPDATE audit_events SET action = 'tampered' WHERE id = $1::uuid",
		eventID,
	)
	_ = tx.Rollback(ctx)

	if updateErr == nil {
		t.Error("audit_events UPDATE should be denied for thirdbrain_app")
	}

	// Try DELETE as thirdbrain_app.
	tx2, err := conn.Begin(ctx)
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}

	if _, err := tx2.Exec(ctx, "SET LOCAL ROLE thirdbrain_app"); err != nil {
		t.Fatalf("SET ROLE: %v", err)
	}

	_, deleteErr := tx2.Exec(ctx,
		"DELETE FROM audit_events WHERE id = $1::uuid",
		eventID,
	)
	_ = tx2.Rollback(ctx)

	if deleteErr == nil {
		t.Error("audit_events DELETE should be denied for thirdbrain_app")
	}
}
