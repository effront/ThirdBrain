package memory

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Observation struct {
	ID                string
	WorkspaceID       string
	EngagementID      *string
	AssetID           *string
	Producer          string
	ExternalID        string
	CurrentRevisionID *string
	Status            string
	CreatedAt         time.Time
}

type ObservationRevision struct {
	ID              string
	ObservationID   string
	WorkspaceID     string
	RevisionNumber  int
	ContentDigest   string
	Payload         json.RawMessage
	ProducerVersion *string
	ObservedAt      time.Time
	ImportedAt      time.Time
	EvidenceRef     *string
	Confidence      *string
	ReviewStatus    string
}

type ImportRequest struct {
	WorkspaceID     string          `json:"workspace_id"`
	EngagementID    *string         `json:"engagement_id,omitempty"`
	AssetID         *string         `json:"asset_id,omitempty"`
	Producer        string          `json:"producer"`
	ProducerVersion string          `json:"producer_version"`
	ExternalID      string          `json:"external_id"`
	ObservedAt      time.Time       `json:"observed_at"`
	Kind            string          `json:"kind"`
	Data            json.RawMessage `json:"data"`
	Classification  string          `json:"classification"`
	IdempotencyKey  string          `json:"idempotency_key"`
	SchemaVersion   string          `json:"schema_version"`
}

type ImportResult struct {
	ObservationID  string   `json:"observation_id"`
	RevisionNumber int      `json:"revision_number"`
	Status         string   `json:"status"`
	Warnings       []string `json:"warnings,omitempty"`
}

type ObservationFilters struct {
	Status       *string
	Producer     *string
	EngagementID *string
	AssetID      *string
}

type ObservationStore struct {
	pool *pgxpool.Pool
}

func NewObservationStore(pool *pgxpool.Pool) *ObservationStore {
	return &ObservationStore{pool: pool}
}

