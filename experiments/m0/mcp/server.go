package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// newThirdBrainServer creates the MCP server with all tool registrations.
func newThirdBrainServer() *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{
		Name:    serverName,
		Version: serverVersion,
	}, nil)

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "thirdbrain_search",
		Description: "Search the knowledge corpus with hybrid lexical and semantic retrieval. Returns cited results with provenance.",
	}, handleSearch)

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "thirdbrain_get_document",
		Description: "Retrieve a specific document by ID with metadata and paginated content.",
	}, handleGetDocument)

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "thirdbrain_get_advisory",
		Description: "Look up a security advisory by CVE, GHSA, or OSV identifier.",
	}, handleGetAdvisory)

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "thirdbrain_get_context",
		Description: "Retrieve workspace context: authorized notes, evidence, and observations, ordered deterministically.",
	}, handleGetContext)

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "thirdbrain_list_observations",
		Description: "List observations in a workspace with optional filters.",
	}, handleListObservations)

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "thirdbrain_get_evidence_metadata",
		Description: "Retrieve metadata for an evidence record: digest, classification, provenance.",
	}, handleGetEvidenceMetadata)

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "thirdbrain_save_note",
		Description: "Save a note to a workspace engagement. Requires memory:write permission.",
	}, handleSaveNote)

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "thirdbrain_import_observation",
		Description: "Import an observation with a versioned envelope. Requires evidence:write permission.",
	}, handleImportObservation)

	return srv
}

// ---------------------------------------------------------------------------
// Input / output types
// ---------------------------------------------------------------------------

// thirdbrain_search

type SearchInput struct {
	Query     string  `json:"query" jsonschema:"search query"`
	Workspace *string `json:"workspace,omitempty" jsonschema:"workspace slug (omit for public corpus only)"`
	Limit     *int    `json:"limit,omitempty" jsonschema:"max results (default 8, max 20)"`
	Cursor    *string `json:"cursor,omitempty" jsonschema:"opaque pagination cursor"`
}

type SearchResultItem struct {
	DocumentID  string  `json:"document_id"`
	RevisionID  string  `json:"revision_id"`
	ChunkID     string  `json:"chunk_id"`
	SourceURI   string  `json:"source_uri"`
	Title       string  `json:"title"`
	Excerpt     string  `json:"excerpt"`
	SourceKind  string  `json:"source_kind"`
	TrustTier   string  `json:"trust_tier"`
	RetrievedAt string  `json:"retrieved_at"`
	PublishedAt *string `json:"published_at"`
	Rank        int     `json:"rank"`
	Truncated   bool    `json:"truncated"`
}

type SearchOutput struct {
	SchemaVersion string             `json:"schema_version"`
	RequestID     string             `json:"request_id"`
	Status        string             `json:"status"`
	CorpusVersion string             `json:"corpus_version"`
	RetrievalMode string             `json:"retrieval_mode"`
	Results       []SearchResultItem `json:"results"`
	Warnings      []string           `json:"warnings"`
	NextCursor    *string            `json:"next_cursor"`
}

// thirdbrain_get_document

type GetDocumentInput struct {
	DocumentID string  `json:"document_id" jsonschema:"Document UUID"`
	Revision   *string `json:"revision,omitempty" jsonschema:"Specific revision ID (latest if omitted)"`
}

type GetDocumentOutput struct {
	SchemaVersion string   `json:"schema_version"`
	DocumentID    string   `json:"document_id"`
	RevisionID    string   `json:"revision_id"`
	SourceURI     string   `json:"source_uri"`
	Title         string   `json:"title"`
	ContentDigest string   `json:"content_digest"`
	Excerpt       string   `json:"excerpt"`
	TrustTier     string   `json:"trust_tier"`
	FetchedAt     string   `json:"fetched_at"`
	PublishedAt   *string  `json:"published_at"`
	Status        string   `json:"status"`
	Warnings      []string `json:"warnings"`
}

// thirdbrain_get_advisory

type GetAdvisoryInput struct {
	Identifier string `json:"identifier" jsonschema:"CVE, GHSA, or OSV identifier"`
}

type AdvisoryAffected struct {
	Package  string `json:"package"`
	Versions string `json:"versions"`
}

type GetAdvisoryOutput struct {
	SchemaVersion string             `json:"schema_version"`
	AdvisoryID    string             `json:"advisory_id"`
	Aliases       []string           `json:"aliases"`
	Status        string             `json:"status"`
	Source        string             `json:"source"`
	PublishedAt   string             `json:"published_at"`
	ModifiedAt    string             `json:"modified_at"`
	Description   string             `json:"description"`
	References    []string           `json:"references"`
	Affected      []AdvisoryAffected `json:"affected"`
	Freshness     string             `json:"freshness"`
	Warnings      []string           `json:"warnings"`
}

// thirdbrain_get_context

type GetContextInput struct {
	Workspace  string  `json:"workspace" jsonschema:"Workspace slug"`
	Engagement string  `json:"engagement" jsonschema:"Engagement ID"`
	AssetID    *string `json:"asset_id,omitempty" jsonschema:"Filter by asset ID"`
	Cursor     *string `json:"cursor,omitempty" jsonschema:"Opaque pagination cursor"`
}

