package memory

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var validTransitions = map[string][]string{
	"hypothesis": {"triaged"},
	"triaged":    {"confirmed", "rejected"},
	"confirmed":  {"remediated", "archived"},
	"rejected":   {"archived"},
}

var validSeverities = map[string]bool{
	"critical":      true,
	"high":          true,
	"medium":        true,
	"low":           true,
	"informational": true,
}

// Finding represents a security finding within a workspace.
type Finding struct {
	ID           string
	WorkspaceID  string
	EngagementID *string
	AssetID      *string
	Summary      string
	Status       string
	Severity     *string
	CreatedBy    *string
	ReviewedBy   *string
	CreatedAt    time.Time
	UpdatedAt    *time.Time
}

// CreateFindingRequest holds the parameters for creating a new finding.
type CreateFindingRequest struct {
	WorkspaceID  string
	EngagementID *string
	AssetID      *string
	Summary      string
	Severity     *string
}

// FindingFilters controls filtering for ListFindings.
type FindingFilters struct {
	Status       []string
	Severity     []string
	EngagementID *string
}

// FindingStore provides CRUD and triage operations for findings.
type FindingStore struct {
	pool *pgxpool.Pool
}

// NewFindingStore creates a FindingStore backed by the given pool.
func NewFindingStore(pool *pgxpool.Pool) *FindingStore {
	return &FindingStore{pool: pool}
}

// CreateFinding inserts a new finding with status=hypothesis.
func (s *FindingStore) CreateFinding(ctx context.Context, principalID string, req CreateFindingRequest) (Finding, error) {
	if req.Severity != nil && !validSeverities[*req.Severity] {
		return Finding{}, fmt.Errorf("%w: %q", ErrInvalidSeverity, *req.Severity)
	}

	var f Finding
	err := s.pool.QueryRow(ctx,
		`INSERT INTO findings (workspace_id, engagement_id, asset_id, summary, status, severity, created_by)
		 VALUES ($1, $2, $3, $4, 'hypothesis', $5, $6)
		 RETURNING id, workspace_id, engagement_id, asset_id, summary, status, severity, created_by, reviewed_by, created_at, updated_at`,
		req.WorkspaceID, req.EngagementID, req.AssetID, req.Summary, req.Severity, principalID,
	).Scan(
		&f.ID, &f.WorkspaceID, &f.EngagementID, &f.AssetID,
		&f.Summary, &f.Status, &f.Severity,
		&f.CreatedBy, &f.ReviewedBy, &f.CreatedAt, &f.UpdatedAt,
	)
	if err != nil {
		return Finding{}, fmt.Errorf("create finding: %w", err)
	}
	return f, nil
}

