package memory

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// IdempotencyResult holds the previously stored result for a matching key.
type IdempotencyResult struct {
	ResultRef     string
	RequestDigest string
	CreatedAt     time.Time
}

// CheckOrCreate looks up an existing idempotency key within the given
// transaction. It implements the three-way contract from PRD section 6.1:
//
//   - New key: inserts the row, returns (nil, nil) so the caller proceeds.
//   - Same key + same digest: returns the previous result without side effects.
//   - Same key + different digest: returns ErrIdempotencyConflict.
//
// The caller MUST run this inside the same transaction that performs the
// business operation so that key registration and result are atomic.
func CheckOrCreate(
	ctx context.Context,
	tx pgx.Tx,
	principalID, workspaceID, operation, idempotencyKey, requestDigest, resultRef string,
	ttl time.Duration,
) (*IdempotencyResult, error) {
	var existing IdempotencyResult
	err := tx.QueryRow(ctx,
		`SELECT request_digest, COALESCE(result_ref, ''), created_at
		 FROM idempotency_keys
		 WHERE principal_id = $1
		   AND workspace_id = $2
		   AND operation     = $3
		   AND key           = $4
		   AND expiry > now()`,
		principalID, workspaceID, operation, idempotencyKey,
	).Scan(&existing.RequestDigest, &existing.ResultRef, &existing.CreatedAt)

	if err == nil {
		if existing.RequestDigest == requestDigest {
			return &existing, nil
		}
		return nil, ErrIdempotencyConflict
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}

	expiry := time.Now().Add(ttl)
	_, insertErr := tx.Exec(ctx,
		`INSERT INTO idempotency_keys
		     (principal_id, workspace_id, operation, key, request_digest, result_ref, expiry)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 ON CONFLICT (principal_id, workspace_id, operation, key) DO NOTHING`,
		principalID, workspaceID, operation, idempotencyKey, requestDigest, resultRef, expiry,
	)
	if insertErr != nil {
		return nil, insertErr
	}

	return nil, nil
}

// CleanupExpired removes idempotency keys whose expiry has passed by at
// least the given duration. Returns the number of rows deleted.
func CleanupExpired(ctx context.Context, pool *pgxpool.Pool, olderThan time.Duration) (int64, error) {
	cutoff := time.Now().Add(-olderThan)
	tag, err := pool.Exec(ctx,
		`DELETE FROM idempotency_keys WHERE expiry < $1`,
		cutoff,
	)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