type ContextItem struct {
	Kind         string  `json:"kind"`
	ID           string  `json:"id"`
	AuthorKind   string  `json:"author_kind"`
	ReviewStatus string  `json:"review_status"`
	TrustTier    string  `json:"trust_tier"`
	Body         string  `json:"body"`
	CreatedAt    string  `json:"created_at"`
	Truncated    bool    `json:"truncated"`
}

type GetContextOutput struct {
	SchemaVersion string        `json:"schema_version"`
	Workspace     string        `json:"workspace"`
	Engagement    string        `json:"engagement"`
	Items         []ContextItem `json:"items"`
	Status        string        `json:"status"`
	NextCursor    *string       `json:"next_cursor"`
}

// thirdbrain_list_observations

type ListObservationsInput struct {
	Workspace string  `json:"workspace" jsonschema:"Workspace slug"`
	Kind      *string `json:"kind,omitempty" jsonschema:"Filter by observation kind"`
	Cursor    *string `json:"cursor,omitempty" jsonschema:"Opaque pagination cursor"`
}

type ObservationItem struct {
	ObservationID   string `json:"observation_id"`
	ExternalID      string `json:"external_id"`
	Producer        string `json:"producer"`
	Kind            string `json:"kind"`
	ReviewStatus    string `json:"review_status"`
	RevisionNumber  int    `json:"revision_number"`
	ObservedAt      string `json:"observed_at"`
}

type ListObservationsOutput struct {
	SchemaVersion string            `json:"schema_version"`
	Workspace     string            `json:"workspace"`
	Observations  []ObservationItem `json:"observations"`
	Status        string            `json:"status"`
	NextCursor    *string           `json:"next_cursor"`
}

// thirdbrain_get_evidence_metadata

type GetEvidenceMetadataInput struct {
	EvidenceID string `json:"evidence_id" jsonschema:"Evidence UUID"`
}

type GetEvidenceMetadataOutput struct {
	SchemaVersion  string   `json:"schema_version"`
	EvidenceID     string   `json:"evidence_id"`
	Digest         string   `json:"digest"`
	MediaType      string   `json:"media_type"`
	Size           int64    `json:"size"`
	Producer       string   `json:"producer"`
	Classification string   `json:"classification"`
	RetentionUntil *string  `json:"retention_until"`
	Status         string   `json:"status"`
	Warnings       []string `json:"warnings"`
}

// thirdbrain_save_note

type SaveNoteInput struct {
	Workspace      string `json:"workspace" jsonschema:"Workspace slug"`
	Engagement     string `json:"engagement" jsonschema:"Engagement ID"`
	Body           string `json:"body" jsonschema:"Note content"`
	IdempotencyKey string `json:"idempotency_key" jsonschema:"Client-generated idempotency key"`
}

type SaveNoteOutput struct {
	SchemaVersion string `json:"schema_version"`
	NoteID        string `json:"note_id"`
	Revision      int    `json:"revision"`
	ReviewStatus  string `json:"review_status"`
	TrustTier     string `json:"trust_tier"`
	Status        string `json:"status"`
}

// thirdbrain_import_observation

type ImportObservationInput struct {
	SchemaVersion  string `json:"schema_version" jsonschema:"Envelope schema version"`
	WorkspaceID    string `json:"workspace_id" jsonschema:"Workspace UUID"`
	EngagementID   string `json:"engagement_id" jsonschema:"Engagement UUID"`
	Producer       string `json:"producer" jsonschema:"Producer identifier"`
	ProducerVer    string `json:"producer_version" jsonschema:"Producer version"`
	ExternalID     string `json:"external_id" jsonschema:"Producer-scoped external ID"`
	ObservedAt     string `json:"observed_at" jsonschema:"Observation timestamp (RFC 3339)"`
	Kind           string `json:"kind" jsonschema:"Observation kind"`
	AssetRef       string `json:"asset_ref" jsonschema:"Asset reference"`
	Classification string `json:"classification" jsonschema:"Classification level"`
	IdempotencyKey string `json:"idempotency_key" jsonschema:"Client-generated idempotency key"`
}

type ImportObservationOutput struct {
	SchemaVersion string   `json:"schema_version"`
	ObservationID string   `json:"observation_id"`
	Status        string   `json:"status"`
	Warnings      []string `json:"warnings"`
}

// ---------------------------------------------------------------------------
// Handlers
// ---------------------------------------------------------------------------

var fixtureTime = time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC).Format(time.RFC3339)