// TriageFinding transitions a finding to a new status, validating the transition.
func (s *FindingStore) TriageFinding(ctx context.Context, principalID string, findingID string, newStatus string) (Finding, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Finding{}, fmt.Errorf("triage finding: begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	var currentStatus string
	err = tx.QueryRow(ctx,
		`SELECT status FROM findings WHERE id = $1 FOR UPDATE`, findingID,
	).Scan(&currentStatus)
	if err == pgx.ErrNoRows {
		return Finding{}, ErrFindingNotFound
	}
	if err != nil {
		return Finding{}, fmt.Errorf("triage finding: lock: %w", err)
	}

	allowed := validTransitions[currentStatus]
	if !containsStr(allowed, newStatus) {
		return Finding{}, fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, currentStatus, newStatus)
	}

	var f Finding
	err = tx.QueryRow(ctx,
		`UPDATE findings SET status = $1, reviewed_by = $2, updated_at = now()
		 WHERE id = $3
		 RETURNING id, workspace_id, engagement_id, asset_id, summary, status, severity, created_by, reviewed_by, created_at, updated_at`,
		newStatus, principalID, findingID,
	).Scan(
		&f.ID, &f.WorkspaceID, &f.EngagementID, &f.AssetID,
		&f.Summary, &f.Status, &f.Severity,
		&f.CreatedBy, &f.ReviewedBy, &f.CreatedAt, &f.UpdatedAt,
	)
	if err != nil {
		return Finding{}, fmt.Errorf("triage finding: update: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return Finding{}, fmt.Errorf("triage finding: commit: %w", err)
	}
	return f, nil
}

// GetFinding retrieves a finding by ID.
func (s *FindingStore) GetFinding(ctx context.Context, findingID string) (Finding, error) {
	var f Finding
	err := s.pool.QueryRow(ctx,
		`SELECT id, workspace_id, engagement_id, asset_id, summary, status, severity, created_by, reviewed_by, created_at, updated_at
		 FROM findings WHERE id = $1`, findingID,
	).Scan(
		&f.ID, &f.WorkspaceID, &f.EngagementID, &f.AssetID,
		&f.Summary, &f.Status, &f.Severity,
		&f.CreatedBy, &f.ReviewedBy, &f.CreatedAt, &f.UpdatedAt,
	)
	if err == pgx.ErrNoRows {
		return Finding{}, ErrFindingNotFound
	}
	if err != nil {
		return Finding{}, fmt.Errorf("get finding %s: %w", findingID, err)
	}
	return f, nil
}

// ListFindings returns findings for a workspace, with optional filters and pagination.
func (s *FindingStore) ListFindings(ctx context.Context, workspaceID string, filters FindingFilters, limit int, cursor string) ([]Finding, string, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	args := []any{workspaceID}
	clauses := []string{"workspace_id = $1"}
	argIdx := 2

	if len(filters.Status) > 0 {
		clauses = append(clauses, fmt.Sprintf("status = ANY($%d)", argIdx))
		args = append(args, filters.Status)
		argIdx++
	}
	if len(filters.Severity) > 0 {
		clauses = append(clauses, fmt.Sprintf("severity = ANY($%d)", argIdx))
		args = append(args, filters.Severity)
		argIdx++
	}
	if filters.EngagementID != nil {
		clauses = append(clauses, fmt.Sprintf("engagement_id = $%d", argIdx))
		args = append(args, *filters.EngagementID)
		argIdx++
	}
	if cursor != "" {
		clauses = append(clauses, fmt.Sprintf("id > $%d", argIdx))
		args = append(args, cursor)
		argIdx++
	}

	args = append(args, limit+1)

	// codacy:ignore - table from hardcoded constant, user values via $N
	query := fmt.Sprintf(
		`SELECT id, workspace_id, engagement_id, asset_id, summary, status, severity, created_by, reviewed_by, created_at, updated_at
		 FROM findings WHERE %s ORDER BY id LIMIT $%d`,
		strings.Join(clauses, " AND "), argIdx,
	)

	// codacy:ignore - dynamic SQL builds only $N placeholders, user values via args
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, "", fmt.Errorf("list findings: %w", err)
	}
	defer rows.Close()

	var results []Finding
	for rows.Next() {
		var f Finding
		if err := rows.Scan(
			&f.ID, &f.WorkspaceID, &f.EngagementID, &f.AssetID,
			&f.Summary, &f.Status, &f.Severity,
			&f.CreatedBy, &f.ReviewedBy, &f.CreatedAt, &f.UpdatedAt,
		); err != nil {
			return nil, "", fmt.Errorf("list findings: scan: %w", err)
		}
		results = append(results, f)
	}
	if err := rows.Err(); err != nil {
		return nil, "", fmt.Errorf("list findings: rows: %w", err)
	}

	var nextCursor string
	if len(results) > limit {
		nextCursor = results[limit-1].ID
		results = results[:limit]
	}
	return results, nextCursor, nil
}

func containsStr(haystack []string, needle string) bool {
	for _, s := range haystack {
		if s == needle {
			return true
		}
	}
	return false
}
