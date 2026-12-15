package integration

import (
	"context"
	"testing"

	"github.com/effront/ThirdBrain/internal/storage/postgres"
)

// TestWorkspaceIsolation validates PRD exit criterion: "Dois workspaces
// isolados" - two workspaces with data, complete isolation verified via RLS.
func TestWorkspaceIsolation(t *testing.T) {
	pool, cleanup := setupDB(t)
	defer cleanup()
	ctx := context.Background()

	alpha := createWorkspace(t, ctx, pool, "ws-alpha")
	beta := createWorkspace(t, ctx, pool, "ws-beta")

	// Insert 5 notes in Alpha, 3 in Beta.
	for i := 0; i < 5; i++ {
		insertNote(t, ctx, pool, alpha, "analyst-a", "alpha note")
	}
	for i := 0; i < 3; i++ {
		insertNote(t, ctx, pool, beta, "analyst-b", "beta note")
	}

	// Alpha sees only its 5 notes.
	if got := queryNotesAsWorkspace(t, ctx, pool, alpha); got != 5 {
		t.Errorf("Alpha notes: got %d, want 5", got)
	}

	// Beta sees only its 3 notes.
	if got := queryNotesAsWorkspace(t, ctx, pool, beta); got != 3 {
		t.Errorf("Beta notes: got %d, want 3", got)
	}

	// Nonexistent workspace sees 0 notes.
	if got := queryNotesAsWorkspace(t, ctx, pool, "00000000-0000-0000-0000-ffffffffffff"); got != 0 {
		t.Errorf("Nonexistent workspace notes: got %d, want 0", got)
	}
}

// TestWorkspaceIsolationObservations tests RLS isolation on the observations table.
func TestWorkspaceIsolationObservations(t *testing.T) {
	pool, cleanup := setupDB(t)
	defer cleanup()
	ctx := context.Background()

	alpha := createWorkspace(t, ctx, pool, "ws-alpha-obs")
	beta := createWorkspace(t, ctx, pool, "ws-beta-obs")

	for i := 0; i < 4; i++ {
		insertObservation(t, ctx, pool, alpha, "nmap", "finding-alpha-"+string(rune('0'+i)))
	}
	for i := 0; i < 2; i++ {
		insertObservation(t, ctx, pool, beta, "nmap", "finding-beta-"+string(rune('0'+i)))
	}

	if got := queryObservationsAsWorkspace(t, ctx, pool, alpha); got != 4 {
		t.Errorf("Alpha observations: got %d, want 4", got)
	}
	if got := queryObservationsAsWorkspace(t, ctx, pool, beta); got != 2 {
		t.Errorf("Beta observations: got %d, want 2", got)
	}
	if got := queryObservationsAsWorkspace(t, ctx, pool, "00000000-0000-0000-0000-ffffffffffff"); got != 0 {
		t.Errorf("Nonexistent workspace observations: got %d, want 0", got)
	}
}

// TestWorkspaceIsolationFindings tests RLS isolation on the findings table.
func TestWorkspaceIsolationFindings(t *testing.T) {
	pool, cleanup := setupDB(t)
	defer cleanup()
	ctx := context.Background()

	alpha := createWorkspace(t, ctx, pool, "ws-alpha-find")
	beta := createWorkspace(t, ctx, pool, "ws-beta-find")

	insertFinding(t, ctx, pool, alpha, "SQLi in login form")
	insertFinding(t, ctx, pool, alpha, "XSS in search")
	insertFinding(t, ctx, pool, alpha, "IDOR in /api/users")

	if got := queryFindingsAsWorkspace(t, ctx, pool, alpha); got != 3 {
		t.Errorf("Alpha findings: got %d, want 3", got)
	}
	if got := queryFindingsAsWorkspace(t, ctx, pool, beta); got != 0 {
		t.Errorf("Beta findings: got %d, want 0 (should see nothing from Alpha)", got)
	}
}

