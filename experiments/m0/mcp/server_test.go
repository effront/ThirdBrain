package main

import (
	"context"
	"testing"
)

func TestNewThirdBrainServer(t *testing.T) {
	srv := newThirdBrainServer()
	if srv == nil {
		t.Fatal("newThirdBrainServer returned nil")
	}
}

func TestHandleSearch(t *testing.T) {
	input := SearchInput{
		Query: "SQL injection prevention",
	}
	result, output, err := handleSearch(context.Background(), nil, input)
	if err != nil {
		t.Fatalf("handleSearch returned error: %v", err)
	}
	if result != nil {
		t.Error("expected nil CallToolResult for fixture response")
	}
	if output.Status != "ok" {
		t.Errorf("expected status ok, got %s", output.Status)
	}
	if output.SchemaVersion != "1.0" {
		t.Errorf("expected schema_version 1.0, got %s", output.SchemaVersion)
	}
	if len(output.Results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(output.Results))
	}
	if output.Results[0].Rank != 1 {
		t.Errorf("expected rank 1, got %d", output.Results[0].Rank)
	}
	if output.RetrievalMode != "hybrid" {
		t.Errorf("expected retrieval_mode hybrid, got %s", output.RetrievalMode)
	}
}

func TestHandleGetAdvisory(t *testing.T) {
	input := GetAdvisoryInput{
		Identifier: "CVE-2026-99999",
	}
	_, output, err := handleGetAdvisory(context.Background(), nil, input)
	if err != nil {
		t.Fatalf("handleGetAdvisory returned error: %v", err)
	}
	if output.AdvisoryID != "CVE-2026-99999" {
		t.Errorf("expected advisory_id CVE-2026-99999, got %s", output.AdvisoryID)
	}
	if output.Status != "ok" {
		t.Errorf("expected status ok, got %s", output.Status)
	}
}

func TestHandleGetContext(t *testing.T) {
	input := GetContextInput{
		Workspace:  "workspace-alpha",
		Engagement: "eng-001",
	}
	_, output, err := handleGetContext(context.Background(), nil, input)
	if err != nil {
		t.Fatalf("handleGetContext returned error: %v", err)
	}
	if output.Workspace != "workspace-alpha" {
		t.Errorf("expected workspace workspace-alpha, got %s", output.Workspace)
	}
	if len(output.Items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(output.Items))
	}
	if output.Items[0].AuthorKind != "human" {
		t.Errorf("expected author_kind human, got %s", output.Items[0].AuthorKind)
	}
}

func TestWriteToolsReturnError(t *testing.T) {
	t.Run("save_note", func(t *testing.T) {
		_, _, err := handleSaveNote(context.Background(), nil, SaveNoteInput{
			Workspace:      "ws",
			Engagement:     "eng",
			Body:           "test",
			IdempotencyKey: "key",
		})
		if err == nil {
			t.Error("expected error from read-only spike")
		}
	})

	t.Run("import_observation", func(t *testing.T) {
		_, _, err := handleImportObservation(context.Background(), nil, ImportObservationInput{
			WorkspaceID:    "ws",
			IdempotencyKey: "key",
		})
		if err == nil {
			t.Error("expected error from read-only spike")
		}
	})
}

func TestContentDigest(t *testing.T) {
	digest := contentDigest("hello")
	if len(digest) != 64 {
		t.Errorf("expected 64-char hex SHA-256, got %d chars", len(digest))
	}
	expected := "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"
	if digest != expected {
		t.Errorf("SHA-256 mismatch: got %s, want %s", digest, expected)
	}
}

func TestSearchRequestID(t *testing.T) {
	input := SearchInput{Query: "test"}
	_, output, _ := handleSearch(context.Background(), nil, input)
	if len(output.RequestID) == 0 {
		t.Error("request_id should not be empty")
	}
}

func TestGetDocumentDigest(t *testing.T) {
	input := GetDocumentInput{DocumentID: "doc-001"}
	_, output, _ := handleGetDocument(context.Background(), nil, input)
	if len(output.ContentDigest) != 64 {
		t.Errorf("expected 64-char hex SHA-256 digest, got %d chars", len(output.ContentDigest))
	}
}

func TestGetEvidenceMetadata(t *testing.T) {
	input := GetEvidenceMetadataInput{EvidenceID: "ev-001"}
	_, output, err := handleGetEvidenceMetadata(context.Background(), nil, input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if output.EvidenceID != "ev-001" {
		t.Errorf("expected evidence_id ev-001, got %s", output.EvidenceID)
	}
	if len(output.Digest) != 64 {
		t.Errorf("expected 64-char SHA-256 digest, got %d chars", len(output.Digest))
	}
}
