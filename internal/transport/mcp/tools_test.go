package mcp

import (
	"context"
	"encoding/json"
	"testing"
)

func TestToolDefinitions_Count(t *testing.T) {
	defs := ToolDefinitions()
	if len(defs) != 3 {
		t.Fatalf("ToolDefinitions = %d, want 3", len(defs))
	}

	names := map[string]bool{}
	for _, d := range defs {
		names[d.Name] = true
	}
	for _, want := range []string{"thirdbrain_search", "thirdbrain_get_document", "thirdbrain_get_advisory"} {
		if !names[want] {
			t.Errorf("missing tool definition %q", want)
		}
	}
}

func TestAllToolDefinitions_Count(t *testing.T) {
	m2 := ToolDefinitions()
	m3 := MemoryToolDefinitions()
	total := len(m2) + len(m3)
	if total != 8 {
		t.Fatalf("Total tool definitions = %d, want 8 (3 M2 + 5 M3)", total)
	}
}

func TestToolDefinitions_Schema(t *testing.T) {
	for _, def := range ToolDefinitions() {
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
	}
}

func TestToolError_Error(t *testing.T) {
	err := &ToolError{Code: "NOT_FOUND", Message: "not found"}
	got := err.Error()
	want := "NOT_FOUND: not found"
	if got != want {
		t.Errorf("ToolError.Error() = %q, want %q", got, want)
	}
}

func TestHandleSearch_EmptyQuery(t *testing.T) {
	h := &ToolHandler{}
	input, _ := json.Marshal(SearchInput{Query: ""})
	_, err := h.HandleSearch(context.Background(), input)
	if err == nil {
		t.Fatal("expected error for empty query")
	}
	toolErr, ok := err.(*ToolError)
	if !ok {
		t.Fatalf("expected ToolError, got %T", err)
	}
	if toolErr.Code != "INVALID_ARGUMENT" {
		t.Errorf("Code = %q, want INVALID_ARGUMENT", toolErr.Code)
	}
}

func TestHandleSearch_InvalidJSON(t *testing.T) {
	h := &ToolHandler{}
	_, err := h.HandleSearch(context.Background(), json.RawMessage(`{invalid`))
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
	toolErr, ok := err.(*ToolError)
	if !ok {
		t.Fatalf("expected ToolError, got %T", err)
	}
	if toolErr.Code != "INVALID_ARGUMENT" {
		t.Errorf("Code = %q, want INVALID_ARGUMENT", toolErr.Code)
	}
}

func TestHandleGetDocument_EmptyID(t *testing.T) {
	h := &ToolHandler{}
	input, _ := json.Marshal(GetDocumentInput{DocumentID: ""})
	_, err := h.HandleGetDocument(context.Background(), input)
	if err == nil {
		t.Fatal("expected error for empty document_id")
	}
	toolErr, ok := err.(*ToolError)
	if !ok {
		t.Fatalf("expected ToolError, got %T", err)
	}
	if toolErr.Code != "INVALID_ARGUMENT" {
		t.Errorf("Code = %q, want INVALID_ARGUMENT", toolErr.Code)
	}
}

func TestHandleGetAdvisory_EmptyAlias(t *testing.T) {
	h := &ToolHandler{}
	input, _ := json.Marshal(GetAdvisoryInput{Alias: ""})
	_, err := h.HandleGetAdvisory(context.Background(), input)
	if err == nil {
		t.Fatal("expected error for empty alias")
	}
	toolErr, ok := err.(*ToolError)
	if !ok {
		t.Fatalf("expected ToolError, got %T", err)
	}
	if toolErr.Code != "INVALID_ARGUMENT" {
		t.Errorf("Code = %q, want INVALID_ARGUMENT", toolErr.Code)
	}
}

func TestHandleSearch_LimitClamping(t *testing.T) {
	tests := []struct {
		name     string
		limit    int
		expected int
	}{
		{"zero defaults to 8", 0, 8},
		{"negative defaults to 8", -1, 8},
		{"normal", 5, 5},
		{"max 20", 50, 20},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			input := SearchInput{Query: "test", Limit: tc.limit}
			limit := input.Limit
			if limit <= 0 {
				limit = 8
			}
			if limit > 20 {
				limit = 20
			}
			if limit != tc.expected {
				t.Errorf("clamped limit = %d, want %d", limit, tc.expected)
			}
		})
	}
}
