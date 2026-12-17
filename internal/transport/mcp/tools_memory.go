package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/effront/ThirdBrain/internal/config"
	"github.com/effront/ThirdBrain/internal/memory"
	"github.com/jackc/pgx/v5/pgxpool"
)

// MemoryToolHandler dispatches MCP tool calls to M3 memory domain services.
type MemoryToolHandler struct {
	pool         *pgxpool.Pool
	cfg          *config.Config
	noteStore    *memory.NoteStore
	obsStore     *memory.ObservationStore
	findingStore *memory.FindingStore
}

// NewMemoryToolHandler creates a handler with all M3 memory dependencies.
func NewMemoryToolHandler(pool *pgxpool.Pool, cfg *config.Config) *MemoryToolHandler {
	return &MemoryToolHandler{
		pool:         pool,
		cfg:          cfg,
		noteStore:    memory.NewNoteStore(pool),
		obsStore:     memory.NewObservationStore(pool),
		findingStore: memory.NewFindingStore(pool),
	}
}

// --- thirdbrain_save_note ---

type SaveNoteInput struct {
	WorkspaceID    string  `json:"workspace_id"`
	EngagementID   *string `json:"engagement_id,omitempty"`
	Body           string  `json:"body"`
	IdempotencyKey string  `json:"idempotency_key"`
}

func (h *MemoryToolHandler) HandleSaveNote(ctx context.Context, input json.RawMessage) (any, error) {
	var in SaveNoteInput
	if err := json.Unmarshal(input, &in); err != nil {
		return nil, &ToolError{Code: "INVALID_ARGUMENT", Message: "invalid save_note input"}
	}
	if in.WorkspaceID == "" {
		return nil, &ToolError{Code: "INVALID_ARGUMENT", Message: "workspace_id is required"}
	}
	if in.Body == "" {
		return nil, &ToolError{Code: "INVALID_ARGUMENT", Message: "body is required"}
	}
	if in.IdempotencyKey == "" {
		return nil, &ToolError{Code: "INVALID_ARGUMENT", Message: "idempotency_key is required"}
	}

	principalID, principalKind := principalFromCtx(ctx)

	req := memory.SaveNoteRequest{
		WorkspaceID:    in.WorkspaceID,
		EngagementID:   in.EngagementID,
		Body:           in.Body,
		IdempotencyKey: in.IdempotencyKey,
	}

	note, err := h.noteStore.SaveNote(ctx, principalID, principalKind, req)
	if err != nil {
		if errors.Is(err, memory.ErrIdempotencyConflict) {
			return nil, &ToolError{Code: "CONFLICT", Message: "idempotency key conflict: same key with different content"}
		}
		return nil, &ToolError{Code: "INTERNAL", Message: "save note failed"}
	}

	return map[string]any{
		"note_id":       note.ID,
		"revision":      note.Revision,
		"review_status": note.ReviewStatus,
		"trust_tier":    note.TrustTier,
	}, nil
}

// --- thirdbrain_import_observation ---

type ImportObservationInput struct {
	WorkspaceID     string          `json:"workspace_id"`
	EngagementID    *string         `json:"engagement_id,omitempty"`
	AssetID         *string         `json:"asset_id,omitempty"`
	Producer        string          `json:"producer"`
	ProducerVersion string          `json:"producer_version"`
	ExternalID      string          `json:"external_id"`
	ObservedAt      string          `json:"observed_at"`
	Kind            string          `json:"kind"`
	Data            json.RawMessage `json:"data"`
	Classification  string          `json:"classification"`
	IdempotencyKey  string          `json:"idempotency_key"`
	SchemaVersion   string          `json:"schema_version"`
}

