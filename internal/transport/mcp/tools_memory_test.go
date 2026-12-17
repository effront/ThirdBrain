package mcp

import (
	"context"
	"encoding/json"
	"testing"
)

func TestMemoryToolDefinitions_Count(t *testing.T) {
	defs := MemoryToolDefinitions()
	if len(defs) != 5 {
		t.Fatalf("MemoryToolDefinitions = %d, want 5", len(defs))
	}

	names := map[string]bool{}
	for _, d := range defs {
		names[d.Name] = true
	}
	for _, want := range []string{
		"thirdbrain_save_note",
		"thirdbrain_import_observation",
		"thirdbrain_list_observations",
		"thirdbrain_get_context",
		"thirdbrain_get_evidence_metadata",
	} {
		if !names[want] {
			t.Errorf("missing tool definition %q", want)
		}
	}
}

func TestMemoryToolDefinitions_Schema(t *testing.T) {
	for _, def := range MemoryToolDefinitions() {
		schema := def.InputSchema
		if schema == nil {
			t.Errorf("tool %q has nil InputSchema", def.Name)
			continue
		}
		if schema["type"] != "object" {
			t.Errorf("tool %q InputSchema.type = %v, want 'object'", def.Name, schema["type"])
		}
		if _, ok := schema["properties"]; !ok {
			t.Errorf("tool %q InputSchema missing 'properties'", def.Name)
		}
		if _, ok := schema["required"]; !ok {
			t.Errorf("tool %q InputSchema missing 'required'", def.Name)
		}
	}
}

func TestHandleSaveNote_EmptyWorkspace(t *testing.T) {
	h := &MemoryToolHandler{}
	input, _ := json.Marshal(SaveNoteInput{WorkspaceID: "", Body: "test", IdempotencyKey: "k"})
	_, err := h.HandleSaveNote(context.Background(), input)
	assertToolError(t, err, "INVALID_ARGUMENT")
}

func TestHandleSaveNote_EmptyBody(t *testing.T) {
	h := &MemoryToolHandler{}
	input, _ := json.Marshal(SaveNoteInput{WorkspaceID: "ws", Body: "", IdempotencyKey: "k"})
	_, err := h.HandleSaveNote(context.Background(), input)
	assertToolError(t, err, "INVALID_ARGUMENT")
}

func TestHandleSaveNote_EmptyIdempotencyKey(t *testing.T) {
	h := &MemoryToolHandler{}
	input, _ := json.Marshal(SaveNoteInput{WorkspaceID: "ws", Body: "test", IdempotencyKey: ""})
	_, err := h.HandleSaveNote(context.Background(), input)
	assertToolError(t, err, "INVALID_ARGUMENT")
}

func TestHandleSaveNote_InvalidJSON(t *testing.T) {
	h := &MemoryToolHandler{}
	_, err := h.HandleSaveNote(context.Background(), json.RawMessage(`{bad`))
	assertToolError(t, err, "INVALID_ARGUMENT")
}

func TestHandleImportObservation_EmptyWorkspace(t *testing.T) {
	h := &MemoryToolHandler{}
	input, _ := json.Marshal(ImportObservationInput{WorkspaceID: "", ExternalID: "e", SchemaVersion: "1.0"})
	_, err := h.HandleImportObservation(context.Background(), input)
	assertToolError(t, err, "INVALID_ARGUMENT")
}

func TestHandleImportObservation_InvalidObservedAt(t *testing.T) {
	h := &MemoryToolHandler{}
	input, _ := json.Marshal(ImportObservationInput{
		WorkspaceID:   "ws",
		ExternalID:    "e",
		SchemaVersion: "1.0",
		ObservedAt:    "not-a-date",
	})
	_, err := h.HandleImportObservation(context.Background(), input)
	assertToolError(t, err, "INVALID_ARGUMENT")
}

func TestHandleImportObservation_InvalidJSON(t *testing.T) {
	h := &MemoryToolHandler{}
	_, err := h.HandleImportObservation(context.Background(), json.RawMessage(`{bad`))
	assertToolError(t, err, "INVALID_ARGUMENT")
}

func TestHandleListObservations_EmptyWorkspace(t *testing.T) {
	h := &MemoryToolHandler{}
	input, _ := json.Marshal(ListObservationsInput{WorkspaceID: ""})
	_, err := h.HandleListObservations(context.Background(), input)
	assertToolError(t, err, "INVALID_ARGUMENT")
}

func TestHandleListObservations_InvalidJSON(t *testing.T) {
	h := &MemoryToolHandler{}
	_, err := h.HandleListObservations(context.Background(), json.RawMessage(`{bad`))
	assertToolError(t, err, "INVALID_ARGUMENT")
}

func TestHandleGetContext_EmptyWorkspace(t *testing.T) {
	h := &MemoryToolHandler{}
	input, _ := json.Marshal(GetContextInput{WorkspaceID: ""})
	_, err := h.HandleGetContext(context.Background(), input)
	assertToolError(t, err, "INVALID_ARGUMENT")
}

func TestHandleGetContext_InvalidJSON(t *testing.T) {
	h := &MemoryToolHandler{}
	_, err := h.HandleGetContext(context.Background(), json.RawMessage(`{bad`))
	assertToolError(t, err, "INVALID_ARGUMENT")
}

func TestHandleGetEvidenceMetadata_EmptyID(t *testing.T) {
	h := &MemoryToolHandler{}
	input, _ := json.Marshal(GetEvidenceMetadataInput{EvidenceID: ""})
	_, err := h.HandleGetEvidenceMetadata(context.Background(), input)
	assertToolError(t, err, "INVALID_ARGUMENT")
}

func TestHandleGetEvidenceMetadata_InvalidJSON(t *testing.T) {
	h := &MemoryToolHandler{}
	_, err := h.HandleGetEvidenceMetadata(context.Background(), json.RawMessage(`{bad`))
	assertToolError(t, err, "INVALID_ARGUMENT")
}

func TestPrincipalFromCtx_Default(t *testing.T) {
	id, kind := principalFromCtx(context.Background())
	if id != "00000000-0000-0000-0000-000000000001" {
		t.Errorf("principalID = %q, want 00000000-0000-0000-0000-000000000001", id)
	}
	if kind != "human" {
		t.Errorf("principalKind = %q, want human", kind)
	}
}

func TestClampLimit(t *testing.T) {
	tests := []struct {
		name     string
		val      int
		defVal   int
		upper    int
		expected int
	}{
		{"zero uses default", 0, 8, 20, 8},
		{"negative uses default", -5, 8, 20, 8},
		{"normal", 10, 8, 20, 10},
		{"above max clamped", 50, 8, 20, 20},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := clampLimit(tc.val, tc.defVal, tc.upper)
			if got != tc.expected {
				t.Errorf("clampLimit(%d, %d, %d) = %d, want %d", tc.val, tc.defVal, tc.upper, got, tc.expected)
			}
		})
	}
}

func assertToolError(t *testing.T, err error, wantCode string) {
	t.Helper()
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	toolErr, ok := err.(*ToolError)
	if !ok {
		t.Fatalf("expected *ToolError, got %T: %v", err, err)
	}
	if toolErr.Code != wantCode {
		t.Errorf("Code = %q, want %q", toolErr.Code, wantCode)
	}
}
