package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/effront/ThirdBrain/internal/intelligence"
	"github.com/effront/ThirdBrain/internal/knowledge"
	"github.com/effront/ThirdBrain/internal/retrieval"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ToolHandler dispatches MCP tool calls to domain services.
type ToolHandler struct {
	pool     *pgxpool.Pool
	advisory *intelligence.AdvisoryService
	docStore *knowledge.DocumentStore
	hybrid   *retrieval.HybridEngine
}

// NewToolHandler creates a tool handler with all M2 dependencies.
func NewToolHandler(pool *pgxpool.Pool, advisory *intelligence.AdvisoryService, docStore *knowledge.DocumentStore, hybrid *retrieval.HybridEngine) *ToolHandler {
	return &ToolHandler{
		pool:     pool,
		advisory: advisory,
		docStore: docStore,
		hybrid:   hybrid,
	}
}

// SearchInput is the input schema for thirdbrain_search.
type SearchInput struct {
	Query       string `json:"query"`
	WorkspaceID string `json:"workspace_id,omitempty"`
	Limit       int    `json:"limit,omitempty"`
	Cursor      string `json:"cursor,omitempty"`
	Filters     struct {
		SourceTypes []string `json:"source_types,omitempty"`
		TrustTiers  []string `json:"trust_tiers,omitempty"`
		Languages   []string `json:"languages,omitempty"`
		Identifiers []string `json:"identifiers,omitempty"`
	} `json:"filters,omitempty"`
}

// HandleSearch processes a thirdbrain_search tool call.
func (h *ToolHandler) HandleSearch(ctx context.Context, input json.RawMessage) (any, error) {
	var in SearchInput
	if err := json.Unmarshal(input, &in); err != nil {
		return nil, &ToolError{Code: "INVALID_ARGUMENT", Message: "invalid search input"}
	}

	if in.Query == "" {
		return nil, &ToolError{Code: "INVALID_ARGUMENT", Message: "query is required"}
	}

	limit := in.Limit
	if limit <= 0 {
		limit = 8
	}
	if limit > 20 {
		limit = 20
	}

	req := retrieval.SearchRequest{
		Query:       in.Query,
		WorkspaceID: in.WorkspaceID,
		Limit:       limit,
		Cursor:      in.Cursor,
		Filters: retrieval.Filters{
			SourceTypes: in.Filters.SourceTypes,
			TrustTiers:  in.Filters.TrustTiers,
			Languages:   in.Filters.Languages,
			Identifiers: in.Filters.Identifiers,
		},
	}

	resp, err := h.hybrid.Search(ctx, req)
	if err != nil {
		return nil, &ToolError{Code: "INTERNAL", Message: "search failed"}
	}

	return resp, nil
}

// GetDocumentInput is the input schema for thirdbrain_get_document.
type GetDocumentInput struct {
	DocumentID string `json:"document_id"`
	RevisionID string `json:"revision_id,omitempty"`
}

// HandleGetDocument processes a thirdbrain_get_document tool call.
func (h *ToolHandler) HandleGetDocument(ctx context.Context, input json.RawMessage) (any, error) {
	var in GetDocumentInput
	if err := json.Unmarshal(input, &in); err != nil {
		return nil, &ToolError{Code: "INVALID_ARGUMENT", Message: "invalid document input"}
	}

	if in.DocumentID == "" {
		return nil, &ToolError{Code: "INVALID_ARGUMENT", Message: "document_id is required"}
	}

	doc, err := h.docStore.GetDocument(ctx, in.DocumentID)
	if err != nil {
		return nil, &ToolError{Code: "INTERNAL", Message: "document lookup failed"}
	}
	if doc == nil {
		return nil, &ToolError{Code: "NOT_FOUND", Message: "not found"}
	}

	return map[string]any{
		"document_id":         doc.ID,
		"source_id":           doc.SourceID,
		"canonical_key":       doc.CanonicalKey,
		"current_revision_id": doc.CurrentRevisionID,
		"generation":          doc.Generation,
		"status":              doc.Status,
	}, nil
}

// GetAdvisoryInput is the input schema for thirdbrain_get_advisory.
type GetAdvisoryInput struct {
	Alias string `json:"cve"`
}

// HandleGetAdvisory processes a thirdbrain_get_advisory tool call.
// PRD: returns sources, affected ranges, update state.
// Anti-enumeration: missing and forbidden both return NOT_FOUND.
func (h *ToolHandler) HandleGetAdvisory(ctx context.Context, input json.RawMessage) (any, error) {
	var in GetAdvisoryInput
	if err := json.Unmarshal(input, &in); err != nil {
		return nil, &ToolError{Code: "INVALID_ARGUMENT", Message: "invalid advisory input"}
	}

	if in.Alias == "" {
		return nil, &ToolError{Code: "INVALID_ARGUMENT", Message: "cve/alias is required"}
	}

	detail, err := h.advisory.GetByAlias(ctx, in.Alias)
	if err != nil {
		return nil, &ToolError{Code: "INTERNAL", Message: "advisory lookup failed"}
	}
	if detail == nil {
		return nil, &ToolError{Code: "NOT_FOUND", Message: "not found"}
	}

	return detail, nil
}

// ToolError represents an MCP tool error per PRD section 9.3.
type ToolError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *ToolError) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// ToolDefinition describes an MCP tool for registration.
type ToolDefinition struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

// ToolDefinitions returns the M2 tool definitions for MCP registration.
func ToolDefinitions() []ToolDefinition {
	return []ToolDefinition{
		{
			Name:        "thirdbrain_search",
			Description: "Search the knowledge base with hybrid retrieval (lexical + semantic). Returns cited results with provenance.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query":        map[string]any{"type": "string", "description": "Search query text"},
					"workspace_id": map[string]any{"type": "string", "description": "Optional workspace ID for private corpus search"},
					"limit":        map[string]any{"type": "integer", "minimum": 1, "maximum": 20, "default": 8},
					"cursor":       map[string]any{"type": "string", "description": "Pagination cursor from previous response"},
					"filters": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"source_types": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
							"trust_tiers":  map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
							"languages":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
							"identifiers":  map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
						},
					},
				},
				"required": []string{"query"},
			},
		},
		{
			Name:        "thirdbrain_get_document",
			Description: "Get document metadata and paginated content by ID.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"document_id": map[string]any{"type": "string", "description": "Document UUID"},
					"revision_id": map[string]any{"type": "string", "description": "Optional specific revision UUID"},
				},
				"required": []string{"document_id"},
			},
		},
		{
			Name:        "thirdbrain_get_advisory",
			Description: "Look up a security advisory by CVE ID, GHSA, or other alias. Returns sources, affected ranges, and update state.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"cve": map[string]any{"type": "string", "description": "CVE ID, GHSA ID, or other advisory alias"},
				},
				"required": []string{"cve"},
			},
		},
	}
}

// unused is a compile-time guard ensuring time is used
var _ = time.Now