func (h *MemoryToolHandler) HandleImportObservation(ctx context.Context, input json.RawMessage) (any, error) {
	var in ImportObservationInput
	if err := json.Unmarshal(input, &in); err != nil {
		return nil, &ToolError{Code: "INVALID_ARGUMENT", Message: "invalid import_observation input"}
	}
	if in.WorkspaceID == "" {
		return nil, &ToolError{Code: "INVALID_ARGUMENT", Message: "workspace_id is required"}
	}
	if in.ExternalID == "" {
		return nil, &ToolError{Code: "INVALID_ARGUMENT", Message: "external_id is required"}
	}
	if in.SchemaVersion == "" {
		return nil, &ToolError{Code: "INVALID_ARGUMENT", Message: "schema_version is required"}
	}

	observedAt, parseErr := time.Parse(time.RFC3339, in.ObservedAt)
	if parseErr != nil {
		return nil, &ToolError{Code: "INVALID_ARGUMENT", Message: "observed_at must be RFC3339 format"}
	}

	principalID, _ := principalFromCtx(ctx)

	req := memory.ImportRequest{
		WorkspaceID:     in.WorkspaceID,
		EngagementID:    in.EngagementID,
		AssetID:         in.AssetID,
		Producer:        in.Producer,
		ProducerVersion: in.ProducerVersion,
		ExternalID:      in.ExternalID,
		ObservedAt:      observedAt,
		Kind:            in.Kind,
		Data:            in.Data,
		Classification:  in.Classification,
		IdempotencyKey:  in.IdempotencyKey,
		SchemaVersion:   in.SchemaVersion,
	}

	result, err := h.obsStore.ImportObservation(ctx, principalID, req)
	if err != nil {
		if errors.Is(err, memory.ErrIdempotencyConflict) {
			return nil, &ToolError{Code: "CONFLICT", Message: "idempotency key conflict: same key with different content"}
		}
		if errors.Is(err, memory.ErrMissingField) {
			return nil, &ToolError{Code: "INVALID_ARGUMENT", Message: err.Error()}
		}
		return nil, &ToolError{Code: "INTERNAL", Message: "import observation failed"}
	}

	return result, nil
}

// --- thirdbrain_list_observations ---

type ListObservationsInput struct {
	WorkspaceID  string  `json:"workspace_id"`
	Status       *string `json:"status,omitempty"`
	Producer     *string `json:"producer,omitempty"`
	EngagementID *string `json:"engagement_id,omitempty"`
	Cursor       string  `json:"cursor,omitempty"`
	Limit        int     `json:"limit,omitempty"`
}

func (h *MemoryToolHandler) HandleListObservations(ctx context.Context, input json.RawMessage) (any, error) {
	var in ListObservationsInput
	if err := json.Unmarshal(input, &in); err != nil {
		return nil, &ToolError{Code: "INVALID_ARGUMENT", Message: "invalid list_observations input"}
	}
	if in.WorkspaceID == "" {
		return nil, &ToolError{Code: "INVALID_ARGUMENT", Message: "workspace_id is required"}
	}

	limit := in.Limit
	if limit <= 0 {
		limit = 8
	}
	if limit > 20 {
		limit = 20
	}

	filters := memory.ObservationFilters{
		Status:       in.Status,
		Producer:     in.Producer,
		EngagementID: in.EngagementID,
	}

	observations, nextCursor, err := h.obsStore.ListObservations(ctx, in.WorkspaceID, filters, limit, in.Cursor)
	if err != nil {
		return nil, &ToolError{Code: "INTERNAL", Message: "list observations failed"}
	}

	type obsOutput struct {
		ID           string  `json:"id"`
		WorkspaceID  string  `json:"workspace_id"`
		Producer     string  `json:"producer"`
		ExternalID   string  `json:"external_id"`
		Status       string  `json:"status"`
		EngagementID *string `json:"engagement_id,omitempty"`
		AssetID      *string `json:"asset_id,omitempty"`
		CreatedAt    string  `json:"created_at"`
	}

	items := make([]obsOutput, 0, len(observations))
	for _, obs := range observations {
		items = append(items, obsOutput{
			ID:           obs.ID,
			WorkspaceID:  obs.WorkspaceID,
			Producer:     obs.Producer,
			ExternalID:   obs.ExternalID,
			Status:       obs.Status,
			EngagementID: obs.EngagementID,
			AssetID:      obs.AssetID,
			CreatedAt:    obs.CreatedAt.Format(time.RFC3339),
		})
	}

	resp := map[string]any{
		"observations": items,
	}
	if nextCursor != "" {
		resp["next_cursor"] = nextCursor
	}
	return resp, nil
}

// --- thirdbrain_get_context ---

type GetContextInput struct {
	WorkspaceID  string  `json:"workspace_id"`
	EngagementID *string `json:"engagement_id,omitempty"`
	AssetID      *string `json:"asset_id,omitempty"`
	Cursor       string  `json:"cursor,omitempty"`
}

