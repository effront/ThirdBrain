package memory

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const idempotencyTTL = 24 * time.Hour

type Note struct {
	ID           string
	WorkspaceID  string
	EngagementID *string
	Author       string
	AuthorKind   string // human | agent | producer
	Body         string
	Revision     int
	ReviewStatus string // unreviewed | reviewed
	TrustTier    string // human_verified | agent_unreviewed
	State        string // active | tombstoned
	CreatedAt    time.Time
	UpdatedAt    *time.Time
	DeletedAt    *time.Time
}

type SaveNoteRequest struct {
	WorkspaceID    string
	EngagementID   *string
	Body           string
	IdempotencyKey string
}

type NoteStore struct {
	pool *pgxpool.Pool
}

func NewNoteStore(pool *pgxpool.Pool) *NoteStore {
	return &NoteStore{pool: pool}
}

// SaveNote creates a note with server-derived author_kind and trust tier.
// Idempotency: same key+digest returns previous note; same key+different digest returns CONFLICT.
func (s *NoteStore) SaveNote(ctx context.Context, principalID, principalKind string, req SaveNoteRequest) (Note, error) {
	bodyDigest := fmt.Sprintf("%x", sha256.Sum256([]byte(req.Body)))

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Note{}, fmt.Errorf("memory: begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	existing, err := CheckOrCreate(ctx, tx,
		principalID, req.WorkspaceID, "save_note",
		req.IdempotencyKey, bodyDigest, "",
		idempotencyTTL,
	)
	if err != nil {
		return Note{}, err
	}
	if existing != nil {
		note, fetchErr := getNoteByID(ctx, tx, existing.ResultRef)
		if fetchErr != nil {
			return Note{}, fetchErr
		}
		if commitErr := tx.Commit(ctx); commitErr != nil {
			return Note{}, fmt.Errorf("memory: commit: %w", commitErr)
		}
		return note, nil
	}

	authorKind := principalKind
	reviewStatus := "reviewed"
	trustTier := "human_verified"
	if authorKind == "agent" {
		reviewStatus = "unreviewed"
		trustTier = "agent_unreviewed"
	}

	var note Note
	err = tx.QueryRow(ctx,
		`INSERT INTO notes (workspace_id, engagement_id, author, author_kind,
		                     body, revision, review_status, trust_tier, state)
		 VALUES ($1, $2, $3, $4, $5, 1, $6, $7, 'active')
		 RETURNING id, workspace_id, engagement_id, author, author_kind,
		           body, revision, review_status, trust_tier, state,
		           created_at, updated_at, deleted_at`,
		req.WorkspaceID, req.EngagementID, principalID, authorKind,
		req.Body, reviewStatus, trustTier,
	).Scan(
		&note.ID, &note.WorkspaceID, &note.EngagementID, &note.Author,
		&note.AuthorKind, &note.Body, &note.Revision, &note.ReviewStatus,
		&note.TrustTier, &note.State, &note.CreatedAt, &note.UpdatedAt,
		&note.DeletedAt,
	)
	if err != nil {
		return Note{}, fmt.Errorf("memory: insert note: %w", err)
	}

	// Update the idempotency key with the note ID now that we have it
	_, updateErr := tx.Exec(ctx,
		`UPDATE idempotency_keys
		 SET result_ref = $1
		 WHERE principal_id = $2 AND workspace_id = $3 AND operation = $4 AND key = $5`,
		note.ID, principalID, req.WorkspaceID, "save_note", req.IdempotencyKey,
	)
	if updateErr != nil {
		return Note{}, fmt.Errorf("memory: update idempotency ref: %w", updateErr)
	}

	if err := tx.Commit(ctx); err != nil {
		return Note{}, fmt.Errorf("memory: commit: %w", err)
	}
	return note, nil
}

// GetNote fetches a note by ID.
func (s *NoteStore) GetNote(ctx context.Context, noteID string) (Note, error) {
	return getNoteByIDFromPool(ctx, s.pool, noteID)
}