func contentDigest(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func handleSearch(_ context.Context, _ *mcp.CallToolRequest, input SearchInput) (*mcp.CallToolResult, SearchOutput, error) {
	return nil, SearchOutput{
		SchemaVersion: "1.0",
		RequestID:     fmt.Sprintf("m0-search-%s", contentDigest(input.Query)[:12]),
		Status:        "ok",
		CorpusVersion: "m0-fixture-1",
		RetrievalMode: "hybrid",
		Results: []SearchResultItem{
			{
				DocumentID:  "m0-doc-001",
				RevisionID:  "m0-rev-001",
				ChunkID:     "m0-chunk-001",
				SourceURI:   "fixture://m0/security-policy",
				Title:       "Example Security Policy",
				Excerpt:     fmt.Sprintf("Fixture result for query: %s. Review dependency versions against vendor advisories.", input.Query),
				SourceKind:  "documentation",
				TrustTier:   "curated",
				RetrievedAt: fixtureTime,
				PublishedAt:  nil,
				Rank:        1,
				Truncated:   false,
			},
		},
		Warnings:   []string{},
		NextCursor: nil,
	}, nil
}

func handleGetDocument(_ context.Context, _ *mcp.CallToolRequest, input GetDocumentInput) (*mcp.CallToolResult, GetDocumentOutput, error) {
	excerpt := "This is a fixture document for the M0 architecture validation spike."
	return nil, GetDocumentOutput{
		SchemaVersion: "1.0",
		DocumentID:    input.DocumentID,
		RevisionID:    "m0-rev-001",
		SourceURI:     "fixture://m0/document",
		Title:         "Fixture Document",
		ContentDigest: contentDigest(excerpt),
		Excerpt:       excerpt,
		TrustTier:     "curated",
		FetchedAt:     fixtureTime,
		PublishedAt:   nil,
		Status:        "ok",
		Warnings:      []string{},
	}, nil
}

func handleGetAdvisory(_ context.Context, _ *mcp.CallToolRequest, input GetAdvisoryInput) (*mcp.CallToolResult, GetAdvisoryOutput, error) {
	return nil, GetAdvisoryOutput{
		SchemaVersion: "1.0",
		AdvisoryID:    input.Identifier,
		Aliases:       []string{input.Identifier},
		Status:        "ok",
		Source:        "fixture",
		PublishedAt:   fixtureTime,
		ModifiedAt:    fixtureTime,
		Description:   fmt.Sprintf("Fixture advisory for %s. No real data.", input.Identifier),
		References:    []string{},
		Affected:      []AdvisoryAffected{},
		Freshness:     "fixture",
		Warnings:      []string{"fixture data only"},
	}, nil
}

func handleGetContext(_ context.Context, _ *mcp.CallToolRequest, input GetContextInput) (*mcp.CallToolResult, GetContextOutput, error) {
	return nil, GetContextOutput{
		SchemaVersion: "1.0",
		Workspace:     input.Workspace,
		Engagement:    input.Engagement,
		Items: []ContextItem{
			{
				Kind:         "note",
				ID:           "m0-note-001",
				AuthorKind:   "human",
				ReviewStatus: "reviewed",
				TrustTier:    "human_reviewed",
				Body:         "Fixture note for M0 spike validation.",
				CreatedAt:    fixtureTime,
				Truncated:    false,
			},
		},
		Status:     "ok",
		NextCursor: nil,
	}, nil
}

func handleListObservations(_ context.Context, _ *mcp.CallToolRequest, input ListObservationsInput) (*mcp.CallToolResult, ListObservationsOutput, error) {
	return nil, ListObservationsOutput{
		SchemaVersion: "1.0",
		Workspace:     input.Workspace,
		Observations: []ObservationItem{
			{
				ObservationID:  "m0-obs-001",
				ExternalID:     "fixture-001",
				Producer:       "fixture",
				Kind:           "component_inventory",
				ReviewStatus:   "unreviewed",
				RevisionNumber: 1,
				ObservedAt:     fixtureTime,
			},
		},
		Status:     "ok",
		NextCursor: nil,
	}, nil
}

func handleGetEvidenceMetadata(_ context.Context, _ *mcp.CallToolRequest, input GetEvidenceMetadataInput) (*mcp.CallToolResult, GetEvidenceMetadataOutput, error) {
	return nil, GetEvidenceMetadataOutput{
		SchemaVersion:  "1.0",
		EvidenceID:     input.EvidenceID,
		Digest:         contentDigest("fixture-evidence-content"),
		MediaType:      "application/octet-stream",
		Size:           0,
		Producer:       "fixture",
		Classification: "internal",
		RetentionUntil: nil,
		Status:         "ok",
		Warnings:       []string{"fixture data only"},
	}, nil
}

func handleSaveNote(_ context.Context, _ *mcp.CallToolRequest, _ SaveNoteInput) (*mcp.CallToolResult, SaveNoteOutput, error) {
	return nil, SaveNoteOutput{}, fmt.Errorf("DEPENDENCY_UNAVAILABLE: write operations not available in M0 read-only spike")
}

func handleImportObservation(_ context.Context, _ *mcp.CallToolRequest, _ ImportObservationInput) (*mcp.CallToolResult, ImportObservationOutput, error) {
	return nil, ImportObservationOutput{}, fmt.Errorf("DEPENDENCY_UNAVAILABLE: write operations not available in M0 read-only spike")
}