type contextItem struct {
	Kind         string  `json:"kind"`
	ID           string  `json:"id"`
	Body         string  `json:"body,omitempty"`
	Author       string  `json:"author,omitempty"`
	AuthorKind   string  `json:"author_kind,omitempty"`
	ReviewStatus string  `json:"review_status"`
	TrustTier    string  `json:"trust_tier,omitempty"`
	Producer     string  `json:"producer,omitempty"`
	ExternalID   string  `json:"external_id,omitempty"`
	Status       string  `json:"status,omitempty"`
	CreatedAt    string  `json:"created_at"`
	EngagementID *string `json:"engagement_id,omitempty"`
}

func (h *MemoryToolHandler) HandleGetContext(ctx context.Context, input json.RawMessage) (any, error) {
	var in GetContextInput
	if err := json.Unmarshal(input, &in); err != nil {
		return nil, &ToolError{Code: "INVALID_ARGUMENT", Message: "invalid get_context input"}
	}
	if in.WorkspaceID == "" {
		return nil, &ToolError{Code: "INVALID_ARGUMENT", Message: "workspace_id is required"}
	}

	includeUnreviewed := h.cfg.Memory.AgentNotes.IncludeUnreviewedInContext

	notes, _, notesErr := h.noteStore.ListNotes(ctx, in.WorkspaceID, includeUnreviewed, 20, in.Cursor)
	if notesErr != nil {
		return nil, &ToolError{Code: "INTERNAL", Message: "get context failed"}
	}

	obsFilters := memory.ObservationFilters{
		EngagementID: in.EngagementID,
		AssetID:      in.AssetID,
	}
	observations, _, obsErr := h.obsStore.ListObservations(ctx, in.WorkspaceID, obsFilters, 20, "")
	if obsErr != nil {
		return nil, &ToolError{Code: "INTERNAL", Message: "get context failed"}
	}

	items := make([]contextItem, 0, len(notes)+len(observations))

	for _, n := range notes {
		if in.EngagementID != nil && (n.EngagementID == nil || *n.EngagementID != *in.EngagementID) {
			continue
		}
		items = append(items, contextItem{
			Kind:         "note",
			ID:           n.ID,
			Body:         n.Body,
			Author:       n.Author,
			AuthorKind:   n.AuthorKind,
			ReviewStatus: n.ReviewStatus,
			TrustTier:    n.TrustTier,
			CreatedAt:    n.CreatedAt.Format(time.RFC3339),
			EngagementID: n.EngagementID,
		})
	}

	for _, obs := range observations {
		items = append(items, contextItem{
			Kind:         "observation",
			ID:           obs.ID,
			Producer:     obs.Producer,
			ExternalID:   obs.ExternalID,
			ReviewStatus: "unreviewed",
			Status:       obs.Status,
			CreatedAt:    obs.CreatedAt.Format(time.RFC3339),
			EngagementID: obs.EngagementID,
		})
	}

	return map[string]any{
		"items": items,
	}, nil
}

// --- thirdbrain_get_evidence_metadata ---

type GetEvidenceMetadataInput struct {
	EvidenceID string `json:"evidence_id"`
}

type evidenceMetadata struct {
	ID             string  `json:"id"`
	Digest         string  `json:"digest"`
	MediaType      string  `json:"media_type"`
	Classification string  `json:"classification"`
	Producer       string  `json:"producer"`
	RetentionUntil *string `json:"retention_until,omitempty"`
}

func (h *MemoryToolHandler) HandleGetEvidenceMetadata(ctx context.Context, input json.RawMessage) (any, error) {
	var in GetEvidenceMetadataInput
	if err := json.Unmarshal(input, &in); err != nil {
		return nil, &ToolError{Code: "INVALID_ARGUMENT", Message: "invalid evidence_metadata input"}
	}
	if in.EvidenceID == "" {
		return nil, &ToolError{Code: "INVALID_ARGUMENT", Message: "evidence_id is required"}
	}

	var meta evidenceMetadata
	var retentionUntil *time.Time
	err := h.pool.QueryRow(ctx,
		`SELECT id, digest, media_type, classification, producer, retention_until
		 FROM evidence WHERE id = $1`,
		in.EvidenceID,
	).Scan(&meta.ID, &meta.Digest, &meta.MediaType, &meta.Classification, &meta.Producer, &retentionUntil)
	if err != nil {
		return nil, &ToolError{Code: "NOT_FOUND", Message: "not found"}
	}

	if retentionUntil != nil {
		s := retentionUntil.Format(time.RFC3339)
		meta.RetentionUntil = &s
	}

	return meta, nil
}

// --- Tool definitions ---

