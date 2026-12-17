package memory

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func setupNoteStore(t *testing.T) (*NoteStore, *pgxpool.Pool) {
	t.Helper()
	dsn := "postgres://localhost:5432/thirdbrain_test?sslmode=disable"
	ctx := context.Background()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skipf("skipping integration test: cannot connect to postgres: %v", err)
	}
	t.Cleanup(func() { pool.Close() })

	if err := pool.Ping(ctx); err != nil {
		t.Skipf("skipping integration test: cannot ping postgres: %v", err)
	}

	return NewNoteStore(pool), pool
}

func createTestWorkspace(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	ctx := context.Background()
	var id string
	err := pool.QueryRow(ctx,
		`INSERT INTO workspaces (slug, classification) VALUES ('test-ws-'||gen_random_uuid(), 'internal') RETURNING id`,
	).Scan(&id)
	if err != nil {
		t.Fatalf("create test workspace: %v", err)
	}
	return id
}

func TestSaveNote_HumanNote(t *testing.T) {
	store, pool := setupNoteStore(t)
	ctx := context.Background()
	wsID := createTestWorkspace(t, pool)

	note, err := store.SaveNote(ctx, "principal-1", "human", SaveNoteRequest{
		WorkspaceID:    wsID,
		Body:           "Test human note",
		IdempotencyKey: "human-key-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if note.ID == "" {
		t.Fatal("expected non-empty note ID")
	}
	if note.AuthorKind != "human" {
		t.Errorf("expected author_kind=human, got %s", note.AuthorKind)
	}
	if note.ReviewStatus != "reviewed" {
		t.Errorf("expected review_status=reviewed, got %s", note.ReviewStatus)
	}
	if note.TrustTier != "human_verified" {
		t.Errorf("expected trust_tier=human_verified, got %s", note.TrustTier)
	}
	if note.State != "active" {
		t.Errorf("expected state=active, got %s", note.State)
	}
}

func TestSaveNote_AgentNote(t *testing.T) {
	store, pool := setupNoteStore(t)
	ctx := context.Background()
	wsID := createTestWorkspace(t, pool)

	note, err := store.SaveNote(ctx, "agent-principal-1", "agent", SaveNoteRequest{
		WorkspaceID:    wsID,
		Body:           "Test agent note",
		IdempotencyKey: "agent-key-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if note.AuthorKind != "agent" {
		t.Errorf("expected author_kind=agent, got %s", note.AuthorKind)
	}
	if note.ReviewStatus != "unreviewed" {
		t.Errorf("expected review_status=unreviewed, got %s", note.ReviewStatus)
	}
	if note.TrustTier != "agent_unreviewed" {
		t.Errorf("expected trust_tier=agent_unreviewed, got %s", note.TrustTier)
	}
}

func TestSaveNote_ProducerNote(t *testing.T) {
	store, pool := setupNoteStore(t)
	ctx := context.Background()
	wsID := createTestWorkspace(t, pool)

	note, err := store.SaveNote(ctx, "producer-principal-1", "producer", SaveNoteRequest{
		WorkspaceID:    wsID,
		Body:           "Test producer note",
		IdempotencyKey: "producer-key-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if note.AuthorKind != "producer" {
		t.Errorf("expected author_kind=producer, got %s", note.AuthorKind)
	}
	if note.ReviewStatus != "reviewed" {
		t.Errorf("expected review_status=reviewed for producer, got %s", note.ReviewStatus)
	}
}

func TestSaveNote_IdempotencySameDigest(t *testing.T) {
	store, pool := setupNoteStore(t)
	ctx := context.Background()
	wsID := createTestWorkspace(t, pool)

	req := SaveNoteRequest{
		WorkspaceID:    wsID,
		Body:           "Idempotent note body",
		IdempotencyKey: "idemp-same-1",
	}

	note1, err := store.SaveNote(ctx, "principal-1", "human", req)
	if err != nil {
		t.Fatalf("first save: %v", err)
	}

	note2, err := store.SaveNote(ctx, "principal-1", "human", req)
	if err != nil {
		t.Fatalf("second save (same key+digest): %v", err)
	}

	if note1.ID != note2.ID {
		t.Errorf("expected same note ID on idempotent retry, got %s vs %s", note1.ID, note2.ID)
	}
}

func TestSaveNote_IdempotencyConflict(t *testing.T) {
	store, pool := setupNoteStore(t)
	ctx := context.Background()
	wsID := createTestWorkspace(t, pool)

	_, err := store.SaveNote(ctx, "principal-1", "human", SaveNoteRequest{
		WorkspaceID:    wsID,
		Body:           "Original body",
		IdempotencyKey: "idemp-conflict-1",
	})
	if err != nil {
		t.Fatalf("first save: %v", err)
	}

	_, err = store.SaveNote(ctx, "principal-1", "human", SaveNoteRequest{
		WorkspaceID:    wsID,
		Body:           "Different body",
		IdempotencyKey: "idemp-conflict-1",
	})
	if err == nil {
		t.Fatal("expected conflict error on same key with different digest")
	}
	if err != ErrIdempotencyConflict {
		t.Errorf("expected ErrIdempotencyConflict, got %v", err)
	}
}

func TestGetNote(t *testing.T) {
	store, pool := setupNoteStore(t)
	ctx := context.Background()
	wsID := createTestWorkspace(t, pool)

	created, err := store.SaveNote(ctx, "principal-1", "human", SaveNoteRequest{
		WorkspaceID:    wsID,
		Body:           "Note to fetch",
		IdempotencyKey: "get-key-1",
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}

	fetched, err := store.GetNote(ctx, created.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if fetched.ID != created.ID {
		t.Errorf("expected ID %s, got %s", created.ID, fetched.ID)
	}
	if fetched.Body != "Note to fetch" {
		t.Errorf("expected body 'Note to fetch', got %q", fetched.Body)
	}
}

func TestGetNote_NotFound(t *testing.T) {
	store, _ := setupNoteStore(t)
	ctx := context.Background()

	_, err := store.GetNote(ctx, "00000000-0000-0000-0000-000000000000")
	if err != ErrNoteNotFound {
		t.Errorf("expected ErrNoteNotFound, got %v", err)
	}
}

func TestTombstoneNote(t *testing.T) {
	store, pool := setupNoteStore(t)
	ctx := context.Background()
	wsID := createTestWorkspace(t, pool)

	note, err := store.SaveNote(ctx, "principal-1", "human", SaveNoteRequest{
		WorkspaceID:    wsID,
		Body:           "Note to tombstone",
		IdempotencyKey: "tomb-key-1",
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}

	err = store.TombstoneNote(ctx, "actor-1", note.ID)
	if err != nil {
		t.Fatalf("tombstone: %v", err)
	}

	fetched, err := store.GetNote(ctx, note.ID)
	if err != nil {
		t.Fatalf("get after tombstone: %v", err)
	}
	if fetched.State != "tombstoned" {
		t.Errorf("expected state=tombstoned, got %s", fetched.State)
	}
	if fetched.DeletedAt == nil {
		t.Error("expected deleted_at to be set")
	}

	// Verify deletion ledger entry
	var ledgerCount int
	err = pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM deletion_ledger WHERE object_kind = 'note' AND object_id = $1`,
		note.ID,
	).Scan(&ledgerCount)
	if err != nil {
		t.Fatalf("check ledger: %v", err)
	}
	if ledgerCount != 1 {
		t.Errorf("expected 1 ledger entry, got %d", ledgerCount)
	}
}

func TestTombstoneNote_AlreadyTombstoned(t *testing.T) {
	store, pool := setupNoteStore(t)
	ctx := context.Background()
	wsID := createTestWorkspace(t, pool)

	note, err := store.SaveNote(ctx, "principal-1", "human", SaveNoteRequest{
		WorkspaceID:    wsID,
		Body:           "Double tombstone",
		IdempotencyKey: "tomb-double-1",
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}

	err = store.TombstoneNote(ctx, "actor-1", note.ID)
	if err != nil {
		t.Fatalf("first tombstone: %v", err)
	}

	err = store.TombstoneNote(ctx, "actor-1", note.ID)
	if err != ErrNoteTombstoned {
		t.Errorf("expected ErrNoteTombstoned, got %v", err)
	}
}

func TestReviewNote(t *testing.T) {
	store, pool := setupNoteStore(t)
	ctx := context.Background()
	wsID := createTestWorkspace(t, pool)

	note, err := store.SaveNote(ctx, "agent-1", "agent", SaveNoteRequest{
		WorkspaceID:    wsID,
		Body:           "Agent note to review",
		IdempotencyKey: "review-key-1",
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if note.ReviewStatus != "unreviewed" {
		t.Fatalf("expected initial unreviewed, got %s", note.ReviewStatus)
	}

	err = store.ReviewNote(ctx, note.ID, "reviewed")
	if err != nil {
		t.Fatalf("review: %v", err)
	}

	fetched, err := store.GetNote(ctx, note.ID)
	if err != nil {
		t.Fatalf("get after review: %v", err)
	}
	if fetched.ReviewStatus != "reviewed" {
		t.Errorf("expected reviewed, got %s", fetched.ReviewStatus)
	}
	if fetched.TrustTier != "human_verified" {
		t.Errorf("expected human_verified, got %s", fetched.TrustTier)
	}
}

func TestReviewNote_InvalidStatus(t *testing.T) {
	store, pool := setupNoteStore(t)
	ctx := context.Background()
	wsID := createTestWorkspace(t, pool)

	note, err := store.SaveNote(ctx, "agent-1", "agent", SaveNoteRequest{
		WorkspaceID:    wsID,
		Body:           "Agent note bad review",
		IdempotencyKey: "review-bad-1",
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}

	err = store.ReviewNote(ctx, note.ID, "approved")
	if err != ErrInvalidReviewStatus {
		t.Errorf("expected ErrInvalidReviewStatus, got %v", err)
	}
}

func TestListNotes_ExcludeUnreviewed(t *testing.T) {
	store, pool := setupNoteStore(t)
	ctx := context.Background()
	wsID := createTestWorkspace(t, pool)

	// Create human note (reviewed)
	_, err := store.SaveNote(ctx, "principal-1", "human", SaveNoteRequest{
		WorkspaceID:    wsID,
		Body:           "Human note visible",
		IdempotencyKey: "list-human-1",
	})
	if err != nil {
		t.Fatalf("save human: %v", err)
	}

	// Create agent note (unreviewed)
	_, err = store.SaveNote(ctx, "agent-1", "agent", SaveNoteRequest{
		WorkspaceID:    wsID,
		Body:           "Agent note hidden",
		IdempotencyKey: "list-agent-1",
	})
	if err != nil {
		t.Fatalf("save agent: %v", err)
	}

	// Without unreviewed: should only see human note
	notes, _, err := store.ListNotes(ctx, wsID, false, 20, "")
	if err != nil {
		t.Fatalf("list excluding unreviewed: %v", err)
	}
	if len(notes) != 1 {
		t.Errorf("expected 1 note (excluding unreviewed), got %d", len(notes))
	}
	if len(notes) > 0 && notes[0].AuthorKind != "human" {
		t.Errorf("expected human note, got %s", notes[0].AuthorKind)
	}

	// With unreviewed: should see both
	allNotes, _, err := store.ListNotes(ctx, wsID, true, 20, "")
	if err != nil {
		t.Fatalf("list including unreviewed: %v", err)
	}
	if len(allNotes) != 2 {
		t.Errorf("expected 2 notes (including unreviewed), got %d", len(allNotes))
	}
}

func TestListNotes_Pagination(t *testing.T) {
	store, pool := setupNoteStore(t)
	ctx := context.Background()
	wsID := createTestWorkspace(t, pool)

	// Create 3 notes
	for i := 0; i < 3; i++ {
		_, err := store.SaveNote(ctx, "principal-1", "human", SaveNoteRequest{
			WorkspaceID:    wsID,
			Body:           "Paginated note",
			IdempotencyKey: "page-key-" + string(rune('a'+i)),
		})
		if err != nil {
			t.Fatalf("save %d: %v", i, err)
		}
	}

	// First page of 2
	page1, cursor, err := store.ListNotes(ctx, wsID, true, 2, "")
	if err != nil {
		t.Fatalf("page 1: %v", err)
	}
	if len(page1) != 2 {
		t.Errorf("expected 2 notes on page 1, got %d", len(page1))
	}
	if cursor == "" {
		t.Error("expected non-empty cursor for next page")
	}

	// Second page
	page2, cursor2, err := store.ListNotes(ctx, wsID, true, 2, cursor)
	if err != nil {
		t.Fatalf("page 2: %v", err)
	}
	if len(page2) != 1 {
		t.Errorf("expected 1 note on page 2, got %d", len(page2))
	}
	if cursor2 != "" {
		t.Errorf("expected empty cursor on last page, got %s", cursor2)
	}
}

func TestListNotes_TombstonedExcluded(t *testing.T) {
	store, pool := setupNoteStore(t)
	ctx := context.Background()
	wsID := createTestWorkspace(t, pool)

	note, err := store.SaveNote(ctx, "principal-1", "human", SaveNoteRequest{
		WorkspaceID:    wsID,
		Body:           "Will be tombstoned",
		IdempotencyKey: "tomb-list-1",
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}

	err = store.TombstoneNote(ctx, "actor-1", note.ID)
	if err != nil {
		t.Fatalf("tombstone: %v", err)
	}

	notes, _, err := store.ListNotes(ctx, wsID, true, 20, "")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(notes) != 0 {
		t.Errorf("expected 0 notes after tombstone, got %d", len(notes))
	}
}
