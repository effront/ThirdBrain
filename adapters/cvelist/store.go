package cvelist

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// AdvisoryStore persists CVE advisory records to PostgreSQL.
type AdvisoryStore struct {
	pool *pgxpool.Pool
}

// NewAdvisoryStore creates a store backed by the given pool.
func NewAdvisoryStore(pool *pgxpool.Pool) *AdvisoryStore {
	return &AdvisoryStore{pool: pool}
}

// UpsertAdvisory inserts or updates an advisory from a CVE record.
// Dedup is by CVE ID in the aliases array.
func (s *AdvisoryStore) UpsertAdvisory(ctx context.Context, record CVERecord) error {
	adv := record.ToAdvisory()

	affectedJSON, err := json.Marshal(adv.AffectedRanges)
	if err != nil {
		return fmt.Errorf("cvelist: marshal affected: %w", err)
	}

	refsJSON, err := json.Marshal(adv.Refs)
	if err != nil {
		return fmt.Errorf("cvelist: marshal refs: %w", err)
	}

	// codacy:ignore - parameterized query with $N placeholders
	query := `
		INSERT INTO advisories (aliases, source_revision, affected_ranges, published_at, modified_at, status, refs, schema_version)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT ((aliases[1]))
		DO UPDATE SET
			affected_ranges = EXCLUDED.affected_ranges,
			published_at = EXCLUDED.published_at,
			modified_at = EXCLUDED.modified_at,
			status = EXCLUDED.status,
			refs = EXCLUDED.refs,
			source_revision = EXCLUDED.source_revision,
			updated_at = now()
		WHERE advisories.modified_at IS NULL
			OR EXCLUDED.modified_at > advisories.modified_at`

	_, err = s.pool.Exec(ctx, query,
		adv.Aliases,
		adv.SourceRevision,
		affectedJSON,
		adv.PublishedAt,
		adv.ModifiedAt,
		adv.Status,
		refsJSON,
		adv.SchemaVersion,
	)
	if err != nil {
		return fmt.Errorf("cvelist: upsert advisory %s: %w", record.CVEID, err)
	}

	return nil
}

// GetAdvisoryByAlias looks up an advisory by any of its aliases (CVE ID, GHSA, etc).
func (s *AdvisoryStore) GetAdvisoryByAlias(ctx context.Context, alias string) (*CVERecord, error) {
	query := `SELECT aliases, source_revision, affected_ranges, published_at, modified_at, status, refs
		FROM advisories WHERE $1 = ANY(aliases) LIMIT 1`

	row := s.pool.QueryRow(ctx, query, alias)

	var (
		aliases        []string
		sourceRevision string
		affectedJSON   []byte
		publishedAt    *time.Time
		modifiedAt     *time.Time
		status         string
		refsJSON       []byte
	)

	err := row.Scan(&aliases, &sourceRevision, &affectedJSON, &publishedAt, &modifiedAt, &status, &refsJSON)
	if err != nil {
		return nil, fmt.Errorf("cvelist: get advisory by alias %s: %w", alias, err)
	}

	record := &CVERecord{
		CVEID:   sourceRevision,
		State:   status,
		Aliases: aliases,
	}
	if publishedAt != nil {
		record.DatePublished = *publishedAt
	}
	if modifiedAt != nil {
		record.DateUpdated = *modifiedAt
	}

	if len(affectedJSON) > 0 {
		var affected []AffectedProduct
		if err := json.Unmarshal(affectedJSON, &affected); err == nil {
			record.Affected = affected
		}
	}
	if len(refsJSON) > 0 {
		var refs []Reference
		if err := json.Unmarshal(refsJSON, &refs); err == nil {
			record.References = refs
		}
	}

	return record, nil
}

// SyncCursor tracks the last sync state for the CVE List source.
type SyncCursor struct {
	SourceID string    `json:"source_id"`
	LastSHA  string    `json:"last_sha"`
	SyncedAt time.Time `json:"synced_at"`
}

// GetSyncCursor retrieves the current sync cursor for a CVE List source.
func (s *AdvisoryStore) GetSyncCursor(ctx context.Context, sourceID string) (*SyncCursor, error) {
	query := `SELECT cursor FROM ingestion_jobs WHERE source_id = $1 AND state = 'completed' ORDER BY updated_at DESC LIMIT 1`

	var cursor string
	err := s.pool.QueryRow(ctx, query, sourceID).Scan(&cursor)
	if err != nil {
		return nil, nil
	}

	return &SyncCursor{
		SourceID: sourceID,
		LastSHA:  cursor,
	}, nil
}

// UpdateSyncCursor records the latest sync cursor after a successful sync.
func (s *AdvisoryStore) UpdateSyncCursor(ctx context.Context, sourceID, commitSHA string) error {
	query := `UPDATE ingestion_jobs SET cursor = $1, state = 'completed', updated_at = now()
		WHERE source_id = $2 AND state IN ('running', 'pending')
		RETURNING id`

	var id string
	err := s.pool.QueryRow(ctx, query, commitSHA, sourceID).Scan(&id)
	if err != nil {
		insertQuery := `INSERT INTO ingestion_jobs (source_id, cursor, state) VALUES ($1, $2, 'completed')`
		_, err = s.pool.Exec(ctx, insertQuery, sourceID, commitSHA)
		if err != nil {
			return fmt.Errorf("cvelist: update sync cursor: %w", err)
		}
	}
	return nil
}