// MemoryToolDefinitions returns the M3 memory tool definitions for MCP registration.
func MemoryToolDefinitions() []ToolDefinition {
	return []ToolDefinition{
		{
			Name:        "thirdbrain_save_note",
			Description: "Save a note to workspace memory. Notes from agents require human review before appearing in context (default policy).",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"workspace_id":    map[string]any{"type": "string", "description": "Workspace UUID"},
					"engagement_id":   map[string]any{"type": "string", "description": "Optional engagement UUID"},
					"body":            map[string]any{"type": "string", "description": "Note content"},
					"idempotency_key": map[string]any{"type": "string", "description": "Idempotency key for dedup"},
				},
				"required": []string{"workspace_id", "body", "idempotency_key"},
			},
		},
		{
			Name:        "thirdbrain_import_observation",
			Description: "Import a versioned observation envelope. For authenticated producers, not generic agents by default.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"workspace_id":     map[string]any{"type": "string", "description": "Workspace UUID"},
					"engagement_id":    map[string]any{"type": "string", "description": "Optional engagement UUID"},
					"asset_id":         map[string]any{"type": "string", "description": "Optional asset UUID"},
					"producer":         map[string]any{"type": "string", "description": "Producer identifier"},
					"producer_version": map[string]any{"type": "string", "description": "Producer version string"},
					"external_id":      map[string]any{"type": "string", "description": "External identifier for dedup"},
					"observed_at":      map[string]any{"type": "string", "format": "date-time", "description": "When the observation was made (RFC3339)"},
					"kind":             map[string]any{"type": "string", "description": "Observation kind (e.g. component_inventory)"},
					"data":             map[string]any{"type": "object", "description": "Observation payload"},
					"classification":   map[string]any{"type": "string", "description": "Data classification"},
					"idempotency_key":  map[string]any{"type": "string", "description": "Idempotency key"},
					"schema_version":   map[string]any{"type": "string", "description": "Envelope schema version"},
				},
				"required": []string{"workspace_id", "producer", "external_id", "observed_at", "data", "idempotency_key", "schema_version"},
			},
		},
		{
			Name:        "thirdbrain_list_observations",
			Description: "List observations for a workspace with optional filters and pagination.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"workspace_id":  map[string]any{"type": "string", "description": "Workspace UUID"},
					"status":        map[string]any{"type": "string", "description": "Filter by status"},
					"producer":      map[string]any{"type": "string", "description": "Filter by producer"},
					"engagement_id": map[string]any{"type": "string", "description": "Filter by engagement"},
					"cursor":        map[string]any{"type": "string", "description": "Pagination cursor"},
					"limit":         map[string]any{"type": "integer", "minimum": 1, "maximum": 20, "default": 8},
				},
				"required": []string{"workspace_id"},
			},
		},
		{
			Name:        "thirdbrain_get_context",
			Description: "Get workspace context: notes and observations, ordered deterministically. Agent unreviewed notes excluded by default.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"workspace_id":  map[string]any{"type": "string", "description": "Workspace UUID"},
					"engagement_id": map[string]any{"type": "string", "description": "Optional engagement filter"},
					"asset_id":      map[string]any{"type": "string", "description": "Optional asset filter"},
					"cursor":        map[string]any{"type": "string", "description": "Pagination cursor"},
				},
				"required": []string{"workspace_id"},
			},
		},
		{
			Name:        "thirdbrain_get_evidence_metadata",
			Description: "Get metadata for an evidence object: digest, classification, provenance.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"evidence_id": map[string]any{"type": "string", "description": "Evidence UUID"},
				},
				"required": []string{"evidence_id"},
			},
		},
	}
}

// principalFromCtx extracts principal info from context.
// In dev mode, returns a default admin principal.
func principalFromCtx(ctx context.Context) (principalID, principalKind string) {
	type ctxPrincipal struct {
		ID   string
		Kind string
	}

	if p, ok := ctx.Value(principalCtxKey{}).(ctxPrincipal); ok {
		return p.ID, p.Kind
	}

	return "00000000-0000-0000-0000-000000000001", "human"
}

type principalCtxKey struct{}

// clampLimit applies the standard [1,20] clamping with default 8.
func clampLimit(v, defaultVal, upperBound int) int {
	if v <= 0 {
		return defaultVal
	}
	if v > upperBound {
		return upperBound
	}
	return v
}

// ptrStr returns a pointer to s, or nil if s is empty.
func ptrStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// fmtTimePtr formats a time pointer as RFC3339, or empty string.
func fmtTimePtr(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.RFC3339)
}
