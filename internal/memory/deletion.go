package memory

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DeletionEntry represents a row in the append-only deletion_ledger.
type DeletionEntry struct {
	ID          string
	ObjectKind  string // note, observation, finding, evidence, grant, key
	ObjectID    string
	WorkspaceID *string
	Action      string // tombstone, purge, grant_revoked, key_destroyed
	EffectiveAt time.Time
	ActorID     *string
	Sequence    int64
	CreatedAt   time.Time
}

// DeletionFilters controls which ledger entries are returned.
type DeletionFilters struct {
	ObjectKind *string
	Action     *string
	After      *time.Time
}

// RecordDeletion inserts an entry into the deletion_ledger. The ledger is
// append-only: entries are never updated or deleted.
func RecordDeletion(ctx context.Context, pool *pgxpool.Pool, entry DeletionEntry) error {
	_, err := pool.Exec(ctx,
		`INSERT INTO deletion_ledger (object_kind, object_id, workspace_id, action, effective_at, actor_id)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		entry.ObjectKind, entry.ObjectID, entry.WorkspaceID,
		entry.Action, entry.EffectiveAt, entry.ActorID,
	)
	if err != nil {
		return fmt.Errorf("record deletion: %w", err)
	}
	return nil
}

// RecordDeletionTx inserts a deletion ledger entry within an existing
// transaction, for use when the tombstone and ledger write must be atomic.
func RecordDeletionTx(ctx context.Context, tx pgx.Tx, entry DeletionEntry) error {
	_, err := tx.Exec(ctx,
		`INSERT INTO deletion_ledger (object_kind, object_id, workspace_id, action, effective_at, actor_id)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		entry.ObjectKind, entry.ObjectID, entry.WorkspaceID,
		entry.Action, entry.EffectiveAt, entry.ActorID,
	)
	if err != nil {
		return fmt.Errorf("record deletion (tx): %w", err)
	}
	return nil
}

// ListDeletions returns ledger entries ordered by sequence DESC.
func ListDeletions(ctx context.Context, pool *pgxpool.Pool, workspaceID string, filters DeletionFilters, limit int) ([]DeletionEntry, error) {
	if limit <= 0 {
		limit = 50
	}

	var clauses []string
	var args []any
	idx := 1

	clauses = append(clauses, fmt.Sprintf("workspace_id = $%d", idx))
	args = append(args, workspaceID)
	idx++

	if filters.ObjectKind != nil {
		clauses = append(clauses, fmt.Sprintf("object_kind = $%d", idx))
		args = append(args, *filters.ObjectKind)
		idx++
	}
	if filters.Action != nil {
		clauses = append(clauses, fmt.Sprintf("action = $%d", idx))
		args = append(args, *filters.Action)
		idx++
	}
	if filters.After != nil {
		clauses = append(clauses, fmt.Sprintf("effective_at >= $%d", idx))
		args = append(args, *filters.After)
		idx++
	}

	args = append(args, limit)

	// codacy:ignore - table/column names from constants, user values via $N
	sql := fmt.Sprintf(
		`SELECT id, object_kind, object_id, workspace_id, action, effective_at, actor_id, sequence, created_at
		 FROM deletion_ledger
		 WHERE %s
		 ORDER BY sequence DESC
		 LIMIT $%d`,
		strings.Join(clauses, " AND "), idx,
	)

	// codacy:ignore - dynamic SQL builds only $N placeholders, user values via args
	rows, err := pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("list deletions: %w", err)
	}
	defer rows.Close()

	return scanDeletionEntries(rows)
}

func scanDeletionEntries(rows pgx.Rows) ([]DeletionEntry, error) {
	var entries []DeletionEntry
	for rows.Next() {
		var e DeletionEntry
		if err := rows.Scan(
			&e.ID, &e.ObjectKind, &e.ObjectID, &e.WorkspaceID,
			&e.Action, &e.EffectiveAt, &e.ActorID, &e.Sequence, &e.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan deletion entry: %w", err)
		}
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("deletion rows: %w", err)
	}
	return entries, nil
}

// ReconcileAfterRestore scans the deletion_ledger and re-applies any
// tombstone/purge actions whose target objects have been resurrected
// (e.g. by a database restore from backup). The service must NOT become
// ready (/readyz) until this function returns nil.
func ReconcileAfterRestore(ctx context.Context, pool *pgxpool.Pool) error {
	rows, err := pool.Query(ctx,
		`SELECT id, object_kind, object_id, workspace_id, action, effective_at, actor_id, sequence, created_at
		 FROM deletion_ledger
		 WHERE action IN ('tombstone', 'purge')
		 ORDER BY sequence ASC`,
	)
	if err != nil {
		return fmt.Errorf("reconcile: query ledger: %w", err)
	}
	defer rows.Close()

	entries, err := scanDeletionEntries(rows)
	if err != nil {
		return fmt.Errorf("reconcile: scan ledger: %w", err)
	}

	var reconciled int
	for _, entry := range entries {
		fixed, err := reconcileEntry(ctx, pool, entry)
		if err != nil {
			return fmt.Errorf("reconcile entry %s (%s/%s): %w",
				entry.ID, entry.ObjectKind, entry.ObjectID, err)
		}
		if fixed {
			reconciled++
		}
	}

	if reconciled > 0 {
		slog.WarnContext(ctx, "reconciliation: re-applied deletions after restore",
			"entries_fixed", reconciled)
	} else {
		slog.InfoContext(ctx, "reconciliation: no resurrected objects found")
	}
	return nil
}

