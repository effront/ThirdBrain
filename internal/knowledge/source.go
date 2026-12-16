package knowledge

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SourceStore provides CRUD operations for content sources.
type SourceStore struct {
	pool *pgxpool.Pool
}

func NewSourceStore(pool *pgxpool.Pool) *SourceStore {
	return &SourceStore{pool: pool}
}

// RegisterSourceOpts holds the parameters for registering a new source.
type RegisterSourceOpts struct {
	Visibility    string
	WorkspaceID   *string
	OriginURI     string
	SourceType    string
	License       string
	TrustTier     string
	RefreshPolicy string
}

// RegisterSource inserts a new source and returns it.
func (s *SourceStore) RegisterSource(ctx context.Context, opts RegisterSourceOpts) (*Source, error) {
	src := &Source{}
	err := s.pool.QueryRow(ctx,
		`INSERT INTO sources (visibility, workspace_id, origin_uri, source_type, license, trust_tier, refresh_policy)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 RETURNING id, visibility, workspace_id, origin_uri, source_type, license, trust_tier, refresh_policy, enabled, created_at, updated_at`,
		opts.Visibility, opts.WorkspaceID, opts.OriginURI, opts.SourceType,
		opts.License, opts.TrustTier, opts.RefreshPolicy,
	).Scan(
		&src.ID, &src.Visibility, &src.WorkspaceID, &src.OriginURI,
		&src.SourceType, &src.License, &src.TrustTier, &src.RefreshPolicy,
		&src.Enabled, &src.CreatedAt, &src.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("register source: %w", err)
	}
	return src, nil
}

// GetSource retrieves a source by ID. Returns nil, nil if not found.
func (s *SourceStore) GetSource(ctx context.Context, id string) (*Source, error) {
	src := &Source{}
	err := s.pool.QueryRow(ctx,
		`SELECT id, visibility, workspace_id, origin_uri, source_type, license, trust_tier, refresh_policy, enabled, created_at, updated_at
		 FROM sources WHERE id = $1`, id,
	).Scan(
		&src.ID, &src.Visibility, &src.WorkspaceID, &src.OriginURI,
		&src.SourceType, &src.License, &src.TrustTier, &src.RefreshPolicy,
		&src.Enabled, &src.CreatedAt, &src.UpdatedAt,
	)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get source %s: %w", id, err)
	}
	return src, nil
}

// ListSourcesOpts controls filtering and pagination for ListSources.
type ListSourcesOpts struct {
	Visibility  string
	WorkspaceID string
	SourceType  string
	EnabledOnly bool
	Limit       int
	Offset      int
}

// ListSources returns sources matching the given filters.
func (s *SourceStore) ListSources(ctx context.Context, opts ListSourcesOpts) ([]Source, error) {
	var clauses []string
	var args []any
	argIdx := 1

	if opts.Visibility != "" {
		clauses = append(clauses, fmt.Sprintf("visibility = $%d", argIdx))
		args = append(args, opts.Visibility)
		argIdx++
	}
	if opts.WorkspaceID != "" {
		clauses = append(clauses, fmt.Sprintf("workspace_id = $%d", argIdx))
		args = append(args, opts.WorkspaceID)
		argIdx++
	}
	if opts.SourceType != "" {
		clauses = append(clauses, fmt.Sprintf("source_type = $%d", argIdx))
		args = append(args, opts.SourceType)
		argIdx++
	}
	if opts.EnabledOnly {
		clauses = append(clauses, "enabled = true")
	}

	query := "SELECT id, visibility, workspace_id, origin_uri, source_type, license, trust_tier, refresh_policy, enabled, created_at, updated_at FROM sources"
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY created_at"

	if opts.Limit > 0 {
		query += fmt.Sprintf(" LIMIT $%d", argIdx)
		args = append(args, opts.Limit)
		argIdx++
	}
	if opts.Offset > 0 {
		query += fmt.Sprintf(" OFFSET $%d", argIdx)
		args = append(args, opts.Offset)
		argIdx++
	}

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list sources: %w", err)
	}
	defer rows.Close()

	var sources []Source
	for rows.Next() {
		var src Source
		if err := rows.Scan(
			&src.ID, &src.Visibility, &src.WorkspaceID, &src.OriginURI,
			&src.SourceType, &src.License, &src.TrustTier, &src.RefreshPolicy,
			&src.Enabled, &src.CreatedAt, &src.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan source: %w", err)
		}
		sources = append(sources, src)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate sources: %w", err)
	}
	return sources, nil
}

// UpdateSourceOpts holds the mutable fields for a source update.
// Nil pointer fields are not modified.
type UpdateSourceOpts struct {
	License       *string
	TrustTier     *string
	RefreshPolicy *string
	Enabled       *bool
}

// UpdateSource applies partial updates to a source by ID.
func (s *SourceStore) UpdateSource(ctx context.Context, id string, opts UpdateSourceOpts) error {
	var setClauses []string
	var args []any
	argIdx := 1

	if opts.License != nil {
		setClauses = append(setClauses, fmt.Sprintf("license = $%d", argIdx))
		args = append(args, *opts.License)
		argIdx++
	}
	if opts.TrustTier != nil {
		setClauses = append(setClauses, fmt.Sprintf("trust_tier = $%d", argIdx))
		args = append(args, *opts.TrustTier)
		argIdx++
	}
	if opts.RefreshPolicy != nil {
		setClauses = append(setClauses, fmt.Sprintf("refresh_policy = $%d", argIdx))
		args = append(args, *opts.RefreshPolicy)
		argIdx++
	}
	if opts.Enabled != nil {
		setClauses = append(setClauses, fmt.Sprintf("enabled = $%d", argIdx))
		args = append(args, *opts.Enabled)
		argIdx++
	}

	if len(setClauses) == 0 {
		return nil
	}

	now := time.Now().UTC()
	setClauses = append(setClauses, fmt.Sprintf("updated_at = $%d", argIdx))
	args = append(args, now)
	argIdx++

	args = append(args, id)
	query := fmt.Sprintf("UPDATE sources SET %s WHERE id = $%d",
		strings.Join(setClauses, ", "), argIdx)

	tag, err := s.pool.Exec(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("update source %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("source %s not found", id)
	}
	return nil
}
