// Package intelligence implements advisory lookup and enrichment.
// PRD section 8: CVE List primary records, NVD/KEV enrichment in M3.
package intelligence

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// AdvisoryService provides advisory lookup by identifier.
type AdvisoryService struct {
	pool *pgxpool.Pool
}

// NewAdvisoryService creates a new advisory service.
func NewAdvisoryService(pool *pgxpool.Pool) *AdvisoryService {
	return &AdvisoryService{pool: pool}
}

// AdvisoryDetail is the response for thirdbrain_get_advisory.
type AdvisoryDetail struct {
	ID             string          `json:"id"`
	Aliases        []string        `json:"aliases"`
	Description    string          `json:"description,omitempty"`
	AffectedRanges []AffectedRange `json:"affected_ranges,omitempty"`
	PublishedAt    *time.Time      `json:"published_at,omitempty"`
	ModifiedAt     *time.Time      `json:"modified_at,omitempty"`
	Status         string          `json:"status"`
	References     []AdvisoryRef   `json:"references,omitempty"`
	SourceRevision string          `json:"source_revision,omitempty"`
	SchemaVersion  string          `json:"schema_version,omitempty"`
	UpdateState    string          `json:"update_state"`
}

// AffectedRange describes an affected product version range.
type AffectedRange struct {
	Vendor      string `json:"vendor,omitempty"`
	Product     string `json:"product,omitempty"`
	Version     string `json:"version,omitempty"`
	VersionType string `json:"version_type,omitempty"`
	LessThan    string `json:"less_than,omitempty"`
	Status      string `json:"status,omitempty"`
}

// AdvisoryRef is a reference URL for an advisory.
type AdvisoryRef struct {
	URL  string   `json:"url"`
	Tags []string `json:"tags,omitempty"`
}

// StalenessThreshold is the maximum age before an advisory is considered stale.
const StalenessThreshold = 12 * time.Hour

// ApplyStaleness sets UpdateState to "stale" if the advisory was last
// updated more than StalenessThreshold ago, or "current" otherwise.
func ApplyStaleness(detail *AdvisoryDetail, updatedAt *time.Time) {
	if updatedAt != nil && time.Since(*updatedAt) > StalenessThreshold {
		detail.UpdateState = "stale"
	} else {
		detail.UpdateState = "current"
	}
}

// GetByAlias looks up an advisory by any alias (CVE-ID, GHSA, etc).
// Returns nil, nil if not found.
func (s *AdvisoryService) GetByAlias(ctx context.Context, alias string) (*AdvisoryDetail, error) {
	query := `SELECT id, aliases, source_revision, affected_ranges, published_at,
		modified_at, status, refs, schema_version, updated_at
		FROM advisories WHERE $1 = ANY(aliases) LIMIT 1`

	row := s.pool.QueryRow(ctx, query, alias)

	var (
		id             string
		aliases        []string
		sourceRevision *string
		affectedJSON   []byte
		publishedAt    *time.Time
		modifiedAt     *time.Time
		status         string
		refsJSON       []byte
		schemaVersion  *string
		updatedAt      *time.Time
	)

	err := row.Scan(&id, &aliases, &sourceRevision, &affectedJSON, &publishedAt,
		&modifiedAt, &status, &refsJSON, &schemaVersion, &updatedAt)
	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, nil
		}
		return nil, fmt.Errorf("intelligence: get advisory by alias: %w", err)
	}

	detail := &AdvisoryDetail{
		ID:          id,
		Aliases:     aliases,
		Status:      status,
		UpdateState: "current",
	}
	if sourceRevision != nil {
		detail.SourceRevision = *sourceRevision
	}
	if schemaVersion != nil {
		detail.SchemaVersion = *schemaVersion
	}
	detail.PublishedAt = publishedAt
	detail.ModifiedAt = modifiedAt

	if len(affectedJSON) > 0 {
		var ranges []AffectedRange
		if err := json.Unmarshal(affectedJSON, &ranges); err == nil {
			detail.AffectedRanges = ranges
		}
	}
	if len(refsJSON) > 0 {
		var refs []AdvisoryRef
		if err := json.Unmarshal(refsJSON, &refs); err == nil {
			detail.References = refs
		}
	}

	ApplyStaleness(detail, updatedAt)

	return detail, nil
}

// ListByIdentifiers looks up advisories matching any of the given identifiers.
func (s *AdvisoryService) ListByIdentifiers(ctx context.Context, identifiers []string, limit int) ([]AdvisoryDetail, error) {
	if limit <= 0 {
		limit = 10
	}

	query := `SELECT id, aliases, source_revision, affected_ranges, published_at,
		modified_at, status, refs, schema_version
		FROM advisories
		WHERE aliases && $1
		ORDER BY modified_at DESC NULLS LAST
		LIMIT $2`

	rows, err := s.pool.Query(ctx, query, identifiers, limit)
	if err != nil {
		return nil, fmt.Errorf("intelligence: list by identifiers: %w", err)
	}
	defer rows.Close()

	var results []AdvisoryDetail
	for rows.Next() {
		var (
			id             string
			aliases        []string
			sourceRevision *string
			affectedJSON   []byte
			publishedAt    *time.Time
			modifiedAt     *time.Time
			status         string
			refsJSON       []byte
			schemaVersion  *string
		)

		if err := rows.Scan(&id, &aliases, &sourceRevision, &affectedJSON,
			&publishedAt, &modifiedAt, &status, &refsJSON, &schemaVersion); err != nil {
			return nil, fmt.Errorf("intelligence: scan advisory: %w", err)
		}

		detail := AdvisoryDetail{
			ID:      id,
			Aliases: aliases,
			Status:  status,
		}
		if sourceRevision != nil {
			detail.SourceRevision = *sourceRevision
		}
		if schemaVersion != nil {
			detail.SchemaVersion = *schemaVersion
		}
		detail.PublishedAt = publishedAt
		detail.ModifiedAt = modifiedAt

		if len(affectedJSON) > 0 {
			var ranges []AffectedRange
			if err := json.Unmarshal(affectedJSON, &ranges); err == nil {
				detail.AffectedRanges = ranges
			}
		}
		if len(refsJSON) > 0 {
			var refs []AdvisoryRef
			if err := json.Unmarshal(refsJSON, &refs); err == nil {
				detail.References = refs
			}
		}

		results = append(results, detail)
	}

	return results, nil
}
