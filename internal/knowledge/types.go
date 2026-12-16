// Package knowledge implements the Knowledge Engine domain layer for TBS.
// It manages sources, documents, revisions, and chunks following the
// PRD v2.1.1 section 6 domain model and section 7 ingestion/retrieval.
package knowledge

import "time"

// Source represents a registered content source (PRD: sources table).
type Source struct {
	ID            string     `json:"id"`
	Visibility    string     `json:"visibility"`
	WorkspaceID   *string    `json:"workspace_id,omitempty"`
	OriginURI     string     `json:"origin_uri,omitempty"`
	SourceType    string     `json:"source_type"`
	License       string     `json:"license,omitempty"`
	TrustTier     string     `json:"trust_tier"`
	RefreshPolicy string     `json:"refresh_policy,omitempty"`
	Enabled       bool       `json:"enabled"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     *time.Time `json:"updated_at,omitempty"`
}

// Document represents a versioned document (PRD: documents table).
type Document struct {
	ID                string     `json:"id"`
	SourceID          string     `json:"source_id"`
	CanonicalKey      string     `json:"canonical_key"`
	CurrentRevisionID *string    `json:"current_revision_id,omitempty"`
	Generation        int64      `json:"generation"`
	Status            string     `json:"status"`
	DeletedAt         *time.Time `json:"deleted_at,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         *time.Time `json:"updated_at,omitempty"`
}

// DocumentRevision represents one immutable revision of a document.
type DocumentRevision struct {
	ID              string     `json:"id"`
	DocumentID      string     `json:"document_id"`
	SHA256          string     `json:"sha256"`
	FetchedAt       time.Time  `json:"fetched_at"`
	PublishedAt     *time.Time `json:"published_at,omitempty"`
	LicenseSnapshot string     `json:"license_snapshot,omitempty"`
	RawObjectKey    string     `json:"raw_object_key,omitempty"`
	ParserVersion   string     `json:"parser_version,omitempty"`
	Status          string     `json:"status"`
	CreatedAt       time.Time  `json:"created_at"`
}

// Chunk represents a parsed segment of a document revision.
// Used for both public_chunks and private_chunks tables.
type Chunk struct {
	ID             string    `json:"id"`
	WorkspaceID    string    `json:"workspace_id,omitempty"`
	RevisionID     string    `json:"revision_id"`
	Ordinal        int       `json:"ordinal"`
	HeadingPath    string    `json:"heading_path,omitempty"`
	Body           string    `json:"body"`
	TokenCount     int       `json:"token_count"`
	Language       string    `json:"language"`
	TsConfig       string    `json:"ts_config"`
	Classification string    `json:"classification"`
	CreatedAt      time.Time `json:"created_at"`
}

// Advisory represents a CVE/security advisory (PRD: advisories table).
type Advisory struct {
	ID             string     `json:"id"`
	Aliases        []string   `json:"aliases"`
	SourceRevision string     `json:"source_revision,omitempty"`
	AffectedRanges any        `json:"affected_ranges,omitempty"`
	PublishedAt    *time.Time `json:"published_at,omitempty"`
	ModifiedAt     *time.Time `json:"modified_at,omitempty"`
	Status         string     `json:"status"`
	Refs           any        `json:"references,omitempty"`
	SchemaVersion  string     `json:"schema_version,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      *time.Time `json:"updated_at,omitempty"`
}
