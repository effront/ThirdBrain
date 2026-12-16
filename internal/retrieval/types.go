// Package retrieval implements hybrid search over knowledge corpora.
// It combines full-text search (3 branches), vector search (pgvector),
// and RRF fusion per PRD v2.1.1 section 7.2.
package retrieval

import (
	"context"
	"time"
)

// SearchRequest defines a retrieval query per PRD section 9.2 contract.
type SearchRequest struct {
	Query       string  `json:"query"`
	WorkspaceID string  `json:"workspace_id,omitempty"`
	Filters     Filters `json:"filters,omitempty"`
	Limit       int     `json:"limit"`
	Cursor      string  `json:"cursor,omitempty"`
}

// Filters constrain search results.
type Filters struct {
	SourceTypes []string   `json:"source_types,omitempty"`
	TrustTiers  []string   `json:"trust_tiers,omitempty"`
	Languages   []string   `json:"languages,omitempty"`
	DateAfter   *time.Time `json:"date_after,omitempty"`
	DateBefore  *time.Time `json:"date_before,omitempty"`
	Identifiers []string   `json:"identifiers,omitempty"`
}

// SearchResult is a single ranked result with provenance.
type SearchResult struct {
	DocumentID  string     `json:"document_id"`
	RevisionID  string     `json:"revision_id"`
	ChunkID     string     `json:"chunk_id"`
	SourceURI   string     `json:"source_uri,omitempty"`
	Title       string     `json:"title,omitempty"`
	Excerpt     string     `json:"excerpt"`
	SourceKind  string     `json:"source_kind,omitempty"`
	TrustTier   string     `json:"trust_tier,omitempty"`
	RetrievedAt time.Time  `json:"retrieved_at"`
	PublishedAt *time.Time `json:"published_at,omitempty"`
	Rank        int        `json:"rank"`
	Score       float64    `json:"score"`
	Truncated   bool       `json:"truncated"`
}

// SearchResponse is the envelope returned by thirdbrain_search.
type SearchResponse struct {
	SchemaVersion string         `json:"schema_version"`
	RequestID     string         `json:"request_id"`
	Status        string         `json:"status"`
	CorpusVersion string         `json:"corpus_version,omitempty"`
	RetrievalMode string         `json:"retrieval_mode"`
	Results       []SearchResult `json:"results"`
	Warnings      []string       `json:"warnings,omitempty"`
	NextCursor    string         `json:"next_cursor,omitempty"`
}

// RRFConfig holds Reciprocal Rank Fusion parameters.
// PRD: 40 candidates per branch, k=60, top 8.
type RRFConfig struct {
	CandidatesPerBranch int     `json:"candidates_per_branch"`
	K                   float64 `json:"k"`
	TopK                int     `json:"top_k"`
}

// DefaultRRFConfig returns the PRD-specified defaults.
func DefaultRRFConfig() RRFConfig {
	return RRFConfig{
		CandidatesPerBranch: 40,
		K:                   60,
		TopK:                8,
	}
}

// VectorResult represents a single vector similarity hit.
type VectorResult struct {
	ChunkID    string
	DocumentID string
	RevisionID string
	SourceURI  string
	Title      string
	Excerpt    string
	SourceKind string
	TrustTier  string
	Distance   float64
}

// FTSEngine defines the interface for full-text search backends.
type FTSEngine interface {
	SearchPublic(ctx context.Context, query string, filters Filters, limit int) ([]FTSResult, error)
	SearchPrivate(ctx context.Context, workspaceID string, query string, filters Filters, limit int) ([]FTSResult, error)
	SearchIdentifiers(ctx context.Context, identifiers []string, limit int) ([]FTSResult, error)
}

// VectorEngine defines the interface for vector similarity backends.
type VectorEngine interface {
	SearchPublic(ctx context.Context, vector []float32, filters Filters, limit int) ([]VectorResult, error)
	SearchPrivate(ctx context.Context, workspaceID string, vector []float32, filters Filters, limit int) ([]VectorResult, error)
}

// FTSResult represents a single full-text search hit from the lexical engine.
type FTSResult struct {
	ChunkID    string
	DocumentID string
	RevisionID string
	SourceURI  string
	Title      string
	Excerpt    string
	SourceKind string
	TrustTier  string
	FTSRank    float64
}