// ListNotes returns paginated notes for a workspace.
// When includeUnreviewed is false, agent notes with review_status=unreviewed are excluded.
func (s *NoteStore) ListNotes(ctx context.Context, workspaceID string, includeUnreviewed bool, limit int, cursor string) ([]Note, string, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	args := []any{workspaceID}
	whereExtra := ""
	if !includeUnreviewed {
		whereExtra = " AND NOT (author_kind = 'agent' AND review_status = 'unreviewed')"
	}

	cursorClause := ""
	if cursor != "" {
		args = append(args, cursor)
		cursorClause = fmt.Sprintf(" AND id < $%d", len(args))
	}

	args = append(args, limit+1)
	limitRef := fmt.Sprintf("$%d", len(args))

	query := fmt.Sprintf(
		`SELECT id, workspace_id, engagement_id, author, author_kind,
		        body, revision, review_status, trust_tier, state,
		        created_at, updated_at, deleted_at
		 FROM notes
		 WHERE workspace_id = $1 AND state = 'active'%s%s
		 ORDER BY created_at DESC, id DESC
		 LIMIT %s`,
		whereExtra, cursorClause, limitRef,
	)

	// codacy:ignore - dynamic SQL builds only $N placeholders, user values via args
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, "", fmt.Errorf("memory: list notes: %w", err)
	}
	defer rows.Close()

	var notes []Note
	for rows.Next() {
		var n Note
		if scanErr := rows.Scan(
			&n.ID, &n.WorkspaceID, &n.EngagementID, &n.Author,
			&n.AuthorKind, &n.Body, &n.Revision, &n.ReviewStatus,
			&n.TrustTier, &n.State, &n.CreatedAt, &n.UpdatedAt,
			&n.DeletedAt,
		); scanErr != nil {
			return nil, "", fmt.Errorf("memory: scan note: %w", scanErr)
		}
		notes = append(notes, n)
	}
	if err := rows.Err(); err != nil {
		return nil, "", fmt.Errorf("memory: notes rows: %w", err)
	}

	var nextCursor string
	if len(notes) > limit {
		nextCursor = notes[limit-1].ID
		notes = notes[:limit]
	}
	return notes, nextCursor, nil
}

// TombstoneNote soft-deletes a note and records the action in the deletion ledger.
func (s *NoteStore) TombstoneNote(ctx context.Context, actorID, noteID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("memory: begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	var state string
	var workspaceID string
	err = tx.QueryRow(ctx,
		`SELECT state, workspace_id FROM notes WHERE id = $1 FOR UPDATE`, noteID,
	).Scan(&state, &workspaceID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNoteNotFound
	}
	if err != nil {
		return fmt.Errorf("memory: lock note: %w", err)
	}
	if state == "tombstoned" {
		return ErrNoteTombstoned
	}

	now := time.Now()
	_, err = tx.Exec(ctx,
		`UPDATE notes SET state = 'tombstoned', deleted_at = $1, updated_at = $1 WHERE id = $2`,
		now, noteID,
	)
	if err != nil {
		return fmt.Errorf("memory: tombstone note: %w", err)
	}

	_, err = tx.Exec(ctx,
		`INSERT INTO deletion_ledger (object_kind, object_id, workspace_id, action, actor_id, effective_at)
		 VALUES ('note', $1, $2, 'tombstone', $3, $4)`,
		noteID, workspaceID, actorID, now,
	)
	if err != nil {
		return fmt.Errorf("memory: record deletion: %w", err)
	}

	return tx.Commit(ctx)
}

// ReviewNote updates the review status of a note (CLI-only operation).
func (s *NoteStore) ReviewNote(ctx context.Context, noteID, newStatus string) error {
	if newStatus != "reviewed" && newStatus != "unreviewed" {
		return ErrInvalidReviewStatus
	}

	trustTier := "human_verified"
	if newStatus == "unreviewed" {
		trustTier = "agent_unreviewed"
	}

	now := time.Now()
	tag, err := s.pool.Exec(ctx,
		`UPDATE notes
		 SET review_status = $1, trust_tier = $2, updated_at = $3
		 WHERE id = $4 AND state = 'active'`,
		newStatus, trustTier, now, noteID,
	)
	if err != nil {
		return fmt.Errorf("memory: review note: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNoteNotFound
	}
	return nil
}

func getNoteByID(ctx context.Context, tx pgx.Tx, noteID string) (Note, error) {
	var n Note
	// codacy:ignore - static SQL with $1 parameter, no dynamic building
	err := tx.QueryRow(ctx,
		`SELECT id, workspace_id, engagement_id, author, author_kind,
		        body, revision, review_status, trust_tier, state,
		        created_at, updated_at, deleted_at
		 FROM notes WHERE id = $1`,
		noteID,
	).Scan(
		&n.ID, &n.WorkspaceID, &n.EngagementID, &n.Author,
		&n.AuthorKind, &n.Body, &n.Revision, &n.ReviewStatus,
		&n.TrustTier, &n.State, &n.CreatedAt, &n.UpdatedAt,
		&n.DeletedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Note{}, ErrNoteNotFound
	}
	if err != nil {
		return Note{}, fmt.Errorf("memory: get note: %w", err)
	}
	return n, nil
}

func getNoteByIDFromPool(ctx context.Context, pool *pgxpool.Pool, noteID string) (Note, error) {
	var n Note
	err := pool.QueryRow(ctx,
		`SELECT id, workspace_id, engagement_id, author, author_kind,
		        body, revision, review_status, trust_tier, state,
		        created_at, updated_at, deleted_at
		 FROM notes WHERE id = $1`,
		noteID,
	).Scan(
		&n.ID, &n.WorkspaceID, &n.EngagementID, &n.Author,
		&n.AuthorKind, &n.Body, &n.Revision, &n.ReviewStatus,
		&n.TrustTier, &n.State, &n.CreatedAt, &n.UpdatedAt,
		&n.DeletedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Note{}, ErrNoteNotFound
	}
	if err != nil {
		return Note{}, fmt.Errorf("memory: get note: %w", err)
	}
	return n, nil
}