// TestWorkspaceIsolationEvidence tests RLS isolation on the evidence table.
func TestWorkspaceIsolationEvidence(t *testing.T) {
	pool, cleanup := setupDB(t)
	defer cleanup()
	ctx := context.Background()

	alpha := createWorkspace(t, ctx, pool, "ws-alpha-evi")
	beta := createWorkspace(t, ctx, pool, "ws-beta-evi")

	insertEvidence(t, ctx, pool, alpha, "burp")
	insertEvidence(t, ctx, pool, alpha, "nuclei")

	if got := queryEvidenceAsWorkspace(t, ctx, pool, alpha); got != 2 {
		t.Errorf("Alpha evidence: got %d, want 2", got)
	}
	if got := queryEvidenceAsWorkspace(t, ctx, pool, beta); got != 0 {
		t.Errorf("Beta evidence: got %d, want 0 (should see nothing from Alpha)", got)
	}
}

// TestWorkspaceIsolationPrivateChunks tests RLS isolation on private_chunks.
func TestWorkspaceIsolationPrivateChunks(t *testing.T) {
	pool, cleanup := setupDB(t)
	defer cleanup()
	ctx := context.Background()

	alpha := createWorkspace(t, ctx, pool, "ws-alpha-pc")
	beta := createWorkspace(t, ctx, pool, "ws-beta-pc")

	insertPrivateChunk(t, ctx, pool, alpha, 1)
	insertPrivateChunk(t, ctx, pool, alpha, 2)

	if got := queryPrivateChunksAsWorkspace(t, ctx, pool, alpha); got != 2 {
		t.Errorf("Alpha private_chunks: got %d, want 2", got)
	}
	if got := queryPrivateChunksAsWorkspace(t, ctx, pool, beta); got != 0 {
		t.Errorf("Beta private_chunks: got %d, want 0 (should see nothing from Alpha)", got)
	}
}

// TestWorkspaceIsolationCrossInsert verifies that inserting a note while
// SET LOCAL to workspace Alpha with workspace_id of Beta is either blocked
// by RLS or invisible when querying as Alpha.
func TestWorkspaceIsolationCrossInsert(t *testing.T) {
	pool, cleanup := setupDB(t)
	defer cleanup()
	ctx := context.Background()

	alpha := createWorkspace(t, ctx, pool, "ws-alpha-cross")
	beta := createWorkspace(t, ctx, pool, "ws-beta-cross")

	// Set context to Alpha, try to insert a note with Beta's workspace_id.
	tx, err := postgres.WithWorkspace(ctx, pool, alpha)
	if err != nil {
		t.Fatalf("WithWorkspace(alpha): %v", err)
	}

	// The INSERT should either fail (RLS policy violation) or the note
	// should be invisible to Alpha because it belongs to Beta.
	_, insertErr := tx.Exec(ctx,
		`INSERT INTO notes (workspace_id, author, author_kind, body)
		 VALUES ($1::uuid, 'attacker', 'human', 'cross-workspace note')`,
		beta,
	)
	if insertErr != nil {
		// RLS blocked the insert - this is the expected secure behavior.
		_ = tx.Rollback(ctx)
		t.Logf("Cross-workspace insert correctly blocked by RLS: %v", insertErr)
		return
	}
	_ = tx.Commit(ctx)

	// If the insert succeeded, the note must NOT be visible from Alpha.
	alphaNotes := queryNotesAsWorkspace(t, ctx, pool, alpha)
	if alphaNotes != 0 {
		t.Errorf("Alpha sees %d notes after cross-insert, want 0", alphaNotes)
	}

	// The note should be visible from Beta (it has Beta's workspace_id).
	betaNotes := queryNotesAsWorkspace(t, ctx, pool, beta)
	if betaNotes != 1 {
		t.Logf("Beta sees %d notes after cross-insert (expected 1 if insert succeeded)", betaNotes)
	}
}