func (s *ObservationStore) ImportObservation(ctx context.Context, principalID string, req ImportRequest) (ImportResult, error) {
	if err := validateRequiredFields(req); err != nil {
		return ImportResult{}, err
	}

	warnings := collectWarnings(req)
	digest := contentDigest(req.Data)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ImportResult{}, fmt.Errorf("memory: begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	idempResult, idempErr := checkObservationIdempotency(ctx, tx, principalID, req.WorkspaceID, "import_observation", req.IdempotencyKey, digest)
	if idempErr != nil {
		return ImportResult{}, idempErr
	}
	if idempResult != nil {
		return *idempResult, nil
	}

	var obs Observation
	var currentDigest string
	var currentRevNum int

	err = tx.QueryRow(ctx,
		`SELECT o.id, o.workspace_id, o.engagement_id, o.asset_id,
		        o.producer, o.external_id, o.current_revision_id, o.status, o.created_at,
		        COALESCE(r.content_digest, ''), COALESCE(r.revision_number, 0)
		 FROM observations o
		 LEFT JOIN observation_revisions r ON r.id = o.current_revision_id
		 WHERE o.workspace_id = $1 AND o.producer = $2 AND o.external_id = $3`,
		req.WorkspaceID, req.Producer, req.ExternalID,
	).Scan(
		&obs.ID, &obs.WorkspaceID, &obs.EngagementID,
		&obs.AssetID, &obs.Producer, &obs.ExternalID,
		&obs.CurrentRevisionID, &obs.Status, &obs.CreatedAt,
		&currentDigest, &currentRevNum,
	)

	existingFound := true
	if errors.Is(err, pgx.ErrNoRows) {
		existingFound = false
		err = nil
	}
	if err != nil {
		return ImportResult{}, fmt.Errorf("memory: lookup observation: %w", err)
	}

	var result ImportResult

	if !existingFound {
		result, err = createNewObservation(ctx, tx, req, digest)
	} else if currentDigest == digest {
		result = ImportResult{
			ObservationID:  obs.ID,
			RevisionNumber: currentRevNum,
			Status:         "existing",
			Warnings:       warnings,
		}
		err = registerObservationIdempotency(ctx, tx, principalID, req.WorkspaceID, "import_observation", req.IdempotencyKey, digest, result.ObservationID)
		if err != nil {
			return ImportResult{}, err
		}
		if commitErr := tx.Commit(ctx); commitErr != nil {
			return ImportResult{}, fmt.Errorf("memory: commit: %w", commitErr)
		}
		return result, nil
	} else {
		result, err = createNewRevision(ctx, tx, obs.ID, req, digest, currentRevNum)
	}

	if err != nil {
		return ImportResult{}, err
	}

	result.Warnings = append(warnings, result.Warnings...)

	err = registerObservationIdempotency(ctx, tx, principalID, req.WorkspaceID, "import_observation", req.IdempotencyKey, digest, result.ObservationID)
	if err != nil {
		return ImportResult{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return ImportResult{}, fmt.Errorf("memory: commit: %w", err)
	}

	return result, nil
}

func createNewObservation(ctx context.Context, tx pgx.Tx, req ImportRequest, digest string) (ImportResult, error) {
	var obsID string
	err := tx.QueryRow(ctx,
		`INSERT INTO observations (workspace_id, engagement_id, asset_id, producer, external_id, status, schema_version)
		 VALUES ($1, $2, $3, $4, $5, 'active', $6)
		 RETURNING id`,
		req.WorkspaceID, req.EngagementID, req.AssetID, req.Producer, req.ExternalID, req.SchemaVersion,
	).Scan(&obsID)
	if err != nil {
		return ImportResult{}, fmt.Errorf("memory: insert observation: %w", err)
	}

	var revID string
	err = tx.QueryRow(ctx,
		`INSERT INTO observation_revisions
		 (observation_id, workspace_id, revision_number, content_digest, payload,
		  producer_version, observed_at, evidence_ref, confidence, review_status, schema_version)
		 VALUES ($1, $2, 1, $3, $4, $5, $6, $7, $8, 'unreviewed', $9)
		 RETURNING id`,
		obsID, req.WorkspaceID, digest, req.Data,
		nilIfEmpty(req.ProducerVersion), req.ObservedAt,
		req.EngagementID, nil, req.SchemaVersion,
	).Scan(&revID)
	if err != nil {
		return ImportResult{}, fmt.Errorf("memory: insert first revision: %w", err)
	}

	_, err = tx.Exec(ctx,
		`UPDATE observations SET current_revision_id = $1 WHERE id = $2`,
		revID, obsID,
	)
	if err != nil {
		return ImportResult{}, fmt.Errorf("memory: set current revision: %w", err)
	}

	return ImportResult{
		ObservationID:  obsID,
		RevisionNumber: 1,
		Status:         "created",
	}, nil
}

func createNewRevision(ctx context.Context, tx pgx.Tx, obsID string, req ImportRequest, digest string, prevRevNum int) (ImportResult, error) {
	nextRev := prevRevNum + 1

	var revID string
	err := tx.QueryRow(ctx,
		`INSERT INTO observation_revisions
		 (observation_id, workspace_id, revision_number, content_digest, payload,
		  producer_version, observed_at, evidence_ref, confidence, review_status, schema_version)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'unreviewed', $10)
		 RETURNING id`,
		obsID, req.WorkspaceID, nextRev, digest, req.Data,
		nilIfEmpty(req.ProducerVersion), req.ObservedAt,
		nil, nil, req.SchemaVersion,
	).Scan(&revID)
	if err != nil {
		return ImportResult{}, fmt.Errorf("memory: insert revision %d: %w", nextRev, err)
	}

	_, err = tx.Exec(ctx,
		`UPDATE observations SET current_revision_id = $1, updated_at = now() WHERE id = $2`,
		revID, obsID,
	)
	if err != nil {
		return ImportResult{}, fmt.Errorf("memory: update current revision: %w", err)
	}

	return ImportResult{
		ObservationID:  obsID,
		RevisionNumber: nextRev,
		Status:         "updated",
	}, nil
}

func (s *ObservationStore) GetObservation(ctx context.Context, observationID string) (Observation, []ObservationRevision, error) {
	var obs Observation
	err := s.pool.QueryRow(ctx,
		`SELECT id, workspace_id, engagement_id, asset_id, producer, external_id,
		        current_revision_id, status, created_at
		 FROM observations WHERE id = $1`,
		observationID,
	).Scan(
		&obs.ID, &obs.WorkspaceID, &obs.EngagementID, &obs.AssetID,
		&obs.Producer, &obs.ExternalID, &obs.CurrentRevisionID,
		&obs.Status, &obs.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Observation{}, nil, ErrObservationNotFound
	}
	if err != nil {
		return Observation{}, nil, fmt.Errorf("memory: get observation: %w", err)
	}

	rows, err := s.pool.Query(ctx,
		`SELECT id, observation_id, workspace_id, revision_number, content_digest,
		        payload, producer_version, observed_at, imported_at,
		        evidence_ref, confidence, review_status
		 FROM observation_revisions
		 WHERE observation_id = $1
		 ORDER BY revision_number ASC`,
		observationID,
	)
	if err != nil {
		return Observation{}, nil, fmt.Errorf("memory: list revisions: %w", err)
	}
	defer rows.Close()

	var revisions []ObservationRevision
	for rows.Next() {
		var rev ObservationRevision
		if scanErr := rows.Scan(
			&rev.ID, &rev.ObservationID, &rev.WorkspaceID, &rev.RevisionNumber,
			&rev.ContentDigest, &rev.Payload, &rev.ProducerVersion,
			&rev.ObservedAt, &rev.ImportedAt, &rev.EvidenceRef,
			&rev.Confidence, &rev.ReviewStatus,
		); scanErr != nil {
			return Observation{}, nil, fmt.Errorf("memory: scan revision: %w", scanErr)
		}
		revisions = append(revisions, rev)
	}
	if err := rows.Err(); err != nil {
		return Observation{}, nil, fmt.Errorf("memory: revision rows: %w", err)
	}

	return obs, revisions, nil
}

func (s *ObservationStore) ListObservations(ctx context.Context, workspaceID string, filters ObservationFilters, cursorLimit int, cursor string) ([]Observation, string, error) {
	if cursorLimit <= 0 {
		cursorLimit = 20
	}

	args := []any{workspaceID}
	where := "WHERE o.workspace_id = $1"
	paramIdx := 2

	if filters.Status != nil {
		where += fmt.Sprintf(" AND o.status = $%d", paramIdx)
		args = append(args, *filters.Status)
		paramIdx++
	}
	if filters.Producer != nil {
		where += fmt.Sprintf(" AND o.producer = $%d", paramIdx)
		args = append(args, *filters.Producer)
		paramIdx++
	}
	if filters.EngagementID != nil {
		where += fmt.Sprintf(" AND o.engagement_id = $%d", paramIdx)
		args = append(args, *filters.EngagementID)
		paramIdx++
	}
	if filters.AssetID != nil {
		where += fmt.Sprintf(" AND o.asset_id = $%d", paramIdx)
		args = append(args, *filters.AssetID)
		paramIdx++
	}
	if cursor != "" {
		where += fmt.Sprintf(" AND o.created_at < $%d", paramIdx)
		args = append(args, cursor)
		paramIdx++
	}

	args = append(args, cursorLimit+1)
	query := fmt.Sprintf(
		`SELECT o.id, o.workspace_id, o.engagement_id, o.asset_id,
		        o.producer, o.external_id, o.current_revision_id, o.status, o.created_at
		 FROM observations o
		 %s
		 ORDER BY o.created_at DESC
		 LIMIT $%d`, where, paramIdx)

	// codacy:ignore - dynamic SQL builds only $N placeholders, user values via args
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, "", fmt.Errorf("memory: list observations: %w", err)
	}
	defer rows.Close()

	var results []Observation
	for rows.Next() {
		var obs Observation
		if scanErr := rows.Scan(
			&obs.ID, &obs.WorkspaceID, &obs.EngagementID, &obs.AssetID,
			&obs.Producer, &obs.ExternalID, &obs.CurrentRevisionID,
			&obs.Status, &obs.CreatedAt,
		); scanErr != nil {
			return nil, "", fmt.Errorf("memory: scan observation: %w", scanErr)
		}
		results = append(results, obs)
	}
	if err := rows.Err(); err != nil {
		return nil, "", fmt.Errorf("memory: observation rows: %w", err)
	}

	var nextCursor string
	if len(results) > cursorLimit {
		nextCursor = results[cursorLimit-1].CreatedAt.Format(time.RFC3339Nano)
		results = results[:cursorLimit]
	}

	return results, nextCursor, nil
}

func contentDigest(data json.RawMessage) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

func validateRequiredFields(req ImportRequest) error {
	if req.WorkspaceID == "" {
		return fmt.Errorf("%w: workspace_id", ErrMissingField)
	}
	if req.Producer == "" {
		return fmt.Errorf("%w: producer", ErrMissingField)
	}
	if req.ExternalID == "" {
		return fmt.Errorf("%w: external_id", ErrMissingField)
	}
	if req.SchemaVersion == "" {
		return fmt.Errorf("%w: schema_version", ErrMissingField)
	}
	if req.ObservedAt.IsZero() {
		return fmt.Errorf("%w: observed_at", ErrMissingField)
	}
	if len(req.Data) == 0 {
		return fmt.Errorf("%w: data", ErrMissingField)
	}
	return nil
}

func collectWarnings(req ImportRequest) []string {
	var warnings []string
	_ = req
	return warnings
}

func checkObservationIdempotency(ctx context.Context, tx pgx.Tx, principalID, workspaceID, operation, key, digest string) (*ImportResult, error) {
	if key == "" {
		return nil, nil
	}

	var existingDigest, resultRef string
	err := tx.QueryRow(ctx,
		`SELECT request_digest, COALESCE(result_ref, '')
		 FROM idempotency_keys
		 WHERE principal_id = $1 AND workspace_id = $2 AND operation = $3 AND key = $4
		   AND expiry > now()`,
		principalID, workspaceID, operation, key,
	).Scan(&existingDigest, &resultRef)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("memory: check idempotency: %w", err)
	}

	if existingDigest != digest {
		return nil, ErrIdempotencyConflict
	}

	return &ImportResult{
		ObservationID: resultRef,
		Status:        "existing",
	}, nil
}

func registerObservationIdempotency(ctx context.Context, tx pgx.Tx, principalID, workspaceID, operation, key, digest, resultRef string) error {
	if key == "" {
		return nil
	}

	_, err := tx.Exec(ctx,
		`INSERT INTO idempotency_keys (principal_id, workspace_id, operation, key, request_digest, result_ref, expiry)
		 VALUES ($1, $2, $3, $4, $5, $6, now() + interval '24 hours')
		 ON CONFLICT (principal_id, workspace_id, operation, key) DO NOTHING`,
		principalID, workspaceID, operation, key, digest, resultRef,
	)
	if err != nil {
		return fmt.Errorf("memory: register idempotency key: %w", err)
	}
	return nil
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