// reconcileEntry checks whether an object that should be deleted/tombstoned
// has reappeared, and re-applies the deletion if so. Returns true if a fix
// was applied.
func reconcileEntry(ctx context.Context, pool *pgxpool.Pool, entry DeletionEntry) (bool, error) {
	switch entry.ObjectKind {
	case "note":
		return reconcileNote(ctx, pool, entry)
	case "observation":
		return reconcileObservation(ctx, pool, entry)
	case "finding":
		return reconcileFinding(ctx, pool, entry)
	case "evidence":
		return reconcileEvidence(ctx, pool, entry)
	default:
		slog.WarnContext(ctx, "reconcile: unhandled object kind, skipping",
			"object_kind", entry.ObjectKind, "object_id", entry.ObjectID)
		return false, nil
	}
}

func reconcileNote(ctx context.Context, pool *pgxpool.Pool, entry DeletionEntry) (bool, error) {
	var state string
	err := pool.QueryRow(ctx,
		`SELECT state FROM notes WHERE id = $1`, entry.ObjectID,
	).Scan(&state)
	if err == pgx.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check note: %w", err)
	}
	if state == "tombstoned" {
		return false, nil
	}
	_, err = pool.Exec(ctx,
		`UPDATE notes SET state = 'tombstoned', deleted_at = $1, updated_at = now() WHERE id = $2`,
		entry.EffectiveAt, entry.ObjectID,
	)
	if err != nil {
		return false, fmt.Errorf("re-tombstone note: %w", err)
	}
	slog.WarnContext(ctx, "reconcile: re-tombstoned resurrected note",
		"note_id", entry.ObjectID)
	return true, nil
}

func reconcileObservation(ctx context.Context, pool *pgxpool.Pool, entry DeletionEntry) (bool, error) {
	var status string
	err := pool.QueryRow(ctx,
		`SELECT status FROM observations WHERE id = $1`, entry.ObjectID,
	).Scan(&status)
	if err == pgx.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check observation: %w", err)
	}
	if status == "deleted" {
		return false, nil
	}
	_, err = pool.Exec(ctx,
		`UPDATE observations SET status = 'deleted', updated_at = now() WHERE id = $1`,
		entry.ObjectID,
	)
	if err != nil {
		return false, fmt.Errorf("re-delete observation: %w", err)
	}
	slog.WarnContext(ctx, "reconcile: re-deleted resurrected observation",
		"observation_id", entry.ObjectID)
	return true, nil
}

func reconcileFinding(ctx context.Context, pool *pgxpool.Pool, entry DeletionEntry) (bool, error) {
	var status string
	err := pool.QueryRow(ctx,
		`SELECT status FROM findings WHERE id = $1`, entry.ObjectID,
	).Scan(&status)
	if err == pgx.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check finding: %w", err)
	}
	if status == "archived" {
		return false, nil
	}
	_, err = pool.Exec(ctx,
		`UPDATE findings SET status = 'archived', updated_at = now() WHERE id = $1`,
		entry.ObjectID,
	)
	if err != nil {
		return false, fmt.Errorf("re-archive finding: %w", err)
	}
	slog.WarnContext(ctx, "reconcile: re-archived resurrected finding",
		"finding_id", entry.ObjectID)
	return true, nil
}

func reconcileEvidence(ctx context.Context, pool *pgxpool.Pool, entry DeletionEntry) (bool, error) {
	var objectID string
	err := pool.QueryRow(ctx,
		`SELECT id FROM evidence WHERE id = $1`, entry.ObjectID,
	).Scan(&objectID)
	if err == pgx.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check evidence: %w", err)
	}
	// Evidence purge: hard delete the row since it was supposed to be purged
	if entry.Action == "purge" {
		_, err = pool.Exec(ctx,
			`DELETE FROM evidence WHERE id = $1`, entry.ObjectID,
		)
		if err != nil {
			return false, fmt.Errorf("re-purge evidence: %w", err)
		}
		slog.WarnContext(ctx, "reconcile: re-purged resurrected evidence",
			"evidence_id", entry.ObjectID)
		return true, nil
	}
	// For tombstone, set classification to signal it's deleted
	_, err = pool.Exec(ctx,
		`UPDATE evidence SET classification = 'tombstoned' WHERE id = $1`, entry.ObjectID,
	)
	if err != nil {
		return false, fmt.Errorf("re-tombstone evidence: %w", err)
	}
	slog.WarnContext(ctx, "reconcile: re-tombstoned resurrected evidence",
		"evidence_id", entry.ObjectID)
	return true, nil
}
